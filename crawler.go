// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT). See NOTICE.

package domcrawler

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/bowerbird-si/laravel-go-dom-crawler/cssselector"
)

// Option configures a [Crawler].
type Option func(*crawlerOptions)

type crawlerOptions struct {
	uri      string
	baseHref string
	charset  string
	limits   Limits
}

// WithURI sets the document URI on a [Crawler].
func WithURI(uri string) Option {
	return func(o *crawlerOptions) {
		o.uri = uri
	}
}

// WithBaseHref sets the base href used for resolving relative URLs.
func WithBaseHref(baseHref string) Option {
	return func(o *crawlerOptions) {
		o.baseHref = baseHref
	}
}

// WithCharset sets the character encoding used when loading HTML or XML content.
func WithCharset(charset string) Option {
	return func(o *crawlerOptions) {
		o.charset = charset
	}
}

// WithLimits sets document, selector, and XPath resource bounds.
func WithLimits(limits Limits) Option {
	return func(o *crawlerOptions) {
		o.limits = limits
	}
}

// EvaluateResult holds the result of [Crawler.Evaluate], which may evaluate to
// either a sub-crawler of matched nodes or a slice of scalar values (bool,
// float64, or string), matching Symfony's Crawler::evaluate().
type EvaluateResult struct {
	// Crawler is non-nil when the XPath expression evaluated to node-sets.
	Crawler *Crawler
	// Values holds scalar results (bool, float64, string) per context node when
	// the XPath expression evaluated to a non-node-set type.
	Values []any
}

// IsCrawler reports whether the evaluation returned a node-set [Crawler].
func (r EvaluateResult) IsCrawler() bool { return r.Crawler != nil }

// Crawler navigates and queries a list of HTML or XML DOM nodes, matching
// Symfony's Symfony\Component\DomCrawler\Crawler.
type Crawler struct {
	defaultNamespacePrefix string
	namespaces             map[string]string
	cachedNamespaces       map[string]cachedNS
	uri                    string
	baseHref               string
	document               *Document
	nodes                  []*Node
	nodeIDs                map[*Node]struct{}
	isHTML                 bool
	limits                 Limits
}

type cachedNS struct {
	uri string
	ok  bool
}

// New creates an empty Crawler configured with opts.
func New(opts ...Option) (*Crawler, error) {
	var cfg crawlerOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	limits, err := cfg.limits.normalized()
	if err != nil {
		return nil, err
	}
	baseHref := cfg.baseHref
	if baseHref == "" {
		baseHref = cfg.uri
	}
	return &Crawler{
		defaultNamespacePrefix: "default",
		namespaces:             make(map[string]string),
		cachedNamespaces:       make(map[string]cachedNS),
		uri:                    cfg.uri,
		baseHref:               baseHref,
		nodeIDs:                make(map[*Node]struct{}),
		isHTML:                 true,
		limits:                 limits,
	}, nil
}

// NewFromHTML parses an HTML document and returns a Crawler positioned at its
// document element, matching new Crawler($html, $uri, $baseHref).
func NewFromHTML(htmlContent string, opts ...Option) (*Crawler, error) {
	var cfg crawlerOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	c, err := New(opts...)
	if err != nil {
		return nil, err
	}
	if cfg.charset != "" {
		err = c.AddHTMLContent(htmlContent, cfg.charset)
	} else {
		err = c.AddContent(htmlContent, "text/html")
	}
	if err != nil {
		return nil, err
	}
	return c, nil
}

// NewFromXML parses an XML document safely (no external entities or DTD
// loading) and returns a Crawler positioned at its document element.
func NewFromXML(xmlContent string, opts ...Option) (*Crawler, error) {
	var cfg crawlerOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	c, err := New(opts...)
	if err != nil {
		return nil, err
	}
	charset := cfg.charset
	if charset == "" {
		charset = "UTF-8"
	}
	if err := c.AddXMLContent(xmlContent, charset); err != nil {
		return nil, err
	}
	return c, nil
}

// NewFromContent parses HTML or XML content automatically based on contentType
// (or leading "<?xml" when contentType is empty), matching Symfony's
// Crawler::addContent().
func NewFromContent(content, contentType string, opts ...Option) (*Crawler, error) {
	c, err := New(opts...)
	if err != nil {
		return nil, err
	}
	if err := c.AddContent(content, contentType); err != nil {
		return nil, err
	}
	return c, nil
}

// URI returns the current document URI.
func (c *Crawler) URI() string { return c.uri }

// BaseHref returns the current base href used for relative URI resolution.
func (c *Crawler) BaseHref() string { return c.baseHref }

// IsHTML reports whether the crawler holds HTML (true) or XML (false).
func (c *Crawler) IsHTML() bool { return c.isHTML }

