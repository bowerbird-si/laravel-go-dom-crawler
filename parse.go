// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT). See NOTICE.

package domcrawler

import (
	"bytes"
	"encoding/xml"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/encoding/ianaindex"
)

const (
	xmlNamespaceURI   = "http://www.w3.org/XML/1998/namespace"
	xmlnsNamespaceURI = "http://www.w3.org/2000/xmlns/"
)

var (
	metaCharsetRe = regexp.MustCompile(`(?i)(<meta[^>]+charset *= *["']?)([a-zA-Z0-9_.:-]+)`)
	xmlEncodingRe = regexp.MustCompile(`(?i)<\?xml[^>]+encoding\s*=\s*["']([^"']+)["']`)
)

func decodeToUTF8(content string, charset string) (string, string) {
	resolved := strings.TrimSpace(charset)
	if resolved == "" {
		if utf8.ValidString(content) {
			return content, "UTF-8"
		}
		resolved = "ISO-8859-1"
	}

	upper := strings.ToUpper(resolved)
	if upper == "UTF-8" || upper == "UTF8" {
		if utf8.ValidString(content) {
			return content, "UTF-8"
		}
		// Match HTML5 UTF-8 decoding with replacement characters for invalid bytes.
		return strings.ToValidUTF8(content, "\uFFFD"), "UTF-8"
	}

	enc := lookupEncoding(resolved)
	if enc == nil {
		if utf8.ValidString(content) {
			return content, "UTF-8"
		}
		dec, err := charmap.ISO8859_1.NewDecoder().String(content)
		if err != nil {
			return strings.ToValidUTF8(content, "\uFFFD"), "UTF-8"
		}
		return dec, "ISO-8859-1"
	}

	decoded, err := enc.NewDecoder().String(content)
	if err != nil {
		return strings.ToValidUTF8(content, "\uFFFD"), resolved
	}
	return decoded, resolved
}

func lookupEncoding(name string) encoding.Encoding {
	lower := strings.ToLower(strings.TrimSpace(name))
	switch lower {
	case "iso-8859-1", "iso_8859-1", "latin1", "latin-1", "l1":
		// PHP's iconv/mbstring treats ISO-8859-1 strictly (not windows-1252).
		return charmap.ISO8859_1
	}
	if enc, err := htmlindex.Get(name); err == nil && enc != nil {
		return enc
	}
	if enc, err := ianaindex.IANA.Encoding(name); err == nil && enc != nil {
		return enc
	}
	return nil
}

