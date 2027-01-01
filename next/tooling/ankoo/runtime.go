package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

// ErrNoProvider means the host has no implementation for a service a module
// wants to call. It is a normal answer, not a crash: the market decides whether
// a model provider or a network bridge is installed.
var ErrNoProvider = errors.New("no provider for this service")

// Host is everything the platform offers to module code. The kernel owns these
// four services and nothing else does, which is what keeps a module inside its
// own data area no matter what it was compiled to do.
type Host interface {
	RecordAudit(module, kind, detail, decision string)
	RequestApproval(module, action string) (string, error)
	ReadData(module, name string) ([]byte, bool)
	WriteData(module, name string, data []byte) error
	Infer(module, prompt string) (string, error)
	Fetch(module, url string) ([]byte, error)
}

// maxAuditText keeps a chatty module from filling the audit log with megabytes.
const maxAuditText = 512

// ModuleRuntime is one mounted module's WebAssembly instance.
//
// It owns a wazero runtime with no filesystem, no environment and no clock
// beyond what the host hands it, so the only way out of the sandbox is an import
// that the manifest asked for.
type ModuleRuntime struct {
	id           string
	capabilities []string
	host         Host
	ctx          context.Context
	runtime      wazero.Runtime
	module       api.Module
	denied       map[string]bool
	denials      []string
	closed       bool
}

// NewModuleRuntime compiles and instantiates a module's entry.
//
// Failures are returned, never hidden: the caller decides whether a broken
// module degrades or blocks.
func NewModuleRuntime(ctx context.Context, id string, capabilities []string, code []byte, host Host) (*ModuleRuntime, error) {
	if host == nil {
		return nil, errors.New("module runtime needs a host")
	}
	if len(code) < 8 || string(code[:4]) != "\x00asm" {
		return nil, fmt.Errorf("%s: entry is not a WebAssembly module", id)
	}
	if ctx == nil {
		ctx = context.Background()
	}

	runtimeConfig := wazero.NewRuntimeConfig().
		WithCloseOnContextDone(true).
		WithMemoryLimitPages(256) // 16 MiB of linear memory per module

	r := &ModuleRuntime{
		id:           id,
		capabilities: capabilities,
		host:         host,
		ctx:          ctx,
		runtime:      wazero.NewRuntimeWithConfig(ctx, runtimeConfig),
	}

	if err := r.installHostImports(ctx); err != nil {
		r.Close()
		return nil, fmt.Errorf("%s: install host imports: %w", id, err)
	}

	moduleConfig := wazero.NewModuleConfig().
		WithName(id).
		WithStartFunctions(). // the kernel calls exports, never _start
		WithStdin(strings.NewReader("")).
		WithStdout(io.Discard).
		WithStderr(io.Discard).
		WithSysWalltime().
		WithSysNanotime()

	module, err := r.runtime.InstantiateWithConfig(ctx, code, moduleConfig)
	if err != nil {
		r.Close()
		return nil, fmt.Errorf("%s: instantiate: %w", id, err)
	}
	r.module = module

	for _, name := range []string{"ankoo_abi", "ankoo_alloc", "ankoo_view"} {
		if module.ExportedFunction(name) == nil {
			r.Close()
			return nil, fmt.Errorf("%s: entry does not export %s", id, name)
		}
	}
	if module.Memory() == nil {
		r.Close()
		return nil, fmt.Errorf("%s: entry does not export memory", id)
	}

	version, err := module.ExportedFunction("ankoo_abi").Call(ctx)
	if err != nil {
		r.Close()
		return nil, fmt.Errorf("%s: ankoo_abi: %w", id, err)
	}
	if len(version) != 1 || uint32(version[0]) != hostABIVersion {
		r.Close()
		return nil, fmt.Errorf("%s: module speaks host ABI %d, this kernel speaks %d",
			id, firstResult(version), hostABIVersion)
	}
	return r, nil
}

