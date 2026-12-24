# Getting started

Install `laravel-go-dom-crawler`, parse an HTML document, query elements with CSS selectors, and register the optional Laravel for Go adapter.

## Prerequisites

- Go 1.27 or newer.
- Optional: a Laravel for Go (`go.laravel.com` v0.5.0) application if you use the `laraveldomcrawler` adapter package. The root `domcrawler` package and `cssselector` subpackage have no framework dependency.

## Install

```shellscript
go get github.com/bowerbird-si/laravel-go-dom-crawler
```

## Minimal example

Parse an HTML page with a document URI, filter elements with CSS selectors, and resolve a relative link. The same example is compiled and executed in [`example_test.go`](../example_test.go).

```go
package domcrawler_test

import (
	"fmt"

	domcrawler "github.com/bowerbird-si/laravel-go-dom-crawler"
)

func Example() {
	html := `<html><body><main><h1>Docs</h1><a href="/guides/start">Start here</a></main></body></html>`
	crawler, err := domcrawler.NewFromHTML(html, domcrawler.WithURI("https://example.com/"))
	if err != nil {
		panic(err)
	}

	heading, err := crawler.Filter("main > h1")
	if err != nil {
		panic(err)
	}
	title, err := heading.Text()
	if err != nil {
		panic(err)
	}

	links, err := crawler.SelectLink("Start here")
	if err != nil {
		panic(err)
	}
	link, err := links.Link()
	if err != nil {
		panic(err)
	}
	uri, err := link.URI()
	if err != nil {
		panic(err)
	}

	fmt.Println(title, uri)
	// Output: Docs https://example.com/guides/start
}
```

## Laravel for Go setup

Register `laraveldomcrawler.New(...)` in `laravel.Options.Packages` to share document limits and default URIs across handlers:

```go
options := laravel.Options{
	Packages: []laravel.Package{
		laraveldomcrawler.New(func(cfg *laraveldomcrawler.Config) {
			cfg.DefaultURI = "https://example.com/"
			cfg.Limits.MaxDocumentBytes = 4 << 20
		}),
	},
}
```

Then obtain the configured service inside any handler with `laraveldomcrawler.From(r)`.

## Next

- Learn CSS compilation, XPath evaluation, namespaces, and traversal in [Querying and selectors](querying-and-selectors.md).
- Inspect links, images, and HTML forms in [Links, images, and forms](links-images-and-forms.md).
- See full handler and test recipes in [Laravel integration](laravel.md) and the [Cookbook](cookbook.md).
