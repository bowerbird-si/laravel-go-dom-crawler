// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT); the tree is read as the DOMDocument
// Symfony copies an HTML5 tree into. See NOTICE.

package domcrawler

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// One pass over the tokens of an HTML document runs before `golang.org/x/net/html` parses it. The
// pass writes the document the parser is given, and notes what has to be put right on the tree
// it gives: where the parser departs from the algorithm PHP's parser follows, the port keeps the
// algorithm's result.

// htmlScan is what that pass tells about a document, and what it wrote into it.
type htmlScan struct {
	// source is the document as the parser is given it.
	source string
	// marker is what the names the pass wrote into the document start with: a run of one letter
	// the document holds in neither case, so that nothing the document says is taken for them.
	// It is empty when the document holds every run the pass could use, and it wrote nothing.
	marker string
	// ranked tells whether an attribute was ranked.
	ranked bool
	// comments is what the comments and the CDATA sections say as they are written.
	comments rawComments
	// blocks counts the `pre` and `listing` start tags, and newlines holds for one of them the
	// text that is left of a token whose newline the parser drops, although the token does not
	// stand right behind the start tag.
	blocks   int
	newlines []droppedNewline
	// spaces holds the whitespace a `<noscript>` in head holds in the document, each the start
	// of a text the parser gives to what follows the noscript.
	spaces []string
	// suspects holds, in the order of their tags, the attributes of an `a` or a `font` the pass
	// left alone as an element of SVG or MathML might have to be: the tree says which is one.
	suspects [][]html.Attribute
	// cells tells whether a `th` was written as a `td`.
	cells bool
	// exceeded tells that the pass stopped: the document holds more tokens that could become
	// nodes than allowed.
	exceeded bool
}

// droppedNewline is the rest of a text token whose newline the parser drops before a `pre` or a
// `listing`: block is which one, counted over the document.
type droppedNewline struct {
	block     int
	remainder string
}

