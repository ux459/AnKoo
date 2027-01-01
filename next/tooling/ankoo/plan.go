package main

import (
	"fmt"
	"sort"
	"strings"
)

// Module is one mountable unit: a manifest plus where it came from.
//
// Code is the bytes of the declared entry, empty for a module that only
// contributes declarative views.
type Module struct {
	Manifest *Manifest
	Source   string
	Signed   bool
	Official bool
	Code     []byte
}

// ResolvedContribution is a contribution together with the module that owns it.
type ResolvedContribution struct {
	Owner string
	Contribution
	Reason string
}

// MissingRequirement records a slot or service nobody provides yet.
type MissingRequirement struct {
	Module string
	Requirement
}

// Resolution is the load plan the kernel derives before it renders a frame.
// Nothing here runs module code: it only answers "what mounts where".
type Resolution struct {
	Order      []string
	Providers  map[string]string
	Slots      map[string][]ResolvedContribution
	Pending    []ResolvedContribution
	Missing    []MissingRequirement
	Conflicts  []string
	Degraded   bool
	kernelSlot map[string]bool
}

// Resolve builds the load plan for a set of modules.
//
// The rules are the whole platform contract:
//   - the kernel always owns kernel.* slots;
//   - two modules may never provide the same slot;
//   - a contribution whose slot has no provider becomes pending, never an error;
//   - a module mounts after every provider it requires;
//   - no module claiming kernel.root means the built-in fallback shell renders.
func Resolve(modules []Module) (*Resolution, error) {
	resolution := &Resolution{
		Providers:  map[string]string{},
		Slots:      map[string][]ResolvedContribution{},
		kernelSlot: map[string]bool{},
	}
	for _, slot := range KernelSlots {
		resolution.Providers[slot] = "kernel"
		resolution.kernelSlot[slot] = true
	}

	sorted := append([]Module(nil), modules...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Manifest.ID < sorted[j].Manifest.ID })

	seen := map[string]bool{}
	for _, module := range sorted {
		if seen[module.Manifest.ID] {
			resolution.Conflicts = append(resolution.Conflicts,
				fmt.Sprintf("module %q is loaded twice", module.Manifest.ID))
			continue
		}
		seen[module.Manifest.ID] = true
		for _, slot := range module.Manifest.Provides.Slots {
			owner, taken := resolution.Providers[slot]
			if taken && owner == "kernel" {
				resolution.Conflicts = append(resolution.Conflicts,
					fmt.Sprintf("%q cannot provide %q: the kernel owns it", module.Manifest.ID, slot))
				continue
			}
			if taken {
				resolution.Conflicts = append(resolution.Conflicts,
					fmt.Sprintf("slot %q is provided by both %q and %q", slot, owner, module.Manifest.ID))
				continue
			}
			resolution.Providers[slot] = module.Manifest.ID
		}
		for _, service := range module.Manifest.Provides.Services {
			owner, taken := resolution.Providers[service]
			if taken && owner == "kernel" {
				resolution.Conflicts = append(resolution.Conflicts,
					fmt.Sprintf("%q cannot provide %q: the kernel owns it", module.Manifest.ID, service))
				continue
			}
			if taken {
				resolution.Conflicts = append(resolution.Conflicts,
					fmt.Sprintf("service %q is provided by both %q and %q", service, owner, module.Manifest.ID))
				continue
			}
			resolution.Providers[service] = module.Manifest.ID
		}
	}

	// A module whose requirements cannot be met never mounts. Removing its
	// providers may unlock the same verdict for others, so iterate to a fixed
	// point instead of guessing once.
	blocked := map[string]bool{}
	for {
		changed := false
		for _, module := range sorted {
			if blocked[module.Manifest.ID] {
				continue
			}
			for _, requirement := range module.Manifest.Requires {
				name := requirement.Slot
				if name == "" {
					name = requirement.Service
				}
				if _, ok := resolution.Providers[name]; !ok {
					blocked[module.Manifest.ID] = true
					changed = true
					break
				}
			}
		}
		if !changed {
			break
		}
		for id := range blocked {
			for name, owner := range resolution.Providers {
				if owner == id {
					delete(resolution.Providers, name)
				}
			}
		}
	}

	for _, module := range sorted {
		for _, requirement := range module.Manifest.Requires {
			name := requirement.Slot
			if name == "" {
				name = requirement.Service
			}
			if _, ok := resolution.Providers[name]; !ok {
				resolution.Missing = append(resolution.Missing,
					MissingRequirement{Module: module.Manifest.ID, Requirement: requirement})
			}
		}
	}

	for _, module := range sorted {
		for _, contribution := range module.Manifest.Contributes {
			if _, blocked := blocked[module.Manifest.ID]; blocked {
				resolution.Pending = append(resolution.Pending,
					ResolvedContribution{Owner: module.Manifest.ID, Contribution: contribution,
						Reason: "requirement is not satisfied yet"})
				continue
			}
			if _, ok := resolution.Providers[contribution.Slot]; ok {
				resolution.Slots[contribution.Slot] = append(resolution.Slots[contribution.Slot],
					ResolvedContribution{Owner: module.Manifest.ID, Contribution: contribution})
			} else {
				resolution.Pending = append(resolution.Pending,
					ResolvedContribution{Owner: module.Manifest.ID, Contribution: contribution,
						Reason: "no module provides this slot yet"})
			}
		}
	}

	for slot := range resolution.Slots {
		entries := resolution.Slots[slot]
		sort.SliceStable(entries, func(i, j int) bool {
			if entries[i].Order != entries[j].Order {
				return entries[i].Order < entries[j].Order
			}
			if entries[i].Owner != entries[j].Owner {
				return entries[i].Owner < entries[j].Owner
			}
			return entries[i].View < entries[j].View
		})
	}
	sort.SliceStable(resolution.Pending, func(i, j int) bool {
		if resolution.Pending[i].Slot != resolution.Pending[j].Slot {
			return resolution.Pending[i].Slot < resolution.Pending[j].Slot
		}
		return resolution.Pending[i].Owner < resolution.Pending[j].Owner
	})

	order, err := loadOrder(sorted, blocked, resolution)
	if err != nil {
		resolution.Conflicts = append(resolution.Conflicts, err.Error())
	}
	resolution.Order = order

	_, shellMounted := resolution.Slots["kernel.root"]
	resolution.Degraded = !shellMounted

	if len(resolution.Conflicts) > 0 {
		return resolution, fmt.Errorf("cannot build a load plan:\n  %s", strings.Join(resolution.Conflicts, "\n  "))
	}
	return resolution, nil
}

