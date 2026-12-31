package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func useRecipeSandbox(t *testing.T) (recipesDir string, targetDir string) {
	t.Helper()
	recipesDir = t.TempDir()
	targetDir = t.TempDir()
	previousRoot := recipeTargetPrefix
	recipeTargetPrefix = targetDir
	t.Cleanup(func() { recipeTargetPrefix = previousRoot })
	return recipesDir, targetDir
}

func writeRecipeFixture(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write recipe fixture: %v", err)
	}
	return path
}

const devToolsRecipe = `# Example recipe
name: dev-tools
version: 1
description: "Toolbox for AnKooOS"
packages:
  - git
  - ripgrep   # inline comment
files:
  - source: dotfiles/bashrc
    target: TARGET/.bashrc
setup:
  - git config --global init.defaultBranch main
start: bash
`

func TestParseRecipe(t *testing.T) {
	value, err := parseRecipe([]byte(devToolsRecipe), "dev-tools.yaml")
	if err != nil {
		t.Fatalf("parse recipe: %v", err)
	}
	if value.Name != "dev-tools" {
		t.Fatalf("name = %q, want dev-tools", value.Name)
	}
	if value.Version != 1 {
		t.Fatalf("version = %d, want 1", value.Version)
	}
	if value.Description != "Toolbox for AnKooOS" {
		t.Fatalf("description = %q", value.Description)
	}
	if len(value.Packages) != 2 || value.Packages[1] != "ripgrep" {
		t.Fatalf("packages = %v", value.Packages)
	}
	if len(value.Files) != 1 || value.Files[0].Source != "dotfiles/bashrc" {
		t.Fatalf("files = %v", value.Files)
	}
	if value.Start != "bash" {
		t.Fatalf("start = %q", value.Start)
	}
}

func TestParseRecipeRejectsUnsupportedDocuments(t *testing.T) {
	cases := map[string]string{
		"unknown key":      "name: demo\nkernel: 6.1\n",
		"duplicate key":    "name: demo\nname: other\n",
		"list before key":  "- git\n",
		"tab indentation":  "name: demo\npackages:\n\t- git\n",
		"bad version":      "name: demo\nversion: latest\n",
		"inline list":      "name: demo\npackages: git\n",
		"bad file mapping": "name: demo\nfiles:\n  - path: x\n",
	}
	for name, document := range cases {
		if _, err := parseRecipe([]byte(document), "demo.yaml"); err == nil {
			t.Fatalf("%s: expected an error", name)
		}
	}
}

func TestValidateRecipe(t *testing.T) {
	recipesDir, targetDir := useRecipeSandbox(t)
	if err := os.MkdirAll(filepath.Join(recipesDir, "dotfiles"), 0o755); err != nil {
		t.Fatalf("create dotfiles: %v", err)
	}
	if err := os.WriteFile(filepath.Join(recipesDir, "dotfiles/bashrc"), []byte("export A=1\n"), 0o644); err != nil {
		t.Fatalf("write dotfile: %v", err)
	}

	valid := strings.ReplaceAll(devToolsRecipe, "TARGET", targetDir)
	value, err := parseRecipe([]byte(valid), "dev-tools.yaml")
	if err != nil {
		t.Fatalf("parse recipe: %v", err)
	}
	if err := validateRecipe(value, recipesDir); err != nil {
		t.Fatalf("valid recipe rejected: %v", err)
	}

	outside := value
	outside.Files = []recipeFile{{Source: "dotfiles/bashrc", Target: "/etc/passwd"}}
	if err := validateRecipe(outside, recipesDir); err == nil {
		t.Fatal("expected a target outside the home directory to fail")
	}

	escaping := value
	escaping.Files = []recipeFile{{Source: "../escape", Target: filepath.Join(targetDir, "x")}}
	if err := validateRecipe(escaping, recipesDir); err == nil {
		t.Fatal("expected a file source outside the recipe directory to fail")
	}

	badName := value
	badName.Name = "Dev Tools"
	if err := validateRecipe(badName, recipesDir); err == nil {
		t.Fatal("expected an invalid name to fail")
	}

	empty := recipe{Name: "empty", Version: 1}
	if err := validateRecipe(empty, recipesDir); err == nil {
		t.Fatal("expected an empty recipe to fail")
	}
}