// scanHTML is the pass over text. With rewrite, it ranks the attributes of the formatting
// elements and writes a `th` in a `caption` as the `td` the parser reads right. The pass stops
// once more than bound tokens were met that could become nodes.
func scanHTML(text string, rewrite bool, bound int) (scan *htmlScan) {
	scan = &htmlScan{source: text}
	if rewrite {
		if scan.marker = markerPrefix(text); scan.marker == "" {
			rewrite = false
		}
	}
	tokenizer := html.NewTokenizer(strings.NewReader(text))
	var out []byte
	changed := false
	// at is where the current token starts in text.
	rawOffset, at := 0, 0

	// What the tags tell of where the parser holds.
	//
	// depth counts the `svg` and `math` elements the tags opened and none closed; htmlRules is
	// true between a start tag that makes the HTML rules hold and the end tag that ends it.
	// selects and tables count the elements the tags opened and none closed; inCaption is true
	// from a `caption` of a table to what closes it, over captionTables tables nested in it.
	// headOpen is true while the parser is still in head.
	depth, htmlRules := 0, false
	selects, tables, captionTables := 0, 0, 0
	inCaption, headOpen := false, true
	// pendingBlock is a `pre` or `listing` whose next tokens were ignored so far, blockIgnored
	// whether any was; pendingNoscript is a `noscript` in head whose next token is not read yet.
	pendingBlock, blockIgnored, pendingNoscript := -1, false, false
	// pendingCellEnd is true after a `th` was written as a `td`, until its end tag or what else
	// closes the cell: the parser closes a `td` only by the name `td`.
	pendingCellEnd := false
	tokens := 0

	readAttributes := func() []html.Attribute {
		var attrs []html.Attribute
		for {
			key, val, more := tokenizer.TagAttr()
			if key == nil {
				break
			}
			attrs = append(attrs, html.Attribute{Key: string(key), Val: string(val)})
			if !more {
				break
			}
		}
		return attrs
	}
	// replace drops the token that starts at at from the document written so far, for one to be
	// written in its place: what stands before it is written once, and from there on only what
	// differs from text is kept. preceding is how much of out stands before the token.
	replace := func(at, preceding int) {
		out = out[:preceding]
		if !changed {
			out = append(out, text[:at]...)
			changed = true
		}
	}
	// startTag writes the start tag with other attributes than it has, and leaves it open for
	// what is added behind them.
	startTag := func(tag string, attrs []html.Attribute) {
		out = append(out, '<')
		out = append(out, tag...)
		for _, attr := range attrs {
			out = append(out, ' ')
			out = append(out, attr.Key...)
			out = append(out, `="`...)
			out = append(out, html.EscapeString(attr.Val)...)
			out = append(out, '"')
		}
	}
	closeTag := func(selfClosing bool) {
		if selfClosing {
			out = append(out, '/')
		}
		out = append(out, '>')
	}

	for {
		inForeign := depth > 0
		// CDATA sections are read as such in SVG and MathML only.
		tokenizer.AllowCDATA(inForeign)
		token := tokenizer.Next()
		if token == html.ErrorToken {
			break
		}
		raw := tokenizer.Raw()
		at = rawOffset
		rawOffset += len(raw)
		// The `th` the pass wrote as a `td` is closed by the name `td` alone.
		var closed []byte
		rewritten := false
		if token == html.EndTagToken {
			closed, _ = tokenizer.TagName()
			rewritten = pendingCellEnd && string(closed) == "th"
		}
		// The token is written before anything reads it in place, and dropped again when the pass
		// writes another in its place.
		preceding := len(out)
		if changed && !rewritten {
			out = append(out, raw...)
		}
		if rewritten {
			replace(at, preceding)
			out = append(out, "</td>"...)
			pendingCellEnd = false
		}
		if pendingNoscript && token != html.TextToken {
			pendingNoscript = false
		}
		// The HTML parser reads the whole document before anything can be refused: its work is
		// bounded by what the pass counts before it.
		switch token {
		case html.StartTagToken, html.TextToken, html.CommentToken:
			tokens++
			if tokens > bound {
				scan.exceeded = true
				return scan
			}
		}

		switch token {
		case html.CommentToken:
			scan.comments.recordComment(raw)
			pendingBlock = -1

		case html.TextToken:
			if inForeign && strings.HasPrefix(string(raw), "<![CDATA[") {
				scan.comments.recordSection(raw)
			}
			if !pendingNoscript && pendingBlock < 0 && !headOpen {
				break
			}
			// Text() is what the parser makes of the token.
			data := string(tokenizer.Text())
			if pendingNoscript {
				pendingNoscript = false
				if rest := strings.TrimLeft(data, htmlWhitespace); rest != data && rest != "" {
					scan.spaces = append(scan.spaces, data[:len(data)-len(rest)])
				}
			}
			if pendingBlock >= 0 {
				if blockIgnored && strings.HasPrefix(data, "\n") {
					scan.newlines = append(scan.newlines, droppedNewline{pendingBlock, data[1:]})
				}
				pendingBlock = -1
			}
			if strings.TrimLeft(data, htmlWhitespace) != "" {
				headOpen = false
			}

		case html.StartTagToken, html.SelfClosingTagToken:
			name, _ := tokenizer.TagName()
			tag := string(name)
			starts := token == html.StartTagToken
			// In HTML a self-closing tag opens its element as a start tag does; in SVG and
			// MathML the element is closed at once.
			opens := starts || !inForeign
			inHTML := htmlRules
			if pendingBlock >= 0 {
				if ignoredInBody[tag] {
					blockIgnored = true
				} else {
					pendingBlock = -1
				}
			}
			if !headTags[tag] {
				headOpen = false
			}
			// In SVG or MathML the parser reads no element's content as text.
			if inForeign && !inHTML && tag != "noscript" {
				tokenizer.NextIsNotRawText()
			}
			if tag == "select" && opens {
				// A `select` in a `select` closes it.
				if selects > 0 {
					selects--
				} else {
					selects++
				}
			}
			if starts && (tag == "svg" || tag == "math") && selects == 0 {
				depth, htmlRules = depth+1, false
			}
			if breaksOutOfForeign[tag] {
				depth, htmlRules = 0, false
			}
			if starts && inForeign && !inHTML && integrationPoint[tag] && htmlIntegrationPoint(tag, readAttributes()) {
				htmlRules = true
				if tag == "title" {
					tokenizer.NextIsNotRawText()
				}
			}
			switch tag {
			case "table":
				if opens {
					if inCaption {
						captionTables++
					}
					tables++
				}
			case "caption":
				if opens && tables > 0 && selects == 0 {
					inCaption, captionTables = true, 0
				}
			case "col", "colgroup", "tbody", "td", "tfoot", "thead", "tr":
				inCaption = false
			case "pre", "listing":
				if opens && selects == 0 {
					// A `pre` and a `listing` break out of SVG or MathML: the HTML rules hold.
					if tables == 0 {
						pendingBlock, blockIgnored = scan.blocks, false
					}
					scan.blocks++
				}
			}
			if pendingCellEnd && (closesSelect[tag] || tag == "table") {
				pendingCellEnd = false
			}
			if selects > 0 && closesSelect[tag] {
				selects--
			}
			if tag == "noscript" {
				// With scripting disabled the parser reads what follows as markup, not as text.
				tokenizer.NextIsNotRawText()
				pendingNoscript = opens && headOpen && !inForeign
			}

			if tag == "th" && rewrite && inCaption {
				// The parser keeps a `th` in the `caption`, where the algorithm closes the
				// caption: as a `td` it reads it right.
				replace(at, preceding)
				startTag("td", append(readAttributes(), html.Attribute{Key: cellMarker(scan.marker), Val: ""}))
				closeTag(!starts)
				rewritten = true
				inCaption = false
				scan.cells, pendingCellEnd = true, true
				break
			}
			if !rewrite || !formattingElement[tag] {
				break
			}
			attrs := readAttributes()
			if inForeign && !inHTML && (tag == "a" || tag == "font" && !fontBreaksOut(attrs)) {
				// An `a`, or a `font` that breaks out by none of its attributes, is a foreign
				// element, whose attribute names the parser adjusts by name: it is left alone.
				if len(attrs) >= 2 {
					scan.suspects = append(scan.suspects, attrs)
				}
				break
			}
			if len(attrs) < 2 {
				break
			}
			width := len(strconv.Itoa(len(attrs) - 1))
			ranked := make([]html.Attribute, len(attrs))
			for index, attr := range attrs {
				ranked[index] = html.Attribute{Key: fmt.Sprintf("%s%0*d", scan.marker, width, index) + attr.Key, Val: attr.Val}
			}
			replace(at, preceding)
			startTag(tag, ranked)
			rewritten = true
			if inForeign && !inHTML && tag == "font" {
				// The parser knows a `font` that breaks out by the name of these attributes,
				// which are written once more, empty, for it to see.
				for _, name := range fontBreakout {
					for _, attr := range attrs {
						if attr.Key == name {
							out = append(out, ' ')
							out = append(out, name...)
							out = append(out, `=""`...)
							break
						}
					}
				}
			}
			closeTag(!starts)
			scan.ranked = true

		case html.EndTagToken:
			tag := string(closed)
			if pendingCellEnd && (closesSelect[tag] || tag == "table" || tag == "caption") {
				pendingCellEnd = false
			}
			if pendingBlock >= 0 {
				if ignoredInBody[tag] || headTags[tag] {
					blockIgnored = true
				} else {
					pendingBlock = -1
				}
			}
			if !headTags[tag] {
				headOpen = false
			}
			if tag == "svg" || tag == "math" {
				htmlRules = false
				if depth > 0 {
					depth--
				}
			}
			if integrationPoint[tag] {
				htmlRules = false
			}
			if tag == "select" && selects > 0 {
				selects--
			}
			if closesSelect[tag] && selects > 0 {
				selects--
			}
			if tag == "table" {
				if captionTables > 0 {
					captionTables--
				} else {
					inCaption = false
				}
				if tables > 0 {
					tables--
				}
			}
			if tag == "caption" {
				inCaption = false
			}
		}
	}
	if changed {
		scan.source = string(out)
	}
	return scan
}