func firstResult(results []uint64) uint32 {
	if len(results) == 0 {
		return 0
	}
	return uint32(results[0])
}

// installHostImports registers the whole import table, declared or not. The
// capability check happens when a module calls, so an undeclared import is a
// denial in the audit log instead of a load error nobody can read.
func (r *ModuleRuntime) installHostImports(ctx context.Context) error {
	builder := r.runtime.NewHostModuleBuilder(hostModuleName)
	for _, entry := range hostImportTable {
		entry := entry
		function := builder.NewFunctionBuilder()
		if entry.Wide {
			function.WithFunc(func(ctx context.Context, mod api.Module, a, b, c, d uint32) uint32 {
				return uint32(r.dispatch(entry, mod, []uint32{a, b, c, d}))
			})
		} else {
			function.WithFunc(func(ctx context.Context, mod api.Module, a, b uint32) uint32 {
				return uint32(r.dispatch(entry, mod, []uint32{a, b}))
			})
		}
		function.Export(entry.Name)
	}
	_, err := builder.Instantiate(ctx)
	return err
}

func (r *ModuleRuntime) dispatch(entry hostImport, mod api.Module, args []uint32) int32 {
	if !capabilityAllowed(r.capabilities, entry.Capability) {
		// One line per import is enough: a module that keeps calling is still
		// refused, but the log stays readable.
		if r.denied == nil {
			r.denied = map[string]bool{}
		}
		if !r.denied[entry.Name] {
			r.denied[entry.Name] = true
			r.denials = append(r.denials, entry.Name)
			r.host.RecordAudit(r.id, "capability.deny",
				fmt.Sprintf("%s requires %s", entry.Name, entry.Capability), "denied")
		}
		return codeDenied
	}

	switch entry.Name {
	case importFSRead:
		return r.fsRead(mod, args)
	case importFSWrite:
		return r.fsWrite(mod, args)
	case importAuditAppend:
		return r.auditAppend(mod, args)
	case importApproval:
		return r.requestApproval(mod, args)
	case importModelInfer:
		return r.modelInfer(mod, args)
	case importNetFetch:
		return r.netFetch(mod, args)
	}
	return codeUnavailable
}

// fsRead reads a file from the module's own data area. There is no shared
// filesystem in v0, so a path cannot escape anything: it is a key, not a route.
func (r *ModuleRuntime) fsRead(mod api.Module, args []uint32) int32 {
	name, ok := readGuestString(mod, args[0], args[1])
	if !ok {
		return codeBadMemory
	}
	data, ok := r.host.ReadData(r.id, name)
	if !ok {
		return codeNotFound
	}
	if uint64(len(data)) > uint64(args[3]) {
		return codeTooSmall
	}
	if !mod.Memory().Write(args[2], data) {
		return codeBadMemory
	}
	return int32(len(data))
}

func (r *ModuleRuntime) fsWrite(mod api.Module, args []uint32) int32 {
	name, ok := readGuestString(mod, args[0], args[1])
	if !ok {
		return codeBadMemory
	}
	data, ok := mod.Memory().Read(args[2], args[3])
	if !ok {
		return codeBadMemory
	}
	if err := r.host.WriteData(r.id, name, append([]byte(nil), data...)); err != nil {
		return codeHostError
	}
	return codeOK
}

func (r *ModuleRuntime) auditAppend(mod api.Module, args []uint32) int32 {
	text, ok := readGuestString(mod, args[0], args[1])
	if !ok {
		return codeBadMemory
	}
	if len(text) > maxAuditText {
		text = text[:maxAuditText]
	}
	r.host.RecordAudit(r.id, "module.log", text, "recorded")
	return codeOK
}

func (r *ModuleRuntime) requestApproval(mod api.Module, args []uint32) int32 {
	action, ok := readGuestString(mod, args[0], args[1])
	if !ok {
		return codeBadMemory
	}
	if _, err := r.host.RequestApproval(r.id, action); err != nil {
		return codeHostError
	}
	return codeOK
}

