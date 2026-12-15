// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT). See NOTICE.

package domcrawler

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// FormValue holds one ordered name/value pair from [Form.OrderedValues].
type FormValue struct {
	Name  string
	Value any
}

// Form represents an HTML <form> element and its fields, matching Symfony's
// Symfony\Component\DomCrawler\Form.
type Form struct {
	node       *Node // the <form> element
	button     *Node // the submit button (or the <form> element itself)
	currentURI string
	baseHref   string
	method     string // explicit override, or ""
	fields     *formFieldRegistry
}

// NewForm creates a Form from a <form> element or a submit button (<button>,
// <input type="submit|button|image">), matching Symfony's Form::__construct().
func NewForm(node *Node, currentURI string, method string, baseHref string) (*Form, error) {
	if node == nil || node.Type != ElementNode {
		return nil, invalidNode("Form requires an element node")
	}

	formNode, err := resolveFormNode(node)
	if err != nil {
		return nil, err
	}

	f := &Form{
		node:       formNode,
		button:     node,
		currentURI: currentURI,
		baseHref:   baseHref,
		method:     strings.ToUpper(method),
		fields:     newFormFieldRegistry(),
	}

	if err := validateElementBaseURI(f.rawURI(), f.currentURI); err != nil {
		return nil, err
	}

	if err := f.initialize(); err != nil {
		return nil, err
	}
	return f, nil
}

func resolveFormNode(node *Node) (*Node, error) {
	isSubmitButton := node.Name == "button" ||
		(node.Name == "input" && isOneOf(strings.ToLower(node.GetAttribute("type")), "submit", "button", "image"))

	if isSubmitButton {
		if node.HasAttribute("form") {
			formID := node.GetAttribute("form")
			var formEl *Node
			if node.OwnerDocument != nil {
				formEl = node.OwnerDocument.GetElementByID(formID)
			}
			if formEl == nil {
				return nil, invalidNode("the selected node has an invalid form attribute (%s)", formID)
			}
			return formEl, nil
		}
		cur := node
		for {
			cur = cur.Parent
			if cur == nil {
				return nil, invalidNode("the selected node does not have a form ancestor")
			}
			if cur.Type == ElementNode && cur.Name == "form" {
				return cur, nil
			}
		}
	}

	if node.Name != "form" {
		return nil, invalidNode("unable to submit on a %q tag", node.Name)
	}
	return node, nil
}

func (f *Form) initialize() error {
	// Add submitted button if it has a non-empty name.
	if f.button.Name != "form" && f.button.HasAttribute("name") && f.button.GetAttribute("name") != "" {
		if f.button.Name == "input" && strings.ToLower(f.button.GetAttribute("type")) == "image" {
			origName := f.button.GetAttribute("name")
			f.button.SetAttribute("value", "0")

			f.button.SetAttribute("name", origName+".x")
			if field, err := NewInputFormField(f.button); err == nil {
				f.Set(field)
			}
			f.button.SetAttribute("name", origName+".y")
			if field, err := NewInputFormField(f.button); err == nil {
				f.Set(field)
			}
			f.button.SetAttribute("name", origName)
		} else {
			if field, err := NewInputFormField(f.button); err == nil {
				f.Set(field)
			}
		}
	}

	// Determine topmost root to check whether form is attached to a Document.
	root := f.node
	for root.Parent != nil {
		root = root.Parent
	}

	var fieldNodes []*Node
	if root.Type != DocumentNode {
		fieldNodes = collectFormFieldNodes(f.node, "", false)
	} else if f.node.HasAttribute("id") {
		formID := f.node.GetAttribute("id")
		fieldNodes = collectFormFieldNodesInDoc(root, f.node, formID)
	} else {
		fieldNodes = collectFormFieldNodes(f.node, "", true)
	}

	for _, n := range fieldNodes {
		if err := f.addField(n); err != nil {
			return err
		}
	}

	if f.baseHref != "" && f.node.GetAttribute("action") != "" {
		f.currentURI = f.baseHref
	}
	return nil
}

func isFormControlTag(name string) bool {
	return name == "input" || name == "button" || name == "textarea" || name == "select"
}

func insideExcludedTemplate(n *Node) bool {
	hasTemplate := false
	hasTurboStream := false
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Type == ElementNode {
			if p.Name == "template" {
				hasTemplate = true
			}
			if p.Name == "turbo-stream" {
				hasTurboStream = true
			}
		}
	}
	return hasTemplate && !hasTurboStream
}

