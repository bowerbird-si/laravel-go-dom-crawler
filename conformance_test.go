package domcrawler_test

// PHP parity conformance runner: it runs every fixture `symfony/dom-crawler` v8.2.1 and
// `symfony/css-selector` v8.2.1 generated. A case passes when the port returns PHP's value, or an
// error of the same class with the same message.
//
// The runner does what the PHP generator does, so that a difference is the port's and not the
// runner's: it reads a fixture in the order PHP's `json_decode()` keeps an array, and it compares
// results as PHP's `json_encode()` would write them.

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	domcrawler "github.com/bowerbird-si/laravel-go-dom-crawler"
	"github.com/bowerbird-si/laravel-go-dom-crawler/cssselector"
)

func TestConformanceCSSSelector(t *testing.T) {
	checkGroup(t, "css_selector.json")
}

func TestConformanceURIResolverAndXPathLiteral(t *testing.T) {
	checkGroup(t, "uri_resolver.json")
}

func TestConformanceCrawlerQuery(t *testing.T) {
	checkGroup(t, "crawler_query.json")
}

func TestConformanceCrawlerForms(t *testing.T) {
	checkGroup(t, "crawler_forms.json")
}

// fixturePath is where `scripts/kit parity sync` copies the PHP fixtures from the Rust package.
func fixturePath(name string) string {
	return filepath.Join("testdata", "conformance", name)
}

// checkGroup fails for every case of a fixture file whose outcome differs from PHP's.
func checkGroup(t *testing.T, name string) {
	t.Helper()
	data, err := os.ReadFile(fixturePath(name))
	if err != nil {
		t.Fatalf("failed to read %s: %v", name, err)
	}
	list, err := decodeCases(data)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if len(list) == 0 {
		t.Fatalf("missing cases array in %s", name)
	}
	for _, c := range list {
		checkCase(t, c)
	}
}

// decodeCases reads the cases of a fixture file, in their order.
func decodeCases(data []byte) ([]*object, error) {
	root, err := decodeJSON(data)
	if err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	raw, ok := asObject(root).get("cases").([]any)
	if !ok {
		return nil, nil
	}
	cases := make([]*object, 0, len(raw))
	for _, item := range raw {
		cases = append(cases, asObject(item))
	}
	return cases, nil
}

// checkCase fails the test when the port's outcome for a case differs from PHP's `out`.
func checkCase(t testing.TB, c *object) {
	t.Helper()
	difference := outcomeDifference(c.get("out"), caseOutcome(c))
	if difference != "" {
		t.Errorf("case %s: %s\n   case: %s", asString(c.get("id")), difference, encodeJSON(c))
	}
}

// runCase runs one case and returns the generator's result object, or the error the port returns.
func runCase(c *object) (any, error) {
	switch asString(c.get("op")) {
	case "css_to_xpath":
		converter, err := cssselector.NewConverter(cssselector.WithHTML(boolOr(c.get("html"), true)))
		if err != nil {
			return nil, err
		}
		xpath, err := converter.ToXPathWithPrefix(asString(c.get("selector")), stringOr(c.get("prefix"), "descendant-or-self::"))
		if err != nil {
			return nil, err
		}
		return newValue("xpath", xpath), nil
	case "uri_resolve":
		uri := asString(c.get("uri"))
		var resolved string
		var err error
		if base, given := c.get("base_uri").(string); given {
			resolved, err = domcrawler.ResolveURI(uri, base)
		} else {
			resolved, err = domcrawler.ResolveURI(uri)
		}
		if err != nil {
			return nil, err
		}
		return newValue("uri", resolved), nil
	case "xpath_literal":
		return newValue("literal", domcrawler.XPathLiteral(asString(c.get("value")))), nil
	case "crawler":
		return runCrawlerCase(c)
	case "form":
		return runFormCase(c)
	default:
		panic(fmt.Sprintf("unknown op %q", asString(c.get("op"))))
	}
}

