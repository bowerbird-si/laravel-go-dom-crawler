// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT); the tree is laid out as libxml2 keeps
// it for `DOMDocument::loadXML()`. See NOTICE.

package domcrawler

import (
	"encoding/xml"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// parseXML reads XML content into a [Document] with DTD declarations and external entities
// refused, and its node count and nesting depth bounded. Blank input gives an empty document.
func parseXML(content string, limits Limits) (*Document, error) {
	if len(content) > limits.MaxDocumentBytes {
		return nil, limitExceeded("max_document_bytes", limits.MaxDocumentBytes)
	}
	// Crawler::addXmlContent: blank input yields an empty XML document.
	if phpTrim(content) == "" {
		return newDocument(false, limits), nil
	}
	// Crawler::addXmlContent: remove the default namespace if it is the only namespace, so simple
	// XPath queries work without prefixes.
	effective := strings.TrimPrefix(content, "\uFEFF")
	if !strings.Contains(effective, "xmlns:") {
		effective = strings.ReplaceAll(effective, "xmlns", "ns")
	}
	doc, err := parseXMLDocument(effective, limits)
	if err != nil {
		return nil, err
	}
	// libxml2 records the encoding the declaration names as the document's encoding, and
	// saveHTML() then writes characters beyond ASCII as they are; without one it writes them as
	// `&#xHH;`.
	_, declared := declaredEncoding([]byte(content))
	doc.numericCharRefs = !declared
	if err := doc.finalize(); err != nil {
		return nil, err
	}
	return doc, nil
}

// newDocument is an empty document, without a document element.
func newDocument(isHTML bool, limits Limits) *Document {
	doc := &Document{IsHTML: isHTML, limits: limits}
	doc.Root = &Node{OwnerDocument: doc, Type: DocumentNode, Name: "#document"}
	return doc
}

// parseXMLDocument reads well-formed XML text into a [Document], as libxml2 reads it for
// `DOMDocument::loadXML()`. A DTD, a namespace prefix the document never declares and text
// outside the document element fail it, where PHP reads the first two.
func parseXMLDocument(input string, limits Limits) (*Document, error) {
	doc := newDocument(false, limits)
	dec := xml.NewDecoder(strings.NewReader(input))
	dec.Strict = true
	// The text is decoded already, whatever the declaration names.
	dec.CharsetReader = func(_ string, reader io.Reader) (io.Reader, error) { return reader, nil }

	// nodes counts what the document holds, its root included; the limit stops the count.
	nodes := 1
	room := func() error {
		if nodes >= limits.MaxNodes {
			return limitExceeded("max_nodes", limits.MaxNodes)
		}
		nodes++
		return nil
	}

	current := doc.Root
	open := 0
	started := 0
	for {
		start := dec.InputOffset()
		tok, err := dec.RawToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, xmlParse("%s", err)
		}
		end := dec.InputOffset()
		switch t := tok.(type) {
		case xml.StartElement:
			if started > 0 && open == 0 {
				return nil, xmlParse("Extra content at the end of the document.")
			}
			if err := room(); err != nil {
				return nil, err
			}
			// The start tag ends where the token does, and no `<` stands inside it.
			at := strings.LastIndexByte(input[:end], '<')
			el, err := xmlElement(input, at, doc, current, input[at:end])
			if err != nil {
				return nil, err
			}
			current.AppendChild(el)
			if current == doc.Root {
				doc.DocumentElement = el
			}
			current = el
			open++
			started++
		case xml.EndElement:
			if open == 0 || current.Name != qualifiedName(t.Name) {
				return nil, xmlParse("Opening and ending tag mismatch: %s.", current.Name)
			}
			current = current.Parent
			open--
		case xml.CharData:
			if open == 0 {
				// Blanks between the declarations and the document element, and after it, are no node.
				if strings.Trim(string(t), " \t\r\n") != "" {
					return nil, xmlParse("Extra content at the end of the document.")
				}
				continue
			}
			if err := checkCharacterData(input[start:end]); err != nil {
				return nil, err
			}
			for _, node := range characterDataNodes(input[start:end]) {
				if err := room(); err != nil {
					return nil, err
				}
				node.OwnerDocument = doc
				current.AppendChild(&node)
			}
		case xml.Comment:
			if err := room(); err != nil {
				return nil, err
			}
			current.AppendChild(&Node{OwnerDocument: doc, Type: CommentNode, Name: "#comment", Data: string(t)})
		case xml.ProcInst:
			// The declaration is no node; a target `xml` anywhere else is reserved, and no
			// valid instruction.
			if asciiEqualFoldString(t.Target, "xml") {
				if start == 0 {
					continue
				}
				return nil, xmlParse("Unexpected XML declaration.")
			}
			if err := room(); err != nil {
				return nil, err
			}
			current.AppendChild(&Node{
				OwnerDocument: doc,
				Type:          ProcessingInstructionNode,
				Name:          t.Target,
				Data:          strings.TrimLeft(string(t.Inst), " \t\r\n"),
			})
		case xml.Directive:
			// A DTD is never read: its entities are not expanded, and nothing is fetched.
			return nil, xmlParse("A DTD is not allowed.")
		}
	}
	if open > 0 {
		return nil, xmlParse("Premature end of data in tag %s.", current.Name)
	}
	if started == 0 {
		return nil, xmlParse("Start tag expected.")
	}
	return doc, nil
}

