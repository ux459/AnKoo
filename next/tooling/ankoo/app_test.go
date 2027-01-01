package main

import (
	"strings"
	"testing"
)

func packageOf(t *testing.T, module Module) *Package {
	t.Helper()
	files := map[string][]byte{"code.wasm": []byte("\x00asm\x01\x00\x00\x00")}
	data, err := BuildPackage(module.Manifest, files, nil)
	if err != nil {
		t.Fatalf("build %s: %v", module.Manifest.ID, err)
	}
	pkg, err := ParsePackage(data)
	if err != nil {
		t.Fatalf("parse %s: %v", module.Manifest.ID, err)
	}
	return pkg
}

func newTestApp(t *testing.T, modules ...Module) *App {
	t.Helper()
	app := NewApp("zh")
	app.AllowUnsigned(true)
	for _, module := range modules {
		if err := app.Install(packageOf(t, module), TrustCommunity); err != nil {
			t.Fatalf("install %s: %v", module.Manifest.ID, err)
		}
	}
	return app
}

func TestFreshPlatformShowsTheFallbackShell(t *testing.T) {
	app := NewApp("zh")
	frame := app.Frame()
	if findNode(frame, "kernel.fallback.market") == nil {
		t.Fatalf("a fresh install must offer the market:\n%s", RenderFrame(frame, "zh"))
	}
}

func TestInstallGrowsTheMenuAndOpensTheApp(t *testing.T) {
	app := newTestApp(t, shellWithViews(), musicWithViews())

	if findNode(app.Frame(), "music.menuEntry") != nil {
		t.Fatal("the menu starts collapsed")
	}
	if _, err := app.Click("base.hamburger"); err != nil {
		t.Fatal(err)
	}
	if findNode(app.Frame(), "music.menuEntry") == nil {
		t.Fatal("installing the music module must add a menu entry")
	}
	if _, err := app.Click("music.menuEntry"); err != nil {
		t.Fatal(err)
	}
	if findNode(app.Frame(), "music.heading") == nil {
		t.Fatal("the music screen should be open")
	}
	if _, err := app.Click("music.back"); err != nil {
		t.Fatal(err)
	}
	if findNode(app.Frame(), "base.hamburger") == nil {
		t.Fatal("back must return to the shell")
	}
}

func TestDisableKeepsContributionsAndData(t *testing.T) {
	app := newTestApp(t, shellWithViews(), musicWithViews())

	if err := app.Disable("official.shell.base"); err != nil {
		t.Fatal(err)
	}
	frame := app.Frame()
	if findNode(frame, "kernel.fallback.market") == nil {
		t.Fatalf("the fallback shell must take over:\n%s", RenderFrame(frame, "zh"))
	}
	if len(app.Pending()) == 0 {
		t.Fatal("music must wait in pending, not disappear")
	}

	if err := app.Enable("official.shell.base"); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Click("base.hamburger"); err != nil {
		t.Fatal(err)
	}
	if findNode(app.Frame(), "music.menuEntry") == nil {
		t.Fatal("re-enabling the shell must restore the menu exactly")
	}
}

func TestUninstallRemovesTheEntry(t *testing.T) {
	app := newTestApp(t, shellWithViews(), musicWithViews())
	if _, err := app.Click("base.hamburger"); err != nil {
		t.Fatal(err)
	}
	if err := app.Uninstall("official.app.music"); err != nil {
		t.Fatal(err)
	}
	if findNode(app.Frame(), "music.menuEntry") != nil {
		t.Fatal("an uninstalled module must leave no trace in the interface")
	}
}

func TestUnsignedModulesNeedAnExplicitOptIn(t *testing.T) {
	app := NewApp("zh")
	pkg := packageOf(t, shellWithViews())
	if err := app.Install(pkg, TrustUnsigned); err == nil {
		t.Fatal("an unsigned module must be refused by default")
	}
	app.AllowUnsigned(true)
	if err := app.Install(pkg, TrustUnsigned); err != nil {
		t.Fatalf("with the opt-in the module should install: %v", err)
	}
}

func TestTeamWaitsForTheIde(t *testing.T) {
	app := newTestApp(t, shellWithViews(), teamWithViews())
	if findNode(app.Frame(), "team.run") != nil {
		t.Fatal("the team cannot mount without the IDE services")
	}

	if err := app.Install(packageOf(t, ideWithViews()), TrustBundled); err != nil {
		t.Fatal(err)
	}
	if findNode(app.Frame(), "team.run") == nil {
		t.Fatal("once the IDE is installed the team must mount by itself")
	}
}

func TestApprovalLifecycleAndAudit(t *testing.T) {
	app := newTestApp(t, shellWithViews(), ideWithViews(), teamWithViews())

	if _, err := app.Click("team.run"); err != nil {
		t.Fatal(err)
	}
	approvals := app.Approvals()
	if len(approvals) != 1 || approvals[0].ID != "ap-1" || approvals[0].State != "pending" {
		t.Fatalf("unexpected approvals: %+v", approvals)
	}
	if err := app.Decide("ap-1", true); err != nil {
		t.Fatal(err)
	}
	if got := app.Approvals()[0].State; got != "approved" {
		t.Fatalf("state = %q, want approved", got)
	}
	if err := app.Decide("ap-1", true); err == nil {
		t.Fatal("an approval must be decidable exactly once")
	}

	audit := app.AuditReport()
	for _, want := range []string{"approval.request", "approval.decide", "approved"} {
		if !strings.Contains(audit, want) {
			t.Fatalf("audit is missing %q:\n%s", want, audit)
		}
	}
}

func TestAuditStepsAreMonotonic(t *testing.T) {
	app := newTestApp(t, shellWithViews(), musicWithViews())
	if _, err := app.Click("base.hamburger"); err != nil {
		t.Fatal(err)
	}
	entries := app.Audit()
	if len(entries) < 3 {
		t.Fatalf("expected at least three entries, got %d", len(entries))
	}
	for index, entry := range entries {
		if entry.Step != index+1 {
			t.Fatalf("audit step %d = %d, want %d", index, entry.Step, index+1)
		}
	}
}

func TestInstalledListIsStableAndOrdered(t *testing.T) {
	app := newTestApp(t, musicWithViews(), shellWithViews())
	modules := app.Installed()
	if len(modules) != 2 {
		t.Fatalf("expected two modules, got %d", len(modules))
	}
	if modules[0].Package.Manifest.ID > modules[1].Package.Manifest.ID {
		t.Fatal("the module store must list modules by id")
	}
}
