package domcrawler_test

// The behaviours the port keeps on purpose where PHP answers otherwise. Each test names PHP's
// answer; `parity.toml` and the README's "Differences from PHP" list them.

import (
	"errors"
	"strings"
	"testing"

	domcrawler "github.com/bowerbird-si/laravel-go-dom-crawler"
)

// bodyOf is the HTML of a document, without the `<html><head></head><body>` frame the parser
// adds.
func bodyOf(t *testing.T, content string) string {
	t.Helper()
	crawler, err := domcrawler.NewFromHTML(content)
	if err != nil {
		t.Fatalf("NewFromHTML(%q): %v", content, err)
	}
	html, err := crawler.OuterHTML()
	if err != nil {
		t.Fatalf("OuterHTML() of %q: %v", content, err)
	}
	return strings.NewReplacer("<html><head></head><body>", "", "</body></html>", "").Replace(html)
}

// PHP's HTML5 parser (lexbor) drops everything that follows `<area>`, `<base>`, `<basefont>`,
// `<col>`, `<frame>`, `<input>`, `<link>` or `<param>` inside SVG or MathML, and everything that
// follows `<isindex>`: for the documents below it answers `<svg><base href="/x/"></svg>`,
// `<svg><col></svg>`, `<svg><input></svg>`, `<math><param></math>` and `<div><isindex></div>`.
// The WHATWG algorithm, which `golang.org/x/net/html` follows, keeps it.
func TestSVGAndMathMLKeepWhatFollowsTheTagsPHPsParserDrops(t *testing.T) {
	for content, want := range map[string]string{
		`<svg><base href="/x/"><circle/></svg>`: `<svg><base href="/x/"><circle></circle></svg>`,
		`<svg><col><rect/></svg>`:               `<svg><col><rect></rect></svg>`,
		`<svg><input><text>t</text></svg>`:      `<svg><input><text>t</text></svg>`,
		`<math><param><mn>2</mn></math>`:        `<math><param><mn>2</mn></math>`,
		`<div><isindex><b>x</b></div>`:          `<div><isindex><b>x</b></div>`,
	} {
		if got := bodyOf(t, content); got != want {
			t.Errorf("body of %s = %s, want %s", content, got, want)
		}
	}
}

