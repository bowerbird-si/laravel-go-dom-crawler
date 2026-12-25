// Provenance: the charset rules of symfony/dom-crawler v8.2.1 (MIT) and of the PHP extensions it
// hands its content to, modelled here. See NOTICE.

package domcrawler

import (
	"bytes"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
)

var (
	utf8BOM    = []byte{0xEF, 0xBB, 0xBF}
	utf16LEBOM = []byte{0xFF, 0xFE}
	utf16BEBOM = []byte{0xFE, 0xFF}
)

// prescanBytes is how far the HTML encoding sniffing algorithm looks for a `<meta charset>`.
const prescanBytes = 1024

// charsetEncoding is an encoding the Encoding Standard names, as PHP's crawler reads it.
type charsetEncoding struct {
	// name is what PHP's extensions call the encoding in their messages.
	name string
	// singleByte tells whether one byte is one character.
	singleByte bool
	// decode reads every byte, a malformed sequence as U+FFFD.
	decode func([]byte) string
	// strict reads the bytes and tells whether each is in the encoding.
	strict func([]byte) (string, bool)
}

var (
	utf8Charset    = &charsetEncoding{name: "UTF-8", decode: decodeUTF8Lossy, strict: decodeUTF8Strict}
	utf16LECharset = utf16Charset("UTF-16LE", false)
	utf16BECharset = utf16Charset("UTF-16BE", true)
	// neverStrict is the reading of an encoding PHP's XML reader has no handler for.
	neverStrict = func([]byte) (string, bool) { return "", false }
)

// charsetEncodings holds each encoding under its name.
var charsetEncodings = map[string]*charsetEncoding{
	"UTF-8":          utf8Charset,
	"UTF-16LE":       utf16LECharset,
	"UTF-16BE":       utf16BECharset,
	"replacement":    {name: "replacement", decode: decodeReplacement, strict: neverStrict},
	"x-user-defined": {name: "x-user-defined", decode: decodeUserDefined, strict: neverStrict},
	"x-mac-cyrillic": {name: "x-mac-cyrillic", singleByte: true, decode: decodeMacCyrillic,
		strict: func(b []byte) (string, bool) { return decodeMacCyrillic(b), true }},
	"IBM866":       xtextCharset("IBM866", true, charmap.CodePage866),
	"ISO-8859-2":   xtextCharset("ISO-8859-2", true, charmap.ISO8859_2),
	"ISO-8859-3":   xtextCharset("ISO-8859-3", true, charmap.ISO8859_3),
	"ISO-8859-4":   xtextCharset("ISO-8859-4", true, charmap.ISO8859_4),
	"ISO-8859-5":   xtextCharset("ISO-8859-5", true, charmap.ISO8859_5),
	"ISO-8859-6":   xtextCharset("ISO-8859-6", true, charmap.ISO8859_6),
	"ISO-8859-7":   xtextCharset("ISO-8859-7", true, charmap.ISO8859_7),
	"ISO-8859-8":   xtextCharset("ISO-8859-8", true, charmap.ISO8859_8),
	"ISO-8859-8-I": xtextCharset("ISO-8859-8-I", true, charmap.ISO8859_8),
	"ISO-8859-10":  xtextCharset("ISO-8859-10", true, charmap.ISO8859_10),
	"ISO-8859-13":  xtextCharset("ISO-8859-13", true, charmap.ISO8859_13),
	"ISO-8859-14":  xtextCharset("ISO-8859-14", true, charmap.ISO8859_14),
	"ISO-8859-15":  xtextCharset("ISO-8859-15", true, charmap.ISO8859_15),
	"ISO-8859-16":  xtextCharset("ISO-8859-16", true, charmap.ISO8859_16),
	"KOI8-R":       xtextCharset("KOI8-R", true, charmap.KOI8R),
	"KOI8-U":       xtextCharset("KOI8-U", true, charmap.KOI8U),
	"macintosh":    xtextCharset("macintosh", true, charmap.Macintosh),
	"windows-874":  xtextCharset("windows-874", true, charmap.Windows874),
	"windows-1250": xtextCharset("windows-1250", true, charmap.Windows1250),
	"windows-1251": xtextCharset("windows-1251", true, charmap.Windows1251),
	"windows-1252": xtextCharset("windows-1252", true, charmap.Windows1252),
	"windows-1253": xtextCharset("windows-1253", true, charmap.Windows1253),
	"windows-1254": xtextCharset("windows-1254", true, charmap.Windows1254),
	"windows-1255": xtextCharset("windows-1255", true, charmap.Windows1255),
	"windows-1256": xtextCharset("windows-1256", true, charmap.Windows1256),
	"windows-1257": xtextCharset("windows-1257", true, charmap.Windows1257),
	"windows-1258": xtextCharset("windows-1258", true, charmap.Windows1258),
	"GBK":          xtextCharset("GBK", false, simplifiedchinese.GBK),
	"gb18030":      xtextCharset("gb18030", false, simplifiedchinese.GB18030),
	"Big5":         xtextCharset("Big5", false, traditionalchinese.Big5),
	"EUC-JP":       xtextCharset("EUC-JP", false, japanese.EUCJP),
	"ISO-2022-JP":  xtextCharset("ISO-2022-JP", false, japanese.ISO2022JP),
	"Shift_JIS":    xtextCharset("Shift_JIS", false, japanese.ShiftJIS),
	"EUC-KR":       xtextCharset("EUC-KR", false, korean.EUCKR),
}

