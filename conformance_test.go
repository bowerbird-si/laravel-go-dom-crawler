package domcrawler_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	domcrawler "github.com/bowerbird-si/laravel-go-dom-crawler"
	"github.com/bowerbird-si/laravel-go-dom-crawler/cssselector"
)

func loadFixtureFile(t *testing.T, name string, dst any) {
	t.Helper()
	path := filepath.Join("testdata", "conformance", name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture %s: %v", path, err)
	}
	if err := json.Unmarshal(data, dst); err != nil {
		t.Fatalf("parse fixture %s: %v", path, err)
	}
}

// ---------------------------------------------------------------------------
// 1. css_selector.json
// ---------------------------------------------------------------------------

type cssFixtureFile struct {
	Cases []struct {
		ID       string  `json:"id"`
		Op       string  `json:"op"`
		Selector string  `json:"selector"`
		HTML     *bool   `json:"html"`
		Prefix   *string `json:"prefix"`
		Out      struct {
			OK         bool   `json:"ok"`
			XPath      string `json:"xpath"`
			ErrorClass string `json:"error_class"`
			Message    string `json:"message"`
		} `json:"out"`
	} `json:"cases"`
}

func TestConformanceCSSSelector(t *testing.T) {
	var file cssFixtureFile
	loadFixtureFile(t, "css_selector.json", &file)
	if len(file.Cases) == 0 {
		t.Fatal("css_selector.json has no cases")
	}

	for _, tc := range file.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			htmlMode := true
			if tc.HTML != nil {
				htmlMode = *tc.HTML
			}
			prefix := cssselector.DefaultPrefix
			if tc.Prefix != nil {
				prefix = *tc.Prefix
			}

			conv, err := cssselector.NewConverter(cssselector.WithHTML(htmlMode))
			if err != nil {
				t.Fatalf("[%s] NewConverter: %v", tc.ID, err)
			}
			got, err := conv.ToXPathWithPrefix(tc.Selector, prefix)
			if tc.Out.OK {
				if err != nil {
					t.Fatalf("[%s] ToXPathWithPrefix(%q, %q) unexpected error: %v", tc.ID, tc.Selector, prefix, err)
				}
				if got != tc.Out.XPath {
					t.Fatalf("[%s] selector %q:\n got: %s\nwant: %s", tc.ID, tc.Selector, got, tc.Out.XPath)
				}
				return
			}

			if err == nil {
				t.Fatalf("[%s] expected %s for %q, got XPath %q", tc.ID, tc.Out.ErrorClass, tc.Selector, got)
			}
			switch tc.Out.ErrorClass {
			case "SyntaxErrorException":
				if !errors.Is(err, cssselector.ErrSyntax) {
					t.Fatalf("[%s] error %v does not match ErrSyntax", tc.ID, err)
				}
			case "ExpressionErrorException":
				if !errors.Is(err, cssselector.ErrExpression) {
					t.Fatalf("[%s] error %v does not match ErrExpression", tc.ID, err)
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// 2. uri_resolver.json
// ---------------------------------------------------------------------------

type uriFixtureFile struct {
	Cases []struct {
		ID      string  `json:"id"`
		Op      string  `json:"op"`
		URI     string  `json:"uri"`
		BaseURI *string `json:"base_uri"`
		Value   string  `json:"value"`
		Out     struct {
			OK         bool   `json:"ok"`
			URI        string `json:"uri"`
			Literal    string `json:"literal"`
			ErrorClass string `json:"error_class"`
		} `json:"out"`
	} `json:"cases"`
}

func TestConformanceURIResolver(t *testing.T) {
	var file uriFixtureFile
	loadFixtureFile(t, "uri_resolver.json", &file)
	if len(file.Cases) == 0 {
		t.Fatal("uri_resolver.json has no cases")
	}

	for _, tc := range file.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			switch tc.Op {
			case "uri_resolve":
				base := ""
				if tc.BaseURI != nil {
					base = *tc.BaseURI
				}
				got, err := domcrawler.ResolveURI(tc.URI, base)
				if tc.Out.OK {
					if err != nil {
						t.Fatalf("[%s] ResolveURI(%q, %q) unexpected error: %v", tc.ID, tc.URI, base, err)
					}
					if got != tc.Out.URI {
						t.Fatalf("[%s] ResolveURI(%q, %q)\n got: %q\nwant: %q", tc.ID, tc.URI, base, got, tc.Out.URI)
					}
				} else {
					if err == nil {
						t.Fatalf("[%s] expected error for ResolveURI(%q, %q), got %q", tc.ID, tc.URI, base, got)
					}
				}
			case "xpath_literal":
				got := domcrawler.XPathLiteral(tc.Value)
				if got != tc.Out.Literal {
					t.Fatalf("[%s] XPathLiteral(%q)\n got: %q\nwant: %q", tc.ID, tc.Value, got, tc.Out.Literal)
				}
			default:
				t.Fatalf("[%s] unknown op %q", tc.ID, tc.Op)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// 3. crawler_query.json
// ---------------------------------------------------------------------------

type queryFixtureFile struct {
	Cases []struct {
		ID                     string            `json:"id"`
		Op                     string            `json:"op"`
		Content                *string           `json:"content"`
		ContentType            *string           `json:"content_type"`
		Mode                   string            `json:"mode"`
		URI                    *string           `json:"uri"`
		DefaultNamespacePrefix *string           `json:"default_namespace_prefix"`
		Namespaces             map[string]string `json:"namespaces"`
		Steps                  []map[string]any  `json:"steps"`
		Inspect                map[string]any    `json:"inspect"`
		Out                    map[string]any    `json:"out"`
	} `json:"cases"`
}

func TestConformanceCrawlerQuery(t *testing.T) {
	var file queryFixtureFile
	loadFixtureFile(t, "crawler_query.json", &file)
	if len(file.Cases) == 0 {
		t.Fatal("crawler_query.json has no cases")
	}

	for _, tc := range file.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			var opts []domcrawler.Option
			if tc.URI != nil {
				opts = append(opts, domcrawler.WithURI(*tc.URI))
			}

			c, err := domcrawler.New(opts...)
			if err != nil {
				t.Fatalf("[%s] New: %v", tc.ID, err)
			}
			if tc.DefaultNamespacePrefix != nil {
				c.SetDefaultNamespacePrefix(*tc.DefaultNamespacePrefix)
			}
			for prefix, ns := range tc.Namespaces {
				c.RegisterNamespace(prefix, ns)
			}

			if tc.Content != nil {
				switch tc.Mode {
				case "xml":
					err = c.AddXMLContent(*tc.Content)
				case "html":
					err = c.AddHTMLContent(*tc.Content)
				default:
					ct := ""
					if tc.ContentType != nil {
						ct = *tc.ContentType
					}
					err = c.AddContent(*tc.Content, ct)
				}
				if err != nil {
					t.Fatalf("[%s] load content error: %v", tc.ID, err)
				}
			}

			wantOK, _ := tc.Out["ok"].(bool)

			var opErr error
			for _, step := range tc.Steps {
				c, opErr = runQueryStep(c, step)
				if opErr != nil || c == nil {
					break
				}
			}

			if opErr != nil {
				if wantOK {
					t.Fatalf("[%s] step error: %v", tc.ID, opErr)
				}
				return
			}

			if c == nil {
				got := map[string]any{"ok": true, "value": nil}
				assertJSONEqual(t, tc.ID, got, tc.Out)
				return
			}

			got, inspectErr := runQueryInspect(c, tc.Inspect)
			if !wantOK {
				if inspectErr == nil {
					t.Fatalf("[%s] expected error (%v), got %#v", tc.ID, tc.Out["error_class"], got)
				}
				return
			}
			if inspectErr != nil {
				t.Fatalf("[%s] inspect error: %v", tc.ID, inspectErr)
			}

			assertJSONEqual(t, tc.ID, got, tc.Out)
		})
	}
}

func runQueryStep(c *domcrawler.Crawler, step map[string]any) (*domcrawler.Crawler, error) {
	op, _ := step["op"].(string)
	switch op {
	case "clear":
		c.Clear()
		return c, nil
	case "filter":
		return c.Filter(strField(step, "selector"))
	case "filter_xpath":
		return c.FilterXPath(strField(step, "xpath"))
	case "eq":
		return c.Eq(intField(step, "index")), nil
	case "first":
		return c.First(), nil
	case "last":
		return c.Last(), nil
	case "slice":
		offset := intField(step, "offset")
		if rawLen, ok := step["length"]; ok && rawLen != nil {
			return c.Slice(offset, int(rawLen.(float64))), nil
		}
		return c.Slice(offset), nil
	case "children":
		if sel, ok := step["selector"].(string); ok && sel != "" {
			return c.Children(sel)
		}
		return c.Children()
	case "siblings":
		return c.Siblings()
	case "next_all":
		return c.NextAll()
	case "previous_all":
		return c.PreviousAll()
	case "ancestors":
		return c.Ancestors()
	case "closest":
		return c.Closest(strField(step, "selector"))
	case "reduce_has_attr":
		attr := strField(step, "attr")
		return c.Reduce(func(node *domcrawler.Crawler, _ int) bool {
			_, ok, err := node.Attr(attr)
			return err == nil && ok
		}), nil
	case "select_link":
		return c.SelectLink(strField(step, "value"))
	case "select_image":
		return c.SelectImage(strField(step, "value"))
	case "select_button":
		return c.SelectButton(strField(step, "value"))
	default:
		return nil, errors.New("unknown step op: " + op)
	}
}

func runQueryInspect(c *domcrawler.Crawler, inspect map[string]any) (map[string]any, error) {
	op, _ := inspect["op"].(string)
	switch op {
	case "count":
		return map[string]any{"ok": true, "value": float64(c.Count())}, nil
	case "base_href":
		if c.BaseHref() == "" {
			return map[string]any{"ok": true, "value": nil}, nil
		}
		return map[string]any{"ok": true, "value": c.BaseHref()}, nil
	case "node_name":
		name, err := c.NodeName()
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "value": name}, nil
	case "each_text":
		vals := c.Each(func(node *domcrawler.Crawler, _ int) any {
			txt, _ := node.Text()
			return txt
		})
		return map[string]any{"ok": true, "value": vals}, nil
	case "each_node_name":
		vals := c.Each(func(node *domcrawler.Crawler, _ int) any {
			name, _ := node.NodeName()
			return name
		})
		return map[string]any{"ok": true, "value": vals}, nil
	case "text":
		norm := true
		if b, ok := inspect["normalize_whitespace"].(bool); ok {
			norm = b
		}
		if def, hasDef := inspect["default"]; hasDef && def != nil {
			return map[string]any{"ok": true, "value": c.TextOr(def.(string), norm)}, nil
		}
		var txt string
		var err error
		if norm {
			txt, err = c.Text()
		} else {
			txt, err = c.TextRaw()
		}
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "value": txt}, nil
	case "inner_text":
		norm := true
		if b, ok := inspect["normalize_whitespace"].(bool); ok {
			norm = b
		}
		txt, err := c.InnerText(norm)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "value": txt}, nil
	case "html":
		if def, hasDef := inspect["default"]; hasDef && def != nil {
			return map[string]any{"ok": true, "value": c.HTMLOr(def.(string))}, nil
		}
		h, err := c.HTML()
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "value": h}, nil
	case "outer_html":
		h, err := c.OuterHTML()
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "value": h}, nil
	case "attr":
		name := strField(inspect, "name")
		if def, hasDef := inspect["default"]; hasDef && def != nil {
			return map[string]any{"ok": true, "value": c.AttrOr(name, def.(string))}, nil
		}
		val, ok, err := c.Attr(name)
		if err != nil {
			return nil, err
		}
		if !ok {
			return map[string]any{"ok": true, "value": nil}, nil
		}
		return map[string]any{"ok": true, "value": val}, nil
	case "extract":
		rawAttrs, _ := inspect["attributes"].([]any)
		attrs := make([]string, len(rawAttrs))
		for i, a := range rawAttrs {
			attrs[i] = a.(string)
		}
		if len(attrs) == 1 {
			one := c.ExtractOne(attrs[0])
			vals := make([]any, len(one))
			for i, s := range one {
				vals[i] = s
			}
			return map[string]any{"ok": true, "value": vals}, nil
		}
		rows := c.Extract(attrs)
		vals := make([]any, len(rows))
		for i, r := range rows {
			rowAny := make([]any, len(r))
			for j, s := range r {
				rowAny[j] = s
			}
			vals[i] = rowAny
		}
		return map[string]any{"ok": true, "value": vals}, nil
	case "matches":
		ok, err := c.Matches(strField(inspect, "selector"))
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "value": ok}, nil
	case "link":
		method := strField(inspect, "method")
		l, err := c.Link(method)
		if err != nil {
			return nil, err
		}
		u, err := l.URI()
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "value": map[string]any{"uri": u, "method": l.Method(), "node_name": l.Node().NodeName()}}, nil
	case "links":
		links, err := c.Links()
		if err != nil {
			return nil, err
		}
		out := make([]any, len(links))
		for i, l := range links {
			u, err := l.URI()
			if err != nil {
				return nil, err
			}
			out[i] = map[string]any{"uri": u, "method": l.Method(), "node_name": l.Node().NodeName()}
		}
		return map[string]any{"ok": true, "value": out}, nil
	case "image":
		img, err := c.Image()
		if err != nil {
			return nil, err
		}
		u, err := img.URI()
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "value": map[string]any{"uri": u, "method": img.Method(), "node_name": img.Node().NodeName()}}, nil
	case "images":
		imgs, err := c.Images()
		if err != nil {
			return nil, err
		}
		out := make([]any, len(imgs))
		for i, img := range imgs {
			u, err := img.URI()
			if err != nil {
				return nil, err
			}
			out[i] = map[string]any{"uri": u, "method": img.Method(), "node_name": img.Node().NodeName()}
		}
		return map[string]any{"ok": true, "value": out}, nil
	case "evaluate":
		res, err := c.Evaluate(strField(inspect, "xpath"))
		if err != nil {
			return nil, err
		}
		if res.IsCrawler() {
			names := make([]any, 0, res.Crawler.Count())
			texts := make([]any, 0, res.Crawler.Count())
			for i := range res.Crawler.Count() {
				sub := res.Crawler.Eq(i)
				name, _ := sub.NodeName()
				txt, _ := sub.Text()
				names = append(names, name)
				texts = append(texts, txt)
			}
			return map[string]any{"ok": true, "kind": "nodes", "node_names": names, "texts": texts}, nil
		}
		return map[string]any{"ok": true, "kind": "scalars", "values": res.Values}, nil
	case "constraint":
		kind := strField(inspect, "kind")
		sel := strField(inspect, "selector")
		var matched bool
		var err error
		switch kind {
		case "exists":
			matched, err = c.SelectorExists(sel)
		case "count":
			matched, err = c.SelectorCount(intField(inspect, "count"), sel)
		case "text_same":
			matched, err = c.SelectorTextSame(sel, strField(inspect, "expected"))
		case "text_contains":
			matched, err = c.SelectorTextContains(sel, strField(inspect, "expected"))
		case "any_text_same":
			matched, err = c.AnySelectorTextSame(sel, strField(inspect, "expected"))
		case "any_text_contains":
			matched, err = c.AnySelectorTextContains(sel, strField(inspect, "expected"))
		case "attr_same":
			matched, err = c.SelectorAttributeValueSame(sel, strField(inspect, "attribute"), strField(inspect, "expected"))
		default:
			return nil, errors.New("unknown constraint kind: " + kind)
		}
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "value": matched}, nil
	default:
		return nil, errors.New("unknown inspect op: " + op)
	}
}

