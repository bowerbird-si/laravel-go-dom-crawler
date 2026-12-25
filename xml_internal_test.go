package domcrawler

// How the XML reader keeps a document, as libxml2 reads it for PHP 8.5's `DOMDocument::loadXML()`.

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// saved is the document element as PHP's `DOMDocument::saveXML($node)` writes it.
func saved(t *testing.T, xml string) string {
	t.Helper()
	doc, err := parseXML(xml, DefaultLimits())
	if err != nil {
		t.Fatalf("the XML %s parses: %v", xml, err)
	}
	return doc.DocumentElement.OuterHTML()
}

// xmlCrawler is a crawler on an XML document.
func xmlCrawler(t *testing.T, xml string) *Crawler {
	t.Helper()
	crawler, err := NewFromXML(xml)
	if err != nil {
		t.Fatalf("the XML %s parses: %v", xml, err)
	}
	return crawler
}

// filterXPath is `Crawler::filterXPath()` on a document the test knows it can read.
func filterXPath(t *testing.T, crawler *Crawler, xpath string) *Crawler {
	t.Helper()
	sub, err := crawler.FilterXPath(xpath)
	if err != nil {
		t.Fatalf("filterXPath(%q): %v", xpath, err)
	}
	return sub
}

// scalars are what `Crawler::evaluate()` gives on a crawler for an expression that gives scalars.
func scalars(t *testing.T, crawler *Crawler, xpath string) []any {
	t.Helper()
	result, err := crawler.Evaluate(xpath)
	if err != nil || result.Crawler != nil {
		t.Fatalf("`%s` gives %v, %v; want scalars", xpath, result, err)
	}
	return result.Values
}

// libxml2 keeps a document as it is written: the prefix of each name, where a URI in scope under
// another prefix, or as the default namespace, would do; and every namespace declaration on the
// element that writes it, used or not, before its attributes.
func TestNamesAndDeclarationsStayAsWritten(t *testing.T) {
	cases := [][2]string{
		{`<r xmlns:p="urn:p" xmlns="urn:d"><p:a xmlns:q="urn:q" xmlns="urn:e"><q:b>t</q:b><c/></p:a></r>`,
			`<r xmlns:p="urn:p" xmlns="urn:d"><p:a xmlns:q="urn:q" xmlns="urn:e"><q:b>t</q:b><c></c></p:a></r>`},
		{`<中 xmlns="urn:empty" xmlns:xlink="urn:p"><中 xmlns:q="urn:empty" n0=" "/></中>`,
			`<中 xmlns="urn:empty" xmlns:xlink="urn:p"><中 xmlns:q="urn:empty" n0=" "></中></中>`},
		// Declarations come before attributes, whatever their order in the tag.
		{`<r xmlns:p="urn:p"><a y="2" xmlns="urn:d" x="1" p:b="3"/></r>`,
			`<r xmlns:p="urn:p"><a xmlns="urn:d" y="2" x="1" p:b="3"></a></r>`},
		// A document with no `xmlns:` has its default namespace renamed away, as Symfony does.
		{`<r><a y="2" xmlns="urn:d" x="1"/></r>`, `<r><a y="2" ns="urn:d" x="1"></a></r>`},
		{`<r xmlns="urn:d"><b xmlns=""><c/></b></r>`, `<r ns="urn:d"><b ns=""><c></c></b></r>`},
		// `xmlns=""` ends the default namespace and stays; a name without a prefix matches the
		// element and what is below it again, not `r`, which keeps the default namespace.
		{`<r xmlns="urn:d" xmlns:p="urn:p"><p:a><b xmlns=""><c/></b></p:a></r>`,
			`<r xmlns="urn:d" xmlns:p="urn:p"><p:a><b xmlns=""><c></c></b></p:a></r>`},
	}
	for _, c := range cases {
		if got := saved(t, c[0]); got != c[1] {
			t.Errorf("saved(%s) = %s, want %s", c[0], got, c[1])
		}
	}
	crawler := xmlCrawler(t, `<r xmlns="urn:d" xmlns:p="urn:p"><p:a><b xmlns=""><c/></b></p:a></r>`)
	if got := scalars(t, crawler, "count(//b | //c | //r | //p:a)"); !reflect.DeepEqual(got, []any{float64(3)}) {
		t.Errorf("count(//b | //c | //r | //p:a) = %v, want 3", got)
	}
}

