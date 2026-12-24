// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT), `Form.php`. See NOTICE.

package domcrawler

import (
	"math"
	"strconv"
	"strings"
)

// FormValue is one field of a form with its value, in the order the form lists its fields.
type FormValue struct {
	// Name is the field's fully qualified name, as `user[name]`.
	Name string
	// Value is a string, a []string for a field with several values, a [FileUpload], or nil.
	Value any
}

// Form is an HTML `<form>` selected directly or through one of its submit buttons, matching
// `Symfony\Component\DomCrawler\Form`.
type Form struct {
	doc            *Document
	formNode       *Node
	buttonNode     *Node
	currentURI     string
	baseHref       string
	methodOverride string
	fields         *formFieldRegistry
}

// NewForm creates a [Form] from a `<form>` element or a submit `<button>` or `<input>`, matching
// `new Form($node, $currentUri, $method, $baseHref)`: currentURI is the page's URI, method
// overrides the form's method when it is not empty.
func NewForm(node *Node, currentURI, method, baseHref string) (*Form, error) {
	return newForm(node, currentURI, method, baseHref)
}

func newForm(node *Node, currentURI, method, baseHref string) (*Form, error) {
	formNode, err := resolveFormNode(node)
	if err != nil {
		return nil, err
	}
	override := ""
	if method != "" {
		override = asciiUppercase(method)
	}
	form := &Form{
		doc:            node.OwnerDocument,
		formNode:       formNode,
		buttonNode:     node,
		currentURI:     currentURI,
		baseHref:       baseHref,
		methodOverride: override,
	}
	maxDepth := 64
	if node.OwnerDocument != nil {
		maxDepth = node.OwnerDocument.limits.MaxFormFieldDepth
	}
	form.fields = newFormFieldRegistry(maxDepth)

	// Validate the base URI against the raw action before the current URI moves for `<base href>`.
	rawURI := rawFormURI(formNode, node)
	if err := validateElementBaseURI(rawURI, currentURI); err != nil {
		return nil, err
	}
	if err := form.initialize(); err != nil {
		return nil, err
	}
	return form, nil
}

func resolveFormNode(node *Node) (*Node, error) {
	if node == nil || node.Type != ElementNode {
		return nil, notAnElement(phpNodeTypeOf(node))
	}
	isButton := node.Name == "button" ||
		node.Name == "input" && strings.Contains("|submit|button|image|", "|"+asciiLowercase(node.GetAttribute("type"))+"|")
	if isButton {
		if formID, has := node.attr("form"); has {
			if node.OwnerDocument == nil || node.OwnerDocument.GetElementByID(formID) == nil {
				return nil, newError(KindMissingFormAncestor, "The selected node has an invalid form attribute (%s).", formID)
			}
			return node.OwnerDocument.GetElementByID(formID), nil
		}
		for cur := node.Parent; cur != nil; cur = cur.Parent {
			if cur.Type == ElementNode && cur.Name == "form" {
				return cur, nil
			}
		}
		return nil, newError(KindMissingFormAncestor, "The selected node does not have a form ancestor.")
	}
	if node.Name == "form" {
		return node, nil
	}
	return nil, newError(KindLogic, "Unable to submit on a \"%s\" tag.", node.Name)
}

func rawFormURI(formNode, buttonNode *Node) string {
	if buttonNode != formNode {
		if action, has := buttonNode.attr("formaction"); has && action != "" {
			return action
		}
	}
	return formNode.GetAttribute("action")
}

func (f *Form) initialize() error {
	// 1. Add the clicked submit button when it has a name: a name PHP sees as false, "" or "0",
	// does not count.
	if button := f.buttonNode; button != f.formNode {
		if name, has := button.attr("name"); has && name != "" && name != "0" {
			if button.Name == "input" && asciiLowercase(button.GetAttribute("type")) == "image" {
				if err := f.fields.add(newImageCoordinateField(button, name+".x", "0")); err != nil {
					return err
				}
				if err := f.fields.add(newImageCoordinateField(button, name+".y", "0")); err != nil {
					return err
				}
			} else {
				field, err := NewInputFormField(button)
				if err != nil {
					return err
				}
				if err := f.fields.add(field); err != nil {
					return err
				}
			}
		}
	}

	// 2. Collect the form control nodes in document order, as `Form::initialize()` lists them.
	for _, node := range collectFormFieldNodes(f.formNode) {
		if err := f.addDOMField(node); err != nil {
			return err
		}
	}

	// 3. Apply <base href> when the form has a non-empty action attribute
	if f.baseHref != "" && f.formNode.GetAttribute("action") != "" {
		f.currentURI = f.baseHref
	}
	return nil
}