// Count returns the number of nodes in the current selection.
func (c *Crawler) Count() int { return len(c.nodes) }

// Node returns the node at position, or nil if out of range (Symfony's getNode()).
func (c *Crawler) Node(position int) *Node {
	if position < 0 || position >= len(c.nodes) {
		return nil
	}
	return c.nodes[position]
}

// Nodes returns a shallow copy of the current node slice.
func (c *Crawler) Nodes() []*Node {
	return slices.Clone(c.nodes)
}

// Clear removes all nodes and resets the document reference.
func (c *Crawler) Clear() {
	c.nodes = nil
	c.nodeIDs = make(map[*Node]struct{})
	c.document = nil
	c.cachedNamespaces = make(map[string]cachedNS)
}

var contentTypeXMLHTMLRe = regexp.MustCompile(`(?i)(x|ht)ml`)

// AddContent adds HTML or XML content based on contentType, matching Symfony's
// Crawler::addContent($content, $type).
func (c *Crawler) AddContent(content, contentType string) error {
	if contentType == "" {
		if strings.HasPrefix(content, "<?xml") {
			contentType = "application/xml"
		} else {
			contentType = "text/html"
		}
	}

	m := contentTypeXMLHTMLRe.FindStringSubmatch(contentType)
	if m == nil {
		return nil
	}

	charset := "ISO-8859-1"
	if utf8.ValidString(content) {
		charset = "UTF-8"
	}

	// Mirror Symfony's <meta charset=...> sniffing.
	if loc := metaCharsetRe.FindStringSubmatchIndex(content); loc != nil {
		candidate := content[loc[4]:loc[5]]
		if lookupEncoding(candidate) != nil || strings.EqualFold(candidate, "utf-8") || strings.EqualFold(candidate, "utf8") {
			charset = candidate
		}
	}

	if strings.EqualFold(m[1], "x") {
		return c.AddXMLContent(content, charset)
	}
	return c.AddHTMLContent(content, charset)
}

// AddHTMLContent parses HTML5 content and attaches its document element,
// resolving any <base href> tag, matching Symfony's Crawler::addHtmlContent().
func (c *Crawler) AddHTMLContent(content string, charset ...string) error {
	cs := "UTF-8"
	if len(charset) > 0 && charset[0] != "" {
		cs = charset[0]
	}
	doc, err := parseHTML(content, cs, c.limits)
	if err != nil {
		return err
	}
	if err := c.AddDocument(doc); err != nil {
		return err
	}

	// Resolve <base href="..."> if present.
	baseCrawler, err := c.filterRelativeXPath("descendant-or-self::base")
	if err == nil {
		hrefs := baseCrawler.ExtractOne("href")
		if len(hrefs) > 0 && hrefs[0] != "" {
			baseHref := hrefs[0]
			if c.baseHref != "" {
				linkEl := doc.CreateElement("a")
				linkEl.SetAttribute("href", baseHref)
				if link, lerr := NewLink(linkEl, c.baseHref, "GET"); lerr == nil {
					if resolved, rerr := link.URI(); rerr == nil {
						c.baseHref = resolved
					}
				}
			} else {
				c.baseHref = baseHref
			}
		}
	}
	return nil
}

// AddXMLContent parses XML content safely (no DTD loading or external entity
// expansion) and attaches its document element, matching Symfony's
// Crawler::addXmlContent().
func (c *Crawler) AddXMLContent(content string, charset ...string) error {
	cs := "UTF-8"
	if len(charset) > 0 && charset[0] != "" {
		cs = charset[0]
	}
	doc, err := parseXML(content, cs, c.limits)
	if err != nil {
		return err
	}
	if err := c.AddDocument(doc); err != nil {
		return err
	}
	c.isHTML = false
	return nil
}

// AddDocument adds the document's root element to the crawler.
func (c *Crawler) AddDocument(doc *Document) error {
	if doc != nil && doc.DocumentElement != nil {
		return c.AddNode(doc.DocumentElement)
	}
	return nil
}

// AddNodes adds a slice of DOM nodes to the crawler (ignoring duplicates).
func (c *Crawler) AddNodes(nodes []*Node) error {
	for _, n := range nodes {
		if err := c.AddNode(n); err != nil {
			return err
		}
	}
	return nil
}

// AddNode adds a single DOM node to the crawler, rejecting nodes from a
// different document and ignoring duplicates.
func (c *Crawler) AddNode(node *Node) error {
	if node == nil {
		return nil
	}
	if node.Type == DocumentNode {
		if node.OwnerDocument == nil || node.OwnerDocument.DocumentElement == nil {
			return nil
		}
		node = node.OwnerDocument.DocumentElement
	}
	if c.document != nil && node.OwnerDocument != nil && c.document != node.OwnerDocument {
		return ErrMultipleDocuments
	}
	if c.document == nil {
		c.document = node.OwnerDocument
	}
	if _, exists := c.nodeIDs[node]; exists {
		return nil
	}
	c.nodeIDs[node] = struct{}{}
	c.nodes = append(c.nodes, node)
	return nil
}

