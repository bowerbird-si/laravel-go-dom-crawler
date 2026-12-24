package domcrawler

import "github.com/bowerbird-si/laravel-go-dom-crawler/cssselector"

// Limits bounds resource consumption when parsing untrusted HTML/XML documents,
// compiling CSS selectors, and evaluating XPath expressions. Zero values fall
// back to [DefaultLimits].
type Limits struct {
	// MaxDocumentBytes bounds the raw byte size of an HTML or XML document.
	// Default: 16 MiB.
	MaxDocumentBytes int
	// MaxNestingDepth bounds the nesting depth of a document's nodes, text included.
	// Default: 256.
	MaxNestingDepth int
	// MaxNodes bounds the total number of DOM nodes of a document, its root included.
	// Default: 200,000.
	MaxNodes int
	// MaxXPathBytes bounds the byte length of an XPath expression.
	// Default: 64 KiB.
	MaxXPathBytes int
	// MaxXPathDepth bounds the nesting depth of an XPath expression: every operator chain
	// (`a or b or c`), bracket, predicate and function argument nests one level.
	// Default: 256.
	MaxXPathDepth int
	// MaxXPathSteps bounds evaluation steps per XPath evaluation to prevent
	// quadratic or exponential CPU exhaustion on crafted expressions.
	// Default: 1,000,000.
	MaxXPathSteps int
	// MaxFormFieldDepth bounds the bracket depth in form field names like `a[b][c]`.
	// Default: 64.
	MaxFormFieldDepth int
	// MaxInputVars bounds the variables read from the query string of a GET form's action, where
	// PHP drops those after its `max_input_vars`. Default: 1,000, as in PHP.
	MaxInputVars int
	// SelectorLimits bounds CSS selector parsing and caching.
	SelectorLimits cssselector.Limits
}

func DefaultLimits() Limits {
	return Limits{
		MaxDocumentBytes:  16 << 20,
		MaxNestingDepth:   256,
		MaxNodes:          200_000,
		MaxXPathBytes:     64 << 10,
		MaxXPathDepth:     256,
		MaxXPathSteps:     1_000_000,
		MaxFormFieldDepth: 64,
		MaxInputVars:      1_000,
		SelectorLimits:    cssselector.DefaultLimits(),
	}
}

func (l Limits) normalized() (Limits, error) {
	def := DefaultLimits()
	if l.MaxDocumentBytes < 0 || l.MaxNestingDepth < 0 || l.MaxNodes < 0 ||
		l.MaxXPathBytes < 0 || l.MaxXPathDepth < 0 || l.MaxXPathSteps < 0 ||
		l.MaxFormFieldDepth < 0 || l.MaxInputVars < 0 {
		return Limits{}, newError(KindInvalidFieldOperation, "Limits must be non-negative.")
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
	if l.MaxFormFieldDepth == 0 {
		l.MaxFormFieldDepth = def.MaxFormFieldDepth
	}
	if l.MaxInputVars == 0 {
		l.MaxInputVars = def.MaxInputVars
	}
	// Validate selector limits via NewConverter check.
	if _, err := cssselector.NewConverter(cssselector.WithLimits(l.SelectorLimits)); err != nil {
		return Limits{}, newError(KindInvalidFieldOperation, "Invalid selector limits: %v", err)
	}
	return l, nil
}