// htmlWhitespace is whitespace to the HTML parser: space, tab, line feed, form feed and carriage
// return.
const htmlWhitespace = " \t\n\f\r"

// headTags are the tags that keep the parser in head.
var headTags = map[string]bool{
	"base": true, "basefont": true, "bgsound": true, "head": true, "html": true, "link": true,
	"meta": true, "noscript": true, "script": true, "style": true, "template": true, "title": true,
}

// ignoredInBody holds the table tags the body ignores, start tag and end tag alike.
var ignoredInBody = map[string]bool{
	"caption": true, "col": true, "colgroup": true, "frame": true, "head": true, "tbody": true,
	"td": true, "tfoot": true, "th": true, "thead": true, "tr": true,
}

// closesSelect holds the table tags that close a `select`, start tag and end tag alike.
var closesSelect = map[string]bool{
	"caption": true, "table": true, "tbody": true, "td": true, "tfoot": true, "th": true,
	"thead": true, "tr": true,
}

// markerCandidates are what the names the pass writes into a document may start with: a run of
// one letter. It takes the first the document holds in neither case, so that nothing the document
// says is taken for what it wrote; a document that holds all of them is not rewritten, and its
// formatting elements keep the order the parser gives their attributes.
var markerCandidates = [...]string{"zzzzzz", "qqqqqq", "xxxxxx", "jjjjjj", "vvvvvv"}

