package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
)

// Module emitter.
//
// Writing a module by hand should not require a compiler toolchain, and the
// test suite must be able to prove the host contract without shipping binaries.
// This file writes the smallest legal WebAssembly module that speaks host ABI
// v0: a fixed view tree, an optional answer to an action, and whatever host
// imports the author asked for.
//
// It is reference tooling, not a compiler. A real module is written in any
// language that targets wasm and must satisfy the same four exports.

const (
	wasmScratch  = 8192 // where ankoo_alloc hands out argument space
	wasmDataBase = 1024 // where the JSON literals live
	wasmMaxPages = 8    // the module never needs more than 512 KiB
)

// wasmSpec describes the module to emit.
type wasmSpec struct {
	View    string   // JSON returned by ankoo_view
	Invoke  string   // JSON returned by ankoo_invoke; empty omits the export
	Imports []string // host imports the module declares
	Calls   []string // imports the module calls at the start of ankoo_view
}

func (s wasmSpec) validate() error {
	if strings.TrimSpace(s.View) == "" {
		return fmt.Errorf("wasm module needs a view")
	}
	if len(s.View) > maxViewBytes {
		return fmt.Errorf("view is %d bytes, the limit is %d", len(s.View), maxViewBytes)
	}
	if wasmDataBase+len(s.View)+len(s.Invoke) > wasmScratch {
		return fmt.Errorf("view and invoke payloads do not fit before the scratch area")
	}
	declared := map[string]bool{}
	for _, name := range s.Imports {
		if _, ok := hostImportByName(name); !ok {
			return fmt.Errorf("%q is not a host import of ABI v%d", name, hostABIVersion)
		}
		if declared[name] {
			return fmt.Errorf("%q is imported twice", name)
		}
		declared[name] = true
	}
	for _, name := range s.Calls {
		if !declared[name] {
			return fmt.Errorf("cannot call %q without importing it", name)
		}
	}
	return nil
}

// EmitABIModule writes a module that satisfies host ABI v0.
func EmitABIModule(spec wasmSpec) ([]byte, error) {
	if err := spec.validate(); err != nil {
		return nil, err
	}

	// Type indices, declared in this order.
	const (
		typeABI    = 0 // () -> i32
		typeView   = 1 // (i32, i32) -> i64
		typeWide   = 2 // (i32, i32, i32, i32) -> i32
		typeNarrow = 3 // (i32, i32) -> i32
		typeAlloc  = 4 // (i32) -> i32
	)

	imports := make([]hostImport, 0, len(spec.Imports))
	for _, name := range spec.Imports {
		entry, _ := hostImportByName(name)
		imports = append(imports, entry)
	}
	// Function indices: imports come first, then the module's own functions.
	firstInternal := uint64(len(imports))
	abiIndex := firstInternal
	allocIndex := firstInternal + 1
	viewIndex := firstInternal + 2
	invokeIndex := firstInternal + 3

	var out bytes.Buffer
	out.WriteString("\x00asm")
	out.Write([]byte{0x01, 0x00, 0x00, 0x00})

	// 1: types
	var types bytes.Buffer
	writeULEB(&types, 5)
	writeFuncType(&types, nil, []byte{0x7f})
	writeFuncType(&types, []byte{0x7f, 0x7f}, []byte{0x7e})
	writeFuncType(&types, []byte{0x7f, 0x7f, 0x7f, 0x7f}, []byte{0x7f})
	writeFuncType(&types, []byte{0x7f, 0x7f}, []byte{0x7f})
	writeFuncType(&types, []byte{0x7f}, []byte{0x7f})
	writeSection(&out, 1, types.Bytes())

	// 2: imports
	var importSection bytes.Buffer
	writeULEB(&importSection, uint64(len(imports)))
	for _, entry := range imports {
		writeName(&importSection, hostModuleName)
		writeName(&importSection, entry.Name)
		importSection.WriteByte(0x00) // function kind
		index := uint64(typeNarrow)
		if entry.Wide {
			index = uint64(typeWide)
		}
		writeULEB(&importSection, index)
	}
	writeSection(&out, 2, importSection.Bytes())

	// 3: functions
	var functionSection bytes.Buffer
	if spec.Invoke == "" {
		writeULEB(&functionSection, 3)
		writeULEB(&functionSection, typeABI)
		writeULEB(&functionSection, typeAlloc)
		writeULEB(&functionSection, typeView)
	} else {
		writeULEB(&functionSection, 4)
		writeULEB(&functionSection, typeABI)
		writeULEB(&functionSection, typeAlloc)
		writeULEB(&functionSection, typeView)
		writeULEB(&functionSection, typeView)
	}
	writeSection(&out, 3, functionSection.Bytes())

	// 5: memory, one page minimum so the data segment always fits
	var memory bytes.Buffer
	writeULEB(&memory, 1)
	memory.WriteByte(0x01) // limits carry a maximum
	writeULEB(&memory, 1)
	writeULEB(&memory, wasmMaxPages)
	writeSection(&out, 5, memory.Bytes())

	// 7: exports
	var exports bytes.Buffer
	exportCount := uint64(4)
	if spec.Invoke != "" {
		exportCount = 5
	}
	writeULEB(&exports, exportCount)
	writeName(&exports, "memory")
	exports.WriteByte(0x02) // memory index
	writeULEB(&exports, 0)
	writeName(&exports, "ankoo_abi")
	exports.WriteByte(0x00)
	writeULEB(&exports, abiIndex)
	writeName(&exports, "ankoo_alloc")
	exports.WriteByte(0x00)
	writeULEB(&exports, allocIndex)
	writeName(&exports, "ankoo_view")
	exports.WriteByte(0x00)
	writeULEB(&exports, viewIndex)
	if spec.Invoke != "" {
		writeName(&exports, "ankoo_invoke")
		exports.WriteByte(0x00)
		writeULEB(&exports, invokeIndex)
	}
	writeSection(&out, 7, exports.Bytes())

	// 11: data, the JSON literals
	segments := []struct {
		offset uint32
		body   []byte
	}{{wasmDataBase, []byte(spec.View)}}
	if spec.Invoke != "" {
		segments = append(segments, struct {
			offset uint32
			body   []byte
		}{wasmDataBase + uint32(len(spec.View)), []byte(spec.Invoke)})
	}
	var data bytes.Buffer
	writeULEB(&data, uint64(len(segments)))
	for _, segment := range segments {
		data.WriteByte(0x00) // active segment in memory 0
		data.WriteByte(0x41) // i32.const
		writeSLEB(&data, int64(segment.offset))
		data.WriteByte(0x0b) // end
		writeULEB(&data, uint64(len(segment.body)))
		data.Write(segment.body)
	}
	writeSection(&out, 11, data.Bytes())

	// 10: code
	importIndex := map[string]uint64{}
	for index, entry := range imports {
		importIndex[entry.Name] = uint64(index)
	}
	bodies := [][]byte{
		abiBody(),
		allocBody(),
		viewBody(spec.View, wasmDataBase, spec.Calls, importIndex),
	}
	if spec.Invoke != "" {
		bodies = append(bodies, constantBody(wasmDataBase+uint32(len(spec.View)), len(spec.Invoke)))
	}
	var code bytes.Buffer
	writeULEB(&code, uint64(len(bodies)))
	for _, body := range bodies {
		writeULEB(&code, uint64(len(body)))
		code.Write(body)
	}
	writeSection(&out, 10, code.Bytes())

	return out.Bytes(), nil
}

