package main

import (
	"strings"
	"testing"
)

func textNode(text map[string]string) *Node {
	return &Node{Kind: "text", Text: text}
}

func shellWithViews() Module {
	return Module{
		Source: "bundled:official.shell.base.ankoo",
		Signed: true,
		Manifest: &Manifest{
			ID:      "official.shell.base",
			Version: "1.0.0",
			ABI:     1,
			License: "MPL-2.0",
			Entry:   "code.wasm",
			Provides: Provides{
				Slots: []string{"shell.menu.items", "shell.hall"},
			},
			Contributes: []Contribution{{Slot: "kernel.root", View: "base.shell"}},
			Views: map[string]*Node{
				"base.shell": {
					ID:   "base.shell",
					Kind: "shell",
					Children: []*Node{
						{ID: "base.hamburger", Kind: "button",
							Text:   map[string]string{"en": "Menu", "zh": "菜单"},
							Action: &Action{Type: "toggle", Target: "base.menu"}},
						{ID: "base.menu", Kind: "column", Collapsed: true, Children: []*Node{
							{Kind: "slot", Slot: "shell.menu.items"},
						}},
						{ID: "base.hall", Kind: "stack", Children: []*Node{
							{Kind: "slot", Slot: "shell.hall"},
						}},
					},
				},
			},
		},
	}
}

func musicWithViews() Module {
	return Module{
		Source: "market:official.app.music.ankoo",
		Signed: true,
		Manifest: &Manifest{
			ID:       "official.app.music",
			Version:  "1.0.0",
			ABI:      1,
			License:  "MPL-2.0",
			Entry:    "code.wasm",
			Requires: []Requirement{{Slot: "shell.menu.items"}},
			Contributes: []Contribution{
				{Slot: "shell.menu.items", View: "music.menuEntry", Order: 20},
				{Slot: "shell.hall", View: "music.hallCard", Order: 30},
			},
			Views: map[string]*Node{
				"music.menuEntry": {ID: "music.menuEntry", Kind: "button",
					Text:   map[string]string{"en": "Music", "zh": "音乐"},
					Action: &Action{Type: "navigate", Target: "music.main"}},
				"music.hallCard": {ID: "music.hallCard", Kind: "card",
					Children: []*Node{textNode(map[string]string{"en": "Music library", "zh": "音乐库"})}},
				"music.main": {ID: "music.main", Kind: "shell", Children: []*Node{
					{ID: "music.back", Kind: "button",
						Text:   map[string]string{"en": "Back", "zh": "返回"},
						Action: &Action{Type: "back"}},
					{ID: "music.heading", Kind: "text",
						Text: map[string]string{"en": "Music", "zh": "音乐"}},
				}},
			},
		},
	}
}

func ideWithViews() Module {
	return Module{
		Manifest: &Manifest{
			ID:       "official.ide",
			Version:  "1.0.0",
			ABI:      1,
			License:  "MPL-2.0",
			Entry:    "code.wasm",
			Provides: Provides{Services: []string{"workspace.files", "editor.buffer"}},
			Contributes: []Contribution{
				{Slot: "shell.menu.items", View: "ide.menuEntry", Order: 10},
			},
			Views: map[string]*Node{
				"ide.menuEntry": {ID: "ide.menuEntry", Kind: "button",
					Text: map[string]string{"en": "Code", "zh": "代码"}},
			},
		},
	}
}

func teamWithViews() Module {
	return Module{
		Manifest: &Manifest{
			ID:      "official.agent.team",
			Version: "1.0.0",
			ABI:     1,
			License: "MPL-2.0",
			Entry:   "code.wasm",
			Requires: []Requirement{
				{Service: "workspace.files"},
				{Service: "editor.buffer"},
				{Slot: "shell.hall"},
			},
			Contributes: []Contribution{
				{Slot: "kernel.overlay", View: "team.panel", Order: 5},
				{Slot: "shell.menu.items", View: "team.menuEntry", Order: 40},
			},
			Views: map[string]*Node{
				"team.panel": {ID: "team.panel", Kind: "card", Children: []*Node{
					{ID: "team.run", Kind: "button",
						Text:   map[string]string{"en": "Run tests", "zh": "运行测试"},
						Action: &Action{Type: "approval", Target: "proc.spawn: npm test"}},
				}},
				"team.menuEntry": {ID: "team.menuEntry", Kind: "button",
					Text: map[string]string{"en": "Agent Team", "zh": "智能体团队"}},
			},
		},
	}
}

// The product brief: open AnKoo, tap the hamburger, the menu appears, installed
// apps are listed inside it.
func TestHamburgerRevealsInstalledApps(t *testing.T) {
	kernel, err := NewKernel([]Module{shellWithViews(), musicWithViews()}, "zh")
	if err != nil {
		t.Fatalf("mount: %v", err)
	}

	if findNode(kernel.Frame(), "music.menuEntry") != nil {
		t.Fatal("the menu must start collapsed")
	}
	if _, err := kernel.Click("base.hamburger"); err != nil {
		t.Fatalf("click hamburger: %v", err)
	}

	frame := kernel.Frame()
	entry := findNode(frame, "music.menuEntry")
	if entry == nil {
		t.Fatalf("after tapping the hamburger the menu must list Music:\n%s", RenderFrame(frame, "zh"))
	}
	if got := nodeText(entry, "zh"); got != "音乐" {
		t.Fatalf("menu label = %q, want 音乐", got)
	}
}