func runCrawlerCase(c *object) (any, error) {
	var options []domcrawler.Option
	if uri, given := c.get("uri").(string); given {
		options = append(options, domcrawler.WithURI(uri))
	}
	if baseHref, given := c.get("base_href").(string); given {
		options = append(options, domcrawler.WithBaseHref(baseHref))
	}
	crawler, err := domcrawler.New(options...)
	if err != nil {
		return nil, err
	}

	if prefix, given := c.get("default_namespace_prefix").(string); given {
		crawler.SetDefaultNamespacePrefix(prefix)
	}
	if namespaces := asObject(c.get("namespaces")); namespaces != nil {
		for _, prefix := range namespaces.keys {
			crawler.RegisterNamespace(prefix, asString(namespaces.get(prefix)))
		}
	}

	mode := stringOr(c.get("mode"), "auto")
	charset := stringOr(c.get("charset"), "UTF-8")
	var contentType string
	if value, given := c.get("content_type").(string); given {
		contentType = value
	}
	// `content_hex` gives the content as bytes, for text that is not UTF-8.
	if text, ok := c.get("content_hex").(string); ok {
		content, err := hex.DecodeString(text)
		if err != nil {
			return nil, fmt.Errorf("content_hex: %w", err)
		}
		switch mode {
		case "html":
			err = crawler.AddHTMLBytes(content, charset)
		case "xml":
			err = crawler.AddXMLBytes(content)
		case "auto":
			err = crawler.AddContent(string(content), contentType)
		default:
			panic(fmt.Sprintf("unknown mode %q", mode))
		}
		if err != nil {
			return nil, err
		}
	} else if content, ok := c.get("content").(string); ok {
		switch mode {
		case "html":
			err = crawler.AddHTMLContent(content, charset)
		case "xml":
			err = crawler.AddXMLContent(content)
		case "auto":
			err = crawler.AddContent(content, contentType)
		default:
			panic(fmt.Sprintf("unknown mode %q", mode))
		}
		if err != nil {
			return nil, err
		}
	}

	if steps, ok := c.get("steps").([]any); ok {
		for _, item := range steps {
			step := asObject(item)
			next, found, err := runCrawlerStep(crawler, step)
			if err != nil {
				return nil, err
			}
			// `closest()` returns null when no ancestor matches: the generator stops there.
			if !found {
				return newValue("value", nil), nil
			}
			crawler = next
		}
	}

	inspect := asObject(c.get("inspect"))
	return inspectCrawler(crawler, inspect)
}

// runCrawlerStep applies one `steps` entry; found is false where PHP's method returns null.
func runCrawlerStep(crawler *domcrawler.Crawler, step *object) (next *domcrawler.Crawler, found bool, err error) {
	selector := asString(step.get("selector"))
	switch asString(step.get("op")) {
	case "clear":
		crawler.Clear()
		return crawler, true, nil
	case "filter":
		next, err = crawler.Filter(selector)
	case "filter_xpath":
		next, err = crawler.FilterXPath(asString(step.get("xpath")))
	case "eq":
		// `Crawler::eq()` takes an int: a negative position gives an empty crawler.
		index := asInt(step.get("index"))
		if index < 0 {
			next = crawler.Slice(0, 0)
		} else {
			next = crawler.Eq(int(index))
		}
	case "first":
		next = crawler.First()
	case "last":
		next = crawler.Last()
	case "slice":
		offset := int(asInt(step.get("offset")))
		if length, given := step.get("length").(json.Number); given {
			next = crawler.Slice(offset, int(asInt(length)))
		} else {
			next = crawler.Slice(offset)
		}
	case "children":
		if value, given := step.get("selector").(string); given {
			next, err = crawler.Children(value)
		} else {
			next, err = crawler.Children()
		}
	case "siblings":
		next, err = crawler.Siblings()
	case "next_all":
		next, err = crawler.NextAll()
	case "previous_all":
		next, err = crawler.PreviousAll()
	case "ancestors":
		next, err = crawler.Ancestors()
	case "closest":
		next, err = crawler.Closest(selector)
		return next, next != nil, err
	case "select_link":
		next, err = crawler.SelectLink(asString(step.get("value")))
	case "select_image":
		next, err = crawler.SelectImage(asString(step.get("value")))
	case "select_button":
		next, err = crawler.SelectButton(asString(step.get("value")))
	case "reduce_has_attr":
		attribute := asString(step.get("attr"))
		next = crawler.Reduce(func(node *domcrawler.Crawler, _ int) bool {
			_, has, err := node.Attr(attribute)
			return err == nil && has
		})
	case "reduce_even_index":
		next = crawler.Reduce(func(_ *domcrawler.Crawler, i int) bool { return i%2 == 0 })
	default:
		panic(fmt.Sprintf("unknown step %q", asString(step.get("op"))))
	}
	if err != nil {
		return nil, false, err
	}
	return next, true, nil
}

