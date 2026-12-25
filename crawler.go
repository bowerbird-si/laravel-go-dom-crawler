// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT), `Crawler.php`. See NOTICE.

package domcrawler

import (
	"errors"
	"strings"

	"github.com/bowerbird-si/laravel-go-dom-crawler/cssselector"
)

// Option configures a [Crawler].
type Option func(*crawlerOptions)

type crawlerOptions struct {
	uri      string
	uriGiven bool
	baseHref string
	charset  string
	limits   Limits
}

// WithURI sets the URI of the page on the [Crawler], the second argument of `new Crawler()`. The
// empty string is a URI of its own, as it is in PHP.
func WithURI(uri string) Option {
	return func(o *crawlerOptions) { o.uri, o.uriGiven = uri, true }
}

// WithBaseHref sets the base URI relative URIs are resolved against, the third argument of
// `new Crawler()`. Without it the page's URI is the base.
func WithBaseHref(baseHref string) Option {
	return func(o *crawlerOptions) { o.baseHref = baseHref }
}

// WithCharset sets the character encoding [Crawler.NewFromHTML] hands the content with; the
// default is UTF-8.
func WithCharset(charset string) Option {
	return func(o *crawlerOptions) { o.charset = charset }
}

// WithLimits sets the safety limits for documents, selectors and queries.
func WithLimits(limits Limits) Option {
	return func(o *crawlerOptions) { o.limits = limits }
}

// EvaluateResult is what [Crawler.Evaluate] answers: the nodes an expression gives, or a scalar
// for each node of the list.
type EvaluateResult struct {
	// Crawler holds the nodes the expression gave, when it gave nodes.
	Crawler *Crawler
	// Values holds a boolean, a number or a string for each node of the list, when the
	// expression gave scalars.
	Values []any
}

// IsCrawler tells whether the expression gave nodes.
func (r EvaluateResult) IsCrawler() bool { return r.Crawler != nil }

// CrawlerNode is a node in a [Crawler]'s list: a node of the document, or an attribute of an
// element.
//
// XPath queries return attributes as nodes of their own, so a crawler can list them:
// `Evaluate("//a/@href")` gives one attribute node per link. A crawler never lists a namespace
// node.
type CrawlerNode struct {
	// Node is the element, text, comment or other node of the document; for an attribute, the
	// element that owns it.
	Node *Node
	// Attr is the attribute's place among its owner's attributes, or -1 for a document node.
	Attr int
}

// IsAttribute tells whether the node is an attribute.
func (n CrawlerNode) IsAttribute() bool { return n.Attr >= 0 }

// Attribute returns the attribute the node is, and false for a document node.
func (n CrawlerNode) Attribute() (Attr, bool) {
	if !n.IsAttribute() || n.Node == nil || n.Attr >= len(n.Node.Attrs) {
		return Attr{}, false
	}
	return n.Node.Attrs[n.Attr], true
}

// DocumentNode returns the element or other node of the document, and nil for an attribute.
func (n CrawlerNode) DocumentNode() *Node {
	if n.IsAttribute() {
		return nil
	}
	return n.Node
}

// NodeName is the DOM `nodeName`: `#text`, `#comment`, the tag name, or the attribute's
// qualified name.
func (n CrawlerNode) NodeName() string {
	if n.Node == nil {
		return ""
	}
	if n.IsAttribute() {
		if attr, ok := n.Attribute(); ok {
			return attr.Name
		}
		return ""
	}
	return n.Node.NodeName()
}

// Value is the `nodeValue`: the text content of a node, or the value of an attribute.
func (n CrawlerNode) Value() string {
	if n.Node == nil {
		return ""
	}
	if n.IsAttribute() {
		if attr, ok := n.Attribute(); ok {
			return attr.Value
		}
		return ""
	}
	return n.Node.TextContent()
}

// HTML is the node as `Crawler::html()` shows it: the inner HTML of a document node, or the
// value of an attribute, escaped as text.
func (n CrawlerNode) HTML() string {
	if n.Node == nil {
		return ""
	}
	if n.IsAttribute() {
		return attributeHTML(n.Node, n.Attr)
	}
	return n.Node.InnerHTML()
}

// OuterHTML is the node as `Crawler::outerHtml()` shows it.
func (n CrawlerNode) OuterHTML() string {
	if n.Node == nil {
		return ""
	}
	if n.IsAttribute() {
		return attributeOuterHTML(n.Node, n.Attr)
	}
	return n.Node.OuterHTML()
}

// Crawler navigates and queries a list of HTML or XML DOM nodes, matching
// `Symfony\Component\DomCrawler\Crawler`.
type Crawler struct {
	document               *Document
	nodes                  []CrawlerNode
	listed                 map[CrawlerNode]bool
	uri                    string
	hasURI                 bool
	baseHref               string
	hasBase                bool
	isHTML                 bool
	defaultNamespacePrefix string
	namespaces             map[string]string
	limits                 Limits
}

// New creates an empty [Crawler], matching `new Crawler(null, $uri, $baseHref)`: without a base
// URI, the URI is the base.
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
	// A base URI given as the empty string is none, as in `new Crawler()`.
	base, hasBase := cfg.baseHref, cfg.baseHref != ""
	if !hasBase {
		base, hasBase = cfg.uri, cfg.uriGiven
	}
	return &Crawler{
		defaultNamespacePrefix: "default",
		namespaces:             map[string]string{},
		listed:                 map[CrawlerNode]bool{},
		uri:                    cfg.uri,
		hasURI:                 cfg.uriGiven,
		baseHref:               base,
		hasBase:                hasBase,
		isHTML:                 true,
		limits:                 limits,
	}, nil
}

func crawlerOptionsOf(opts []Option) (crawlerOptions, Limits, error) {
	var cfg crawlerOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	limits, err := cfg.limits.normalized()
	return cfg, limits, err
}

