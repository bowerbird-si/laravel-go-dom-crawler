// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT). See NOTICE.

package domcrawler

// Link represents an HTML link element (an `<a>`, `<area>` or `<link>` element) with its URI
// resolved, matching Symfony's `Symfony\Component\DomCrawler\Link`.
type Link struct {
	node       *Node
	currentURI string
	method     string
}

// NewLink creates a [Link] from an `<a>`, `<area>` or `<link>` element, matching
// `new Link($node, $currentUri, $method)`: currentURI is the page's URI, and method "GET" when
// empty.
//
// It returns [ErrInvalidNode] where PHP throws `LogicException` for a node of another tag, and
// [ErrRelativeURIWithoutBase] for a relative `href` without an absolute `http` or `file` base URI.
func NewLink(node *Node, currentURI string, method string) (*Link, error) {
	if node == nil || node.Type != ElementNode {
		return nil, notAnElement(phpNodeTypeOf(node))
	}
	if node.Name != "a" && node.Name != "area" && node.Name != "link" {
		return nil, newError(KindLogic, "Unable to navigate from a \"%s\" tag.", node.Name)
	}

	if err := validateElementBaseURI(node.GetAttribute("href"), currentURI); err != nil {
		return nil, err
	}

	m := asciiUppercase(method)
	if m == "" {
		m = "GET"
	}

	return &Link{
		node:       node,
		currentURI: currentURI,
		method:     m,
	}, nil
}

// Node returns the underlying element, matching `Link::getNode()`.
func (l *Link) Node() *Node { return l.node }

// NodeName returns the element's tag name: `a`, `area` or `link`.
func (l *Link) NodeName() string { return l.node.NodeName() }

// Method returns the HTTP method in upper case, `"GET"` when none was given, matching
// `Link::getMethod()`.
func (l *Link) Method() string {
	return l.method
}

// URI returns the absolute URI of the link's `href` attribute, matching `Link::getUri()`.
func (l *Link) URI() (string, error) {
	return resolveAgainstURI(l.node.GetAttribute("href"), l.currentURI)
}

// Image represents an HTML image element (an `<img>` element) with its URI resolved, matching
// Symfony's `Symfony\Component\DomCrawler\Image`.
type Image struct {
	node       *Node
	currentURI string
}

// NewImage creates an [Image] from an `<img>` element, matching `new Image($node, $currentUri)`.
//
// The errors are those of [NewLink].
func NewImage(node *Node, currentURI string) (*Image, error) {
	if node == nil || node.Type != ElementNode {
		return nil, notAnElement(phpNodeTypeOf(node))
	}
	if node.Name != "img" {
		return nil, newError(KindLogic, "Unable to visualize a \"%s\" tag.", node.Name)
	}

	if err := validateElementBaseURI(node.GetAttribute("src"), currentURI); err != nil {
		return nil, err
	}

	return &Image{
		node:       node,
		currentURI: currentURI,
	}, nil
}

// Node returns the underlying `<img>` element, matching `Image::getNode()`.
func (img *Image) Node() *Node { return img.node }

// NodeName returns the element's tag name, `img`.
func (img *Image) NodeName() string { return img.node.NodeName() }

// Method returns "GET", matching Symfony's Image::getMethod().
func (img *Image) Method() string { return "GET" }

// URI resolves the image's src attribute against its base URI.
func (img *Image) URI() (string, error) {
	return resolveAgainstURI(img.node.GetAttribute("src"), img.currentURI)
}

// phpNodeTypeOf is the class PHP's `get_debug_type()` reports for a node, "null" for none.
func phpNodeTypeOf(node *Node) string {
	if node == nil {
		return "null"
	}
	return node.phpNodeType()
}

// asciiUppercase is PHP's `strtoupper()`: the case of ASCII letters only.
func asciiUppercase(s string) string {
	hasUpper := false
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 'a' && c <= 'z' {
			hasUpper = true
			break
		}
	}
	if !hasUpper {
		return s
	}
	out := []byte(s)
	for i, c := range out {
		if c >= 'a' && c <= 'z' {
			out[i] = c - 'a' + 'A'
		}
	}
	return string(out)
}
