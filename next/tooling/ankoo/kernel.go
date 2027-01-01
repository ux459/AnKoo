package main

import (
	"fmt"
	"sort"
	"strings"
)

// ApprovalRequest is what a module gets instead of running a dangerous action.
type ApprovalRequest struct {
	ID          string
	Action      string
	RequestedBy string
	State       string
}

// Kernel is the reference implementation of the platform contract: it mounts
// modules, expands slots, renders frames and routes clicks. It runs no module
// code in v0 - declarative views only - but the semantics it enforces are the
// ones the shipped client must match.
type Kernel struct {
	resolution  *Resolution
	modules     map[string]*Module
	locale      string
	screen      *Node
	owner       string
	stack       []frameState
	collapsed   map[string]bool
	approvals   []ApprovalRequest
	invocations []string
}

type frameState struct {
	node  *Node
	owner string
}

// NewKernel mounts a set of modules and renders the first frame.
//
// Conflicts fail here, because a platform that half-loads is worse than one
// that refuses to start.
func NewKernel(modules []Module, locale string) (*Kernel, error) {
	if locale == "" {
		locale = "en"
	}
	resolution, err := Resolve(modules)
	if err != nil {
		return nil, err
	}

	kernel := &Kernel{
		resolution: resolution,
		modules:    map[string]*Module{},
		locale:     locale,
		collapsed:  map[string]bool{},
	}
	for index := range modules {
		module := modules[index]
		kernel.modules[module.Manifest.ID] = &module
	}

	root := resolution.Slots["kernel.root"]
	for _, entry := range root {
		module := kernel.modules[entry.Owner]
		if module == nil {
			continue
		}
		if view, ok := module.Manifest.Views[entry.View]; ok {
			kernel.screen = cloneNode(view)
			kernel.owner = entry.Owner
			break
		}
	}
	if kernel.screen == nil {
		kernel.screen = fallbackShell()
		kernel.owner = "kernel"
	}
	kernel.initCollapsed(kernel.screen)
	return kernel, nil
}

// fallbackShell is the only interface the kernel ships itself: enough to open
// the market, nothing more. It exists so an empty install never shows a blank
// screen.
func fallbackShell() *Node {
	return &Node{
		ID:   "kernel.fallback",
		Kind: "shell",
		Children: []*Node{
			{
				ID:   "kernel.fallback.title",
				Kind: "text",
				Text: map[string]string{
					"en": "AnKoo",
					"zh": "AnKoo",
				},
			},
			{
				ID:   "kernel.fallback.hint",
				Kind: "text",
				Text: map[string]string{
					"en": "No shell module is installed yet. Open the market to install one.",
					"zh": "尚未安装外壳模组，请从市场安装。",
				},
			},
			{
				ID:   "kernel.fallback.market",
				Kind: "button",
				Text: map[string]string{
					"en": "Open market",
					"zh": "打开市场",
				},
				Action: &Action{Type: "invoke", Target: "market.open"},
			},
		},
	}
}

func (k *Kernel) initCollapsed(node *Node) {
	if node == nil {
		return
	}
	if node.ID != "" && node.Collapsed {
		k.collapsed[node.ID] = true
	}
	for _, child := range node.Children {
		k.initCollapsed(child)
	}
}

// Frame resolves the current screen into the tree a renderer can draw.
func (k *Kernel) Frame() *Node {
	screen := k.resolve(cloneNode(k.screen), k.owner)
	overlay := k.overlayNode()
	if overlay == nil {
		return screen
	}
	return &Node{
		ID:       "kernel.frame",
		Kind:     "shell",
		Children: []*Node{screen, overlay},
	}
}

// resolve fills slots, stamps ownership and applies collapse state.
func (k *Kernel) resolve(node *Node, owner string) *Node {
	if node == nil {
		return nil
	}
	node.owner = owner

	if node.Kind == "slot" {
		var children []*Node
		for _, entry := range k.resolution.Slots[node.Slot] {
			module := k.modules[entry.Owner]
			if module == nil || entry.View == "" {
				continue
			}
			view, ok := module.Manifest.Views[entry.View]
			if !ok {
				children = append(children, &Node{
					Kind: "text",
					Text: map[string]string{"en": "missing view " + entry.View},
				})
				continue
			}
			children = append(children, k.resolve(cloneNode(view), entry.Owner))
		}
		node.Children = children
		return node
	}

	for index, child := range node.Children {
		node.Children[index] = k.resolve(child, owner)
	}
	if node.ID != "" && k.collapsed[node.ID] {
		node.Children = nil
	}
	return node
}