// NewFromHTML creates a [Crawler] from HTML content, matching `new Crawler($html, $uri, $baseHref)`
// when `$html` is a string: the charset is read as [Crawler.AddContent] reads it, unless
// [WithCharset] gives one.
func NewFromHTML(htmlContent string, opts ...Option) (*Crawler, error) {
	cfg, _, err := crawlerOptionsOf(opts)
	if err != nil {
		return nil, err
	}
	crawler, err := New(opts...)
	if err != nil {
		return nil, err
	}
	if cfg.charset != "" {
		err = crawler.AddHTMLContent(htmlContent, cfg.charset)
	} else {
		err = crawler.AddContent(htmlContent, "text/html")
	}
	if err != nil {
		return nil, err
	}
	return crawler, nil
}

// NewFromXML creates a [Crawler] from XML content, matching `new Crawler($xml, $uri, $baseHref)`
// when the content type is XML: no DTD is read, and nothing is fetched.
func NewFromXML(xmlContent string, opts ...Option) (*Crawler, error) {
	crawler, err := New(opts...)
	if err != nil {
		return nil, err
	}
	if err := crawler.AddXMLContent(xmlContent); err != nil {
		return nil, err
	}
	return crawler, nil
}

// NewFromContent creates a [Crawler] from HTML or XML content, choosing by contentType, or by
// whether the content starts with `<?xml` when contentType is empty, matching
// `Crawler::addContent()`.
func NewFromContent(content, contentType string, opts ...Option) (*Crawler, error) {
	crawler, err := New(opts...)
	if err != nil {
		return nil, err
	}
	if err := crawler.AddContent(content, contentType); err != nil {
		return nil, err
	}
	return crawler, nil
}

// URI returns the URI of the page and whether one was given, matching `Crawler::getUri()`, which
// gives null without one.
func (c *Crawler) URI() (string, bool) { return c.uri, c.hasURI }

// BaseHref returns the base URI relative URIs are resolved against, `<base href>` included, and
// whether there is one, matching `Crawler::getBaseHref()`, which gives null without one.
func (c *Crawler) BaseHref() (string, bool) { return c.baseHref, c.hasBase }

// Document returns the document the nodes are in, or nil before one was added.
func (c *Crawler) Document() *Document { return c.document }

// IsHTML tells whether the crawler treats the document as HTML or as XML.
func (c *Crawler) IsHTML() bool { return c.isHTML }

// Clear removes every node and forgets the document, matching `Crawler::clear()`.
func (c *Crawler) Clear() {
	c.nodes = nil
	c.listed = map[CrawlerNode]bool{}
	c.document = nil
}

// Count returns the number of nodes in the list, matching `Crawler::count()`.
func (c *Crawler) Count() int { return len(c.nodes) }

// IsEmpty tells whether the list has no node.
func (c *Crawler) IsEmpty() bool { return len(c.nodes) == 0 }

// At returns the node at position, matching `Crawler::getNode($position)`: false when position
// is outside the list.
func (c *Crawler) At(position int) (CrawlerNode, bool) {
	if position < 0 || position >= len(c.nodes) {
		return CrawlerNode{}, false
	}
	return c.nodes[position], true
}

// Node returns the document node at position, nil for an attribute node or outside the list.
func (c *Crawler) Node(position int) *Node {
	node, _ := c.At(position)
	return node.DocumentNode()
}

// Nodes returns the document nodes of the list, in order.
func (c *Crawler) Nodes() []*Node {
	out := make([]*Node, 0, len(c.nodes))
	for _, node := range c.nodes {
		if document := node.DocumentNode(); document != nil {
			out = append(out, document)
		}
	}
	return out
}

// CrawlerNodes returns every node of the list, attributes included, in order.
func (c *Crawler) CrawlerNodes() []CrawlerNode {
	return append([]CrawlerNode(nil), c.nodes...)
}

// AddContent adds HTML or XML content, choosing by contentType, or by whether the content
// starts with `<?xml` when contentType is empty or "0"; a type that names neither XML nor HTML
// adds nothing. It matches `Crawler::addContent($content, $type)`.
//
// The charset is read as PHP reads it: HTML from its validity as UTF-8 and a `<meta charset>`
// tag, XML from a byte order mark and the encoding its declaration names; the label of the first
// `<meta … charset=…>` is replaced by the charset that wins when PHP does not keep it.
//
// Malformed XML returns [ErrXmlParse], where PHP's `loadXML()` fails silently and leaves the
// crawler empty.
func (c *Crawler) AddContent(content, contentType string) error {
	bytes := []byte(content)
	if contentType == "" || contentType == "0" {
		if strings.HasPrefix(content, "<?xml") {
			contentType = "application/xml"
		} else {
			contentType = "text/html"
		}
	}
	isXML, isMarkup := isXMLType(contentType)
	if !isMarkup {
		return nil
	}
	charset, markup := contentCharset(bytes)
	if isXML {
		return c.AddXMLBytes(markup)
	}
	return c.AddHTMLBytes(markup, charset)
}

// isXMLType is how `Crawler::addContent($content, $type)` reads a content type: false, false when
// it names neither XML nor HTML, otherwise whether it is XML. PHP matches `/(x|ht)ml/i` and
// compares what the first group captured with 'x', so only a lowercase `xml` makes the content
// XML.
func isXMLType(contentType string) (isXML, isMarkup bool) {
	bytes := contentType
	for i := 0; i+3 <= len(bytes); i++ {
		switch {
		case i+4 <= len(bytes) && asciiEqualFold([]byte(bytes[i:i+4]), "html"):
			return false, true
		case asciiEqualFold([]byte(bytes[i:i+3]), "xml"):
			return bytes[i] == 'x', true
		}
	}
	return false, false
}

