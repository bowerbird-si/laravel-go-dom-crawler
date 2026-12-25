// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT), `FormFieldRegistry.php`. See NOTICE.

package domcrawler

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// FieldEntry is an entry of a form's registry: a single field, or the compound group of the
// fields whose name continues under a bracket, as `user[name]` and `user[age]` lie under `user`.
type FieldEntry struct {
	// Field is the entry when it is a single field, and nil for a group.
	Field FormField
	// Group holds the entries of a compound group in their order, each under its own Key, and
	// is nil for a single field.
	Group []FieldEntry
	// Key is the part of the name the entry sits under in its group.
	Key string
}

// IsGroup tells whether the entry is a compound group.
func (e FieldEntry) IsGroup() bool { return e.Group != nil }

// InputValueKind tells which value an [InputValue] holds.
type InputValueKind uint8

const (
	inputString InputValueKind = iota
	inputBool
	inputList
	inputMap
)

// InputValue is a value for [Form.SetValues] or [Form.SetField]: a string, a boolean for a
// checkbox, a list for a field that takes several values or for `foo[]`, or a map for a compound
// name such as `user[name]`.
type InputValue struct {
	kind   InputValueKind
	str    string
	b      bool
	list   []InputValue
	keys   []string
	values map[string]InputValue
}

// InputStringValue is a string value.
func InputStringValue(value string) InputValue { return InputValue{kind: inputString, str: value} }

// InputBoolValue is a boolean value, for a checkbox.
func InputBoolValue(value bool) InputValue { return InputValue{kind: inputBool, b: value} }

// InputListValue is a list of values, in their order.
func InputListValue(values ...InputValue) InputValue {
	return InputValue{kind: inputList, list: values}
}

// InputStringsValue is a list of string values.
func InputStringsValue(values ...string) InputValue {
	list := make([]InputValue, len(values))
	for i, value := range values {
		list[i] = InputStringValue(value)
	}
	return InputValue{kind: inputList, list: list}
}

// ValuePair is one entry of a map value, under its key.
type ValuePair struct {
	Key   string
	Value InputValue
}

// InputMapValue is a map of values, as PHP keeps the keys of an array, in their order.
func InputMapValue(entries ...ValuePair) InputValue {
	value := InputValue{kind: inputMap, values: map[string]InputValue{}}
	for _, entry := range entries {
		if _, seen := value.values[entry.Key]; !seen {
			value.keys = append(value.keys, entry.Key)
		}
		value.values[entry.Key] = entry.Value
	}
	return value
}

// inputValueOf reads a Go value as an input value: a string, a bool, a nil (the empty string), a
// list ([]string or []any), a map (map[string]any, in the order of its keys), or a number (as
// PHP's `(string)` cast writes it).
func inputValueOf(value any) InputValue {
	switch v := value.(type) {
	case nil:
		return InputStringValue("")
	case string:
		return InputStringValue(v)
	case bool:
		return InputBoolValue(v)
	case []string:
		return InputStringsValue(v...)
	case []any:
		list := make([]InputValue, len(v))
		for i, item := range v {
			list[i] = inputValueOf(item)
		}
		return InputValue{kind: inputList, list: list}
	case InputValue:
		return v
	case map[string]any:
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		entries := make([]ValuePair, 0, len(keys))
		for _, key := range keys {
			entries = append(entries, ValuePair{Key: key, Value: inputValueOf(v[key])})
		}
		return InputMapValue(entries...)
	case int:
		return InputStringValue(strconv.Itoa(v))
	case int64:
		return InputStringValue(strconv.FormatInt(v, 10))
	case float64:
		return InputStringValue(phpFloatString(v))
	case fmt.Stringer:
		return InputStringValue(v.String())
	}
	return InputStringValue("")
}

// InputValues builds the values for [Crawler.Form] and [Form.SetValues] from a Go map, with its
// keys in order, so that a map gives the same result on every run. [Form.SetField] says how it
// reads each value.
func InputValues(values map[string]any) []ValuePair {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	entries := make([]ValuePair, 0, len(keys))
	for _, key := range keys {
		entries = append(entries, ValuePair{Key: key, Value: inputValueOf(values[key])})
	}
	return entries
}

