package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Manifest is the self-describing section carried inside every .ankoo file.
//
// It is deliberately small: a module declares what it owns (Provides), what it
// needs from others (Requires), what it adds to the interface (Contributes),
// and which host capabilities it wants to call (Capabilities).
type Manifest struct {
	ID           string           `json:"id"`
	Name         string           `json:"name,omitempty"`
	Version      string           `json:"version"`
	ABI          int              `json:"abi"`
	Publisher    string           `json:"publisher,omitempty"`
	License      string           `json:"license"`
	Entry        string           `json:"entry,omitempty"`
	Runtime      string           `json:"runtime,omitempty"`
	Dynamic      []string         `json:"dynamicViews,omitempty"`
	Provides     Provides         `json:"provides,omitempty"`
	Requires     []Requirement    `json:"requires,omitempty"`
	Contributes  []Contribution   `json:"contributes,omitempty"`
	Capabilities []string         `json:"capabilities,omitempty"`
	Views        map[string]*Node `json:"views,omitempty"`
}

// Provides lists the regions (slots) and services a module creates.
type Provides struct {
	Slots    []string `json:"slots,omitempty"`
	Services []string `json:"services,omitempty"`
}

// Requirement is one thing a module needs before it can mount.
type Requirement struct {
	Slot    string `json:"slot,omitempty"`
	Service string `json:"service,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// Contribution is one item a module places into an existing slot.
type Contribution struct {
	Slot  string            `json:"slot"`
	View  string            `json:"view,omitempty"`
	Order int               `json:"order,omitempty"`
	Icon  string            `json:"icon,omitempty"`
	Label map[string]string `json:"label,omitempty"`
}

// KernelSlots are owned by the kernel and can never be provided by a module.
// Modules may still contribute into them, which is how a shell plugin takes
// over the whole interface.
var KernelSlots = []string{
	"kernel.root",
	"kernel.boot",
	"kernel.overlay",
	"kernel.locale",
	"kernel.theme",
}

func isKernelSlot(name string) bool {
	for _, slot := range KernelSlots {
		if slot == name {
			return true
		}
	}
	return false
}

var (
	idPattern      = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*)+$`)
	versionPattern = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)
	namePattern    = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*)*$`)
	capability     = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*)+(:\S+)?$`)
	licensePattern = regexp.MustCompile(`^[A-Za-z0-9.+-]+$`)
	languageTag    = regexp.MustCompile(`^[a-z]{2}(-[A-Za-z0-9]+)*$`)
	viewPattern    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*(\.[A-Za-z0-9]+)*$`)
)

// Validate collects every problem in a manifest instead of stopping at the
// first one, so a plugin author sees the whole list in one pass.
func (m *Manifest) Validate() []string {
	var issues []string
	add := func(format string, args ...any) {
		issues = append(issues, fmt.Sprintf(format, args...))
	}

	if m.ID == "" {
		add("id is required")
	} else if !idPattern.MatchString(m.ID) {
		add("id %q must be reverse-DNS, for example official.shell.base", m.ID)
	}
	if m.Version == "" {
		add("version is required")
	} else if !versionPattern.MatchString(m.Version) {
		add("version %q must be semantic (MAJOR.MINOR.PATCH)", m.Version)
	}
	if m.ABI < 1 {
		add("abi must be >= 1")
	}
	if m.License == "" {
		add("license is required, for example MPL-2.0")
	} else if !licensePattern.MatchString(m.License) {
		add("license %q must be an SPDX identifier", m.License)
	}
	if m.Entry != "" {
		if err := validateRelativePath(m.Entry); err != nil {
			add("entry: %v", err)
		}
	}

	switch m.Runtime {
	case "", "none":
		if len(m.Dynamic) > 0 {
			add("dynamicViews needs runtime %q", "wasm")
		}
	case "wasm":
		if m.Entry == "" {
			add("runtime wasm needs an entry")
		} else if !strings.HasSuffix(m.Entry, ".wasm") {
			add("runtime wasm needs a .wasm entry, got %q", m.Entry)
		}
	default:
		add("runtime %q is unknown, use %q or %q", m.Runtime, "none", "wasm")
	}
	seenDynamic := map[string]bool{}
	for _, viewID := range m.Dynamic {
		if !viewPattern.MatchString(viewID) {
			add("dynamicViews: %q must be an identifier, for example notes.main", viewID)
			continue
		}
		if seenDynamic[viewID] {
			add("dynamicViews: %q is declared twice", viewID)
			continue
		}
		seenDynamic[viewID] = true
	}

	seenSlot := map[string]bool{}
	for _, slot := range m.Provides.Slots {
		if !namePattern.MatchString(slot) || !strings.Contains(slot, ".") {
			add("provides.slots: %q must be dotted, for example shell.menu.items", slot)
			continue
		}
		if isKernelSlot(slot) {
			add("provides.slots: %q is owned by the kernel and cannot be provided", slot)
			continue
		}
		if seenSlot[slot] {
			add("provides.slots: %q is declared twice", slot)
			continue
		}
		seenSlot[slot] = true
	}

	seenService := map[string]bool{}
	for _, service := range m.Provides.Services {
		if !namePattern.MatchString(service) || !strings.Contains(service, ".") {
			add("provides.services: %q must be dotted, for example workspace.files", service)
			continue
		}
		if seenService[service] {
			add("provides.services: %q is declared twice", service)
			continue
		}
		seenService[service] = true
	}

	for index, requirement := range m.Requires {
		switch {
		case requirement.Slot != "" && requirement.Service != "":
			add("requires[%d]: declare either a slot or a service, not both", index)
		case requirement.Slot == "" && requirement.Service == "":
			add("requires[%d]: needs a slot or a service", index)
		case requirement.Slot != "" && !namePattern.MatchString(requirement.Slot):
			add("requires[%d]: slot %q is not a valid name", index, requirement.Slot)
		case requirement.Service != "" && !namePattern.MatchString(requirement.Service):
			add("requires[%d]: service %q is not a valid name", index, requirement.Service)
		}
	}

	seenContribution := map[string]bool{}
	for index, contribution := range m.Contributes {
		if !namePattern.MatchString(contribution.Slot) {
			add("contributes[%d]: slot %q is not a valid name", index, contribution.Slot)
			continue
		}
		if contribution.View != "" && !viewPattern.MatchString(contribution.View) {
			add("contributes[%d]: view %q must be an identifier, for example music.menuEntry", index, contribution.View)
		}
		if contribution.Order < 0 {
			add("contributes[%d]: order must be >= 0", index)
		}
		key := contribution.Slot + "\x00" + contribution.View
		if seenContribution[key] {
			add("contributes[%d]: %q already contributes to %q", index, contribution.View, contribution.Slot)
		}
		seenContribution[key] = true
		for language, text := range contribution.Label {
			if !languageTag.MatchString(language) {
				add("contributes[%d]: label language %q is not a BCP-47 tag", index, language)
			}
			if strings.TrimSpace(text) == "" {
				add("contributes[%d]: label %q is empty", index, language)
			}
		}
	}

	seenCapability := map[string]bool{}
	for _, capabilityID := range m.Capabilities {
		if !capability.MatchString(capabilityID) {
			add("capabilities: %q must look like fs.read or net.http:api.example.com", capabilityID)
			continue
		}
		if seenCapability[capabilityID] {
			add("capabilities: %q is requested twice", capabilityID)
			continue
		}
		seenCapability[capabilityID] = true
	}

	viewIDs := make([]string, 0, len(m.Views))
	for viewID := range m.Views {
		viewIDs = append(viewIDs, viewID)
	}
	sort.Strings(viewIDs)
	for _, viewID := range viewIDs {
		if !viewPattern.MatchString(viewID) {
			add("views: %q must be an identifier, for example music.menuEntry", viewID)
			continue
		}
		issues = append(issues, ValidateNode(m.Views[viewID], "views."+viewID)...)
	}
	// A dynamic view always keeps a declarative fallback, so a module whose code
	// fails to load still shows something instead of a blank screen.
	for _, viewID := range m.Dynamic {
		if _, ok := m.Views[viewID]; !ok {
			add("dynamicViews: %q needs a declarative fallback in views", viewID)
		}
	}
	for index, contribution := range m.Contributes {
		if contribution.View == "" {
			continue
		}
		if _, ok := m.Views[contribution.View]; !ok {
			add("contributes[%d]: view %q is not defined in views", index, contribution.View)
		}
	}

	if m.Provides.Slots == nil && m.Contributes == nil && m.Requires == nil {
		add("module does nothing: declare provides, requires or contributes")
	}

	sort.Strings(issues)
	return issues
}

func validateRelativePath(value string) error {
	if strings.HasPrefix(value, "/") {
		return fmt.Errorf("%q must be relative", value)
	}
	parts := strings.Split(value, "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("%q must not contain empty, . or .. segments", value)
		}
	}
	return nil
}
