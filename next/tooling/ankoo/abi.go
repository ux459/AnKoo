package main

import "strings"

// Host ABI v0.
//
// A module is a WebAssembly module that talks to the platform through a fixed
// set of imports. Everything it can touch - files, the audit log, approvals,
// the model, the network - is one import, and every import maps to exactly one
// capability. Declaring the capability in the manifest is what turns the import
// on; an undeclared import still links, but every call returns codeDenied and
// lands in the audit log. That is deliberate: a link-time failure would ask the
// module author to read a loader error, while a call-time denial leaves a
// permanent record of what the module tried to do.
//
// Exports the kernel requires from every module with "runtime": "wasm":
//
//	ankoo_abi()                     -> i32   host ABI version, must be 0
//	ankoo_alloc(size i32)           -> i32   scratch pointer for arguments
//	ankoo_view(idPtr, idLen i32)    -> i64   packed (ptr<<32|len) view JSON
//
// Optional export:
//
//	ankoo_invoke(actPtr, actLen i32) -> i64  packed view JSON after an action
//
// A returned length of zero means "I have nothing for this view", and the
// kernel falls back to the declarative views in the manifest.
const (
	hostABIVersion = 0
	hostModuleName = "ankoo"
	maxViewBytes   = 2 << 20
)

// Host import names. These strings are the ABI: renaming one breaks every
// module in the wild, so they carry an explicit version instead.
const (
	importFSRead      = "ankoo_fs_read"
	importFSWrite     = "ankoo_fs_write"
	importAuditAppend = "ankoo_audit_append"
	importApproval    = "ankoo_approval_request"
	importModelInfer  = "ankoo_model_infer"
	importNetFetch    = "ankoo_net_fetch"
)

// Return codes. Everything negative is a refusal the module must handle;
// everything zero or positive is a byte count or an identifier.
const (
	codeOK          int32 = 0
	codeDenied      int32 = -1 // the manifest never asked for this capability
	codeBadMemory   int32 = -2 // a pointer or length fell outside linear memory
	codeTooSmall    int32 = -3 // the caller's buffer cannot hold the result
	codeUnavailable int32 = -4 // the host has no provider for this service
	codeNotFound    int32 = -5 // the module's own data area has no such entry
	codeHostError   int32 = -6 // the provider failed
)

// hostImport is one entry of the fixed import table.
type hostImport struct {
	Name       string
	Capability string
	// Wide imports take four i32 arguments (a pointer/length pair plus an
	// output buffer), narrow ones take a single pointer/length pair.
	Wide bool
}

var hostImportTable = []hostImport{
	{importFSRead, "fs.read", true},
	{importFSWrite, "fs.write", true},
	{importAuditAppend, "audit.append", false},
	{importApproval, "approval.request", false},
	{importModelInfer, "model.infer", true},
	{importNetFetch, "net.fetch", true},
}

func hostImportByName(name string) (hostImport, bool) {
	for _, entry := range hostImportTable {
		if entry.Name == name {
			return entry, true
		}
	}
	return hostImport{}, false
}

// capabilityAllowed answers whether a manifest that declares granted may use
// required. A declared capability may carry a scope, so "net.fetch:api.example.com"
// satisfies "net.fetch" while a bare declaration never satisfies a scoped
// requirement.
func capabilityAllowed(granted []string, required string) bool {
	for _, declared := range granted {
		if declared == required || strings.HasPrefix(declared, required+":") {
			return true
		}
	}
	return false
}
