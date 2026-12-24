# Cookbook

Complete, runnable recipes for extracting structured data, parsing namespaced XML feeds, filling HTML forms, compiling CSS selectors, and testing Laravel for Go HTML routes.

Every recipe below is backed by compiled tests in [`cookbook_test.go`](../cookbook_test.go) and [`laraveldomcrawler/cookbook_test.go`](../laraveldomcrawler/cookbook_test.go).

## Extract a table of articles and resolved links

**Goal:** Scrape an HTML listing page with a `<base href>` tag into typed Go structs containing normalized titles, slugs, and absolute URLs.

**Setup:** Import `github.com/bowerbird-si/laravel-go-dom-crawler`.

```go
type Article struct {
	Title string
	URL   string
	Tags  []string
}

func extractArticles(rawHTML, pageURI string) ([]Article, error) {
	crawler, err := domcrawler.NewFromHTML(rawHTML, domcrawler.WithURI(pageURI))
	if err != nil {
		return nil, err
	}

	cards, err := crawler.Filter("article.post")
	if err != nil {
		return nil, err
	}

	articles := make([]Article, 0, cards.Count())
	for i := range cards.Count() {
		card := cards.Eq(i)
		linkCrawler, err := card.Filter("h2 > a")
		if err != nil {
			return nil, err
		}
		title, err := linkCrawler.Text()
		if err != nil {
			return nil, err
		}
		link, err := linkCrawler.Link()
		if err != nil {
			return nil, err
		}
		absURL, err := link.URI()
		if err != nil {
			return nil, err
		}
		tagNodes, err := card.Filter("ul.tags > li")
		if err != nil {
			return nil, err
		}
		var tags []string
		for _, v := range tagNodes.Each(func(n *domcrawler.Crawler, _ int) any {
			txt, _ := n.Text()
			return txt
		}) {
			tags = append(tags, v.(string))
		}
		articles = append(articles, Article{Title: title, URL: absURL, Tags: tags})
	}
	return articles, nil
}
```

