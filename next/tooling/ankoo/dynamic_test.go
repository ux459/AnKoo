package main

import (
	"strings"
	"testing"
)

func dynamicManifest() *Manifest {
	return &Manifest{
		ID:       "official.app.notes",
		Version:  "1.0.0",
		ABI:      1,
		License:  "MPL-2.0",
		Runtime:  "wasm",
		Entry:    "code.wasm",
		Dynamic:  []string{"notes.main"},
		Provides: Provides{Slots: []string{"notes.store"}},
		Contributes: []Contribution{
			{Slot: "kernel.root", View: "notes.main"},
		},
		Capabilities: []string{"fs.read", "fs.write", "audit.append"},
		Views: map[string]*Node{
			"notes.main": {
				ID:   "notes.main",
				Kind: "shell",
				Children: []*Node{
					{ID: "notes.fallback", Kind: "text",
						Text: map[string]string{"en": "Notes", "zh": "便签"}},
				},
			},
		},
	}
}

func packageWithCode(t *testing.T, manifest *Manifest, code []byte) *Package {
	t.Helper()
	files := map[string][]byte{manifest.Entry: code}
	data, err := BuildPackage(manifest, files, nil)
	if err != nil {
		t.Fatalf("build %s: %v", manifest.ID, err)
	}
	pkg, err := ParsePackage(data)
	if err != nil {
		t.Fatalf("parse %s: %v", manifest.ID, err)
	}
	return pkg
}

func newDynamicApp(t *testing.T, spec wasmSpec) *App {
	t.Helper()
	app := NewApp("zh")
	app.AllowUnsigned(true)
	code, err := EmitABIModule(spec)
	if err != nil {
		t.Fatalf("emit: %v", err)
	}
	if err := app.Install(packageWithCode(t, dynamicManifest(), code), TrustCommunity); err != nil {
		t.Fatalf("install: %v", err)
	}
	return app
}

// A module that renders from code is asked again on every frame, so the
// manifest view is only a fallback.
func TestCodeRendersTheScreen(t *testing.T) {
	app := newDynamicApp(t, wasmSpec{View: dynamicViewJSON})

	frame := app.Frame()
	if findNode(frame, "notes.title") == nil {
		t.Fatalf("the code view should be on screen:\n%s", RenderFrame(frame, "zh"))
	}
	if findNode(frame, "notes.fallback") != nil {
		t.Fatal("the declarative fallback must not be used while the code works")
	}
}

func TestInvokeReplacesTheScreen(t *testing.T) {
	app := newDynamicApp(t, wasmSpec{View: dynamicViewJSON, Invoke: afterInvokeJSON})

	if _, err := app.Click("notes.add"); err != nil {
		t.Fatalf("invoke: %v", err)
	}
	frame := app.Frame()
	if findNode(frame, "notes.title") == nil {
		t.Fatalf("the view returned by the module should be on screen:\n%s", RenderFrame(frame, "zh"))
	}
	if !strings.Contains(RenderFrame(frame, "zh"), "已保存一条便签") {
		t.Fatalf("the returned view is not the one the module sent:\n%s", RenderFrame(frame, "zh"))
	}
}

// A module whose code cannot load keeps working with its declarative views, and
// the platform says so in the audit log.
func TestBrokenCodeDegradesToDeclarativeViews(t *testing.T) {
	app := NewApp("zh")
	app.AllowUnsigned(true)
	broken := []byte("\x00asm\x01\x00\x00\x00")
	if err := app.Install(packageWithCode(t, dynamicManifest(), broken), TrustCommunity); err != nil {
		t.Fatalf("install: %v", err)
	}

	frame := app.Frame()
	if findNode(frame, "notes.fallback") == nil {
		t.Fatalf("the declarative fallback should take over:\n%s", RenderFrame(frame, "zh"))
	}
	if !strings.Contains(app.AuditReport(), "runtime.failed") {
		t.Fatalf("a failed runtime must be audited:\n%s", app.AuditReport())
	}
}

// The platform is the host: a module that asks for a capability it never
// declared lands in the audit log the user can read.
func TestAppDeniesUndeclaredCapabilities(t *testing.T) {
	manifest := dynamicManifest()
	manifest.Capabilities = []string{"fs.read"}
	app := NewApp("zh")
	app.AllowUnsigned(true)

	code, err := EmitABIModule(wasmSpec{
		View:    dynamicViewJSON,
		Imports: []string{importAuditAppend},
		Calls:   []string{importAuditAppend},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Install(packageWithCode(t, manifest, code), TrustCommunity); err != nil {
		t.Fatal(err)
	}

	app.Frame()
	report := app.AuditReport()
	if !strings.Contains(report, "capability.deny") {
		t.Fatalf("the refusal must reach the platform audit log:\n%s", report)
	}
	if !strings.Contains(report, "audit.append") {
		t.Fatalf("the audit line must name the capability:\n%s", report)
	}
}

func TestDisablingAModuleClosesItsRuntime(t *testing.T) {
	app := newDynamicApp(t, wasmSpec{View: dynamicViewJSON})
	if err := app.Disable("official.app.notes"); err != nil {
		t.Fatal(err)
	}
	if app.kernel != nil && len(app.kernel.runtimes) != 0 {
		t.Fatalf("a disabled module must not keep a runtime: %v", app.kernel.runtimes)
	}
}

// A module that returns something the protocol does not allow loses the frame,
// not the platform: the declared view takes over and the refusal is audited.
func TestInvalidViewFromCodeFallsBackAndIsAudited(t *testing.T) {
	app := newDynamicApp(t, wasmSpec{View: `{"kind":"widget"}`})

	frame := app.Frame()
	if findNode(frame, "notes.fallback") == nil {
		t.Fatalf("an invalid view must fall back to the declared one:\n%s", RenderFrame(frame, "zh"))
	}
	if !strings.Contains(app.AuditReport(), "view.rejected") {
		t.Fatalf("the refused view must be audited:\n%s", app.AuditReport())
	}
}

// Every install rebuilds the kernel, so the instances of the previous one have
// to go with it.
func TestRemountClosesThePreviousRuntimes(t *testing.T) {
	app := newDynamicApp(t, wasmSpec{View: dynamicViewJSON})
	previous := app.kernel
	if err := app.Install(packageOf(t, shellWithViews()), TrustCommunity); err != nil {
		t.Fatal(err)
	}
	if len(previous.runtimes) != 0 {
		t.Fatalf("the replaced kernel still holds %d runtimes", len(previous.runtimes))
	}
	if len(app.kernel.runtimes) != 1 {
		t.Fatalf("the new kernel should hold the notes runtime, holds %d", len(app.kernel.runtimes))
	}
}