// AddHTMLContent adds HTML content and resolves a `<base href>` tag, matching
// `Crawler::addHtmlContent($content, $charset)`: the charset is UTF-8 when none is given.
//
// A string is read as the bytes it holds, as PHP reads it. A charset the parser knows decodes the
// bytes as they are, byte order mark included; any other makes it sniff them.
func (c *Crawler) AddHTMLContent(content string, charset ...string) error {
	name := "UTF-8"
	if len(charset) > 0 {
		name = charset[0]
	}
	return c.AddHTMLBytes([]byte(content), name)
}

// AddHTMLBytes adds raw HTML bytes decoded with charset, as [Crawler.AddHTMLContent] reads them.
func (c *Crawler) AddHTMLBytes(bytes []byte, charset string) error {
	return c.attachHTMLDocument(parseHTMLBytes(bytes, charset, c.limits))
}

func (c *Crawler) attachHTMLDocument(doc *Document, err error) error {
	if err != nil {
		return err
	}
	if err := c.AddDocument(doc); err != nil {
		return err
	}
	c.isHTML = true

	// Resolve the first `<base href="…">` against the base URI there is, as Symfony does.
	base, err := c.filterRelativeXPath("descendant-or-self::base")
	if err == nil && base.Count() > 0 {
		if href, has := base.nodes[0].Node.attr("href"); has && href != "" {
			if c.hasBase {
				if resolved, err := resolveURI(href, c.baseHref, true); err == nil {
					c.baseHref = resolved
				}
			} else {
				c.baseHref = href
				c.hasBase = true
			}
		}
	}
	return nil
}

// AddXMLContent adds XML content with DTDs and external entities refused, matching
// `Crawler::addXmlContent($content, $charset, $options)`. The charset is ignored, as PHP leaves
// the decoding to its XML reader: a byte order mark or the declaration names it.
func (c *Crawler) AddXMLContent(content string, charset ...string) error {
	return c.AddXMLBytes([]byte(content))
}

// AddXMLBytes adds raw XML bytes, decoded as `DOMDocument::loadXML()` decodes them: from a UTF-16
// byte order mark, else with the encoding the declaration names, else as UTF-8.
func (c *Crawler) AddXMLBytes(bytes []byte) error {
	if len(bytes) > c.limits.MaxDocumentBytes {
		return limitExceeded("max_document_bytes", c.limits.MaxDocumentBytes)
	}
	text, err := decodeXML(bytes)
	if err != nil {
		c.isHTML = false
		return err
	}
	doc, err := parseXML(text, c.limits)
	if err != nil {
		// PHP's `loadXML()` fails without a word: the crawler is left without a document, and is
		// XML from here on all the same.
		c.isHTML = false
		return err
	}
	if err := c.AddDocument(doc); err != nil {
		return err
	}
	c.isHTML = false
	return nil
}

// AddDocument adds the document element of a document to the list, matching
// `Crawler::addDocument($dom)`. A document without a document element adds nothing.
func (c *Crawler) AddDocument(doc *Document) error {
	if doc != nil && doc.DocumentElement != nil {
		return c.AddCrawlerNode(CrawlerNode{Node: doc.DocumentElement, Attr: -1})
	}
	return nil
}

// AddNode adds a document node to the list, ignoring one that is in it already, matching
// `Crawler::addNode($node)`. The document node stands for the document element.
func (c *Crawler) AddNode(node *Node) error {
	return c.AddCrawlerNode(CrawlerNode{Node: node, Attr: -1})
}

// AddNodes adds document nodes to the list, as [Crawler.AddNode] does each.
func (c *Crawler) AddNodes(nodes []*Node) error {
	for _, node := range nodes {
		if err := c.AddNode(node); err != nil {
			return err
		}
	}
	return nil
}

// AddCrawlerNode adds a node or an attribute node to the list, ignoring one that is in it already.
//
// It returns [ErrMultipleDocuments] when the crawler already holds nodes of another document.
func (c *Crawler) AddCrawlerNode(node CrawlerNode) error {
	if node.Node != nil && node.Node.Type == DocumentNode && !node.IsAttribute() {
		if node.Node.OwnerDocument == nil || node.Node.OwnerDocument.DocumentElement == nil {
			return nil
		}
		node = CrawlerNode{Node: node.Node.OwnerDocument.DocumentElement, Attr: -1}
	}
	if node.Node == nil {
		return nil
	}
	if c.document != nil && node.Node.OwnerDocument != nil && c.document != node.Node.OwnerDocument {
		return ErrMultipleDocuments
	}
	if c.document == nil && node.Node.OwnerDocument != nil {
		c.document = node.Node.OwnerDocument
	}
	if !c.listed[node] {
		c.listed[node] = true
		c.nodes = append(c.nodes, node)
	}
	return nil
}

// AddCrawlerNodes adds nodes or attribute nodes to the list, as [Crawler.AddCrawlerNode] does
// each.
func (c *Crawler) AddCrawlerNodes(nodes []CrawlerNode) error {
	for _, node := range nodes {
		if err := c.AddCrawlerNode(node); err != nil {
			return err
		}
	}
	return nil
}

// SetDefaultNamespacePrefix sets the prefix that stands for the default namespace of an XML
// document in XPath and CSS queries, matching `Crawler::setDefaultNamespacePrefix()`. The
// default is "default".
func (c *Crawler) SetDefaultNamespacePrefix(prefix string) {
	c.defaultNamespacePrefix = prefix
}

// RegisterNamespace binds a namespace URI to a prefix for XPath queries, matching
// `Crawler::registerNamespace($prefix, $namespace)`.
func (c *Crawler) RegisterNamespace(prefix, namespace string) {
	c.namespaces[prefix] = namespace
}

// XPathLiteral quotes a string as an XPath 1.0 literal (`'…`, `"…"`, or `concat(…)`), matching
// `Crawler::xpathLiteral($s)`.
func XPathLiteral(s string) string {
	return cssselector.XPathLiteral(s)
}