// overlayNode renders kernel.overlay contributions on top of every screen,
// which is how an agent team stays visible while the user works elsewhere.
func (k *Kernel) overlayNode() *Node {
	entries := k.resolution.Slots["kernel.overlay"]
	if len(entries) == 0 {
		return nil
	}
	slot := k.resolve(&Node{Kind: "slot", Slot: "kernel.overlay"}, "kernel")
	return &Node{ID: "kernel.overlay", Kind: "stack", Children: slot.Children}
}

// Click dispatches an activation to the node with this id.
//
// Dangerous actions never execute here: they become approvals, which is the
// only way a module can reach a system capability.
func (k *Kernel) Click(id string) (string, error) {
	frame := k.Frame()
	node := findNode(frame, id)
	if node == nil {
		return "", fmt.Errorf("no node with id %q in the current frame", id)
	}
	if node.Action == nil {
		return "", fmt.Errorf("node %q has no action", id)
	}

	switch node.Action.Type {
	case "toggle":
		target := node.Action.Target
		k.collapsed[target] = !k.collapsed[target]
		state := "expanded"
		if k.collapsed[target] {
			state = "collapsed"
		}
		return fmt.Sprintf("%s %s", target, state), nil

	case "navigate":
		view, owner, ok := k.lookupView(node.owner, node.Action.Target)
		if !ok {
			return "", fmt.Errorf("view %q is not provided by %q or any mounted module", node.Action.Target, node.owner)
		}
		k.stack = append(k.stack, frameState{node: k.screen, owner: k.owner})
		k.screen = cloneNode(view)
		k.owner = owner
		k.initCollapsed(k.screen)
		return fmt.Sprintf("opened %s from %s", node.Action.Target, owner), nil

	case "back":
		if len(k.stack) == 0 {
			return "", fmt.Errorf("nothing to go back to")
		}
		last := k.stack[len(k.stack)-1]
		k.stack = k.stack[:len(k.stack)-1]
		k.screen = last.node
		k.owner = last.owner
		return "went back", nil

	case "approval":
		k.approvals = append(k.approvals, ApprovalRequest{
			Action:      node.Action.Target,
			RequestedBy: node.owner,
			State:       "pending",
		})
		return fmt.Sprintf("queued %s for approval", node.Action.Target), nil

	case "invoke":
		k.invocations = append(k.invocations, node.Action.Target)
		return fmt.Sprintf("invoked %s", node.Action.Target), nil
	}

	return "", fmt.Errorf("action %q is not implemented", node.Action.Type)
}

func (k *Kernel) lookupView(owner, target string) (*Node, string, bool) {
	if module, ok := k.modules[owner]; ok {
		if view, ok := module.Manifest.Views[target]; ok {
			return view, owner, true
		}
	}
	ids := make([]string, 0, len(k.modules))
	for id := range k.modules {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if view, ok := k.modules[id].Manifest.Views[target]; ok {
			return view, id, true
		}
	}
	return nil, "", false
}

// Pending lists contributions still waiting for a provider.
func (k *Kernel) Pending() []ResolvedContribution { return k.resolution.Pending }

// Approvals lists every action that asked for a human.
func (k *Kernel) Approvals() []ApprovalRequest { return k.approvals }

// TakeApprovals hands queued requests to the platform layer and clears them,
// so an approval survives even when the kernel is rebuilt.
func (k *Kernel) TakeApprovals() []ApprovalRequest {
	queued := k.approvals
	k.approvals = nil
	return queued
}

// Invocations lists kernel services the user called.
func (k *Kernel) Invocations() []string { return k.invocations }

// Status renders a one-screen summary used by the CLI and by tests.
func (k *Kernel) Status() string {
	var out strings.Builder
	out.WriteString(fmt.Sprintf("locale: %s\nscreen: %s\n", k.locale, k.owner))
	if len(k.approvals) > 0 {
		out.WriteString("approvals:\n")
		for _, request := range k.approvals {
			out.WriteString(fmt.Sprintf("  - %s by %s (%s)\n", request.Action, request.RequestedBy, request.State))
		}
	}
	if len(k.invocations) > 0 {
		out.WriteString("invocations: " + strings.Join(k.invocations, ", ") + "\n")
	}
	if len(k.resolution.Pending) > 0 {
		out.WriteString("pending:\n")
		for _, entry := range k.resolution.Pending {
			out.WriteString(fmt.Sprintf("  - %s -> %s\n", entry.Owner, entry.Slot))
		}
	}
	return out.String()
}
