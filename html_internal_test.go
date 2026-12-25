package domcrawler

// How an HTML5 tree becomes the tree PHP's `DOMDocument` holds, as Symfony's
// `copyFromHtml5ToDom()` copies it with `createElement()` and `setAttribute()`.

import (
	"reflect"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
)

// unbounded is a bound on the tokens no document reaches.
const unbounded = 1 << 30

// copied is what [copyHTMLElement] makes of an element with these attributes, as `golang.org/x/net/html`
// hands them over: in SVG and MathML the parser splits `xlink:href` and the like into a namespace
// and a local name.
func copied(attributes ...html.Attribute) (attrs []Attr, declarations []NsDecl) {
	element := copyHTMLElement(newDocument(true, DefaultLimits()),
		&html.Node{Type: html.ElementNode, Data: "e", Attr: attributes})
	return element.Attrs, element.NsDecls
}

// plain is an attribute without a namespace and without a prefix, whatever its name looks like.
func plain(name, value string) []Attr {
	return []Attr{{Name: name, LocalName: name, Value: value}}
}

// `DOMElement::setAttribute()`, with which the crawler copies the tree, splits a name that starts
// with `xml:` at the colon and binds the prefix to the XML namespace, the one `DOMDocument` has
// bound on its own. The prefix is case-sensitive; any other prefix stays in the name of an
// attribute without a namespace.
func TestXMLPrefixMakesAnAttributeOfTheXMLNamespace(t *testing.T) {
	for _, c := range []struct{ name, value string }{
		{"xml:lang", "en"}, {"xml:x.y", "3"}, {"xml:", ""},
	} {
		want := []Attr{{Name: c.name, LocalName: c.name[len("xml:"):], Prefix: "xml", NamespaceURI: xmlNamespaceURI, Value: c.value}}
		if attrs, declarations := copied(html.Attribute{Key: c.name, Val: c.value}); !reflect.DeepEqual(attrs, want) || declarations != nil {
			t.Errorf("copying %q = %v, %v; want %v and no declaration", c.name, attrs, declarations, want)
		}
	}
	for _, c := range []struct{ name, value string }{
		{"XML:lang", "up"}, {"x:xml:lang", "yes"}, {"data-xml:lang", "d"}, {"foo:bar", "1"}, {"lang", "fr"},
	} {
		if attrs, declarations := copied(html.Attribute{Key: c.name, Val: c.value}); !reflect.DeepEqual(attrs, plain(c.name, c.value)) || declarations != nil {
			t.Errorf("copying %q = %v, %v; want it plain", c.name, attrs, declarations)
		}
	}
	// In SVG and MathML, the parser splits `xlink:href`; PHP's parser keeps the name.
	for _, attribute := range []html.Attribute{
		{Namespace: "xlink", Key: "href", Val: "#a"},
		{Namespace: "xmlns", Key: "xlink", Val: "http://www.w3.org/1999/xlink"},
	} {
		if attrs, declarations := copied(attribute); !reflect.DeepEqual(attrs, plain(attribute.Namespace+":"+attribute.Key, attribute.Val)) || declarations != nil {
			t.Errorf("copying %s:%s = %v, %v; want it plain", attribute.Namespace, attribute.Key, attrs, declarations)
		}
	}
}

// A default `xmlns` attribute, in HTML as in SVG, is a namespace declaration and not an attribute.
func TestDefaultXmlnsDeclaresANamespace(t *testing.T) {
	if attrs, declarations := copied(html.Attribute{Key: "xmlns", Val: "urn:d"}); attrs != nil || !reflect.DeepEqual(declarations, []NsDecl{{URI: "urn:d"}}) {
		t.Errorf("copying xmlns = %v, %v; want no attribute and the declaration of urn:d", attrs, declarations)
	}
}

// htmlSaved is the document element as PHP's `DOMDocument::saveHTML()` writes it.
func htmlSaved(t *testing.T, source string) string {
	t.Helper()
	doc, err := parseHTMLString(source, DefaultLimits())
	if err != nil {
		t.Fatalf("the HTML %s parses: %v", source, err)
	}
	return doc.DocumentElement.OuterHTML()
}