// Eq returns a crawler with the node at position only, or no node when position is outside the
// list, matching `Crawler::eq($position)`.
func (c *Crawler) Eq(position int) *Crawler {
	if node, ok := c.At(position); ok {
		return c.subCrawler([]CrawlerNode{node})
	}
	return c.subCrawler(nil)
}

// First returns a crawler with the first node, or no node, matching `Crawler::first()`.
func (c *Crawler) First() *Crawler { return c.Eq(0) }

// Last returns a crawler with the last node, or no node, matching `Crawler::last()`.
func (c *Crawler) Last() *Crawler {
	if c.IsEmpty() {
		return c.subCrawler(nil)
	}
	return c.Eq(len(c.nodes) - 1)
}

// Slice returns a crawler with a part of the list, as PHP's `array_slice` takes it with offset
// and length, negative values counting from the end; without a length, up to the end. It matches
// `Crawler::slice($offset, $length)`.
func (c *Crawler) Slice(offset int, length ...int) *Crawler {
	size := len(c.nodes)
	start := offset
	if start < 0 {
		start = max(size+start, 0)
	} else {
		start = min(start, size)
	}
	end := size
	if len(length) > 0 {
		if length[0] < 0 {
			end = max(size+length[0], start)
		} else {
			end = min(start+length[0], size)
		}
	}
	if start >= end {
		return c.subCrawler(nil)
	}
	return c.subCrawler(append([]CrawlerNode(nil), c.nodes[start:end]...))
}

// Each calls fn with each node as a crawler of its own and its index, and returns what fn gave,
// matching `Crawler::each($closure)`.
func (c *Crawler) Each(fn func(node *Crawler, i int) any) []any {
	out := make([]any, 0, len(c.nodes))
	for i, node := range c.nodes {
		out = append(out, fn(c.subCrawler([]CrawlerNode{node}), i))
	}
	return out
}

// Reduce returns a crawler with the nodes for which fn returned true, matching
// `Crawler::reduce($closure)`.
func (c *Crawler) Reduce(fn func(node *Crawler, i int) bool) *Crawler {
	var kept []CrawlerNode
	for i, node := range c.nodes {
		if fn(c.subCrawler([]CrawlerNode{node}), i) {
			kept = append(kept, node)
		}
	}
	return c.subCrawler(kept)
}

// Children returns the element children of the first node; with a CSS selector, the elements
// that are children of any node of the list and match it. It matches
// `Crawler::children(?string $selector = null)`.
func (c *Crawler) Children(selector ...string) (*Crawler, error) {
	if c.IsEmpty() {
		return nil, ErrEmptyNodeList
	}
	if c.document == nil {
		return nil, ErrEmptyNodeList
	}
	if len(selector) > 0 && selector[0] != "" {
		// No element is the child of an attribute node, so attribute nodes match nothing.
		parents := map[CrawlerNode]bool{}
		for _, node := range c.nodes {
			parents[node] = true
		}
		var roots []CrawlerNode
		for _, node := range c.nodes {
			if root := c.rootOf(node); !containsCrawlerNode(roots, root) {
				roots = append(roots, root)
			}
		}
		var matched []CrawlerNode
		seen := map[CrawlerNode]bool{}
		for _, root := range roots {
			candidates, err := c.matchingNodes(selector[0], root)
			if err != nil {
				return nil, err
			}
			for _, candidate := range candidates {
				parent, hasParent := c.parentOf(candidate)
				if hasParent && parents[parent] && !seen[candidate] {
					seen[candidate] = true
					matched = append(matched, candidate)
				}
			}
		}
		return c.subCrawler(matched), nil
	}

	first := c.nodes[0]
	var children []CrawlerNode
	if first.DocumentNode() != nil {
		for child := first.Node.FirstChild; child != nil; child = child.NextSibling {
			if child.Type == ElementNode {
				children = append(children, CrawlerNode{Node: child, Attr: -1})
			}
		}
	}
	return c.subCrawler(children), nil
}

// Siblings returns the element siblings of the first node, itself left out, matching
// `Crawler::siblings()`. For an attribute node, they are those of the element that owns it.
func (c *Crawler) Siblings() (*Crawler, error) {
	first, err := c.requireFirst()
	if err != nil {
		return nil, err
	}
	var siblings []CrawlerNode
	if parent, has := c.parentOf(first); has && parent.DocumentNode() != nil {
		for child := parent.Node.FirstChild; child != nil; child = child.NextSibling {
			if child.Type == ElementNode && child != first.Node {
				siblings = append(siblings, CrawlerNode{Node: child, Attr: -1})
			}
		}
	}
	return c.subCrawler(siblings), nil
}

// NextAll returns the element siblings that follow the first node, matching
// `Crawler::nextAll()`. An attribute node has none.
func (c *Crawler) NextAll() (*Crawler, error) {
	first, err := c.requireFirst()
	if err != nil {
		return nil, err
	}
	return c.subCrawler(c.siblingsFrom(first, func(sibling *Node) *Node { return sibling.NextSibling })), nil
}

// PreviousAll returns the element siblings before the first node, the nearest first, matching
// `Crawler::previousAll()`. An attribute node has none.
func (c *Crawler) PreviousAll() (*Crawler, error) {
	first, err := c.requireFirst()
	if err != nil {
		return nil, err
	}
	return c.subCrawler(c.siblingsFrom(first, func(sibling *Node) *Node { return sibling.PrevSibling })), nil
}

// siblingsFrom lists the element siblings of first in the direction step gives, itself left out.
// An attribute node is no one's child, so it has none.
func (c *Crawler) siblingsFrom(first CrawlerNode, step func(*Node) *Node) []CrawlerNode {
	if first.IsAttribute() || first.Node == nil || first.Node.Parent == nil {
		return nil
	}
	var out []CrawlerNode
	for sibling := step(first.Node); sibling != nil; sibling = step(sibling) {
		if sibling.Type == ElementNode {
			out = append(out, CrawlerNode{Node: sibling, Attr: -1})
		}
	}
	return out
}