// optionalString is the PHP value of a `?string` the port gives as a value and whether there is
// one: null without.
func optionalString(value string, given bool) any {
	if !given {
		return nil
	}
	return value
}

// inspectCrawler is the generator's `inspect` of a crawler.
func inspectCrawler(crawler *domcrawler.Crawler, inspect *object) (any, error) {
	switch asString(inspect.get("op")) {
	case "count":
		return newValue("value", crawler.Count()), nil
	case "uri":
		return newValue("value", optionalString(crawler.URI())), nil
	case "base_href":
		return newValue("value", optionalString(crawler.BaseHref())), nil
	case "node_name":
		name, err := crawler.NodeName()
		if err != nil {
			return nil, err
		}
		return newValue("value", name), nil
	case "text":
		normalize := boolOr(inspect.get("normalize_whitespace"), true)
		var text string
		if fallback, given := inspect.get("default").(string); given {
			text = crawler.TextOr(fallback, normalize)
		} else {
			var err error
			if text, err = crawler.Text(normalize); err != nil {
				return nil, err
			}
		}
		return newValue("value", text), nil
	case "inner_text":
		text, err := crawler.InnerText(boolOr(inspect.get("normalize_whitespace"), true))
		if err != nil {
			return nil, err
		}
		return newValue("value", text), nil
	case "html":
		var html string
		var err error
		if fallback, given := inspect.get("default").(string); given {
			html = crawler.HTMLOr(fallback)
		} else if html, err = crawler.HTML(); err != nil {
			return nil, err
		}
		return newValue("value", html), nil
	case "outer_html":
		html, err := crawler.OuterHTML()
		if err != nil {
			return nil, err
		}
		return newValue("value", html), nil
	case "attr":
		name := asString(inspect.get("name"))
		if fallback, given := inspect.get("default").(string); given {
			return newValue("value", crawler.AttrOr(name, fallback)), nil
		}
		value, has, err := crawler.Attr(name)
		if err != nil {
			return nil, err
		}
		var found any
		if has {
			found = value
		}
		return newValue("value", found), nil
	case "extract":
		names := asArray(inspect.get("attributes"))
		attributes := make([]string, len(names))
		for i, name := range names {
			attributes[i] = asString(name)
		}
		if len(attributes) == 1 {
			return newValue("value", stringsToJSON(crawler.ExtractOne(attributes[0]))), nil
		}
		rows := crawler.Extract(attributes)
		list := make([]any, len(rows))
		for i, row := range rows {
			list[i] = stringsToJSON(row)
		}
		return newValue("value", list), nil
	case "each_text":
		return newValue("value", crawler.Each(func(node *domcrawler.Crawler, _ int) any {
			text, _ := node.Text(true)
			return text
		})), nil
	case "each_node_name":
		return newValue("value", crawler.Each(func(node *domcrawler.Crawler, _ int) any {
			name, _ := node.NodeName()
			return name
		})), nil
	case "matches":
		matches, err := crawler.Matches(asString(inspect.get("selector")))
		if err != nil {
			return nil, err
		}
		return newValue("value", matches), nil
	case "evaluate":
		result, err := crawler.Evaluate(asString(inspect.get("xpath")))
		if err != nil {
			return nil, err
		}
		if result.Crawler != nil {
			names := result.Crawler.Each(func(node *domcrawler.Crawler, _ int) any {
				name, _ := node.NodeName()
				return name
			})
			texts := result.Crawler.Each(func(node *domcrawler.Crawler, _ int) any {
				text, _ := node.Text(true)
				return text
			})
			return newObject("kind", "nodes", "node_names", names, "texts", texts), nil
		}
		values := make([]any, len(result.Values))
		for i, value := range result.Values {
			values[i] = scalarToJSON(value)
		}
		return newObject("kind", "scalars", "values", values), nil
	case "link":
		link, err := crawler.Link(stringOr(inspect.get("method"), "get"))
		if err != nil {
			return nil, err
		}
		value, err := uriElementToJSON(link.URI, link.Method, link.NodeName)
		if err != nil {
			return nil, err
		}
		return newValue("value", value), nil
	case "links":
		links, err := crawler.Links()
		if err != nil {
			return nil, err
		}
		list := make([]any, 0, len(links))
		for _, link := range links {
			value, err := uriElementToJSON(link.URI, link.Method, link.NodeName)
			if err != nil {
				return nil, err
			}
			list = append(list, value)
		}
		return newValue("value", list), nil
	case "image":
		image, err := crawler.Image()
		if err != nil {
			return nil, err
		}
		value, err := uriElementToJSON(image.URI, image.Method, image.NodeName)
		if err != nil {
			return nil, err
		}
		return newValue("value", value), nil
	case "images":
		images, err := crawler.Images()
		if err != nil {
			return nil, err
		}
		list := make([]any, 0, len(images))
		for _, image := range images {
			value, err := uriElementToJSON(image.URI, image.Method, image.NodeName)
			if err != nil {
				return nil, err
			}
			list = append(list, value)
		}
		return newValue("value", list), nil
	case "constraint":
		selector := asString(inspect.get("selector"))
		var matched bool
		var err error
		switch asString(inspect.get("kind")) {
		case "exists":
			matched, err = crawler.SelectorExists(selector)
		case "count":
			matched, err = crawler.SelectorCount(int(asInt(inspect.get("count"))), selector)
		case "text_same":
			matched, err = crawler.SelectorTextSame(selector, asString(inspect.get("expected")))
		case "text_contains":
			matched, err = crawler.SelectorTextContains(selector, asString(inspect.get("expected")))
		case "any_text_same":
			matched, err = crawler.AnySelectorTextSame(selector, asString(inspect.get("expected")))
		case "any_text_contains":
			matched, err = crawler.AnySelectorTextContains(selector, asString(inspect.get("expected")))
		case "attr_same":
			matched, err = crawler.SelectorAttributeValueSame(selector, asString(inspect.get("attribute")), asString(inspect.get("expected")))
		default:
			panic(fmt.Sprintf("unknown constraint kind %q", asString(inspect.get("kind"))))
		}
		if err != nil {
			return nil, err
		}
		return newValue("value", matched), nil
	default:
		panic(fmt.Sprintf("unknown inspect op %q", asString(inspect.get("op"))))
	}
}