// xtextCharset is an encoding golang.org/x/text decodes. A multi-byte one is read strictly when
// its decoder gives no U+FFFD: each sequence it cannot read becomes one.
func xtextCharset(name string, singleByte bool, enc encoding.Encoding) *charsetEncoding {
	decode := func(b []byte) string {
		out, _ := enc.NewDecoder().Bytes(b)
		return string(out)
	}
	strict := func(b []byte) (string, bool) { return decode(b), true }
	if !singleByte {
		strict = func(b []byte) (string, bool) {
			out, err := enc.NewDecoder().Bytes(b)
			if err != nil || strings.ContainsRune(string(out), utf8.RuneError) {
				return "", false
			}
			return string(out), true
		}
	}
	return &charsetEncoding{name: name, singleByte: singleByte, decode: decode, strict: strict}
}

func utf16Charset(name string, bigEndian bool) *charsetEncoding {
	return &charsetEncoding{
		name: name,
		decode: func(b []byte) string {
			text, _ := decodeUTF16(b, bigEndian)
			return text
		},
		strict: func(b []byte) (string, bool) { return decodeUTF16(b, bigEndian) },
	}
}

// decodeUTF16 reads UTF-16 without a byte order mark. A surrogate that has no partner and a code
// unit missing its second half are U+FFFD, and make ok false.
func decodeUTF16(b []byte, bigEndian bool) (string, bool) {
	unit := func(i int) rune {
		if bigEndian {
			return rune(b[2*i])<<8 | rune(b[2*i+1])
		}
		return rune(b[2*i+1])<<8 | rune(b[2*i])
	}
	units := len(b) / 2
	runes := make([]rune, 0, units)
	ok := true
	for i := 0; i < units; i++ {
		u := unit(i)
		switch {
		case u >= 0xD800 && u <= 0xDBFF && i+1 < units && unit(i+1) >= 0xDC00 && unit(i+1) <= 0xDFFF:
			runes = append(runes, utf16.DecodeRune(u, unit(i+1)))
			i++
		case u >= 0xD800 && u <= 0xDFFF:
			runes = append(runes, utf8.RuneError)
			ok = false
		default:
			runes = append(runes, u)
		}
	}
	if len(b)%2 == 1 {
		runes = append(runes, utf8.RuneError)
		ok = false
	}
	return string(runes), ok
}

// decodeReplacement reads the `replacement` encoding: everything but the empty input is one U+FFFD.
func decodeReplacement(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	return "\uFFFD"
}

// decodeUserDefined reads `x-user-defined`, whose bytes from 0x80 on are U+F780 to U+F7FF.
func decodeUserDefined(b []byte) string {
	var out strings.Builder
	out.Grow(len(b))
	for _, c := range b {
		if c < utf8.RuneSelf {
			out.WriteByte(c)
		} else {
			out.WriteRune(rune(c) + 0xF700)
		}
	}
	return out.String()
}

