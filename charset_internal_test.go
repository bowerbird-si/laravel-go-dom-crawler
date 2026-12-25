package domcrawler

// The charset rules, as PHP 8.5's `Crawler::addContent()`, `DOMDocument::loadHTML()` and
// `DOMDocument::loadXML()` follow them.

import (
	"strings"
	"testing"
	"unicode/utf16"

	"golang.org/x/text/encoding/japanese"
)

// cps is a text as its code points.
func cps(text string) []rune { return []rune(text) }

// inShiftJIS is text encoded in Shift_JIS.
func inShiftJIS(t *testing.T, text string) []byte {
	t.Helper()
	bytes, err := japanese.ShiftJIS.NewEncoder().Bytes([]byte(text))
	if err != nil {
		t.Fatalf("Shift_JIS: %v", err)
	}
	return bytes
}

// inISO2022JP is text encoded in ISO-2022-JP.
func inISO2022JP(t *testing.T, text string) []byte {
	t.Helper()
	bytes, err := japanese.ISO2022JP.NewEncoder().Bytes([]byte(text))
	if err != nil {
		t.Fatalf("ISO-2022-JP: %v", err)
	}
	return bytes
}

// utf16LE is text in UTF-16LE behind its byte order mark.
func utf16LE(text string) []byte {
	bytes := []byte{0xFF, 0xFE}
	for _, unit := range utf16.Encode([]rune(text)) {
		bytes = append(bytes, byte(unit), byte(unit>>8))
	}
	return bytes
}

// `Crawler::addContent()` keeps the label of a `<meta charset>` only when writing ASCII through
// its encoding leaves the ASCII as it is: never for UTF-16, nor for UTF-32, UTF-7 and the like,
// whose label it replaces by the charset that wins.
func TestAddContentKeepsAMetaLabelAsPHPDoes(t *testing.T) {
	charset, content := contentCharset([]byte("<p>x</p>"))
	if charset != "UTF-8" || string(content) != "<p>x</p>" {
		t.Errorf("contentCharset(<p>x</p>) = %q, %q", charset, content)
	}
	charset, content = contentCharset([]byte("<p>\xe9</p>"))
	if charset != "ISO-8859-1" || string(content) != "<p>\xe9</p>" {
		t.Errorf("contentCharset(<p>\\xe9</p>) = %q, %q", charset, content)
	}
	for _, label := range []string{"windows-1251", "SHIFT_JIS", "x-user-defined", "cp437", "bogus"} {
		bytes := []byte(`<meta charset="` + label + `"><p>x</p>`)
		charset, content := contentCharset(bytes)
		if charset != label || string(content) != string(bytes) {
			t.Errorf("label %q: charset = %q, content = %q", label, charset, content)
		}
	}
	// latin1Text is `<p>é</p>` in ISO-8859-1 and utf8Text the same in UTF-8.
	const latin1Text, utf8Text = "<p>\xe9</p>", "<p>\xc3\xa9</p>"
	for _, label := range []string{"UTF-16", "utf-16le", "UTF-16BE", "UCS-2", "unicodefeff", "utf-32", "UTF-7", "cp037"} {
		bytes := []byte(`<meta charset="` + label + `">` + latin1Text)
		charset, content := contentCharset(bytes)
		if charset != "ISO-8859-1" || string(content) != `<meta charset="ISO-8859-1">`+latin1Text {
			t.Errorf("label %q: charset = %q, content = %q", label, charset, content)
		}
		bytes = []byte(`<meta charset="` + label + `">` + utf8Text)
		charset, content = contentCharset(bytes)
		if charset != "UTF-8" || string(content) != `<meta charset="UTF-8">`+utf8Text {
			t.Errorf("label %q with UTF-8 bytes: charset = %q, content = %q", label, charset, content)
		}
	}
	// The first `<meta` that has a `charset`, wherever it stands, with whatever blanks and quotes
	// around the label, is the one that counts.
	charset, content = contentCharset([]byte(`<META CONTENT="x"></meta>` + utf8Text + `<meta http-equiv='Content-Type' content='text/html; charset = UTF-16'>`))
	want := `<META CONTENT="x"></meta>` + utf8Text + `<meta http-equiv='Content-Type' content='text/html; charset = UTF-8'>`
	if charset != "UTF-8" || string(content) != want {
		t.Errorf("charset = %q, content = %q", charset, content)
	}
}