// ---------------------------------------------------------------------------
// 4. crawler_forms.json
// ---------------------------------------------------------------------------

type formFixtureFile struct {
	Cases []struct {
		ID      string           `json:"id"`
		Op      string           `json:"op"`
		URI     string           `json:"uri"`
		HTML    string           `json:"html"`
		Method  *string          `json:"method"`
		Select  map[string]any   `json:"select"`
		Actions []map[string]any `json:"actions"`
		Checks  []map[string]any `json:"checks"`
		Out     map[string]any   `json:"out"`
	} `json:"cases"`
}

func TestConformanceCrawlerForms(t *testing.T) {
	var file formFixtureFile
	loadFixtureFile(t, "crawler_forms.json", &file)
	if len(file.Cases) == 0 {
		t.Fatal("crawler_forms.json has no cases")
	}

	for _, tc := range file.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			c, err := domcrawler.NewFromHTML(tc.HTML, domcrawler.WithURI(tc.URI))
			if err != nil {
				t.Fatalf("[%s] NewFromHTML: %v", tc.ID, err)
			}

			wantOK, _ := tc.Out["ok"].(bool)

			var target *domcrawler.Crawler
			switch strField(tc.Select, "by") {
			case "button":
				target, err = c.SelectButton(strField(tc.Select, "value"))
			case "css":
				target, err = c.Filter(strField(tc.Select, "selector"))
			default:
				t.Fatalf("[%s] unknown select.by %q", tc.ID, strField(tc.Select, "by"))
			}
			if err != nil {
				if !wantOK {
					return
				}
				t.Fatalf("[%s] select error: %v", tc.ID, err)
			}

			method := ""
			if tc.Method != nil {
				method = *tc.Method
			}
			form, err := target.Form(nil, method)
			if err != nil {
				if !wantOK {
					return
				}
				t.Fatalf("[%s] Form() error: %v", tc.ID, err)
			}
			defer func() { _ = form.Cleanup() }()

			for _, act := range tc.Actions {
				if err := runFormAction(form, act); err != nil {
					if !wantOK {
						return
					}
					t.Fatalf("[%s] action %v error: %v", tc.ID, act["op"], err)
				}
			}

			if !wantOK {
				t.Fatalf("[%s] expected error (%v), but all form operations succeeded", tc.ID, tc.Out["error_class"])
			}

			uri, err := form.URI()
			if err != nil {
				t.Fatalf("[%s] form.URI(): %v", tc.ID, err)
			}

			got := map[string]any{
				"ok":         true,
				"uri":        uri,
				"method":     form.Method(),
				"name":       form.Name(),
				"values":     form.Values(),
				"php_values": form.PHPValues(),
				"files":      form.Files(),
				"php_files":  form.PHPFiles(),
			}

			if len(tc.Checks) > 0 {
				checksOut := make(map[string]any, len(tc.Checks))
				for _, chk := range tc.Checks {
					key := strField(chk, "key")
					val, err := runFormCheck(form, chk)
					if err != nil {
						t.Fatalf("[%s] check %q error: %v", tc.ID, key, err)
					}
					checksOut[key] = val
				}
				got["checks"] = checksOut
			}

			assertJSONEqual(t, tc.ID, got, tc.Out)
		})
	}
}