// Ancestors returns the element ancestors of the first node, its parent first, matching
// `Crawler::ancestors()`. For an attribute node, they start with the element that owns it.
func (c *Crawler) Ancestors() (*Crawler, error) {
	first, err := c.requireFirst()
	if err != nil {
		return nil, err
	}
	var out []CrawlerNode
	if first.IsAttribute() {
		out = append(out, CrawlerNode{Node: first.Node, Attr: -1})
	}
	for parent := first.Node.Parent; parent != nil; parent = parent.Parent {
		if parent.Type == ElementNode {
			out = append(out, CrawlerNode{Node: parent, Attr: -1})
		}
	}
	return c.subCrawler(out), nil
}

// Matches tells whether the first node of the list matches the CSS selector, matching
// `Crawler::matches($selector)`. An attribute node matches no selector.
func (c *Crawler) Matches(selector string) (bool, error) {
	if c.IsEmpty() || c.document == nil {
		return false, nil
	}
	first := c.nodes[0]
	candidates, err := c.matchingNodes(selector, c.rootOf(first))
	if err != nil {
		return false, err
	}
	return containsCrawlerNode(candidates, first), nil
}

// Closest returns the nearest ancestor of the first node, itself included, that matches the CSS
// selector, nil when none does, matching `Crawler::closest($selector)`. An attribute node is no
// element, so it has none.
func (c *Crawler) Closest(selector string) (*Crawler, error) {
	first, err := c.requireFirst()
	if err != nil {
		return nil, err
	}
	candidates, err := c.matchingNodes(selector, c.rootOf(first))
	if err != nil {
		return nil, err
	}
	if first.IsAttribute() {
		return nil, nil
	}
	for node := first.Node; node != nil && node.Type == ElementNode; node = node.Parent {
		if containsCrawlerNode(candidates, CrawlerNode{Node: node, Attr: -1}) {
			return c.subCrawler([]CrawlerNode{{Node: node, Attr: -1}}), nil
		}
	}
	return nil, nil
}

// Filter returns the nodes of the document that match the CSS selector and lie under a node of
// the list, matching `Crawler::filter($selector)`.
func (c *Crawler) Filter(selector string) (*Crawler, error) {
	converter, err := cssConverter(c.isHTML, c.limits)
	if err != nil {
		return nil, err
	}
	xpath, err := converter.ToXPath(selector)
	if err != nil {
		return nil, convertCSSError(err)
	}
	return c.filterRelativeXPath(xpath)
}

// FilterXPath returns the nodes an XPath expression gives under each node of the list, which is
// read as the parent of what it holds, matching `Crawler::filterXPath($xpath)`.
func (c *Crawler) FilterXPath(xpath string) (*Crawler, error) {
	rel := relativizeXPath(xpath)
	if rel == "" {
		return c.subCrawler(nil), nil
	}
	return c.filterRelativeXPath(rel)
}

// Evaluate evaluates an XPath expression for each node of the list, matching
// `Crawler::evaluate($xpath)`: the result is a crawler when the expression gives nodes, and a
// scalar for each node otherwise.
func (c *Crawler) Evaluate(xpath string) (EvaluateResult, error) {
	if c.document == nil {
		return EvaluateResult{}, ErrUninitialized
	}
	// PHP evaluates per node: with no node the expression is never read.
	if c.IsEmpty() {
		return EvaluateResult{Values: []any{}}, nil
	}
	expr, err := parseXPath(xpath, c.limits)
	if err != nil {
		return EvaluateResult{}, err
	}
	prefixes := findNamespacePrefixes(xpath)

	// The kind of the first result decides: a node-set takes the node-sets of every node and
	// drops the scalars, a scalar takes the scalars and drops the node-sets.
	everywhere := c.namespacesEverywhere(prefixes)
	evaluation := newXPEvalCtx(c.document)
	var nodeResults []CrawlerNode
	gotNodes := false
	seen := map[CrawlerNode]bool{}
	var scalars []any

	for _, node := range c.nodes {
		value, err := evaluation.evaluate(expr, crawlerNodeRef(node), c.namespacesForNode(node, everywhere, prefixes))
		if err != nil {
			return EvaluateResult{}, err
		}
		switch value.kind {
		case xpValNodeSet:
			gotNodes = true
			for _, ref := range value.nodes {
				c.collect(ref, seen, &nodeResults)
			}
		case xpValString:
			scalars = append(scalars, value.str)
		case xpValNumber:
			scalars = append(scalars, value.num)
		case xpValBool:
			scalars = append(scalars, value.b)
		}
	}

	if gotNodes {
		return EvaluateResult{Crawler: c.subCrawler(nodeResults)}, nil
	}
	if scalars == nil {
		scalars = []any{}
	}
	return EvaluateResult{Values: scalars}, nil
}

// crawlerNodeRef is a node of a crawler's list as the XPath evaluator reads it: an attribute
// node as the attribute it is, so that the axes around its owner start at the owner.
func crawlerNodeRef(node CrawlerNode) xpNodeRef {
	if node.IsAttribute() {
		return xpNodeRef{kind: refAttribute, node: node.Node, index: node.Attr}
	}
	return xpNodeRef{kind: refNode, node: node.Node}
}

// Attr returns the value of the attribute of the first node, and whether the node has it,
// matching `Crawler::attr($attribute, null)`. On an attribute node PHP stops with a fatal `Error`;
// the port returns [ErrNotAnElement].
func (c *Crawler) Attr(attribute string) (string, bool, error) {
	element, err := c.requireElement()
	if err != nil {
		return "", false, err
	}
	value, has := element.Node.attr(attribute)
	return value, has, nil
}

