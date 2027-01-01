package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Trust records where a module came from. It is not a security rating: it is
// the answer to "who is allowed to replace a built-in module".
type Trust string

const (
	TrustBundled   Trust = "bundled"
	TrustOfficial  Trust = "official"
	TrustCommunity Trust = "community"
	TrustUnsigned  Trust = "unsigned"
)

// InstalledModule is one row in the platform's module store.
type InstalledModule struct {
	Package *Package
	Trust   Trust
	Enabled bool
}

// AuditEntry is one line of the append-only log. Every install, decision and
// approval lands here, in order, with no way to edit it afterwards.
type AuditEntry struct {
	Step     int
	Kind     string
	Module   string
	Detail   string
	Decision string
}

// App is the whole platform state: what is installed, what the user sees, what
// is waiting for a human, and what happened. The kernel is rebuilt whenever the
// module set changes, which is exactly how a shipped client behaves.
type App struct {
	locale        string
	allowUnsigned bool
	installed     map[string]*InstalledModule
	kernel        *Kernel
	approvals     []ApprovalRequest
	audit         []AuditEntry
	approvalSeq   int
}

func NewApp(locale string) *App {
	if locale == "" {
		locale = "en"
	}
	return &App{
		locale:    locale,
		installed: map[string]*InstalledModule{},
	}
}

// AllowUnsigned lets a development build mount modules without a signature.
// A shipped client must keep this false.
func (a *App) AllowUnsigned(allowed bool) { a.allowUnsigned = allowed }

// Install mounts a module. A module whose requirements cannot be met still
// installs: it waits in pending instead of failing the user's action.
func (a *App) Install(pkg *Package, trust Trust) error {
	id := pkg.Manifest.ID
	if _, exists := a.installed[id]; exists {
		return fmt.Errorf("%s is already installed", id)
	}
	if trust == TrustUnsigned && !a.allowUnsigned {
		return fmt.Errorf("%s is unsigned and this build does not allow it", id)
	}
	if issues := pkg.Manifest.Validate(); len(issues) > 0 {
		return fmt.Errorf("%s is invalid:\n  %s", id, strings.Join(issues, "\n  "))
	}

	a.installed[id] = &InstalledModule{Package: pkg, Trust: trust, Enabled: true}
	a.log("install", id, string(trust), "accepted")
	if err := a.remount(); err != nil {
		delete(a.installed, id)
		a.log("install", id, string(trust), "reverted: "+err.Error())
		return err
	}
	return nil
}

// Disable hides a module without touching its data or its contributions. They
// return to pending, so enabling it again restores the exact same interface.
func (a *App) Disable(id string) error {
	module, ok := a.installed[id]
	if !ok {
		return fmt.Errorf("%s is not installed", id)
	}
	if !module.Enabled {
		return fmt.Errorf("%s is already disabled", id)
	}
	module.Enabled = false
	a.log("disable", id, "", "contributions moved to pending")
	return a.remount()
}

func (a *App) Enable(id string) error {
	module, ok := a.installed[id]
	if !ok {
		return fmt.Errorf("%s is not installed", id)
	}
	if module.Enabled {
		return fmt.Errorf("%s is already enabled", id)
	}
	module.Enabled = true
	a.log("enable", id, "", "mounted again")
	return a.remount()
}

// Uninstall removes a module for good. Contributions disappear; other modules
// that depended on it fall back to pending rather than breaking.
func (a *App) Uninstall(id string) error {
	if _, ok := a.installed[id]; !ok {
		return fmt.Errorf("%s is not installed", id)
	}
	delete(a.installed, id)
	a.log("uninstall", id, "", "removed")
	return a.remount()
}

