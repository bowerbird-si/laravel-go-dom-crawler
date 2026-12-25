// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT), `Field/*.php`. See NOTICE.

package domcrawler

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// PHP upload error constants matching `UPLOAD_ERR_*`.
const (
	// UploadErrOK: no error; file uploaded with success (`UPLOAD_ERR_OK`).
	UploadErrOK = 0
	// UploadErrIniSize: file exceeds `upload_max_filesize` (`UPLOAD_ERR_INI_SIZE`).
	UploadErrIniSize = 1
	// UploadErrFormSize: file exceeds `MAX_FILE_SIZE` (`UPLOAD_ERR_FORM_SIZE`).
	UploadErrFormSize = 2
	// UploadErrPartial: file was only partially uploaded (`UPLOAD_ERR_PARTIAL`).
	UploadErrPartial = 3
	// UploadErrNoFile: no file was uploaded (`UPLOAD_ERR_NO_FILE`).
	UploadErrNoFile = 4
	// UploadErrNoTmpDir: missing temporary folder (`UPLOAD_ERR_NO_TMP_DIR`).
	UploadErrNoTmpDir = 6
	// UploadErrCantWrite: failed to write file to disk (`UPLOAD_ERR_CANT_WRITE`).
	UploadErrCantWrite = 7
	// UploadErrExtension: a PHP extension stopped the file upload (`UPLOAD_ERR_EXTENSION`).
	UploadErrExtension = 8
)

// FileUpload is the metadata of a file input, as PHP's `$_FILES` entry.
type FileUpload struct {
	// Name is the original file's base name.
	Name string `json:"name"`
	// Type is the MIME type, empty as in Symfony.
	Type string `json:"type"`
	// TmpName is the path of the temporary uploaded copy, empty when no file was uploaded.
	TmpName string `json:"tmp_name"`
	// Error is a PHP upload error code.
	Error int `json:"error"`
	// Size is the file size in bytes.
	Size int64 `json:"size"`
}

// FieldValueKind tells which value a [FieldValue] holds.
type FieldValueKind uint8

const (
	// NoValue is the value of an unchecked checkbox or radio, or of a `<select size="N">`
	// without a selected option.
	NoValue FieldValueKind = iota
	// StringValueKind is a single string: a text input, a textarea, a single select, a checked
	// checkbox or radio, or a file field's path.
	StringValueKind
	// MultipleValuesKind is the values of a `<select multiple>`.
	MultipleValuesKind
	// FileValueKind is an uploaded file.
	FileValueKind
)

// FieldValue is the value of a form field.
type FieldValue struct {
	kind  FieldValueKind
	str   string
	items []string
	file  FileUpload
}

// StringValue is a single string value.
func StringValue(value string) FieldValue { return FieldValue{kind: StringValueKind, str: value} }

// MultipleValues is a value of several strings.
func MultipleValues(values []string) FieldValue {
	return FieldValue{kind: MultipleValuesKind, items: values}
}

// FileValue is an uploaded file.
func FileValue(file FileUpload) FieldValue { return FieldValue{kind: FileValueKind, file: file} }

// None is no value at all.
func None() FieldValue { return FieldValue{kind: NoValue} }

// Kind tells which value the field value holds.
func (v FieldValue) Kind() FieldValueKind { return v.kind }

// String is the single string the value holds, and "" for any other kind.
func (v FieldValue) String() string { return v.str }

// Multiple is the strings of a value of several, and nil for any other kind.
func (v FieldValue) Multiple() []string { return v.items }

// File is the uploaded file the value holds, and false for any other kind.
func (v FieldValue) File() (FileUpload, bool) { return v.file, v.kind == FileValueKind }

// FormField is one field of a form: an [InputFormField], a [TextareaFormField], a
// [ChoiceFormField] or a [FileFormField], matching `Symfony\Component\DomCrawler\Field\FormField`.
type FormField interface {
	// Name returns the field's `name` attribute, matching `FormField::getName()`.
	Name() string
	// Node returns the underlying element.
	Node() *Node
	// Value returns the field's current value, matching `FormField::getValue()`.
	Value() FieldValue
	// HasValue returns whether the field is submitted, matching `FormField::hasValue()`.
	HasValue() bool
	// IsDisabled returns whether the field is disabled, itself or through a disabled `<fieldset>`
	// or, for a choice, through its selected option, matching `FormField::isDisabled()`.
	IsDisabled() bool
	// Label returns the `<label>` element associated with the field, or nil, matching
	// `FormField::getLabel()`.
	Label() *Node
	// LabelText returns the text of the field's `<label>` as PHP's `trim()` leaves it, and false
	// when the field has no label.
	LabelText() (string, bool)
	// SetValue sets the field's value from a string, where PHP's null is the empty string,
	// matching `FormField::setValue()`.
	SetValue(value string) error
}