// registryGroup is an ordered map from a segment of a name to an entry. A key that was removed
// leaves an empty place in the order: no segment is empty, as an empty one is counted.
type registryGroup struct {
	keys    []string
	places  map[string]int
	entries map[string]*registryEntry
}

func newRegistryGroup() *registryGroup {
	return &registryGroup{places: map[string]int{}, entries: map[string]*registryEntry{}}
}

func (g *registryGroup) get(key string) *registryEntry { return g.entries[key] }

// set replaces the entry under key, or adds it at the end.
func (g *registryGroup) set(key string, entry *registryEntry) {
	if _, exists := g.entries[key]; !exists {
		g.places[key] = len(g.keys)
		g.keys = append(g.keys, key)
	}
	g.entries[key] = entry
}

// remove takes the entry under key out, keeping the others in their order, in the time PHP's
// `unset()` takes whatever the group holds.
func (g *registryGroup) remove(key string) {
	if place, exists := g.places[key]; exists {
		g.keys[place] = ""
		delete(g.places, key)
		delete(g.entries, key)
	}
}

// each visits the entries in their order.
func (g *registryGroup) each(visit func(key string, entry *registryEntry)) {
	for _, key := range g.keys {
		if key != "" {
			visit(key, g.entries[key])
		}
	}
}

// indexCounter tells, for one group, where `$target[]` appends: one more than the largest
// integer key the group ever had, also after a removal; children are the groups below it.
type indexCounter struct {
	next     int64
	children map[string]*indexCounter
}

func (c *indexCounter) child(key string) *indexCounter {
	if c.children == nil {
		c.children = map[string]*indexCounter{}
	}
	if _, ok := c.children[key]; !ok {
		c.children[key] = &indexCounter{}
	}
	return c.children[key]
}

// formFieldRegistry stores the fields of a form by browser bracket notation (`foo[bar][0]`),
// matching `Symfony\Component\DomCrawler\FormFieldRegistry`.
type formFieldRegistry struct {
	fields      *registryGroup
	nextIndexes *indexCounter
	maxDepth    int
}

func newFormFieldRegistry(maxDepth int) *formFieldRegistry {
	return &formFieldRegistry{fields: newRegistryGroup(), nextIndexes: &indexCounter{}, maxDepth: maxDepth}
}

// Add registers or replaces a field, matching `FormFieldRegistry::add()`.
func (r *formFieldRegistry) add(field FormField) error {
	segments, err := splitSegments(field.Name(), r.maxDepth)
	if err != nil {
		return err
	}
	r.insert(r.fields, r.nextIndexes, segments, field)
	return nil
}

// Remove takes a field or a compound group out by name, matching `FormFieldRegistry::remove()`.
func (r *formFieldRegistry) remove(name string) error {
	segments, err := splitSegments(name, r.maxDepth)
	if err != nil {
		return err
	}
	return removeSegments(r.fields, segments)
}

func (r *formFieldRegistry) has(name string) bool {
	_, err := r.getEntry(name)
	return err == nil
}

// getEntry is `FormFieldRegistry::get()`.
func (r *formFieldRegistry) getEntry(name string) (*registryEntry, error) {
	segments, err := splitSegments(name, r.maxDepth)
	if err != nil {
		return nil, err
	}
	return getSegments(r.fields, segments)
}