// A declaration with a prefix and no URI declares nothing: libxml2 drops it, and the prefix stays
// bound to what encloses it. It drops `xmlns:xml` too, whose prefix is bound on its own.
func TestADeclarationWithoutAURIDeclaresNothing(t *testing.T) {
	cases := [][2]string{
		{`<r xmlns:q="urn:d"><a xmlns:q=""><q:b>x</q:b></a></r>`, `<r xmlns:q="urn:d"><a><q:b>x</q:b></a></r>`},
		{`<r xmlns:xml="http://www.w3.org/XML/1998/namespace" xml:lang="en"><e/></r>`, `<r xml:lang="en"><e></e></r>`},
	}
	for _, c := range cases {
		if got := saved(t, c[0]); got != c[1] {
			t.Errorf("saved(%s) = %s, want %s", c[0], got, c[1])
		}
	}
}

// Only `xmlns` and `xmlns:prefix` declare a namespace. An attribute such as `z:xmlns` is an
// attribute: PHP writes `<a xmlns="urn:d" z:xmlns="urn:x">`, `d` below it takes the default
// namespace of `a`, not of the attribute's value, and neither a value that names the namespace of
// the `xml` prefix nor a comment that spells the attribute makes a difference.
func TestAnAttributeNamedXmlnsAfterAPrefixDeclaresNothing(t *testing.T) {
	cases := [][2]string{
		{`<r xmlns:z="urn:z"><a z:xmlns="urn:x" xmlns="urn:d"><z:c/><d/></a></r>`,
			`<r xmlns:z="urn:z"><a xmlns="urn:d" z:xmlns="urn:x"><z:c></z:c><d></d></a></r>`},
		{`<r xmlns:z="urn:z"><!-- z:xmlns="urn:x" --><a z:xmlns="http://www.w3.org/XML/1998/namespace" q="z:xmlns="><!-- z:xmlns="urn:d" --></a></r>`,
			`<r xmlns:z="urn:z"><!-- z:xmlns="urn:x" --><a z:xmlns="http://www.w3.org/XML/1998/namespace" q="z:xmlns="><!-- z:xmlns="urn:d" --></a></r>`},
	}
	for _, c := range cases {
		if got := saved(t, c[0]); got != c[1] {
			t.Errorf("saved(%s) = %s, want %s", c[0], got, c[1])
		}
	}
	d := "namespace-uri(//*[local-name() = 'd'])"
	c := "namespace-uri(//*[local-name() = 'c'])"
	withDeclaration := xmlCrawler(t, `<r xmlns:z="urn:z"><a z:xmlns="urn:x" xmlns="urn:d"><z:c/><d/></a></r>`)
	if got := scalars(t, withDeclaration, d); !reflect.DeepEqual(got, []any{"urn:d"}) {
		t.Errorf("%s = %v, want urn:d", d, got)
	}
	if got := scalars(t, withDeclaration, c); !reflect.DeepEqual(got, []any{"urn:z"}) {
		t.Errorf("%s = %v, want urn:z", c, got)
	}
	// Without the real declaration `d` has no namespace: the attribute declared none.
	without := xmlCrawler(t, `<r xmlns:z="urn:z"><a z:xmlns="urn:x"><z:c/><d/></a></r>`)
	if got := scalars(t, without, d); !reflect.DeepEqual(got, []any{""}) {
		t.Errorf("%s = %v, want the empty string", d, got)
	}
	if got := scalars(t, without, c); !reflect.DeepEqual(got, []any{"urn:z"}) {
		t.Errorf("%s = %v, want urn:z", c, got)
	}
}