func qualifiedName(name xml.Name) string {
	if name.Space != "" {
		return name.Space + ":" + name.Local
	}
	return name.Local
}

// checkCharacterData refuses `]]>` in character data, which XML keeps for the end of a section.
func checkCharacterData(src string) error {
	if strings.HasPrefix(src, "<![CDATA[") {
		return nil
	}
	if strings.Contains(src, "]]>") {
		return xmlParse("Sequence ']]>' not allowed in content.")
	}
	return nil
}

// writtenAttr is an attribute of a start tag as written: its name and the text between its quotes.
type writtenAttr struct {
	name  string
	value string
	// at is where the name stands in the start tag.
	at int
}

// xmlnsNamespaceURI is the namespace of the `xmlns` prefix, which no document may declare.
const xmlnsNamespaceURI = "http://www.w3.org/2000/xmlns/"

// xmlElement is the element a start tag writes, as libxml2 keeps it: its name, its attributes and
// its namespace declarations, each namespace read from the declarations in scope, which are those
// of the parent followed by the element's own.
//
// The tag starts at offset at of input, and parent is the element or the document it will be
// linked to. What XML Namespaces forbids on it is refused with the position, as the Rust port's
// reader refuses it, where libxml2 reads on.
func xmlElement(input string, at int, doc *Document, parent *Node, tag string) (*Node, error) {
	name, written := startTag(tag)
	// readerPos is where an offset in the tag stands in the document, as the reader reports it.
	// It is read for an error alone: it counts the document up to the offset.
	readerPos := func(offset int) string {
		line, column := textPos(input, at+offset)
		return strconv.Itoa(line) + ":" + strconv.Itoa(column)
	}
	if _, prefix, _ := splitName(name); prefix == "xmlns" {
		return nil, xmlParse("the 'xmlns' prefix is used at %s, but it must not be", readerPos(1))
	}
	var own []NsDecl
	var unbound []string
	// declared is what the element declares, each prefix once, with the URI it gives it: an
	// empty one included, which binds the prefix to no namespace on this element.
	declared := map[string]string{}
	for i := range written {
		attr := &written[i]
		isDeclaration, isDefault, prefix := declaresNamespace(attr.name)
		if !isDeclaration {
			continue
		}
		uri := attributeValue(attr.value)
		switch {
		case uri == xmlnsNamespaceURI:
			return nil, xmlParse("the 'xmlns' URI is used at %s, but it must not be declared", readerPos(attr.at))
		case !isDefault && prefix == "xml" && uri != xmlNamespaceURI:
			return nil, xmlParse("'xml' namespace prefix mapped to wrong URI at %s", readerPos(attr.at))
		case (isDefault || prefix != "xml") && uri == xmlNamespaceURI:
			return nil, xmlParse("the 'xml' namespace URI is used for not 'xml' prefix at %s", readerPos(attr.at))
		}
		if _, again := declared[prefix]; again {
			if isDefault {
				return nil, xmlParse("the default namespace at %s is already defined", readerPos(attr.at))
			}
			return nil, xmlParse("namespace '%s' at %s is already defined", prefix, readerPos(attr.at))
		}
		declared[prefix] = uri
		// A declaration with a prefix and no URI declares nothing: libxml2 drops it, as it does
		// `xmlns:xml`, whose prefix is bound on its own. `xmlns=""` ends the default namespace,
		// and libxml2 keeps the declaration.
		if !isDefault && prefix == "xml" {
			continue
		}
		if !isDefault && uri == "" {
			unbound = append(unbound, prefix)
			continue
		}
		own = append(own, NsDecl{Prefix: prefix, URI: uri})
	}

	el := &Node{OwnerDocument: doc, Type: ElementNode, Name: name, NsDecls: own, unbound: unbound, LocalName: name}
	// An element that declares many namespaces keeps them as a map too, so that a lookup
	// below it does not read them all.
	if len(declared) > manyNamespaces {
		el.declaredURIs = declared
	}
	// The scope is read from the element up, the nearest declaration first: what each element
	// declares is all it takes along.
	namespaceOf := func(prefix string) (string, bool) {
		if uri, ok := namespaceInScopeOn(el, parent, prefix); ok || prefix != "xml" {
			return uri, ok
		}
		return xmlNamespaceURI, true
	}
	// readerNamespace is the namespace the reader gives a prefix on this element: what the
	// element declares, else what encloses it.
	readerNamespace := func(prefix string) string {
		if uri, ok := declared[prefix]; ok {
			return uri
		}
		uri, _ := namespaceOf(prefix)
		return uri
	}
	// boundPrefix is the namespace of a prefix as libxml2 keeps it, or an error where the reader
	// finds none; at is where the prefixed name stands in the start tag.
	boundPrefix := func(prefix string, at int) (string, error) {
		if uri, ok := namespaceOf(prefix); ok && uri != "" {
			return uri, nil
		}
		if boundToNothing(el, parent, prefix) {
			return "", nil
		}
		return "", xmlParse("an unknown namespace prefix '%s' at %s", prefix, readerPos(at))
	}

	if hasPrefix, prefix, local := splitName(name); hasPrefix {
		el.Prefix, el.LocalName = prefix, local
		uri, err := boundPrefix(prefix, 1)
		if err != nil {
			return nil, err
		}
		el.NamespaceURI = uri
	} else if uri, _ := namespaceOf(""); uri != "" {
		// An element without a prefix is in the default namespace in scope, where there is one.
		el.NamespaceURI = uri
	}
	// Two attributes are the same to the reader when their namespace and local name are.
	seen := map[[2]string]bool{}
	for i := range written {
		attr := &written[i]
		if isDeclaration, _, _ := declaresNamespace(attr.name); isDeclaration {
			continue
		}
		copied := Attr{Name: attr.name, LocalName: attr.name, Value: attributeValue(attr.value)}
		expanded := [2]string{"", copied.LocalName}
		if hasPrefix, prefix, local := splitName(attr.name); hasPrefix {
			copied.Prefix, copied.LocalName = prefix, local
			expanded = [2]string{"", local}
			// An attribute without a prefix has no namespace, whatever the default one in scope.
			if prefix == "xml" {
				copied.NamespaceURI = xmlNamespaceURI
				expanded[0] = xmlNamespaceURI
			} else {
				uri, err := boundPrefix(prefix, attr.at)
				if err != nil {
					return nil, err
				}
				copied.NamespaceURI = uri
				expanded[0] = readerNamespace(prefix)
			}
		}
		if seen[expanded] {
			return nil, xmlParse("attribute '%s' at %s is already defined", copied.LocalName, readerPos(attr.at))
		}
		seen[expanded] = true
		el.Attrs = append(el.Attrs, copied)
	}
	return el, nil
}

