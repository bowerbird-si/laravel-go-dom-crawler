package domcrawler

// How the tree keeps namespaces and writes attributes, as PHP 8.5's `DOMDocument` does.

import (
	"reflect"
	"testing"
)

// elementNamed is the first element of a document whose local name is localName.
func elementNamed(t *testing.T, doc *Document, localName string) *Node {
	t.Helper()
	var walk func(node *Node) *Node
	walk = func(node *Node) *Node {
		if node.Type == ElementNode && node.LocalName == localName {
			return node
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if found := walk(child); found != nil {
				return found
			}
		}
		return nil
	}
	found := walk(doc.Root)
	if found == nil {
		t.Fatalf("no element named %q in the document", localName)
	}
	return found
}

// namespacesOf is the first element named localName with the namespaces in its scope, as
// `xmlGetNsList()` lists them.
func namespacesOf(t *testing.T, doc *Document, localName string) []NsDecl {
	t.Helper()
	return elementNamed(t, doc, localName).namespacesInScope()
}

// The order of libxml2's `xmlGetNsList()`, which PHP's `namespace` axis shows: `xml` first, each
// ancestor's declarations from the last to the first, and a redeclared prefix last.
func TestNamespacesInScopeAsLibxml2ListsThem(t *testing.T) {
	doc, err := parseXML(`<r xmlns="urn:d" xmlns:q="urn:q"><a xmlns:z="urn:z" xmlns:q="urn:q2" xmlns="urn:d2"/><b xmlns=""><c xmlns:h="urn:h"/></b></r>`, DefaultLimits())
	if err != nil {
		t.Fatalf("the XML parses: %v", err)
	}
	xml := NsDecl{"xml", xmlNamespaceURI}
	q := func(uri string) NsDecl { return NsDecl{"q", uri} }
	defaultNS := func(uri string) NsDecl { return NsDecl{"", uri} }
	if got, want := namespacesOf(t, doc, "r"), []NsDecl{xml, q("urn:q"), defaultNS("urn:d")}; !reflect.DeepEqual(got, want) {
		t.Errorf("`r` = %v, want %v", got, want)
	}
	// Each of the element's declarations takes the earlier one's prefix and moves to the end.
	if got, want := namespacesOf(t, doc, "a"), []NsDecl{xml, defaultNS("urn:d2"), q("urn:q2"), {"z", "urn:z"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("`a` = %v, want %v", got, want)
	}
	// The empty default namespace of `b` takes the outer one's place, after `q`.
	if got, want := namespacesOf(t, doc, "c"), []NsDecl{xml, q("urn:q"), defaultNS(""), {"h", "urn:h"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("`c` = %v, want %v", got, want)
	}
}

// In an HTML document only a default `xmlns` attribute declares a namespace, as PHP's
// `DOMElement::setAttribute()` takes it: a declaration with a prefix stays an attribute.
func TestNamespacesInScopeOfHTMLElements(t *testing.T) {
	doc, err := parseHTMLString(`<div xmlns="urn:d" xmlns:b="urn:b"><p xmlns="urn:p"></p><q></q></div>`, DefaultLimits())
	if err != nil {
		t.Fatalf("the HTML parses: %v", err)
	}
	xml := NsDecl{"xml", xmlNamespaceURI}
	defaultNS := func(uri string) NsDecl { return NsDecl{"", uri} }
	for name, want := range map[string][]NsDecl{
		"div": {xml, defaultNS("urn:d")},
		"p":   {xml, defaultNS("urn:p")},
		// `q` has the default namespace of its parent in scope.
		"q": {xml, defaultNS("urn:d")},
	} {
		if got := namespacesOf(t, doc, name); !reflect.DeepEqual(got, want) {
			t.Errorf("`%s` = %v, want %v", name, got, want)
		}
	}
}

// A default `xmlns` whose URI is already the default namespace in scope leaves nothing on the
// element: PHP's `setAttribute()` declares a namespace only once per scope.
func TestDefaultXmlnsDeclaredInScopeAgainIsDropped(t *testing.T) {
	doc, err := parseHTMLString(
		`<div xmlns="urn:d"><p xmlns="urn:d"></p><q xmlns="urn:q"><b xmlns="urn:d"></b><i xmlns="urn:q"></i></q></div><r xmlns="urn:d"></r>`,
		DefaultLimits())
	if err != nil {
		t.Fatalf("the HTML parses: %v", err)
	}
	xml := NsDecl{"xml", xmlNamespaceURI}
	defaultNS := func(uri string) NsDecl { return NsDecl{"", uri} }
	for name, want := range map[string][]NsDecl{
		"p": {xml, defaultNS("urn:d")},
		"b": {xml, defaultNS("urn:d")},
		"i": {xml, defaultNS("urn:q")},
		"r": {xml, defaultNS("urn:d")},
	} {
		if got := namespacesOf(t, doc, name); !reflect.DeepEqual(got, want) {
			t.Errorf("`%s` = %v, want %v", name, got, want)
		}
	}
	if got, want := doc.Root.OuterHTML(),
		`<html><head></head><body><div xmlns="urn:d"><p></p><q xmlns="urn:q"><b xmlns="urn:d"></b><i></i></q></div><r xmlns="urn:d"></r></body></html>`; got != want {
		t.Errorf("the document = %s, want %s", got, want)
	}
	if value, has := elementNamed(t, doc, "p").attr("xmlns"); has {
		t.Errorf("`p` has the attribute xmlns=%q; the declaration is dropped", value)
	}
	if value, has := elementNamed(t, doc, "b").attr("xmlns"); !has || value != "urn:d" {
		t.Errorf("`b` has xmlns = %q, %v; want urn:d", value, has)
	}
}

// `htmlAttrDumpOutput()` puts an attribute value with double quotes and no single quote in single
// quotes; as a URI attribute has its double quotes percent-escaped first, it always goes in
// double quotes.
func TestAttributeValuesInDoubleQuotesUnlessTheyHoldOne(t *testing.T) {
	doc, err := parseHTMLString(
		`<body><a href='a"b'></a><p title='a"b'></p><p title="a'b"></p><p title="a&quot;b'c"></p><a href="a'b"></a></body>`,
		DefaultLimits())
	if err != nil {
		t.Fatalf("the HTML parses: %v", err)
	}
	var serialized []string
	for child := elementNamed(t, doc, "body").FirstChild; child != nil; child = child.NextSibling {
		serialized = append(serialized, child.OuterHTML())
	}
	want := []string{
		`<a href="a%22b"></a>`,
		`<p title='a"b'></p>`,
		`<p title="a'b"></p>`,
		`<p title="a&quot;b'c"></p>`,
		`<a href="a'b"></a>`,
	}
	if !reflect.DeepEqual(serialized, want) {
		t.Errorf("the body's children = %q, want %q", serialized, want)
	}
}