// parseHTML parses untrusted HTML5 into a DOM Document while enforcing limits.
// It never loads external DTDs or entities.
func parseHTML(content string, charset string, limits Limits) (*Document, error) {
	if len(content) > limits.MaxDocumentBytes {
		return nil, limitExceeded("HTML document size %d exceeds limit %d", len(content), limits.MaxDocumentBytes)
	}

	decoded, resolvedCharset := decodeToUTF8(content, charset)
	// Strip UTF-8 BOM if present so it does not become stray text.
	decoded = strings.TrimPrefix(decoded, "\uFEFF")

	rootHTML, err := html.Parse(strings.NewReader(decoded))
	if err != nil {
		return nil, err
	}

	doc := &Document{
		IsHTML:   true,
		Encoding: resolvedCharset,
	}
	docRoot := &Node{
		OwnerDocument: doc,
		Type:          DocumentNode,
		Name:          "#document",
	}
	doc.Root = docRoot

	type frame struct {
		src    *html.Node
		parent *Node
		depth  int
	}

	// Copy starting from documentElement (<html>), matching Symfony's copyFromHtml5ToDom.
	var htmlElem *html.Node
	for c := rootHTML.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			htmlElem = c
			break
		}
	}
	if htmlElem == nil {
		return doc, nil
	}

	nodeCount := 1
	stack := []frame{{src: htmlElem, parent: docRoot, depth: 1}}

	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		if f.depth > limits.MaxNestingDepth {
			return nil, limitExceeded("HTML nesting depth exceeds limit %d", limits.MaxNestingDepth)
		}

		src := f.src
		var dst *Node

		switch src.Type {
		case html.ElementNode:
			nodeCount++
			if nodeCount > limits.MaxNodes {
				return nil, limitExceeded("HTML node count exceeds limit %d", limits.MaxNodes)
			}
			prefix, local := splitQName(src.Data)
			attrs := make([]Attr, 0, len(src.Attr))
			for _, a := range src.Attr {
				name := a.Key
				attrPrefix := ""
				attrLocal := a.Key
				if a.Namespace != "" {
					attrPrefix = a.Namespace
					name = a.Namespace + ":" + a.Key
				} else if p, l := splitQName(a.Key); p != "" {
					attrPrefix = p
					attrLocal = l
				}
				attrs = append(attrs, Attr{
					Name:      name,
					Prefix:    attrPrefix,
					LocalName: attrLocal,
					Value:     a.Val,
				})
			}
			dst = &Node{
				OwnerDocument: doc,
				Type:          ElementNode,
				Name:          src.Data,
				Prefix:        prefix,
				LocalName:     local,
				// HTML_NO_DEFAULT_NS: HTML elements carry empty NamespaceURI, matching PHP.
				NamespaceURI: "",
				Attrs:        attrs,
			}
			f.parent.AppendChild(dst)
			if f.parent == docRoot && doc.DocumentElement == nil {
				doc.DocumentElement = dst
			}

			// Push children in reverse order so FirstChild is processed first.
			for c := src.LastChild; c != nil; c = c.PrevSibling {
				stack = append(stack, frame{src: c, parent: dst, depth: f.depth + 1})
			}

		case html.TextNode:
			nodeCount++
			if nodeCount > limits.MaxNodes {
				return nil, limitExceeded("HTML node count exceeds limit %d", limits.MaxNodes)
			}
			dst = &Node{
				OwnerDocument: doc,
				Type:          TextNode,
				Name:          "#text",
				Data:          src.Data,
			}
			f.parent.AppendChild(dst)

		case html.CommentNode:
			nodeCount++
			if nodeCount > limits.MaxNodes {
				return nil, limitExceeded("HTML node count exceeds limit %d", limits.MaxNodes)
			}
			dst = &Node{
				OwnerDocument: doc,
				Type:          CommentNode,
				Name:          "#comment",
				Data:          src.Data,
			}
			f.parent.AppendChild(dst)

		default:
			// Skip DoctypeNode, DocumentNode, RawNode.
		}
	}

	doc.assignOrder()
	return doc, nil
}