// manyNamespaces is how many namespaces an element declares before they are kept as a map as
// well as in its lists.
const manyNamespaces = 8

// ownDeclaration is what the element declares for prefix: the URI, an empty one for `xmlns=""`
// and for a prefix declared with no URI.
func (n *Node) ownDeclaration(prefix string) (uri string, declared bool) {
	if n.declaredURIs != nil {
		uri, declared = n.declaredURIs[prefix]
		return uri, declared
	}
	for i := len(n.NsDecls) - 1; i >= 0; i-- {
		if n.NsDecls[i].Prefix == prefix {
			return n.NsDecls[i].URI, true
		}
	}
	for _, unboundPrefix := range n.unbound {
		if unboundPrefix == prefix {
			return "", true
		}
	}
	return "", false
}

// namespaceInScopeOn is what the namespaces in scope bind prefix to on el, which is not linked
// to parent yet: the nearest declaration of it, el's own first. A prefix declared with no URI
// declares nothing there, as libxml2 drops it, and `xmlns=""` ends the default namespace.
func namespaceInScopeOn(el, parent *Node, prefix string) (string, bool) {
	for n := el; n != nil; n = elementAbove(el, parent, n) {
		if uri, declared := n.ownDeclaration(prefix); declared && (uri != "" || prefix == "") {
			return uri, true
		}
	}
	return "", false
}

