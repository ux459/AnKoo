package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	recipeRequestLimit = 128 * 1024
	recipeApplyReason  = "recipe application installs packages and runs setup commands"
)

type recipeRequest struct {
	Path     string `json:"path"`
	FileName string `json:"fileName"`
	Content  string `json:"content"`
}

type recipeExport struct {
	Path   string `json:"path"`
	Recipe string `json:"recipe"`
	Lock   string `json:"lock,omitempty"`
}

func (s *server) handleRecipes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	summaries, err := s.listRecipes()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, summaries)
}

func (s *server) handleRecipe(w http.ResponseWriter, r *http.Request) {
	action := strings.TrimPrefix(r.URL.Path, "/v1/recipes/")
	switch {
	case action == "import" && r.Method == http.MethodPost:
		s.handleRecipeImport(w, r)
	case action == "lock" && r.Method == http.MethodPost:
		s.handleRecipeLock(w, r)
	case action == "apply" && r.Method == http.MethodPost:
		s.handleRecipeApply(w, r)
	case action == "export" && r.Method == http.MethodGet:
		s.handleRecipeExport(w, r)
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown recipe action"})
	}
}

func (s *server) handleRecipeImport(w http.ResponseWriter, r *http.Request) {
	request, ok := decodeRecipeRequest(w, r)
	if !ok {
		return
	}
	if !recipeFilePattern.MatchString(request.FileName) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "fileName must be a .yaml or .yml file using a-z, 0-9, dot, dash or underscore",
		})
		return
	}
	raw := []byte(request.Content)
	value, err := parseRecipe(raw, request.FileName)
	if err == nil {
		err = validateRecipe(value, s.recipesDir)
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := os.MkdirAll(s.recipesDir, 0o755); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	path := filepath.Join(s.recipesDir, request.FileName)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, summarizeRecipe(path, value, nil))
}

func (s *server) handleRecipeLock(w http.ResponseWriter, r *http.Request) {
	request, ok := decodeRecipeRequest(w, r)
	if !ok {
		return
	}
	path, raw, value, ok := s.loadRecipe(w, request.Path)
	if !ok {
		return
	}
	lock, err := buildRecipeLock(value, filepath.Dir(path), raw)
	if err == nil {
		err = writeRecipeLock(path, lock)
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, lock)
}

func (s *server) handleRecipeApply(w http.ResponseWriter, r *http.Request) {
	request, ok := decodeRecipeRequest(w, r)
	if !ok {
		return
	}
	path, _, value, ok := s.loadRecipe(w, request.Path)
	if !ok {
		return
	}

	started := time.Now()
	command := fmt.Sprintf("apply recipe %q (%d packages, %d setup commands)",
		value.Name, len(value.Packages), len(value.Setup))
	approval := s.addApproval(command, filepath.Dir(path), recipeApplyReason, "recipe", path)
	s.record(auditEntry{
		Time:       time.Now().UTC().Format(time.RFC3339Nano),
		Action:     "recipe",
		Command:    command,
		Decision:   "requires_approval",
		ApprovalID: approval.ID,
		DurationMs: time.Since(started).Milliseconds(),
	})
	writeJSON(w, http.StatusOK, execResponse{
		RequiresApproval: true,
		ApprovalID:       approval.ID,
		Reason:           recipeApplyReason,
		ExitCode:         -1,
		DurationMs:       time.Since(started).Milliseconds(),
	})
}

func (s *server) handleRecipeExport(w http.ResponseWriter, r *http.Request) {
	path, raw, _, ok := s.loadRecipe(w, r.URL.Query().Get("path"))
	if !ok {
		return
	}
	export := recipeExport{Path: path, Recipe: string(raw)}
	if lock, err := os.ReadFile(lockPathFor(path)); err == nil {
		export.Lock = string(lock)
	}
	writeJSON(w, http.StatusOK, export)
}

func (s *server) listRecipes() ([]recipeSummary, error) {
	entries, err := os.ReadDir(s.recipesDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []recipeSummary{}, nil
		}
		return nil, err
	}
	summaries := make([]recipeSummary, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !recipeFilePattern.MatchString(entry.Name()) {
			continue
		}
		path := filepath.Join(s.recipesDir, entry.Name())
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		value, err := parseRecipe(raw, entry.Name())
		if err == nil {
			err = validateRecipe(value, s.recipesDir)
		}
		summaries = append(summaries, summarizeRecipe(path, value, err))
	}
	sort.Slice(summaries, func(left, right int) bool {
		return summaries[left].Name < summaries[right].Name
	})
	return summaries, nil
}

func summarizeRecipe(path string, value recipe, parseErr error) recipeSummary {
	summary := recipeSummary{
		Name:     strings.TrimSuffix(strings.TrimSuffix(filepath.Base(path), ".yaml"), ".yml"),
		Path:     path,
		Packages: []string{},
		Valid:    parseErr == nil,
	}
	if parseErr != nil {
		summary.Error = parseErr.Error()
		return summary
	}
	summary.Name = value.Name
	summary.Description = value.Description
	summary.Packages = value.Packages
	summary.Setup = len(value.Setup)
	summary.Files = len(value.Files)
	if _, err := os.Stat(lockPathFor(path)); err == nil {
		summary.Locked = true
	}
	return summary
}

// loadRecipe resolves and validates a recipe, writing the HTTP error itself so
// callers only handle the success path.
func (s *server) loadRecipe(w http.ResponseWriter, requested string) (string, []byte, recipe, bool) {
	path, err := s.resolveRecipePath(requested)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, errRecipeNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return "", nil, recipe{}, false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return "", nil, recipe{}, false
	}
	value, err := parseRecipe(raw, filepath.Base(path))
	if err == nil {
		err = validateRecipe(value, filepath.Dir(path))
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return "", nil, recipe{}, false
	}
	return path, raw, value, true
}

func (s *server) resolveRecipePath(requested string) (string, error) {
	trimmed := strings.TrimSpace(requested)
	if trimmed == "" {
		return "", errors.New("path is required")
	}
	path := trimmed
	if !filepath.IsAbs(path) {
		path = filepath.Join(s.recipesDir, path)
	}
	path = filepath.Clean(path)
	if !recipeFilePattern.MatchString(filepath.Base(path)) {
		return "", errors.New("recipe files must end in .yaml or .yml")
	}
	if !withinDirectory(path, s.recipesDir) {
		return "", fmt.Errorf("recipe must live inside %s", s.recipesDir)
	}
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("%w: %s", errRecipeNotFound, filepath.Base(path))
		}
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("recipe is not a regular file")
	}
	return path, nil
}

func withinDirectory(path, dir string) bool {
	cleaned := filepath.Clean(dir)
	return path != cleaned && strings.HasPrefix(path, cleaned+string(os.PathSeparator))
}

func decodeRecipeRequest(w http.ResponseWriter, r *http.Request) (recipeRequest, bool) {
	var request recipeRequest
	decoder := json.NewDecoder(io.LimitReader(r.Body, recipeRequestLimit))
	if err := decoder.Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return recipeRequest{}, false
	}
	return request, true
}