func TestMenuEntryOpensTheAppAndBackReturns(t *testing.T) {
	kernel, err := NewKernel([]Module{shellWithViews(), musicWithViews()}, "zh")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := kernel.Click("base.hamburger"); err != nil {
		t.Fatal(err)
	}
	if _, err := kernel.Click("music.menuEntry"); err != nil {
		t.Fatalf("open music: %v", err)
	}

	frame := kernel.Frame()
	if findNode(frame, "music.heading") == nil {
		t.Fatalf("the music screen should be showing:\n%s", RenderFrame(frame, "zh"))
	}
	if !strings.Contains(kernel.Status(), "official.app.music") {
		t.Fatalf("status should name the screen owner:\n%s", kernel.Status())
	}

	if _, err := kernel.Click("music.back"); err != nil {
		t.Fatalf("go back: %v", err)
	}
	if findNode(kernel.Frame(), "base.hamburger") == nil {
		t.Fatal("going back must restore the shell")
	}
}

func TestFallbackShellOpensTheMarket(t *testing.T) {
	kernel, err := NewKernel([]Module{musicWithViews()}, "zh")
	if err != nil {
		t.Fatalf("mount: %v", err)
	}
	frame := kernel.Frame()
	if findNode(frame, "kernel.fallback.market") == nil {
		t.Fatalf("an empty install must still offer the market:\n%s", RenderFrame(frame, "zh"))
	}
	if _, err := kernel.Click("kernel.fallback.market"); err != nil {
		t.Fatal(err)
	}
	if got := kernel.Invocations(); len(got) != 1 || got[0] != "market.open" {
		t.Fatalf("invocations = %v, want [market.open]", got)
	}
	if len(kernel.Pending()) != 2 {
		t.Fatalf("music must wait for the shell, pending = %d", len(kernel.Pending()))
	}
}

// A dangerous action never runs: it becomes an approval and the platform keeps
// rendering exactly as before.
func TestApprovalGateHoldsDangerousActions(t *testing.T) {
	kernel, err := NewKernel([]Module{shellWithViews(), ideWithViews(), teamWithViews()}, "zh")
	if err != nil {
		t.Fatalf("mount: %v", err)
	}
	frame := kernel.Frame()
	if findNode(frame, "team.run") == nil {
		t.Fatalf("the agent team panel should overlay every screen:\n%s", RenderFrame(frame, "zh"))
	}

	before := RenderFrame(frame, "zh")
	if _, err := kernel.Click("team.run"); err != nil {
		t.Fatalf("request approval: %v", err)
	}

	approvals := kernel.Approvals()
	if len(approvals) != 1 || approvals[0].State != "pending" {
		t.Fatalf("expected one pending approval, got %+v", approvals)
	}
	if approvals[0].RequestedBy != "official.agent.team" {
		t.Fatalf("the approval must name the requesting module, got %q", approvals[0].RequestedBy)
	}
	if len(kernel.Invocations()) != 0 {
		t.Fatal("an approval must not invoke anything by itself")
	}
	if after := RenderFrame(kernel.Frame(), "zh"); after != before {
		t.Fatal("requesting approval must not change the frame")
	}
}

func TestBlockedModulesDoNotMount(t *testing.T) {
	// The team needs the IDE services, so without them nothing may appear.
	kernel, err := NewKernel([]Module{shellWithViews(), teamWithViews()}, "zh")
	if err != nil {
		t.Fatalf("mount: %v", err)
	}
	if findNode(kernel.Frame(), "team.run") != nil {
		t.Fatal("a module with unmet requirements must not render")
	}
	if len(kernel.Pending()) == 0 {
		t.Fatal("its contributions should wait, not disappear")
	}
}

func TestClickingUnknownNodeFails(t *testing.T) {
	kernel, err := NewKernel([]Module{shellWithViews()}, "zh")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := kernel.Click("does.not.exist"); err == nil {
		t.Fatal("clicking a missing node must fail")
	}
}

func TestFrameFollowsLocale(t *testing.T) {
	zh, err := NewKernel([]Module{shellWithViews()}, "zh")
	if err != nil {
		t.Fatal(err)
	}
	en, err := NewKernel([]Module{shellWithViews()}, "en")
	if err != nil {
		t.Fatal(err)
	}
	if got := nodeText(findNode(zh.Frame(), "base.hamburger"), "zh"); got != "菜单" {
		t.Fatalf("zh label = %q", got)
	}
	if got := nodeText(findNode(en.Frame(), "base.hamburger"), "en"); got != "Menu" {
		t.Fatalf("en label = %q", got)
	}
}