// AttrOr returns the value of the attribute of the first node, or defaultValue when the list is
// empty or the node has no such attribute, matching `Crawler::attr($attribute, $default)`.
func (c *Crawler) AttrOr(attribute, defaultValue string) string {
	value, has, err := c.Attr(attribute)
	if err != nil || !has {
		return defaultValue
	}
	return value
}

// NodeName returns the `nodeName` of the first node, matching `Crawler::nodeName()`.
func (c *Crawler) NodeName() (string, error) {
	first, err := c.requireFirst()
	if err != nil {
		return "", err
	}
	return first.NodeName(), nil
}

// Text returns the text of the first node, matching `Crawler::text(null, $normalizeWhitespace)`:
// with the whitespace normalized, or as it is when normalize is false. On an attribute node this
// is its value.
func (c *Crawler) Text(normalize ...bool) (string, error) {
	first, err := c.requireFirst()
	if err != nil {
		return "", err
	}
	raw := first.Value()
	if len(normalize) > 0 && !normalize[0] {
		return raw, nil
	}
	return normalizeWhitespace(raw), nil
}

// TextOr returns the text of the first node, or defaultValue when the list is empty, matching
// `Crawler::text($default, $normalizeWhitespace)`.
func (c *Crawler) TextOr(defaultValue string, normalize ...bool) string {
	text, err := c.Text(normalize...)
	if err != nil {
		return defaultValue
	}
	return text
}

// InnerText returns the first text child of the first node, skipping children of whitespace only
// when the whitespace is normalized, matching `Crawler::innerText($normalizeWhitespace)`. On an
// attribute node this is its value.
func (c *Crawler) InnerText(normalize ...bool) (string, error) {
	first, err := c.requireFirst()
	if err != nil {
		return "", err
	}
	normalized := len(normalize) == 0 || normalize[0]
	if first.IsAttribute() {
		value := first.Value()
		if normalized {
			return normalizeWhitespace(value), nil
		}
		return value, nil
	}
	for child := first.Node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != TextNode && child.Type != CDATASectionNode {
			continue
		}
		if !normalized {
			return child.Data, nil
		}
		if phpTrim(child.Data) != "" {
			return normalizeWhitespace(child.Data), nil
		}
	}
	return "", nil
}

// HTML returns the inner HTML of the first node, matching `Crawler::html()`: on an attribute
// node, its value escaped as text.
func (c *Crawler) HTML() (string, error) {
	first, err := c.requireFirst()
	if err != nil {
		return "", err
	}
	return first.HTML(), nil
}

// HTMLOr returns the inner HTML of the first node, or defaultValue when the list is empty,
// matching `Crawler::html($default)`.
func (c *Crawler) HTMLOr(defaultValue string) string {
	html, err := c.HTML()
	if err != nil {
		return defaultValue
	}
	return html
}

// OuterHTML returns the first node as HTML, matching `Crawler::outerHtml()`: on an attribute
// node, ` name="value"`, with a leading space.
func (c *Crawler) OuterHTML() (string, error) {
	first, err := c.requireFirst()
	if err != nil {
		return "", err
	}
	return first.OuterHTML(), nil
}

// Extract reads attributes (or `_text` and `_name`) from every node of the list, matching
// `Crawler::extract($attributes)`: one row per node, aligned with attributes.
//
// On an attribute node `_text` is its value and `_name` its name; another attribute gives an
// empty string, where PHP stops with a fatal `Error`.
func (c *Crawler) Extract(attributes []string) [][]string {
	out := make([][]string, 0, len(c.nodes))
	for _, node := range c.nodes {
		row := make([]string, len(attributes))
		for i, attribute := range attributes {
			row[i] = extractedAttribute(node, attribute)
		}
		out = append(out, row)
	}
	return out
}

// ExtractOne reads one attribute (or `_text` or `_name`) from every node of the list, as
// `Crawler::extract([$attribute])` gives it.
func (c *Crawler) ExtractOne(attribute string) []string {
	rows := c.Extract([]string{attribute})
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = row[0]
	}
	return out
}

func extractedAttribute(node CrawlerNode, attribute string) string {
	switch attribute {
	case "_text":
		return node.Value()
	case "_name":
		return node.NodeName()
	}
	if element := node.DocumentNode(); element != nil && element.Type == ElementNode {
		return element.GetAttribute(attribute)
	}
	return ""
}

// SelectLink returns the `<a>` elements whose text, or the `alt` of an `<img>` in them, contains
// value, matching `Crawler::selectLink($value)`.
func (c *Crawler) SelectLink(value string) (*Crawler, error) {
	lit := XPathLiteral(" " + value + " ")
	xpath := "descendant-or-self::a[contains(concat(' ', normalize-space(string(.)), ' '), " + lit +
		") or ./img[contains(concat(' ', normalize-space(string(@alt)), ' '), " + lit + ")]]"
	return c.filterRelativeXPath(xpath)
}

// SelectImage returns the `<img>` elements whose `alt` contains value, matching
// `Crawler::selectImage($value)`.
func (c *Crawler) SelectImage(value string) (*Crawler, error) {
	xpath := "descendant-or-self::img[contains(normalize-space(string(@alt)), " + XPathLiteral(value) + ")]"
	return c.filterRelativeXPath(xpath)
}