// `golang.org/x/net/html` sorts the attributes of a formatting element, to compare formatting
// elements. The port undoes that: the attributes are written back in the order they have in the
// document, as PHP writes them, on an element copied from a tag as on one the parser rebuilds.
// The answers are PHP 8.5's.
func TestFormattingElementsKeepTheirAttributeOrder(t *testing.T) {
	for _, c := range [][2]string{
		{`<a href="/x" class="c" id="i" xml:lang="en">t</a>`, `<a href="/x" class="c" id="i" xml:lang="en">t</a>`},
		{`<p><b title="t" xml:lang="en" xlink:href="a<b">x</b></p>`, `<p><b title="t" xml:lang="en" xlink:href="a&lt;b">x</b></p>`},
		{`<font id="f" size="3" color="red">t</font>`, `<font id="f" size="3" color="red">t</font>`},
		{"<em class=\"a<b\" data-x=\"&amp;\">t</em>", `<em class="a&lt;b" data-x="&amp;">t</em>`},
		{"<b a=`x y=\"&notx;\">t</b>", "<b a=\"`x\" y=\"&amp;notx;\">t</b>"},
		{`<i xml:base="&#x41;" value="on" foo:bar>x</i>`, `<i xml:base="A" value="on" foo:bar="">x</i>`},
		// A repeated attribute is left out, the first one kept.
		{`<b A="1" a="2">x</b>`, `<b a="1">x</b>`},
		{`<b a="1" c="2" zz3="q">x</b>`, `<b a="1" c="2" zz3="q">x</b>`},
		// A formatting element the parser rebuilds, or moves, keeps the order too.
		{`<b title="t" class="c"><p>x</p>y`, `<b title="t" class="c"><p>x</p>y</b>`},
		{`<table><b id="i" class="c">x</b></table>`, `<b id="i" class="c">x</b><table></table>`},
		{`<p><b a="1" c="2"><div>x</b>y</div></b></p>`, `<p><b a="1" c="2"></b></p><div><b a="1" c="2">x</b>y</div><p></p>`},
		{`<dl><b a="1" c="2"><dt>x</b></dl>`, `<dl><b a="1" c="2"></b><dt><b a="1" c="2">x</b></dt></dl>`},
		{`<b a="1" c="2"/>x`, `<b a="1" c="2">x</b>`},
		// In SVG and MathML: a `font` that breaks out is an HTML element; one that stays, and an
		// `a`, keeps the name the parser adjusts it to.
		{`<svg><font viewbox="1" id="f" color="red">x</font></svg>`, `<svg></svg><font viewbox="1" id="f" color="red">x</font>`},
		{`<svg><font color="red" id="f" size="3">x</font></svg>`, `<svg></svg><font color="red" id="f" size="3">x</font>`},
		{`<svg><font viewbox="1" id="f">x</font></svg>`, `<svg><font viewBox="1" id="f">x</font></svg>`},
		{`<svg><a viewbox="1" class="c" xlink:href="#x">t</a></svg>`, `<svg><a viewBox="1" class="c" xlink:href="#x">t</a></svg>`},
		{`<svg><![CDATA[ > <b a="1" c="2"> ]]></svg>`, `<svg> &gt; &lt;b a="1" c="2"&gt; </svg>`},
		{`<math><b a="1" c="2">x</b></math>`, `<math></math><b a="1" c="2">x</b>`},
	} {
		if got, want := htmlSaved(t, c[0]), `<html><head></head><body>`+c[1]+`</body></html>`; got != want {
			t.Errorf("%s\n is saved as %s\n want          %s", c[0], got, want)
		}
	}
	for _, c := range [][2]string{
		{`<script>var s = '<b a="1" c="2">';</script><b a="1" c="2">x</b>`, `<html><head><script>var s = '<b a="1" c="2">';</script></head><body><b a="1" c="2">x</b></body></html>`},
		{`<template><b a="1" c="2">x</b></template>`, `<html><head><template><b a="1" c="2">x</b></template></head><body></body></html>`},
		// With scripting disabled the content of `<noscript>` is markup.
		{`<noscript><b a="1" c="2">x</b></noscript>`, `<html><head><noscript></noscript></head><body><b a="1" c="2">x</b></body></html>`},
	} {
		if got := htmlSaved(t, c[0]); got != c[1] {
			t.Errorf("%s\n is saved as %s\n want          %s", c[0], got, c[1])
		}
	}
}

