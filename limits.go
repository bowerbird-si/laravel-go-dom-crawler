package domcrawler

import "github.com/bowerbird-si/laravel-go-dom-crawler/cssselector"

// Limits bounds resource consumption when parsing untrusted HTML/XML documents,
// compiling CSS selectors, and evaluating XPath expressions. Zero values fall
// back to [DefaultLimits].
type Limits struct {
	// MaxDocumentBytes bounds the raw byte size of an HTML or XML document.
	// Default: 16 MiB.
	MaxDocumentBytes int
	// MaxNestingDepth bounds DOM tree nesting depth during parsing.
	// Default: 256.
	MaxNestingDepth int
	// MaxNodes bounds the total number of DOM nodes created for a document.
	// Default: 200,000.
	MaxNodes int
	// MaxXPathBytes bounds the byte length of an XPath expression.
	// Default: 64 KiB.
	MaxXPathBytes int
	// MaxXPathDepth bounds AST nesting depth when parsing an XPath expression.
	// Default: 64.
	MaxXPathDepth int
	// MaxXPathSteps bounds evaluation steps per XPath evaluation to prevent
	// quadratic or exponential CPU exhaustion on crafted expressions.
	// Default: 1,000,000.
	MaxXPathSteps int
	// MaxUploadFileBytes bounds the size of a file copied by [FileFormField.Upload].
	// Default: 32 MiB.
	MaxUploadFileBytes int64
	// SelectorLimits bounds CSS selector parsing and caching.
	SelectorLimits cssselector.Limits
}

// DefaultLimits returns conservative defaults suitable for untrusted HTML, XML,
// CSS selectors, and XPath queries.
func DefaultLimits() Limits {
	return Limits{
		MaxDocumentBytes:   16 << 20,
		MaxNestingDepth:    256,
		MaxNodes:           200_000,
		MaxXPathBytes:      64 << 10,
		MaxXPathDepth:      64,
		MaxXPathSteps:      1_000_000,
		MaxUploadFileBytes: 32 << 20,
		SelectorLimits:     cssselector.DefaultLimits(),
	}
}

func (l Limits) normalized() (Limits, error) {
	def := DefaultLimits()
	if l.MaxDocumentBytes < 0 || l.MaxNestingDepth < 0 || l.MaxNodes < 0 ||
		l.MaxXPathBytes < 0 || l.MaxXPathDepth < 0 || l.MaxXPathSteps < 0 ||
		l.MaxUploadFileBytes < 0 {
		return Limits{}, invalidArg("limits must be non-negative")
	}
	if l.MaxDocumentBytes == 0 {
		l.MaxDocumentBytes = def.MaxDocumentBytes
	}
	if l.MaxNestingDepth == 0 {
		l.MaxNestingDepth = def.MaxNestingDepth
	}
	if l.MaxNodes == 0 {
		l.MaxNodes = def.MaxNodes
	}
	if l.MaxXPathBytes == 0 {
		l.MaxXPathBytes = def.MaxXPathBytes
	}
	if l.MaxXPathDepth == 0 {
		l.MaxXPathDepth = def.MaxXPathDepth
	}
	if l.MaxXPathSteps == 0 {
		l.MaxXPathSteps = def.MaxXPathSteps
	}
	if l.MaxUploadFileBytes == 0 {
		l.MaxUploadFileBytes = def.MaxUploadFileBytes
	}
	// Validate selector limits via NewConverter check.
	if _, err := cssselector.NewConverter(cssselector.WithLimits(l.SelectorLimits)); err != nil {
		return Limits{}, invalidArg("invalid selector limits: %v", err)
	}
	return l, nil
}