func collectFormFieldNodes(formNode *Node, _ string, requireNoFormAttr bool) []*Node {
	var out []*Node
	stack := []*Node{}
	for c := formNode.LastChild; c != nil; c = c.PrevSibling {
		stack = append(stack, c)
	}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n.Type == ElementNode {
			if isFormControlTag(n.Name) && !insideExcludedTemplate(n) {
				if !requireNoFormAttr || !n.HasAttribute("form") {
					out = append(out, n)
				}
			}
			for c := n.LastChild; c != nil; c = c.PrevSibling {
				stack = append(stack, c)
			}
		}
	}
	return out
}

func collectFormFieldNodesInDoc(docRoot, formNode *Node, formID string) []*Node {
	var out []*Node
	stack := []*Node{docRoot}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n.Type == ElementNode {
			if isFormControlTag(n.Name) && !insideExcludedTemplate(n) {
				if n.HasAttribute("form") {
					if n.GetAttribute("form") == formID {
						out = append(out, n)
					}
				} else if hasAncestorFormWithID(n, formID) {
					out = append(out, n)
				}
			}
		}
		for c := n.LastChild; c != nil; c = c.PrevSibling {
			stack = append(stack, c)
		}
	}
	_ = formNode
	return out
}

func hasAncestorFormWithID(n *Node, formID string) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Type == ElementNode && p.Name == "form" && p.HasAttribute("id") && p.GetAttribute("id") == formID {
			return true
		}
	}
	return false
}

func (f *Form) addField(node *Node) error {
	if !node.HasAttribute("name") || node.GetAttribute("name") == "" {
		return nil
	}
	nodeName := node.Name
	typ := strings.ToLower(node.GetAttribute("type"))

	switch {
	case nodeName == "select" || (nodeName == "input" && typ == "checkbox"):
		field, err := NewChoiceFormField(node)
		if err != nil {
			return err
		}
		f.Set(field)
	case nodeName == "input" && typ == "radio":
		name := node.GetAttribute("name")
		if existing, err := f.Get(name); err == nil {
			if choice, ok := existing.(*ChoiceFormField); ok {
				return choice.AddChoice(node)
			}
		}
		field, err := NewChoiceFormField(node)
		if err != nil {
			return err
		}
		f.Set(field)
	case nodeName == "input" && typ == "file":
		field, err := NewFileFormField(node)
		if err != nil {
			return err
		}
		f.Set(field)
	case nodeName == "input" && !isOneOf(typ, "submit", "button", "image", "reset"):
		field, err := NewInputFormField(node)
		if err != nil {
			return err
		}
		f.Set(field)
	case nodeName == "textarea":
		field, err := NewTextareaFormField(node)
		if err != nil {
			return err
		}
		f.Set(field)
	}
	return nil
}

// Node returns the <form> DOM element.
func (f *Form) Node() *Node { return f.node }

// FormNode returns the <form> DOM element (matching Symfony's Form::getFormNode()).
func (f *Form) FormNode() *Node { return f.node }

// Name returns the form's name attribute, or "" if absent.
func (f *Form) Name() string { return f.node.GetAttribute("name") }

// Method returns the uppercase HTTP submission method (respecting explicit
// overrides, button formmethod, and form method, defaulting to "GET").
func (f *Form) Method() string {
	if f.method != "" {
		return f.method
	}
	if f.button != f.node && f.button.GetAttribute("formmethod") != "" {
		return strings.ToUpper(f.button.GetAttribute("formmethod"))
	}
	if m := f.node.GetAttribute("method"); m != "" {
		return strings.ToUpper(m)
	}
	return "GET"
}

func (f *Form) rawURI() string {
	if f.button != f.node && f.button.GetAttribute("formaction") != "" {
		return f.button.GetAttribute("formaction")
	}
	return f.node.GetAttribute("action")
}

// URI resolves the form submission URI, merging query parameters with form
// field values for non-body methods (everything except POST, PUT, DELETE, PATCH),
// matching Symfony's Form::getUri().
func (f *Form) URI() (string, error) {
	uri, err := ResolveURI(f.rawURI(), f.currentURI)
	if err != nil {
		return "", err
	}
	if !isOneOf(f.Method(), "POST", "PUT", "DELETE", "PATCH") {
		base := uri
		fragment := ""
		if idx := strings.IndexByte(base, '#'); idx >= 0 {
			fragment = base[idx:]
			base = base[:idx]
		}
		rawQuery := ""
		if idx := strings.IndexByte(base, '?'); idx >= 0 {
			rawQuery = base[idx+1:]
			base = base[:idx]
		}

		// Mirror PHP: parse_str($query, $currentParameters);
		// http_build_query(array_merge($currentParameters, $this->getValues()), '', '&');
		merged := newOrderedPHPMap()
		if rawQuery != "" {
			parsePHPQueryInto(rawQuery, merged)
		}
		for _, entry := range f.OrderedValues() {
			merged.set(entry.Name, entry.Value)
		}
		qs := buildPHPQuery(merged)
		if qs != "" {
			uri = base + "?" + qs + fragment
		} else {
			uri = base + fragment
		}
	}
	return uri, nil
}