// decodeMacCyrillic reads `x-mac-cyrillic`.
func decodeMacCyrillic(b []byte) string {
	var out strings.Builder
	out.Grow(len(b))
	for _, c := range b {
		if c < utf8.RuneSelf {
			out.WriteByte(c)
		} else if r := macCyrillicIndex[c-0x80]; r != 0 {
			out.WriteRune(r)
		} else {
			out.WriteRune(utf8.RuneError)
		}
	}
	return out.String()
}

// decodeUTF8Strict reads UTF-8 and tells whether every byte is in it.
func decodeUTF8Strict(b []byte) (string, bool) {
	if !utf8.Valid(b) {
		return "", false
	}
	return string(b), true
}

// decodeUTF8Lossy reads UTF-8 and writes U+FFFD for each maximal part of a malformed sequence:
// the start of a sequence up to the byte that breaks it, or a byte that cannot start one.
func decodeUTF8Lossy(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	var out strings.Builder
	out.Grow(len(b))
	for i := 0; i < len(b); {
		if c := b[i]; c < utf8.RuneSelf {
			out.WriteByte(c)
			i++
			continue
		}
		size, complete := utf8Sequence(b, i)
		if complete {
			out.Write(b[i : i+size])
		} else {
			out.WriteRune(utf8.RuneError)
		}
		i += size
	}
	return out.String()
}

// utf8Sequence reads the sequence that starts at i: its size, and whether it is whole. A broken
// one ends after the bytes that could still have started a well-formed sequence.
func utf8Sequence(b []byte, i int) (size int, complete bool) {
	// The range of each byte after the first, in order.
	var low, high [3]byte
	var following int
	c := b[i]
	switch {
	case c >= 0xC2 && c <= 0xDF:
		following, low[0], high[0] = 1, 0x80, 0xBF
	case c == 0xE0:
		following, low[0], high[0], low[1], high[1] = 2, 0xA0, 0xBF, 0x80, 0xBF
	case c >= 0xE1 && c <= 0xEC || c >= 0xEE && c <= 0xEF:
		following, low[0], high[0], low[1], high[1] = 2, 0x80, 0xBF, 0x80, 0xBF
	case c == 0xED:
		following, low[0], high[0], low[1], high[1] = 2, 0x80, 0x9F, 0x80, 0xBF
	case c == 0xF0:
		following, low[0], high[0] = 3, 0x90, 0xBF
		low[1], high[1], low[2], high[2] = 0x80, 0xBF, 0x80, 0xBF
	case c >= 0xF1 && c <= 0xF3:
		following = 3
		low[0], high[0], low[1], high[1], low[2], high[2] = 0x80, 0xBF, 0x80, 0xBF, 0x80, 0xBF
	case c == 0xF4:
		following, low[0], high[0] = 3, 0x80, 0x8F
		low[1], high[1], low[2], high[2] = 0x80, 0xBF, 0x80, 0xBF
	}
	for k := range following {
		size = 1 + k
		if i+size >= len(b) || b[i+size] < low[k] || b[i+size] > high[k] {
			return size, false
		}
	}
	return 1 + following, true
}

// encodingOf returns the encoding a charset name names, or nil: blanks around it do not count,
// and neither does the case of its letters.
func encodingOf(charset string) *charsetEncoding {
	name := []byte(strings.TrimSpace(charset))
	start, end := 0, len(name)
	for start < end && isIgnoredBlank(name[start]) {
		start++
	}
	for end > start && isIgnoredBlank(name[end-1]) {
		end--
	}
	name = name[start:end]
	for i, c := range name {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-', c == '_', c == ':', c == '.':
		case c >= 'A' && c <= 'Z':
			name[i] = c + 'a' - 'A'
		default:
			return nil
		}
	}
	entry, ok := charsetLabels[string(name)]
	if !ok {
		return nil
	}
	return charsetEncodings[entry.name]
}

// isIgnoredBlank tells whether the Encoding Standard passes over the byte at the ends of a label.
func isIgnoredBlank(c byte) bool {
	return c == '\t' || c == '\n' || c == '\f' || c == '\r' || c == ' '
}

func isUTF16(enc *charsetEncoding) bool {
	return enc.name == "UTF-16LE" || enc.name == "UTF-16BE"
}