// uriElementToJSON is what the generator writes for a link or an image.
func uriElementToJSON(uri func() (string, error), method func() string, nodeName func() string) (*object, error) {
	resolved, err := uri()
	if err != nil {
		return nil, err
	}
	return newObject("uri", resolved, "method", method(), "node_name", nodeName()), nil
}

// scalarToJSON is a scalar as PHP's `json_encode()` writes it: a number that is not finite as null.
func scalarToJSON(value any) any {
	if number, ok := value.(float64); ok && (math.IsNaN(number) || math.IsInf(number, 0)) {
		return nil
	}
	return value
}

// jsonToInput reads a JSON value as the input of a form field.
func jsonToInput(value any) domcrawler.InputValue {
	switch value := value.(type) {
	case string:
		return domcrawler.InputStringValue(value)
	case bool:
		return domcrawler.InputBoolValue(value)
	case json.Number:
		return domcrawler.InputStringValue(value.String())
	case []any:
		list := make([]domcrawler.InputValue, len(value))
		for i, item := range value {
			list[i] = jsonToInput(item)
		}
		return domcrawler.InputListValue(list...)
	case *object:
		entries := make([]domcrawler.ValuePair, 0, len(value.keys))
		for _, key := range value.keys {
			entries = append(entries, domcrawler.ValuePair{Key: key, Value: jsonToInput(value.get(key))})
		}
		return domcrawler.InputMapValue(entries...)
	}
	// PHP's null is the empty string.
	return domcrawler.InputStringValue("")
}

// choiceText is the value a form case gives a choice field: a string, several strings, or the
// boolean PHP's `(string)` cast turns into "1" or "".
type choiceText struct {
	text    string
	items   []string
	isList  bool
	missing bool
}

// jsonToChoice reads a JSON value as the value a choice field selects.
func jsonToChoice(value any) choiceText {
	switch value := value.(type) {
	case string:
		return choiceText{text: value}
	case bool:
		return choiceText{text: asString(value)}
	case []any:
		items := make([]string, len(value))
		for i, item := range value {
			items[i] = asString(item)
		}
		return choiceText{items: items, isList: true}
	}
	return choiceText{missing: true}
}

// fieldValueToJSON is a field's value as PHP's `getValue()` gives it.
func fieldValueToJSON(value domcrawler.FieldValue) any {
	switch value.Kind() {
	case domcrawler.StringValueKind:
		return value.String()
	case domcrawler.MultipleValuesKind:
		items := value.Multiple()
		list := make([]any, len(items))
		for i, item := range items {
			list[i] = item
		}
		return list
	case domcrawler.FileValueKind:
		file, _ := value.File()
		return newObject("name", file.Name, "type", file.Type, "tmp_name", file.TmpName, "error", file.Error, "size", file.Size)
	}
	return nil
}