// set sets the value of a field, or the leaves of an array on their paths, matching
// `FormFieldRegistry::set()`.
func (r *formFieldRegistry) set(name string, value InputValue) error {
	isArray := value.kind == inputList || value.kind == inputMap

	// A choice takes an array itself. Any other field has the leaves of an array set by their
	// paths, which fails where the field is not a group.
	entry, err := r.getEntry(name)
	if err != nil {
		return err
	}
	if isArray {
		if choice, ok := entry.field.(*ChoiceFormField); ok {
			return choice.selectValues(value)
		}
	}

	// An array has its leaves set by their paths, whatever the entry is: under a group they are
	// fields, and under any other field the first path is unreachable. A group takes no other
	// value. As in PHP's `walk()`, the leaves are all listed first, so it is the first of them
	// that is unreachable which fails.
	if isArray {
		var leaves []valuePath
		walkInput(name, value, &leaves)
		for _, leaf := range leaves {
			if err := r.set(leaf.path, leaf.value); err != nil {
				return err
			}
		}
		return nil
	}

	if entry.field == nil {
		return newError(KindInvalidFieldOperation, "Cannot set value on a compound field \"%s\".", name)
	}
	if choice, ok := entry.field.(*ChoiceFormField); ok && value.kind == inputBool {
		return choice.selectInput(ChoiceBool(value.b))
	}
	text := value.str
	if value.kind == inputBool {
		// PHP changes `true` to "1" and `false` to "" for a `?string` argument.
		if value.b {
			text = "1"
		}
	}
	return entry.field.SetValue(text)
}

// valuePath is a leaf of an array set on a field name, with the path it is set on.
type valuePath struct {
	path  string
	value InputValue
}

// walkInput is `FormFieldRegistry::walk()` of an array set on base: each leaf with its path, in
// the order the array has it.
func walkInput(base string, value InputValue, out *[]valuePath) {
	switch value.kind {
	case inputList:
		for index, item := range value.list {
			walkInput(childPath(base, strconv.Itoa(index)), item, out)
		}
	case inputMap:
		for _, key := range value.keys {
			walkInput(childPath(base, key), value.values[key], out)
		}
	default:
		*out = append(*out, valuePath{path: base, value: value})
	}
}

// childPath is the path `walk()` lists an entry of the array set on base: `[key]` joins a base,
// except that PHP takes "" and "0" for no base and lists the entry under its own key.
func childPath(base, key string) string {
	if base == "" || base == "0" {
		return key
	}
	return base + "[" + key + "]"
}

type registryEntry struct {
	field FormField
	group *registryGroup
}

// insert is `FormFieldRegistry::add()` from one group: an empty segment appends, and the path of
// each group tells where that appends.
func (r *formFieldRegistry) insert(group *registryGroup, counter *indexCounter, segments []string, field FormField) {
	if len(segments) == 0 {
		return
	}
	first, rest := segments[0], segments[1:]

	next := counter.next
	key := first
	if first == "" {
		counter.next = next + 1
		key = strconv.FormatInt(next, 10)
	} else if intKey, ok := phpIntKey(first); ok {
		if after := saturatingAdd(intKey, 1); after > next {
			counter.next = after
		}
	}

	if len(rest) == 0 {
		group.set(key, &registryEntry{field: field})
		return
	}
	if existing := group.get(key); existing == nil || existing.group == nil {
		// A new array, which starts counting at 0 whatever the group held before.
		group.set(key, &registryEntry{group: newRegistryGroup()})
		counter.child(key).next = 0
	}
	r.insert(group.get(key).group, counter.child(key), rest, field)
}

// removeSegments is `FormFieldRegistry::remove()`: a path that stops early, at what is not a
// group, removes nothing, except that PHP stops with an error when a field is the parent of the
// last segment.
func removeSegments(group *registryGroup, segments []string) error {
	if len(segments) == 0 {
		return nil
	}
	first, rest := segments[0], segments[1:]
	if len(rest) == 0 {
		group.remove(first)
		return nil
	}
	entry := group.get(first)
	switch {
	case entry == nil:
		return nil
	case entry.group != nil:
		return removeSegments(entry.group, rest)
	case len(rest) == 1:
		// `unset($target[array_shift($segments)])` on the field.
		return newError(KindFieldAsArray, "Cannot use object of type Symfony\\Component\\DomCrawler\\Field\\%s as array", fieldClassName(entry.field))
	}
	return nil
}

func fieldClassName(field FormField) string {
	switch field.(type) {
	case *InputFormField:
		return "InputFormField"
	case *TextareaFormField:
		return "TextareaFormField"
	case *ChoiceFormField:
		return "ChoiceFormField"
	}
	return "FileFormField"
}