// boundToNothing tells whether the reader finds prefix bound to no namespace on el, which is not
// linked to parent yet: el, or the nearest element above it, declares it with no URI.
func boundToNothing(el, parent *Node, prefix string) bool {
	for n := el; n != nil; n = elementAbove(el, parent, n) {
		if uri, declared := n.ownDeclaration(prefix); declared {
			return uri == ""
		}
	}
	return false
}

// elementAbove is the next element up from n on the way from el, which is not linked to its
// parent yet: parent after el, and the parent of any other.
func elementAbove(el, parent, n *Node) *Node {
	if n == el {
		return parent
	}
	return n.Parent
}

// textPos is the line and column of the byte at offset in text, as the Rust port's reader counts
// them for its errors: lines from 1 at each line feed, columns in characters from 1.
func textPos(text string, offset int) (line, column int) {
	if offset > len(text) {
		offset = len(text)
	}
	line, column = 1, 1
	for i := 0; i < offset; i++ {
		switch {
		case text[i] == '\n':
			line, column = line+1, 1
		case text[i] < utf8.RuneSelf || text[i] >= 0xC0:
			column++
		}
	}
	return line, column
}

// startTag reads the name of a start tag and its attributes in the order it writes them.
func startTag(tag string) (string, []writtenAttr) {
	i := 1
	for i < len(tag) && !isXMLBlank(tag[i]) && tag[i] != '>' && tag[i] != '/' {
		i++
	}
	name := tag[1:i]
	var attrs []writtenAttr
	for {
		for i < len(tag) && isXMLBlank(tag[i]) {
			i++
		}
		if i >= len(tag) || tag[i] == '>' || tag[i] == '/' {
			break
		}
		nameStart := i
		for i < len(tag) && !isXMLBlank(tag[i]) && tag[i] != '=' {
			i++
		}
		attrName := tag[nameStart:i]
		for i < len(tag) && isXMLBlank(tag[i]) {
			i++
		}
		if i >= len(tag) || tag[i] != '=' {
			break
		}
		i++
		for i < len(tag) && isXMLBlank(tag[i]) {
			i++
		}
		if i >= len(tag) || tag[i] != '"' && tag[i] != '\'' {
			break
		}
		quote := tag[i]
		i++
		valueStart := i
		for i < len(tag) && tag[i] != quote {
			i++
		}
		attrs = append(attrs, writtenAttr{name: attrName, value: tag[valueStart:i], at: nameStart})
		i++
	}
	return name, attrs
}

// declaresNamespace tells whether an attribute of that name declares a namespace: then isDefault
// says it is `xmlns`, and prefix is what `xmlns:prefix` declares.
func declaresNamespace(name string) (declared, isDefault bool, prefix string) {
	rest, ok := strings.CutPrefix(name, "xmlns")
	if !ok {
		return false, false, ""
	}
	if rest == "" {
		return true, true, ""
	}
	if prefix, ok := strings.CutPrefix(rest, ":"); ok {
		return true, false, prefix
	}
	return false, false, ""
}

// splitName splits a qualified name at its first colon.
func splitName(name string) (hasPrefix bool, prefix, local string) {
	if i := strings.IndexByte(name, ':'); i >= 0 {
		return true, name[:i], name[i+1:]
	}
	return false, "", name
}