// A CDATA section is a node of its own, as libxml2 reads it, not part of the text around it; it
// is written back as it is. PHP's `//text()` gives `t1`, `c<d&e`, `t2`, `]`, `t3`, “ and `t4` for
// the document below, the odd ones CDATA sections.
func TestCDATASectionsAreNodesOfTheirOwn(t *testing.T) {
	const xml = `<r>t1<![CDATA[c<d&e]]>t2<![CDATA[]]]>t3<![CDATA[]]>t4</r>`
	if got, want := saved(t, xml), `<r>t1c<d&et2]t3t4</r>`; got != want {
		t.Errorf("saved = %s, want %s", got, want)
	}
	var isCDATA []bool
	var values []string
	for _, node := range filterXPath(t, xmlCrawler(t, xml), "//text()").Nodes() {
		isCDATA = append(isCDATA, node.Type == CDATASectionNode)
		values = append(values, node.Data)
	}
	if want := []bool{false, true, false, true, false, true, false}; !reflect.DeepEqual(isCDATA, want) {
		t.Errorf("CDATA sections = %v, want %v", isCDATA, want)
	}
	if want := []string{"t1", "c<d&e", "t2", "]", "t3", "", "t4"}; !reflect.DeepEqual(values, want) {
		t.Errorf("text values = %q, want %q", values, want)
	}
}

// References in an attribute value are replaced, and a blank that is not one reads as a space;
// libxml2 then writes a carriage return as `&#13;`.
func TestAttributeValuesAreNormalized(t *testing.T) {
	if got, want := saved(t, "<r a=\"x&#9;y&#10;z&#13;w\" b=\"p\tq\" c=\"&#38;#13;\"/>"),
		"<r a=\"x\ty\nz&#13;w\" b=\"p q\" c=\"&amp;#13;\"></r>"; got != want {
		t.Errorf("saved = %s, want %s", got, want)
	}
}

// PHP writes the URI of a namespace as it is, for `&`, which it writes `&#38;`; a value with
// double quotes but no single quote goes in single quotes.
func TestNamespaceURIsAreWrittenAsPHPWritesThem(t *testing.T) {
	cases := [][2]string{
		{"<r xmlns:q=\"a&#13;b&#9;c&#10;d\" xmlns=\"e&#13;f\"/>", "<r xmlns:q=\"a\rb\tc\nd\" xmlns=\"e\rf\"></r>"},
		{`<r xmlns:q="&lt;&amp;&gt;&apos;&quot;" xmlns="x&apos;&quot;y"/>`, `<r xmlns:q="<&#38;>'&quot;" xmlns="x'&quot;y"></r>`},
		{`<r xmlns:q="a'b'c" xmlns="p&quot;q"/>`, `<r xmlns:q="a'b'c" xmlns='p"q'></r>`},
	}
	for _, c := range cases {
		if got := saved(t, c[0]); got != c[1] {
			t.Errorf("saved(%s) = %s, want %s", c[0], got, c[1])
		}
	}
}

// A document whose declaration names no encoding has its characters beyond ASCII written as
// `&#xHH;`, in text and in attribute values alike.
func TestWithoutAnEncodingCharactersBeyondASCIIAreReferences(t *testing.T) {
	cases := [][2]string{
		{`<r a="é中">t é 😀</r>`, `<r a="&#xE9;&#x4E2D;">t &#xE9; &#x1F600;</r>`},
		{"<?xml version=\"1.0\" encoding=\"UTF-8\"?><r a=\"é中\">t é 😀</r>", "<r a=\"é中\">t é 😀</r>"},
	}
	for _, c := range cases {
		if got := saved(t, c[0]); got != c[1] {
			t.Errorf("saved(%s) = %s, want %s", c[0], got, c[1])
		}
	}
}

