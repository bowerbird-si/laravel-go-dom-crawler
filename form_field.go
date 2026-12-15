// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT). See NOTICE.

package domcrawler

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// PHP upload error constants matching PHP's UPLOAD_ERR_* constants used by
// Symfony's FileFormField::setErrorCode().
const (
	UploadErrOK        = 0
	UploadErrIniSize   = 1
	UploadErrFormSize  = 2
	UploadErrPartial   = 3
	UploadErrNoFile    = 4
	UploadErrNoTmpDir  = 6
	UploadErrCantWrite = 7
	UploadErrExtension = 8
)

// FormField is implemented by all HTML form field types (InputFormField,
// TextareaFormField, ChoiceFormField, and FileFormField), matching Symfony's
// Symfony\Component\DomCrawler\Field\FormField.
type FormField interface {
	// Name returns the field's name attribute.
	Name() string
	// Value returns the field's current value (string, []string, FileUpload, or nil).
	Value() any
	// HasValue reports whether the field should be included in submitted values.
	HasValue() bool
	// IsDisabled reports whether the field (or its selected option) is disabled.
	IsDisabled() bool
	// Node returns the underlying DOM element.
	Node() *Node
	// Label returns the associated <label> element, or nil if none exists.
	Label() *Node
	// SetValue updates the field's value.
	SetValue(value any) error
}

type baseField struct {
	node *Node
	name string
}

func (b *baseField) Name() string { return b.name }
func (b *baseField) Node() *Node  { return b.node }

func (b *baseField) Label() *Node {
	if b.node == nil {
		return nil
	}
	if b.node.HasAttribute("id") && b.node.OwnerDocument != nil && b.node.OwnerDocument.Root != nil {
		targetID := b.node.GetAttribute("id")
		if lbl := findLabelFor(b.node.OwnerDocument.Root, targetID); lbl != nil {
			return lbl
		}
	}
	for p := b.node.Parent; p != nil; p = p.Parent {
		if p.Type == ElementNode && p.Name == "label" {
			return p
		}
	}
	return nil
}

func findLabelFor(root *Node, id string) *Node {
	stack := []*Node{root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n.Type == ElementNode && n.Name == "label" && n.HasAttribute("for") && n.GetAttribute("for") == id {
			return n
		}
		for c := n.LastChild; c != nil; c = c.PrevSibling {
			stack = append(stack, c)
		}
	}
	return nil
}

func (b *baseField) isNodeDisabled() bool {
	if b.node == nil {
		return false
	}
	return b.node.HasAttribute("disabled") || isInDisabledFieldset(b.node)
}

func isInDisabledFieldset(node *Node) bool {
	child := node
	for child != nil && child.Parent != nil && child.Parent.Type == ElementNode {
		parent := child.Parent
		if parent.Name == "fieldset" && parent.HasAttribute("disabled") && child != firstLegend(parent) {
			return true
		}
		child = parent
	}
	return false
}

func firstLegend(fieldset *Node) *Node {
	for c := fieldset.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == ElementNode && c.Name == "legend" {
			return c
		}
	}
	return nil
}

// InputFormField represents an <input> (other than checkbox/radio/file) or
// <button> form field, matching Symfony's InputFormField.
type InputFormField struct {
	baseField
	value string
}

// NewInputFormField creates an InputFormField from an <input> or <button> node.
func NewInputFormField(node *Node) (*InputFormField, error) {
	if node == nil || node.Type != ElementNode {
		return nil, invalidNode("InputFormField requires an element node")
	}
	if node.Name != "input" && node.Name != "button" {
		return nil, invalidNode("InputFormField can only be created from an input or button tag (%q given)", node.Name)
	}
	typ := strings.ToLower(node.GetAttribute("type"))
	if typ == "checkbox" {
		return nil, invalidNode("checkboxes should be instances of ChoiceFormField")
	}
	if typ == "file" {
		return nil, invalidNode("file inputs should be instances of FileFormField")
	}
	return &InputFormField{
		baseField: baseField{node: node, name: node.GetAttribute("name")},
		value:     node.GetAttribute("value"),
	}, nil
}

// Value returns the string value of the field.
func (f *InputFormField) Value() any { return f.value }

// StringValue returns the field's string value.
func (f *InputFormField) StringValue() string { return f.value }

// HasValue always returns true for InputFormField.
func (f *InputFormField) HasValue() bool { return true }

