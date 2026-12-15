package laraveldomcrawler

import (
	"fmt"

	domcrawler "github.com/bowerbird-si/laravel-go-dom-crawler"
	"github.com/bowerbird-si/laravel-go-dom-crawler/cssselector"
)

// Config holds application defaults for the Laravel DOM Crawler adapter.
// Start with [DefaultConfig] and change only the fields your application needs.
type Config struct {
	// DefaultURI is applied when crawling HTML/XML strings without an explicit
	// [domcrawler.WithURI] option.
	DefaultURI string
	// DefaultBaseHref is applied when crawling without an explicit
	// [domcrawler.WithBaseHref] option.
	DefaultBaseHref string
	// DefaultCharset is applied when parsing HTML/XML without an explicit
	// [domcrawler.WithCharset] option.
	DefaultCharset string
	// Limits bounds document size, nesting depth, node count, CSS selector
	// complexity, and XPath evaluation steps.
	Limits domcrawler.Limits
}

// DefaultConfig returns a Config using [domcrawler.DefaultLimits].
func DefaultConfig() Config {
	return Config{
		Limits: domcrawler.DefaultLimits(),
	}
}

// Validate checks that the configured limits are valid.
func (c Config) Validate() error {
	if _, err := domcrawler.New(domcrawler.WithLimits(c.Limits)); err != nil {
		return fmt.Errorf("laraveldomcrawler: %w", err)
	}
	if _, err := cssselector.NewConverter(cssselector.WithLimits(c.Limits.SelectorLimits)); err != nil {
		return fmt.Errorf("laraveldomcrawler: %w", err)
	}
	return nil
}

func (c Config) crawlerOptions(extra []domcrawler.Option) []domcrawler.Option {
	opts := make([]domcrawler.Option, 0, 4+len(extra))
	opts = append(opts, domcrawler.WithLimits(c.Limits))
	if c.DefaultURI != "" {
		opts = append(opts, domcrawler.WithURI(c.DefaultURI))
	}
	if c.DefaultBaseHref != "" {
		opts = append(opts, domcrawler.WithBaseHref(c.DefaultBaseHref))
	}
	if c.DefaultCharset != "" {
		opts = append(opts, domcrawler.WithCharset(c.DefaultCharset))
	}
	return append(opts, extra...)
}