func fieldLabelText(field FormField) (string, bool) {
	label := field.Label()
	if label == nil {
		return "", false
	}
	return phpTrim(label.TextContent()), true
}

// labelOf is the `<label>` of a field's element: the first `label[for=id]` in document order, or
// the nearest ancestor `<label>`.
func labelOf(node *Node) *Node {
	if id, has := node.attr("id"); has && node.OwnerDocument != nil {
		// First `label[@for=id]` in document order
		stack := []*Node{node.OwnerDocument.Root}
		for len(stack) > 0 {
			current := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if current.Type == ElementNode && current.Name == "label" {
				if forID, has := current.attr("for"); has && forID == id {
					return current
				}
			}
			for c := current.LastChild; c != nil; c = c.PrevSibling {
				stack = append(stack, c)
			}
		}
	}
	// Nearest ancestor `<label>`
	for parent := node.Parent; parent != nil; parent = parent.Parent {
		if parent.Type == ElementNode && parent.Name == "label" {
			return parent
		}
	}
	return nil
}

// InputFormField is an `<input>` (other than a checkbox, a radio or a file input) or a submitted
// `<button>`, matching `Symfony\Component\DomCrawler\Field\InputFormField`.
type InputFormField struct {
	node  *Node
	name  string
	value string
}

// NewInputFormField creates an [InputFormField] from an `<input>` or `<button>` element, matching
// `new InputFormField($node)`.
//
// It returns [ErrInvalidNode] where PHP throws `LogicException` for a node of another tag, a
// checkbox or a file input.
func NewInputFormField(node *Node) (*InputFormField, error) {
	if node == nil || node.Type != ElementNode {
		return nil, notAnElement(phpNodeTypeOf(node))
	}
	if node.Name != "input" && node.Name != "button" {
		return nil, newError(KindLogic, "An InputFormField can only be created from an input or button tag (%s given).", node.Name)
	}
	switch asciiLowercase(node.GetAttribute("type")) {
	case "checkbox":
		return nil, newError(KindLogic, "Checkboxes should be instances of ChoiceFormField.")
	case "file":
		return nil, newError(KindLogic, "File inputs should be instances of FileFormField.")
	}
	return &InputFormField{node: node, name: node.GetAttribute("name"), value: node.GetAttribute("value")}, nil
}

// newImageCoordinateField is a synthetic coordinate field of an `<input type="image">`, as
// `name.x` with the value "0".
func newImageCoordinateField(node *Node, name, value string) *InputFormField {
	return &InputFormField{node: node, name: name, value: value}
}

func (f *InputFormField) Name() string     { return f.name }
func (f *InputFormField) Node() *Node      { return f.node }
func (f *InputFormField) HasValue() bool   { return true }
func (f *InputFormField) IsDisabled() bool { return isNodeDisabled(f.node) }
func (f *InputFormField) Label() *Node     { return labelOf(f.node) }
func (f *InputFormField) LabelText() (string, bool) {
	return fieldLabelText(f)
}

// Value returns the field's value.
func (f *InputFormField) Value() FieldValue { return StringValue(f.value) }

// SetValue sets the field's value; the empty string is PHP's null.
func (f *InputFormField) SetValue(value string) error {
	f.value = value
	return nil
}

// TextareaFormField is a `<textarea>`, matching
// `Symfony\Component\DomCrawler\Field\TextareaFormField`.
type TextareaFormField struct {
	node  *Node
	name  string
	value string
}

// NewTextareaFormField creates a [TextareaFormField] from a `<textarea>` element, matching
// `new TextareaFormField($node)`.
func NewTextareaFormField(node *Node) (*TextareaFormField, error) {
	if node == nil || node.Type != ElementNode {
		return nil, notAnElement(phpNodeTypeOf(node))
	}
	if node.Name != "textarea" {
		return nil, newError(KindLogic, "A TextareaFormField can only be created from a textarea tag (%s given).", node.Name)
	}
	return &TextareaFormField{node: node, name: node.GetAttribute("name"), value: node.TextContent()}, nil
}

func (f *TextareaFormField) Name() string     { return f.name }
func (f *TextareaFormField) Node() *Node      { return f.node }
func (f *TextareaFormField) HasValue() bool   { return true }
func (f *TextareaFormField) IsDisabled() bool { return isNodeDisabled(f.node) }
func (f *TextareaFormField) Label() *Node     { return labelOf(f.node) }
func (f *TextareaFormField) LabelText() (string, bool) {
	return fieldLabelText(f)
}