func (r *ModuleRuntime) modelInfer(mod api.Module, args []uint32) int32 {
	prompt, ok := readGuestString(mod, args[0], args[1])
	if !ok {
		return codeBadMemory
	}
	answer, err := r.host.Infer(r.id, prompt)
	if err != nil {
		return providerCode(err)
	}
	return writeGuestBytes(mod, args[2], args[3], []byte(answer))
}

func (r *ModuleRuntime) netFetch(mod api.Module, args []uint32) int32 {
	url, ok := readGuestString(mod, args[0], args[1])
	if !ok {
		return codeBadMemory
	}
	body, err := r.host.Fetch(r.id, url)
	if err != nil {
		return providerCode(err)
	}
	return writeGuestBytes(mod, args[2], args[3], body)
}

func providerCode(err error) int32 {
	if errors.Is(err, ErrNoProvider) {
		return codeUnavailable
	}
	return codeHostError
}

func readGuestString(mod api.Module, ptr, length uint32) (string, bool) {
	if length == 0 {
		return "", true
	}
	data, ok := mod.Memory().Read(ptr, length)
	if !ok {
		return "", false
	}
	return string(data), true
}

func writeGuestBytes(mod api.Module, ptr, capacity uint32, data []byte) int32 {
	if uint64(len(data)) > uint64(capacity) {
		return codeTooSmall
	}
	if !mod.Memory().Write(ptr, data) {
		return codeBadMemory
	}
	return int32(len(data))
}

// CanInvoke reports whether the module handles its own actions.
func (r *ModuleRuntime) CanInvoke() bool {
	if r.module == nil {
		return false
	}
	return r.module.ExportedFunction("ankoo_invoke") != nil
}

// View asks the module for the tree behind one view id. A nil node with a nil
// error means the module declined and the declarative view should be used.
func (r *ModuleRuntime) View(viewID string) (*Node, error) {
	return r.callViewExport("ankoo_view", viewID)
}

// Invoke hands an action target to the module and returns whatever interface it
// wants to show next.
func (r *ModuleRuntime) Invoke(action string) (*Node, error) {
	return r.callViewExport("ankoo_invoke", action)
}

func (r *ModuleRuntime) callViewExport(export, argument string) (*Node, error) {
	if r.closed || r.module == nil {
		return nil, fmt.Errorf("%s: runtime is closed", r.id)
	}
	function := r.module.ExportedFunction(export)
	if function == nil {
		return nil, fmt.Errorf("%s: entry does not export %s", r.id, export)
	}
	pointer, err := r.writeArgument(argument)
	if err != nil {
		return nil, err
	}

	results, err := function.Call(r.ctx, uint64(pointer), uint64(len(argument)))
	if err != nil {
		return nil, fmt.Errorf("%s: %s: %w", r.id, export, err)
	}
	if len(results) != 1 {
		return nil, fmt.Errorf("%s: %s must return one i64", r.id, export)
	}

	packed := results[0]
	ptr, length := uint32(packed>>32), uint32(packed)
	if length == 0 {
		return nil, nil
	}
	if length > maxViewBytes {
		return nil, fmt.Errorf("%s: %s returned %d bytes, the limit is %d", r.id, export, length, maxViewBytes)
	}
	data, ok := r.module.Memory().Read(ptr, length)
	if !ok {
		return nil, fmt.Errorf("%s: %s returned an out-of-range pointer %d", r.id, export, ptr)
	}

	var node Node
	if err := json.Unmarshal(data, &node); err != nil {
		return nil, fmt.Errorf("%s: %s returned invalid JSON: %w", r.id, export, err)
	}
	if issues := ValidateNode(&node, export); len(issues) > 0 {
		return nil, fmt.Errorf("%s: %s returned an invalid view:\n  %s", r.id, export, strings.Join(issues, "\n  "))
	}
	return &node, nil
}