// Only a formatting element with two attributes or more is ranked, by its tag and nothing else.
func TestThePassRanksAFormattingElementByItsTag(t *testing.T) {
	source := `<p class="a b"><A HREF="/x" class="c">t</a><i>x</i></p>`
	want := `<p class="a b"><a zzzzzz0href="/x" zzzzzz1class="c">t</a><i>x</i></p>`
	if scan := scanHTML(source, true, unbounded); scan.source != want || !scan.ranked {
		t.Errorf("the pass over %s gives %s, %v; want %s, true", source, scan.source, scan.ranked, want)
	}
	if scan := scanHTML(`<p class="a b">t</p>`, true, unbounded); scan.source != `<p class="a b">t</p>` || scan.ranked {
		t.Errorf("the pass over what has no formatting element gives %s, %v", scan.source, scan.ranked)
	}
	// Behind a rewritten tag every other token is written once and as it stands in the document;
	// the attributes of a ranked one are written as the tokenizer reads their names.
	source = `<p><b A="1" B="2">x</b><article XML:lang="en" C="3"><i D="4" E="5">y</i> &amp; <u>F="6"</u>`
	want = `<p><b zzzzzz0a="1" zzzzzz1b="2">x</b><article XML:lang="en" C="3"><i zzzzzz0d="4" zzzzzz1e="5">y</i> &amp; <u>F="6"</u>`
	if scan := scanHTML(source, true, unbounded); scan.source != want {
		t.Errorf("the pass over %s gives %s; want %s", source, scan.source, want)
	}
}

// The marker the pass writes is a run of one letter the document holds in neither case, the
// first of a few; a document that holds all of them gets none.
func TestTheMarkerIsARunTheDocumentHoldsNowhere(t *testing.T) {
	for _, c := range []struct {
		text  string
		found bool
	}{
		{"", false}, {"zzzzz", false}, {"zzzzzz", true}, {"zzZzZz", true}, {"ZZZZZZ", true},
		{"ab zzzzz zz", false}, {"azzzzzzb", true}, {"z z z z z z", false}, {"zzzz-zzzz", false},
		{strings.Repeat("az", 100), false}, {"\x00zzzzzz\xff", true}, {strings.Repeat("aZ", 100) + "zzzzz", true},
	} {
		if got := runOf(c.text, 'z', 6); got != c.found {
			t.Errorf("runOf(%q, 'z', 6) = %v", c.text, got)
		}
	}
	for _, c := range [][2]string{
		{`<p>t</p>`, "zzzzzz"},
		{`<p>zzzzzz</p>`, "qqqqqq"},
		{`<p ZZzzZZ QQQQQQ>x`, "xxxxxx"},
		{`<p zzzzzz qqqqqq xxxxxx JjjjjJ vvvvvv>`, ""},
	} {
		if got := markerPrefix(c[0]); got != c[1] {
			t.Errorf("the marker for %s is %q; want %q", c[0], got, c[1])
		}
	}
	// With no marker nothing is written: the pass gives the document as it stands.
	source := `<table><caption>c<th id="t">x</th></table><b zzzzzz qqqqqq xxxxxx jjjjjj vvvvvv c="1" a="2">t</b>`
	scan := scanHTML(source, true, unbounded)
	if scan.marker != "" || scan.ranked || scan.cells || scan.source != source {
		t.Errorf("without a marker the pass gives %q, marker %q, ranked %v, cells %v", scan.source, scan.marker, scan.ranked, scan.cells)
	}
}