// A charset the parser knows decodes the bytes as they are, byte order mark included, and any
// other makes it sniff: a byte order mark, then the first `<meta charset>` among the first 1024
// bytes that is not in a comment, then UTF-8.
func TestHTMLBytesFollowTheCharsetOrAreSniffed(t *testing.T) {
	decoded := func(bytes []byte, charset, want string) {
		t.Helper()
		if got := decodeHTML(bytes, charset); got != want {
			t.Errorf("decodeHTML(%q, %q) = %q, want %q", bytes, charset, got, want)
		}
	}
	decoded([]byte("<p>\xe9</p>"), "windows-1251", "<p>й</p>")
	decoded([]byte("<p>\xe9</p>"), " ISO-8859-1 ", "<p>é</p>")
	utf16 := []byte("\xff\xfe<\x00p\x00>\x00x\x00<\x00/\x00p\x00>\x00")
	if got := decodeHTML(utf16, "ISO-8859-1"); !strings.HasPrefix(got, "ÿþ<\x00p") {
		t.Errorf("decodeHTML(utf16, ISO-8859-1) = %q", got)
	}
	decoded(utf16, "utf-16le", "\uFEFF<p>x</p>")
	if got := cps(decodeHTML(utf16, "utf-16be")); len(got) < 3 || got[0] != 0xFFFE || got[1] != 0x3C00 || got[2] != 0x7000 {
		t.Errorf("decodeHTML(utf16, utf-16be) starts with %U", got)
	}
	decoded(utf16, "bogus", "<p>x</p>")
	decoded([]byte("\xfe\xff\x00<\x00>\x00x"), "", "<>x")
	decoded([]byte("\xef\xbb\xbf<p>x</p>"), "bogus", "<p>x</p>")
	decoded([]byte("\xef\xbb\xbf<p>x</p>"), "UTF-8", "\uFEFF<p>x</p>")
	decoded([]byte("\xef\xbb\xbfp"), " UTF-8 ", "\uFEFFp")
	const sjisText = "<meta charset='shift_jis'><p>日本語 ①</p>"
	decoded(inShiftJIS(t, sjisText), "bogus", sjisText)
	decoded([]byte("<!-- <meta charset='windows-1251'> --><p>\xe9</p>"), "bogus",
		"<!-- <meta charset='windows-1251'> --><p>\uFFFD</p>")

	// A `<meta charset>` that lies beyond the first 1024 bytes is not found.
	far := "<meta" + strings.Repeat(" ", 1030) + " charset='windows-1251'><p>"
	decoded([]byte(far+"é</p>"), "bogus", far+"é</p>")
	decoded(append([]byte(far), '\xe9', '<', '/', 'p', '>'), "bogus", far+"\uFFFD</p>")
}

