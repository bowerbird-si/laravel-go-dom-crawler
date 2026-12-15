// Provenance: ported from symfony/css-selector v8.2.1 (MIT), derived from
// cssselect v0.7.1 (BSD-3-Clause). See NOTICE and LICENSES/BSD-3-Clause.txt.

package cssselector

import (
	"container/list"
	"sync"
)

// DefaultPrefix is the default XPath axis prefix used by [Converter.ToXPath],
// matching Symfony's CssSelectorConverter::toXPath($cssExpr, 'descendant-or-self::').
const DefaultPrefix = "descendant-or-self::"

type config struct {
	html   bool
	limits Limits
}

func defaultConfig() config {
	return config{
		html:   true,
		limits: DefaultLimits(),
	}
}

// Option configures a [Converter] or [Parse] call.
type Option func(*config)

// WithHTML selects HTML mode (default true) or XML mode (false), matching
// Symfony's CssSelectorConverter::__construct(bool $html = true).
func WithHTML(html bool) Option {
	return func(c *config) {
		c.html = html
	}
}

// WithLimits sets selector complexity and LRU cache bounds.
func WithLimits(limits Limits) Option {
	return func(c *config) {
		c.limits = limits
	}
}

type cacheEntry struct {
	key   string
	value string
}

// Converter compiles CSS selectors into XPath 1.0 expressions and caches
// translated results in a bounded thread-safe LRU cache. It mirrors Symfony's
// Symfony\Component\CssSelector\CssSelectorConverter.
type Converter struct {
	translator *translator
	maxCached  int

	mu    sync.Mutex
	order *list.List
	items map[string]*list.Element
}

// NewConverter returns a Converter configured with opts. By default HTML mode
// is enabled and [DefaultLimits] apply.
func NewConverter(opts ...Option) (*Converter, error) {
	cfg := defaultConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	limits, err := cfg.limits.normalized()
	if err != nil {
		return nil, err
	}

	c := &Converter{
		translator: newTranslator(cfg.html, limits),
		maxCached:  limits.MaxCachedItems,
	}
	if c.maxCached > 0 {
		c.order = list.New()
		c.items = make(map[string]*list.Element)
	}
	return c, nil
}

// NewHTMLConverter returns a Converter configured for HTML documents with default limits.
func NewHTMLConverter() *Converter {
	c, _ := NewConverter(WithHTML(true))
	return c
}

// NewXMLConverter returns a Converter configured for XML documents with default limits.
func NewXMLConverter() *Converter {
	c, _ := NewConverter(WithHTML(false))
	return c
}

// ToXPath translates a CSS selector expression into an XPath 1.0 expression
// prefixed with [DefaultPrefix] ("descendant-or-self::"), matching Symfony's
// CssSelectorConverter::toXPath($cssExpr).
func (c *Converter) ToXPath(cssExpr string) (string, error) {
	return c.ToXPathWithPrefix(cssExpr, DefaultPrefix)
}

// ToXPathWithPrefix translates a CSS selector expression into an XPath 1.0
// expression using the supplied prefix, matching Symfony's
// CssSelectorConverter::toXPath($cssExpr, $prefix).
func (c *Converter) ToXPathWithPrefix(cssExpr, prefix string) (string, error) {
	if c.maxCached > 0 {
		key := prefix + "\x00" + cssExpr
		c.mu.Lock()
		if el, ok := c.items[key]; ok {
			c.order.MoveToBack(el)
			val := el.Value.(cacheEntry).value
			c.mu.Unlock()
			return val, nil
		}
		c.mu.Unlock()

		xpath, err := c.translator.cssToXPath(cssExpr, prefix)
		if err != nil {
			return "", err
		}

		c.mu.Lock()
		if el, ok := c.items[key]; ok {
			c.order.MoveToBack(el)
		} else {
			if c.order.Len() >= c.maxCached {
				oldest := c.order.Front()
				if oldest != nil {
					c.order.Remove(oldest)
					delete(c.items, oldest.Value.(cacheEntry).key)
				}
			}
			c.items[key] = c.order.PushBack(cacheEntry{key: key, value: xpath})
		}
		c.mu.Unlock()
		return xpath, nil
	}

	return c.translator.cssToXPath(cssExpr, prefix)
}

// CacheLen returns the number of cached XPath translations currently stored.
func (c *Converter) CacheLen() int {
	if c.maxCached <= 0 {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.order.Len()
}
