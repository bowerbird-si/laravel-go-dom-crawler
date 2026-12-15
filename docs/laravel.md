# Laravel integration

Register `laraveldomcrawler` in a Laravel for Go v0.3.0 application to share resource limits across handlers, crawl HTTP client responses, and assert rendered HTML in `webtest` tests.

## Registering the package

Install `laraveldomcrawler.New(...)` in `laravel.Options.Packages`:

```go
options := laravel.Options{
	Packages: []laravel.Package{
		laraveldomcrawler.New(func(cfg *laraveldomcrawler.Config) {
			cfg.DefaultURI = "https://example.com/"
			cfg.Limits.MaxDocumentBytes = 4 << 20
			cfg.Limits.MaxNodes = 50_000
		}),
	},
}
```

### Configuration fields

| Field | Default | Purpose |
| --- | --- | --- |
| `DefaultURI` | `""` | Default document URI applied when a call does not pass `domcrawler.WithURI` |
| `DefaultBaseHref` | `""` | Default base href applied when a call does not pass `domcrawler.WithBaseHref` |
| `DefaultCharset` | `""` | Default charset applied when a call does not pass `domcrawler.WithCharset` |
| `Limits` | `domcrawler.DefaultLimits()` | Document size, nesting depth, node count, selector, XPath, and upload limits |

Invalid negative limits fail fast during `Package.Register`.

## Using the service in handlers

Call `laraveldomcrawler.From(r)` in any handler to obtain a `*laraveldomcrawler.Service` configured with your application's `Config` (falling back to `DefaultConfig()` if the package was not registered):

- `svc.ParseHTML(html, opts...)`
- `svc.ParseXML(xml, opts...)`
- `svc.ParseContent(content, contentType, opts...)`
- `svc.Converter(htmlMode)`
- `svc.CrawlClientResponse(resp, opts...)` parses a `*httpclient.Response`, propagating its final `URL` and `Content-Type` header.
- `svc.CrawlHTTPResponse(resp, opts...)` reads a standard `*http.Response` body bounded by `Limits.MaxDocumentBytes` (returning `domcrawler.ErrLimitExceeded` without unbounded buffering) and propagates the request URL and `Content-Type`.

## Testing HTML responses with `webtest`

`laraveldomcrawler.FromTestResponse(t, resp)` wraps a `*webtest.Response` with chainable assertions matching Symfony's seven `Test/Constraint` classes:

```go
res := client.Get("/catalog").AssertOK()

laraveldomcrawler.FromTestResponse(t, res).
	AssertSelectorExists("h1").
	AssertSelectorNotExists(".error-banner").
	AssertSelectorCount(2, "li.item").
	AssertSelectorTextSame("h1", "Catalog").
	AssertSelectorTextContains("h1", "Cat").
	AssertAnySelectorTextSame("li.item", "Alpha").
	AssertAnySelectorTextContains("li.item", "Beta").
	AssertSelectorAttributeValueSame("a.guide", "href", "https://example.com/docs")
```

Call `.Crawler()` on the returned `*Assertions` to drop down to the full `*domcrawler.Crawler` API (for example to extract a form or follow a link).
