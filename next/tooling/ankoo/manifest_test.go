package main

import (
	"strings"
	"testing"
)

func validManifest() *Manifest {
	return &Manifest{
		ID:        "official.shell.base",
		Version:   "1.0.0",
		ABI:       1,
		Publisher: "AnKoo",
		License:   "MPL-2.0",
		Entry:     "code.wasm",
		Provides: Provides{
			Slots: []string{"shell.menu", "shell.menu.items", "shell.hall"},
		},
		Contributes: []Contribution{
			{Slot: "kernel.root", View: "base.shell"},
		},
		Views: map[string]*Node{
			"base.shell": {ID: "base.shell", Kind: "shell"},
		},
	}
}

func TestValidateAcceptsWellFormedManifest(t *testing.T) {
	if issues := validManifest().Validate(); len(issues) != 0 {
		t.Fatalf("expected no issues, got %v", issues)
	}
}

func TestValidateReportsEveryProblem(t *testing.T) {
	manifest := &Manifest{
		ID:      "Official_Shell",
		Version: "1.0",
		ABI:     0,
		License: "",
		Entry:   "../escape.wasm",
		Provides: Provides{
			Slots: []string{"kernel.root", "shell.menu", "shell.menu"},
		},
		Contributes: []Contribution{
			{Slot: "shell.menu.items", View: "music.entry"},
			{Slot: "shell.menu.items", View: "music.entry"},
			{Slot: "shell.menu.items", Label: map[string]string{"zh_CN": "音乐"}},
		},
		Capabilities: []string{"audio.play", "audio.play", "Not A Capability"},
	}

	issues := strings.Join(manifest.Validate(), "\n")
	for _, want := range []string{
		"id \"Official_Shell\"",
		"version \"1.0\"",
		"abi must be >= 1",
		"license is required",
		"entry: \"../escape.wasm\"",
		"owned by the kernel",
		"\"shell.menu\" is declared twice",
		"already contributes",
		"label language \"zh_CN\"",
		"requested twice",
		"Not A Capability",
	} {
		if !strings.Contains(issues, want) {
			t.Errorf("expected an issue mentioning %q, got:\n%s", want, issues)
		}
	}
}

func TestValidateRejectsKernelSlotAsProvider(t *testing.T) {
	manifest := validManifest()
	manifest.Provides.Slots = []string{"kernel.theme"}
	manifest.Contributes = nil

	issues := strings.Join(manifest.Validate(), "\n")
	if !strings.Contains(issues, "owned by the kernel") {
		t.Fatalf("expected the kernel slot to be rejected, got:\n%s", issues)
	}
}

func TestValidateRejectsEmptyModule(t *testing.T) {
	manifest := validManifest()
	manifest.Provides = Provides{}
	manifest.Contributes = nil

	issues := strings.Join(manifest.Validate(), "\n")
	if !strings.Contains(issues, "module does nothing") {
		t.Fatalf("expected an empty module to be rejected, got:\n%s", issues)
	}
}

func TestValidateRejectsContributionWithoutView(t *testing.T) {
	manifest := validManifest()
	manifest.Contributes = []Contribution{
		{Slot: "kernel.root", View: "base.missing"},
	}

	issues := strings.Join(manifest.Validate(), "\n")
	if !strings.Contains(issues, `view "base.missing" is not defined`) {
		t.Fatalf("expected a dangling view reference to be rejected, got:\n%s", issues)
	}
}

func TestValidateRejectsBrokenViewTree(t *testing.T) {
	manifest := validManifest()
	manifest.Views["base.shell"] = &Node{
		ID:   "base.shell",
		Kind: "shell",
		Children: []*Node{
			{Kind: "slot", Slot: "not-dotted"},
			{Kind: "widget"},
			{Kind: "button", Action: &Action{Type: "navigate", Target: "has space"}},
			{Kind: "text", Text: map[string]string{"zh_CN": "x"}},
		},
	}

	issues := strings.Join(manifest.Validate(), "\n")
	for _, want := range []string{
		"needs a dotted slot name",
		`unknown kind "widget"`,
		"navigate needs a view target",
		`text language "zh_CN"`,
	} {
		if !strings.Contains(issues, want) {
			t.Errorf("expected an issue mentioning %q, got:\n%s", want, issues)
		}
	}
}

func TestValidateRejectsWasmRuntimeWithoutEntry(t *testing.T) {
	manifest := validManifest()
	manifest.Runtime = "wasm"
	manifest.Entry = ""

	issues := strings.Join(manifest.Validate(), "\n")
	if !strings.Contains(issues, "runtime wasm needs an entry") {
		t.Fatalf("expected a missing entry to be rejected, got:\n%s", issues)
	}
}

func TestValidateRejectsUnknownRuntime(t *testing.T) {
	manifest := validManifest()
	manifest.Runtime = "jvm"

	issues := strings.Join(manifest.Validate(), "\n")
	if !strings.Contains(issues, `runtime "jvm" is unknown`) {
		t.Fatalf("expected an unknown runtime to be rejected, got:\n%s", issues)
	}
}

// A view drawn by code always keeps a declarative fallback, so a module whose
// binary cannot load still has something to draw.
func TestValidateRejectsDynamicViewWithoutFallback(t *testing.T) {
	manifest := validManifest()
	manifest.Runtime = "wasm"
	manifest.Dynamic = []string{"base.unknown"}

	issues := strings.Join(manifest.Validate(), "\n")
	if !strings.Contains(issues, `"base.unknown" needs a declarative fallback`) {
		t.Fatalf("expected a dynamic view without a fallback to be rejected, got:\n%s", issues)
	}
}

func TestValidateRejectsDynamicViewsOnADeclarativeModule(t *testing.T) {
	manifest := validManifest()
	manifest.Dynamic = []string{"base.shell"}

	issues := strings.Join(manifest.Validate(), "\n")
	if !strings.Contains(issues, "dynamicViews needs runtime") {
		t.Fatalf("expected dynamicViews without runtime to be rejected, got:\n%s", issues)
	}
}