// Nothing the document says is taken for what the pass wrote: a name shaped as a rank, a `td`
// that holds the name the pass gives a `th` it wrote, and text that holds a rank's shape stay as
// they are, and the formatting element keeps the order of its attributes. The answers are PHP
// 8.5's.
func TestWhatTheDocumentSaysIsNotWhatThePassWrote(t *testing.T) {
	for _, c := range [][2]string{
		{`<div zz0a="1">x</div>`, `<html><head></head><body><div zz0a="1">x</div></body></html>`},
		{`<div zz0a="1" zz1b="2">x</div>`, `<html><head></head><body><div zz0a="1" zz1b="2">x</div></body></html>`},
		{`<b zz0x="1">x</b>`, `<html><head></head><body><b zz0x="1">x</b></body></html>`},
		{`<table><tr><td zz-th="">x</td></tr></table>`, `<html><head></head><body><table><tbody><tr><td zz-th="">x</td></tr></tbody></table></body></html>`},
		{`<table><tr><td zz-th="" class="k">x</td></tr></table>`, `<html><head></head><body><table><tbody><tr><td zz-th="" class="k">x</td></tr></tbody></table></body></html>`},
		{`<svg><a zz0q="1">x</a></svg>`, `<html><head></head><body><svg><a zz0q="1">x</a></svg></body></html>`},
		{`<p><b c="1" a="2">zz1a</b></p>`, `<html><head></head><body><p><b c="1" a="2">zz1a</b></p></body></html>`},
		{`<p><b c="1" a="2">Zz1a</b></p>`, `<html><head></head><body><p><b c="1" a="2">Zz1a</b></p></body></html>`},
		// A document that holds the first marker, in a name or in text, gets the next.
		{`<b zzzzzz0x="1" y="2">t</b>`, `<html><head></head><body><b zzzzzz0x="1" y="2">t</b></body></html>`},
		{`<b c="1" a="2">zzzzzz</b>`, `<html><head></head><body><b c="1" a="2">zzzzzz</b></body></html>`},
		{`<p><b c="1" a="2">qQqQqQ</b></p>`, `<html><head></head><body><p><b c="1" a="2">qQqQqQ</b></p></body></html>`},
		{`<table><caption>zzzzzz<th id="t">x</th></table>`, `<html><head></head><body><table><caption>zzzzzz</caption><tbody><tr><th id="t">x</th></tr></tbody></table></body></html>`},
		{`<table><caption>c<th zz-th="" id="t">x</th></table>`, `<html><head></head><body><table><caption>c</caption><tbody><tr><th zz-th="" id="t">x</th></tr></tbody></table></body></html>`},
		{`<table><tr><td zzzzzz-th="">x</td></tr></table>`, `<html><head></head><body><table><tbody><tr><td zzzzzz-th="">x</td></tr></tbody></table></body></html>`},
		{`<table><tr><td qqqqqq-th="">x</td></tr></table><b zzzzzz c="1" a="2">t</b>`, `<html><head></head><body><table><tbody><tr><td qqqqqq-th="">x</td></tr></tbody></table><b zzzzzz="" c="1" a="2">t</b></body></html>`},
	} {
		if got := htmlSaved(t, c[0]); got != c[1] {
			t.Errorf("%s\n is saved as %s\n want          %s", c[0], got, c[1])
		}
	}
}

// The algorithm has the parser ignore a newline only when it is the next token after `pre` and
// `listing`: after a tag the body ignores, the newline stays. The answers are PHP 8.5's.
func TestPreKeepsANewlineThatIsNotRightBehindTheTag(t *testing.T) {
	for _, c := range [][2]string{
		{"<pre id=\"x\"><caption>\n</caption></pre>", `<html><head></head><body><pre id="x">` + "\n" + `</pre></body></html>`},
		{"<listing title=\"t\"><caption style=\"color:red\">\n</caption><ul class=\"c\"><li>x</li></ul>", `<html><head></head><body><listing title="t">` + "\n" + `<ul class="c"><li>x</li></ul></listing></body></html>`},
		{"<pre xml:lang=\"en\"><tr>\n</tr><mi>x</mi></pre>", `<html><head></head><body><pre xml:lang="en">` + "\n" + `<mi>x</mi></pre></body></html>`},
		{"<pre><td>\n<b>y</b></td>z", `<html><head></head><body><pre>` + "\n" + `<b>y</b>z</pre></body></html>`},
		{"<pre><caption>\nx</caption>", `<html><head></head><body><pre>` + "\n" + `x</pre></body></html>`},
		// Right behind the tag the newline is ignored, and in a table the text is the table's.
		{"<pre>\nx</pre>", `<html><head></head><body><pre>x</pre></body></html>`},
		{"<pre>\r\nx</pre>", `<html><head></head><body><pre>x</pre></body></html>`},
		{"<p><pre class=\"c\">\n</pre>", `<html><head></head><body><p></p><pre class="c"></pre></body></html>`},
		{"<table><pre id=\"p\"><caption>\n</caption></pre></table>", `<html><head></head><body><pre id="p"></pre><table><caption>` + "\n" + `</caption></table></body></html>`},
	} {
		if got := htmlSaved(t, c[0]); got != c[1] {
			t.Errorf("%s\n is saved as %s\n want          %s", c[0], got, c[1])
		}
	}
}

