package main

import (
	"context"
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

// frameState is one entry of the navigation stack: who owns the screen and
// which view to ask for. It is a reference, not a snapshot, so a module that
// renders from code is asked again on every frame.
//
// literal holds a view a module returned from an action; it stays on screen
// until the user navigates away.
type frameState struct {
	owner   string
	view    string
	literal *Node
}

// Kernel is the reference implementation of the platform contract: it mounts
// modules, expands slots, renders frames and routes clicks.
//
// Modules may answer with declarative views, with code, or with both. The
// kernel does not care which: it asks for a view id and draws whatever comes
// back, so the same frame rules apply to a JSON file and to a WebAssembly
// module.
type Kernel struct {
	resolution  *Resolution
	modules     map[string]*Module
	runtimes    map[string]*ModuleRuntime
	locale      string
	screen      frameState
	stack       []frameState
	collapsed   map[string]bool
	approvals   []ApprovalRequest
	invocations []string
	// rejected holds the last view a module's code failed to produce, keyed by
	// owner. Rendering falls back silently, but the platform still gets to
	// report it: a module that draws garbage must not be invisible.
	rejected map[string]string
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
		runtimes:   map[string]*ModuleRuntime{},
		locale:     locale,
		collapsed:  map[string]bool{},
		rejected:   map[string]string{},
	}
	for index := range modules {
		module := modules[index]
		kernel.modules[module.Manifest.ID] = &module
	}

	for _, entry := range resolution.Slots["kernel.root"] {
		if _, ok := kernel.modules[entry.Owner]; !ok {
			continue
		}
		kernel.screen = frameState{owner: entry.Owner, view: entry.View}
		break
	}
	if kernel.screen.owner == "" {
		kernel.screen = frameState{owner: "kernel"}
	}
	return kernel, nil
}

// AdoptUIState carries the session over from the kernel being replaced.
//
// Installing a module must not throw the user back to the hall, and a menu the
// user opened must stay open. Interface state belongs to the session, not to
// the module set, so it survives a remount.
func (k *Kernel) AdoptUIState(previous *Kernel) {
	if previous == nil {
		return
	}
	for id, collapsed := range previous.collapsed {
		if _, seen := k.collapsed[id]; !seen {
			k.collapsed[id] = collapsed
		}
	}
	// Staying on a screen means staying with a module that is still mounted.
	// Anything else - the fallback shell, or a module that just went away -
	// falls back to the root the new plan chose.
	if previous.screen.owner != "kernel" && k.modules[previous.screen.owner] != nil {
		k.screen = previous.screen
		k.stack = previous.stack
	}
}

// LoadRuntimes instantiates the code of every module that asked for one.
//
// A module whose code fails to load never takes the platform down: its
// declarative views keep the interface working, and the failure is reported to
// the caller so it can be written to the audit log.
func (k *Kernel) LoadRuntimes(host Host) map[string]error {
	if host == nil {
		host = NewLocalHost()
	}
	k.CloseRuntimes()
	k.runtimes = map[string]*ModuleRuntime{}

	failures := map[string]error{}
	ids := make([]string, 0, len(k.modules))
	for id := range k.modules {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		module := k.modules[id]
		if module.Manifest.Runtime != "wasm" {
			continue
		}
		runtime, err := NewModuleRuntime(context.Background(), id, module.Manifest.Capabilities, module.Code, host)
		if err != nil {
			failures[id] = err
			continue
		}
		k.runtimes[id] = runtime
	}
	return failures
}