// PHP's HTML5 parser (lexbor) rebuilds an element of its list of active formatting elements, with
// the text it held, inside a `<textarea>` that follows it: for the document below it answers
// `<div><b>x</b></div><textarea><b>x</b></textarea>`. The WHATWG algorithm keeps the text alone.
func TestTextareaKeepsItsTextWithoutTheFormattingElementPHPRebuilds(t *testing.T) {
	if got, want := bodyOf(t, "<div><b>x</div><textarea>x</textarea>"), "<div><b>x</b></div><textarea>x</textarea>"; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

// PHP's `loadXML()` fails without a word for malformed XML, and the crawler stays empty: for an
// unclosed element, a mismatched end tag, two roots, an undefined entity or a name that is not an
// XML name, `html()` throws "The current node list is empty.". The port answers [ErrXmlParse].
func TestMalformedXMLIsAnErrorWherePHPLeavesAnEmptyCrawler(t *testing.T) {
	for _, xml := range []string{
		"<root><a>1</a>",
		"<root><a>1</b></root>",
		"<root/><root2/>",
		"<root><a>&foo;</a></root>",
		"<root><1a>1</1a></root>",
	} {
		_, err := domcrawler.NewFromXML(xml)
		requireKind(t, err, domcrawler.KindXmlParse)
	}
}

// PHP reads a DTD and expands the entities it declares: for the second document below its text
// is `x`. The port answers [ErrXmlParse] for every DTD (see also `security_test.go`).
func TestDTDIsAnErrorWhetherOrNotItDeclaresEntities(t *testing.T) {
	for _, xml := range []string{
		"<!DOCTYPE root><root><a>1</a></root>",
		"<!DOCTYPE root [<!ENTITY e \"x\">]><root><a>&e;</a></root>",
	} {
		_, err := domcrawler.NewFromXML(xml)
		requireKind(t, err, domcrawler.KindXmlParse)
	}
}

// libxml2 reads an element, or an attribute, whose prefix the document never declares by its
// name, `p:foo`, without a namespace. The port answers [ErrXmlParse].
func TestUndeclaredNamespacePrefixIsAnError(t *testing.T) {
	for _, xml := range []string{"<root><p:foo>1</p:foo></root>", "<root><a p:x=\"1\">1</a></root>"} {
		_, err := domcrawler.NewFromXML(xml)
		requireKind(t, err, domcrawler.KindXmlParse)
	}
}

// PHP stops with a fatal `Error` (`Call to undefined method DOMText::getAttribute()`) when
// `Crawler::extract()` asks an attribute of a node that is not an element. The port gives an
// empty string.
func TestExtractGivesAnEmptyStringForAnAttributeOfATextNode(t *testing.T) {
	crawler, err := domcrawler.NewFromHTML("<p>t</p>")
	if err != nil {
		t.Fatal(err)
	}
	texts, err := crawler.FilterXPath("//p/text()")
	if err != nil {
		t.Fatal(err)
	}
	got := texts.Extract([]string{"lang", "_text"})
	if len(got) != 1 || got[0][0] != "" || got[0][1] != "t" {
		t.Errorf("Extract = %q, want [[\"\" \"t\"]]", got)
	}
}

// textInShiftJIS is the text of the `p` of a document read as Shift_JIS, as it stands.
func textInShiftJIS(t *testing.T, document string) string {
	t.Helper()
	crawler, err := domcrawler.New()
	if err != nil {
		t.Fatal(err)
	}
	if err := crawler.AddHTMLBytes([]byte(document), "shift_jis"); err != nil {
		t.Fatalf("AddHTMLBytes: %v", err)
	}
	paragraph, err := crawler.Filter("p")
	if err != nil {
		t.Fatal(err)
	}
	text, err := paragraph.Text(false)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// PHP's HTML parser (lexbor) has no character for the second half of Shift_JIS, the pairs whose
// lead byte is `E1` to `FB`: for `<p>` followed by `FA 40` and `<p>` it answers U+FFFD and `@`,
// and for `E2 82 AC` it answers U+FFFD and `ぎ`. The Encoding Standard reads `ⅰ`, and `竄`
// followed by `ｬ`.
func TestShiftJISIsReadWithTheCharactersOfTheEncodingStandard(t *testing.T) {
	if got, want := textInShiftJIS(t, "<p>\xFA\x40</p>"), "\u2170"; got != want {
		t.Errorf("text of FA 40 = %q, want %q", got, want)
	}
	if got, want := textInShiftJIS(t, "<p>\xE2\x82\xAC</p>"), "\u7AC4\uFF6C"; got != want {
		t.Errorf("text of E2 82 AC = %q, want %q", got, want)
	}
}

// The `replacement` encoding, which the labels `hz-gb-2312`, `iso-2022-cn` and `csiso2022kr`
// name, reads a whole input as one U+FFFD in the Encoding Standard: the port answers that
// character. PHP's parser reads nothing: for the document below it answers an empty text.
func TestReplacementEncodingIsOneReplacementCharacter(t *testing.T) {
	crawler, err := domcrawler.New()
	if err != nil {
		t.Fatal(err)
	}
	if err := crawler.AddContent(`<meta charset="hz-gb-2312"><p>x</p>`, ""); err != nil {
		t.Fatalf("AddContent: %v", err)
	}
	paragraph, err := crawler.Filter("p")
	if err != nil {
		t.Fatal(err)
	}
	if paragraph.Count() != 0 {
		t.Errorf("Count = %d, want 0", paragraph.Count())
	}
	if text, err := crawler.Text(false); err != nil || text != "\uFFFD" {
		t.Errorf("Text = %q, %v; want %q", text, err, "\uFFFD")
	}
}

// PHP reads XML declared `encoding="UTF-7"` through libxml2: for the document below it answers
// `é`. The Encoding Standard has no UTF-7, so the port answers [ErrXmlParse].
func TestXMLInAnEncodingTheStandardDoesNotKnowIsAnError(t *testing.T) {
	crawler, err := domcrawler.New()
	if err != nil {
		t.Fatal(err)
	}
	err = crawler.AddContent(`<?xml version="1.0" encoding="UTF-7"?><r><p>+AOk-</p></r>`, "")
	requireKind(t, err, domcrawler.KindXmlParse)
	var portErr *domcrawler.Error
	if !errors.As(err, &portErr) || portErr.Message != "XML parse error: Unsupported encoding 'UTF-7'." {
		t.Errorf("err = %v, want the error for the unsupported encoding 'UTF-7'", err)
	}
}