// IsDisabled reports whether the field is disabled.
func (f *InputFormField) IsDisabled() bool { return f.isNodeDisabled() }

// SetValue sets the input value (nil becomes "").
func (f *InputFormField) SetValue(value any) error {
	s, err := stringifyScalar(value)
	if err != nil {
		return err
	}
	f.value = s
	return nil
}

// TextareaFormField represents a <textarea> form field, matching Symfony's
// TextareaFormField.
type TextareaFormField struct {
	baseField
	value string
}

// NewTextareaFormField creates a TextareaFormField from a <textarea> node.
func NewTextareaFormField(node *Node) (*TextareaFormField, error) {
	if node == nil || node.Type != ElementNode {
		return nil, invalidNode("TextareaFormField requires an element node")
	}
	if node.Name != "textarea" {
		return nil, invalidNode("TextareaFormField can only be created from a textarea tag (%q given)", node.Name)
	}
	return &TextareaFormField{
		baseField: baseField{node: node, name: node.GetAttribute("name")},
		value:     node.TextContent(),
	}, nil
}

// Value returns the string value of the textarea.
func (f *TextareaFormField) Value() any { return f.value }

// StringValue returns the textarea's string value.
func (f *TextareaFormField) StringValue() string { return f.value }

// HasValue always returns true for TextareaFormField.
func (f *TextareaFormField) HasValue() bool { return true }

// IsDisabled reports whether the textarea is disabled.
func (f *TextareaFormField) IsDisabled() bool { return f.isNodeDisabled() }

// SetValue sets the textarea value (nil becomes "").
func (f *TextareaFormField) SetValue(value any) error {
	s, err := stringifyScalar(value)
	if err != nil {
		return err
	}
	f.value = s
	return nil
}

type choiceOption struct {
	value    string
	text     string
	disabled bool
}

var selectSizeRe = regexp.MustCompile("^[\t\n\f\r ]*\\+?([0-9]+)")

// ChoiceFormField represents a <select>, checkbox, or radio button group,
// matching Symfony's ChoiceFormField.
type ChoiceFormField struct {
	baseField
	fieldType          string
	multiple           bool
	options            []choiceOption
	hasSingleValue     bool
	singleValue        string
	multiValue         []string
	selectedOption     int // -1 when none
	selectedOptions    []int
	validationDisabled bool
	checkedRadio       int // -1 when none
}

// NewChoiceFormField creates a ChoiceFormField from a <select>, checkbox, or radio <input>.
func NewChoiceFormField(node *Node) (*ChoiceFormField, error) {
	if node == nil || node.Type != ElementNode {
		return nil, invalidNode("ChoiceFormField requires an element node")
	}
	if node.Name != "input" && node.Name != "select" {
		return nil, invalidNode("ChoiceFormField can only be created from an input or select tag (%q given)", node.Name)
	}
	if node.Name == "input" {
		typ := strings.ToLower(node.GetAttribute("type"))
		if typ != "checkbox" && typ != "radio" {
			return nil, invalidNode("ChoiceFormField input type must be checkbox or radio (%q given)", node.GetAttribute("type"))
		}
	}

	f := &ChoiceFormField{
		baseField:      baseField{node: node, name: node.GetAttribute("name")},
		selectedOption: -1,
		checkedRadio:   -1,
	}

	if node.Name == "input" {
		f.fieldType = strings.ToLower(node.GetAttribute("type"))
		opt := f.buildOptionValue(node)
		f.options = append(f.options, opt)
		if node.HasAttribute("checked") {
			f.hasSingleValue = true
			f.singleValue = opt.value
			if f.fieldType == "radio" {
				f.checkedRadio = 0
			}
		}
	} else {
		f.fieldType = "select"
		if node.HasAttribute("multiple") {
			f.multiple = true
			f.multiValue = []string{}
			f.name = strings.ReplaceAll(f.name, "[]", "")
		}

		found := false
		collectOptions(node, func(optNode *Node) {
			opt := f.buildOptionValue(optNode)
			f.options = append(f.options, opt)
			idx := len(f.options) - 1
			if optNode.HasAttribute("selected") {
				found = true
				if f.multiple {
					f.multiValue = append(f.multiValue, opt.value)
					f.selectedOptions = append(f.selectedOptions, idx)
				} else {
					f.hasSingleValue = true
					f.singleValue = opt.value
					f.selectedOption = idx
				}
			}
		})

		if !found && !f.multiple && len(f.options) > 0 {
			sizeVal := node.GetAttribute("size")
			if m := selectSizeRe.FindStringSubmatch(sizeVal); m != nil {
				sizeNum := 0
				for _, ch := range m[1] {
					sizeNum = sizeNum*10 + int(ch-'0')
					if sizeNum > 1 {
						break
					}
				}
				if sizeNum > 1 {
					return f, nil
				}
			}

			f.hasSingleValue = true
			f.singleValue = f.options[0].value
			f.selectedOption = 0
			for i, opt := range f.options {
				if !opt.disabled {
					f.singleValue = opt.value
					f.selectedOption = i
					break
				}
			}
		}
	}

	return f, nil
}