// markerPrefix is the first of [markerCandidates] that text holds in neither case, and "" when
// text holds all of them.
func markerPrefix(text string) string {
	for _, candidate := range markerCandidates {
		if !runOf(text, candidate[0], len(candidate)) {
			return candidate
		}
	}
	return ""
}

// runOf tells whether text holds run bytes in a row of the ASCII letter, in either case. Each
// byte of text is looked at once.
func runOf(text string, letter byte, run int) bool {
	// Where the next byte of each case stands in text, and -1 once text holds no more of it.
	next := [2]int{strings.IndexByte(text, letter), strings.IndexByte(text, letter&^0x20)}
	for count := 0; ; {
		// The case whose byte comes first.
		first := 0
		if next[1] >= 0 && (next[0] < 0 || next[1] < next[0]) {
			first = 1
		}
		at := next[first]
		if at < 0 {
			return false
		}
		if at > 0 {
			// Something else stands in between: the run starts again at this byte.
			count = 0
		}
		if count++; count == run {
			return true
		}
		// Past the byte: the other case keeps its distance, and this one is looked for again.
		text = text[at+1:]
		if other := next[1-first]; other >= 0 {
			next[1-first] = other - at - 1
		}
		next[first] = strings.IndexByte(text, [2]byte{letter, letter &^ 0x20}[first])
	}
}

// cellMarker names the `td` the pass wrote for a `th`.
func cellMarker(marker string) string {
	return marker + "-th"
}

// walkHTML visits root and every node below it in document order, parents first, without the call
// stack: a deep tree is no threat. A visit may change what a node holds, not where it stands.
func walkHTML(root *html.Node, visit func(*html.Node)) {
	for node := root; node != nil; {
		visit(node)
		if node.FirstChild != nil {
			node = node.FirstChild
			continue
		}
		for node != root && node.NextSibling == nil {
			node = node.Parent
		}
		if node == root {
			return
		}
		node = node.NextSibling
	}
}

// restore puts right on the tree what the pass noted: it takes the tree the parser gave.
func (s *htmlScan) restore(root *html.Node) {
	s.restoreSuspects(root)
	s.comments.restore(root)
	s.restoreNewlines(root)
	s.restoreSpaces(root)
	// Only what the pass wrote is taken off again, and only where it wrote any.
	if s.ranked {
		unrankAttributes(root, s.marker, cellMarker(s.marker))
	}
	if s.cells {
		renameCells(root, cellMarker(s.marker))
	}
}