func (f *Form) addDOMField(node *Node) error {
	name, has := node.attr("name")
	if !has || name == "" || name == "0" {
		return nil
	}
	inputType := asciiLowercase(node.GetAttribute("type"))
	switch {
	case node.Name == "select" || node.Name == "input" && inputType == "checkbox":
		choice, err := NewChoiceFormField(node)
		if err != nil {
			return err
		}
		return f.fields.add(choice)
	case node.Name == "input" && inputType == "radio":
		if existing, err := f.fields.getEntry(name); err == nil {
			if choice, ok := existing.field.(*ChoiceFormField); ok {
				return choice.AddChoice(node)
			}
		}
		choice, err := NewChoiceFormField(node)
		if err != nil {
			return err
		}
		return f.fields.add(choice)
	case node.Name == "input" && inputType == "file":
		file, err := NewFileFormField(node)
		if err != nil {
			return err
		}
		return f.fields.add(file)
	case node.Name == "input" && !strings.Contains("|submit|button|image|reset|", "|"+inputType+"|"):
		input, err := NewInputFormField(node)
		if err != nil {
			return err
		}
		return f.fields.add(input)
	case node.Name == "textarea":
		textarea, err := NewTextareaFormField(node)
		if err != nil {
			return err
		}
		return f.fields.add(textarea)
	}
	return nil
}

// Node returns the `<form>` element, matching `Form::getFormNode()`.
func (f *Form) Node() *Node { return f.formNode }

// Document returns the document the form is in.
func (f *Form) Document() *Document { return f.doc }

// Name returns the form's `name` attribute, or "" when it has none, matching `Form::getName()`.
func (f *Form) Name() string { return f.formNode.GetAttribute("name") }

// Method returns the HTTP method in upper case: the one given to [NewForm] when it is not empty,
// else the button's `formmethod` when it is not empty, else the form's `method`, else "GET". It
// matches `Form::getMethod()`.
func (f *Form) Method() string {
	if f.methodOverride != "" {
		return f.methodOverride
	}
	if f.buttonNode != f.formNode {
		if method := f.buttonNode.GetAttribute("formmethod"); method != "" {
			return asciiUppercase(method)
		}
	}
	if method := f.formNode.GetAttribute("method"); method != "" {
		return asciiUppercase(method)
	}
	return "GET"
}

func (f *Form) maxInputVars() int {
	if f.doc != nil {
		return f.doc.limits.MaxInputVars
	}
	return DefaultLimits().MaxInputVars
}

// URI returns the URI the form is submitted to: the action resolved against the page's URI and,
// for a form that sends its fields in the query string, with their values added to it, as
// `http_build_query(array_merge(parse_str($oldQuery), $values))` writes it. It matches
// `Form::getUri()`.
func (f *Form) URI() (string, error) {
	uri, err := resolveAgainstURI(rawFormURI(f.formNode, f.buttonNode), f.currentURI)
	if err != nil {
		return "", err
	}
	if method := f.Method(); method != "POST" && method != "PUT" && method != "DELETE" && method != "PATCH" {
		end := strings.IndexAny(uri, "?#")
		if end < 0 {
			end = len(uri)
		}
		base := uri[:end]
		fragmentAt := strings.IndexByte(uri, '#')
		fragment := ""
		if fragmentAt >= 0 {
			fragment = uri[fragmentAt:]
		}

		// `parse_url($uri, PHP_URL_QUERY)`, where PHP writes `_` for a control character.
		queryEnd := len(uri)
		if fragmentAt >= 0 {
			queryEnd = fragmentAt
		}
		query, hasQuery := "", false
		if end < len(uri) && uri[end] == '?' {
			query, hasQuery = uri[end+1:queryEnd], true
		}
		current := newPHPArray()
		if hasQuery && query != "" && query != "0" {
			bytes := []byte(query)
			for i, b := range bytes {
				if b < 0x20 || b == 0x7F {
					bytes[i] = '_'
				}
			}
			current = parseStr(decodeUTF8Lossy(bytes), f.maxInputVars())
		}
		values := newPHPArray()
		for _, item := range f.values() {
			values.set(newPHPKey(item.name), submittedValue(item.field))
		}
		built := httpBuildQuery(arrayMerge(current, values))
		if built == "" {
			uri = base + fragment
		} else {
			uri = base + "?" + built + fragment
		}
	}
	return uri, nil
}