// SetValues updates multiple form fields by name.
func (f *Form) SetValues(values map[string]any) error {
	for name, value := range values {
		if err := f.fields.set(name, value); err != nil {
			return err
		}
	}
	return nil
}

// SetValue updates a single form field (or compound field) by name.
func (f *Form) SetValue(name string, value any) error {
	return f.fields.set(name, value)
}

// OrderedValues returns non-disabled, non-file submitted field values in
// deterministic DOM/registry order.
func (f *Form) OrderedValues() []FormValue {
	entries := f.fields.allOrdered()
	out := make([]FormValue, 0, len(entries))
	for _, e := range entries {
		if e.field.IsDisabled() {
			continue
		}
		if _, isFile := e.field.(*FileFormField); isFile {
			continue
		}
		if !e.field.HasValue() {
			continue
		}
		var val any
		if choice, ok := e.field.(*ChoiceFormField); ok {
			val = choice.SubmittedValue()
		} else {
			val = e.field.Value()
		}
		out = append(out, FormValue{Name: e.name, Value: val})
	}
	return out
}

// Values returns non-disabled, non-file submitted field values keyed by fully
// qualified field name, matching Symfony's Form::getValues().
func (f *Form) Values() map[string]any {
	ordered := f.OrderedValues()
	out := make(map[string]any, len(ordered))
	for _, entry := range ordered {
		out[entry.Name] = entry.Value
	}
	return out
}

// Files returns non-disabled file field values for POST, PUT, DELETE, and PATCH
// forms (empty map for GET and other methods), matching Symfony's Form::getFiles().
func (f *Form) Files() map[string]any {
	if !isOneOf(f.Method(), "POST", "PUT", "DELETE", "PATCH") {
		return map[string]any{}
	}
	out := make(map[string]any)
	for _, e := range f.fields.allOrdered() {
		if e.field.IsDisabled() {
			continue
		}
		if fileField, ok := e.field.(*FileFormField); ok {
			out[e.name] = fileField.Value()
		}
	}
	return out
}

// PHPValues returns submitted field values expanded using PHP bracket notation
// (for example "foo[bar]" becomes nested maps/slices), matching Symfony's
// Form::getPhpValues().
func (f *Form) PHPValues() map[string]any {
	result := newOrderedPHPMap()
	for _, entry := range f.OrderedValues() {
		single := newOrderedPHPMap()
		single.set(entry.Name, entry.Value)
		qs := buildPHPQuery(single)
		if qs == "" {
			continue
		}
		expanded := newOrderedPHPMap()
		parsePHPQueryInto(qs, expanded)
		if len(expanded.keys) == 0 {
			continue
		}
		firstKey := expanded.keys[0]
		varName := firstKey
		if len(entry.Name) >= len(firstKey) {
			varName = entry.Name[:len(firstKey)]
		}
		mergePHPValue(result, varName, expanded.vals[firstKey])
	}
	return phpMapToAnyMap(result)
}

// PHPFiles returns submitted file field values expanded using PHP bracket
// notation, matching Symfony's Form::getPhpFiles().
func (f *Form) PHPFiles() map[string]any {
	if !isOneOf(f.Method(), "POST", "PUT", "DELETE", "PATCH") {
		return map[string]any{}
	}
	result := newOrderedPHPMap()
	for _, e := range f.fields.allOrdered() {
		if e.field.IsDisabled() {
			continue
		}
		fileField, ok := e.field.(*FileFormField)
		if !ok {
			continue
		}
		val := fileField.Value()
		var mapped any
		if fu, ok := val.(FileUpload); ok {
			m := newOrderedPHPMap()
			m.set("name", fu.Name)
			m.set("type", fu.Type)
			m.set("tmp_name", fu.TmpName)
			m.set("error", strconv.Itoa(fu.Error))
			m.set("size", strconv.FormatInt(fu.Size, 10))
			mapped = m
		} else {
			mapped = val
		}
		single := newOrderedPHPMap()
		single.set(e.name, mapped)
		qs := buildPHPQuery(single)
		if qs == "" {
			continue
		}
		expanded := newOrderedPHPMap()
		parsePHPQueryInto(qs, expanded)
		if len(expanded.keys) == 0 {
			continue
		}
		firstKey := expanded.keys[0]
		varName := firstKey
		if len(e.name) >= len(firstKey) {
			varName = e.name[:len(firstKey)]
		}
		valExpanded := expanded.vals[firstKey]
		coercePHPFileInts(valExpanded)
		mergePHPValue(result, varName, valExpanded)
	}
	return phpMapToAnyMap(result)
}