func runFormAction(form *domcrawler.Form, act map[string]any) error {
	op := strField(act, "op")
	switch op {
	case "set_values":
		vals, _ := act["values"].(map[string]any)
		return form.SetValues(vals)
	case "disable_validation":
		form.DisableValidation()
		return nil
	case "remove":
		form.Remove(strField(act, "name"))
		return nil
	case "tick":
		f, err := form.Get(strField(act, "name"))
		if err != nil {
			return err
		}
		return f.(*domcrawler.ChoiceFormField).Tick()
	case "untick":
		f, err := form.Get(strField(act, "name"))
		if err != nil {
			return err
		}
		return f.(*domcrawler.ChoiceFormField).Untick()
	case "select":
		f, err := form.Get(strField(act, "name"))
		if err != nil {
			return err
		}
		return f.(*domcrawler.ChoiceFormField).Select(act["value"])
	case "select_by_text":
		f, err := form.Get(strField(act, "name"))
		if err != nil {
			return err
		}
		choice := f.(*domcrawler.ChoiceFormField)
		switch v := act["text"].(type) {
		case string:
			return choice.SelectByText(v)
		case []any:
			texts := make([]string, len(v))
			for i, item := range v {
				texts[i] = item.(string)
			}
			return choice.SelectByText(texts...)
		default:
			return errors.New("unexpected select_by_text value type")
		}
	case "set_file_error":
		f, err := form.Get(strField(act, "name"))
		if err != nil {
			return err
		}
		return f.(*domcrawler.FileFormField).SetErrorCode(intField(act, "code"))
	case "set_file_path":
		f, err := form.Get(strField(act, "name"))
		if err != nil {
			return err
		}
		f.(*domcrawler.FileFormField).SetFilePath(strField(act, "path"))
		return nil
	default:
		return errors.New("unknown form action: " + op)
	}
}