// attributeValue is the value of an attribute as an XML reader normalizes it: its references
// replaced, and a blank that is not one read as a space.
func attributeValue(raw string) string {
	var out strings.Builder
	out.Grow(len(raw))
	rest := raw
	for {
		at := strings.IndexAny(rest, "&\t\n\r")
		if at < 0 {
			break
		}
		out.WriteString(rest[:at])
		after := rest[at:]
		if after[0] == '&' {
			if semi := strings.IndexByte(after[1:], ';'); semi >= 0 {
				pushReference(after[1:1+semi], &out)
				rest = after[semi+2:]
				continue
			}
		}
		// A CRLF is one line end, so one blank.
		out.WriteByte(' ')
		if crlf, ok := strings.CutPrefix(after, "\r\n"); ok {
			rest = crlf
		} else {
			rest = after[1:]
		}
	}
	out.WriteString(rest)
	return out.String()
}

// characterDataNodes splits what a character data token holds in the source into the nodes
// libxml2 makes of it: the text as a text node, or a CDATA section as a node of its own.
func characterDataNodes(src string) []Node {
	const open = "<![CDATA["
	var nodes []Node
	at := 0
	for at < len(src) {
		rest := src[at:]
		if after, ok := strings.CutPrefix(rest, open); ok {
			content := after
			closed := false
			if close := strings.Index(after, "]]>"); close >= 0 {
				content, closed = after[:close], true
			}
			nodes = append(nodes, Node{Type: CDATASectionNode, Name: "#cdata-section", Data: lineEnds(content)})
			at += len(open) + len(content)
			if closed {
				at += len("]]>")
			}
			continue
		}
		stop := strings.Index(rest, open)
		if stop < 0 {
			stop = len(rest)
		}
		if stop > 0 {
			nodes = append(nodes, Node{Type: TextNode, Name: "#text", Data: characterReferences(lineEnds(rest[:stop]))})
		}
		at += stop
	}
	return nodes
}

// lineEnds reads a carriage return and a CRLF as one line feed, as an XML reader normalizes line
// ends.
func lineEnds(text string) string {
	if !strings.Contains(text, "\r") {
		return text
	}
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

// characterReferences reads the character data of text, with its references replaced.
func characterReferences(text string) string {
	if !strings.Contains(text, "&") {
		return text
	}
	var out strings.Builder
	out.Grow(len(text))
	rest := text
	for {
		at := strings.IndexByte(rest, '&')
		if at < 0 {
			break
		}
		out.WriteString(rest[:at])
		after := rest[at+1:]
		semi := strings.IndexByte(after, ';')
		if semi < 0 {
			break
		}
		pushReference(after[:semi], &out)
		rest = after[semi+1:]
	}
	out.WriteString(rest)
	return out.String()
}

// pushReference appends what the reference between `&` and `;` names: the five entities and the
// character references, the only ones a document without a DTD has. Anything else is written back
// as it was.
func pushReference(name string, out *strings.Builder) {
	var character rune
	var ok bool
	switch name {
	case "lt":
		character, ok = '<', true
	case "gt":
		character, ok = '>', true
	case "amp":
		character, ok = '&', true
	case "quot":
		character, ok = '"', true
	case "apos":
		character, ok = '\'', true
	default:
		digits := ""
		base := 10
		switch {
		case strings.HasPrefix(name, "#x"), strings.HasPrefix(name, "#X"):
			digits, base = name[2:], 16
		case len(name) > 1 && name[0] == '#':
			digits = name[1:]
		}
		if digits != "" {
			if value, err := strconv.ParseUint(digits, base, 32); err == nil {
				character, ok = rune(value), isXMLChar(rune(value))
			}
		}
	}
	if ok {
		out.WriteRune(character)
		return
	}
	out.WriteByte('&')
	out.WriteString(name)
	out.WriteByte(';')
}

// isXMLChar tells whether c is an XML 1.0 character a reference may name.
func isXMLChar(c rune) bool {
	return c == 0x9 || c == 0xA || c == 0xD || c >= 0x20 && c <= 0xD7FF || c >= 0xE000 && c <= 0xFFFD || c >= 0x10000 && c <= 0x10FFFF
}