// SetValues sets the values of several fields at once, in the order of values, matching
// `Form::setValues($values)`: it stops at the first field that refuses its value. [InputValues]
// builds the list from a Go map, [Form.SetField] sets one field.
//
// It returns [ErrFieldNotFound] for a name that reaches no field, and [ErrInvalidArgument] for a
// value a field cannot take.
func (f *Form) SetValues(values []ValuePair) error {
	for _, entry := range values {
		if err := f.fields.set(entry.Key, entry.Value); err != nil {
			return err
		}
	}
	return nil
}

// SetField sets the value of one field or compound group by name, matching `$form[$name] = $value`.
// The value is a string, a bool for a checkbox, nil for the empty string, a list ([]string or
// []any), or a map; a number is read as PHP's `(string)` cast writes it, and an [InputValue]
// as it is.
func (f *Form) SetField(name string, value any) error {
	return f.fields.set(name, inputValueOf(value))
}

// SetFieldValue sets one field from an [InputValue].
func (f *Form) SetFieldValue(name string, value InputValue) error {
	return f.fields.set(name, value)
}

// values is what `Form::getValues()` hands on: the fields that are not disabled and not file
// fields and have a value, in the order the form lists them.
func (f *Form) values() []namedField {
	var out []namedField
	for _, item := range f.fields.all() {
		field := item.field
		if field.IsDisabled() {
			continue
		}
		if _, isFile := field.(*FileFormField); !isFile && field.HasValue() {
			out = append(out, item)
		}
	}
	return out
}

// OrderedValues returns the non-disabled fields that have a value, file fields left out, in the
// order the form lists them, matching `Form::getValues()`. A choice field gives its submitted
// value, which leaves out the disabled options of a `<select multiple>`.
func (f *Form) OrderedValues() []FormValue {
	values := f.values()
	out := make([]FormValue, 0, len(values))
	for _, item := range values {
		out = append(out, FormValue{Name: item.name, Value: fieldValueGo(fieldValueSubmitted(item.field))})
	}
	return out
}

// Values returns what [Form.OrderedValues] returns, keyed by name.
func (f *Form) Values() map[string]any {
	out := map[string]any{}
	for _, item := range f.values() {
		out[item.name] = fieldValueGo(fieldValueSubmitted(item.field))
	}
	return out
}

// fieldValueSubmitted is the value `Form::getValues()` gives a field: the submitted value of a
// choice field, the value of any other.
func fieldValueSubmitted(field FormField) FieldValue {
	if choice, ok := field.(*ChoiceFormField); ok {
		return choice.SubmittedValue()
	}
	return field.Value()
}

// fieldValueGo is a field value as the Go API gives it: a string, a list of strings, a
// [FileUpload], or nil for no value.
func fieldValueGo(value FieldValue) any {
	switch value.Kind() {
	case StringValueKind:
		return value.String()
	case MultipleValuesKind:
		items := value.Multiple()
		if items == nil {
			items = []string{}
		}
		return items
	case FileValueKind:
		file, _ := value.File()
		return file
	}
	return nil
}

// files is what `Form::getFiles()` hands on: the file fields that are not disabled, for a form
// that sends its fields in a body.
func (f *Form) files() []namedField {
	var out []namedField
	if !sendsBody(f.Method()) {
		return out
	}
	for _, item := range f.fields.all() {
		if file, isFile := item.field.(*FileFormField); isFile && !file.IsDisabled() {
			out = append(out, item)
		}
	}
	return out
}

func sendsBody(method string) bool {
	return method == "POST" || method == "PUT" || method == "DELETE" || method == "PATCH"
}