// A `th` in a `caption` closes the caption and opens a row, as `td` does. The answers are PHP
// 8.5's.
func TestAThInACaptionClosesIt(t *testing.T) {
	for _, c := range [][2]string{
		{`<table><caption>c<th id="t">x</th></table>`, `<html><head></head><body><table><caption>c</caption><tbody><tr><th id="t">x</th></tr></tbody></table></body></html>`},
		{`<table><caption><base href="/h"><th xml:lang="en">a<b</th><tr><td>y</td></table>`, `<html><head></head><body><table><caption><base href="/h"></caption><tbody><tr><th xml:lang="en">a</th></tr><tr><td>y</td></tr></tbody></table></body></html>`},
		{`<table><caption><tbody><th>t</th></caption></table>`, `<html><head></head><body><table><caption></caption><tbody><tr><th>t</th></tr></tbody></table></body></html>`},
		// In a `select` both are ignored.
		{`<select><caption><th>t</th></select>`, `<html><head></head><body><select>t</select></body></html>`},
	} {
		if got := htmlSaved(t, c[0]); got != c[1] {
			t.Errorf("%s\n is saved as %s\n want          %s", c[0], got, c[1])
		}
	}
}

// The whitespace at the start of a text that ends a `noscript` in head belongs to the noscript,
// and the rest opens the body. The answers are PHP 8.5's.
func TestANoscriptInHeadKeepsItsWhitespace(t *testing.T) {
	for _, c := range [][2]string{
		{`<noscript> spaced   text </noscript><math xml:base="2"><code for="1" disabled="image"></code></math>`, `<html><head><noscript> </noscript></head><body>spaced   text <math xml:base="2"></math><code for="1" disabled></code></body></html>`},
		{`<head><noscript> x</noscript></head><body>b</body>`, `<html><head><noscript> </noscript></head><body>xb</body></html>`},
		{`<noscript>  </noscript>x`, `<html><head><noscript>  </noscript></head><body>x</body></html>`},
		// In the body the text is the noscript's as it is.
		{`<body><noscript> x</noscript></body>`, `<html><head></head><body><noscript> x</noscript></body></html>`},
	} {
		if got := htmlSaved(t, c[0]); got != c[1] {
			t.Errorf("%s\n is saved as %s\n want          %s", c[0], got, c[1])
		}
	}
}

// An `svg` the parser ignores in a `select` does not turn what follows into SVG, where the name
// of an `a` is adjusted: the `a` is an HTML element, with its attributes in their order.
func TestAnIgnoredSvgDoesNotMakeWhatFollowsForeign(t *testing.T) {
	saved := htmlSaved(t, `<select><svg class="off">0</select><a viewBox=a  b http-equiv="id1">Go</a>`)
	if want := `<a viewbox="a" b="" http-equiv="id1">Go</a>`; !strings.Contains(saved, want) {
		t.Errorf("saved as %s\n want %s in it", saved, want)
	}
}

// A comment keeps what it says as it is written, where `golang.org/x/net/html` reads the
// character references in it; text and attribute values are read, as PHP reads them. The answers
// are PHP 8.5's.
func TestACommentKeepsWhatItSays(t *testing.T) {
	for _, c := range [][2]string{
		{`<p><!--&quot;</p><b a="1">&lt;b&gt;</b>`, `<html><head></head><body><p><!--&quot;</p><b a="1">&lt;b&gt;</b>--></p></body></html>`},
		{`<template><!--&amp;--></template>`, `<html><head><template><!--&amp;--></template></head><body></body></html>`},
		{`<table><!--&amp;--><tr><td>x`, `<html><head></head><body><table><!--&amp;--><tbody><tr><td>x</td></tr></tbody></table></body></html>`},
		{`<svg><!--&amp;--><![CDATA[ &amp; ]]></svg><p>&amp;</p>`, `<html><head></head><body><svg><!--&amp;--> &amp;amp; </svg><p>&amp;</p></body></html>`},
		{`<p>a</p><!-- one --><!-- two &amp; --><!-- one --><!-- &amp; two -->`, `<html><head></head><body><p>a</p><!-- one --><!-- two &amp; --><!-- one --><!-- &amp; two --></body></html>`},
		{"<p title=\"a&amp;b\">&nbsp;&#65;</p>", "<html><head></head><body><p title=\"a&amp;b\">\u00a0A</p></body></html>"},
	} {
		if got := htmlSaved(t, c[0]); got != c[1] {
			t.Errorf("%s\n is saved as %s\n want          %s", c[0], got, c[1])
		}
	}
}