// generatorFieldError is the `InvalidArgumentException` the generator's `getSingleField()`,
// `getChoiceField()` and `getFileField()` throw for a field of another kind.
func generatorFieldError(name, problem string) error {
	return &domcrawler.Error{Kind: domcrawler.KindInvalidFieldOperation, Message: fmt.Sprintf("Field '%s' %s", name, problem)}
}

// singleField is the generator's `getSingleField()`: the field itself, or its message for a
// compound field.
func singleField(form *domcrawler.Form, name string) (domcrawler.FormField, error) {
	field, err := form.Field(name)
	var portErr *domcrawler.Error
	if errors.As(err, &portErr) && portErr.Kind == domcrawler.KindInvalidFieldOperation {
		return nil, generatorFieldError(name, "is compound, not a single FormField.")
	}
	return field, err
}

// choiceField is the generator's `getChoiceField()`.
func choiceField(form *domcrawler.Form, name string) (*domcrawler.ChoiceFormField, error) {
	field, err := singleField(form, name)
	if err != nil {
		return nil, err
	}
	choice, ok := field.(*domcrawler.ChoiceFormField)
	if !ok {
		return nil, generatorFieldError(name, "is not a ChoiceFormField.")
	}
	return choice, nil
}

// fileField is the generator's `getFileField()`.
func fileField(form *domcrawler.Form, name string) (*domcrawler.FileFormField, error) {
	field, err := singleField(form, name)
	if err != nil {
		return nil, err
	}
	file, ok := field.(*domcrawler.FileFormField)
	if !ok {
		return nil, generatorFieldError(name, "is not a FileFormField.")
	}
	return file, nil
}

func runFormCase(c *object) (any, error) {
	var options []domcrawler.Option
	if uri, given := c.get("uri").(string); given {
		options = append(options, domcrawler.WithURI(uri))
	}
	if baseHref, given := c.get("base_href").(string); given {
		options = append(options, domcrawler.WithBaseHref(baseHref))
	}
	html := asString(c.get("html"))
	// `action_query_pairs` fills `%QUERY%` with `k1=1&k2=1&…`, as the PHP generator does.
	if pairs, ok := c.get("action_query_pairs").(json.Number); ok {
		count, err := pairs.Int64()
		if err != nil {
			return nil, err
		}
		var query strings.Builder
		for index := int64(1); index <= count; index++ {
			if index > 1 {
				query.WriteByte('&')
			}
			fmt.Fprintf(&query, "k%d=1", index)
		}
		html = strings.ReplaceAll(html, "%QUERY%", query.String())
	}
	crawler, err := domcrawler.NewFromHTML(html, options...)
	if err != nil {
		return nil, err
	}

	selector := asObject(c.get("select"))
	var target *domcrawler.Crawler
	switch asString(selector.get("by")) {
	case "button":
		target, err = crawler.SelectButton(asString(selector.get("value")))
	case "css":
		target, err = crawler.Filter(asString(selector.get("selector")))
	default:
		panic(fmt.Sprintf("unknown form select by %q", asString(selector.get("by"))))
	}
	if err != nil {
		return nil, err
	}

	var values []domcrawler.ValuePair
	if initial := asObject(c.get("initial_values")); initial != nil {
		for _, name := range initial.keys {
			values = append(values, domcrawler.ValuePair{Key: name, Value: jsonToInput(initial.get(name))})
		}
	}
	form, err := target.Form(values, methodOr(c.get("method"))...)
	if err != nil {
		return nil, err
	}

	if actions, ok := c.get("actions").([]any); ok {
		for _, item := range actions {
			if err := runFormAction(form, asObject(item)); err != nil {
				return nil, err
			}
		}
	}
	return formResult(c, form)
}