// OrderedFiles returns the non-disabled file fields in the order the form lists them, and none
// for a form that sends its fields in the query string, matching `Form::getFiles()`.
func (f *Form) OrderedFiles() []FormValue {
	files := f.files()
	out := make([]FormValue, 0, len(files))
	for _, item := range files {
		out = append(out, FormValue{Name: item.name, Value: fieldValueGo(item.field.Value())})
	}
	return out
}

// Files returns what [Form.OrderedFiles] returns, keyed by name.
func (f *Form) Files() map[string]any {
	out := map[string]any{}
	for _, item := range f.files() {
		out[item.name] = fieldValueGo(item.field.Value())
	}
	return out
}

// PHPValues expands the bracket notation of the field names (`foo[bar]` becomes a nested map, or
// a list where the keys count from 0) as `parse_str(http_build_query([$name => $value]))` reads
// each, matching `Form::getPhpValues()`.
//
// A field whose value is an empty list, such as a `<select multiple>` without a selected option,
// is left out, as in PHP. The result is a map keyed by name where PHP returns an array: two fields
// named `0[]` give PHP `["", ""]` and the port `{"0": "", "1": ""}`.
func (f *Form) PHPValues() map[string]any {
	var fields []namedValue
	for _, item := range f.values() {
		fields = append(fields, namedValue{name: item.name, value: submittedValue(item.field)})
	}
	return phpArrayToMap(expandPHP(fields, false, f.maxInputVars()))
}

// PHPFiles expands the file fields as [Form.PHPValues] does the values, with integer `error` and
// `size`, matching `Form::getPhpFiles()`.
func (f *Form) PHPFiles() map[string]any {
	var fields []namedValue
	for _, item := range f.files() {
		fields = append(fields, namedValue{name: item.name, value: fileValue(item.field.Value())})
	}
	return phpArrayToMap(expandPHP(fields, true, f.maxInputVars()))
}

// namedValue is a field name with the value it is submitted as.
type namedValue struct {
	name  string
	value phpValue
}

// expandPHP is PHP's `getPhpValues()` and `getPhpFiles()`: each field goes through
// `parse_str(http_build_query([$name => $value]))` and keeps the first variable of that, under
// the start of the name that is as long as its key; `array_replace_recursive()` merges them.
func expandPHP(fields []namedValue, fileFields bool, maxInputVars int) *phpArray {
	merged := newPHPArray()
	for _, item := range fields {
		single := newPHPArray()
		single.set(newPHPKey(item.name), item.value)
		query := httpBuildQuery(single)
		if query == "" {
			continue
		}
		expanded := parseStr(query, maxInputVars)
		if fileFields {
			digitStringsToInts(expanded)
		}

		// `substr($name, 0, strlen(key($expandedValue)))`, and `current($expandedValue)`.
		key, _ := expanded.firstKey()
		end := min(len(item.name), len(key))
		varName := string([]byte(item.name)[:end])
		value := expanded.first()
		if value == nil {
			value = &phpValue{kind: phpValueBool, b: false}
		}

		one := newPHPArray()
		one.set(newPHPKey(varName), *value.clone())
		merged = arrayReplaceRecursive(merged, one)
	}
	return merged
}

// digitStringsToInts is the `array_walk_recursive()` of `getPhpFiles()`: an `error` or `size`
// that is digits is an integer again after `http_build_query()` and `parse_str()` made it a
// string.
func digitStringsToInts(array *phpArray) {
	for _, key := range array.keys {
		entry := array.values[key]
		if entry.kind == phpValueArray {
			digitStringsToInts(entry.array)
		}
		if key.isInt {
			continue
		}
		if entry.kind == phpValueStr && (key.str == "error" || key.str == "size") && entry.s != "" && allASCIIDigits(entry.s) {
			number, _ := parseInt64(entry.s)
			entry.kind, entry.i, entry.s = phpValueInt, number, ""
		}
	}
}

// parseInt64 reads digits; beyond the integer range it is the largest integer, as PHP's cast
// gives it.
func parseInt64(s string) (int64, error) {
	value, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return math.MaxInt64, nil
	}
	return value, nil
}