// Value returns the field's value.
func (f *TextareaFormField) Value() FieldValue { return StringValue(f.value) }

// SetValue sets the field's value; the empty string is PHP's null.
func (f *TextareaFormField) SetValue(value string) error {
	f.value = value
	return nil
}

// ChoiceType is the kind of a [ChoiceFormField], as PHP's `ChoiceFormField::getType()` names it.
type ChoiceType string

const (
	// ChoiceSelect is a `<select>` element.
	ChoiceSelect ChoiceType = "select"
	// ChoiceCheckbox is an `<input type="checkbox">`.
	ChoiceCheckbox ChoiceType = "checkbox"
	// ChoiceRadio is a group of `<input type="radio">`.
	ChoiceRadio ChoiceType = "radio"
)

// choiceInputKind tells which value a ChoiceInput holds.
type choiceInputKind uint8

const (
	choiceString choiceInputKind = iota
	choiceMultiple
	choiceBool
)

// ChoiceInput is a value for [ChoiceFormField.Select] of one known kind: a string, several
// strings for a `<select multiple>`, or a boolean to check or uncheck a checkbox.
type ChoiceInput struct {
	kind  choiceInputKind
	str   string
	items []string
	b     bool
}

// ChoiceString is a single string value.
func ChoiceString(value string) ChoiceInput { return ChoiceInput{kind: choiceString, str: value} }

// ChoiceMultiple is several string values, for a `<select multiple>`.
func ChoiceMultiple(values ...string) ChoiceInput {
	return ChoiceInput{kind: choiceMultiple, items: values}
}

// ChoiceBool checks (true) or unchecks (false) a checkbox.
func ChoiceBool(value bool) ChoiceInput { return ChoiceInput{kind: choiceBool, b: value} }

type choiceOption struct {
	value    string
	text     string
	disabled bool
}

// ChoiceFormField is a `<select>`, an `<input type="checkbox">` or a group of
// `<input type="radio">`, matching `Symfony\Component\DomCrawler\Field\ChoiceFormField`.
type ChoiceFormField struct {
	node              *Node
	name              string
	choiceType        ChoiceType
	multiple          bool
	options           []choiceOption
	hasSingleValue    bool
	singleValue       string
	multiValue        []string
	selectedOption    int
	selectedOptions   []int
	checkedRadio      int
	validationEnabled bool
}

// noOption is the index of no option.
const noOption = -1

// NewChoiceFormField creates a [ChoiceFormField] from a `<select>`, checkbox or radio element,
// matching `new ChoiceFormField($node)`.
func NewChoiceFormField(node *Node) (*ChoiceFormField, error) {
	if node == nil || node.Type != ElementNode {
		return nil, notAnElement(phpNodeTypeOf(node))
	}
	if node.Name != "input" && node.Name != "select" {
		return nil, newError(KindLogic, "A ChoiceFormField can only be created from an input or select tag (%s given).", node.Name)
	}

	name := node.GetAttribute("name")
	field := &ChoiceFormField{
		node:              node,
		name:              name,
		selectedOption:    noOption,
		checkedRadio:      noOption,
		validationEnabled: true,
	}

	if node.Name == "input" {
		inputType := asciiLowercase(node.GetAttribute("type"))
		switch inputType {
		case "checkbox":
			field.choiceType = ChoiceCheckbox
		case "radio":
			field.choiceType = ChoiceRadio
		default:
			return nil, newError(KindLogic, "A ChoiceFormField can only be created from an input tag with a type of checkbox or radio (given type is \"%s\").", node.GetAttribute("type"))
		}
		option := buildOptionValue(node, false)
		if node.HasAttribute("checked") {
			field.hasSingleValue = true
			field.singleValue = option.value
			if field.choiceType == ChoiceRadio {
				field.checkedRadio = 0
			}
		}
		field.options = append(field.options, option)
		return field, nil
	}

	field.choiceType = ChoiceSelect
	if node.HasAttribute("multiple") {
		field.multiple = true
		field.name = strings.ReplaceAll(name, "[]", "")
	}

	foundSelected := false
	for _, optionNode := range collectDescendantOptions(node) {
		option := buildOptionValue(optionNode, true)
		index := len(field.options)
		if optionNode.Type == ElementNode && optionNode.HasAttribute("selected") {
			foundSelected = true
			if field.multiple {
				field.multiValue = append(field.multiValue, option.value)
				field.selectedOptions = append(field.selectedOptions, index)
			} else {
				field.hasSingleValue = true
				field.singleValue = option.value
				field.selectedOption = index
			}
		}
		field.options = append(field.options, option)
	}

	// If no option is selected on a single select (with size <= 1), pick the first enabled option
	// (or the first option if all are disabled).
	if !foundSelected && !field.multiple && len(field.options) > 0 {
		if size, ok := parseHTMLLeadingUint(node.GetAttribute("size")); !(ok && size > 1) {
			chosen := 0
			for i, option := range field.options {
				if !option.disabled {
					chosen = i
					break
				}
			}
			field.hasSingleValue = true
			field.singleValue = field.options[chosen].value
			field.selectedOption = chosen
		}
	}
	return field, nil
}

