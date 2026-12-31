package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Recipes describe a small environment on top of AnKooOS. Version 0 keeps the
// document deliberately narrow: a name, optional package list, files copied
// into the container, setup commands, and a start command. The YAML reader
// below accepts only the subset this layout needs, which keeps the service a
// single static binary with no third-party dependencies.
const (
	recipeMaxBytes     = 64 * 1024
	recipeFileMaxBytes = 1024 * 1024
	recipeMaxPackages  = 64
	recipeMaxFiles     = 32
	recipeMaxSetup     = 32
	lockSchema         = 1
)

var (
	defaultRecipesDir  = "/root/recipes"
	recipeTargetPrefix = "/root"
	dpkgStatusPath     = "/var/lib/dpkg/status"
	applyTimeout       = 10 * time.Minute
	setupTimeout       = 5 * time.Minute
	recipeNamePattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	packageNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9+.:-]*$`)
	recipeFilePattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*\.ya?ml$`)
	recipeKeyPattern   = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	errRecipeNotFound  = errors.New("recipe not found")
	errRecipeInvalid   = errors.New("recipe is invalid")
)

type recipe struct {
	Name        string
	Version     int
	Description string
	Rootfs      string
	Packages    []string
	Files       []recipeFile
	Setup       []string
	Start       string
}

type recipeFile struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

type recipeSummary struct {
	Name        string   `json:"name"`
	Path        string   `json:"path"`
	Description string   `json:"description,omitempty"`
	Packages    []string `json:"packages"`
	Setup       int      `json:"setup"`
	Files       int      `json:"files"`
	Locked      bool     `json:"locked"`
	Valid       bool     `json:"valid"`
	Error       string   `json:"error,omitempty"`
}

type recipeLock struct {
	Schema       int           `json:"schema"`
	Recipe       string        `json:"recipe"`
	RecipeSha256 string        `json:"recipeSha256"`
	GeneratedAt  string        `json:"generatedAt"`
	Rootfs       string        `json:"rootfs,omitempty"`
	Arch         string        `json:"arch"`
	Start        string        `json:"start,omitempty"`
	Packages     []lockPackage `json:"packages"`
	Files        []lockFile    `json:"files"`
}

type lockPackage struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

type lockFile struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Sha256 string `json:"sha256"`
}

// parseRecipe reads the YAML subset used by recipes: top-level scalar keys and
// block lists of scalars or `source:`/`target:` mappings. Anything else is
// rejected with a line number so a typo never silently changes an environment.
func parseRecipe(data []byte, name string) (recipe, error) {
	if len(data) > recipeMaxBytes {
		return recipe{}, fmt.Errorf("recipe is larger than %d KiB", recipeMaxBytes/1024)
	}
	var result recipe
	result.Version = 1
	seen := make(map[string]bool)
	section := ""
	fileIndex := -1

	for number, raw := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		location := fmt.Sprintf("%s:%d", name, number+1)
		content := stripRecipeComment(raw)
		trimmed := strings.TrimSpace(content)
		if trimmed == "" {
			continue
		}

		leading := content[:len(content)-len(strings.TrimLeft(content, " \t"))]
		if strings.Contains(leading, "\t") {
			return recipe{}, fmt.Errorf("%s: use spaces for indentation", location)
		}
		indent := len(leading)

		if indent == 0 {
			if strings.HasPrefix(trimmed, "- ") {
				return recipe{}, fmt.Errorf("%s: list items need a section key", location)
			}
			key, value, ok := splitRecipeKey(trimmed)
			if !ok {
				return recipe{}, fmt.Errorf("%s: expected key: value", location)
			}
			if seen[key] {
				return recipe{}, fmt.Errorf("%s: duplicate key %q", location, key)
			}
			seen[key] = true
			switch key {
			case "name":
				result.Name = unquoteScalar(value)
			case "version":
				parsed, err := strconv.Atoi(unquoteScalar(value))
				if err != nil {
					return recipe{}, fmt.Errorf("%s: version must be a number", location)
				}
				result.Version = parsed
			case "description":
				result.Description = unquoteScalar(value)
			case "rootfs":
				result.Rootfs = unquoteScalar(value)
			case "start":
				result.Start = unquoteScalar(value)
			case "packages", "files", "setup":
				if value != "" {
					return recipe{}, fmt.Errorf("%s: %s must be a list", location, key)
				}
				section = key
				fileIndex = -1
			default:
				return recipe{}, fmt.Errorf("%s: unknown key %q", location, key)
			}
			continue
		}

		if section == "" {
			return recipe{}, fmt.Errorf("%s: unexpected indentation", location)
		}
		if !strings.HasPrefix(trimmed, "- ") {
			if section == "files" && fileIndex >= 0 {
				key, value, ok := splitRecipeKey(trimmed)
				if ok && key == "target" {
					result.Files[fileIndex].Target = unquoteScalar(value)
					continue
				}
			}
			return recipe{}, fmt.Errorf("%s: expected a list item", location)
		}

		item := strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))
		switch section {
		case "packages":
			if item == "" {
				return recipe{}, fmt.Errorf("%s: empty package name", location)
			}
			result.Packages = append(result.Packages, unquoteScalar(item))
		case "setup":
			if item == "" {
				return recipe{}, fmt.Errorf("%s: empty setup command", location)
			}
			result.Setup = append(result.Setup, unquoteScalar(item))
		case "files":
			entry := recipeFile{}
			if item != "" {
				key, value, ok := splitRecipeKey(item)
				if !ok {
					return recipe{}, fmt.Errorf("%s: file entries use source: and target:", location)
				}
				switch key {
				case "source":
					entry.Source = unquoteScalar(value)
				case "target":
					entry.Target = unquoteScalar(value)
				default:
					return recipe{}, fmt.Errorf("%s: unknown file key %q", location, key)
				}
			}
			result.Files = append(result.Files, entry)
			fileIndex = len(result.Files) - 1
		}
	}
	return result, nil
}