func coercePHPFileInts(v any) {
	m, ok := v.(*orderedPHPMap)
	if !ok {
		return
	}
	for _, k := range m.keys {
		child := m.vals[k]
		if sub, isMap := child.(*orderedPHPMap); isMap {
			coercePHPFileInts(sub)
		} else if s, isStr := child.(string); isStr && (k == "size" || k == "error") && isAllDigits(s) {
			if n, err := strconv.Atoi(s); err == nil {
				m.vals[k] = n
			}
		}
	}
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// Has reports whether a field with the given name exists.
func (f *Form) Has(name string) bool { return f.fields.has(name) }

// Remove removes a field (and any compound children) by name.
func (f *Form) Remove(name string) { f.fields.remove(name) }

// Get returns a [FormField] or nested map[string]any of fields for name.
func (f *Form) Get(name string) (any, error) {
	node, err := f.fields.getNode(name)
	if err != nil {
		return nil, err
	}
	return node.toPublicValue(), nil
}

// Set adds or replaces a field in the form.
func (f *Form) Set(field FormField) { f.fields.add(field) }

// All returns all registered fields keyed by fully qualified name.
func (f *Form) All() map[string]FormField {
	entries := f.fields.allOrdered()
	out := make(map[string]FormField, len(entries))
	for _, e := range entries {
		out[e.name] = e.field
	}
	return out
}

// DisableValidation disables option validation on every [ChoiceFormField].
func (f *Form) DisableValidation() *Form {
	for _, e := range f.fields.allOrdered() {
		if choice, ok := e.field.(*ChoiceFormField); ok {
			choice.DisableValidation()
		}
	}
	return f
}

// Cleanup removes any temporary files created by [FileFormField] uploads in the form.
func (f *Form) Cleanup() error {
	var firstErr error
	for _, e := range f.fields.allOrdered() {
		if ff, ok := e.field.(*FileFormField); ok {
			if err := ff.Cleanup(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

// ---------------------------------------------------------------------------
// PHP-compatible http_build_query / parse_str / array_replace_recursive helpers
// ---------------------------------------------------------------------------

type orderedPHPMap struct {
	keys    []string
	vals    map[string]any
	nextIdx int
}

func newOrderedPHPMap() *orderedPHPMap {
	return &orderedPHPMap{vals: make(map[string]any)}
}

func (m *orderedPHPMap) set(key string, val any) {
	if key == "" {
		key = strconv.Itoa(m.nextIdx)
		m.nextIdx++
	} else if idx, err := strconv.Atoi(key); err == nil && idx >= m.nextIdx {
		m.nextIdx = idx + 1
	}
	if _, exists := m.vals[key]; !exists {
		m.keys = append(m.keys, key)
	}
	m.vals[key] = val
}

func buildPHPQuery(m *orderedPHPMap) string {
	var parts []string
	appendPHPQueryParts(&parts, "", m)
	return strings.Join(parts, "&")
}

func appendPHPQueryParts(parts *[]string, prefix string, val any) {
	switch v := val.(type) {
	case nil:
		return
	case *orderedPHPMap:
		for _, k := range v.keys {
			key := k
			if prefix != "" {
				key = prefix + "[" + k + "]"
			}
			appendPHPQueryParts(parts, key, v.vals[k])
		}
	case []string:
		for i, item := range v {
			key := strconv.Itoa(i)
			if prefix != "" {
				key = prefix + "[" + key + "]"
			}
			appendPHPQueryParts(parts, key, item)
		}
	case []any:
		for i, item := range v {
			key := strconv.Itoa(i)
			if prefix != "" {
				key = prefix + "[" + key + "]"
			}
			appendPHPQueryParts(parts, key, item)
		}
	case string:
		*parts = append(*parts, phpURLEncode(prefix)+"="+phpURLEncode(v))
	case int:
		*parts = append(*parts, phpURLEncode(prefix)+"="+phpURLEncode(strconv.Itoa(v)))
	case int64:
		*parts = append(*parts, phpURLEncode(prefix)+"="+phpURLEncode(strconv.FormatInt(v, 10)))
	case bool:
		if v {
			*parts = append(*parts, phpURLEncode(prefix)+"=1")
		} else {
			*parts = append(*parts, phpURLEncode(prefix)+"=0")
		}
	default:
		*parts = append(*parts, phpURLEncode(prefix)+"="+phpURLEncode(fmt.Sprint(v)))
	}
}

// phpURLEncode mirrors PHP's urlencode (RFC 1738 / application/x-www-form-urlencoded).
func phpURLEncode(s string) string {
	return url.QueryEscape(s)
}

func parsePHPQueryInto(rawQuery string, root *orderedPHPMap) {
	for _, pair := range strings.Split(rawQuery, "&") {
		if pair == "" {
			continue
		}
		rawKey, rawVal, hasEq := strings.Cut(pair, "=")
		key, err := url.QueryUnescape(rawKey)
		if err != nil {
			key = rawKey
		}
		val := ""
		if hasEq {
			if decoded, err := url.QueryUnescape(rawVal); err == nil {
				val = decoded
			} else {
				val = rawVal
			}
		}

		// PHP parse_str strips leading spaces from top-level key and replaces
		// spaces and dots in top-level key before '[' with '_'.
		key = strings.TrimLeft(key, " ")
		if key == "" {
			continue
		}

		if bracket := strings.IndexByte(key, '['); bracket >= 0 {
			top := phpMangleVarName(key[:bracket])
			rest := key[bracket:]
			if !strings.Contains(rest, "]") {
				// Unclosed '[' is treated as part of top-level name with '[' -> '_'.
				root.set(phpMangleVarName(key), val)
				continue
			}
			var segs []string
			segs = append(segs, top)
			for len(rest) > 0 && rest[0] == '[' {
				closeIdx := strings.IndexByte(rest, ']')
				if closeIdx < 0 {
					break
				}
				segs = append(segs, rest[1:closeIdx])
				rest = rest[closeIdx+1:]
			}
			setPHPPath(root, segs, val)
		} else {
			root.set(phpMangleVarName(key), val)
		}
	}
}

func phpMangleVarName(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' || c == '.' || c == '[' {
			b.WriteByte('_')
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

func setPHPPath(root *orderedPHPMap, segs []string, val any) {
	cur := root
	for i := 0; i < len(segs)-1; i++ {
		seg := segs[i]
		if seg == "" {
			child := newOrderedPHPMap()
			cur.set("", child)
			cur = child
			continue
		}
		existing, ok := cur.vals[seg]
		if !ok {
			child := newOrderedPHPMap()
			cur.set(seg, child)
			cur = child
			continue
		}
		child, isMap := existing.(*orderedPHPMap)
		if !isMap {
			child = newOrderedPHPMap()
			cur.set(seg, child)
		}
		cur = child
	}
	cur.set(segs[len(segs)-1], val)
}

func mergePHPValue(dst *orderedPHPMap, key string, val any) {
	existing, exists := dst.vals[key]
	if !exists {
		dst.set(key, val)
		return
	}
	dstSub, dstIsMap := existing.(*orderedPHPMap)
	srcSub, srcIsMap := val.(*orderedPHPMap)
	if dstIsMap && srcIsMap {
		for _, k := range srcSub.keys {
			mergePHPValue(dstSub, k, srcSub.vals[k])
		}
		return
	}
	dst.set(key, val)
}

func phpMapToAnyMap(m *orderedPHPMap) map[string]any {
	out := make(map[string]any, len(m.keys))
	for _, k := range m.keys {
		out[k] = phpValToGo(m.vals[k])
	}
	return out
}

func phpValToGo(v any) any {
	m, ok := v.(*orderedPHPMap)
	if !ok {
		return v
	}
	// If keys are dense 0..N-1 integers in order, represent as []any (matching JSON arrays from PHP list arrays).
	if isPHPList(m) {
		out := make([]any, len(m.keys))
		for i, k := range m.keys {
			out[i] = phpValToGo(m.vals[k])
		}
		return out
	}
	return phpMapToAnyMap(m)
}

func isPHPList(m *orderedPHPMap) bool {
	if len(m.keys) == 0 {
		return true
	}
	for i, k := range m.keys {
		if k != strconv.Itoa(i) {
			return false
		}
	}
	return true
}

func isOneOf(s string, options ...string) bool {
	for _, o := range options {
		if s == o {
			return true
		}
	}
	return false
}