func collectOptions(root *Node, fn func(*Node)) {
	stack := []*Node{}
	for c := root.LastChild; c != nil; c = c.PrevSibling {
		stack = append(stack, c)
	}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n.Type == ElementNode && n.Name == "option" {
			fn(n)
		}
		for c := n.LastChild; c != nil; c = c.PrevSibling {
			stack = append(stack, c)
		}
	}
}

func (f *ChoiceFormField) buildOptionValue(node *Node) choiceOption {
	defaultDefault := "on"
	if f.node.Name == "select" {
		defaultDefault = ""
	}
	text := node.NodeValue()
	if node.Name == "option" {
		text = optionTextExcludingScript(node)
	}
	text = normalizeHTMLWhitespace(text)
	defVal := defaultDefault
	if text != "" {
		defVal = text
	}
	val := defVal
	if node.HasAttribute("value") {
		val = node.GetAttribute("value")
	}
	disabled := node.HasAttribute("disabled") ||
		(node.Name == "option" && node.Parent != nil && node.Parent.Type == ElementNode && node.Parent.Name == "optgroup" && node.Parent.HasAttribute("disabled")) ||
		(node.Name == "input" && isInDisabledFieldset(node))

	return choiceOption{
		value:    val,
		text:     text,
		disabled: disabled,
	}
}

func optionTextExcludingScript(opt *Node) string {
	var b strings.Builder
	stack := []*Node{}
	for c := opt.LastChild; c != nil; c = c.PrevSibling {
		stack = append(stack, c)
	}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n.Type == ElementNode {
			if n.LocalName == "script" && (n.NamespaceURI == "" || n.NamespaceURI == "http://www.w3.org/1999/xhtml" || n.NamespaceURI == "http://www.w3.org/2000/svg") {
				continue
			}
			for c := n.LastChild; c != nil; c = c.PrevSibling {
				stack = append(stack, c)
			}
		} else if n.Type == TextNode || n.Type == CDATASectionNode {
			b.WriteString(n.Data)
		}
	}
	return b.String()
}

// Type returns "select", "checkbox", or "radio".
func (f *ChoiceFormField) Type() string { return f.fieldType }

// IsMultiple reports whether this choice field accepts multiple values.
func (f *ChoiceFormField) IsMultiple() bool { return f.multiple }

// HasValue reports whether the choice field has a selected value.
func (f *ChoiceFormField) HasValue() bool {
	if f.multiple {
		return f.multiValue != nil
	}
	return f.hasSingleValue
}

// Value returns the field's selected value ([]string for multiple selects,
// string when selected, or nil when unselected).
func (f *ChoiceFormField) Value() any {
	if f.multiple {
		if f.multiValue == nil {
			return nil
		}
		out := make([]string, len(f.multiValue))
		copy(out, f.multiValue)
		return out
	}
	if !f.hasSingleValue {
		return nil
	}
	return f.singleValue
}

// SubmittedValue returns the submitted value excluding disabled options on a
// multiple select, matching Symfony's ChoiceFormField::getSubmittedValue().
func (f *ChoiceFormField) SubmittedValue() any {
	if !f.multiple {
		return f.Value()
	}
	if f.multiValue == nil {
		return nil
	}
	out := make([]string, 0, len(f.multiValue))
	for idx, val := range f.multiValue {
		if idx < len(f.selectedOptions) {
			optIdx := f.selectedOptions[idx]
			if optIdx >= 0 && optIdx < len(f.options) && f.options[optIdx].disabled {
				continue
			}
		}
		out = append(out, val)
	}
	return out
}