// contentCharset is what `Crawler::addContent()` makes of these bytes: the charset it settles on,
// and the bytes with the label of the first `<meta … charset=…>` replaced by that charset, as
// PHP's `preg_replace_callback()` leaves them.
//
// The charset is UTF-8 when the bytes are valid UTF-8 and ISO-8859-1 otherwise, and the label of
// the first `<meta … charset=…>` in its place when PHP keeps that label.
func contentCharset(bytes []byte) (string, []byte) {
	charset := "ISO-8859-1"
	if utf8.Valid(bytes) {
		charset = "UTF-8"
	}
	from, to, ok := metaCharsetRange(bytes)
	if !ok {
		return charset, bytes
	}
	// The label is ASCII, so it is always valid UTF-8.
	label := string(bytes[from:to])
	// PHP keeps a label once writing the ASCII text `charset=` through its encoding changes
	// nothing in it, which never holds for UTF-16, nor for an encoding that does not keep ASCII.
	// A label no decoder here knows makes decodeHTML sniff, as PHP's parser does once it refuses
	// the label.
	if enc := encodingOf(label); (enc != nil && isUTF16(enc)) || !keepsASCII(label) {
		content := make([]byte, 0, len(bytes)+len(charset)-(to-from))
		content = append(content, bytes[:from]...)
		content = append(content, charset...)
		content = append(content, bytes[to:]...)
		return charset, content
	}
	return label, bytes
}

// notKeepingASCII holds the names, without `-` and `_`, of PHP's encodings that do not keep ASCII
// bytes as they are: UTF-16, UTF-32, UTF-7, UCS-2 and UCS-4, the EBCDIC code pages, and a few of
// mbstring's that are not character encodings at all.
var notKeepingASCII = [...]string{
	"utf7", "utf16", "utf32", "ucs2", "ucs4", "ebcdic", "cp037", "cp500", "cp1026", "cp1047",
	"cp1140", "ibm037", "ibm500", "ibm1026", "ibm1047", "ibm1140", "base64", "quotedprintable",
	"uuencode", "byte2be", "byte2le", "byte4be", "byte4le",
}

// keepsASCII tells whether an encoding keeps ASCII bytes as they are, as far as its name says.
func keepsASCII(label string) bool {
	name := plainEncodingName(label)
	for _, prefix := range notKeepingASCII {
		if strings.HasPrefix(name, prefix) {
			return false
		}
	}
	return true
}

// plainEncodingName is a label without `-` and `_`, in lower-case ASCII.
func plainEncodingName(label string) string {
	name := make([]byte, 0, len(label))
	for i := range label {
		if c := label[i]; c != '-' && c != '_' {
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			name = append(name, c)
		}
	}
	return string(name)
}

// decodeHTML reads HTML bytes for `AddHTMLContent(content, charset)`: an encoding the parser
// knows decodes the bytes as they are, a byte order mark included, and any other name makes the
// parser sniff the bytes.
func decodeHTML(bytes []byte, charset string) string {
	if enc := encodingOf(charset); enc != nil {
		return enc.decode(bytes)
	}
	return sniffHTML(bytes)
}

// cutPrefix is [bytes.CutPrefix] for the functions whose argument is named bytes.
func cutPrefix(b, prefix []byte) ([]byte, bool) { return bytes.CutPrefix(b, prefix) }

// indexBytes is [bytes.Index] for those functions.
func indexBytes(b, needle []byte) int { return bytes.Index(b, needle) }

// sniffHTML is the HTML encoding sniffing algorithm as PHP's parser runs it once it is given no
// charset it knows: a byte order mark, else the first `<meta charset>` among the first
// [prescanBytes] bytes, else UTF-8.
func sniffHTML(bytes []byte) string {
	if rest, ok := cutPrefix(bytes, utf8BOM); ok {
		return decodeUTF8Lossy(rest)
	}
	if rest, ok := cutPrefix(bytes, utf16LEBOM); ok {
		return utf16LECharset.decode(rest)
	}
	if rest, ok := cutPrefix(bytes, utf16BEBOM); ok {
		return utf16BECharset.decode(rest)
	}
	head := bytes
	if len(head) > prescanBytes {
		head = head[:prescanBytes]
	}
	if label, ok := prescanMetaCharset(head); ok {
		if enc := encodingOf(label); enc != nil {
			return enc.decode(bytes)
		}
	}
	return decodeUTF8Lossy(bytes)
}