// SelectButton returns the submit buttons whose text, value, `alt`, `id` or `name` contains
// value, matching `Crawler::selectButton($value)`.
func (c *Crawler) SelectButton(value string) (*Crawler, error) {
	lowerType := `translate(@type, "ABCDEFGHIJKLMNOPQRSTUVWXYZ", "abcdefghijklmnopqrstuvwxyz")`
	spaced := XPathLiteral(" " + value + " ")
	exact := XPathLiteral(value)
	xpath := "descendant-or-self::input[((contains(" + lowerType + ", \"submit\") or contains(" + lowerType +
		", \"button\")) and contains(concat(' ', normalize-space(string(@value)), ' '), " + spaced + ")) or (contains(" +
		lowerType + ", \"image\") and contains(concat(' ', normalize-space(string(@alt)), ' '), " + spaced + ")) or @id=" +
		exact + " or @name=" + exact + "] | descendant-or-self::button[contains(concat(' ', normalize-space(string(.)), ' '), " +
		spaced + ") or contains(concat(' ', normalize-space(string(@value)), ' '), " + spaced + ") or @id=" + exact +
		" or @name=" + exact + "]"
	return c.filterRelativeXPath(xpath)
}

// Link returns the link of the first node of the list, matching `Crawler::link($method)`: an
// `<a>`, `<area>` or `<link>` element, with the method "GET" when none is given.
func (c *Crawler) Link(method ...string) (*Link, error) {
	element, err := c.requireElement()
	if err != nil {
		return nil, err
	}
	m := ""
	if len(method) > 0 {
		m = method[0]
	}
	return NewLink(element.Node, c.baseHref, m)
}

// Links returns the link of every node of the list, each with the method "GET", matching
// `Crawler::links()`.
func (c *Crawler) Links() ([]*Link, error) {
	out := make([]*Link, 0, len(c.nodes))
	for _, node := range c.nodes {
		if err := c.requireListElement(node); err != nil {
			return nil, err
		}
		link, err := NewLink(node.Node, c.baseHref, "GET")
		if err != nil {
			return nil, err
		}
		out = append(out, link)
	}
	return out, nil
}

// Image returns the image of the first node of the list, matching `Crawler::image()`: an `<img>`
// element.
func (c *Crawler) Image() (*Image, error) {
	element, err := c.requireElement()
	if err != nil {
		return nil, err
	}
	return NewImage(element.Node, c.baseHref)
}

// Images returns the image of every node of the list, matching `Crawler::images()`.
func (c *Crawler) Images() ([]*Image, error) {
	out := make([]*Image, 0, len(c.nodes))
	for _, node := range c.nodes {
		if err := c.requireListElement(node); err != nil {
			return nil, err
		}
		image, err := NewImage(node.Node, c.baseHref)
		if err != nil {
			return nil, err
		}
		out = append(out, image)
	}
	return out, nil
}

// Form returns the form of the first node of the list: a `<form>` element, or a submit button
// whose form it finds, with values set first and method overriding the form's own when it is not
// empty. It matches `Crawler::form(?array $values = null, ?string $method = null)`. Values are
// in the order PHP's array has them; [InputValues] builds them from a map.
func (c *Crawler) Form(values []ValuePair, method ...string) (*Form, error) {
	element, err := c.requireElement()
	if err != nil {
		return nil, err
	}
	m := ""
	if len(method) > 0 {
		m = method[0]
	}
	form, err := newForm(element.Node, c.uri, m, c.baseHref)
	if err != nil {
		return nil, err
	}
	form.doc = c.document
	if values != nil {
		if err := form.SetValues(values); err != nil {
			return nil, err
		}
	}
	return form, nil
}

// requireFirst is the first node of a non-empty list that has a document.
func (c *Crawler) requireFirst() (CrawlerNode, error) {
	if c.IsEmpty() || c.document == nil {
		return CrawlerNode{}, ErrEmptyNodeList
	}
	return c.nodes[0], nil
}

// requireElement is the first node as an element, as `Crawler::link()`, `Image()` and `Form()`
// need it.
func (c *Crawler) requireElement() (CrawlerNode, error) {
	first, err := c.requireFirst()
	if err != nil {
		return CrawlerNode{}, err
	}
	if err := c.requireElementNode(first); err != nil {
		return CrawlerNode{}, err
	}
	return first, nil
}

func (c *Crawler) requireElementNode(node CrawlerNode) error {
	if node.DocumentNode() != nil && node.Node.Type == ElementNode {
		return nil
	}
	return notAnElement(c.phpDebugType(node))
}

// requireListElement is the node as an element, with the message of `Crawler::links()` and
// `Images()`, which check every node of the list.
func (c *Crawler) requireListElement(node CrawlerNode) error {
	if node.DocumentNode() != nil && node.Node.Type == ElementNode {
		return nil
	}
	return notElementList(c.phpDebugType(node))
}

// rootOf is the document node of a node, or of the element owning an attribute.
func (c *Crawler) rootOf(node CrawlerNode) CrawlerNode {
	root := rootNodeOf(node.Node)
	return CrawlerNode{Node: root, Attr: -1}
}

// parentOf is the parent of a node as PHP's `DOM` has it: the owner of an attribute node.
func (c *Crawler) parentOf(node CrawlerNode) (CrawlerNode, bool) {
	if node.IsAttribute() {
		return CrawlerNode{Node: node.Node, Attr: -1}, true
	}
	if node.Node != nil && node.Node.Parent != nil {
		return CrawlerNode{Node: node.Node.Parent, Attr: -1}, true
	}
	return CrawlerNode{}, false
}

// phpDebugType is the class PHP's `get_debug_type()` reports for a node of the list.
func (c *Crawler) phpDebugType(node CrawlerNode) string {
	if node.IsAttribute() {
		return "DOMAttr"
	}
	return phpNodeTypeOf(node.Node)
}

func (c *Crawler) filterRelativeXPath(xpath string) (*Crawler, error) {
	// PHP queries once per node, so with no node the expression is never read.
	if c.document == nil || c.IsEmpty() {
		return c.subCrawler(nil), nil
	}
	expr, err := parseXPath(xpath, c.limits)
	if err != nil {
		return nil, err
	}
	prefixes := findNamespacePrefixes(xpath)

	everywhere := c.namespacesEverywhere(prefixes)
	evaluation := newXPEvalCtx(c.document)
	var matched []CrawlerNode
	seen := map[CrawlerNode]bool{}
	for _, node := range c.nodes {
		value, err := evaluation.evaluate(expr, crawlerNodeRef(node), c.namespacesForNode(node, everywhere, prefixes))
		if err != nil {
			return nil, err
		}
		if value.kind == xpValNodeSet {
			for _, ref := range value.nodes {
				c.collect(ref, seen, &matched)
			}
		}
	}
	return c.subCrawler(matched), nil
}