// IsDisabled reports whether the field or its selected option is disabled.
func (f *ChoiceFormField) IsDisabled() bool {
	if f.fieldType == "checkbox" {
		return f.isNodeDisabled()
	}
	if f.isNodeDisabled() && f.fieldType == "select" {
		return true
	}
	if f.fieldType == "radio" {
		return f.checkedRadio >= 0 && f.checkedRadio < len(f.options) && f.options[f.checkedRadio].disabled
	}
	if f.fieldType == "select" && !f.multiple {
		return f.selectedOption >= 0 && f.selectedOption < len(f.options) && f.options[f.selectedOption].disabled
	}
	return false
}

// Select sets the choice field value (alias for [ChoiceFormField.SetValue]).
func (f *ChoiceFormField) Select(value any) error { return f.SetValue(value) }

// Tick checks a checkbox field.
func (f *ChoiceFormField) Tick() error {
	if f.fieldType != "checkbox" {
		return invalidNode("cannot tick %q as it is not a checkbox (%s)", f.name, f.fieldType)
	}
	return f.SetValue(true)
}

// Untick unchecks a checkbox field.
func (f *ChoiceFormField) Untick() error {
	if f.fieldType != "checkbox" {
		return invalidNode("cannot untick %q as it is not a checkbox (%s)", f.name, f.fieldType)
	}
	return f.SetValue(false)
}

// SelectByText selects one or more <option> elements by their normalized
// visible text content, matching Symfony's ChoiceFormField::selectByText().
func (f *ChoiceFormField) SelectByText(texts ...string) error {
	if f.fieldType != "select" {
		return invalidNode("cannot call SelectByText on %q as it is not a select (%s)", f.name, f.fieldType)
	}
	if len(texts) == 0 {
		return invalidArg("SelectByText requires at least one text argument")
	}

	vals := make([]string, 0, len(texts))
	selIdxs := make([]int, 0, len(texts))
	lastIdx := -1
	for _, needle := range texts {
		idx, err := f.resolveTextToOption(needle)
		if err != nil {
			return err
		}
		lastIdx = idx
		selIdxs = append(selIdxs, idx)
		vals = append(vals, f.options[idx].value)
	}

	if f.multiple {
		if err := f.SetValue(vals); err != nil {
			return err
		}
		f.selectedOptions = selIdxs
	} else {
		if len(texts) > 1 {
			return invalidArg("the value for %q cannot be an array", f.name)
		}
		if err := f.SetValue(vals[0]); err != nil {
			return err
		}
		f.selectedOption = lastIdx
	}
	return nil
}

func (f *ChoiceFormField) resolveTextToOption(text string) (int, error) {
	needle := normalizeHTMLWhitespace(text)
	for i, opt := range f.options {
		if opt.text == needle {
			return i, nil
		}
	}
	return -1, invalidArg("input %q has no option with text %q", f.name, text)
}

// SetValue updates the choice field's value, validating against available
// options unless [ChoiceFormField.DisableValidation] was called.
func (f *ChoiceFormField) SetValue(value any) error {
	if f.fieldType == "checkbox" {
		if b, ok := value.(bool); ok {
			if !b {
				f.hasSingleValue = false
				f.singleValue = ""
				return nil
			}
			f.hasSingleValue = true
			if len(f.options) > 0 {
				f.singleValue = f.options[0].value
			}
			return nil
		}
	}

	// Check slice values ([]string or []any)
	if sliceVals, isSlice, err := asStringSlice(value); isSlice {
		if err != nil {
			return err
		}
		if !f.multiple {
			return invalidArg("the value for %q cannot be an array", f.name)
		}
		for _, v := range sliceVals {
			if !f.containsOption(v) {
				return invalidArg("input %q cannot take %q as a value", f.name, v)
			}
		}
		f.multiValue = sliceVals
		f.selectedOptions = make([]int, len(sliceVals))
		used := make(map[int]bool, len(sliceVals))
		for key, v := range sliceVals {
			f.selectedOptions[key] = -1
			for i, opt := range f.options {
				if opt.value == v && !used[i] {
					f.selectedOptions[key] = i
					used[i] = true
					break
				}
			}
		}
		return nil
	}

	// Scalar value
	s, err := stringifyScalar(value)
	if err != nil {
		return err
	}
	if !f.containsOption(s) {
		return invalidArg("input %q cannot take %q as a value", f.name, s)
	}
	if f.multiple {
		return f.SetValue([]string{s})
	}

	f.hasSingleValue = true
	f.singleValue = s
	if f.fieldType == "radio" {
		f.checkRadio(s)
	} else if f.fieldType == "select" {
		f.selectedOption = -1
		for i, opt := range f.options {
			if opt.value == s {
				f.selectedOption = i
				break
			}
		}
	}
	return nil
}