// restoreSuspects gives an `a` or a `font` of the tree that is an HTML element the order of the
// attributes its tag writes, where the pass left it alone: the tags and the elements come in the
// same order, and an element takes the first tag left whose attributes are its own. The work
// grows with the tree and with the attributes, not with their product: the tags stand by what
// their attributes say whatever their order.
func (s *htmlScan) restoreSuspects(root *html.Node) {
	if len(s.suspects) == 0 {
		return
	}
	queues := make(map[string][]int, len(s.suspects))
	for index, attrs := range s.suspects {
		signature := attributeSignature(attributeNames(attrs))
		queues[signature] = append(queues[signature], index)
	}
	next := 0
	walkHTML(root, func(node *html.Node) {
		if node.Type != html.ElementNode || node.Data != "a" && node.Data != "font" || len(node.Attr) < 2 {
			return
		}
		names := attributeNames(node.Attr)
		signature := attributeSignature(names)
		// The tags before the last one taken are not the element's.
		queue := queues[signature]
		for len(queue) > 0 && queue[0] < next {
			queue = queue[1:]
		}
		if len(queue) == 0 {
			queues[signature] = queue
			return
		}
		if node.Namespace == "" {
			node.Attr = inTheOrderOf(s.suspects[queue[0]], names, node.Attr)
		}
		next = queue[0] + 1
		queues[signature] = queue[1:]
	})
}

// attributeName tells an attribute from another by what it is to the tokenizer: its name in
// lower case and its value, each with its length in front, so that no two lists of them read
// the same whatever they hold.
func attributeName(attr html.Attribute) string {
	name := asciiLowercase(attr.Key)
	return strconv.Itoa(len(name)) + ":" + name + strconv.Itoa(len(attr.Val)) + ":" + attr.Val
}

// attributeNames gives each of attrs as [attributeName] has it.
func attributeNames(attrs []html.Attribute) []string {
	names := make([]string, len(attrs))
	for index, attr := range attrs {
		names[index] = attributeName(attr)
	}
	return names
}

// attributeSignature names what attributes say whatever their order.
func attributeSignature(names []string) string {
	sorted := append([]string(nil), names...)
	sort.Strings(sorted)
	return strings.Join(sorted, "")
}

// inTheOrderOf gives attrs in the order of written, which holds the same attributes: names are
// what [attributeNames] made of attrs.
func inTheOrderOf(written []html.Attribute, names []string, attrs []html.Attribute) []html.Attribute {
	places := make(map[string][]int, len(attrs))
	for index, name := range names {
		places[name] = append(places[name], index)
	}
	ordered := make([]html.Attribute, 0, len(written))
	for _, attr := range written {
		name := attributeName(attr)
		ordered = append(ordered, attrs[places[name][0]])
		places[name] = places[name][1:]
	}
	return ordered
}

// restoreNewlines gives a `pre` or `listing` back the newline the parser dropped from a text that
// was not the next token: the algorithm ignores that newline only right behind the start tag.
func (s *htmlScan) restoreNewlines(root *html.Node) {
	if len(s.newlines) == 0 {
		return
	}
	var blocks []*html.Node
	walkHTML(root, func(node *html.Node) {
		if node.Type == html.ElementNode && (node.Data == "pre" || node.Data == "listing") {
			blocks = append(blocks, node)
		}
	})
	// Every start tag is an element of the tree, in the order of the tags. Where that is not so,
	// the pass cannot tell which is which, and leaves the tree as the parser gave it.
	if len(blocks) != s.blocks {
		return
	}
	for _, dropped := range s.newlines {
		element := blocks[dropped.block]
		switch first := element.FirstChild; {
		case first != nil && first.Type == html.TextNode && strings.HasPrefix(first.Data, dropped.remainder):
			first.Data = "\n" + first.Data
		case dropped.remainder == "" && (first == nil || first.Type != html.TextNode):
			element.InsertBefore(&html.Node{Type: html.TextNode, Data: "\n"}, first)
		}
	}
}

// restoreSpaces gives back to a `noscript` in head the whitespace the parser put after it.
func (s *htmlScan) restoreSpaces(root *html.Node) {
	next := 0
	walkHTML(root, func(node *html.Node) {
		if next >= len(s.spaces) || node.Type != html.ElementNode || node.Data != "noscript" ||
			node.Parent == nil || node.Parent.Data != "head" {
			return
		}
		// The walk goes on below the noscript, so the whitespace is not visited twice.
		if space := node.NextSibling; space != nil && space.Type == html.TextNode && space.Data == s.spaces[next] {
			space.Parent.RemoveChild(space)
			node.AppendChild(space)
			next++
		}
	})
}