func runFormCheck(form *domcrawler.Form, chk map[string]any) (any, error) {
	op := strField(chk, "op")
	name := strField(chk, "name")
	switch op {
	case "has":
		return form.Has(name), nil
	case "label_text":
		f, err := form.Get(name)
		if err != nil {
			return nil, err
		}
		lbl := f.(domcrawler.FormField).Label()
		if lbl == nil {
			return nil, nil
		}
		return lbl.TextContent(), nil
	case "has_value":
		f, err := form.Get(name)
		if err != nil {
			return nil, err
		}
		return f.(domcrawler.FormField).HasValue(), nil
	case "is_disabled":
		f, err := form.Get(name)
		if err != nil {
			return nil, err
		}
		return f.(domcrawler.FormField).IsDisabled(), nil
	case "field_type":
		f, err := form.Get(name)
		if err != nil {
			return nil, err
		}
		return f.(*domcrawler.ChoiceFormField).Type(), nil
	case "is_multiple":
		f, err := form.Get(name)
		if err != nil {
			return nil, err
		}
		return f.(*domcrawler.ChoiceFormField).IsMultiple(), nil
	case "available_options":
		f, err := form.Get(name)
		if err != nil {
			return nil, err
		}
		return f.(*domcrawler.ChoiceFormField).AvailableOptionValues(), nil
	default:
		return nil, errors.New("unknown form check: " + op)
	}
}

func strField(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

func intField(m map[string]any, key string) int {
	f, _ := m[key].(float64)
	return int(f)
}

func assertJSONEqual(t *testing.T, id string, got, want any) {
	t.Helper()
	gotBytes, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("[%s] marshal got: %v", id, err)
	}
	wantBytes, err := json.Marshal(want)
	if err != nil {
		t.Fatalf("[%s] marshal want: %v", id, err)
	}
	var gotNorm, wantNorm any
	if err := json.Unmarshal(gotBytes, &gotNorm); err != nil {
		t.Fatalf("[%s] unmarshal got: %v", id, err)
	}
	if err := json.Unmarshal(wantBytes, &wantNorm); err != nil {
		t.Fatalf("[%s] unmarshal want: %v", id, err)
	}
	if !reflect.DeepEqual(gotNorm, wantNorm) {
		t.Fatalf("[%s] mismatch:\n got: %s\nwant: %s", id, string(gotBytes), string(wantBytes))
	}
}