func (f *ChoiceFormField) Name() string { return f.name }
func (f *ChoiceFormField) Node() *Node  { return f.node }
func (f *ChoiceFormField) Label() *Node { return labelOf(f.node) }
func (f *ChoiceFormField) LabelText() (string, bool) {
	return fieldLabelText(f)
}
func (f *ChoiceFormField) HasValue() bool    { return f.multiple || f.hasSingleValue }
func (f *ChoiceFormField) Value() FieldValue { return f.value() }

func (f *ChoiceFormField) value() FieldValue {
	if f.multiple {
		return MultipleValues(f.multiValue)
	}
	if f.hasSingleValue {
		return StringValue(f.singleValue)
	}
	return None()
}

// Type returns the field's kind, matching `ChoiceFormField::getType()`.
func (f *ChoiceFormField) Type() ChoiceType { return f.choiceType }

// IsMultiple returns whether the field takes several values (`<select multiple>`), matching
// `ChoiceFormField::isMultiple()`.
func (f *ChoiceFormField) IsMultiple() bool { return f.multiple }

// AvailableOptionValues returns the option values in document order, matching
// `ChoiceFormField::availableOptionValues()`.
func (f *ChoiceFormField) AvailableOptionValues() []string {
	values := make([]string, len(f.options))
	for i := range f.options {
		values[i] = f.options[i].value
	}
	return values
}

// DisableValidation stops the field from refusing a value that is not one of its options,
// matching `ChoiceFormField::disableValidation()`.
func (f *ChoiceFormField) DisableValidation() *ChoiceFormField {
	f.validationEnabled = false
	return f
}

// SetValue selects the option with this value, as PHP's `setValue()` does for a choice field.
func (f *ChoiceFormField) SetValue(value string) error {
	return f.selectInput(ChoiceString(value))
}

// SubmittedValue is the value to submit, which leaves out the disabled selected options of a
// `<select multiple>`, matching `ChoiceFormField::getSubmittedValue()`.
func (f *ChoiceFormField) SubmittedValue() FieldValue {
	if !f.multiple {
		return f.value()
	}
	var out []string
	for idx, value := range f.multiValue {
		disabled := false
		if idx < len(f.selectedOptions) && f.selectedOptions[idx] >= 0 && f.selectedOptions[idx] < len(f.options) {
			disabled = f.options[f.selectedOptions[idx]].disabled
		}
		if !disabled {
			out = append(out, value)
		}
	}
	return MultipleValues(out)
}

// IsDisabled returns whether the field, or its selected option, is disabled, matching
// `ChoiceFormField::isDisabled()`.
func (f *ChoiceFormField) IsDisabled() bool {
	switch f.choiceType {
	case ChoiceCheckbox:
		return isNodeDisabled(f.node)
	case ChoiceSelect:
		if isNodeDisabled(f.node) {
			return true
		}
		if !f.multiple {
			return f.optionDisabled(f.selectedOption)
		}
	case ChoiceRadio:
		return f.optionDisabled(f.checkedRadio)
	}
	return false
}

func (f *ChoiceFormField) optionDisabled(index int) bool {
	return index >= 0 && index < len(f.options) && f.options[index].disabled
}

// Tick checks the checkbox, matching `ChoiceFormField::tick()`.
func (f *ChoiceFormField) Tick() error { return f.tick("tick", true) }

// Untick unchecks the checkbox, matching `ChoiceFormField::untick()`.
func (f *ChoiceFormField) Untick() error { return f.tick("untick", false) }

func (f *ChoiceFormField) tick(verb string, checked bool) error {
	if f.choiceType != ChoiceCheckbox {
		return newError(KindLogic, "You cannot %s \"%s\" as it is not a checkbox (%s).", verb, f.name, f.choiceType)
	}
	return f.selectInput(ChoiceBool(checked))
}