// renameCells gives the `td` the pass wrote for a `th` in a `caption` its name back.
func renameCells(root *html.Node, cell string) {
	walkHTML(root, func(node *html.Node) {
		if node.Type != html.ElementNode || node.Data != "td" {
			return
		}
		for index, attr := range node.Attr {
			if attr.Key == cell {
				node.Attr = append(node.Attr[:index:index], node.Attr[index+1:]...)
				node.Data = "th"
				break
			}
		}
	})
}

// formattingElement holds the elements whose attributes `golang.org/x/net/html` sorts, to compare
// formatting elements: the order the attributes are written in would be lost.
var formattingElement = map[string]bool{
	"a": true, "b": true, "big": true, "code": true, "em": true, "font": true, "i": true,
	"nobr": true, "s": true, "small": true, "strike": true, "strong": true, "tt": true, "u": true,
}

// breaksOutOfForeign holds the start tags that end SVG or MathML content, where the HTML rules
// hold again.
var breaksOutOfForeign = map[string]bool{
	"b": true, "big": true, "blockquote": true, "body": true, "br": true, "center": true,
	"code": true, "dd": true, "div": true, "dl": true, "dt": true, "em": true, "embed": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true, "head": true,
	"hr": true, "i": true, "img": true, "li": true, "listing": true, "menu": true, "meta": true,
	"nobr": true, "ol": true, "p": true, "pre": true, "ruby": true, "s": true, "small": true,
	"span": true, "strong": true, "strike": true, "sub": true, "sup": true, "table": true,
	"tt": true, "u": true, "ul": true, "var": true,
}

// integrationPoint holds the start tags that make the HTML rules hold for what they hold in SVG
// or MathML; `annotation-xml` is one by its `encoding` attribute only.
var integrationPoint = map[string]bool{
	"annotation-xml": true, "desc": true, "foreignobject": true, "mi": true, "mn": true,
	"mo": true, "ms": true, "mtext": true, "title": true,
}

// htmlIntegrationPoint tells whether the start tag is an integration point by what it writes:
// `annotation-xml` needs an `encoding` of HTML.
func htmlIntegrationPoint(tag string, attrs []html.Attribute) bool {
	if !integrationPoint[tag] {
		return false
	}
	if tag != "annotation-xml" {
		return true
	}
	for _, attr := range attrs {
		if attr.Key == "encoding" && (strings.EqualFold(attr.Val, "text/html") || strings.EqualFold(attr.Val, "application/xhtml+xml")) {
			return true
		}
	}
	return false
}

// fontBreakout are the attributes that make a `font` start tag break out of SVG or MathML.
var fontBreakout = [...]string{"color", "face", "size"}

// fontBreaksOut tells whether one of the attributes makes a `font` break out of SVG or MathML.
func fontBreaksOut(attrs []html.Attribute) bool {
	for _, attr := range attrs {
		if isFontBreakout(attr.Key) {
			return true
		}
	}
	return false
}

// isFontBreakout tells whether name is one of [fontBreakout].
func isFontBreakout(name string) bool {
	for _, breakout := range fontBreakout {
		if name == breakout {
			return true
		}
	}
	return false
}

// unrankAttributes takes the ranks off the attributes the pass ranked, which the parser kept in
// the order of the ranks, and the empty attributes a `font` was given to break out of SVG or
// MathML with. The ranks are the names that start with the marker, the one the document holds
// nowhere: cell names the `td` the pass wrote for a `th`.
func unrankAttributes(root *html.Node, marker, cell string) {
	walkHTML(root, func(node *html.Node) {
		if node.Type != html.ElementNode {
			return
		}
		ranked := 0
		for _, attr := range node.Attr {
			if strings.HasPrefix(attr.Key, marker) && attr.Key != cell {
				ranked++
			}
		}
		if ranked == 0 {
			return
		}
		// Every rank of the element has as many digits as the last one.
		width := len(marker) + len(strconv.Itoa(ranked-1))
		kept := make([]html.Attribute, 0, len(node.Attr))
		for _, attr := range node.Attr {
			switch {
			case strings.HasPrefix(attr.Key, marker) && attr.Key != cell:
				attr.Key = attr.Key[width:]
				kept = append(kept, attr)
			case node.Data == "font" && attr.Val == "" && isFontBreakout(attr.Key):
			default:
				kept = append(kept, attr)
			}
		}
		node.Attr = kept
	})
}