// submittedValue is the value of a field as `getValues()` hands it to `http_build_query()`.
func submittedValue(field FormField) phpValue {
	value := field.Value()
	if choice, ok := field.(*ChoiceFormField); ok {
		value = choice.SubmittedValue()
	}
	switch value.Kind() {
	case StringValueKind:
		return phpValue{kind: phpValueStr, s: value.String()}
	case MultipleValuesKind:
		list := newPHPArray()
		for _, item := range value.Multiple() {
			list.push(phpValue{kind: phpValueStr, s: item})
		}
		return phpValue{kind: phpValueArray, array: list}
	}
	panic("a field that is submitted has a string or several strings")
}

// fileValue is the value of a file field as `getFiles()` hands it to `http_build_query()`.
func fileValue(value FieldValue) phpValue {
	// `SetFilePath()` stores the path as it is, where `Upload()` and `SetErrorCode()` store an
	// uploaded file.
	if value.Kind() == StringValueKind {
		return phpValue{kind: phpValueStr, s: value.String()}
	}
	upload, _ := value.File()
	entries := []struct {
		key   string
		value phpValue
	}{
		{"name", phpValue{kind: phpValueStr, s: upload.Name}},
		{"type", phpValue{kind: phpValueStr, s: upload.Type}},
		{"tmp_name", phpValue{kind: phpValueStr, s: upload.TmpName}},
		{"error", phpValue{kind: phpValueInt, i: int64(upload.Error)}},
		{"size", phpValue{kind: phpValueInt, i: upload.Size}},
	}
	mapping := newPHPArray()
	for _, entry := range entries {
		mapping.set(phpKey{str: entry.key}, entry.value)
	}
	return phpValue{kind: phpValueArray, array: mapping}
}

// phpArrayToMap is a PHP array as [Form.PHPValues] and [Form.PHPFiles] give it: a list where its
// keys are 0 to n-1 in order, otherwise a map with the keys as strings. The top level stays a
// map.
func phpArrayToMap(array *phpArray) map[string]any {
	out := map[string]any{}
	for _, key := range array.keys {
		out[key.name()] = phpValueToGo(array.values[key])
	}
	return out
}

func phpValueToGo(value *phpValue) any {
	switch value.kind {
	case phpValueStr:
		return value.s
	case phpValueInt:
		return value.i
	case phpValueBool:
		return value.b
	}
	if value.array.isList() {
		list := make([]any, 0, len(value.array.keys))
		for _, key := range value.array.keys {
			list = append(list, phpValueToGo(value.array.values[key]))
		}
		return list
	}
	return phpArrayToMap(value.array)
}

// Has returns whether a field or compound group with the name exists, matching `Form::has($name)`.
func (f *Form) Has(name string) bool { return f.fields.has(name) }

// Remove takes a field or compound group out by name, matching `Form::remove($name)`: a name that
// reaches nothing removes nothing.
//
// It returns [ErrFieldAsArray] where PHP stops with a fatal `Error`: the last segment of name lies
// under a field, as in `a[b][c]` when `a[b]` is a field.
func (f *Form) Remove(name string) error { return f.fields.remove(name) }

// Get returns what the name reaches: a [FormField], or a []FieldEntry for a compound group such
// as `user`, matching `Form::get($name)`.
func (f *Form) Get(name string) (any, error) {
	entry, err := f.fields.getEntry(name)
	if err != nil {
		return nil, err
	}
	view := entryView(entry, "")
	if view.Group != nil {
		return view.Group, nil
	}
	return view.Field, nil
}

// Field returns the field at name, matching `Form::get($name)` for a single field.
func (f *Form) Field(name string) (FormField, error) {
	entry, err := f.fields.getEntry(name)
	if err != nil {
		return nil, err
	}
	if entry.field == nil {
		return nil, newError(KindInvalidFieldOperation, "Field \"%s\" is a compound group, not a single FormField.", name)
	}
	return entry.field, nil
}

// Choice returns the choice field at name.
func (f *Form) Choice(name string) (*ChoiceFormField, error) {
	field, err := f.Field(name)
	if err != nil {
		return nil, err
	}
	choice, ok := field.(*ChoiceFormField)
	if !ok {
		return nil, newError(KindInvalidFieldOperation, "Field \"%s\" is not a ChoiceFormField.", name)
	}
	return choice, nil
}