// Select takes a string, a []string or a []any of strings for a `<select multiple>`, or a boolean
// for a checkbox; it matches `ChoiceFormField::select()`.
//
// It returns [ErrInvalidArgument] where PHP throws `InvalidArgumentException`: an array for a
// field that takes one value, or a value that is not one of the options.
func (f *ChoiceFormField) Select(value any) error {
	switch v := value.(type) {
	case string:
		return f.selectInput(ChoiceString(v))
	case bool:
		return f.selectInput(ChoiceBool(v))
	case ChoiceInput:
		return f.selectInput(v)
	case []string:
		return f.selectInput(ChoiceMultiple(v...))
	case nil:
		return f.selectInput(ChoiceString(""))
	case []any:
		items := make([]string, len(v))
		for i, item := range v {
			items[i] = inputValueOf(item).str
		}
		return f.selectInput(ChoiceMultiple(items...))
	}
	return f.selectInput(ChoiceString(inputValueOf(value).str))
}

func (f *ChoiceFormField) selectInput(input ChoiceInput) error {
	if f.choiceType == ChoiceCheckbox && input.kind == choiceBool {
		f.hasSingleValue = input.b && len(f.options) > 0
		if f.hasSingleValue {
			f.singleValue = f.options[0].value
		}
		return nil
	}

	var values []string
	switch input.kind {
	case choiceMultiple:
		if !f.multiple {
			return newError(KindInvalidFieldOperation, "The value for \"%s\" cannot be an array.", f.name)
		}
		values = input.items
	case choiceString:
		values = []string{input.str}
	case choiceBool:
		if input.b {
			values = []string{"1"}
		} else {
			values = []string{""}
		}
	}

	for _, value := range values {
		if !f.containsOption(value) {
			return f.valueNotAnOption(value)
		}
	}

	if f.multiple {
		f.selectedOptions = nil
		var used []int
		for _, value := range values {
			matched := noOption
			for i := range f.options {
				if phpLooseEq(f.options[i].value, value) && !containsInt(used, i) {
					used = append(used, i)
					matched = i
					break
				}
			}
			f.selectedOptions = append(f.selectedOptions, matched)
		}
		f.multiValue = values
		return nil
	}

	value := ""
	if len(values) > 0 {
		value = values[0]
	}
	switch f.choiceType {
	case ChoiceRadio:
		f.checkRadio(value)
	case ChoiceSelect:
		f.selectedOption = noOption
		for i := range f.options {
			if phpLooseEq(f.options[i].value, value) {
				f.selectedOption = i
				break
			}
		}
	}
	f.hasSingleValue = true
	f.singleValue = value
	return nil
}

// selectValues is `ChoiceFormField::setValue()` with the array `FormFieldRegistry::set()` passed
// for a choice: one for a field without `multiple` is refused before it is looked at. For a field
// with `multiple`, the values count in their order, and the first that is not one of the options
// stops it; one that is an array itself stops it the same way, where PHP stops with a
// `TypeError` instead. PHP keeps the keys of an array with keys: the port's value for a field
// that takes several values is a list, so it refuses a map, but only once its values have passed
// the test PHP gives them, so that one PHP refuses is refused as PHP refuses it.
func (f *ChoiceFormField) selectValues(value InputValue) error {
	if !f.multiple {
		return newError(KindInvalidFieldOperation, "The value for \"%s\" cannot be an array.", f.name)
	}
	var items []InputValue
	keyed := false
	switch value.kind {
	case inputList:
		items = value.list
	case inputMap:
		keyed = true
		for _, key := range value.keys {
			items = append(items, value.values[key])
		}
	default:
		return newError(KindInvalidFieldOperation, "The value for \"%s\" is a map: a field that takes several values takes a list.", f.name)
	}
	values := make([]string, 0, len(items))
	for _, item := range items {
		var text string
		switch item.kind {
		case inputString:
			text = item.str
		case inputBool:
			if item.b {
				text = "1"
			}
		default:
			return f.valueNotAnOption("an array")
		}
		if !f.containsOption(text) {
			return f.valueNotAnOption(text)
		}
		values = append(values, text)
	}
	if keyed {
		return newError(KindInvalidFieldOperation, "The value for \"%s\" is a map: a field that takes several values takes a list.", f.name)
	}
	return f.selectInput(ChoiceMultiple(values...))
}

// valueNotAnOption is the `InvalidArgumentException` for a value that is not one of the options.
func (f *ChoiceFormField) valueNotAnOption(value string) error {
	return newError(KindInvalidFieldOperation, "Input \"%s\" cannot take \"%s\" as a value (possible values: \"%s\").",
		f.name, value, strings.Join(f.AvailableOptionValues(), "\", \""))
}

// SelectByText selects the option of a `<select>` whose normalized text is text, matching
// `ChoiceFormField::selectByText($text)` for a string.
func (f *ChoiceFormField) SelectByText(text string) error {
	return f.selectByText([]string{text}, false)
}