func stripRecipeComment(line string) string {
	var quoted byte
	for index := 0; index < len(line); index++ {
		char := line[index]
		if quoted != 0 {
			if char == quoted {
				quoted = 0
			}
			continue
		}
		switch char {
		case '\'', '"':
			quoted = char
		case '#':
			if index == 0 || line[index-1] == ' ' || line[index-1] == '\t' {
				return line[:index]
			}
		}
	}
	return line
}

func splitRecipeKey(line string) (string, string, bool) {
	var quoted byte
	for index := 0; index < len(line); index++ {
		char := line[index]
		if quoted != 0 {
			if char == quoted {
				quoted = 0
			}
			continue
		}
		switch char {
		case '\'', '"':
			quoted = char
		case ':':
			key := strings.TrimSpace(line[:index])
			if !recipeKeyPattern.MatchString(key) {
				return "", "", false
			}
			return key, strings.TrimSpace(line[index+1:]), true
		}
	}
	return "", "", false
}

func unquoteScalar(value string) string {
	if len(value) >= 2 {
		first, last := value[0], value[len(value)-1]
		if (first == '"' && last == '"') || (first == '\'' && last == '\'') {
			return value[1 : len(value)-1]
		}
	}
	return value
}

func validateRecipe(value recipe, dir string) error {
	if !recipeNamePattern.MatchString(value.Name) {
		return fmt.Errorf("%w: name must use 1-40 characters of a-z, 0-9 or -", errRecipeInvalid)
	}
	if value.Version < 1 {
		return fmt.Errorf("%w: version must be at least 1", errRecipeInvalid)
	}
	if len(value.Description) > 200 {
		return fmt.Errorf("%w: description is longer than 200 characters", errRecipeInvalid)
	}
	if len(value.Packages) > recipeMaxPackages {
		return fmt.Errorf("%w: at most %d packages are supported", errRecipeInvalid, recipeMaxPackages)
	}
	seenPackages := make(map[string]bool, len(value.Packages))
	for _, name := range value.Packages {
		if !packageNamePattern.MatchString(name) {
			return fmt.Errorf("%w: invalid package name %q", errRecipeInvalid, name)
		}
		if seenPackages[name] {
			return fmt.Errorf("%w: duplicate package %q", errRecipeInvalid, name)
		}
		seenPackages[name] = true
	}
	if len(value.Files) > recipeMaxFiles {
		return fmt.Errorf("%w: at most %d files are supported", errRecipeInvalid, recipeMaxFiles)
	}
	for _, file := range value.Files {
		if file.Source == "" {
			return fmt.Errorf("%w: every file entry needs a source", errRecipeInvalid)
		}
		if filepath.IsAbs(file.Source) {
			return fmt.Errorf("%w: file source %q must be relative", errRecipeInvalid, file.Source)
		}
		source := filepath.Clean(file.Source)
		if source == "." || strings.HasPrefix(source, "..") {
			return fmt.Errorf("%w: file source %q must stay inside the recipe directory", errRecipeInvalid, file.Source)
		}
		info, err := os.Lstat(filepath.Join(dir, source))
		if err != nil {
			return fmt.Errorf("%w: file source %q: %v", errRecipeInvalid, file.Source, err)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%w: file source %q must be a regular file", errRecipeInvalid, file.Source)
		}
		if info.Size() > recipeFileMaxBytes {
			return fmt.Errorf("%w: file source %q is larger than 1 MiB", errRecipeInvalid, file.Source)
		}
		if !validRecipeTarget(file.Target) {
			return fmt.Errorf(
				"%w: file target %q must be an absolute path inside %s",
				errRecipeInvalid, file.Target, recipeTargetPrefix,
			)
		}
	}
	if len(value.Setup) > recipeMaxSetup {
		return fmt.Errorf("%w: at most %d setup commands are supported", errRecipeInvalid, recipeMaxSetup)
	}
	for _, command := range value.Setup {
		if strings.TrimSpace(command) == "" {
			return fmt.Errorf("%w: setup commands cannot be empty", errRecipeInvalid)
		}
		if len(command) > 2048 {
			return fmt.Errorf("%w: setup commands are limited to 2 KiB", errRecipeInvalid)
		}
	}
	if len(value.Start) > 512 {
		return fmt.Errorf("%w: start command is longer than 512 characters", errRecipeInvalid)
	}
	if len(value.Packages) == 0 && len(value.Files) == 0 && len(value.Setup) == 0 {
		return fmt.Errorf("%w: the recipe has nothing to apply", errRecipeInvalid)
	}
	return nil
}