// metaCharsetRange is where the first `<meta … charset=…>` in content has its label: what PHP
// finds with `/(<meta[^>]+charset *= *["']?)([a-zA-Z\-0-9_:.]+)/i`, wherever it stands, also
// inside a tag the HTML parser would not treat as `<meta>`.
//
// The pattern matches in the stretch up to the next `>` when its first `<meta` has the last
// `charset` the rest of the pattern follows behind it: a later `<meta` of the stretch has none
// that the first one has not. The document is read once: what was looked for is looked for again
// only from where it was found, so that a document of many tags costs what its size is.
func metaCharsetRange(bytes []byte) (from, to int, ok bool) {
	nextMeta, hasMeta := findCI(bytes, 0, "<meta")
	nextCharset, hasCharset := findCI(bytes, 0, "charset")
	for start := 0; start < len(bytes); {
		end := len(bytes)
		if i := indexByte(bytes[start:], '>'); i >= 0 {
			end = start + i
		}
		firstMeta := -1
		lastFrom, lastTo, lastCharset := 0, 0, -1
		for hasMeta && nextMeta < end {
			if firstMeta < 0 {
				firstMeta = nextMeta
			}
			if nextMeta, hasMeta = findCI(bytes, nextMeta+1, "<meta"); !hasMeta {
				break
			}
		}
		for hasCharset && nextCharset < end {
			if labelFrom, labelTo, follows := charsetTail(bytes, nextCharset, end); follows {
				lastFrom, lastTo, lastCharset = labelFrom, labelTo, nextCharset
			}
			if nextCharset, hasCharset = findCI(bytes, nextCharset+1, "charset"); !hasCharset {
				break
			}
		}
		if firstMeta >= 0 && lastCharset >= firstMeta+len("<meta")+1 {
			return lastFrom, lastTo, true
		}
		start = end + 1
	}
	return 0, 0, false
}

// prescanMetaCharset is the charset of the first `<meta … charset=…>` in head, past its comments:
// what the HTML encoding sniffing algorithm finds.
func prescanMetaCharset(head []byte) (string, bool) {
	from := 0
	for {
		tag := -1
		for i := from; i < len(head); i++ {
			if head[i] == '<' {
				tag = i
				break
			}
		}
		if tag < 0 {
			return "", false
		}
		after := head[tag+1:]
		switch {
		case len(after) >= 3 && asciiEqualFold(after[:3], "!--"):
			end, ok := findBytes(head, tag+len("<!--"), "-->")
			if !ok {
				return "", false
			}
			from = end + len("-->")
		case len(after) >= 4 && asciiEqualFold(after[:4], "meta"):
			end := len(head)
			if i := bytes.IndexByte(head[tag:], '>'); i >= 0 {
				end = tag + i
			}
			// A `<meta>` without a `charset` is passed over; the first one with it counts, its
			// label known or not.
			if at, found := findCI(head, tag+len("<meta"), "charset"); found && at < end {
				if from, to, ok := metaCharset(head, tag+len("<meta")); ok {
					return decodeUTF8Lossy(head[from:to]), true
				}
				return "", false
			}
			from = tag + 1
		default:
			from = tag + 1
		}
	}
}

// metaCharset is where the pattern finds its label in the `<meta` tag whose name ends at body, if
// the tag has one: behind the last `charset` before what closes the tag.
func metaCharset(bytes []byte, body int) (from, to int, ok bool) {
	end := len(bytes)
	if i := indexByte(bytes[body:], '>'); i >= 0 {
		end = body + i
	}
	for at := body + 1; ; {
		found, hit := findCI(bytes, at, "charset")
		if !hit || found >= end {
			return from, to, ok
		}
		if labelFrom, labelTo, follows := charsetTail(bytes, found, end); follows {
			from, to, ok = labelFrom, labelTo, true
		}
		at = found + 1
	}
}

