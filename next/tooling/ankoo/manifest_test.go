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
