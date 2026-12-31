package main

import (
	"fmt"
	"sort"
	"strings"
)

// Node is one element of the view tree a module hands to the kernel.
//
// The kernel owns rendering. A module never touches a real widget, a DOM node
// or a native view: it describes a tree, and the same tree renders identically
// on every platform.
type Node struct {
	ID        string            `json:"id,omitempty"`
	Kind      string            `json:"kind"`
	Text      map[string]string `json:"text,omitempty"`
	Icon      string            `json:"icon,omitempty"`
	Action    *Action           `json:"action,omitempty"`
	Slot      string            `json:"slot,omitempty"`
	Collapsed bool              `json:"collapsed,omitempty"`
	Children  []*Node           `json:"children,omitempty"`

	// owner is filled in by the kernel while resolving the frame. It is never
	// read from a manifest: every node belongs to the module that produced it,
	// which is what makes navigation and audit unambiguous.
	owner string
}

// Action is what happens when the user activates a node.
type Action struct {
	Type   string `json:"type"`
	Target string `json:"target,omitempty"`
}

var nodeKinds = map[string]bool{
	"shell": true, "stack": true, "row": true, "column": true, "grid": true,
	"card": true, "list": true, "text": true, "icon": true, "button": true,
	"divider": true, "spacer": true, "image": true, "slot": true,
}

var actionTypes = map[string]bool{
	"navigate": true, // open another view
	"toggle":   true, // flip a collapsible region
	"back":     true, // pop the navigation stack
	"approval": true, // queue a dangerous action for a human
	"invoke":   true, // call a kernel service
}

// ValidateNode reports every structural problem in a view tree.
func ValidateNode(node *Node, path string) []string {
	if node == nil {
		return []string{fmt.Sprintf("%s: node is null", path)}
	}
	var issues []string
	add := func(format string, args ...any) {
		issues = append(issues, fmt.Sprintf("%s: %s", path, fmt.Sprintf(format, args...)))
	}

	if node.Kind == "" {
		add("kind is required")
	} else if !nodeKinds[node.Kind] {
		add("unknown kind %q", node.Kind)
	}

	if node.Kind == "slot" {
		if !namePattern.MatchString(node.Slot) || !strings.Contains(node.Slot, ".") {
			add("slot node needs a dotted slot name, got %q", node.Slot)
		}
		if len(node.Children) > 0 {
			add("slot node cannot have children")
		}
	} else if node.Slot != "" {
		add("only a slot node may set slot, got %q", node.Slot)
	}

	if node.ID != "" && strings.ContainsAny(node.ID, " \t/") {
		add("id %q must not contain spaces or slashes", node.ID)
	}

	for language, text := range node.Text {
		if !languageTag.MatchString(language) {
			add("text language %q is not a BCP-47 tag", language)
		}
		if strings.TrimSpace(text) == "" {
			add("text %q is empty", language)
		}
	}

	if node.Action != nil {
		if !actionTypes[node.Action.Type] {
			add("action type %q is unknown", node.Action.Type)
		}
		switch node.Action.Type {
		case "navigate":
			if !viewPattern.MatchString(node.Action.Target) {
				add("navigate needs a view target, got %q", node.Action.Target)
			}
		case "toggle", "approval", "invoke":
			if strings.TrimSpace(node.Action.Target) == "" {
				add("%s needs a target", node.Action.Type)
			}
		}
	}

	for index, child := range node.Children {
		issues = append(issues, ValidateNode(child, fmt.Sprintf("%s.children[%d]", path, index))...)
	}
	return issues
}

func cloneNode(node *Node) *Node {
	if node == nil {
		return nil
	}
	copied := *node
	if node.Text != nil {
		copied.Text = make(map[string]string, len(node.Text))
		for key, value := range node.Text {
			copied.Text[key] = value
		}
	}
	if node.Action != nil {
		action := *node.Action
		copied.Action = &action
	}
	if node.Children != nil {
		copied.Children = make([]*Node, len(node.Children))
		for index, child := range node.Children {
			copied.Children[index] = cloneNode(child)
		}
	}
	return &copied
}

func nodeText(node *Node, locale string) string {
	if node == nil || len(node.Text) == 0 {
		return ""
	}
	if text, ok := node.Text[locale]; ok {
		return text
	}
	if text, ok := node.Text["en"]; ok {
		return text
	}
	keys := make([]string, 0, len(node.Text))
	for key := range node.Text {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return node.Text[keys[0]]
}

// RenderFrame prints a resolved frame. Every actionable node shows its id so a
// reviewer, a test or a CLI user can address it.
func RenderFrame(node *Node, locale string) string {
	var out strings.Builder
	renderNode(&out, node, locale, 0)
	return out.String()
}

func renderNode(out *strings.Builder, node *Node, locale string, depth int) {
	out.WriteString(strings.Repeat("  ", depth))
	out.WriteString(node.Kind)
	if node.ID != "" {
		out.WriteString(" #" + node.ID)
	}
	if node.Kind == "slot" {
		out.WriteString(" ->" + node.Slot)
	}
	if text := nodeText(node, locale); text != "" {
		out.WriteString(fmt.Sprintf(" %q", text))
	}
	if node.Icon != "" {
		out.WriteString(" icon=" + node.Icon)
	}
	if node.Action != nil {
		out.WriteString(fmt.Sprintf(" [%s", node.Action.Type))
		if node.Action.Target != "" {
			out.WriteString(" " + node.Action.Target)
		}
		out.WriteString("]")
	}
	out.WriteString("\n")
	for _, child := range node.Children {
		renderNode(out, child, locale, depth+1)
	}
}

func findNode(node *Node, id string) *Node {
	if node == nil {
		return nil
	}
	if node.ID == id {
		return node
	}
	for _, child := range node.Children {
		if found := findNode(child, id); found != nil {
			return found
		}
	}
	return nil
}