// SelectTexts selects the options of a `<select multiple>` whose normalized texts are texts,
// matching `ChoiceFormField::selectByText($text)` for an array.
func (f *ChoiceFormField) SelectTexts(texts []string) error {
	return f.selectByText(texts, true)
}

func (f *ChoiceFormField) selectByText(texts []string, isArray bool) error {
	if f.choiceType != ChoiceSelect {
		return newError(KindLogic, "You cannot call selectByText() on \"%s\" as it is not a select (%s).", f.name, f.choiceType)
	}

	indices := make([]int, 0, len(texts))
	values := make([]string, 0, len(texts))
	for _, needle := range texts {
		norm := normalizeWhitespace(needle)
		index := noOption
		for i := range f.options {
			if f.options[i].text == norm {
				index = i
				break
			}
		}
		if index < 0 {
			possible := make([]string, len(f.options))
			for i := range f.options {
				possible[i] = f.options[i].text
			}
			return newError(KindInvalidFieldOperation, "Input \"%s\" has no option with text \"%s\" (possible texts: \"%s\").",
				f.name, needle, strings.Join(possible, "\", \""))
		}
		indices = append(indices, index)
		values = append(values, f.options[index].value)
	}

	var err error
	switch {
	case isArray:
		err = f.selectInput(ChoiceMultiple(values...))
	case len(values) == 1:
		err = f.selectInput(ChoiceString(values[0]))
	}
	if err != nil {
		return err
	}

	if f.multiple {
		f.selectedOptions = indices
	} else if len(indices) > 0 {
		f.selectedOption = indices[len(indices)-1]
	}
	return nil
}

// AddChoice adds another radio button or `<option>` element to the field, matching
// `ChoiceFormField::addChoice()`.
func (f *ChoiceFormField) AddChoice(node *Node) error {
	if !f.multiple && f.choiceType != ChoiceRadio && f.choiceType != ChoiceSelect {
		return newError(KindLogic, "Unable to add a choice for \"%s\" as it is neither multiple, a radio button nor a select field (type is \"%s\").", f.name, f.choiceType)
	}

	expected := "input"
	if f.choiceType == ChoiceSelect {
		expected = "option"
	}
	if node == nil || node.Type != ElementNode {
		return notAnElement(phpNodeTypeOf(node))
	}
	if actual := node.Name; actual != expected {
		return newError(KindLogic, "Unable to add a choice for \"%s\": expected an \"%s\" tag, got \"%s\".", f.name, expected, actual)
	}

	option := buildOptionValue(node, f.choiceType == ChoiceSelect)
	index := len(f.options)
	selectedAttribute := "checked"
	if f.choiceType == ChoiceSelect {
		selectedAttribute = "selected"
	}
	value := option.value
	f.options = append(f.options, option)

	if node.HasAttribute(selectedAttribute) {
		if f.multiple {
			f.multiValue = append(f.multiValue, value)
			f.selectedOptions = append(f.selectedOptions, index)
		} else {
			f.hasSingleValue = true
			f.singleValue = value
			if f.choiceType == ChoiceRadio {
				f.checkedRadio = index
			} else {
				f.selectedOption = index
			}
		}
	}
	return nil
}

// containsOption tells whether an option value matches value as PHP's `==` compares them.
func (f *ChoiceFormField) containsOption(value string) bool {
	if !f.validationEnabled {
		return true
	}
	for i := range f.options {
		if phpLooseEq(f.options[i].value, value) {
			return true
		}
	}
	return false
}

func (f *ChoiceFormField) checkRadio(value string) {
	f.checkedRadio = noOption
	for i := range f.options {
		if phpLooseEq(f.options[i].value, value) {
			if f.checkedRadio == noOption {
				f.checkedRadio = i
			}
			if !f.options[i].disabled {
				f.checkedRadio = i
				return
			}
		}
	}
}

func containsInt(list []int, value int) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// FileFormField is an `<input type="file">`, matching
// `Symfony\Component\DomCrawler\Field\FileFormField`.
type FileFormField struct {
	node *Node
	name string
	// value is the uploaded file, the path [FileFormField.SetFilePath] gave, or the error code
	// [FileFormField.SetErrorCode] gave.
	value FieldValue
	// temp is the temporary copy [FileFormField.Upload] made, which [FileFormField.Cleanup]
	// removes.
	temp string
}

