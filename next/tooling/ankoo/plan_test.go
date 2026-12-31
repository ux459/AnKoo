package main

import (
	"strings"
	"testing"
)

func shellModule() Module {
	return Module{
		Source:   "bundled:official.shell.base.ankoo",
		Signed:   true,
		Official: true,
		Manifest: &Manifest{
			ID:      "official.shell.base",
			Version: "1.0.0",
			ABI:     1,
			License: "MPL-2.0",
			Entry:   "code.wasm",
			Provides: Provides{
				Slots: []string{"shell.menu", "shell.menu.items", "shell.hall"},
			},
			Contributes: []Contribution{
				{Slot: "kernel.root", View: "base.shell"},
			},
		},
	}
}

func musicModule() Module {
	return Module{
		Source:   "market:official.app.music.ankoo",
		Signed:   true,
		Official: true,
		Manifest: &Manifest{
			ID:      "official.app.music",
			Version: "1.0.0",
			ABI:     1,
			License: "MPL-2.0",
			Entry:   "code.wasm",
			Requires: []Requirement{
				{Slot: "shell.menu.items", Reason: "the hamburger menu must exist"},
			},
			Contributes: []Contribution{
				{Slot: "shell.menu.items", View: "music.menuEntry", Order: 20,
					Label: map[string]string{"en": "Music", "zh": "音乐"}},
				{Slot: "shell.hall", View: "music.hallCard", Order: 30},
			},
			Capabilities: []string{"audio.play", "fs.read:music-library"},
		},
	}
}

// This is the acceptance scenario from the product brief: install the shell,
// the hamburger menu and the hall appear; then install music and the menu grows
// an entry labelled Music.
func TestShellThenMusicFillsTheMenu(t *testing.T) {
	resolution, err := Resolve([]Module{shellModule(), musicModule()})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}

	if got, want := strings.Join(resolution.Order, ","), "official.shell.base,official.app.music"; got != want {
		t.Fatalf("load order = %s, want %s", got, want)
	}
	if resolution.Degraded {
		t.Fatal("a mounted shell must not leave the platform degraded")
	}
	if len(resolution.Pending) != 0 {
		t.Fatalf("nothing should be pending, got %v", resolution.Pending)
	}

	entries := resolution.Slots["shell.menu.items"]
	if len(entries) != 1 {
		t.Fatalf("expected one menu item, got %d", len(entries))
	}
	if entries[0].Owner != "official.app.music" || entries[0].View != "music.menuEntry" {
		t.Fatalf("unexpected menu item %+v", entries[0])
	}
	if entries[0].Label["zh"] != "音乐" {
		t.Fatalf("menu label must stay localisable, got %v", entries[0].Label)
	}
}

// Music installed before the shell: the entry must wait, never crash and never
// disappear.
func TestMusicWithoutShellGoesPendingAndDegrades(t *testing.T) {
	resolution, err := Resolve([]Module{musicModule()})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if !resolution.Degraded {
		t.Fatal("no module claims kernel.root, the fallback shell must take over")
	}
	if len(resolution.Pending) != 2 {
		t.Fatalf("expected both contributions to wait, got %d", len(resolution.Pending))
	}
	if len(resolution.Missing) != 1 {
		t.Fatalf("expected one unmet requirement, got %d", len(resolution.Missing))
	}
}

// Uninstalling the shell must hand every orphaned entry back to the pending
// queue instead of dropping it.
func TestShellUninstallReturnsContributionsToPending(t *testing.T) {
	before, err := Resolve([]Module{shellModule(), musicModule()})
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Slots["shell.menu.items"]) != 1 {
		t.Fatal("precondition: the menu entry should be mounted")
	}

	after, err := Resolve([]Module{musicModule()})
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Slots["shell.menu.items"]) != 0 {
		t.Fatal("the orphaned slot must no longer be rendered")
	}
	if len(after.Pending) != 2 {
		t.Fatalf("expected the entries to survive as pending, got %d", len(after.Pending))
	}
}

// A service dependency must order the load plan even when the provider sorts
// after the consumer alphabetically.
func TestServiceDependencyOrdersThePlan(t *testing.T) {
	ide := Module{Manifest: &Manifest{
		ID:       "official.ide",
		Version:  "1.0.0",
		ABI:      1,
		License:  "MPL-2.0",
		Entry:    "code.wasm",
		Provides: Provides{Services: []string{"workspace.files"}},
		Contributes: []Contribution{
			{Slot: "kernel.root", View: "ide.shell"},
		},
	}}
	team := Module{Manifest: &Manifest{
		ID:      "official.agent.team",
		Version: "1.0.0",
		ABI:     1,
		License: "MPL-2.0",
		Entry:   "code.wasm",
		Requires: []Requirement{
			{Service: "workspace.files"},
		},
		Contributes: []Contribution{
			{Slot: "kernel.overlay", View: "team.panel"},
		},
	}}

	resolution, err := Resolve([]Module{team, ide})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if got, want := strings.Join(resolution.Order, ","), "official.ide,official.agent.team"; got != want {
		t.Fatalf("load order = %s, want %s", got, want)
	}
}

func TestDuplicateSlotProvidersConflict(t *testing.T) {
	second := shellModule()
	second.Manifest.ID = "thirdparty.shell.other"

	resolution, err := Resolve([]Module{shellModule(), second})
	if err == nil {
		t.Fatal("expected two providers of shell.menu to conflict")
	}
	if len(resolution.Conflicts) != 3 {
		t.Fatalf("expected one conflict per duplicated slot, got %v", resolution.Conflicts)
	}
}

func TestDependencyCycleIsRejected(t *testing.T) {
	first := Module{Manifest: &Manifest{
		ID: "a.one", Version: "1.0.0", ABI: 1, License: "MPL-2.0", Entry: "code.wasm",
		Provides:    Provides{Slots: []string{"a.only"}},
		Requires:    []Requirement{{Slot: "b.only"}},
		Contributes: []Contribution{{Slot: "kernel.root", View: "a.shell"}},
	}}
	second := Module{Manifest: &Manifest{
		ID: "b.two", Version: "1.0.0", ABI: 1, License: "MPL-2.0", Entry: "code.wasm",
		Provides:    Provides{Slots: []string{"b.only"}},
		Requires:    []Requirement{{Slot: "a.only"}},
		Contributes: []Contribution{{Slot: "kernel.overlay", View: "b.panel"}},
	}}

	resolution, err := Resolve([]Module{first, second})
	if err == nil {
		t.Fatal("expected a dependency cycle to fail resolution")
	}
	if !strings.Contains(resolution.Render(), "cycle") {
		t.Fatalf("the plan should report the cycle:\n%s", resolution.Render())
	}
}

func TestRenderShowsTheMenuTheUserSees(t *testing.T) {
	resolution, err := Resolve([]Module{shellModule(), musicModule()})
	if err != nil {
		t.Fatal(err)
	}
	rendered := resolution.Render()
	for _, want := range []string{"official.shell.base -> official.app.music", "music.menuEntry", "音乐"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("plan output is missing %q:\n%s", want, rendered)
		}
	}
}