// File returns the file field at name.
func (f *Form) File(name string) (*FileFormField, error) {
	field, err := f.Field(name)
	if err != nil {
		return nil, err
	}
	file, ok := field.(*FileFormField)
	if !ok {
		return nil, newError(KindInvalidFieldOperation, "Field \"%s\" is not a FileFormField.", name)
	}
	return file, nil
}

// Set registers or replaces a field in the form, matching `Form::set($field)`.
func (f *Form) Set(field FormField) error { return f.fields.add(field) }

// NamedField is a field with its fully qualified name.
type NamedField struct {
	Name  string
	Field FormField
}

// All returns every field with its fully qualified name, in the order the form lists them,
// matching `Form::all()`.
func (f *Form) All() []NamedField {
	all := f.fields.all()
	out := make([]NamedField, 0, len(all))
	for _, item := range all {
		out = append(out, NamedField{Name: item.name, Field: item.field})
	}
	return out
}

// DisableValidation stops every [ChoiceFormField] in the form from refusing a value that is not
// one of its options, matching `Form::disableValidation()`.
func (f *Form) DisableValidation() *Form {
	f.fields.forEachField(func(field FormField) {
		if choice, ok := field.(*ChoiceFormField); ok {
			choice.DisableValidation()
		}
	})
	return f
}

// Cleanup removes the temporary copies that [FileFormField.Upload] made in this form.
func (f *Form) Cleanup() error {
	var firstErr error
	f.fields.forEachField(func(field FormField) {
		if file, ok := field.(*FileFormField); ok {
			if err := file.Cleanup(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	})
	return firstErr
}

func collectFormFieldNodes(formNode *Node) []*Node {
	doc := formNode.OwnerDocument
	formID, hasID := formNode.attr("id")
	inDocument := inDocument(formNode)

	var out []*Node

	// `(not(ancestor::template) or ancestor::turbo-stream)`
	excludedTemplate := func(node *Node) bool {
		hasTemplate, hasTurboStream := false, false
		for p := node.Parent; p != nil; p = p.Parent {
			if p.Type != ElementNode {
				continue
			}
			switch p.Name {
			case "template":
				hasTemplate = true
			case "turbo-stream":
				hasTurboStream = true
			}
		}
		return hasTemplate && !hasTurboStream
	}
	isControl := func(node *Node) bool {
		return node.Type == ElementNode && strings.Contains("|input|button|textarea|select|", "|"+node.Name+"|")
	}
	hasFormAncestorWithID := func(node *Node, target string) bool {
		for p := node.Parent; p != nil; p = p.Parent {
			if p.Type == ElementNode && p.Name == "form" {
				if id, has := p.attr("id"); has && id == target {
					return true
				}
			}
		}
		return false
	}

	if inDocument && hasID {
		// Walk the whole document in document order: the controls with `form=<id>`, and those
		// below any `<form id=<id>>` without `form`.
		stack := []*Node{doc.Root}
		for len(stack) > 0 {
			current := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if isControl(current) && !excludedTemplate(current) {
				matches := false
				if formAttr, has := current.attr("form"); has {
					matches = formAttr == formID
				} else {
					matches = hasFormAncestorWithID(current, formID)
				}
				if matches {
					out = append(out, current)
				}
			}
			for c := current.LastChild; c != nil; c = c.PrevSibling {
				stack = append(stack, c)
			}
		}
		return out
	}

	// Walk the descendants of the form element.
	var stack []*Node
	for c := formNode.LastChild; c != nil; c = c.PrevSibling {
		stack = append(stack, c)
	}
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if isControl(current) && !excludedTemplate(current) && isBelow(current, formNode) {
			if !inDocument || !current.HasAttribute("form") {
				out = append(out, current)
			}
		}
		for c := current.LastChild; c != nil; c = c.PrevSibling {
			stack = append(stack, c)
		}
	}
	return out
}

// inDocument tells whether the form element is in a document tree.
func inDocument(node *Node) bool {
	root := node
	for root.Parent != nil {
		root = root.Parent
	}
	return root.Type == DocumentNode
}

// isBelow tells whether node has ancestor among its ancestors.
func isBelow(node, ancestor *Node) bool {
	for p := node.Parent; p != nil; p = p.Parent {
		if p == ancestor {
			return true
		}
	}
	return false
}