// AddChoice appends an <option> or radio <input> element to the choice field.
func (f *ChoiceFormField) AddChoice(node *Node) error {
	if !f.multiple && f.fieldType != "radio" && f.fieldType != "select" {
		return invalidNode("unable to add a choice for %q (type is %q)", f.name, f.fieldType)
	}
	expectedTag := "input"
	if f.fieldType == "select" {
		expectedTag = "option"
	}
	if node == nil || node.Name != expectedTag {
		got := ""
		if node != nil {
			got = node.Name
		}
		return invalidNode("unable to add a choice for %q: expected %q, got %q", f.name, expectedTag, got)
	}

	opt := f.buildOptionValue(node)
	f.options = append(f.options, opt)
	idx := len(f.options) - 1

	selectedAttr := "checked"
	if f.fieldType == "select" {
		selectedAttr = "selected"
	}
	if node.HasAttribute(selectedAttr) {
		if f.multiple {
			f.multiValue = append(f.multiValue, opt.value)
			f.selectedOptions = append(f.selectedOptions, idx)
		} else {
			f.hasSingleValue = true
			f.singleValue = opt.value
			if f.fieldType == "radio" {
				f.checkedRadio = idx
			} else {
				f.selectedOption = idx
			}
		}
	}
	return nil
}

// AvailableOptionValues returns all option values in DOM order.
func (f *ChoiceFormField) AvailableOptionValues() []string {
	out := make([]string, len(f.options))
	for i, opt := range f.options {
		out[i] = opt.value
	}
	return out
}

// DisableValidation disables option value validation on this field.
func (f *ChoiceFormField) DisableValidation() *ChoiceFormField {
	f.validationDisabled = true
	return f
}

func (f *ChoiceFormField) containsOption(val string) bool {
	if f.validationDisabled {
		return true
	}
	for _, opt := range f.options {
		if opt.value == val {
			return true
		}
	}
	return false
}

func (f *ChoiceFormField) checkRadio(val string) {
	f.checkedRadio = -1
	for i, opt := range f.options {
		if opt.value == val {
			if f.checkedRadio < 0 {
				f.checkedRadio = i
			}
			if !opt.disabled {
				f.checkedRadio = i
				return
			}
		}
	}
}

// FileUpload represents the PHP $_FILES-style metadata produced by [FileFormField].
type FileUpload struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	TmpName string `json:"tmp_name"`
	Error   int    `json:"error"`
	Size    int64  `json:"size"`
}

// FileFormField represents an <input type="file"> form field, matching
// Symfony's FileFormField.
type FileFormField struct {
	baseField
	upload      FileUpload
	rawPathSet  bool
	rawPath     string
	tempFiles   []string
	maxFileSize int64
}

// NewFileFormField creates a FileFormField from an <input type="file"> node.
func NewFileFormField(node *Node) (*FileFormField, error) {
	if node == nil || node.Type != ElementNode {
		return nil, invalidNode("FileFormField requires an element node")
	}
	if node.Name != "input" {
		return nil, invalidNode("FileFormField can only be created from an input tag (%q given)", node.Name)
	}
	if strings.ToLower(node.GetAttribute("type")) != "file" {
		return nil, invalidNode("FileFormField requires input type=file (%q given)", node.GetAttribute("type"))
	}
	return &FileFormField{
		baseField:   baseField{node: node, name: node.GetAttribute("name")},
		upload:      FileUpload{Error: UploadErrNoFile},
		maxFileSize: DefaultLimits().MaxUploadFileBytes,
	}, nil
}

// Value returns the field's value (a [FileUpload], or a string if [FileFormField.SetFilePath] was called).
func (f *FileFormField) Value() any {
	if f.rawPathSet {
		return f.rawPath
	}
	return f.upload
}

// FileValue returns the structured [FileUpload] value.
func (f *FileFormField) FileValue() FileUpload { return f.upload }

// HasValue always returns true for FileFormField.
func (f *FileFormField) HasValue() bool { return true }

// IsDisabled reports whether the file input is disabled.
func (f *FileFormField) IsDisabled() bool { return f.isNodeDisabled() }