// writeArgument copies a string into module memory through ankoo_alloc. The
// module owns its allocator, so the host never guesses where it may write.
func (r *ModuleRuntime) writeArgument(value string) (uint32, error) {
	alloc := r.module.ExportedFunction("ankoo_alloc")
	if alloc == nil {
		return 0, fmt.Errorf("%s: entry does not export ankoo_alloc", r.id)
	}
	results, err := alloc.Call(r.ctx, uint64(len(value)))
	if err != nil {
		return 0, fmt.Errorf("%s: ankoo_alloc: %w", r.id, err)
	}
	if len(results) != 1 {
		return 0, fmt.Errorf("%s: ankoo_alloc must return one i32", r.id)
	}
	pointer := uint32(results[0])
	if length := moduleSize(r.module); uint64(pointer)+uint64(len(value)) > length {
		return 0, fmt.Errorf("%s: ankoo_alloc returned a pointer outside linear memory", r.id)
	}
	if len(value) > 0 {
		if !r.module.Memory().Write(pointer, []byte(value)) {
			return 0, fmt.Errorf("%s: ankoo_alloc returned a pointer outside linear memory", r.id)
		}
	}
	return pointer, nil
}

func moduleSize(mod api.Module) uint64 {
	memory := mod.Memory()
	if memory == nil {
		return 0
	}
	return uint64(memory.Size())
}

// Denials lists the imports this module called without declaring them.
func (r *ModuleRuntime) Denials() []string { return r.denials }

// Close releases the instance. The platform calls it when a module is disabled,
// uninstalled or remounted.
func (r *ModuleRuntime) Close() error {
	if r.closed {
		return nil
	}
	r.closed = true
	if r.runtime == nil {
		return nil
	}
	return r.runtime.Close(context.Background())
}

// LocalHost is the headless host the CLI uses: an in-memory data area, an
// in-memory audit log, and no model or network provider at all.
type LocalHost struct {
	audit     []AuditEntry
	data      map[string]map[string][]byte
	approvals []ApprovalRequest
	seq       int
}

func NewLocalHost() *LocalHost {
	return &LocalHost{data: map[string]map[string][]byte{}}
}

func (h *LocalHost) RecordAudit(module, kind, detail, decision string) {
	h.audit = append(h.audit, AuditEntry{
		Step:     len(h.audit) + 1,
		Kind:     kind,
		Module:   module,
		Detail:   detail,
		Decision: decision,
	})
}

func (h *LocalHost) RequestApproval(module, action string) (string, error) {
	h.seq++
	id := fmt.Sprintf("ap-%d", h.seq)
	h.approvals = append(h.approvals, ApprovalRequest{
		ID: id, Action: action, RequestedBy: module, State: "pending",
	})
	h.RecordAudit(module, "approval.request", action, "pending "+id)
	return id, nil
}

func (h *LocalHost) ReadData(module, name string) ([]byte, bool) {
	value, ok := h.data[module][name]
	return value, ok
}

func (h *LocalHost) WriteData(module, name string, data []byte) error {
	if h.data[module] == nil {
		h.data[module] = map[string][]byte{}
	}
	h.data[module][name] = append([]byte(nil), data...)
	return nil
}

func (h *LocalHost) Infer(module, prompt string) (string, error) { return "", ErrNoProvider }
func (h *LocalHost) Fetch(module, url string) ([]byte, error)    { return nil, ErrNoProvider }
func (h *LocalHost) AuditEntries() []AuditEntry                  { return h.audit }
func (h *LocalHost) Approvals() []ApprovalRequest                { return h.approvals }

// AuditReport renders the log the same way the platform does.
func (h *LocalHost) AuditReport() string {
	lines := make([]string, 0, len(h.audit))
	for _, entry := range h.audit {
		lines = append(lines, fmt.Sprintf("%3d  %-17s %-24s %-22s %s",
			entry.Step, entry.Kind, entry.Module, entry.Detail, entry.Decision))
	}
	return strings.Join(lines, "\n")
}
