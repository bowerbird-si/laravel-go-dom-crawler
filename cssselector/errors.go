// Provenance: ported from symfony/css-selector v8.2.1 (MIT), derived from
// cssselect v0.7.1 (BSD-3-Clause). See NOTICE and LICENSES/BSD-3-Clause.txt.

package cssselector

import (
	"errors"
	"fmt"
)

var (
	// ErrSyntax reports a CSS selector syntax error (Symfony's SyntaxErrorException).
	ErrSyntax = errors.New("cssselector: syntax error")
	// ErrExpression reports an unsupported or invalid translation expression
	// (Symfony's ExpressionErrorException).
	ErrExpression = errors.New("cssselector: expression error")
	// ErrInternal reports an unexpected internal parser error
	// (Symfony's InternalErrorException).
	ErrInternal = errors.New("cssselector: internal error")
	// ErrLimitExceeded reports that a selector exceeded a configured complexity
	// or size limit.
	ErrLimitExceeded = errors.New("cssselector: limit exceeded")
)

func syntaxError(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrSyntax}, args...)...)
}

func expressionError(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrExpression}, args...)...)
}

func limitError(format string, args ...any) error {
	return fmt.Errorf("%w: %w: "+format, append([]any{ErrSyntax, ErrLimitExceeded}, args...)...)
}
