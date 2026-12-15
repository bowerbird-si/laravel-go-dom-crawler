package cssselector

import "fmt"

// Limits bounds CSS selector parsing, translation complexity, and cache memory.
// Zero values use the defaults from [DefaultLimits] except MaxCachedItems where
// a negative value disables caching.
type Limits struct {
	// MaxSelectorBytes bounds the byte length of an input CSS selector string.
	// Default: 65536 (64 KiB).
	MaxSelectorBytes int
	// MaxParts bounds the number of simple selectors and combinators per selector
	// in a selector list, matching Symfony's Parser::MAX_PARTS (512).
	MaxParts int
	// MaxNestingDepth bounds nesting of :is() and :where(), matching Symfony's
	// Parser::NESTING_LIMIT (16).
	MaxNestingDepth int
	// MaxHasNestingDepth bounds nesting of :has(), matching Symfony's
	// Parser::HAS_NESTING_LIMIT (16).
	MaxHasNestingDepth int
	// MaxCachedItems bounds the per-Converter LRU cache size, matching Symfony's
	// CssSelectorConverter::$maxCachedItems (1024). Set negative to disable caching.
	MaxCachedItems int
}

// DefaultLimits returns the default selector complexity and cache limits.
func DefaultLimits() Limits {
	return Limits{
		MaxSelectorBytes:   64 << 10,
		MaxParts:           512,
		MaxNestingDepth:    16,
		MaxHasNestingDepth: 16,
		MaxCachedItems:     1024,
	}
}

func (l Limits) normalized() (Limits, error) {
	def := DefaultLimits()
	if l.MaxSelectorBytes < 0 {
		return Limits{}, fmt.Errorf("%w: MaxSelectorBytes must be non-negative", ErrExpression)
	}
	if l.MaxParts < 0 {
		return Limits{}, fmt.Errorf("%w: MaxParts must be non-negative", ErrExpression)
	}
	if l.MaxNestingDepth < 0 {
		return Limits{}, fmt.Errorf("%w: MaxNestingDepth must be non-negative", ErrExpression)
	}
	if l.MaxHasNestingDepth < 0 {
		return Limits{}, fmt.Errorf("%w: MaxHasNestingDepth must be non-negative", ErrExpression)
	}
	if l.MaxSelectorBytes == 0 {
		l.MaxSelectorBytes = def.MaxSelectorBytes
	}
	if l.MaxParts == 0 {
		l.MaxParts = def.MaxParts
	}
	if l.MaxNestingDepth == 0 {
		l.MaxNestingDepth = def.MaxNestingDepth
	}
	if l.MaxHasNestingDepth == 0 {
		l.MaxHasNestingDepth = def.MaxHasNestingDepth
	}
	if l.MaxCachedItems == 0 {
		l.MaxCachedItems = def.MaxCachedItems
	}
	return l, nil
}
