// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT). See NOTICE.

package domcrawler

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// registryNode is either a leaf FormField or an ordered map of child segments,
// mirroring PHP's ordered associative arrays inside FormFieldRegistry.
type registryNode struct {
	isMap    bool
	field    FormField
	keys     []string
	children map[string]*registryNode
	nextIdx  int
}

func newRegistryMap() *registryNode {
	return &registryNode{
		isMap:    true,
		children: make(map[string]*registryNode),
	}
}

func (n *registryNode) setChild(key string, child *registryNode) {
	if key == "" {
		key = strconv.Itoa(n.nextIdx)
		n.nextIdx++
	} else if idx, err := strconv.Atoi(key); err == nil && idx >= n.nextIdx {
		n.nextIdx = idx + 1
	}
	if _, exists := n.children[key]; !exists {
		n.keys = append(n.keys, key)
	}
	n.children[key] = child
}

func (n *registryNode) deleteChild(key string) {
	if _, exists := n.children[key]; !exists {
		return
	}
	delete(n.children, key)
	for i, k := range n.keys {
		if k == key {
			n.keys = append(n.keys[:i], n.keys[i+1:]...)
			break
		}
	}
}

func (n *registryNode) toPublicValue() any {
	if !n.isMap {
		return n.field
	}
	m := make(map[string]any, len(n.children))
	for _, k := range n.keys {
		m[k] = n.children[k].toPublicValue()
	}
	return m
}

type orderedFieldEntry struct {
	name  string
	field FormField
}

type formFieldRegistry struct {
	root *registryNode
}

func newFormFieldRegistry() *formFieldRegistry {
	return &formFieldRegistry{root: newRegistryMap()}
}

func (r *formFieldRegistry) add(field FormField) {
	segments := fieldNameSegments(field.Name())
	cur := r.root
	for i, seg := range segments {
		if !cur.isMap {
			cur.isMap = true
			cur.field = nil
			cur.keys = nil
			cur.children = make(map[string]*registryNode)
			cur.nextIdx = 0
		}
		isLast := i == len(segments)-1
		if seg == "" {
			next := &registryNode{}
			if !isLast {
				next = newRegistryMap()
			}
			cur.setChild("", next)
			cur = next
			continue
		}
		child, exists := cur.children[seg]
		if !exists {
			if isLast {
				child = &registryNode{}
			} else {
				child = newRegistryMap()
			}
			cur.setChild(seg, child)
		}
		cur = child
	}
	cur.isMap = false
	cur.field = field
	cur.keys = nil
	cur.children = nil
}

func (r *formFieldRegistry) remove(name string) {
	segments := fieldNameSegments(name)
	cur := r.root
	for len(segments) > 1 {
		seg := segments[0]
		segments = segments[1:]
		if !cur.isMap {
			return
		}
		next, ok := cur.children[seg]
		if !ok {
			return
		}
		cur = next
	}
	if cur.isMap {
		cur.deleteChild(segments[0])
	}
}

func (r *formFieldRegistry) getNode(name string) (*registryNode, error) {
	segments := fieldNameSegments(name)
	cur := r.root
	for _, seg := range segments {
		if !cur.isMap {
			return nil, invalidArg("unreachable field %q", seg)
		}
		next, ok := cur.children[seg]
		if !ok {
			return nil, invalidArg("unreachable field %q", seg)
		}
		cur = next
	}
	return cur, nil
}

func (r *formFieldRegistry) has(name string) bool {
	_, err := r.getNode(name)
	return err == nil
}

func (r *formFieldRegistry) set(name string, value any) error {
	target, err := r.getNode(name)
	if err != nil {
		return err
	}
	if !target.isMap {
		// Leaf FormField
		if choice, ok := target.field.(*ChoiceFormField); ok {
			return choice.SetValue(value)
		}
		if _, isMap := value.(map[string]any); !isMap {
			if _, isSlice, _ := asStringSlice(value); !isSlice {
				return target.field.SetValue(value)
			}
		}
	}

	// Compound value (map or slice) applied recursively to sub-fields.
	switch v := value.(type) {
	case map[string]any:
		for k, sub := range v {
			if err := r.set(fmt.Sprintf("%s[%s]", name, k), sub); err != nil {
				return err
			}
		}
		return nil
	case map[string]string:
		for k, sub := range v {
			if err := r.set(fmt.Sprintf("%s[%s]", name, k), sub); err != nil {
				return err
			}
		}
		return nil
	case []string:
		for i, sub := range v {
			if err := r.set(fmt.Sprintf("%s[%d]", name, i), sub); err != nil {
				return err
			}
		}
		return nil
	case []any:
		for i, sub := range v {
			if err := r.set(fmt.Sprintf("%s[%d]", name, i), sub); err != nil {
				return err
			}
		}
		return nil
	default:
		return invalidArg("cannot set value on a compound field %q", name)
	}
}

func (r *formFieldRegistry) allOrdered() []orderedFieldEntry {
	var out []orderedFieldEntry
	walkRegistry(r.root, "", &out)
	return out
}

func walkRegistry(node *registryNode, base string, out *[]orderedFieldEntry) {
	if !node.isMap {
		if node.field != nil {
			*out = append(*out, orderedFieldEntry{name: base, field: node.field})
		}
		return
	}
	for _, k := range node.keys {
		child := node.children[k]
		path := k
		if base != "" {
			path = base + "[" + k + "]"
		}
		if child.isMap {
			walkRegistry(child, path, out)
		} else if child.field != nil {
			*out = append(*out, orderedFieldEntry{name: path, field: child.field})
		}
	}
}

var (
	segmentBaseRe  = regexp.MustCompile(`^([^[]+)(\[.*|$)`)
	segmentExtraRe = regexp.MustCompile(`^\[(.*?)\](.*)$`)
)

// fieldNameSegments mirrors Symfony's FormFieldRegistry::getSegments().
func fieldNameSegments(name string) []string {
	if !strings.Contains(name, "[") {
		return []string{name}
	}
	m := segmentBaseRe.FindStringSubmatch(name)
	if m == nil {
		return []string{name}
	}
	segments := []string{m[1]}
	extra := m[2]
	for extra != "" {
		if em := segmentExtraRe.FindStringSubmatch(extra); em != nil {
			segments = append(segments, em[1])
			extra = em[2]
		} else {
			segments = append(segments, extra)
			break
		}
	}
	return segments
}