func validRecipeTarget(target string) bool {
	if !filepath.IsAbs(target) {
		return false
	}
	cleaned := filepath.Clean(target)
	prefix := filepath.Clean(recipeTargetPrefix)
	if cleaned == prefix {
		return false
	}
	return strings.HasPrefix(cleaned, prefix+string(os.PathSeparator))
}

func buildRecipeLock(value recipe, dir string, raw []byte) (recipeLock, error) {
	lock := recipeLock{
		Schema:       lockSchema,
		Recipe:       value.Name,
		RecipeSha256: sha256Hex(raw),
		GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
		Rootfs:       readRootfsVersion(),
		Arch:         runtime.GOARCH,
		Start:        value.Start,
		Packages:     []lockPackage{},
		Files:        []lockFile{},
	}
	installed := installedPackageVersions(dpkgStatusPath)
	for _, name := range value.Packages {
		lock.Packages = append(lock.Packages, lockPackage{Name: name, Version: installed[name]})
	}
	for _, file := range value.Files {
		data, err := os.ReadFile(filepath.Join(dir, filepath.Clean(file.Source)))
		if err != nil {
			return recipeLock{}, err
		}
		lock.Files = append(lock.Files, lockFile{
			Source: file.Source,
			Target: file.Target,
			Sha256: sha256Hex(data),
		})
	}
	return lock, nil
}

func writeRecipeLock(recipePath string, lock recipeLock) error {
	data, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return err
	}
	target := lockPathFor(recipePath)
	temporary := target + ".tmp"
	if err := os.WriteFile(temporary, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(temporary, target)
}

func lockPathFor(recipePath string) string {
	base := strings.TrimSuffix(recipePath, filepath.Ext(recipePath))
	return base + ".lock"
}

