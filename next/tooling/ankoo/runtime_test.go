package main

import (
	"context"
	"strings"
	"testing"

	"github.com/tetratelabs/wazero/api"
)

const dynamicViewJSON = `{"id":"notes.main","kind":"shell","children":[` +
	`{"id":"notes.title","kind":"text","text":{"en":"Notes, rendered by code","zh":"便签（由代码渲染）"}},` +
	`{"id":"notes.add","kind":"button","text":{"en":"New note","zh":"新建便签"},` +
	`"action":{"type":"invoke","target":"notes.add"}}]}`

const afterInvokeJSON = `{"id":"notes.main","kind":"shell","children":[` +
	`{"id":"notes.title","kind":"text","text":{"en":"One note saved","zh":"已保存一条便签"}}]}`

func emitTestModule(t *testing.T, spec wasmSpec) []byte {
	t.Helper()
	code, err := EmitABIModule(spec)
	if err != nil {
		t.Fatalf("emit module: %v", err)
	}
	return code
}

func TestEmittedModuleAnswersWithItsView(t *testing.T) {
	host := NewLocalHost()
	code := emitTestModule(t, wasmSpec{View: dynamicViewJSON})

	runtime, err := NewModuleRuntime(context.Background(), "official.app.notes", nil, code, host)
	if err != nil {
		t.Fatalf("instantiate: %v", err)
	}
	defer runtime.Close()

	node, err := runtime.View("notes.main")
	if err != nil {
		t.Fatalf("view: %v", err)
	}
	if node == nil {
		t.Fatal("the module must answer with a view")
	}
	if got := nodeText(findNode(node, "notes.title"), "zh"); got != "便签（由代码渲染）" {
		t.Fatalf("title = %q", got)
	}
}

// The whole point of the capability list: an import the manifest never asked
// for links, but every call is refused and leaves a mark.
func TestUndeclaredCapabilityIsDeniedAndAudited(t *testing.T) {
	host := NewLocalHost()
	code := emitTestModule(t, wasmSpec{
		View:    dynamicViewJSON,
		Imports: []string{importAuditAppend},
		Calls:   []string{importAuditAppend},
	})

	runtime, err := NewModuleRuntime(context.Background(), "official.app.notes", nil, code, host)
	if err != nil {
		t.Fatalf("instantiate: %v", err)
	}
	defer runtime.Close()

	if _, err := runtime.View("notes.main"); err != nil {
		t.Fatalf("view: %v", err)
	}
	if denials := runtime.Denials(); len(denials) != 1 || denials[0] != importAuditAppend {
		t.Fatalf("denials = %v, want one denial of %s", denials, importAuditAppend)
	}
	report := host.AuditReport()
	if !strings.Contains(report, "capability.deny") {
		t.Fatalf("the audit log must record the refusal:\n%s", report)
	}
	if strings.Contains(report, "module.log") {
		t.Fatalf("a denied call must never reach the service:\n%s", report)
	}
}

func TestDeclaredCapabilityReachesTheHost(t *testing.T) {
	host := NewLocalHost()
	code := emitTestModule(t, wasmSpec{
		View:    dynamicViewJSON,
		Imports: []string{importAuditAppend},
		Calls:   []string{importAuditAppend},
	})

	runtime, err := NewModuleRuntime(context.Background(), "official.app.notes", []string{"audit.append"}, code, host)
	if err != nil {
		t.Fatalf("instantiate: %v", err)
	}
	defer runtime.Close()

	if _, err := runtime.View("notes.main"); err != nil {
		t.Fatalf("view: %v", err)
	}
	if denials := runtime.Denials(); len(denials) != 0 {
		t.Fatalf("a declared import must not be denied: %v", denials)
	}
	if !strings.Contains(host.AuditReport(), "module.log") {
		t.Fatalf("the module's own log line is missing:\n%s", host.AuditReport())
	}
}

func TestScopedCapabilitySatisfiesTheBaseRequirement(t *testing.T) {
	if !capabilityAllowed([]string{"net.fetch:api.example.com"}, "net.fetch") {
		t.Fatal("a scoped declaration covers the base capability")
	}
	if capabilityAllowed([]string{"net.fetch"}, "net.fetch:api.example.com") {
		t.Fatal("an unscoped declaration must not cover a scoped requirement")
	}
}

func TestEntryThatIsNotWasmIsRefused(t *testing.T) {
	if _, err := NewModuleRuntime(context.Background(), "broken", nil, []byte("#!/bin/sh"), NewLocalHost()); err == nil {
		t.Fatal("a non-wasm entry must be refused")
	}
}

func TestEntryWithoutTheABIExportsIsRefused(t *testing.T) {
	empty := []byte("\x00asm\x01\x00\x00\x00")
	if _, err := NewModuleRuntime(context.Background(), "empty", nil, empty, NewLocalHost()); err == nil {
		t.Fatal("a module without the required exports must be refused")
	}
}

func TestRuntimeCanBeClosedTwice(t *testing.T) {
	code := emitTestModule(t, wasmSpec{View: dynamicViewJSON})
	runtime, err := NewModuleRuntime(context.Background(), "official.app.notes", nil, code, NewLocalHost())
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.Close(); err != nil {
		t.Fatal(err)
	}
	if err := runtime.Close(); err != nil {
		t.Fatalf("closing twice must be harmless: %v", err)
	}
	if _, err := runtime.View("notes.main"); err == nil {
		t.Fatal("a closed runtime must refuse to render")
	}
}

