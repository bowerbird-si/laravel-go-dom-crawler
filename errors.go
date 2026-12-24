// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT). See NOTICE.

package domcrawler

import "fmt"

// ErrorKind names the condition an [Error] reports. Each kind stands for the exception PHP's
// crawler throws for the same condition; [PHPErrorClass] gives its class.
type ErrorKind uint8

const (
	// KindEmptyNodeList: an operation that needs a node found the crawler empty.
	KindEmptyNodeList ErrorKind = iota + 1
	// KindUninitializedCrawler: an operation that needs a document found none.
	KindUninitializedCrawler
	// KindCrossDocumentNode: nodes of two documents in one crawler.
	KindCrossDocumentNode
	// KindCssSyntax: a CSS selector that does not parse.
	KindCssSyntax
	// KindCssExpression: a CSS selector this port does not translate.
	KindCssExpression
	// KindXPathSyntax: an XPath expression libxml2 refuses, or that fails on the values it meets.
	KindXPathSyntax
	// KindUnknownNamespacePrefix: an XPath expression uses a prefix nobody declared.
	KindUnknownNamespacePrefix
	// KindRelativeURIWithoutBase: a relative URI to resolve without a base URI.
	KindRelativeURIWithoutBase
	// KindLogic: an operation the node or the field does not support.
	KindLogic
	// KindNotAnElement: the first node of a list that has to be an element is none.
	KindNotAnElement
	// KindNotElementList: a node of a list that has to hold elements only is none.
	KindNotElementList
	// KindMissingFormAncestor: a submit button without its form.
	KindMissingFormAncestor
	// KindFieldNotFound: a form field name that reaches nothing.
	KindFieldNotFound
	// KindFieldAsArray: a field where PHP uses an array.
	KindFieldAsArray
	// KindInvalidFieldOperation: a value a form field cannot take.
	KindInvalidFieldOperation
	// KindXmlParse: XML that is not well-formed, or that names an encoding PHP cannot read.
	KindXmlParse
	// KindLimitExceeded: a document, a selector or a query over a safety limit.
	KindLimitExceeded
	// KindIo: the temporary copy of an uploaded file could not be made.
	KindIo
)

var (
	// ErrEmptyNodeList reports an operation that needs a node on an empty crawler, where PHP's
	// `Crawler` throws `InvalidArgumentException`.
	ErrEmptyNodeList = &Error{Kind: KindEmptyNodeList, Message: "The current node list is empty."}
	// ErrUninitialized reports evaluating an XPath expression on a crawler without a document,
	// where PHP's `Crawler::evaluate()` throws `LogicException`.
	ErrUninitialized = &Error{Kind: KindUninitializedCrawler, Message: "Cannot evaluate the expression on an uninitialized crawler."}
	// ErrMultipleDocuments reports adding a node of a second document to a crawler, which PHP's
	// `Crawler::addNode()` refuses with `InvalidArgumentException`.
	ErrMultipleDocuments = &Error{Kind: KindCrossDocumentNode, Message: "Attaching DOM nodes from multiple documents in the same crawler is forbidden."}
	// ErrInvalidNode reports an operation the node does not support, as PHP's `LogicException`.
	ErrInvalidNode = &Error{Kind: KindLogic}
	// ErrInvalidArgument reports a value a form field cannot take, as PHP's `InvalidArgumentException`.
	ErrInvalidArgument = &Error{Kind: KindInvalidFieldOperation}
	// ErrFieldNotFound reports a form field name that reaches nothing.
	ErrFieldNotFound = &Error{Kind: KindFieldNotFound}
	// ErrFieldAsArray reports removing, or reaching into, a field where PHP uses it as an array
	// and stops with a fatal `Error`.
	ErrFieldAsArray = &Error{Kind: KindFieldAsArray}
	// ErrRelativeURIWithoutBase reports a relative URI without a base URI.
	ErrRelativeURIWithoutBase = &Error{Kind: KindRelativeURIWithoutBase}
	// ErrInvalidXPath reports an XPath expression that is refused or fails.
	ErrInvalidXPath = &Error{Kind: KindXPathSyntax}
	// ErrUnknownNamespace reports an XPath expression with an undeclared namespace prefix.
	ErrUnknownNamespace = &Error{Kind: KindUnknownNamespacePrefix}
	// ErrLimitExceeded reports a document, selector, or XPath query over a configured safety limit.
	ErrLimitExceeded = &Error{Kind: KindLimitExceeded}
	// ErrXmlParse reports XML that is not well-formed or names an encoding PHP cannot read.
	ErrXmlParse = &Error{Kind: KindXmlParse}
)

