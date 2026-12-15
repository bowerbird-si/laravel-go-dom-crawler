package laraveldomcrawler

import (
	"testing"

	"go.laravel.com/webtest"

	domcrawler "github.com/bowerbird-si/laravel-go-dom-crawler"
)

// Assertions wraps a [*domcrawler.Crawler] with chainable Go test assertions
// mirroring Symfony's DomCrawler PHPUnit constraints.
type Assertions struct {
	t       testing.TB
	crawler *domcrawler.Crawler
}

// Assert wraps an existing [*domcrawler.Crawler] for chainable test assertions.
func Assert(t testing.TB, crawler *domcrawler.Crawler) *Assertions {
	t.Helper()
	if crawler == nil {
		t.Fatalf("laraveldomcrawler: nil crawler passed to Assert")
	}
	return &Assertions{t: t, crawler: crawler}
}

// FromTestResponse parses a Laravel [webtest.Response] body into a
// [*domcrawler.Crawler] and returns chainable [Assertions].
func FromTestResponse(t testing.TB, resp *webtest.Response, opts ...domcrawler.Option) *Assertions {
	t.Helper()
	if resp == nil {
		t.Fatalf("laraveldomcrawler: nil webtest.Response passed to FromTestResponse")
	}
	allOpts := make([]domcrawler.Option, 0, 1+len(opts))
	if resp.Request != nil && resp.Request.Request != nil && resp.Request.URL != nil {
		allOpts = append(allOpts, domcrawler.WithURI(resp.Request.URL.String()))
	}
	allOpts = append(allOpts, opts...)
	contentType := ""
	if resp.Header != nil {
		contentType = resp.Header.Get("Content-Type")
	}
	c, err := domcrawler.NewFromContent(resp.Body, contentType, allOpts...)
	if err != nil {
		t.Fatalf("laraveldomcrawler: parse test response: %v", err)
	}
	return &Assertions{t: t, crawler: c}
}

// Crawler returns the underlying [*domcrawler.Crawler].
func (a *Assertions) Crawler() *domcrawler.Crawler { return a.crawler }

// AssertSelectorExists asserts that at least one element matches selector
// (Symfony's CrawlerSelectorExists).
func (a *Assertions) AssertSelectorExists(selector string) *Assertions {
	a.t.Helper()
	ok, err := a.crawler.SelectorExists(selector)
	if err != nil {
		a.t.Errorf("selector %q error: %v", selector, err)
	} else if !ok {
		a.t.Errorf("expected DOM to match selector %q", selector)
	}
	return a
}

// AssertSelectorNotExists asserts that no element matches selector.
func (a *Assertions) AssertSelectorNotExists(selector string) *Assertions {
	a.t.Helper()
	ok, err := a.crawler.SelectorExists(selector)
	if err != nil {
		a.t.Errorf("selector %q error: %v", selector, err)
	} else if ok {
		a.t.Errorf("expected DOM not to match selector %q", selector)
	}
	return a
}

// AssertSelectorCount asserts that exactly count elements match selector
// (Symfony's CrawlerSelectorCount).
func (a *Assertions) AssertSelectorCount(count int, selector string) *Assertions {
	a.t.Helper()
	sub, err := a.crawler.Filter(selector)
	if err != nil {
		a.t.Errorf("selector %q error: %v", selector, err)
	} else if sub.Count() != count {
		a.t.Errorf("expected selector %q count %d, got %d", selector, count, sub.Count())
	}
	return a
}

// AssertSelectorTextSame asserts that the first element matching selector has
// normalized, trimmed text equal to expected (Symfony's CrawlerSelectorTextSame).
func (a *Assertions) AssertSelectorTextSame(selector, expected string) *Assertions {
	a.t.Helper()
	ok, err := a.crawler.SelectorTextSame(selector, expected)
	if err != nil {
		a.t.Errorf("selector %q error: %v", selector, err)
	} else if !ok {
		a.t.Errorf("expected first node matching %q to have text %q", selector, expected)
	}
	return a
}

// AssertSelectorTextContains asserts that the first element matching selector
// has normalized text containing expected (Symfony's CrawlerSelectorTextContains).
func (a *Assertions) AssertSelectorTextContains(selector, expected string) *Assertions {
	a.t.Helper()
	ok, err := a.crawler.SelectorTextContains(selector, expected)
	if err != nil {
		a.t.Errorf("selector %q error: %v", selector, err)
	} else if !ok {
		a.t.Errorf("expected first node matching %q text to contain %q", selector, expected)
	}
	return a
}

// AssertAnySelectorTextSame asserts that at least one element matching selector
// has normalized, trimmed text equal to expected (Symfony's CrawlerAnySelectorTextSame).
func (a *Assertions) AssertAnySelectorTextSame(selector, expected string) *Assertions {
	a.t.Helper()
	ok, err := a.crawler.AnySelectorTextSame(selector, expected)
	if err != nil {
		a.t.Errorf("selector %q error: %v", selector, err)
	} else if !ok {
		a.t.Errorf("expected any node matching %q to have text %q", selector, expected)
	}
	return a
}

// AssertAnySelectorTextContains asserts that at least one element matching
// selector has normalized text containing expected (Symfony's CrawlerAnySelectorTextContains).
func (a *Assertions) AssertAnySelectorTextContains(selector, expected string) *Assertions {
	a.t.Helper()
	ok, err := a.crawler.AnySelectorTextContains(selector, expected)
	if err != nil {
		a.t.Errorf("selector %q error: %v", selector, err)
	} else if !ok {
		a.t.Errorf("expected any node matching %q text to contain %q", selector, expected)
	}
	return a
}

// AssertSelectorAttributeValueSame asserts that the first element matching
// selector has trimmed attribute equal to expected (Symfony's
// CrawlerSelectorAttributeValueSame).
func (a *Assertions) AssertSelectorAttributeValueSame(selector, attribute, expected string) *Assertions {
	a.t.Helper()
	ok, err := a.crawler.SelectorAttributeValueSame(selector, attribute, expected)
	if err != nil {
		a.t.Errorf("selector %q error: %v", selector, err)
	} else if !ok {
		a.t.Errorf("expected first node matching %q to have %s=%q", selector, attribute, expected)
	}
	return a
}