func TestRecipeLock(t *testing.T) {
	recipesDir, targetDir := useRecipeSandbox(t)
	if err := os.MkdirAll(filepath.Join(recipesDir, "dotfiles"), 0o755); err != nil {
		t.Fatalf("create dotfiles: %v", err)
	}
	content := []byte("export A=1\n")
	if err := os.WriteFile(filepath.Join(recipesDir, "dotfiles/bashrc"), content, 0o644); err != nil {
		t.Fatalf("write dotfile: %v", err)
	}

	statusFile := filepath.Join(t.TempDir(), "status")
	if err := os.WriteFile(statusFile, []byte(
		"Package: git\nStatus: install ok installed\nVersion: 1:2.45.2-1\n\n"+
			"Package: ripgrep\nStatus: deinstall ok config-files\nVersion: 14.1.0-1\n",
	), 0o644); err != nil {
		t.Fatalf("write status: %v", err)
	}
	previousStatus := dpkgStatusPath
	dpkgStatusPath = statusFile
	t.Cleanup(func() { dpkgStatusPath = previousStatus })

	document := strings.ReplaceAll(devToolsRecipe, "TARGET", targetDir)
	value, err := parseRecipe([]byte(document), "dev-tools.yaml")
	if err != nil {
		t.Fatalf("parse recipe: %v", err)
	}
	path := writeRecipeFixture(t, recipesDir, "dev-tools.yaml", document)
	lock, err := buildRecipeLock(value, recipesDir, []byte(document))
	if err != nil {
		t.Fatalf("build lock: %v", err)
	}
	if lock.RecipeSha256 != sha256Hex([]byte(document)) {
		t.Fatalf("recipe digest = %q", lock.RecipeSha256)
	}
	if len(lock.Packages) != 2 || lock.Packages[0].Version != "1:2.45.2-1" {
		t.Fatalf("lock packages = %+v", lock.Packages)
	}
	if lock.Packages[1].Version != "" {
		t.Fatalf("removed package should not be pinned: %+v", lock.Packages[1])
	}
	if len(lock.Files) != 1 || lock.Files[0].Sha256 != sha256Hex(content) {
		t.Fatalf("lock files = %+v", lock.Files)
	}

	if err := writeRecipeLock(path, lock); err != nil {
		t.Fatalf("write lock: %v", err)
	}
	data, err := os.ReadFile(lockPathFor(path))
	if err != nil {
		t.Fatalf("read lock: %v", err)
	}
	var written recipeLock
	if err := json.Unmarshal(data, &written); err != nil {
		t.Fatalf("decode lock: %v", err)
	}
	if written.Schema != lockSchema || written.Recipe != "dev-tools" {
		t.Fatalf("written lock = %+v", written)
	}
}

func TestApplyRecipeCopiesFilesAndRunsSetup(t *testing.T) {
	recipesDir, targetDir := useRecipeSandbox(t)
	service := newServer(t.TempDir(), testToken)
	service.recipesDir = recipesDir

	if err := os.MkdirAll(filepath.Join(recipesDir, "dotfiles"), 0o755); err != nil {
		t.Fatalf("create dotfiles: %v", err)
	}
	if err := os.WriteFile(filepath.Join(recipesDir, "dotfiles/bashrc"), []byte("export A=1\n"), 0o644); err != nil {
		t.Fatalf("write dotfile: %v", err)
	}
	document := strings.ReplaceAll(devToolsRecipe, "TARGET", targetDir)
	document = strings.ReplaceAll(document, "  - git\n  - ripgrep   # inline comment\n", "")
	document = strings.ReplaceAll(document, "  - git config --global init.defaultBranch main\n", "  - echo applied-ankoo\n")
	path := writeRecipeFixture(t, recipesDir, "dev-tools.yaml", document)

	result := service.applyRecipe(path)
	if result.ExitCode != 0 {
		t.Fatalf("apply exit = %d (%s)", result.ExitCode, result.Output)
	}
	for _, want := range []string{"applied-ankoo", "wrote", "locked"} {
		if !strings.Contains(result.Output, want) {
			t.Fatalf("output missing %q: %s", want, result.Output)
		}
	}
	copied, err := os.ReadFile(filepath.Join(targetDir, ".bashrc"))
	if err != nil {
		t.Fatalf("read copied file: %v", err)
	}
	if string(copied) != "export A=1\n" {
		t.Fatalf("copied content = %q", copied)
	}
	if _, err := os.Stat(lockPathFor(path)); err != nil {
		t.Fatalf("lock file missing: %v", err)
	}
}