// rawComments is what the comments and the CDATA sections of a document say as they are written,
// each queued by the text the parser makes of it: it reads the character references of a comment,
// and of a CDATA section, where PHP's parser keeps both as they are written.
type rawComments struct {
	comments map[string][]string
	sections map[string][]string
}

// recordComment keeps what the comment token raw says, for the comment the parser makes of it.
func (r *rawComments) recordComment(raw []byte) {
	written := strings.ReplaceAll(convertNewlines(rawCommentData(raw)), "\x00", "\ufffd")
	if strings.Contains(written, "&") {
		r.keep(&r.comments, written)
	}
}

// recordSection keeps what the CDATA section token raw says, for the text the parser makes of it.
func (r *rawComments) recordSection(raw []byte) {
	written := strings.ReplaceAll(convertNewlines(rawSectionData(raw)), "\x00", "\ufffd")
	if strings.Contains(written, "&") {
		r.keep(&r.sections, written)
	}
}

// keep queues written for the reading the parser gives it, when that reading differs.
func (r *rawComments) keep(where *map[string][]string, written string) {
	if read := html.UnescapeString(written); read != written {
		if *where == nil {
			*where = map[string][]string{}
		}
		(*where)[read] = append((*where)[read], written)
	}
}

// restore gives every comment, and every CDATA section in SVG or MathML, what it says in the
// document: the first in document order takes the first that was recorded.
func (r rawComments) restore(root *html.Node) {
	switch {
	case root.Type == html.CommentNode:
		r.take(&r.comments, root)
	case root.Type == html.TextNode && root.Parent != nil && root.Parent.Namespace != "":
		// The parser reads a CDATA section only below an element of SVG or MathML.
		r.take(&r.sections, root)
	}
	for child := root.FirstChild; child != nil; child = child.NextSibling {
		r.restore(child)
	}
}

// take replaces the data of node by what was written for the first of its readings.
func (r rawComments) take(where *map[string][]string, node *html.Node) {
	if written := (*where)[node.Data]; len(written) > 0 {
		(*where)[node.Data] = written[1:]
		node.Data = written[0]
	}
}

// rawCommentData is the text of the comment token raw holds: between `<!--` and what ends the
// comment, or between `<!`, `<?` or `</` and `>` in a comment that is no real one.
func rawCommentData(raw []byte) string {
	text := string(raw)
	if !strings.HasPrefix(text, "<!--") {
		if len(text) < 2 {
			return ""
		}
		return strings.TrimSuffix(text[2:], ">")
	}
	start, end := len("<!--"), len(text)
	switch body := text[start:]; {
	case endsComment(body, "!>"):
		end -= len("--!>")
	case endsComment(body, ">"), body == ">", body == "->":
		// `-->`, or the abrupt end of an empty comment such as `<!-->`.
		end -= len("-->")
	case strings.HasSuffix(body, "--!"):
		end -= len("--!")
	case strings.HasSuffix(body, "--"):
		end -= len("--")
	case strings.HasSuffix(body, "-"):
		end--
	}
	if end < start {
		end = start
	}
	return text[start:end]
}

// endsComment tells whether body ends with closing, `>` or `!>`, behind two dashes or more.
func endsComment(body, closing string) bool {
	dashes, closed := strings.CutSuffix(body, closing)
	return closed && len(dashes)-len(strings.TrimRight(dashes, "-")) >= 2
}

// rawSectionData is the text of the CDATA section token raw holds, between `<![CDATA[` and
// `]]>`, or the end of the document.
func rawSectionData(raw []byte) string {
	return strings.TrimSuffix(string(raw[len("<![CDATA["):]), "]]>")
}

// convertNewlines is the parser's reading of line ends: a carriage return and a CRLF are one
// line feed.
func convertNewlines(text string) string {
	if !strings.Contains(text, "\r") {
		return text
	}
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}