// NewFileFormField creates a [FileFormField] from an `<input type="file">` element, matching
// `new FileFormField($node)`.
func NewFileFormField(node *Node) (*FileFormField, error) {
	if node == nil || node.Type != ElementNode {
		return nil, notAnElement(phpNodeTypeOf(node))
	}
	if node.Name != "input" {
		return nil, newError(KindLogic, "A FileFormField can only be created from an input tag (%s given).", node.Name)
	}
	if asciiLowercase(node.GetAttribute("type")) != "file" {
		return nil, newError(KindLogic, "A FileFormField can only be created from an input tag with a type of file (given type is \"%s\").", node.GetAttribute("type"))
	}
	field := &FileFormField{node: node, name: node.GetAttribute("name")}
	// The constructor sets an empty value, which is `UPLOAD_ERR_NO_FILE`.
	field.Upload("")
	return field, nil
}

func (f *FileFormField) Name() string   { return f.name }
func (f *FileFormField) Node() *Node    { return f.node }
func (f *FileFormField) HasValue() bool { return true }
func (f *FileFormField) IsDisabled() bool {
	return isNodeDisabled(f.node)
}
func (f *FileFormField) Label() *Node { return labelOf(f.node) }
func (f *FileFormField) LabelText() (string, bool) {
	return fieldLabelText(f)
}

// Value returns the field's value: the uploaded file, or the path [FileFormField.SetFilePath]
// gave.
func (f *FileFormField) Value() FieldValue { return f.value }

// FileValue returns the uploaded file, and false after [FileFormField.SetFilePath].
func (f *FileFormField) FileValue() (FileUpload, bool) { return f.value.File() }

// SetValue uploads the file at this path; the empty path is PHP's null.
func (f *FileFormField) SetValue(value string) error {
	return f.Upload(value)
}

// SetErrorCode sets a PHP upload error code on the field, matching
// `FileFormField::setErrorCode()`.
func (f *FileFormField) SetErrorCode(code int) error {
	switch code {
	case UploadErrIniSize, UploadErrFormSize, UploadErrPartial, UploadErrNoFile, UploadErrNoTmpDir,
		UploadErrCantWrite, UploadErrExtension:
	default:
		return newError(KindInvalidFieldOperation, "The error code \"%s\" is not valid.", strconv.Itoa(code))
	}
	f.Cleanup()
	f.value = FileValue(FileUpload{Error: code})
	return nil
}

// Upload simulates uploading a local file by copying it to a managed temporary file, matching
// `FileFormField::upload()`. A path that is not a readable regular file, the empty one included,
// leaves the field with [UploadErrNoFile]. [FileFormField.Cleanup] removes the copy.
//
// It returns an error only when the copy itself fails.
func (f *FileFormField) Upload(path string) error {
	f.Cleanup()
	f.value = FileValue(FileUpload{Error: UploadErrNoFile})
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		tmp, err := copyUpload(path)
		if err != nil {
			return ioError("copy %s to a temporary file: %v", path, err)
		}
		f.value = FileValue(FileUpload{
			Name:    filepath.Base(path),
			TmpName: tmp,
			Error:   UploadErrOK,
			Size:    info.Size(),
		})
		f.temp = tmp
	}
	return nil
}

// copyUpload copies the file to a new temporary file, as `tempnam()` and `copy()` do: its name
// starts with the file's own name and ends with its extension. The file is made exclusively, so
// nothing can be there before it.
func copyUpload(path string) (string, error) {
	// `tempnam()` takes the first 63 bytes of the file's name as the prefix.
	prefix := filepath.Base(path)
	if len(prefix) > 63 {
		prefix = prefix[:63]
	}
	pattern := prefix + "-*"
	// `unlink($tmp); $tmp .= '.'.$info['extension'];`
	if extension := strings.TrimPrefix(filepath.Ext(path), "."); extension != "" {
		pattern += "." + extension
	}
	file, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", err
	}
	tmp := file.Name()
	_, err = func() (int64, error) {
		defer file.Close()
		source, err := os.Open(path)
		if err != nil {
			return 0, err
		}
		defer source.Close()
		return io.Copy(file, source)
	}()
	if err != nil {
		os.Remove(tmp)
		return "", err
	}
	return tmp, nil
}

// SetFilePath keeps the path as the field's value, as it is, matching
// `FileFormField::setFilePath()`.
func (f *FileFormField) SetFilePath(path string) {
	f.Cleanup()
	f.value = StringValue(path)
}

// Cleanup removes the temporary copy of an uploaded file, if there is one.
func (f *FileFormField) Cleanup() error {
	if f.temp == "" {
		return nil
	}
	err := os.Remove(f.temp)
	f.temp = ""
	return err
}

// isNodeDisabled tells whether a node is disabled by its own `disabled` attribute or by an
// ancestor `<fieldset disabled>` outside that fieldset's first `<legend>`.
func isNodeDisabled(node *Node) bool {
	if node != nil && node.Type == ElementNode && node.HasAttribute("disabled") {
		return true
	}
	return isInDisabledFieldset(node)
}