// A start tag the parser reads as characters is not ranked: where the ranking took it for markup,
// the tree is the one the parser gives without ranks, with no rank left in it.
func TestATagTheParserReadsAsTextIsNotRanked(t *testing.T) {
	// After the `meta` broke out of the `desc`, a CDATA section is still read as such: its `b`
	// is text, and the tags alone do not tell.
	const source = `<svg><desc><meta><![CDATA[ > <b a="1" c="2">]]></desc></svg>`
	ranked, scan, err := parseHTMLTree(source, true, unbounded)
	if err != nil || !scan.ranked {
		t.Fatalf("the ranked tree: %v, ranked %v", err, scan.ranked)
	}
	if !markerLeak(ranked, scan.marker) {
		t.Fatalf("the ranked tree does not show that the tag is text:\n %s", renderText(ranked))
	}
	doc, err := parseHTMLString(source, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if got := doc.DocumentElement.OuterHTML(); !strings.Contains(got, `&gt; &lt;b a="1" c="2"&gt;`) || strings.Contains(got, scan.marker) {
		t.Errorf("saved as %s\n want the section as text, and no rank", got)
	}
}

// workGrowsInProportion times what make(n) gives back, for n and for 4n, five times each, and
// fails when the larger takes more than ten times the smaller: work that grows with the square
// would take sixteen. The sizes are kept small enough for both to lie in a machine's inner
// cache, where time follows work and not what the cache holds: beyond it a linear loop reads
// slower per element, which a test with large sizes mistakes for growth. A slow machine or a
// loaded CI run makes both slower alike. The best run of each is taken, with garbage collection
// off while timing, as that would not grow with n alike.
func workGrowsInProportion(t *testing.T, name string, n int, make func(n int) func()) {
	t.Helper()
	percent := debug.SetGCPercent(-1)
	defer debug.SetGCPercent(percent)
	small, large := make(n), make(4*n)
	bestSmall, bestLarge := time.Hour, time.Hour
	for range 5 {
		start := time.Now()
		small()
		bestSmall = min(bestSmall, time.Since(start))
		start = time.Now()
		large()
		bestLarge = min(bestLarge, time.Since(start))
	}
	t.Logf("%s: %d take %v, %d take %v", name, n, bestSmall, 4*n, bestLarge)
	if bestLarge > 10*bestSmall {
		t.Errorf("%s: more than ten times as much", name)
	}
}

// The work of matching the tags the pass left alone grows with the tree, and with the attributes
// of a tag, not with their product.
func TestSuspectsAreMatchedInProportionToTheTree(t *testing.T) {
	// n elements that match no tag stand below 2n tags the pass left alone.
	workGrowsInProportion(t, "elements that match no tag", 300, func(n int) func() {
		scan := &htmlScan{suspects: make([][]html.Attribute, 2*n)}
		for index := range scan.suspects {
			scan.suspects[index] = []html.Attribute{{Key: "b", Val: "1"}, {Key: "c", Val: "2"}}
		}
		root := &html.Node{Type: html.ElementNode, Data: "body"}
		for range n {
			root.AppendChild(&html.Node{Type: html.ElementNode, Data: "a", Attr: []html.Attribute{{Key: "d", Val: "1"}, {Key: "e", Val: "2"}}})
		}
		return func() { scan.restoreSuspects(root) }
	})
	// An element with n attributes takes the one tag, which has them in the other order.
	workGrowsInProportion(t, "a tag with many attributes", 1500, func(n int) func() {
		written := make([]html.Attribute, n)
		for index := range written {
			written[index] = html.Attribute{Key: "a" + strconv.Itoa(index), Val: "v" + strconv.Itoa(index)}
		}
		attr := make([]html.Attribute, n)
		for index := range attr {
			attr[n-1-index] = written[index]
		}
		scan := &htmlScan{suspects: [][]html.Attribute{written}}
		root := &html.Node{Type: html.ElementNode, Data: "a", Attr: attr}
		return func() { scan.restoreSuspects(root) }
	})
}

// renderText is the text of the tree's text nodes, one per line.
func renderText(root *html.Node) string {
	var out strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode {
			out.WriteString(node.Data)
			out.WriteByte('\n')
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return out.String()
}
