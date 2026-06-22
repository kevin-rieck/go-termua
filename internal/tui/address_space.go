package tui

import (
	"fmt"

	"termua/internal/opcua"
)

// ViewItem represents a single visible line in the TUI Address Space.
type ViewItem struct {
	Key            string
	Section        string
	Node           opcua.AddressNode
	Depth          int
	IsExpanded     bool
	ChildrenLoaded bool
	IsLoading      bool
	Err            error
}

type treeNode struct {
	key            string
	node           opcua.AddressNode
	depth          int
	expanded       bool
	childrenLoaded bool
	loading        bool
	err            error
}

// AddressSpace manages the state of the OPC UA Address Space tree.
// It acts as a seam, hiding flat-array stitching and depth tracking from the UI.
type AddressSpace struct {
	lookup []treeNode
	tree   []treeNode
}

func NewAddressSpace() *AddressSpace {
	return &AddressSpace{
		tree: []treeNode{{
			key:  "objects:i=85",
			node: opcua.AddressNode{NodeID: "i=85", DisplayName: "Objects", BrowseName: "Objects", NodeClass: "Object"},
		}},
	}
}

// View returns a flattened, ordered list of currently visible nodes.
func (a *AddressSpace) View() []ViewItem {
	var visible []ViewItem
	if len(a.lookup) > 0 {
		visible = append(visible, a.viewFor("lookup", a.lookup)...)
	}
	visible = append(visible, a.viewFor("objects", a.tree)...)
	return visible
}

func (a *AddressSpace) viewFor(section string, tree []treeNode) []ViewItem {
	var visible []ViewItem
	hiddenBelowDepth := -1
	for i, n := range tree {
		if hiddenBelowDepth >= 0 {
			if n.depth > hiddenBelowDepth {
				continue
			}
			hiddenBelowDepth = -1
		}
		visible = append(visible, ViewItem{
			Key:            visualKey(section, i, n),
			Section:        section,
			Node:           n.node,
			Depth:          n.depth,
			IsExpanded:     n.expanded,
			ChildrenLoaded: n.childrenLoaded,
			IsLoading:      n.loading,
			Err:            n.err,
		})
		if !n.expanded {
			hiddenBelowDepth = n.depth
		}
	}
	return visible
}

// AddLookupResult stores a Direct NodeId Lookup result as a recent, unique visual entry.
func (a *AddressSpace) AddLookupResult(node opcua.AddressNode) string {
	if node.NodeID == "" {
		return ""
	}
	for i, existing := range a.lookup {
		if existing.node.NodeID == node.NodeID {
			entry := existing
			entry.node = node
			a.lookup = append(a.lookup[:i], a.lookup[i+1:]...)
			a.lookup = append([]treeNode{entry}, a.lookup...)
			return entry.key
		}
	}
	key := fmt.Sprintf("lookup:%s", node.NodeID)
	a.lookup = append([]treeNode{{key: key, node: node}}, a.lookup...)
	if len(a.lookup) > 10 {
		a.lookup = a.lookup[:10]
	}
	return key
}

// Toggle toggles the expansion state of a visual node.
// Returns true if the TUI needs to dispatch an async fetch (because children aren't loaded).
func (a *AddressSpace) Toggle(key string) bool {
	n := a.nodeByKey(key)
	if n == nil {
		return false
	}
	if n.loading {
		return false
	}
	if n.childrenLoaded {
		n.expanded = !n.expanded
		return false
	}
	n.loading = true
	n.err = nil
	return true
}

// ApplyChildren populates a visual tree entry after an asynchronous network fetch.
func (a *AddressSpace) ApplyChildren(key string, children []opcua.AddressNode, err error) {
	tree, idx := a.treeAndIndexByKey(key)
	if idx < 0 {
		return
	}
	(*tree)[idx].loading = false
	if err != nil {
		(*tree)[idx].err = err
		return
	}
	(*tree)[idx].childrenLoaded = true
	(*tree)[idx].expanded = true

	var newChildren []treeNode
	for i, child := range children {
		if child.NodeID == "" {
			continue
		}
		newChildren = append(newChildren, treeNode{
			key:   fmt.Sprintf("%s/%d:%s", key, i, child.NodeID),
			node:  child,
			depth: (*tree)[idx].depth + 1,
		})
	}
	*tree = insertTreeChildren(*tree, idx, newChildren)
}

// Node returns the underlying AddressNode for details panel.
func (a *AddressSpace) Node(key string) (opcua.AddressNode, bool) {
	n := a.nodeByKey(key)
	if n == nil {
		return opcua.AddressNode{}, false
	}
	return n.node, true
}

// Collapse collapses the specified visual node if it is expanded.
func (a *AddressSpace) Collapse(key string) {
	n := a.nodeByKey(key)
	if n != nil && n.childrenLoaded {
		n.expanded = false
	}
}

// MarkLoading marks a visual node as loading explicitly.
func (a *AddressSpace) MarkLoading(key string) {
	n := a.nodeByKey(key)
	if n != nil {
		n.loading = true
		n.err = nil
	}
}

func (a *AddressSpace) nodeByKey(key string) *treeNode {
	tree, idx := a.treeAndIndexByKey(key)
	if idx < 0 {
		return nil
	}
	return &(*tree)[idx]
}

func (a *AddressSpace) treeAndIndexByKey(key string) (*[]treeNode, int) {
	for i := range a.lookup {
		if visualKey("lookup", i, a.lookup[i]) == key {
			return &a.lookup, i
		}
	}
	for i := range a.tree {
		if visualKey("objects", i, a.tree[i]) == key {
			return &a.tree, i
		}
	}
	return nil, -1
}

func visualKey(section string, index int, node treeNode) string {
	if node.key != "" {
		return node.key
	}
	return fmt.Sprintf("%s:%d:%s", section, index, node.node.NodeID)
}

func insertTreeChildren(tree []treeNode, parentIndex int, children []treeNode) []treeNode {
	parentDepth := tree[parentIndex].depth
	end := parentIndex + 1
	for end < len(tree) && tree[end].depth > parentDepth {
		end++
	}
	result := make([]treeNode, 0, len(tree)-(end-parentIndex-1)+len(children))
	result = append(result, tree[:parentIndex+1]...)
	result = append(result, children...)
	result = append(result, tree[end:]...)
	return result
}