// Eq returns a sub-crawler containing only the node at position (or empty if out of range).
func (c *Crawler) Eq(position int) *Crawler {
	if position >= 0 && position < len(c.nodes) {
		return c.createSubCrawler([]*Node{c.nodes[position]})
	}
	return c.createSubCrawler(nil)
}

// First returns a sub-crawler containing the first node.
func (c *Crawler) First() *Crawler { return c.Eq(0) }

// Last returns a sub-crawler containing the last node.
func (c *Crawler) Last() *Crawler { return c.Eq(len(c.nodes) - 1) }

// Slice returns a sub-crawler sliced like PHP's array_slice($nodes, $offset, $length).
func (c *Crawler) Slice(offset int, length ...int) *Crawler {
	n := len(c.nodes)
	start := offset
	if start < 0 {
		start = n + start
		if start < 0 {
			start = 0
		}
	}
	if start > n {
		start = n
	}

	end := n
	if len(length) > 0 {
		l := length[0]
		if l < 0 {
			end = n + l
		} else {
			end = start + l
		}
		if end < start {
			end = start
		}
		if end > n {
			end = n
		}
	}
	return c.createSubCrawler(c.nodes[start:end])
}

// Each invokes fn for each node wrapped in a single-node Crawler and collects
// the returned values, matching Symfony's Crawler::each().
func (c *Crawler) Each(fn func(node *Crawler, i int) any) []any {
	out := make([]any, 0, len(c.nodes))
	for i, n := range c.nodes {
		out = append(out, fn(c.createSubCrawler([]*Node{n}), i))
	}
	return out
}

// Reduce returns a sub-crawler keeping only nodes for which fn returns true.
func (c *Crawler) Reduce(fn func(node *Crawler, i int) bool) *Crawler {
	var kept []*Node
	for i, n := range c.nodes {
		if fn(c.createSubCrawler([]*Node{n}), i) {
			kept = append(kept, n)
		}
	}
	return c.createSubCrawler(kept)
}

// Siblings returns all element siblings of the first node (excluding itself).
func (c *Crawler) Siblings() (*Crawler, error) {
	if len(c.nodes) == 0 {
		return nil, ErrEmptyNodeList
	}
	first := c.nodes[0]
	if first.Parent == nil || first.Parent.FirstChild == nil {
		return c.createSubCrawler(nil), nil
	}
	return c.createSubCrawler(c.collectSiblings(first.Parent.FirstChild, true)), nil
}

// NextAll returns all following element siblings of the first node.
func (c *Crawler) NextAll() (*Crawler, error) {
	if len(c.nodes) == 0 {
		return nil, ErrEmptyNodeList
	}
	return c.createSubCrawler(c.collectSiblings(c.nodes[0], true)), nil
}

// PreviousAll returns all preceding element siblings of the first node (in
// reverse order walking previousSibling, matching Symfony's previousAll()).
func (c *Crawler) PreviousAll() (*Crawler, error) {
	if len(c.nodes) == 0 {
		return nil, ErrEmptyNodeList
	}
	return c.createSubCrawler(c.collectSiblings(c.nodes[0], false)), nil
}

func (c *Crawler) collectSiblings(start *Node, forward bool) []*Node {
	var out []*Node
	cur := c.nodes[0]
	for n := start; n != nil; {
		if n != cur && n.Type == ElementNode {
			out = append(out, n)
		}
		if forward {
			n = n.NextSibling
		} else {
			n = n.PrevSibling
		}
	}
	return out
}

// Ancestors returns all ancestor ElementNodes of the first node from parent up
// to the document element, matching Symfony's Crawler::ancestors().
func (c *Crawler) Ancestors() (*Crawler, error) {
	if len(c.nodes) == 0 {
		return nil, ErrEmptyNodeList
	}
	var out []*Node
	for p := c.nodes[0].Parent; p != nil; p = p.Parent {
		if p.Type == ElementNode {
			out = append(out, p)
		}
	}
	return c.createSubCrawler(out), nil
}

