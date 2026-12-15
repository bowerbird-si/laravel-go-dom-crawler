// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT). See NOTICE.

package domcrawler

import (
	"fmt"
	"strings"
)

// Link represents an HTML link element (<a>, <area>, or <link>), matching
// Symfony's Symfony\Component\DomCrawler\Link.
type Link struct {
	node       *Node
	currentURI string
	method     string
}

// NewLink constructs a Link from an <a>, <area>, or <link> element.
// If method is empty, it defaults to "GET".
func NewLink(node *Node, currentURI string, method string) (*Link, error) {
	if node == nil || node.Type != ElementNode {
		return nil, invalidNode("link requires an element node")
	}
	if node.Name != "a" && node.Name != "area" && node.Name != "link" {
		return nil, invalidNode("unable to navigate from a %q tag", node.Name)
	}

	rawURI := node.GetAttribute("href")
	if err := validateElementBaseURI(rawURI, currentURI); err != nil {
		return nil, err
	}

	m := strings.ToUpper(method)
	if m == "" {
		m = "GET"
	}

	return &Link{
		node:       node,
		currentURI: currentURI,
		method:     m,
	}, nil
}

// Node returns the underlying DOM element.
func (l *Link) Node() *Node { return l.node }

// Method returns the uppercase HTTP method associated with the link (default "GET").
func (l *Link) Method() string {
	if l.method == "" {
		return "GET"
	}
	return l.method
}

// URI resolves the link's href attribute against its base URI.
func (l *Link) URI() (string, error) {
	return ResolveURI(l.node.GetAttribute("href"), l.currentURI)
}

// Image represents an HTML image element (<img>), matching Symfony's
// Symfony\Component\DomCrawler\Image.
type Image struct {
	node       *Node
	currentURI string
}

// NewImage constructs an Image from an <img> element.
func NewImage(node *Node, currentURI string) (*Image, error) {
	if node == nil || node.Type != ElementNode {
		return nil, invalidNode("image requires an element node")
	}
	if node.Name != "img" {
		return nil, invalidNode("unable to visualize a %q tag", node.Name)
	}

	rawURI := node.GetAttribute("src")
	if err := validateElementBaseURI(rawURI, currentURI); err != nil {
		return nil, err
	}

	return &Image{
		node:       node,
		currentURI: currentURI,
	}, nil
}

// Node returns the underlying <img> DOM element.
func (img *Image) Node() *Node { return img.node }

// Method returns "GET", matching Symfony's Image::getMethod().
func (img *Image) Method() string { return "GET" }

// URI resolves the image's src attribute against its base URI.
func (img *Image) URI() (string, error) {
	return ResolveURI(img.node.GetAttribute("src"), img.currentURI)
}

func validateElementBaseURI(rawURI, currentURI string) error {
	elementURIIsRelative := !hasURIScheme(phpTrim(rawURI))
	baseURIIsAbsolute := false
	if len(currentURI) >= 4 {
		prefix := strings.ToLower(currentURI[:4])
		baseURIIsAbsolute = prefix == "http" || prefix == "file"
	}
	if elementURIIsRelative && !baseURIIsAbsolute {
		return fmt.Errorf("%w: got base URI %q", ErrRelativeURIWithoutBase, currentURI)
	}
	return nil
}