func isInDisabledFieldset(child *Node) bool {
	for parent := child.Parent; parent != nil; parent = parent.Parent {
		if parent.Type == ElementNode && parent.Name == "fieldset" && parent.HasAttribute("disabled") &&
			!(child.Type == ElementNode && child.Name == "legend" && parent.firstLegend() == child) {
			return true
		}
		child = parent
	}
	return false
}

// firstLegend is the first `legend` element of n, which is where the `disabled` of a fieldset
// ends: what the document keeps for it, or the children read in order for an element that has no
// document.
func (n *Node) firstLegend() *Node {
	if doc := n.OwnerDocument; doc != nil {
		return doc.firstLegends[n]
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == ElementNode && c.Name == "legend" {
			return c
		}
	}
	return nil
}

// noteLegend keeps child, a `legend` that was appended to n, as n's first where n had none.
func (n *Node) noteLegend(child *Node) {
	doc := n.OwnerDocument
	if doc == nil || doc.firstLegends[n] != nil {
		return
	}
	if doc.firstLegends == nil {
		doc.firstLegends = map[*Node]*Node{}
	}
	doc.firstLegends[n] = child
}

// forgetLegend drops child, a `legend` that left n, from the first ones, and keeps the next.
func (n *Node) forgetLegend(child *Node) {
	doc := n.OwnerDocument
	if doc == nil || doc.firstLegends[n] != child {
		return
	}
	delete(doc.firstLegends, n)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == ElementNode && c.Name == "legend" {
			n.noteLegend(c)
			break
		}
	}
}

func collectDescendantOptions(selectNode *Node) []*Node {
	var out []*Node
	var stack []*Node
	for c := selectNode.LastChild; c != nil; c = c.PrevSibling {
		stack = append(stack, c)
	}
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if current.Type == ElementNode && current.Name == "option" {
			out = append(out, current)
		}
		for c := current.LastChild; c != nil; c = c.PrevSibling {
			stack = append(stack, c)
		}
	}
	return out
}

func buildOptionValue(node *Node, isSelectContext bool) choiceOption {
	defaultDefault := "on"
	if isSelectContext {
		defaultDefault = ""
	}
	isOption := node.Type == ElementNode && node.Name == "option"
	rawText := node.TextContent()
	if isOption {
		rawText = optionTextExcludingScripts(node)
	}
	text := normalizeWhitespace(rawText)
	defaultValue := defaultDefault
	if text != "" {
		defaultValue = text
	}
	value := defaultValue
	if attribute, has := node.attr("value"); has {
		value = attribute
	}

	ownDisabled := node.Type == ElementNode && node.HasAttribute("disabled")
	optgroupDisabled := false
	if isOption && node.Parent != nil && node.Parent.Type == ElementNode &&
		node.Parent.Name == "optgroup" && node.Parent.HasAttribute("disabled") {
		optgroupDisabled = true
	}
	inputFieldsetDisabled := node.Type == ElementNode && node.Name == "input" && isInDisabledFieldset(node)

	return choiceOption{value: value, text: text, disabled: ownDisabled || optgroupDisabled || inputFieldsetDisabled}
}

// optionTextExcludingScripts is the text of an `<option>`, without what a `<script>` in it holds.
func optionTextExcludingScripts(optionNode *Node) string {
	var out strings.Builder
	type frame struct {
		node     *Node
		inScript bool
	}
	var stack []frame
	for c := optionNode.LastChild; c != nil; c = c.PrevSibling {
		stack = append(stack, frame{c, false})
	}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		switch f.node.Type {
		case TextNode, CDATASectionNode:
			if !f.inScript {
				out.WriteString(f.node.Data)
			}
		case ElementNode:
			nextInScript := f.inScript || f.node.LocalName == "script" &&
				(f.node.NamespaceURI == "" || f.node.NamespaceURI == "http://www.w3.org/1999/xhtml" ||
					f.node.NamespaceURI == "http://www.w3.org/2000/svg")
			for c := f.node.LastChild; c != nil; c = c.PrevSibling {
				stack = append(stack, frame{c, nextInScript})
			}
		}
	}
	return out.String()
}

// parseHTMLLeadingUint reads a size as HTML does: blanks, an optional plus, digits.
func parseHTMLLeadingUint(s string) (uint32, bool) {
	s = strings.TrimLeft(s, "\t\n\f\r ")
	s = strings.TrimPrefix(s, "+")
	end := 0
	for end < len(s) && isASCIIDigit(s[end]) {
		end++
	}
	if end == 0 {
		return 0, false
	}
	value, err := strconv.ParseUint(s[:end], 10, 32)
	if err != nil {
		return 0, false
	}
	return uint32(value), true
}