// parseXML parses untrusted XML safely with NO external entity loading and NO
// DTD expansion. It enforces document size, nesting depth, and node count limits.
func parseXML(content string, charset string, limits Limits) (*Document, error) {
	if len(content) > limits.MaxDocumentBytes {
		return nil, limitExceeded("XML document size %d exceeds limit %d", len(content), limits.MaxDocumentBytes)
	}

	// Match Symfony's Crawler::addXmlContent: remove the default namespace if
	// it is the only namespace so simple XPath queries work without prefixes.
	if !strings.Contains(content, "xmlns:") {
		content = strings.ReplaceAll(content, "xmlns", "ns")
	}

	doc := &Document{
		IsHTML:   false,
		Encoding: charset,
	}
	docRoot := &Node{
		OwnerDocument: doc,
		Type:          DocumentNode,
		Name:          "#document",
	}
	doc.Root = docRoot

	if strings.TrimSpace(content) == "" {
		return doc, nil
	}

	// If XML declaration specifies an encoding, decode to UTF-8 first.
	effectiveCharset := charset
	if m := xmlEncodingRe.FindStringSubmatch(content); m != nil {
		effectiveCharset = m[1]
	}
	decoded, resolvedCharset := decodeToUTF8(content, effectiveCharset)
	doc.Encoding = resolvedCharset
	decoded = strings.TrimPrefix(decoded, "\uFEFF")

	dec := xml.NewDecoder(strings.NewReader(decoded))
	dec.Strict = true
	// Never resolve external or DTD entities.
	dec.Entity = nil
	// Accept any encoding declaration in the header since we already decoded to UTF-8.
	dec.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) {
		return input, nil
	}

	type nsScope struct {
		defaultNS string
		prefixes  map[string]string
	}
	scopes := []nsScope{{prefixes: map[string]string{"xml": xmlNamespaceURI}}}
	lookupNS := func(prefix string) string {
		for i := len(scopes) - 1; i >= 0; i-- {
			if prefix == "" {
				if scopes[i].defaultNS != "" {
					return scopes[i].defaultNS
				}
			} else if uri, ok := scopes[i].prefixes[prefix]; ok {
				return uri
			}
		}
		return ""
	}

	nodeCount := 1
	current := docRoot
	depth := 0

	for {
		tok, err := dec.RawToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			// Match libxml2/Symfony addXmlContent: malformed XML yields an empty document
			// without crashing, while security limit violations still return an error.
			doc.Root = &Node{OwnerDocument: doc, Type: DocumentNode, Name: "#document"}
			doc.DocumentElement = nil
			return doc, nil
		}

		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth > limits.MaxNestingDepth {
				return nil, limitExceeded("XML nesting depth exceeds limit %d", limits.MaxNestingDepth)
			}
			nodeCount++
			if nodeCount > limits.MaxNodes {
				return nil, limitExceeded("XML node count exceeds limit %d", limits.MaxNodes)
			}

			// Push namespace scope for this element.
			scope := nsScope{
				defaultNS: scopes[len(scopes)-1].defaultNS,
			}
			for _, a := range t.Attr {
				if a.Name.Space == "" && a.Name.Local == "xmlns" {
					scope.defaultNS = a.Value
				} else if a.Name.Space == "xmlns" {
					if scope.prefixes == nil {
						scope.prefixes = make(map[string]string)
					}
					scope.prefixes[a.Name.Local] = a.Value
				}
			}
			scopes = append(scopes, scope)

			qname := t.Name.Local
			if t.Name.Space != "" {
				qname = t.Name.Space + ":" + t.Name.Local
			}
			elemNS := lookupNS(t.Name.Space)

			attrs := make([]Attr, 0, len(t.Attr))
			for _, a := range t.Attr {
				aName := a.Name.Local
				aPrefix := a.Name.Space
				aNS := ""
				if aPrefix != "" {
					aName = aPrefix + ":" + a.Name.Local
					if aPrefix == "xmlns" {
						aNS = xmlnsNamespaceURI
					} else {
						aNS = lookupNS(aPrefix)
					}
				} else if a.Name.Local == "xmlns" {
					aNS = xmlnsNamespaceURI
				}
				attrs = append(attrs, Attr{
					Name:         aName,
					Prefix:       aPrefix,
					LocalName:    a.Name.Local,
					NamespaceURI: aNS,
					Value:        a.Value,
				})
			}

			elem := &Node{
				OwnerDocument: doc,
				Type:          ElementNode,
				Name:          qname,
				Prefix:        t.Name.Space,
				LocalName:     t.Name.Local,
				NamespaceURI:  elemNS,
				Attrs:         attrs,
			}
			current.AppendChild(elem)
			if current == docRoot && doc.DocumentElement == nil {
				doc.DocumentElement = elem
			}
			current = elem

		case xml.EndElement:
			if depth > 0 {
				depth--
			}
			if len(scopes) > 1 {
				scopes = scopes[:len(scopes)-1]
			}
			if current.Parent != nil {
				current = current.Parent
			}

		case xml.CharData:
			if current == docRoot {
				// Ignore whitespace outside the root element.
				if len(bytes.TrimSpace(t)) == 0 {
					continue
				}
			}
			nodeCount++
			if nodeCount > limits.MaxNodes {
				return nil, limitExceeded("XML node count exceeds limit %d", limits.MaxNodes)
			}
			// Merge adjacent text nodes (for example CDATA next to text) or keep separate?
			// Keeping separate matches DOM; TextContent concatenates cleanly.
			txt := &Node{
				OwnerDocument: doc,
				Type:          TextNode,
				Name:          "#text",
				Data:          string(t),
			}
			current.AppendChild(txt)

		case xml.Comment:
			nodeCount++
			if nodeCount > limits.MaxNodes {
				return nil, limitExceeded("XML node count exceeds limit %d", limits.MaxNodes)
			}
			comment := &Node{
				OwnerDocument: doc,
				Type:          CommentNode,
				Name:          "#comment",
				Data:          string(t),
			}
			current.AppendChild(comment)

		case xml.ProcInst:
			if strings.EqualFold(t.Target, "xml") {
				continue
			}
			nodeCount++
			if nodeCount > limits.MaxNodes {
				return nil, limitExceeded("XML node count exceeds limit %d", limits.MaxNodes)
			}
			pi := &Node{
				OwnerDocument: doc,
				Type:          ProcessingInstructionNode,
				Name:          t.Target,
				Data:          strings.TrimSpace(string(t.Inst)),
			}
			current.AppendChild(pi)

		case xml.Directive:
			// Never load DTDs or expand ENTITY declarations.
		}
	}

	doc.assignOrder()
	return doc, nil
}