// Children returns the direct element children of the first node, or when a
// CSS selector is provided, direct children of any node in the selection that
// match selector, matching Symfony's Crawler::children($selector).
func (c *Crawler) Children(selector ...string) (*Crawler, error) {
	if len(c.nodes) == 0 {
		return nil, ErrEmptyNodeList
	}

	if len(selector) > 0 && selector[0] != "" {
		parents := make(map[*Node]struct{}, len(c.nodes))
		var roots []*Node
		seenRoots := make(map[*Node]struct{})
		for _, n := range c.nodes {
			parents[n] = struct{}{}
			r := rootNodeOf(n)
			if _, ok := seenRoots[r]; !ok {
				seenRoots[r] = struct{}{}
				roots = append(roots, r)
			}
		}

		sub := c.createSubCrawler(nil)
		for _, r := range roots {
			candidates, err := c.matchingNodes(selector[0], r)
			if err != nil {
				return nil, err
			}
			for _, cand := range candidates {
				if cand.Parent != nil {
					if _, ok := parents[cand.Parent]; ok {
						_ = sub.AddNode(cand)
					}
				}
			}
		}
		return sub, nil
	}

	first := c.nodes[0]
	if first.FirstChild == nil {
		return c.createSubCrawler(nil), nil
	}
	return c.createSubCrawler(c.collectSiblings(first.FirstChild, true)), nil
}

// Matches reports whether the first node matches the given CSS selector.
func (c *Crawler) Matches(selector string) (bool, error) {
	if len(c.nodes) == 0 {
		return false, nil
	}
	node := c.nodes[0]
	candidates, err := c.matchingNodes(selector, rootNodeOf(node))
	if err != nil {
		return false, err
	}
	for _, cand := range candidates {
		if cand.IsSameNode(node) {
			return true, nil
		}
	}
	return false, nil
}

// Closest returns a sub-crawler for the first element (starting at the first
// node and walking ancestors) matching selector, or nil if none matches,
// matching Symfony's Crawler::closest().
func (c *Crawler) Closest(selector string) (*Crawler, error) {
	if len(c.nodes) == 0 {
		return nil, ErrEmptyNodeList
	}
	node := c.nodes[0]
	matching, err := c.matchingNodes(selector, rootNodeOf(node))
	if err != nil {
		return nil, err
	}
	matchSet := make(map[*Node]struct{}, len(matching))
	for _, m := range matching {
		matchSet[m] = struct{}{}
	}
	for cur := node; cur != nil && cur.Type == ElementNode; cur = cur.Parent {
		if _, ok := matchSet[cur]; ok {
			return c.createSubCrawler([]*Node{cur}), nil
		}
	}
	return nil, nil
}

// Attr returns the named attribute value of the first node and whether it was
// present. Returns [ErrEmptyNodeList] when the crawler is empty.
func (c *Crawler) Attr(attribute string) (string, bool, error) {
	if len(c.nodes) == 0 {
		return "", false, ErrEmptyNodeList
	}
	node := c.nodes[0]
	if !node.HasAttribute(attribute) {
		return "", false, nil
	}
	return node.GetAttribute(attribute), true, nil
}

// AttrOr returns the named attribute value of the first node, or defaultValue
// if the crawler is empty or the attribute is absent (matching Symfony's
// Crawler::attr($attribute, $default)).
func (c *Crawler) AttrOr(attribute, defaultValue string) string {
	val, ok, err := c.Attr(attribute)
	if err != nil || !ok {
		return defaultValue
	}
	return val
}

// NodeName returns the tag/node name of the first node.
func (c *Crawler) NodeName() (string, error) {
	if len(c.nodes) == 0 {
		return "", ErrEmptyNodeList
	}
	return c.nodes[0].NodeName(), nil
}

// Text returns the whitespace-normalized text content of the first node,
// matching Symfony's Crawler::text(null, true).
func (c *Crawler) Text() (string, error) {
	if len(c.nodes) == 0 {
		return "", ErrEmptyNodeList
	}
	return normalizeHTMLWhitespace(c.nodes[0].NodeValue()), nil
}

// TextRaw returns the unnormalized text content of the first node, matching
// Symfony's Crawler::text(null, false).
func (c *Crawler) TextRaw() (string, error) {
	if len(c.nodes) == 0 {
		return "", ErrEmptyNodeList
	}
	return c.nodes[0].NodeValue(), nil
}

// TextOr returns the text of the first node or defaultValue when the crawler is
// empty. Set normalize to false to disable whitespace normalization.
func (c *Crawler) TextOr(defaultValue string, normalize ...bool) string {
	if len(c.nodes) == 0 {
		return defaultValue
	}
	norm := true
	if len(normalize) > 0 {
		norm = normalize[0]
	}
	txt := c.nodes[0].NodeValue()
	if norm {
		return normalizeHTMLWhitespace(txt)
	}
	return txt
}