// runFormAction is one of a form case's `actions`, as the PHP generator runs it.
func runFormAction(form *domcrawler.Form, action *object) error {
	name := asString(action.get("name"))
	choice := func() (*domcrawler.ChoiceFormField, error) { return choiceField(form, name) }
	file := func() (*domcrawler.FileFormField, error) { return fileField(form, name) }
	switch asString(action.get("op")) {
	case "disable_validation":
		form.DisableValidation()
		return nil
	case "set_values":
		var values []domcrawler.ValuePair
		if entries := asObject(action.get("values")); entries != nil {
			for _, key := range entries.keys {
				values = append(values, domcrawler.ValuePair{Key: key, Value: jsonToInput(entries.get(key))})
			}
		}
		return form.SetValues(values)
	case "set_field":
		return form.SetFieldValue(name, jsonToInput(action.get("value")))
	case "select", "select_by_text":
		field, err := choice()
		if err != nil {
			return err
		}
		value := action.get("value")
		if asString(action.get("op")) == "select_by_text" {
			value = action.get("text")
		}
		given := jsonToChoice(value)
		if given.missing {
			panic(fmt.Sprintf("unexpected value for a choice field: %s", encodeJSON(value)))
		}
		if asString(action.get("op")) == "select" {
			if given.isList {
				return field.Select(given.items)
			}
			return field.Select(given.text)
		}
		if given.isList {
			return field.SelectTexts(given.items)
		}
		return field.SelectByText(given.text)
	case "tick":
		field, err := choice()
		if err != nil {
			return err
		}
		return field.Tick()
	case "untick":
		field, err := choice()
		if err != nil {
			return err
		}
		return field.Untick()
	case "remove":
		return form.Remove(name)
	case "set_file_path":
		field, err := file()
		if err != nil {
			return err
		}
		field.SetFilePath(asString(action.get("path")))
		return nil
	case "set_file_error":
		field, err := file()
		if err != nil {
			return err
		}
		return field.SetErrorCode(int(asInt(action.get("code"))))
	case "upload_missing":
		field, err := file()
		if err != nil {
			return err
		}
		// A path that is not there leaves `UPLOAD_ERR_NO_FILE`, as in PHP.
		_ = field.Upload(asString(action.get("path")))
		return nil
	default:
		panic(fmt.Sprintf("unknown form action %q", asString(action.get("op"))))
	}
}

// methodOr is the method override the case gives, as the optional argument of
// [domcrawler.Crawler.Form].
func methodOr(value any) []string {
	if method, given := value.(string); given {
		return []string{method}
	}
	return nil
}

// formResult is the generator's `runForm()` output: the case's `checks`, then the URI, method,
// name and values.
func formResult(c *object, form *domcrawler.Form) (any, error) {
	checks := newObject()
	if list, ok := c.get("checks").([]any); ok {
		for _, item := range list {
			check := asObject(item)
			name := asString(check.get("name"))
			var value any
			var err error
			switch asString(check.get("op")) {
			case "has":
				value = form.Has(name)
			case "is_disabled", "has_value", "get_value", "label_text":
				var field domcrawler.FormField
				if field, err = singleField(form, name); err != nil {
					return nil, err
				}
				switch asString(check.get("op")) {
				case "is_disabled":
					value = field.IsDisabled()
				case "has_value":
					value = field.HasValue()
				case "get_value":
					value = fieldValueToJSON(field.Value())
				case "label_text":
					if text, found := field.LabelText(); found {
						value = text
					}
				}
			case "field_type", "is_multiple", "available_options":
				var choice *domcrawler.ChoiceFormField
				if choice, err = choiceField(form, name); err != nil {
					return nil, err
				}
				switch asString(check.get("op")) {
				case "field_type":
					value = string(choice.Type())
				case "is_multiple":
					value = choice.IsMultiple()
				case "available_options":
					value = stringsToJSON(choice.AvailableOptionValues())
				}
			default:
				panic(fmt.Sprintf("unknown check op %q", asString(check.get("op"))))
			}
			checks.set(asString(check.get("key")), value)
		}
	}

	uri, err := form.URI()
	if err != nil {
		return nil, err
	}
	out := newObject("uri", uri, "method", form.Method(), "name", form.Name())
	out.set("values", namedValuesToJSON(form.OrderedValues()))
	out.set("php_values", form.PHPValues())
	out.set("files", namedValuesToJSON(form.OrderedFiles()))
	out.set("php_files", form.PHPFiles())
	if len(checks.keys) > 0 {
		out.set("checks", checks)
	}
	return out, nil
}

// namedValuesToJSON is what [domcrawler.Form.OrderedValues] returns, keyed by name.
func namedValuesToJSON(values []domcrawler.FormValue) *object {
	out := newObject()
	for _, value := range values {
		out.set(value.Name, value.Value)
	}
	return out
}