**How it works and pitfalls:** Pass `domcrawler.WithURI(pageURI)` so relative links resolve accurately even when a `<base href>` tag is present. Before fetching any extracted URL over the network, check its scheme (`http` or `https`) and host allowlist (see [DOM crawler security](security.md#uri-schemes-and-ssrf)).

## Parse a multi-namespace Atom XML feed safely

**Goal:** Query an untrusted Atom XML feed containing both a default namespace and a prefixed extension namespace without enabling DTD or external entity loading.

**Setup:** Import `github.com/bowerbird-si/laravel-go-dom-crawler`.

```go
func parseAtomEntries(feedXML string) ([][]string, error) {
	crawler, err := domcrawler.NewFromXML(feedXML)
	if err != nil {
		return nil, err
	}
	crawler.SetDefaultNamespacePrefix("atom")
	crawler.RegisterNamespace("media", "http://example.com/ns/media")

	entries, err := crawler.FilterXPath("//atom:entry")
	if err != nil {
		return nil, err
	}
	rows := make([][]string, 0, entries.Count())
	for i := range entries.Count() {
		entry := entries.Eq(i)
		titleNode, err := entry.FilterXPath(".//atom:title")
		if err != nil {
			return nil, err
		}
		thumbNode, err := entry.FilterXPath(".//media:thumbnail")
		if err != nil {
			return nil, err
		}
		rows = append(rows, []string{
			titleNode.TextOr(""),
			thumbNode.AttrOr("url", ""),
		})
	}
	return rows, nil
}
```

**How it works and pitfalls:** When an XML document has both a default `xmlns` and prefixed `xmlns:*` declarations, `FilterXPath` requires a prefix for the default namespace (`default` unless overridden via `SetDefaultNamespacePrefix`). `NewFromXML` refuses a document that has a `<!DOCTYPE>` with `domcrawler.ErrXmlParse`, so neither an external entity nor an entity bomb is ever read.

## Fill, validate, and submit a form with nested PHP fields

**Goal:** Locate a form by its submit button, fill text inputs, select options by visible text, tick a checkbox, and inspect both flat and PHP-nested values plus the resolved submission URI.

**Setup:** Import `github.com/bowerbird-si/laravel-go-dom-crawler`.

```go
func prepareRegistration(pageHTML, pageURI string) (string, map[string]any, error) {
	crawler, err := domcrawler.NewFromHTML(pageHTML, domcrawler.WithURI(pageURI))
	if err != nil {
		return "", nil, err
	}
	button, err := crawler.SelectButton("Register")
	if err != nil {
		return "", nil, err
	}
	form, err := button.Form(nil)
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = form.Cleanup() }()

	if err := form.SetValues(domcrawler.InputValues(map[string]any{
		"user[name]":   "Jane Van Placeholder",
		"user[handle]": "jane_placeholder",
	})); err != nil {
		return "", nil, err
	}

	country, err := form.Choice("user[country]")
	if err != nil {
		return "", nil, err
	}
	if err := country.SelectByText("The Netherlands"); err != nil {
		return "", nil, err
	}

	terms, err := form.Choice("accept_terms")
	if err != nil {
		return "", nil, err
	}
	if err := terms.Tick(); err != nil {
		return "", nil, err
	}

	targetURI, err := form.URI()
	if err != nil {
		return "", nil, err
	}
	return targetURI, form.PHPValues(), nil
}
```

**How it works and pitfalls:** `ChoiceFormField` validates values against the `<option>` values in the document by default and returns `domcrawler.ErrInvalidArgument` on unknown options; `SelectByText` matches the text of an option as PHP's `trim()` leaves it. `InputValues` gives the map's keys in order, so the fields are set in the same order on every run. Call `form.DisableValidation()` only when testing a rejection of invalid input. Always `defer form.Cleanup()` if any `FileFormField` uses `Upload`.

## Precompile CSS selectors with strict bounds

**Goal:** Compile caller-supplied CSS selectors into XPath 1.0 strings using the stdlib-only `cssselector` subpackage with custom complexity limits and bounded LRU caching.

**Setup:** Import `github.com/bowerbird-si/laravel-go-dom-crawler/cssselector`.

```go
func compileUntrustedSelector(expr string) (string, error) {
	limits := cssselector.DefaultLimits()
	limits.MaxSelectorBytes = 1024
	limits.MaxParts = 64
	limits.MaxNestingDepth = 4
	limits.MaxCachedItems = 256

	conv, err := cssselector.NewConverter(
		cssselector.WithHTML(true),
		cssselector.WithLimits(limits),
	)
	if err != nil {
		return "", err
	}
	return conv.ToXPath(expr)
}
```

**How it works and pitfalls:** `Converter` is safe for concurrent use across goroutines. Invalid syntax returns `cssselector.ErrSyntax`, unsupported constructs (such as pseudo-elements `::before`) return `cssselector.ErrExpression`, a selector longer than `MaxSelectorBytes` returns `cssselector.ErrLimitExceeded`, and one with more parts or nesting than `MaxParts`, `MaxNestingDepth` or `MaxHasNestingDepth` allow returns `cssselector.ErrSyntax`, as Symfony's parser does too.

## Assert rendered HTML in a Laravel for Go handler test

**Goal:** Boot a Laravel for Go application with `laraveldomcrawler.New(...)`, send an in-memory request with `laraveltest.New`, and assert DOM structure, normalized text, and resolved links.

**Setup:** Import `go.laravel.com`, `go.laravel.com/config`, `go.laravel.com/laraveltest`, `go.laravel.com/routing`, `go.laravel.com/web`, and `github.com/bowerbird-si/laravel-go-dom-crawler/laraveldomcrawler`.

```go
client := laraveltest.New(t, laravel.Options{
	Packages: []laravel.Package{
		laraveldomcrawler.New(func(cfg *laraveldomcrawler.Config) {
			cfg.DefaultURI = "https://example.com/"
		}),
	},
	Routes: laravel.Routes{
		Bare: func(r *routing.Router, _ *config.Config) {
			r.Get("/docs", func(_ *web.Request) *web.Response {
				return web.HTML(`<html><body><h1>Guide</h1><ul><li>Install</li><li>Configure</li></ul><a href="/cookbook">Cookbook</a></body></html>`)
			})
		},
	},
})

res := client.Get("/docs").AssertOK()
laraveldomcrawler.FromTestResponse(t, res).
	AssertSelectorExists("h1").
	AssertSelectorTextSame("h1", "Guide").
	AssertSelectorCount(2, "ul > li").
	AssertAnySelectorTextSame("ul > li", "Configure").
	AssertSelectorAttributeValueSame("a", "href", "/cookbook")
```

**How it works and pitfalls:** Every assertion returns `*laraveldomcrawler.Assertions` for chaining and calls `t.Helper()` so failure lines point directly to your test. Use `.Crawler()` to inspect forms or follow links from the same response.