// charsetTail is where the label of a `charset` at charset stands when the rest of PHP's pattern
// follows it up to end: ` *= *["']?` and a name of ASCII letters, digits, `-`, `_`, `:` and `.`.
func charsetTail(bytes []byte, charset, end int) (from, to int, ok bool) {
	at := skipSpaces(bytes, charset+len("charset"), end)
	if at >= end || bytes[at] != '=' {
		return 0, 0, false
	}
	at = skipSpaces(bytes, at+1, end)
	if at < end && (bytes[at] == '"' || bytes[at] == '\'') {
		at++
	}
	start := at
	for at < end && (isASCIIAlphanumeric(bytes[at]) || bytes[at] == '-' || bytes[at] == '_' || bytes[at] == ':' || bytes[at] == '.') {
		at++
	}
	if at > start {
		return start, at, true
	}
	return 0, 0, false
}

// findCI is where needle (ASCII) next occurs in bytes[from:], ignoring the case of ASCII letters.
// Each byte is looked at once.
func findCI(bytes []byte, from int, needle string) (int, bool) {
	if from < 0 {
		from = 0
	}
	rest := bytes[from:]
	low, high := needle[0], otherCase(needle[0])
	for at := 0; at+len(needle) <= len(rest); at++ {
		if first := rest[at]; first == low || first == high {
			if asciiEqualFold(rest[at:at+len(needle)], needle) {
				return from + at, true
			}
		}
	}
	return 0, false
}

// otherCase is the ASCII letter in its other case; any other byte as it is.
func otherCase(c byte) byte {
	switch {
	case c >= 'a' && c <= 'z':
		return c - 'a' + 'A'
	case c >= 'A' && c <= 'Z':
		return c + 'a' - 'A'
	}
	return c
}

// findBytes is where needle next occurs in bytes[from:].
func findBytes(bytes []byte, from int, needle string) (int, bool) {
	if from < 0 {
		from = 0
	}
	at := indexBytes(bytes[from:], []byte(needle))
	if at < 0 {
		return 0, false
	}
	return from + at, true
}

// asciiEqualFold compares ASCII text ignoring the case of its letters; other bytes are compared
// as they are. a may be shorter than b: then they differ.
func asciiEqualFold(a []byte, b string) bool {
	return len(a) == len(b) && asciiEqualFoldString(string(a), b)
}

