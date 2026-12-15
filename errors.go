// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT). See NOTICE.

package domcrawler

import (
	"errors"
	"fmt"
)

var (
	// ErrEmptyNodeList reports an operation that requires at least one node in
	// the crawler (Symfony's InvalidArgumentException("The current node list is empty.")).
	ErrEmptyNodeList = errors.New("domcrawler: the current node list is empty")
	// ErrUninitialized reports evaluating an XPath expression on a crawler with
	// no loaded document (Symfony's LogicException).
	ErrUninitialized = errors.New("domcrawler: cannot evaluate expression on an uninitialized crawler")
	// ErrMultipleDocuments reports attaching nodes from different documents to
	// the same crawler.
	ErrMultipleDocuments = errors.New("domcrawler: attaching DOM nodes from multiple documents is forbidden")
	// ErrInvalidNode reports an unexpected DOM node type or element tag (for
	// example calling Link() on a <div> or Form() on a non-form element).
	ErrInvalidNode = errors.New("domcrawler: invalid node")
	// ErrInvalidArgument reports an invalid argument (unreachable field, invalid
	// choice value, invalid error code, invalid limits, etc.).
	ErrInvalidArgument = errors.New("domcrawler: invalid argument")
	// ErrRelativeURIWithoutBase reports resolving a relative URI when no
	// absolute base URI is configured.
	ErrRelativeURIWithoutBase = errors.New("domcrawler: relative URI requires an absolute base URI")
	// ErrInvalidXPath reports a syntax or evaluation error in an XPath 1.0 expression.
	ErrInvalidXPath = errors.New("domcrawler: invalid XPath expression")
	// ErrUnknownNamespace reports an XPath expression referencing an unregistered
	// namespace prefix.
	ErrUnknownNamespace = errors.New("domcrawler: unknown namespace prefix")
	// ErrLimitExceeded reports that a document, selector, or XPath query exceeded
	// a configured security limit.
	ErrLimitExceeded = errors.New("domcrawler: limit exceeded")
)

func invalidArg(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidArgument}, args...)...)
}

func invalidNode(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidNode}, args...)...)
}

func limitExceeded(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrLimitExceeded}, args...)...)
}
