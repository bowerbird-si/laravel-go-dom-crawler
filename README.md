# laravel-go-dom-crawler

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-dom-crawler/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-dom-crawler/actions/workflows/ci.yml) [![status: alpha](https://img.shields.io/badge/status-alpha-orange?style=flat)](#status-and-licence) [![Go reference](https://img.shields.io/badge/pkg.go.dev-reference-blue?style=flat&logo=go)](https://pkg.go.dev/github.com/bowerbird-si/laravel-go-dom-crawler) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://oss.bowerbird.si/go-dom-crawler/) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%20331%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT AND BSD-3-Clause](https://img.shields.io/badge/licence-MIT%20AND%20BSD--3--Clause-blue?style=flat)](#status-and-licence) [![Discord](https://img.shields.io/badge/community-Discord-5865F2?style=flat&logo=discord)](https://bowerbird.si/community)
<!-- /kit:badges -->

Go port of [`symfony/dom-crawler`](https://github.com/symfony/dom-crawler): HTML and XML DOM navigation, CSS3-to-XPath selector compilation, links, images, forms and base-URI resolution.

It aims to produce the same output as the PHP package on Laravel for Go, and is tested against fixtures
that PHP itself generates.

**Status:** in development, not released yet.

## Quick start

```sh
go get github.com/bowerbird-si/laravel-go-dom-crawler
```

```go
package domcrawler_test

import (
	"fmt"

	domcrawler "github.com/bowerbird-si/laravel-go-dom-crawler"
)

// The quick start: the README shows this example, and CI runs it.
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

The same code is in [`example_test.go`](example_test.go); CI compiles it, and runs it when it has an `// Output:` line.

## PHP parity

<!-- kit:parity -->
Follows [symfony/dom-crawler](https://github.com/symfony/dom-crawler) 8.2.1 (commit `f6bcf79d1ff2`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| full | 36 | 31 | 5 | 0 | 331 | 2026-12-24 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/laravel-go-dom-crawler/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

31 of the 36 abilities [`parity.toml`](parity.toml) tracks answer as PHP does, on the 331 conformance fixtures. Five differ on purpose:

- **HTML and XML parsing (`NewFromHTML`, `NewFromXML`, `AddContent`):** HTML is parsed with `golang.org/x/net/html` and XML with `encoding/xml`, not with PHP's extensions. Where PHP's HTML5 parser (lexbor) departs from the WHATWG algorithm, the port keeps the algorithm's result. lexbor drops everything that follows `<area>`, `<base>`, `<basefont>`, `<col>`, `<frame>`, `<input>`, `<link>` or `<param>` inside SVG or MathML, and everything that follows `<isindex>`. It also rebuilds an open formatting element, such as an unclosed `<b>`, inside a `<textarea>` that follows it. The charsets are found as PHP finds them; the bytes are then decoded with the encodings of the Encoding Standard, where PHP's parser has no characters for the second half of Shift_JIS (lead bytes `E1` to `FB`: the rarer kanji and the vendor rows) and answers `U+FFFD` for them. Malformed XML is `ErrXmlParse`, where PHP's `loadXML()` fails without a word and the crawler stays empty. A DTD is `ErrXmlParse` too, where PHP reads it and expands its entities, and so is a namespace prefix the document never declares, where libxml2 keeps the name as written, without a namespace. An encoding that only libxml2 knows, such as `UTF-7`, is `ErrXmlParse`.
- **Invalid XPath (`Evaluate`, `FilterXPath`):** an expression libxml2 cannot evaluate, such as `name('x')` on an element, `position()` outside a predicate or `1 | "a"`, is `ErrInvalidXPath`; PHP warns and answers `false` or an empty crawler. The port also refuses three malformed forms libxml2 2.9.14 reads silently: a function call without its `)` at the end (`string(`), a trailing `|`, and a step without a node test (`///e`). Conversely, libxml2 refuses an absolute path that starts with a non-ASCII name once it is part of a larger expression (`count(/é)`), which the port evaluates.
- **Namespace node order (`Evaluate`):** after a predicate on the context nodes, libxml2 lists namespace nodes out of document order: for `<div xmlns="urn:d"><p>t</p></div><p>u</p>`, `name(//p[1]/namespace::*[last()])` gives `xml` in PHP. The port keeps the document order of XPath 1.0 and gives the default namespace.
- **`Extract` on a text node:** for an attribute of a node that is not an element, `Extract` gives an empty string, where PHP stops with a fatal error (`Call to undefined method DOMText::getAttribute()`).
- **Form values (`SetValues`, `PHPValues`, `PHPFiles`, `Remove`):** a value for a field that takes several values is a list, so `SetValues` refuses a map where PHP keeps the array's keys. `PHPValues` and `PHPFiles` give a map keyed by name where PHP gives a list: two fields named `0[]` give PHP `["", ""]` and the port `{"0": "", "1": ""}`. `Remove` answers `ErrFieldAsArray` where PHP ends in a fatal error.

`differences_test.go` pins each of these.

The other API differences are Go idioms:

- **Errors as values:** an operation that throws in PHP returns an `error`, an `*Error` whose message is the text of PHP's exception; `PHPErrorClass` names its class.
- **A tree of pointers:** a `Document` owns its `Node`s, and a `Crawler` holds the document.
- **Typed `Limits` instead of `LIBXML_*` options:** the bounds live on `Limits`, and `AddXMLContent` takes no libxml options.
- **Explicit cleanup:** `Form.Cleanup()` removes the copies `FileFormField.Upload` made, where PHP's shutdown does.

## Installation and configuration

See [Getting started](docs/getting-started.md), [Laravel integration](docs/laravel.md), and the [full guide](docs/index.md).

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-dom-crawler` | `go.laravel.com` v0.5.0 | v0.5.0 | v0.5.0 | 1.27 |
<!-- /kit:compatibility -->

<!-- kit:counts -->
114 tests · 331 PHP fixtures · 5 fuzz targets (counted by `kit readme`)
<!-- /kit:counts -->

<!-- kit:related -->
## Related packages

- [`laravel-rust-dom-crawler`](https://github.com/bowerbird-si/laravel-rust-dom-crawler): the Rust version of this package.
<!-- /kit:related -->

## Contributing

Issues and pull requests are welcome, of any size: bug reports, failing test cases, docs fixes, new
features. Contributions written with AI coding agents are welcome too; please say what you checked. Run
`scripts/kit ci` before opening a pull request, and see [CONTRIBUTING.md](CONTRIBUTING.md). If you aren't
sure, open an issue first.

## Credits

Based on [symfony/dom-crawler](https://github.com/symfony/dom-crawler) and [symfony/css-selector](https://github.com/symfony/css-selector) (which ports Python [cssselect](https://github.com/scrapy/cssselect)). Their licence notices are in [NOTICE](NOTICE) and [LICENSES/](LICENSES/).

## Status and licence

Maintenance status: active.

<!-- kit:licence -->
Licence: `MIT AND BSD-3-Clause`. The [MIT licence](LICENSE) covers the code. See [NOTICE](NOTICE) and [LICENSES/](LICENSES/) for bundled data.
<!-- /kit:licence -->

Community package, not affiliated with Laravel.