// `DOMDocument::loadXML()` reads XML from a UTF-16 byte order mark or from the look of its first
// bytes, else with the encoding the declaration names, else as UTF-8; a byte outside the
// encoding, and an encoding libxml2 has no handler for, fail the load.
func TestXMLBytesFollowTheDeclaration(t *testing.T) {
	if text, err := decodeXML([]byte("<r>x</r>")); err != nil || text != "<r>x</r>" {
		t.Errorf("decodeXML(<r>x</r>) = %q, %v", text, err)
	}
	if _, err := decodeXML([]byte("<r>\xe9</r>")); err == nil {
		t.Errorf("decodeXML(<r>\\xe9</r>) must fail")
	}
	if text, err := decodeXML([]byte("\uFEFF<r>x</r>")); err != nil || text != "<r>x</r>" {
		t.Errorf("decodeXML with a byte order mark = %q, %v", text, err)
	}
	for _, c := range []struct {
		label, character, expected string
	}{
		{"UTF-8", "\xc3\xa9", "é"},
		{"utf8", "\xc3\xa9", "é"},
		{"ISO-8859-1", "\x80", "\u0080"},
		{"latin1", "\xe9", "é"},
		{"l1", "\xa4", "\u00a4"},
		{"windows-1252", "\x80", "€"},
		{"cp1252", "\x93", "“"},
		{"KOI8-R", "\xe9", "И"},
	} {
		bytes := []byte(`<?xml version="1.0" encoding="` + c.label + `"?><r>` + c.character + `</r>`)
		text, err := decodeXML(bytes)
		if err != nil {
			t.Errorf("%s: %v", c.label, err)
			continue
		}
		if want := `<?xml version="1.0" encoding="` + c.label + `"?><r>` + c.expected + `</r>`; text != want {
			t.Errorf("%s: decodeXML = %q, want %q", c.label, text, want)
		}
	}
	const sjisXML = `<?xml version="1.0" encoding="Shift_JIS"?><r>日本語</r>`
	if text, err := decodeXML(inShiftJIS(t, sjisXML)); err != nil || text != sjisXML {
		t.Errorf("decodeXML in Shift_JIS = %q, %v", text, err)
	}
	const iso2022Head = `<?xml version="1.0" encoding="ISO-2022-JP"?>`
	if text, err := decodeXML(append([]byte(iso2022Head), inISO2022JP(t, "<r>日本語</r>")...)); err != nil || text != iso2022Head+"<r>日本語</r>" {
		t.Errorf("decodeXML in ISO-2022-JP = %q, %v", text, err)
	}
	for _, c := range []struct {
		bytes   string
		message string
	}{
		{"<r>\xe9</r>", "Input is not proper UTF-8."},
		{"<?xml version=\"1.0\" encoding=\"US-ASCII\"?><r>\xe9</r>", "Input is not proper US-ASCII."},
		{"<?xml version=\"1.0\" encoding=\"UTF-8\"?><r>\xe9</r>", "Input is not proper UTF-8."},
		{"<?xml version=\"1.0\" encoding=\"Shift_JIS\"?><r>\x82</r>", "Input is not proper Shift_JIS."},
		{"<?xml version=\"1.0\" encoding=\"windows-1251\"?><r>\x98</r>", "Input is not proper windows-1251."},
		{"<?xml version=\"1.0\" encoding=\"ISO-8859-7\"?><r>a\xAEb</r>", "Input is not proper ISO-8859-7."},
		{"<?xml version=\"1.0\" encoding=\"cp1252\"?><r>a\x81b</r>", "Input is not proper windows-1252."},
		{`<?xml version="1.0" encoding="ISO-8859-8-I"?><r/>`, "Unsupported encoding 'ISO-8859-8-I'."},
		{`<?xml version="1.0" encoding=""?><r/>`, "Unsupported encoding ''."},
		{`<?xml version="1.0" encoding="bogus"?><r/>`, "Unsupported encoding 'bogus'."},
		{`<?xml version="1.0" encoding="UTF-16LE"?><r/>`, "Unsupported encoding 'UTF-16LE'."},
		{`<?xml version="1.0" encoding="UTF-7"?><r/>`, "Unsupported encoding 'UTF-7'."},
		{"\xff\xfe\x00\x00<", "Unsupported encoding 'UTF-32'."},
	} {
		if _, err := decodeXML([]byte(c.bytes)); err == nil || err.Error() != "XML parse error: "+c.message {
			t.Errorf("decodeXML(%q) = %v, want %q", c.bytes, err, "XML parse error: "+c.message)
		}
	}
	if text, err := decodeXML(utf16LE("<r>é €</r>")); err != nil || text != "<r>é €</r>" {
		t.Errorf("decodeXML in UTF-16LE = %q, %v", text, err)
	}
	const utf16XML = `<?xml version="1.0" encoding="UTF-16"?><r>x</r>`
	if text, err := decodeXML(utf16LE(utf16XML)); err != nil || text != utf16XML {
		t.Errorf("decodeXML in UTF-16 behind a mark = %q, %v", text, err)
	}
	const wrong = `<?xml version="1.0" encoding="ISO-8859-1"?><r/>`
	if _, err := decodeXML(utf16LE(wrong)); err == nil || err.Error() != "XML parse error: Unsupported encoding 'ISO-8859-1'." {
		t.Errorf("decodeXML in UTF-16 that names ISO-8859-1 = %v", err)
	}
	// Without a byte order mark, `<` and `?` in UTF-16 give the byte order away.
	const bare = `<?xml version="1.0"?><r>x</r>`
	if text, err := decodeXML(utf16LE(bare)[2:]); err != nil || text != bare {
		t.Errorf("decodeXML in UTF-16 without a mark = %q, %v", text, err)
	}
	// Nothing gives the byte order away here, so the NUL bytes are left for the XML parser to refuse.
	if text, err := decodeXML(utf16LE("<r>x</r>")[2:]); err != nil || text != "<\x00r\x00>\x00x\x00<\x00/\x00r\x00>\x00" {
		t.Errorf("decodeXML in UTF-16 that tells no byte order = %q, %v", text, err)
	}
	var big []byte
	for _, unit := range utf16.Encode([]rune("<r>x</r>")) {
		big = append(big, byte(unit>>8), byte(unit))
	}
	if text, err := decodeXML(append([]byte{0xFE, 0xFF}, big...)); err != nil || text != "<r>x</r>" {
		t.Errorf("decodeXML in UTF-16BE behind a mark = %q, %v", text, err)
	}
	// A byte order mark with a code unit missing its second half.
	if _, err := decodeXML(utf16LE("<r>x")[:7]); err == nil || err.Error() != "XML parse error: Input is not proper UTF-16LE." {
		t.Errorf("decodeXML of a cut UTF-16 code unit = %v", err)
	}
}