// applyRecipe installs packages, copies files, runs setup commands, and
// refreshes the lock file. It is only called after a person approved the
// request; the audit entry records the exit code.
func (s *server) applyRecipe(path string) execResponse {
	started := time.Now()
	var log strings.Builder

	raw, err := os.ReadFile(path)
	if err != nil {
		return applyFailure(started, fmt.Sprintf("cannot read the recipe: %v", err))
	}
	value, err := parseRecipe(raw, filepath.Base(path))
	if err == nil {
		err = validateRecipe(value, filepath.Dir(path))
	}
	if err != nil {
		return applyFailure(started, fmt.Sprintf("recipe is invalid: %v", err))
	}

	fmt.Fprintf(&log, "recipe %s: %d packages, %d files, %d setup commands\n",
		value.Name, len(value.Packages), len(value.Files), len(value.Setup))

	if len(value.Packages) > 0 {
		command := "DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends " +
			strings.Join(value.Packages, " ")
		fmt.Fprintf(&log, "$ %s\n", command)
		result := runCommandWithin(command, "", applyTimeout)
		log.WriteString(result.Output)
		writeTrailingNewline(&log, result.Output)
		if result.ExitCode != 0 || result.TimedOut {
			return applyStepFailure(started, log.String(), result)
		}
	}

	for _, file := range value.Files {
		data, err := os.ReadFile(filepath.Join(filepath.Dir(path), filepath.Clean(file.Source)))
		if err != nil {
			return applyFailure(started, log.String()+fmt.Sprintf("cannot read %s: %v\n", file.Source, err))
		}
		target := filepath.Clean(file.Target)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return applyFailure(started, log.String()+fmt.Sprintf("cannot create %s: %v\n", filepath.Dir(target), err))
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return applyFailure(started, log.String()+fmt.Sprintf("cannot write %s: %v\n", target, err))
		}
		fmt.Fprintf(&log, "wrote %s\n", target)
	}

	for _, command := range value.Setup {
		fmt.Fprintf(&log, "$ %s\n", command)
		result := runCommandWithin(command, "", setupTimeout)
		log.WriteString(result.Output)
		writeTrailingNewline(&log, result.Output)
		if result.ExitCode != 0 || result.TimedOut {
			return applyStepFailure(started, log.String(), result)
		}
	}

	lock, err := buildRecipeLock(value, filepath.Dir(path), raw)
	if err == nil {
		err = writeRecipeLock(path, lock)
	}
	if err != nil {
		fmt.Fprintf(&log, "warning: could not write the lock file: %v\n", err)
	} else {
		fmt.Fprintf(&log, "locked %s\n", lockPathFor(path))
	}
	if value.Start != "" {
		fmt.Fprintf(&log, "start command: %s\n", value.Start)
	}

	return execResponse{
		ExitCode:   0,
		Output:     truncateOutput(log.String()),
		DurationMs: time.Since(started).Milliseconds(),
	}
}

func applyFailure(started time.Time, message string) execResponse {
	return execResponse{
		ExitCode:   1,
		Output:     truncateOutput(message),
		DurationMs: time.Since(started).Milliseconds(),
	}
}

func applyStepFailure(started time.Time, output string, step execResponse) execResponse {
	code := step.ExitCode
	if code == 0 {
		code = 1
	}
	return execResponse{
		ExitCode:   code,
		Output:     truncateOutput(output),
		Truncated:  len(output) > maxOutputBytes,
		TimedOut:   step.TimedOut,
		DurationMs: time.Since(started).Milliseconds(),
	}
}

func writeTrailingNewline(log *strings.Builder, output string) {
	if output != "" && !strings.HasSuffix(output, "\n") {
		log.WriteString("\n")
	}
}

func truncateOutput(output string) string {
	if len(output) <= maxOutputBytes {
		return strings.ToValidUTF8(output, "")
	}
	return strings.ToValidUTF8(output[len(output)-maxOutputBytes:], "")
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func installedPackageVersions(path string) map[string]string {
	versions := make(map[string]string)
	data, err := os.ReadFile(path)
	if err != nil {
		return versions
	}
	for _, paragraph := range strings.Split(string(data), "\n\n") {
		var name, version string
		installed := false
		for _, line := range strings.Split(paragraph, "\n") {
			switch {
			case strings.HasPrefix(line, "Package: "):
				name = strings.TrimSpace(strings.TrimPrefix(line, "Package: "))
			case strings.HasPrefix(line, "Version: "):
				version = strings.TrimSpace(strings.TrimPrefix(line, "Version: "))
			case strings.HasPrefix(line, "Status: "):
				installed = strings.Contains(line, " installed")
			}
		}
		if name != "" && installed {
			versions[name] = version
		}
	}
	return versions
}