// caseOutcome is the port's result for a case, in the fixture's `out` shape.
func caseOutcome(c *object) any {
	out := newObject()
	value, err := runCase(c)
	if err == nil {
		result := value.(*object)
		for _, key := range result.keys {
			out.set(key, result.get(key))
		}
		out.set("ok", true)
	} else {
		out.set("ok", false)
		out.set("error_class", errorClass(err))
		out.set("message", err.Error())
	}
	return out
}

// errorClass is the class of the PHP exception the port's error stands for.
func errorClass(err error) string {
	var portErr *domcrawler.Error
	if errors.As(err, &portErr) {
		return domcrawler.PHPErrorClass(portErr)
	}
	return cssselector.PHPErrorClass(err)
}

// outcomeDifference says what differs between the port's outcome and PHP's `out`, and "" when
// they agree.
func outcomeDifference(expected, actual any) string {
	if canon(expected) == canon(actual) {
		return ""
	}
	expectedOK, actualOK := "", ""
	if object := asObject(expected); object != nil {
		expectedOK = strconv.FormatBool(boolOr(object.get("ok"), false))
	}
	if object := asObject(actual); object != nil {
		actualOK = strconv.FormatBool(boolOr(object.get("ok"), false))
	}
	if expectedOK != actualOK {
		return "PHP: " + encodeJSON(expected) + "\n   port: " + encodeJSON(actual)
	}
	if expectedOK == "false" {
		expectedObject, actualObject := asObject(expected), asObject(actual)
		return fmt.Sprintf("PHP: %s %q\n   port: %s %q",
			encodeJSON(expectedObject.get("error_class")), asString(expectedObject.get("message")),
			encodeJSON(actualObject.get("error_class")), asString(actualObject.get("message")))
	}
	return "PHP: " + encodeJSON(expected) + "\n   port: " + encodeJSON(actual)
}

// object is a JSON object that keeps the order of its keys, as PHP's `json_decode()` keeps the
// order of an array.
type object struct {
	keys   []string
	values map[string]any
}

func newObject(keysAndValues ...any) *object {
	o := &object{values: map[string]any{}}
	for i := 0; i+1 < len(keysAndValues); i += 2 {
		o.set(keysAndValues[i].(string), keysAndValues[i+1])
	}
	return o
}

func (o *object) get(key string) any {
	return o.values[key]
}

func (o *object) set(key string, value any) {
	if _, seen := o.values[key]; !seen {
		o.keys = append(o.keys, key)
	}
	o.values[key] = value
}

// newValue is the generator's `['value' => …]`.
func newValue(key string, value any) *object {
	return newObject(key, value)
}

// decodeJSON reads JSON with every object as an [object] and every number as a json.Number.
func decodeJSON(data []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	value, err := readJSONValue(decoder)
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("trailing data after the JSON value")
	}
	return value, nil
}

func readJSONValue(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	switch token := token.(type) {
	case json.Delim:
		var o *object
		switch token {
		case '{':
			o = newObject()
			for decoder.More() {
				keyToken, err := decoder.Token()
				if err != nil {
					return nil, err
				}
				value, err := readJSONValue(decoder)
				if err != nil {
					return nil, err
				}
				o.set(keyToken.(string), value)
			}
		case '[':
			list := []any{}
			for decoder.More() {
				value, err := readJSONValue(decoder)
				if err != nil {
					return nil, err
				}
				list = append(list, value)
			}
			if _, err := decoder.Token(); err != nil {
				return nil, err
			}
			return list, nil
		}
		if _, err := decoder.Token(); err != nil {
			return nil, err
		}
		return o, nil
	case json.Number, string, bool, nil:
		return token, nil
	}
	return nil, fmt.Errorf("unexpected token %v", token)
}