// InnerText returns the first direct text/CDATA child of the first node,
// excluding descendant element text, matching Symfony's Crawler::innerText().
func (c *Crawler) InnerText(normalize ...bool) (string, error) {
	if len(c.nodes) == 0 {
		return "", ErrEmptyNodeList
	}
	norm := true
	if len(normalize) > 0 {
		norm = normalize[0]
	}
	for ch := c.nodes[0].FirstChild; ch != nil; ch = ch.NextSibling {
		if ch.Type != TextNode && ch.Type != CDATASectionNode {
			continue
		}
		if !norm {
			return ch.Data, nil
		}
		if phpTrim(ch.Data) != "" {
			return normalizeHTMLWhitespace(ch.Data), nil
		}
	}
	return "", nil
}

// HTML returns the inner HTML of the first node, matching Symfony's Crawler::html().
func (c *Crawler) HTML() (string, error) {
	if len(c.nodes) == 0 {
		return "", ErrEmptyNodeList
	}
	return c.nodes[0].InnerHTML(), nil
}

// HTMLOr returns the inner HTML of the first node, or defaultValue if empty.
func (c *Crawler) HTMLOr(defaultValue string) string {
	if len(c.nodes) == 0 {
		return defaultValue
	}
	return c.nodes[0].InnerHTML()
}

// OuterHTML returns the outer HTML of the first node, matching Symfony's
// Crawler::outerHtml().
func (c *Crawler) OuterHTML() (string, error) {
	if len(c.nodes) == 0 {
		return "", ErrEmptyNodeList
	}
	return c.nodes[0].OuterHTML(), nil
}

// Extract extracts one or more attributes (plus special names "_text" and
// "_name") from every node in the selection, matching Symfony's Crawler::extract().
func (c *Crawler) Extract(attributes []string) [][]string {
	out := make([][]string, 0, len(c.nodes))
	for _, n := range c.nodes {
		row := make([]string, len(attributes))
		for i, attr := range attributes {
			switch attr {
			case "_text":
				row[i] = n.NodeValue()
			case "_name":
				row[i] = n.NodeName()
			default:
				row[i] = n.GetAttribute(attr)
			}
		}
		out = append(out, row)
	}
	return out
}

// ExtractOne extracts a single attribute (or "_text" / "_name") from every node,
// matching Symfony's single-attribute Crawler::extract([$attr]).
func (c *Crawler) ExtractOne(attribute string) []string {
	out := make([]string, 0, len(c.nodes))
	for _, n := range c.nodes {
		switch attribute {
		case "_text":
			out = append(out, n.NodeValue())
		case "_name":
			out = append(out, n.NodeName())
		default:
			out = append(out, n.GetAttribute(attribute))
		}
	}
	return out
}

// Evaluate evaluates an XPath 1.0 expression against each node in the selection,
// matching Symfony's Crawler::evaluate().
func (c *Crawler) Evaluate(xpath string) (EvaluateResult, error) {
	if c.document == nil {
		return EvaluateResult{}, ErrUninitialized
	}
	expr, err := parseXPath(xpath, c.limits)
	if err != nil {
		return EvaluateResult{}, err
	}

	prefixes := findNamespacePrefixes(xpath)
	var firstIsNodeSet bool
	var sub *Crawler
	var values []any

	for i, node := range c.nodes {
		nsMap := c.resolveNamespacesForNode(node, prefixes)
		val, err := evalXPath(expr, c.document, node, nsMap, c.limits)
		if err != nil {
			return EvaluateResult{}, err
		}
		if i == 0 && val.kind == xpValNodeSet {
			firstIsNodeSet = true
			sub = c.createSubCrawler(nil)
		}
		if firstIsNodeSet {
			for _, xn := range val.nodes {
				if xn.kind == xpKindDOM && xn.node != nil {
					_ = sub.AddNode(xn.node)
				}
			}
		} else {
			switch val.kind {
			case xpValBool:
				values = append(values, val.b)
			case xpValNumber:
				values = append(values, val.num)
			case xpValString:
				values = append(values, val.str)
			default:
				values = append(values, val.toString())
			}
		}
	}

	if firstIsNodeSet {
		return EvaluateResult{Crawler: sub}, nil
	}
	return EvaluateResult{Values: values}, nil
}

// FilterXPath filters the current selection using a relativized XPath 1.0
// expression, matching Symfony's Crawler::filterXPath().
func (c *Crawler) FilterXPath(xpath string) (*Crawler, error) {
	rel := relativizeXPath(xpath)
	if rel == "" {
		return c.createSubCrawler(nil), nil
	}
	return c.filterRelativeXPath(rel)
}

// Filter filters the current selection using a CSS selector compiled via
// [cssselector.Converter], matching Symfony's Crawler::filter().
func (c *Crawler) Filter(selector string) (*Crawler, error) {
	conv, err := cssselector.NewConverter(
		cssselector.WithHTML(c.isHTML),
		cssselector.WithLimits(c.limits.SelectorLimits),
	)
	if err != nil {
		return nil, err
	}
	xpath, err := conv.ToXPath(selector)
	if err != nil {
		return nil, err
	}
	return c.filterRelativeXPath(xpath)
}