// asciiEqualFoldString is [asciiEqualFold] for two strings: PHP's `strcasecmp()`.
func asciiEqualFoldString(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if x >= 'A' && x <= 'Z' {
			x += 'a' - 'A'
		}
		if y >= 'A' && y <= 'Z' {
			y += 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}

func isASCIIAlphanumeric(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// skipSpaces is the first position from i that is not a space and lies before end.
func skipSpaces(bytes []byte, i, end int) int {
	for i < end && bytes[i] == ' ' {
		i++
	}
	return i
}

// decodeXML reads XML bytes as `DOMDocument::loadXML()` has libxml2 decode them: from a UTF-16
// byte order mark or from the look of the first bytes, else with the encoding the declaration
// names, else as UTF-8. It fails for an encoding libxml2 has no handler for and for a byte that is
// not in its encoding; either makes `loadXML()` fail.
func decodeXML(bytes []byte) (string, error) {
	var utf16enc *charsetEncoding
	rest := bytes
	if len(bytes) >= 4 {
		switch {
		// UTF-32: libxml2 reads it in no document.
		case bytes[0] == 0xFF && bytes[1] == 0xFE && bytes[2] == 0x00 && bytes[3] == 0x00,
			bytes[0] == 0x00 && bytes[1] == 0x00 && bytes[2] == 0xFE && bytes[3] == 0xFF:
			return "", unsupportedEncoding("UTF-32")
		case bytes[0] == 0xFF && bytes[1] == 0xFE:
			utf16enc, rest = utf16LECharset, bytes[2:]
		case bytes[0] == 0xFE && bytes[1] == 0xFF:
			utf16enc, rest = utf16BECharset, bytes[2:]
		// `<` and `?` in UTF-16 without a byte order mark.
		case bytes[0] == 0x3C && bytes[1] == 0x00 && bytes[2] == 0x3F && bytes[3] == 0x00:
			utf16enc = utf16LECharset
		case bytes[0] == 0x00 && bytes[1] == 0x3C && bytes[2] == 0x00 && bytes[3] == 0x3F:
			utf16enc = utf16BECharset
		default:
			if stripped, ok := cutPrefix(bytes, utf8BOM); ok {
				rest = stripped
			}
		}
	} else if stripped, ok := cutPrefix(bytes, utf8BOM); ok {
		rest = stripped
	}
	if utf16enc != nil {
		text, ok := decodeStrict(utf16enc, rest)
		if !ok {
			return "", notInEncoding(utf16enc.name)
		}
		// The declaration may name UTF-16 again; another encoding in it makes libxml2 fail.
		if label, declared := declaredEncoding([]byte(text)); declared {
			if enc := encodingOf(label); enc == nil || !isUTF16(enc) {
				return "", unsupportedEncoding(label)
			}
		}
		return text, nil
	}
	label, declared := declaredEncoding(rest)
	if !declared {
		if text, ok := decodeStrict(utf8Charset, rest); ok {
			return text, nil
		}
		return "", notInEncoding("UTF-8")
	}
	name := plainEncodingName(label)
	enc := encodingOf(label)
	isWindows1252 := enc != nil && enc.name == "windows-1252"
	switch {
	// libxml2 reads ISO-8859-1, ASCII and windows-1252 as they are; the Encoding Standard
	// knows only the last and lists the other two among its labels, with a name or two it
	// does not know.
	case isWindows1252 && name == "xcp1252":
		return "", unsupportedEncoding(label)
	case isWindows1252 && !strings.Contains(name, "1252") && !strings.Contains(name, ":"):
		if name == "ascii" || name == "usascii" || name == "ansix341968" {
			for _, c := range rest {
				if c >= utf8.RuneSelf {
					return "", notInEncoding("US-ASCII")
				}
			}
			return decodeUTF8Lossy(rest), nil
		}
		var out strings.Builder
		out.Grow(len(rest))
		for _, c := range rest {
			out.WriteRune(rune(c))
		}
		return out.String(), nil
	// UTF-16 in a declaration over bytes that are not UTF-16, and the encodings libxml2 has
	// no handler for.
	case enc != nil && (isUTF16(enc) || enc.name == "replacement" || enc.name == "x-user-defined" || enc.name == "x-mac-cyrillic"),
		name == "iso88598i" || name == "csiso88598i" || name == "logical":
		return "", unsupportedEncoding(label)
	case enc != nil:
		if text, ok := decodeStrict(enc, rest); ok {
			return text, nil
		}
		return "", notInEncoding(enc.name)
	default:
		return "", unsupportedEncoding(label)
	}
}

// declaredEncoding is the encoding the XML declaration at the start of content names, where
// libxml2 finds it: a lowercase `encoding` that starts a pseudo-attribute, after a `version`
// pseudo-attribute. The label may be empty (`encoding=""`), which libxml2 refuses too.
func declaredEncoding(content []byte) (string, bool) {
	declaration, ok := bytes.CutPrefix(content, []byte("<?xml"))
	if !ok {
		return "", false
	}
	end, ok := findBytes(declaration, 0, "?>")
	if !ok {
		return "", false
	}
	from := 0
	for {
		at, found := findBytes(declaration, from, "encoding")
		if !found || at >= end {
			return "", false
		}
		from = at + 1
		i := at + len("encoding")
		startsName := at == 0 || isXMLBlank(declaration[at-1])
		for i < len(declaration) && isXMLBlank(declaration[i]) {
			i++
		}
		if !startsName || i >= len(declaration) || declaration[i] != '=' || i > end {
			continue
		}
		i = skipBlanks(declaration, i+1, end)
		if i >= len(declaration) || declaration[i] != '"' && declaration[i] != '\'' {
			continue
		}
		quote := declaration[i]
		start := i + 1
		for close := start; close < end; close++ {
			if declaration[close] == quote {
				// ASCII in a declaration, so always valid UTF-8; the label is what libxml2
				// reads, empty or not.
				return string(declaration[start:close]), true
			}
		}
		return "", false
	}
}

func isXMLBlank(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n'
}

// skipBlanks is the first position from i that is not an XML blank and lies before end.
func skipBlanks(bytes []byte, i, end int) int {
	for i < end && isXMLBlank(bytes[i]) {
		i++
	}
	return i
}

// decodeStrict reads with every byte in the encoding, as libxml2 reads a document: a byte that is
// not in the encoding, or one its tables refuse, fails it.
func decodeStrict(enc *charsetEncoding, bytes []byte) (string, bool) {
	if enc.singleByte {
		for _, c := range bytes {
			if isRefusedByte(enc.name, c) {
				return "", false
			}
		}
	}
	return enc.strict(bytes)
}

// isRefusedByte tells whether libxml2 refuses the byte in a single-byte encoding, since its tables
// leave it without a character where the Encoding Standard reads one.
func isRefusedByte(name string, c byte) bool {
	if c < 0x80 {
		return false
	}
	for _, refused := range refusedBytes[name] {
		if c == refused {
			return true
		}
	}
	return false
}

// refusedBytes are the bytes libxml2 refuses in a single-byte encoding.
var refusedBytes = map[string][]byte{
	"ISO-8859-3": {0xA5, 0xAE, 0xBE, 0xC3, 0xD0, 0xE3, 0xF0},
	"ISO-8859-6": {
		0xA1, 0xA2, 0xA3, 0xA5, 0xA6, 0xA7, 0xA8, 0xA9, 0xAA, 0xAB, 0xAE, 0xAF, 0xB0, 0xB1, 0xB2, 0xB3,
		0xB4, 0xB5, 0xB6, 0xB7, 0xB8, 0xB9, 0xBA, 0xBC, 0xBD, 0xBE, 0xC0, 0xDB, 0xDC, 0xDD, 0xDE, 0xDF,
		0xF3, 0xF4, 0xF5, 0xF6, 0xF7, 0xF8, 0xF9, 0xFA, 0xFB, 0xFC, 0xFD, 0xFE, 0xFF,
	},
	"ISO-8859-7": {0xAE, 0xD2, 0xFF},
	"ISO-8859-8": {
		0xA1, 0xBF, 0xC0, 0xC1, 0xC2, 0xC3, 0xC4, 0xC5, 0xC6, 0xC7, 0xC8, 0xC9, 0xCA, 0xCB, 0xCC, 0xCD,
		0xCE, 0xCF, 0xD0, 0xD1, 0xD2, 0xD3, 0xD4, 0xD5, 0xD6, 0xD7, 0xD8, 0xD9, 0xDA, 0xDB, 0xDC, 0xDD,
		0xDE, 0xFB, 0xFC, 0xFF,
	},
	"windows-874": {
		0x81, 0x82, 0x83, 0x84, 0x86, 0x87, 0x88, 0x89, 0x8A, 0x8B, 0x8C, 0x8D, 0x8E, 0x8F, 0x90, 0x98,
		0x99, 0x9A, 0x9B, 0x9C, 0x9D, 0x9E, 0x9F, 0xDB, 0xDC, 0xDD, 0xDE, 0xFC, 0xFD, 0xFE, 0xFF,
	},
	"windows-1250": {0x81, 0x83, 0x88, 0x90, 0x98},
	"windows-1251": {0x98},
	"windows-1252": {0x81, 0x8D, 0x8F, 0x90, 0x9D},
	"windows-1253": {
		0x81, 0x88, 0x8A, 0x8C, 0x8D, 0x8E, 0x8F, 0x90, 0x98, 0x9A, 0x9C, 0x9D, 0x9E, 0x9F, 0xAA, 0xD2,
		0xFF,
	},
	"windows-1254": {0x81, 0x8D, 0x8E, 0x8F, 0x90, 0x9D, 0x9E},
	"windows-1255": {
		0x81, 0x8A, 0x8C, 0x8D, 0x8E, 0x8F, 0x90, 0x9A, 0x9C, 0x9D, 0x9E, 0x9F, 0xCA, 0xD9, 0xDA, 0xDB,
		0xDC, 0xDD, 0xDE, 0xDF, 0xFB, 0xFC, 0xFF,
	},
	"windows-1257": {
		0x81, 0x83, 0x88, 0x8A, 0x8C, 0x90, 0x98, 0x9A, 0x9C, 0x9F, 0xA1, 0xA5,
	},
	"windows-1258": {0x81, 0x8A, 0x8D, 0x8E, 0x8F, 0x90, 0x9A, 0x9D, 0x9E},
}

func unsupportedEncoding(label string) error {
	return xmlParse("Unsupported encoding '%s'.", label)
}

func notInEncoding(name string) error {
	return xmlParse("Input is not proper %s.", name)
}
