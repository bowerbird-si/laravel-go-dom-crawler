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
	// ErrLimitExceeded reports that a selector exceeded a configured complexity or size limit.
	ErrLimitExceeded = errors.New("cssselector: limit exceeded")
)

// selectorError is what the parser and the translator refuse: Message is the text of the
// exception Symfony throws for it, and Kind tells which: [ErrSyntax] or [ErrExpression].
type selectorError struct {
	Kind    error
	Message string
}

func (e *selectorError) Error() string { return e.Message }

func (e *selectorError) Unwrap() error { return e.Kind }

func syntaxError(format string, args ...any) error {
	return &selectorError{Kind: ErrSyntax, Message: fmt.Sprintf(format, args...)}
}

func expressionError(format string, args ...any) error {
	return &selectorError{Kind: ErrExpression, Message: fmt.Sprintf(format, args...)}
}

// PHPErrorClass returns the class of the Symfony exception err stands for: SyntaxErrorException,
// ExpressionErrorException or LimitExceeded (a safety limit of this port, which PHP does not
// have), and "" for an error that is not one of this package's.
func PHPErrorClass(err error) string {
	switch {
	case errors.Is(err, ErrLimitExceeded):
		return "LimitExceeded"
	case errors.Is(err, ErrExpression):
		return "ExpressionErrorException"
	case errors.Is(err, ErrSyntax):
		return "SyntaxErrorException"
	}
	return ""
}

// LimitError reports a selector over one of the [Limits].
type LimitError struct {
	// Limit names the limit.
	Limit string
	// Max is the limit's bound.
	Max int
}

func (e *LimitError) Error() string {
	return fmt.Sprintf("cssselector: limit %s exceeded (max %d)", e.Limit, e.Max)
}

// Is makes the error answer to [ErrLimitExceeded].
func (e *LimitError) Is(target error) bool { return target == ErrLimitExceeded }