// SetErrorCode sets a PHP UPLOAD_ERR_* error code on the file field.
func (f *FileFormField) SetErrorCode(code int) error {
	switch code {
	case UploadErrIniSize, UploadErrFormSize, UploadErrPartial, UploadErrNoFile,
		UploadErrNoTmpDir, UploadErrCantWrite, UploadErrExtension:
		f.rawPathSet = false
		f.upload = FileUpload{Error: code}
		return nil
	default:
		return invalidArg("the error code %d is not valid", code)
	}
}

// Upload copies path to a secure temporary file (mode 0600, created via
// [os.CreateTemp]) or sets [UploadErrNoFile] if path is empty or unreadable.
func (f *FileFormField) Upload(path string) error {
	return f.SetValue(path)
}

// SetFilePath sets the raw path string without copying, matching Symfony's
// FileFormField::setFilePath().
func (f *FileFormField) SetFilePath(path string) {
	f.rawPathSet = true
	f.rawPath = path
}

// SetValue uploads the file at path (if string and readable) or resets to
// [UploadErrNoFile].
func (f *FileFormField) SetValue(value any) error {
	f.rawPathSet = false
	if value == nil {
		f.upload = FileUpload{Error: UploadErrNoFile}
		return nil
	}
	path, ok := value.(string)
	if !ok {
		return invalidArg("file field value must be a string path or nil")
	}
	if path == "" {
		f.upload = FileUpload{Error: UploadErrNoFile}
		return nil
	}

	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		f.upload = FileUpload{Error: UploadErrNoFile}
		return nil
	}
	if f.maxFileSize > 0 && info.Size() > f.maxFileSize {
		return limitExceeded("upload file size %d exceeds limit %d", info.Size(), f.maxFileSize)
	}

	src, err := os.Open(path)
	if err != nil {
		f.upload = FileUpload{Error: UploadErrNoFile}
		return nil
	}
	defer src.Close()

	base := filepath.Base(path)
	ext := sanitizeTempExt(filepath.Ext(base))
	pattern := "domcrawler-*"
	if ext != "" {
		pattern += ext
	}
	tmp, err := os.CreateTemp("", pattern)
	if err != nil {
		return fmt.Errorf("domcrawler: create temp upload file: %w", err)
	}
	tmpName := tmp.Name()
	var copied int64
	if f.maxFileSize > 0 {
		copied, err = io.Copy(tmp, io.LimitReader(src, f.maxFileSize+1))
		if err == nil && copied > f.maxFileSize {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
			return limitExceeded("upload file size exceeds limit %d", f.maxFileSize)
		}
	} else {
		copied, err = io.Copy(tmp, src)
	}
	closeErr := tmp.Close()
	if err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("domcrawler: copy upload file: %w", err)
	}
	if closeErr != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("domcrawler: close temp upload file: %w", closeErr)
	}

	f.tempFiles = append(f.tempFiles, tmpName)
	f.upload = FileUpload{
		Name:    base,
		Type:    "",
		TmpName: tmpName,
		Error:   UploadErrOK,
		Size:    copied,
	}
	return nil
}

// Cleanup removes any temporary files created by [FileFormField.Upload].
func (f *FileFormField) Cleanup() error {
	var firstErr error
	for _, p := range f.tempFiles {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) && firstErr == nil {
			firstErr = err
		}
	}
	f.tempFiles = nil
	return firstErr
}

func sanitizeTempExt(ext string) string {
	if len(ext) == 0 || len(ext) > 16 || ext[0] != '.' {
		return ""
	}
	for i := 1; i < len(ext); i++ {
		c := ext[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-') {
			return ""
		}
	}
	return ext
}

func stringifyScalar(v any) (string, error) {
	switch x := v.(type) {
	case nil:
		return "", nil
	case string:
		return x, nil
	case bool:
		if x {
			return "1", nil
		}
		return "", nil
	case int:
		return fmt.Sprintf("%d", x), nil
	case int64:
		return fmt.Sprintf("%d", x), nil
	case float64:
		return fmt.Sprintf("%g", x), nil
	default:
		return "", invalidArg("unsupported scalar form field value type %T", v)
	}
}

func asStringSlice(v any) ([]string, bool, error) {
	switch x := v.(type) {
	case []string:
		cp := make([]string, len(x))
		copy(cp, x)
		return cp, true, nil
	case []any:
		out := make([]string, len(x))
		for i, item := range x {
			s, err := stringifyScalar(item)
			if err != nil {
				return nil, true, err
			}
			out[i] = s
		}
		return out, true, nil
	default:
		return nil, false, nil
	}
}