// remount rebuilds the kernel from the enabled modules.
func (a *App) remount() error {
	ids := make([]string, 0, len(a.installed))
	for id, module := range a.installed {
		if module.Enabled {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)

	modules := make([]Module, 0, len(ids))
	for _, id := range ids {
		modules = append(modules, Module{
			Manifest: a.installed[id].Package.Manifest,
			Source:   string(a.installed[id].Trust),
			Signed:   a.installed[id].Package.Signed(),
			Official: a.installed[id].Trust == TrustBundled || a.installed[id].Trust == TrustOfficial,
		})
	}

	kernel, err := NewKernel(modules, a.locale)
	if err != nil {
		return err
	}
	a.kernel = kernel
	return nil
}

func (a *App) Frame() *Node {
	if a.kernel == nil {
		return fallbackShell()
	}
	return a.kernel.Frame()
}

// Click dispatches a tap. Dangerous actions become approvals instead of
// running, and every approval is owned by the app, not the kernel, so it
// survives a remount.
func (a *App) Click(id string) (string, error) {
	if a.kernel == nil {
		return "", fmt.Errorf("nothing is mounted")
	}
	message, err := a.kernel.Click(id)
	if err != nil {
		return "", err
	}
	for _, request := range a.kernel.TakeApprovals() {
		a.approvalSeq++
		request.ID = fmt.Sprintf("ap-%d", a.approvalSeq)
		request.State = "pending"
		a.approvals = append(a.approvals, request)
		a.log("approval.request", request.RequestedBy, request.Action, "pending "+request.ID)
	}
	a.log("click", id, "", message)
	return message, nil
}

// Decide answers an approval. Approving does not execute anything yet: the
// module gets a green light, and the audit records who allowed what and when.
func (a *App) Decide(id string, approve bool) error {
	for index := range a.approvals {
		if a.approvals[index].ID != id {
			continue
		}
		if a.approvals[index].State != "pending" {
			return fmt.Errorf("%s was already %s", id, a.approvals[index].State)
		}
		decision := "denied"
		if approve {
			decision = "approved"
		}
		a.approvals[index].State = decision
		a.log("approval.decide", a.approvals[index].RequestedBy, a.approvals[index].Action, decision)
		return nil
	}
	return fmt.Errorf("no approval with id %q", id)
}

func (a *App) Approvals() []ApprovalRequest { return a.approvals }

func (a *App) Audit() []AuditEntry { return a.audit }

func (a *App) Pending() []ResolvedContribution {
	if a.kernel == nil {
		return nil
	}
	return a.kernel.Pending()
}

// Installed lists the module store in a stable order.
func (a *App) Installed() []*InstalledModule {
	ids := make([]string, 0, len(a.installed))
	for id := range a.installed {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]*InstalledModule, 0, len(ids))
	for _, id := range ids {
		out = append(out, a.installed[id])
	}
	return out
}

func (a *App) log(kind, module, detail, decision string) {
	a.audit = append(a.audit, AuditEntry{
		Step:     len(a.audit) + 1,
		Kind:     kind,
		Module:   module,
		Detail:   detail,
		Decision: decision,
	})
}

// Report renders the state a reviewer or a test wants to see.
func (a *App) Report() string {
	var out strings.Builder
	out.WriteString("installed:\n")
	if len(a.installed) == 0 {
		out.WriteString("  (none)\n")
	}
	for _, module := range a.Installed() {
		state := "enabled"
		if !module.Enabled {
			state = "disabled"
		}
		out.WriteString(fmt.Sprintf("  - %-24s %-9s %-10s v%s\n",
			module.Package.Manifest.ID, module.Trust, state, module.Package.Manifest.Version))
	}
	if len(a.approvals) > 0 {
		out.WriteString("approvals:\n")
		for _, request := range a.approvals {
			out.WriteString(fmt.Sprintf("  - %s %-16s %-10s %s\n",
				request.ID, request.RequestedBy, request.State, request.Action))
		}
	}
	if pending := a.Pending(); len(pending) > 0 {
		out.WriteString("pending:\n")
		for _, entry := range pending {
			out.WriteString(fmt.Sprintf("  - %s -> %s (%s)\n", entry.Owner, entry.Slot, entry.Reason))
		}
	}
	return out.String()
}

// AuditReport renders the append-only log.
func (a *App) AuditReport() string {
	var out strings.Builder
	for _, entry := range a.audit {
		out.WriteString(fmt.Sprintf("%3d  %-17s %-24s %-22s %s\n",
			entry.Step, entry.Kind, entry.Module, entry.Detail, entry.Decision))
	}
	return out.String()
}

// Now exists so a caller can stamp wall-clock time onto a session; the audit
// log itself stays deterministic for tests.
func Now() string { return time.Now().UTC().Format(time.RFC3339) }