func TestRecipeEndpointsQueueAnApproval(t *testing.T) {
	recipesDir, targetDir := useRecipeSandbox(t)
	service, server := newTestServerWithState(t)
	service.recipesDir = recipesDir

	document := strings.ReplaceAll(devToolsRecipe, "TARGET", targetDir)
	document = strings.ReplaceAll(document, "  - git\n  - ripgrep   # inline comment\n", "")
	document = strings.ReplaceAll(document, "  - git config --global init.defaultBranch main\n", "  - echo approved-recipe\n")
	if err := os.MkdirAll(filepath.Join(recipesDir, "dotfiles"), 0o755); err != nil {
		t.Fatalf("create dotfiles: %v", err)
	}
	if err := os.WriteFile(filepath.Join(recipesDir, "dotfiles/bashrc"), []byte("export A=1\n"), 0o644); err != nil {
		t.Fatalf("write dotfile: %v", err)
	}
	writeRecipeFixture(t, recipesDir, "dev-tools.yaml", document)

	response, payload := doRequest(t, server, http.MethodGet, "/v1/recipes", testToken, "")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("list status = %d (%s)", response.StatusCode, payload)
	}
	var summaries []recipeSummary
	if err := json.Unmarshal(payload, &summaries); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(summaries) != 1 || summaries[0].Name != "dev-tools" || !summaries[0].Valid {
		t.Fatalf("summaries = %+v", summaries)
	}

	response, payload = doRequest(
		t, server, http.MethodPost, "/v1/recipes/apply", testToken, `{"path":"dev-tools.yaml"}`,
	)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("apply status = %d (%s)", response.StatusCode, payload)
	}
	var queued execResponse
	if err := json.Unmarshal(payload, &queued); err != nil {
		t.Fatalf("decode apply: %v", err)
	}
	if !queued.RequiresApproval || queued.ApprovalID == "" {
		t.Fatalf("apply response = %+v", queued)
	}

	response, payload = doRequest(
		t,
		server,
		http.MethodPost,
		"/v1/approvals/"+queued.ApprovalID,
		testToken,
		`{"approve":true}`,
	)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("decision status = %d (%s)", response.StatusCode, payload)
	}
	var decision approvalDecisionResponse
	if err := json.Unmarshal(payload, &decision); err != nil {
		t.Fatalf("decode decision: %v", err)
	}
	if decision.Status != "executed" || decision.Result == nil {
		t.Fatalf("decision = %+v", decision)
	}
	if decision.Result.ExitCode != 0 {
		t.Fatalf("apply exit = %d (%s)", decision.Result.ExitCode, decision.Result.Output)
	}
	if !strings.Contains(decision.Result.Output, "approved-recipe") {
		t.Fatalf("output = %s", decision.Result.Output)
	}

	response, payload = doRequest(
		t, server, http.MethodGet, "/v1/recipes/export?path=dev-tools.yaml", testToken, "",
	)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("export status = %d (%s)", response.StatusCode, payload)
	}
	var exported recipeExport
	if err := json.Unmarshal(payload, &exported); err != nil {
		t.Fatalf("decode export: %v", err)
	}
	if !strings.Contains(exported.Recipe, "name: dev-tools") || exported.Lock == "" {
		t.Fatalf("export = %+v", exported)
	}
}

func TestRecipeImportValidation(t *testing.T) {
	recipesDir, targetDir := useRecipeSandbox(t)
	service, server := newTestServerWithState(t)
	service.recipesDir = recipesDir

	body, err := json.Marshal(recipeRequest{
		FileName: "imported.yaml",
		Content:  strings.ReplaceAll(devToolsRecipe, "TARGET", targetDir),
	})
	if err != nil {
		t.Fatalf("encode request: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(recipesDir, "dotfiles"), 0o755); err != nil {
		t.Fatalf("create dotfiles: %v", err)
	}
	if err := os.WriteFile(filepath.Join(recipesDir, "dotfiles/bashrc"), []byte("export A=1\n"), 0o644); err != nil {
		t.Fatalf("write dotfile: %v", err)
	}

	response, payload := doRequest(
		t, server, http.MethodPost, "/v1/recipes/import", testToken, string(body),
	)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("import status = %d (%s)", response.StatusCode, payload)
	}
	if _, err := os.Stat(filepath.Join(recipesDir, "imported.yaml")); err != nil {
		t.Fatalf("imported recipe missing: %v", err)
	}

	badBody, err := json.Marshal(recipeRequest{FileName: "../escape.yaml", Content: "name: x\n"})
	if err != nil {
		t.Fatalf("encode request: %v", err)
	}
	response, _ = doRequest(
		t, server, http.MethodPost, "/v1/recipes/import", testToken, string(badBody),
	)
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("unsafe fileName status = %d, want 400", response.StatusCode)
	}

	response, _ = doRequest(
		t, server, http.MethodPost, "/v1/recipes/apply", testToken, `{"path":"missing.yaml"}`,
	)
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("missing recipe status = %d, want 404", response.StatusCode)
	}
}

func TestRecipeLockEndpoint(t *testing.T) {
	recipesDir, targetDir := useRecipeSandbox(t)
	service, server := newTestServerWithState(t)
	service.recipesDir = recipesDir

	if err := os.MkdirAll(filepath.Join(recipesDir, "dotfiles"), 0o755); err != nil {
		t.Fatalf("create dotfiles: %v", err)
	}
	if err := os.WriteFile(filepath.Join(recipesDir, "dotfiles/bashrc"), []byte("export A=1\n"), 0o644); err != nil {
		t.Fatalf("write dotfile: %v", err)
	}
	writeRecipeFixture(t, recipesDir, "dev-tools.yaml", strings.ReplaceAll(devToolsRecipe, "TARGET", targetDir))

	response, payload := doRequest(
		t, server, http.MethodPost, "/v1/recipes/lock", testToken, `{"path":"dev-tools.yaml"}`,
	)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("lock status = %d (%s)", response.StatusCode, payload)
	}
	var lock recipeLock
	if err := json.Unmarshal(payload, &lock); err != nil {
		t.Fatalf("decode lock: %v", err)
	}
	if lock.Recipe != "dev-tools" || lock.Schema != lockSchema {
		t.Fatalf("lock = %+v", lock)
	}
}