// Error is what an operation returns where PHP's crawler throws. Message is the text of PHP's
// exception.
type Error struct {
	Kind ErrorKind
	// Message is PHP's text for the condition.
	Message string
	// Limit and Max name the safety limit that was exceeded, for KindLimitExceeded.
	Limit string
	Max   int
	// cause is the error this one stands for, such as one of the cssselector package.
	cause error
}

func (e *Error) Error() string { return e.Message }

// Unwrap returns the error this one stands for, if any.
func (e *Error) Unwrap() error { return e.cause }

// Is reports whether target is an [Error] that stands for the same condition: this error itself,
// or one of the sentinels, which have a kind and no message.
func (e *Error) Is(target error) bool {
	other, ok := target.(*Error)
	return ok && (other == e || (other.Message == "" && other.Kind == e.Kind))
}

// PHPErrorClass returns the class of the PHP exception err stands for, and "" for nil or for an
// error that is not one of this package's.
func PHPErrorClass(err error) string {
	var e *Error
	if !asError(err, &e) {
		return ""
	}
	switch e.Kind {
	case KindCssSyntax:
		return "SyntaxErrorException"
	case KindCssExpression:
		return "ExpressionErrorException"
	case KindFieldAsArray:
		return "Error"
	case KindUninitializedCrawler, KindMissingFormAncestor, KindLogic:
		return "LogicException"
	case KindXPathSyntax:
		return "XPathException"
	case KindXmlParse:
		return "ValueError"
	case KindLimitExceeded:
		return "LimitExceeded"
	case KindIo:
		return "RuntimeException"
	default:
		return "InvalidArgumentException"
	}
}

func asError(err error, target **Error) bool {
	for err != nil {
		if e, ok := err.(*Error); ok {
			*target = e
			return true
		}
		unwrapper, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = unwrapper.Unwrap()
	}
	return false
}

func newError(kind ErrorKind, format string, args ...any) *Error {
	return &Error{Kind: kind, Message: fmt.Sprintf(format, args...)}
}

func xpathSyntax(format string, args ...any) *Error {
	return newError(KindXPathSyntax, format, args...)
}

func unknownNamespacePrefix(prefix string) *Error {
	return newError(KindUnknownNamespacePrefix, "Could not find a namespace for the prefix: \"%s\".", prefix)
}

func notAnElement(phpType string) *Error {
	return newError(KindNotAnElement, "The selected node should be instance of DOMElement, got \"%s\".", phpType)
}

func notElementList(phpType string) *Error {
	return newError(KindNotElementList, "The current node list should contain only DOMElement instances, \"%s\" found.", phpType)
}

func fieldNotFound(segment string) *Error {
	return newError(KindFieldNotFound, "Unreachable field \"%s\".", segment)
}

func xmlParse(format string, args ...any) *Error {
	return newError(KindXmlParse, "XML parse error: "+format, args...)
}

func limitExceeded(limit string, max int) *Error {
	return &Error{Kind: KindLimitExceeded, Limit: limit, Max: max, Message: fmt.Sprintf("Safety limit exceeded: %s (max %d).", limit, max)}
}

func ioError(format string, args ...any) *Error {
	return newError(KindIo, "I/O error: "+format, args...)
}