// loadOrder sorts modules so every provider mounts before its consumers.
// Modules that never mount are left out entirely.
func loadOrder(modules []Module, blocked map[string]bool, resolution *Resolution) ([]string, error) {
	dependencies := map[string]map[string]bool{}
	ids := map[string]bool{}
	for _, module := range modules {
		if blocked[module.Manifest.ID] {
			continue
		}
		ids[module.Manifest.ID] = true
		dependencies[module.Manifest.ID] = map[string]bool{}
	}
	for _, module := range modules {
		if blocked[module.Manifest.ID] {
			continue
		}
		for _, requirement := range module.Manifest.Requires {
			name := requirement.Slot
			if name == "" {
				name = requirement.Service
			}
			owner, ok := resolution.Providers[name]
			if !ok || owner == "kernel" || owner == module.Manifest.ID {
				continue
			}
			dependencies[module.Manifest.ID][owner] = true
		}
	}

	var order []string
	done := map[string]bool{}
	for len(order) < len(ids) {
		var ready []string
		for id := range ids {
			if done[id] {
				continue
			}
			blocked := false
			for dependency := range dependencies[id] {
				if !done[dependency] {
					blocked = true
					break
				}
			}
			if !blocked {
				ready = append(ready, id)
			}
		}
		if len(ready) == 0 {
			var cycle []string
			for id := range ids {
				if !done[id] {
					cycle = append(cycle, id)
				}
			}
			sort.Strings(cycle)
			return order, fmt.Errorf("dependency cycle between %s", strings.Join(cycle, ", "))
		}
		sort.Strings(ready)
		for _, id := range ready {
			done[id] = true
			order = append(order, id)
		}
	}
	return order, nil
}

// Render prints the plan the way a reviewer wants to read it.
func (r *Resolution) Render() string {
	var out strings.Builder

	out.WriteString("Load order: ")
	if len(r.Order) == 0 {
		out.WriteString("(nothing installed)")
	} else {
		out.WriteString(strings.Join(r.Order, " -> "))
	}
	out.WriteString("\n")

	slots := make([]string, 0, len(r.Slots))
	for slot := range r.Slots {
		slots = append(slots, slot)
	}
	sort.Strings(slots)
	for _, slot := range slots {
		out.WriteString(fmt.Sprintf("\n%s\n", slot))
		for _, entry := range r.Slots[slot] {
			out.WriteString(fmt.Sprintf("  - %-20s order=%-3d by %s",
				entry.View, entry.Order, entry.Owner))
			if label := entry.Label["zh"]; label != "" {
				out.WriteString(fmt.Sprintf("  (%s)", label))
			}
			out.WriteString("\n")
		}
	}

	if len(r.Pending) > 0 {
		out.WriteString("\npending (waiting for a provider):\n")
		for _, entry := range r.Pending {
			out.WriteString(fmt.Sprintf("  - %s wants to fill %q (%s)\n", entry.Owner, entry.Slot, entry.Reason))
		}
	}
	if len(r.Missing) > 0 {
		out.WriteString("\nmissing requirements:\n")
		for _, requirement := range r.Missing {
			name := requirement.Slot
			if name == "" {
				name = requirement.Service
			}
			out.WriteString(fmt.Sprintf("  - %s requires %q\n", requirement.Module, name))
		}
	}
	if r.Degraded {
		out.WriteString("\nshell: no module claims kernel.root, the built-in fallback shell renders\n")
	}
	if len(r.Conflicts) > 0 {
		out.WriteString("\nconflicts:\n")
		for _, conflict := range r.Conflicts {
			out.WriteString("  - " + conflict + "\n")
		}
	}
	return out.String()
}