// SelectLink selects <a> elements whose text or child <img alt> contains value,
// matching Symfony's Crawler::selectLink().
func (c *Crawler) SelectLink(value string) (*Crawler, error) {
	lit := XPathLiteral(" " + value + " ")
	xpath := fmt.Sprintf("descendant-or-self::a[contains(concat(' ', normalize-space(string(.)), ' '), %[1]s) or ./img[contains(concat(' ', normalize-space(string(@alt)), ' '), %[1]s)]]", lit)
	return c.filterRelativeXPath(xpath)
}

// SelectImage selects <img> elements whose alt attribute contains value,
// matching Symfony's Crawler::selectImage().
func (c *Crawler) SelectImage(value string) (*Crawler, error) {
	xpath := fmt.Sprintf("descendant-or-self::img[contains(normalize-space(string(@alt)), %s)]", XPathLiteral(value))
	return c.filterRelativeXPath(xpath)
}

// SelectButton selects submit/button/image <input> or <button> elements by
// text, value, alt, id, or name, matching Symfony's Crawler::selectButton().
func (c *Crawler) SelectButton(value string) (*Crawler, error) {
	lowerType := `translate(@type, "ABCDEFGHIJKLMNOPQRSTUVWXYZ", "abcdefghijklmnopqrstuvwxyz")`
	spacedLit := XPathLiteral(" " + value + " ")
	exactLit := XPathLiteral(value)
	xpath := fmt.Sprintf(
		`descendant-or-self::input[((contains(%[1]s, "submit") or contains(%[1]s, "button")) and contains(concat(' ', normalize-space(string(@value)), ' '), %[2]s)) or (contains(%[1]s, "image") and contains(concat(' ', normalize-space(string(@alt)), ' '), %[2]s)) or @id=%[3]s or @name=%[3]s] | descendant-or-self::button[contains(concat(' ', normalize-space(string(.)), ' '), %[2]s) or contains(concat(' ', normalize-space(string(@value)), ' '), %[2]s) or @id=%[3]s or @name=%[3]s]`,
		lowerType, spacedLit, exactLit,
	)
	return c.filterRelativeXPath(xpath)
}

// Link returns a [Link] for the first node in the selection.
func (c *Crawler) Link(method ...string) (*Link, error) {
	if len(c.nodes) == 0 {
		return nil, ErrEmptyNodeList
	}
	m := "GET"
	if len(method) > 0 && method[0] != "" {
		m = method[0]
	}
	return NewLink(c.nodes[0], c.baseHref, m)
}