func (c *Crawler) matchingNodes(selector string, root CrawlerNode) ([]CrawlerNode, error) {
	if c.document == nil {
		return nil, nil
	}
	converter, err := cssConverter(c.isHTML, c.limits)
	if err != nil {
		return nil, err
	}
	xpath, err := converter.ToXPath(selector)
	if err != nil {
		return nil, convertCSSError(err)
	}
	expr, err := parseXPath(xpath, c.limits)
	if err != nil {
		return nil, err
	}
	prefixes := findNamespacePrefixes(xpath)
	value, err := newXPEvalCtx(c.document).evaluate(expr, xpNodeRef{kind: refNode, node: root.Node}, c.namespacesForNode(root, c.namespacesEverywhere(prefixes), prefixes))
	if err != nil {
		return nil, err
	}
	if value.kind != xpValNodeSet {
		return nil, nil
	}
	var out []CrawlerNode
	seen := map[CrawlerNode]bool{}
	for _, ref := range value.nodes {
		c.collect(ref, seen, &out)
	}
	return out, nil
}

// namespacesEverywhere is what the prefixes of an expression are bound to where the scope of a
// node binds them nowhere: what was registered, else what the document declares anywhere under
// the default prefix. It is the same for every node of a document, and read once per expression.
func (c *Crawler) namespacesEverywhere(prefixes []string) map[string]string {
	if len(prefixes) == 0 {
		return nil
	}
	resolved := map[string]string{}
	for _, prefix := range prefixes {
		if uri, registered := c.namespaces[prefix]; registered {
			resolved[prefix] = uri
		} else if uri, found := c.document.discoverNamespace(prefix, c.defaultNamespacePrefix); found {
			resolved[prefix] = uri
		}
	}
	return resolved
}

// namespacesForNode is what the prefixes of an expression are bound to for a node: what the
// document declares around it, else everywhere, as [Crawler.namespacesEverywhere] has it. PHP
// resolves the namespace of an attribute node in the scope of the element owning it.
func (c *Crawler) namespacesForNode(node CrawlerNode, everywhere map[string]string, prefixes []string) map[string]string {
	if len(prefixes) == 0 || node.Node == nil || (!node.IsAttribute() && node.Node.Type == DocumentNode) {
		return everywhere
	}
	var resolved map[string]string
	for _, prefix := range prefixes {
		uri, ok := node.Node.LookupNamespaceURI(prefix)
		if !ok || uri == everywhere[prefix] {
			continue
		}
		if resolved == nil {
			resolved = make(map[string]string, len(everywhere)+1)
			for prefix, uri := range everywhere {
				resolved[prefix] = uri
			}
		}
		resolved[prefix] = uri
	}
	if resolved == nil {
		return everywhere
	}
	return resolved
}

// cssConverter is the converter a CSS selector is read with: HTML mode, and the selector limits.
func cssConverter(html bool, limits Limits) (*cssselector.Converter, error) {
	return cssselector.NewConverter(cssselector.WithHTML(html), cssselector.WithLimits(limits.SelectorLimits))
}

// convertCSSError makes an error of the cssselector package an *Error: the port's limit error,
// or the error of the kind PHP's exception has.
func convertCSSError(err error) error {
	var limit *cssselector.LimitError
	if errors.As(err, &limit) {
		return limitExceeded(limit.Limit, limit.Max)
	}
	if errors.Is(err, cssselector.ErrExpression) {
		return &Error{Kind: KindCssExpression, Message: err.Error(), cause: err}
	}
	return &Error{Kind: KindCssSyntax, Message: err.Error(), cause: err}
}

func (c *Crawler) collect(ref xpNodeRef, seen map[CrawlerNode]bool, out *[]CrawlerNode) {
	node := CrawlerNode{Node: ref.node, Attr: -1}
	switch ref.kind {
	case refAttribute:
		node.Attr = ref.index
	case refNamespace:
		// A crawler never lists a namespace node.
		return
	}
	// The document node stands for the document element, and a document without one adds
	// nothing.
	if node.Node != nil && node.Node.Type == DocumentNode && !node.IsAttribute() {
		if node.Node.OwnerDocument == nil || node.Node.OwnerDocument.DocumentElement == nil {
			return
		}
		node = CrawlerNode{Node: node.Node.OwnerDocument.DocumentElement, Attr: -1}
	}
	if !seen[node] {
		seen[node] = true
		*out = append(*out, node)
	}
}

func (c *Crawler) subCrawler(nodes []CrawlerNode) *Crawler {
	listed := make(map[CrawlerNode]bool, len(nodes))
	for _, node := range nodes {
		listed[node] = true
	}
	namespaces := make(map[string]string, len(c.namespaces))
	for prefix, uri := range c.namespaces {
		namespaces[prefix] = uri
	}
	return &Crawler{
		document:               c.document,
		nodes:                  nodes,
		listed:                 listed,
		uri:                    c.uri,
		hasURI:                 c.hasURI,
		baseHref:               c.baseHref,
		hasBase:                c.hasBase,
		isHTML:                 c.isHTML,
		defaultNamespacePrefix: c.defaultNamespacePrefix,
		namespaces:             namespaces,
		limits:                 c.limits,
	}
}

func containsCrawlerNode(nodes []CrawlerNode, node CrawlerNode) bool {
	for _, candidate := range nodes {
		if candidate == node {
			return true
		}
	}
	return false
}