// What XML Namespaces forbids is refused with the position of the offending name, as the Rust
// port's reader refuses it: libxml2 reads some of it, and fails on the rest without a word.
func TestWhatXMLNamespacesForbidsIsRefused(t *testing.T) {
	for _, c := range [][2]string{
		{`<a xmlns:q="http://www.w3.org/XML/1998/namespace"/>`, "the 'xml' namespace URI is used for not 'xml' prefix at 1:4"},
		{`<a xmlns:p="urn:p" xmlns="http://www.w3.org/XML/1998/namespace"/>`, "the 'xml' namespace URI is used for not 'xml' prefix at 1:20"},
		{"<r>\n<a xmlns:q=\"http://www.w3.org/XML/1998/namespace\"/>", "the 'xml' namespace URI is used for not 'xml' prefix at 2:4"},
		{`<a xmlns:xml="urn:x"/>`, "'xml' namespace prefix mapped to wrong URI at 1:4"},
		{`<a xmlns:xml=""/>`, "'xml' namespace prefix mapped to wrong URI at 1:4"},
		{`<a xmlns:p="urn:p" xmlns="http://www.w3.org/2000/xmlns/"/>`, "the 'xmlns' URI is used at 1:20, but it must not be declared"},
		{`<a xmlns:q="urn:a" xmlns:q="urn:b"/>`, "namespace 'q' at 1:20 is already defined"},
		{`<a xmlns:p="urn:p" xmlns="urn:a" xmlns="urn:b"/>`, "the default namespace at 1:34 is already defined"},
		{`<a b="1" b="2"/>`, "attribute 'b' at 1:10 is already defined"},
		{`<a xmlns:p="urn:x" xmlns:q="urn:x" p:b="1" q:b="2"/>`, "attribute 'b' at 1:44 is already defined"},
		{`<xmlns:q/>`, "the 'xmlns' prefix is used at 1:2, but it must not be"},
		{`<a><q:b/></a>`, "an unknown namespace prefix 'q' at 1:5"},
		{`<a q:b="1"/>`, "an unknown namespace prefix 'q' at 1:4"},
	} {
		if _, err := parseXML(c[0], DefaultLimits()); err == nil || err.Error() != "XML parse error: "+c[1] {
			t.Errorf("parsing %s gives %v, want %q", c[0], err, "XML parse error: "+c[1])
		}
	}
	// A declaration with a prefix and no URI binds the prefix to no namespace, on the element
	// and below it: what is under the prefix reads, and the declaration is left out, as libxml2
	// leaves it out.
	for _, c := range [][2]string{
		{`<a xmlns:q=""><q:b>x</q:b></a>`, `<a><q:b>x</q:b></a>`},
		{`<a xmlns:q=""><b><q:b x="1"/></b></a>`, `<a><b><q:b x="1"></q:b></b></a>`},
	} {
		if got := saved(t, c[0]); got != c[1] {
			t.Errorf("saved(%s) = %s, want %s", c[0], got, c[1])
		}
	}
}

// An XML document is read in proportion to its size, with prefixed names and under many
// namespace declarations.
func TestXMLIsReadInProportionToItsSize(t *testing.T) {
	limits := DefaultLimits()
	// Each element has six prefixed names: its own and those of five attributes.
	workGrowsInProportion(t, "an XML document of prefixed elements", 200, func(n int) func() {
		document := `<r xmlns:p="urn:p">` +
			strings.Repeat(`<p:e p:a="1" p:b="2" p:c="3" p:d="4" p:f="5">t</p:e>`, n) + `</r>`
		return func() {
			if _, err := parseXMLDocument(document, limits); err != nil {
				t.Fatal(err)
			}
		}
	})
	workGrowsInProportion(t, "an XML document under many namespace declarations", 300, func(n int) func() {
		var declarations strings.Builder
		for i := range n {
			fmt.Fprintf(&declarations, ` xmlns:p%d="urn:%d"`, i, i)
		}
		document := "<r" + declarations.String() + ">" + strings.Repeat(`<p1:e/>`, n) + `</r>`
		return func() {
			if _, err := parseXMLDocument(document, limits); err != nil {
				t.Fatal(err)
			}
		}
	})
}