// Links returns a slice of [Link] objects for every node in the selection.
func (c *Crawler) Links() ([]*Link, error) {
	out := make([]*Link, 0, len(c.nodes))
	for _, n := range c.nodes {
		l, err := NewLink(n, c.baseHref, "GET")
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, nil
}

// Image returns an [Image] for the first node in the selection.
func (c *Crawler) Image() (*Image, error) {
	if len(c.nodes) == 0 {
		return nil, ErrEmptyNodeList
	}
	return NewImage(c.nodes[0], c.baseHref)
}

// Images returns a slice of [Image] objects for every node in the selection.
func (c *Crawler) Images() ([]*Image, error) {
	out := make([]*Image, 0, len(c.nodes))
	for _, n := range c.nodes {
		img, err := NewImage(n, c.baseHref)
		if err != nil {
			return nil, err
		}
		out = append(out, img)
	}
	return out, nil
}

// Form returns a [Form] for the first node in the selection, optionally setting
// initial values and overriding the HTTP method.
func (c *Crawler) Form(values map[string]any, method ...string) (*Form, error) {
	if len(c.nodes) == 0 {
		return nil, ErrEmptyNodeList
	}
	m := ""
	if len(method) > 0 {
		m = method[0]
	}
	form, err := NewForm(c.nodes[0], c.uri, m, c.baseHref)
	if err != nil {
		return nil, err
	}
	if values != nil {
		if err := form.SetValues(values); err != nil {
			return nil, err
		}
	}
	return form, nil
}

// SetDefaultNamespacePrefix overrides the default XML namespace prefix
// (initially "default").
func (c *Crawler) SetDefaultNamespacePrefix(prefix string) {
	c.defaultNamespacePrefix = prefix
}

// RegisterNamespace registers an XML namespace URI for prefix.
func (c *Crawler) RegisterNamespace(prefix, namespace string) {
	c.namespaces[prefix] = namespace
}

// XPathLiteral quotes a string as an XPath 1.0 literal, matching Symfony's
// Crawler::xpathLiteral().
func XPathLiteral(s string) string {
	return cssselector.XPathLiteral(s)
}

func (c *Crawler) filterRelativeXPath(xpath string) (*Crawler, error) {
	sub := c.createSubCrawler(nil)
	if c.document == nil {
		return sub, nil
	}
	expr, err := parseXPath(xpath, c.limits)
	if err != nil {
		return nil, err
	}
	prefixes := findNamespacePrefixes(xpath)
	for _, node := range c.nodes {
		nsMap := c.resolveNamespacesForNode(node, prefixes)
		val, err := evalXPath(expr, c.document, node, nsMap, c.limits)
		if err != nil {
			return nil, err
		}
		if val.kind != xpValNodeSet {
			return nil, fmt.Errorf("%w: XPath query did not return a node-set", ErrInvalidXPath)
		}
		for _, xn := range val.nodes {
			if xn.kind == xpKindDOM && xn.node != nil {
				_ = sub.AddNode(xn.node)
			}
		}
	}
	return sub, nil
}

func (c *Crawler) matchingNodes(selector string, root *Node) ([]*Node, error) {
	if c.document == nil {
		return nil, nil
	}
	conv, err := cssselector.NewConverter(
		cssselector.WithHTML(c.isHTML),
		cssselector.WithLimits(c.limits.SelectorLimits),
	)
	if err != nil {
		return nil, err
	}
	xpath, err := conv.ToXPath(selector)
	if err != nil {
		return nil, err
	}
	expr, err := parseXPath(xpath, c.limits)
	if err != nil {
		return nil, err
	}
	prefixes := findNamespacePrefixes(xpath)
	nsMap := make(map[string]string, len(prefixes))
	for _, prefix := range prefixes {
		if root.Type != DocumentNode {
			if uri, ok := root.LookupNamespaceURI(prefix); ok {
				nsMap[prefix] = uri
				continue
			}
		}
		if uri, ok := c.discoverNamespace(prefix); ok {
			nsMap[prefix] = uri
		}
	}
	val, err := evalXPath(expr, c.document, root, nsMap, c.limits)
	if err != nil {
		return nil, err
	}
	out := make([]*Node, 0, len(val.nodes))
	for _, xn := range val.nodes {
		if xn.kind == xpKindDOM && xn.node != nil {
			out = append(out, xn.node)
		}
	}
	return out, nil
}

func (c *Crawler) resolveNamespacesForNode(node *Node, prefixes []string) map[string]string {
	nsMap := make(map[string]string, len(prefixes))
	for _, prefix := range prefixes {
		if uri, ok := node.LookupNamespaceURI(prefix); ok {
			nsMap[prefix] = uri
			continue
		}
		if uri, ok := c.discoverNamespace(prefix); ok {
			nsMap[prefix] = uri
		}
	}
	return nsMap
}

func (c *Crawler) discoverNamespace(prefix string) (string, bool) {
	if uri, ok := c.namespaces[prefix]; ok {
		return uri, uri != ""
	}
	if cached, ok := c.cachedNamespaces[prefix]; ok {
		return cached.uri, cached.ok
	}

	declName := "xmlns:" + prefix
	if prefix == c.defaultNamespacePrefix {
		declName = "xmlns"
	}

	// Mirror Symfony's Crawler::discoverNamespace: find the namespace declared by
	// the last element in document order that has declName.
	var found string
	var hasFound bool
	if c.document != nil && c.document.DocumentElement != nil {
		node := c.document.DocumentElement
		for node != nil {
			if node.HasAttribute(declName) {
				found = node.GetAttribute(declName)
				hasFound = true
			}
			var next *Node
			for cur := node.LastChild; cur != nil; cur = cur.PrevSibling {
				if cur.Type == ElementNode {
					next = cur
					break
				}
			}
			for !hasFound && next == nil && node != nil && node.Type == ElementNode {
				for cur := node.PrevSibling; cur != nil; cur = cur.PrevSibling {
					if cur.Type == ElementNode {
						next = cur
						break
					}
				}
				node = node.Parent
			}
			node = next
		}
	}

	res := cachedNS{uri: found, ok: hasFound && found != ""}
	c.cachedNamespaces[prefix] = res
	return res.uri, res.ok
}

func (c *Crawler) createSubCrawler(nodes []*Node) *Crawler {
	sub := &Crawler{
		defaultNamespacePrefix: c.defaultNamespacePrefix,
		namespaces:             make(map[string]string, len(c.namespaces)),
		cachedNamespaces:       c.cachedNamespaces,
		uri:                    c.uri,
		baseHref:               c.baseHref,
		document:               c.document,
		nodeIDs:                make(map[*Node]struct{}, len(nodes)),
		isHTML:                 c.isHTML,
		limits:                 c.limits,
	}
	for k, v := range c.namespaces {
		sub.namespaces[k] = v
	}
	_ = sub.AddNodes(nodes)
	return sub
}

func rootNodeOf(n *Node) *Node {
	for n != nil && n.Parent != nil {
		n = n.Parent
	}
	return n
}

var (
	xpathQuotedRe       = regexp.MustCompile(`"[^"]*"|'[^']*'`)
	xpathPrefixRe       = regexp.MustCompile(`(?i)([a-z_\x80-\xff][a-z_0-9\-\.\x80-\xff]*):[^"/:]`)
	relativizeBadAxisRe = regexp.MustCompile(`^(ancestor|ancestor-or-self|attribute|following|following-sibling|namespace|parent|preceding|preceding-sibling)::`)
)

func findNamespacePrefixes(xpath string) []string {
	stripped := xpathQuotedRe.ReplaceAllString(xpath, `""`)
	matches := xpathPrefixRe.FindAllStringSubmatch(stripped, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(matches))
	var out []string
	for _, m := range matches {
		p := m[1]
		if _, ok := seen[p]; !ok {
			seen[p] = struct{}{}
			out = append(out, p)
		}
	}
	return out
}

// relativizeXPath mirrors Symfony's Crawler::relativize().
func relativizeXPath(xpath string) string {
	const nonMatching = `a[name() = "b"]`
	var expressions []string
	n := len(xpath)
	openedBrackets := 0
	startPos := skipLeadingPHPWS(xpath, 0)

	for i := startPos; i <= n; i++ {
		for i < n && xpath[i] != '"' && xpath[i] != '\'' && xpath[i] != '[' && xpath[i] != ']' && xpath[i] != '|' {
			i++
		}
		if i < n {
			switch xpath[i] {
			case '"', '\'':
				closeIdx := strings.IndexByte(xpath[i+1:], xpath[i])
				if closeIdx < 0 {
					return xpath
				}
				i = i + 1 + closeIdx
				continue
			case '[':
				openedBrackets++
				continue
			case ']':
				openedBrackets--
				continue
			}
		}
		if openedBrackets != 0 {
			continue
		}

		parenthesis := ""
		if startPos < n && xpath[startPos] == '(' {
			j := startPos + 1
			for j < n && (xpath[j] == '(' || isPHPWS(xpath[j])) {
				j++
			}
			parenthesis = xpath[startPos:j]
			startPos = j
		}

		expr := strings.TrimRight(xpath[startPos:i], " \t\n\r\x00\x0b")
		if strings.HasPrefix(expr, "self::*/") {
			expr = "./" + expr[8:]
		}

		switch {
		case expr == "":
			expr = nonMatching
		case strings.HasPrefix(expr, "//"):
			expr = "descendant-or-self::" + expr[2:]
		case strings.HasPrefix(expr, ".//"):
			expr = "descendant-or-self::" + expr[3:]
		case strings.HasPrefix(expr, "./"):
			expr = "self::" + expr[2:]
		case strings.HasPrefix(expr, "child::"):
			expr = "self::" + expr[7:]
		case expr[0] == '/' || expr[0] == '.' || strings.HasPrefix(expr, "self::"):
			expr = nonMatching
		case strings.HasPrefix(expr, "descendant::"):
			expr = "descendant-or-self::" + expr[12:]
		case relativizeBadAxisRe.MatchString(expr):
			expr = nonMatching
		case !strings.HasPrefix(expr, "descendant-or-self::"):
			expr = "self::" + expr
		}

		expressions = append(expressions, parenthesis+expr)

		if i == n {
			return strings.Join(expressions, " | ")
		}

		i = skipLeadingPHPWS(xpath, i+1) - 1
		startPos = i + 1
	}

	return xpath
}

func isPHPWS(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == 0 || b == '\x0b'
}

func skipLeadingPHPWS(s string, from int) int {
	for from < len(s) && isPHPWS(s[from]) {
		from++
	}
	return from
}

// normalizeHTMLWhitespace mirrors Symfony's Crawler::normalizeWhitespace() and
// ChoiceFormField::normalizeWhitespace(): collapses sequences of HTML5 ASCII
// whitespace ([ \n\r\t\f]) to a single space and trims ends, leaving non-ASCII
// whitespace (such as U+00A0) untouched.
func normalizeHTMLWhitespace(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inSpace := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' || c == '\n' || c == '\r' || c == '\t' || c == '\f' {
			if !inSpace {
				b.WriteByte(' ')
				inSpace = true
			}
		} else {
			b.WriteByte(c)
			inSpace = false
		}
	}
	return strings.TrimSuffix(b.String(), " ")
}