// encodeJSON writes a value as JSON, an [object] with its keys in their order.
func encodeJSON(value any) string {
	switch value := value.(type) {
	case *object:
		parts := make([]string, 0, len(value.keys))
		for _, key := range value.keys {
			parts = append(parts, quoteJSON(key)+":"+encodeJSON(value.get(key)))
		}
		return "{" + strings.Join(parts, ",") + "}"
	case []any:
		parts := make([]string, len(value))
		for i, item := range value {
			parts[i] = encodeJSON(item)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case []string:
		parts := make([]string, len(value))
		for i, item := range value {
			parts[i] = quoteJSON(item)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case map[string]any:
		keys := make([]string, 0, len(value))
		for key := range value {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, key := range keys {
			parts = append(parts, quoteJSON(key)+":"+encodeJSON(value[key]))
		}
		return "{" + strings.Join(parts, ",") + "}"
	case nil:
		return "null"
	case string:
		return quoteJSON(value)
	case json.Number:
		return value.String()
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		panic(fmt.Sprintf("cannot write %T as JSON: %v", value, err))
	}
	return string(encoded)
}

// quoteJSON writes text as a JSON string. A byte that is not valid UTF-8 is written as the code
// point U+00XX, so that text in another encoding stays readable in the reports.
func quoteJSON(text string) string {
	var out strings.Builder
	out.Grow(len(text) + 2)
	out.WriteByte('"')
	for i := 0; i < len(text); {
		c := text[i]
		if c < utf8.RuneSelf {
			i++
			switch {
			case c == '"' || c == '\\':
				out.WriteByte('\\')
				out.WriteByte(c)
			case c < 0x20:
				fmt.Fprintf(&out, "\\u%04x", c)
			default:
				out.WriteByte(c)
			}
			continue
		}
		r, size := utf8.DecodeRuneInString(text[i:])
		if r == utf8.RuneError && size == 1 {
			fmt.Fprintf(&out, "\\u%04x", c)
			i++
			continue
		}
		out.WriteString(text[i : i+size])
		i += size
	}
	out.WriteByte('"')
	return out.String()
}

// canon is the canonical text of a result: object keys sorted, every number as a float, so that
// `3`, `3.0` and `3e0` compare equal across encoders.
func canon(value any) string {
	switch value := value.(type) {
	case nil:
		return "null"
	case bool:
		return strconv.FormatBool(value)
	case json.Number:
		number, err := value.Float64()
		if err != nil {
			panic(err)
		}
		return strconv.FormatFloat(number+0.0, 'g', -1, 64)
	case float64:
		return strconv.FormatFloat(value+0.0, 'g', -1, 64)
	case int:
		return strconv.FormatFloat(float64(value)+0.0, 'g', -1, 64)
	case int64:
		return strconv.FormatFloat(float64(value)+0.0, 'g', -1, 64)
	case string:
		return strconv.Quote(value)
	case domcrawler.FileUpload:
		return canon(newObject("error", value.Error, "name", value.Name, "size", value.Size,
			"tmp_name", value.TmpName, "type", value.Type))
	case []any:
		parts := make([]string, len(value))
		for i, item := range value {
			parts[i] = canon(item)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case []string:
		parts := make([]string, len(value))
		for i, item := range value {
			parts[i] = canon(item)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case *object:
		keys := append([]string(nil), value.keys...)
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, key := range keys {
			parts = append(parts, strconv.Quote(key)+":"+canon(value.get(key)))
		}
		return "{" + strings.Join(parts, ",") + "}"
	case map[string]any:
		keys := make([]string, 0, len(value))
		for key := range value {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, key := range keys {
			parts = append(parts, strconv.Quote(key)+":"+canon(value[key]))
		}
		return "{" + strings.Join(parts, ",") + "}"
	}
	panic(fmt.Sprintf("cannot compare %T", value))
}

// asObject reads a JSON value as an object, and nil for anything else.
func asObject(value any) *object {
	if o, ok := value.(*object); ok {
		return o
	}
	return nil
}

// asArray reads a JSON value as an array, and nil for anything else.
func asArray(value any) []any {
	list, _ := value.([]any)
	return list
}

// asString reads a JSON value as the string PHP's `(string)` cast gives it.
func asString(value any) string {
	switch value := value.(type) {
	case string:
		return value
	case json.Number:
		return value.String()
	case bool:
		if value {
			return "1"
		}
	}
	return ""
}

// asInt reads a JSON value as an integer.
func asInt(value any) int64 {
	switch value := value.(type) {
	case json.Number:
		number, _ := value.Int64()
		return number
	case string:
		number, _ := strconv.ParseInt(value, 10, 64)
		return number
	case float64:
		return int64(value)
	}
	return 0
}

func stringOr(value any, fallback string) string {
	if text, ok := value.(string); ok {
		return text
	}
	return fallback
}

func boolOr(value any, fallback bool) bool {
	if b, ok := value.(bool); ok {
		return b
	}
	return fallback
}

func stringsToJSON(values []string) []any {
	list := make([]any, len(values))
	for i, value := range values {
		list[i] = value
	}
	return list
}