func abiBody() []byte {
	body := bytes.Buffer{}
	body.WriteByte(0x00) // no locals
	body.WriteByte(0x41) // i32.const
	writeSLEB(&body, hostABIVersion)
	body.WriteByte(0x0b)
	return body.Bytes()
}

func allocBody() []byte {
	body := bytes.Buffer{}
	body.WriteByte(0x00)
	body.WriteByte(0x41)
	writeSLEB(&body, wasmScratch)
	body.WriteByte(0x0b)
	return body.Bytes()
}

// constantBody returns packed (ptr<<32|len) for a JSON literal.
func constantBody(offset uint32, length int) []byte {
	body := bytes.Buffer{}
	body.WriteByte(0x00)
	body.WriteByte(0x42) // i64.const
	writeSLEB(&body, int64(offset)<<32|int64(length))
	body.WriteByte(0x0b)
	return body.Bytes()
}

// viewBody calls the requested imports with zeroed arguments, then returns the
// view literal. The calls exist so a test can prove that a declared capability
// runs and an undeclared one is refused.
func viewBody(view string, offset uint32, calls []string, imports map[string]uint64) []byte {
	body := bytes.Buffer{}
	body.WriteByte(0x00)
	for _, name := range calls {
		entry, ok := hostImportByName(name)
		if !ok {
			continue
		}
		arguments := 2
		if entry.Wide {
			arguments = 4
		}
		for i := 0; i < arguments; i++ {
			body.WriteByte(0x41) // i32.const 0
			writeSLEB(&body, 0)
		}
		body.WriteByte(0x10) // call
		writeULEB(&body, imports[name])
		body.WriteByte(0x1a) // drop the result
	}
	body.WriteByte(0x42) // i64.const
	writeSLEB(&body, int64(offset)<<32|int64(len(view)))
	body.WriteByte(0x0b)
	return body.Bytes()
}

func writeFuncType(out *bytes.Buffer, params, results []byte) {
	out.WriteByte(0x60)
	writeULEB(out, uint64(len(params)))
	out.Write(params)
	writeULEB(out, uint64(len(results)))
	out.Write(results)
}

func writeSection(out *bytes.Buffer, id byte, payload []byte) {
	out.WriteByte(id)
	writeULEB(out, uint64(len(payload)))
	out.Write(payload)
}

func writeName(out *bytes.Buffer, value string) {
	writeULEB(out, uint64(len(value)))
	out.WriteString(value)
}

func writeULEB(out *bytes.Buffer, value uint64) {
	var buffer [binary.MaxVarintLen64]byte
	n := binary.PutUvarint(buffer[:], value)
	out.Write(buffer[:n])
}

func writeSLEB(out *bytes.Buffer, value int64) {
	for {
		byteValue := byte(value & 0x7f)
		value >>= 7
		signBit := byteValue&0x40 != 0
		if (value == 0 && !signBit) || (value == -1 && signBit) {
			out.WriteByte(byteValue)
			return
		}
		out.WriteByte(byteValue | 0x80)
	}
}