// The label is that of the first `<meta … charset=…>` as PHP's pattern finds it: wherever the
// `charset` stands and whatever else the stretch up to the next `>` holds, and the last one the
// rest of the pattern follows there. The answers are PHP 8.5's.
func TestTheMetaCharsetLabelIsFoundAsPHPsPatternFindsIt(t *testing.T) {
	for _, c := range [][2]string{
		{`<meta a <meta charset=utf-8>`, "utf-8"},
		{`<meta charset=utf-8`, "utf-8"},
		{`<meta><meta charset=x>`, "x"},
		{`<meta x>charset=utf-8`, ""},
		{`<metacharset=utf-8>`, ""},
		{`<meta charset =  'utf-8" >`, "utf-8"},
		{`<meta charset=utf-8 charset=latin1>`, "latin1"},
		{`<meta charset=utf-8 <meta x>`, "utf-8"},
		{`<meta a charset= utf-8>`, "utf-8"},
		{`<META CONTENT="x"></meta>t<meta http-equiv='Content-Type' content='text/html; charset=UTF-8'>`, "UTF-8"},
		{`<p>t</p>`, ""},
		{`<meta name="a" content="charset=utf-8">`, "utf-8"},
		{`<div x<meta charset=latin1>t</div>`, "latin1"},
		{`<meta charset=-_.:9>`, "-_.:9"},
		{`<meta charset==utf-8>`, ""},
		{`<meta charset="utf-8`, "utf-8"},
		{"<meta charset\tutf-8>", ""},
		{`<meta charset= utf-8>`, "utf-8"},
		{`<meta charset = utf-8>`, "utf-8"},
		{`<meta charset=utf-8 ></p>`, "utf-8"},
		{`<meta charset='utf-8'>`, "utf-8"},
		{`<meta`, ""},
		{`<meta charset`, ""},
		{`<meta charset=`, ""},
		{`<meta charset="`, ""},
	} {
		document := []byte(c[0])
		from, to, ok := metaCharsetRange(document)
		got := ""
		if ok {
			got = string(document[from:to])
		}
		if got != c[1] {
			t.Errorf("the label of %s is %q, want %q", c[0], got, c[1])
		}
	}
}

// The charset of an HTML document is read in proportion to its size: with no `<meta>` in it, with
// many that have no `charset`, and with one tag that holds many `<meta`.
func TestTheCharsetIsReadInProportionToTheDocument(t *testing.T) {
	for _, c := range []struct{ name, tag string }{
		{"a document of inputs", `<input name="f">`},
		{"a document of paragraphs", `<p class="c">t</p>`},
		{"a document of metas without a charset", `<meta name="a" content="b">`},
		{"a document of charsets that lead nowhere", `<p charset = >`},
	} {
		workGrowsInProportion(t, c.name, 20000, func(n int) func() {
			document := []byte(strings.Repeat(c.tag, n))
			return func() { contentCharset(document) }
		})
	}
	workGrowsInProportion(t, "one tag of many metas", 20000, func(n int) func() {
		document := []byte(strings.Repeat("<meta", n) + ">")
		return func() { contentCharset(document) }
	})
}