// CloseRuntimes releases every instantiated module.
func (k *Kernel) CloseRuntimes() {
	for id, runtime := range k.runtimes {
		runtime.Close()
		delete(k.runtimes, id)
	}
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

// Frame resolves the current screen into the tree a renderer can draw.
func (k *Kernel) Frame() *Node {
	screen := k.resolve(k.screenNode(), k.screen.owner)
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

// screenNode asks the current owner for its view on every frame. Nothing is
// cached, which is what lets a code module change what it shows between taps.
func (k *Kernel) screenNode() *Node {
	if k.screen.literal != nil {
		return cloneNode(k.screen.literal)
	}
	if k.screen.owner == "kernel" {
		return fallbackShell()
	}
	node, ok := k.viewFor(k.screen.owner, k.screen.view)
	if !ok {
		return fallbackShell()
	}
	return node
}

// viewFor prefers module code and falls back to the declarative views in the
// manifest. The fallback is not a failure path: a module may declare a view as
// dynamic and still answer "nothing" for some states.
func (k *Kernel) viewFor(owner, viewID string) (*Node, bool) {
	if runtime, ok := k.runtimes[owner]; ok && k.isDynamic(owner, viewID) {
		node, err := runtime.View(viewID)
		if err == nil && node != nil {
			return node, true
		}
		if err != nil {
			k.rejected[owner] = err.Error()
		}
	}
	module, ok := k.modules[owner]
	if !ok {
		return nil, false
	}
	view, ok := module.Manifest.Views[viewID]
	if !ok {
		return nil, false
	}
	return cloneNode(view), true
}

func (k *Kernel) isDynamic(owner, viewID string) bool {
	module, ok := k.modules[owner]
	if !ok {
		return false
	}
	for _, dynamic := range module.Manifest.Dynamic {
		if dynamic == viewID {
			return true
		}
	}
	return false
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
			if entry.View == "" {
				continue
			}
			view, ok := k.viewFor(entry.Owner, entry.View)
			if !ok {
				children = append(children, &Node{
					Kind: "text",
					Text: map[string]string{"en": "missing view " + entry.View},
				})
				continue
			}
			children = append(children, k.resolve(view, entry.Owner))
		}
		node.Children = children
		return node
	}

	for index, child := range node.Children {
		node.Children[index] = k.resolve(child, owner)
	}
	if node.ID != "" {
		if _, seen := k.collapsed[node.ID]; !seen {
			k.collapsed[node.ID] = node.Collapsed
		}
		if k.collapsed[node.ID] {
			node.Children = nil
		}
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
		owner, ok := k.lookupView(node.owner, node.Action.Target)
		if !ok {
			return "", fmt.Errorf("view %q is not provided by %q or any mounted module", node.Action.Target, node.owner)
		}
		k.stack = append(k.stack, k.screen)
		k.screen = frameState{owner: owner, view: node.Action.Target}
		return fmt.Sprintf("opened %s from %s", node.Action.Target, owner), nil

	case "back":
		if len(k.stack) == 0 {
			return "", fmt.Errorf("nothing to go back to")
		}
		last := k.stack[len(k.stack)-1]
		k.stack = k.stack[:len(k.stack)-1]
		k.screen = last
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
		if runtime, ok := k.runtimes[node.owner]; ok && runtime.CanInvoke() {
			view, err := runtime.Invoke(node.Action.Target)
			if err != nil {
				return "", err
			}
			if view != nil {
				// The module updated its own screen; the navigation stack is
				// untouched, so "back" still leaves the module.
				k.screen = frameState{owner: node.owner, literal: view}
				return fmt.Sprintf("invoked %s, %s returned a new view", node.Action.Target, node.owner), nil
			}
		}
		return fmt.Sprintf("invoked %s", node.Action.Target), nil
	}

	return "", fmt.Errorf("action %q is not implemented", node.Action.Type)
}

// lookupView answers who can show a view id. The owner gets the first chance,
// so a module can open its own views before anyone else's.
func (k *Kernel) lookupView(owner, target string) (string, bool) {
	if k.providesView(owner, target) {
		return owner, true
	}
	ids := make([]string, 0, len(k.modules))
	for id := range k.modules {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if k.providesView(id, target) {
			return id, true
		}
	}
	return "", false
}

func (k *Kernel) providesView(owner, target string) bool {
	module, ok := k.modules[owner]
	if !ok || module.Manifest == nil {
		return false
	}
	if _, ok := module.Manifest.Views[target]; ok {
		return true
	}
	return k.isDynamic(owner, target)
}

// TakeRejectedViews hands the view failures collected while rendering to the
// platform layer and clears them, so each failure is reported once.
func (k *Kernel) TakeRejectedViews() map[string]string {
	rejected := k.rejected
	k.rejected = map[string]string{}
	return rejected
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
	out.WriteString(fmt.Sprintf("locale: %s\nscreen: %s\n", k.locale, k.screen.owner))
	if len(k.runtimes) > 0 {
		ids := make([]string, 0, len(k.runtimes))
		for id := range k.runtimes {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		out.WriteString("runtimes: " + strings.Join(ids, ", ") + "\n")
	}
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