// Host functions are unit tested against a fake module so pointer handling,
// buffer limits and the capability gate do not depend on emitted code.
type fakeMemory struct {
	api.Memory
	buffer []byte
}

func newFakeMemory(size int) *fakeMemory {
	return &fakeMemory{buffer: make([]byte, size)}
}

func (m *fakeMemory) Size() uint32 { return uint32(len(m.buffer)) }

func (m *fakeMemory) Read(offset, byteCount uint32) ([]byte, bool) {
	if uint64(offset)+uint64(byteCount) > uint64(len(m.buffer)) {
		return nil, false
	}
	return m.buffer[offset : offset+byteCount], true
}

func (m *fakeMemory) Write(offset uint32, value []byte) bool {
	if uint64(offset)+uint64(len(value)) > uint64(len(m.buffer)) {
		return false
	}
	copy(m.buffer[offset:], value)
	return true
}

type fakeModule struct {
	api.Module
	memory *fakeMemory
}

func (m *fakeModule) Memory() api.Memory { return m.memory }

func newDispatchRuntime(capabilities []string) (*ModuleRuntime, *LocalHost) {
	host := NewLocalHost()
	return &ModuleRuntime{id: "official.app.notes", capabilities: capabilities, host: host}, host
}

func writeText(t *testing.T, memory *fakeMemory, offset uint32, value string) uint32 {
	t.Helper()
	if !memory.Write(offset, []byte(value)) {
		t.Fatalf("write %q at %d", value, offset)
	}
	return uint32(len(value))
}

func TestFSImportRoundTripsInsideTheModuleDataArea(t *testing.T) {
	runtime, host := newDispatchRuntime([]string{"fs.write", "fs.read"})
	memory := newFakeMemory(64)
	module := &fakeModule{memory: memory}

	keyLength := writeText(t, memory, 0, "notes/1")
	valueLength := writeText(t, memory, 16, "hello")

	if code := runtime.fsWrite(module, []uint32{0, keyLength, 16, valueLength}); code != codeOK {
		t.Fatalf("fs_write = %d, want %d", code, codeOK)
	}
	if stored, ok := host.ReadData("official.app.notes", "notes/1"); !ok || string(stored) != "hello" {
		t.Fatalf("stored = %q", stored)
	}

	keyLength = writeText(t, memory, 0, "notes/1")
	code := runtime.fsRead(module, []uint32{0, keyLength, 32, 8})
	if code != 5 {
		t.Fatalf("fs_read = %d, want 5 bytes", code)
	}
	if got, _ := memory.Read(32, 5); string(got) != "hello" {
		t.Fatalf("read back %q", got)
	}
}

func TestFSReadRefusesASmallBuffer(t *testing.T) {
	runtime, host := newDispatchRuntime([]string{"fs.read"})
	if err := host.WriteData("official.app.notes", "notes/1", []byte("hello")); err != nil {
		t.Fatal(err)
	}
	memory := newFakeMemory(64)
	module := &fakeModule{memory: memory}
	keyLength := writeText(t, memory, 0, "notes/1")

	if code := runtime.fsRead(module, []uint32{0, keyLength, 32, 2}); code != codeTooSmall {
		t.Fatalf("fs_read = %d, want %d", code, codeTooSmall)
	}
	if code := runtime.fsRead(module, []uint32{0, keyLength, 60, 8}); code != codeBadMemory {
		t.Fatalf("an out-of-range buffer must be refused, got %d", code)
	}
	if code := runtime.fsRead(module, []uint32{0, keyLength, 32, 1}); code != codeTooSmall {
		t.Fatalf("fs_read = %d, want %d", code, codeTooSmall)
	}
}

func TestFSReadReportsMissingFiles(t *testing.T) {
	runtime, _ := newDispatchRuntime([]string{"fs.read"})
	memory := newFakeMemory(64)
	module := &fakeModule{memory: memory}
	keyLength := writeText(t, memory, 0, "notes/absent")

	if code := runtime.fsRead(module, []uint32{0, keyLength, 32, 8}); code != codeNotFound {
		t.Fatalf("fs_read = %d, want %d", code, codeNotFound)
	}
}

func TestApprovalImportCreatesAPendingRequest(t *testing.T) {
	runtime, host := newDispatchRuntime([]string{"approval.request"})
	memory := newFakeMemory(64)
	module := &fakeModule{memory: memory}
	length := writeText(t, memory, 0, "proc.spawn: npm test")

	if code := runtime.requestApproval(module, []uint32{0, length}); code != codeOK {
		t.Fatalf("approval = %d", code)
	}
	requests := host.Approvals()
	if len(requests) != 1 || requests[0].Action != "proc.spawn: npm test" || requests[0].State != "pending" {
		t.Fatalf("requests = %+v", requests)
	}
}

func TestModelAndNetworkAreUnavailableWithoutAProvider(t *testing.T) {
	runtime, _ := newDispatchRuntime([]string{"model.infer", "net.fetch"})
	memory := newFakeMemory(64)
	module := &fakeModule{memory: memory}
	length := writeText(t, memory, 0, "hello")

	if code := runtime.modelInfer(module, []uint32{0, length, 32, 8}); code != codeUnavailable {
		t.Fatalf("model_infer = %d, want %d", code, codeUnavailable)
	}
	if code := runtime.netFetch(module, []uint32{0, length, 32, 8}); code != codeUnavailable {
		t.Fatalf("net_fetch = %d, want %d", code, codeUnavailable)
	}
}