func getSegments(group *registryGroup, segments []string) (*registryEntry, error) {
	if len(segments) == 0 {
		return nil, fieldNotFound("")
	}
	first, rest := segments[0], segments[1:]
	entry := group.get(first)
	if entry == nil {
		return nil, fieldNotFound(first)
	}
	if len(rest) == 0 {
		return entry, nil
	}
	if entry.group != nil {
		return getSegments(entry.group, rest)
	}
	return nil, fieldNotFound(rest[0])
}

// all lists every leaf field with its fully qualified name, in insertion order, as
// `FormFieldRegistry::all()` fills its array: a field listed under the name of an earlier one
// replaces it in its place. Only a name under the falsy top-level key `0` can bring that about:
// `0[a]` is listed as `a`, where it replaces the field `a` that came before it.
func (r *formFieldRegistry) all() []namedField {
	var listed []namedField
	walkEntries(r.fields, "", &listed)
	places := make(map[string]int, len(listed))
	out := make([]namedField, 0, len(listed))
	for _, item := range listed {
		if place, seen := places[item.name]; seen {
			out[place].field = item.field
		} else {
			places[item.name] = len(out)
			out = append(out, item)
		}
	}
	return out
}

// forEachField calls f on every leaf field.
func (r *formFieldRegistry) forEachField(f func(FormField)) {
	walkEntriesMut(r.fields, f)
}

// entry is the public view of what the name reaches: a field, or the entries of a group.
func entryView(entry *registryEntry, key string) FieldEntry {
	if entry.group == nil {
		return FieldEntry{Field: entry.field, Key: key}
	}
	view := FieldEntry{Group: []FieldEntry{}, Key: key}
	entry.group.each(func(k string, inner *registryEntry) {
		view.Group = append(view.Group, entryView(inner, k))
	})
	return view
}

type namedField struct {
	name  string
	field FormField
}

func walkEntries(group *registryGroup, base string, out *[]namedField) {
	group.each(func(key string, entry *registryEntry) {
		// `$path = $base ? sprintf('%s[%s]', $base, $k) : $k`: the top-level key `0` is a falsy
		// base, so what lies under it is listed by its own key.
		path := childPath(base, key)
		if entry.group == nil {
			*out = append(*out, namedField{path, entry.field})
		} else {
			walkEntries(entry.group, path, out)
		}
	})
}

func walkEntriesMut(group *registryGroup, f func(FormField)) {
	group.each(func(_ string, entry *registryEntry) {
		if entry.group == nil {
			f(entry.field)
		} else {
			walkEntriesMut(entry.group, f)
		}
	})
}

// splitSegments splits a field name into bracket segments, matching
// `FormFieldRegistry::getSegments()`.
//
// For example "base[foo][3][]" gives ["base", "foo", "3", ""]. A name that starts with a bracket
// is one segment. PHP's pattern stops at a newline: what follows one in the name is dropped, and
// the rest of the bracket part, or all of it without a closing bracket, is the last segment.
func splitSegments(name string, maxDepth int) ([]string, error) {
	firstBracket := strings.IndexByte(name, '[')
	if firstBracket <= 0 {
		return []string{name}, nil
	}

	stop := len(name)
	if newline := strings.IndexByte(name[firstBracket:], '\n'); newline >= 0 {
		stop = firstBracket + newline
	}
	segments := []string{name[:firstBracket]}
	extra := name[firstBracket:stop]
	for len(extra) > 0 {
		if len(segments) >= maxDepth {
			return nil, limitExceeded("max_form_field_depth", maxDepth)
		}
		// `^\[(?P<segment>.*?)\]`: the text up to the first closing bracket.
		if close := strings.IndexByte(extra[1:], ']'); strings.HasPrefix(extra, "[") && close >= 0 {
			segments = append(segments, extra[1:1+close])
			extra = extra[close+2:]
			continue
		}
		segments = append(segments, extra)
		break
	}

	return segments, nil
}
