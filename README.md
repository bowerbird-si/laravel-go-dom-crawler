# laravel-go-dom-crawler

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-dom-crawler/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-dom-crawler/actions/workflows/ci.yml) [![status: pre-release](https://img.shields.io/badge/status-pre--release-orange?style=flat)](#status-and-licence) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://github.com/bowerbird-si/laravel-go-dom-crawler/blob/main/docs/index.md) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%20234%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT AND BSD-3-Clause](https://img.shields.io/badge/licence-MIT%20AND%20BSD--3--Clause-blue?style=flat)](#status-and-licence)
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

	"github.com/bowerbird-si/laravel-go-dom-crawler"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	fmt.Println(domcrawler.Version != "")
	// Output: true
}
```

The same code is in [`example_test.go`](example_test.go); CI compiles it, and runs it when it has an `// Output:` line.

## PHP parity

<!-- kit:parity -->
Follows [symfony/dom-crawler](https://github.com/symfony/dom-crawler) 8.2.1 (commit `f6bcf79d1ff2`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| full | 36 | 36 | 0 | 0 | 234 | 2026-12-15 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/laravel-go-dom-crawler/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

None yet. Every deliberate difference is listed here, with its reason.

## Installation and configuration

See the [guide](https://github.com/bowerbird-si/laravel-go-dom-crawler/blob/main/docs/index.md).

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-dom-crawler` | `go.laravel.com` v0.3.0 | v0.3.0 | v0.3.0 | 1.27 |
<!-- /kit:compatibility -->

<!-- kit:counts -->
26 tests · 234 PHP fixtures · 5 fuzz targets (counted by `kit readme`)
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

Based on [symfony/dom-crawler](https://github.com/symfony/dom-crawler). Its licence notice is in [NOTICE](NOTICE).

## Status and licence

Maintenance status: active.

<!-- kit:licence -->
Licence: `MIT AND BSD-3-Clause`. The [MIT licence](LICENSE) covers the code. See [NOTICE](NOTICE) and [LICENSES/](LICENSES/) for bundled data.
<!-- /kit:licence -->

Community package, not affiliated with Laravel.
