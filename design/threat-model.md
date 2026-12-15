# Threat model: laravel-go-dom-crawler

## Scope and trust boundaries

`laravel-go-dom-crawler` parses and queries untrusted HTML and XML documents, compiles untrusted or caller-supplied CSS selectors into XPath 1.0 expressions, evaluates XPath 1.0 expressions against the parsed DOM, resolves relative URIs, and inspects or prepares HTML form payloads (including optional file upload copies).

Untrusted inputs:

- HTML and XML documents passed to `NewFromHTML`, `NewFromXML`, `NewFromContent`, `AddContent`, `AddHTMLContent`, and `AddXMLContent` (including documents returned by third-party HTTP servers or submitted by users).
- CSS selector strings passed to `cssselector.Converter.ToXPath`, `Crawler.Filter`, `Crawler.Children`, `Crawler.Matches`, and `Crawler.Closest`.
- XPath 1.0 expressions passed to `Crawler.FilterXPath` and `Crawler.Evaluate`.
- Relative/absolute URLs in `href`, `src`, `action`, `formaction`, and `<base href>` attributes.
- File paths passed to `FileFormField.Upload`.

Out of scope (application responsibilities):

- Performing network requests (SSRF allowlists, scheme filtering, redirect limits, timeouts). `ResolveURI`, `Link.URI()`, `Image.URI()`, and `Form.URI()` resolve strings only; callers must validate scheme (`http`/`https`) and host before fetching.
- Sanitizing HTML for browser rendering (XSS). `Crawler.HTML()` and `Crawler.OuterHTML()` serialize DOM nodes verbatim without stripping `<script>` or event handlers.
- Validating user-supplied file paths before calling `FileFormField.Upload(path)`. Callers must never pass untrusted paths directly to `Upload`.

## Threats and mitigations

| Threat | Vector | Mitigation in package |
| --- | --- | --- |
| XXE (External Entity Injection) | XML `<!DOCTYPE ... SYSTEM ...>` or `<!ENTITY xxe SYSTEM "file:///...">` | `parseXML` uses `encoding/xml.Decoder.RawToken()` with `Entity = nil` and ignores `xml.Directive`. External entities and DTDs are never fetched or expanded. |
| Billion Laughs (Entity Expansion DoS) | Nested internal `<!ENTITY>` definitions in XML | Internal DTD entity declarations are ignored; custom entities are not expanded. |
| Memory exhaustion via large documents | Multi-gigabyte HTML/XML payloads | `Limits.MaxDocumentBytes` (default 16 MiB) is checked before parsing; `Limits.MaxNodes` (default 200,000) bounds total allocated DOM nodes. |
| Stack overflow via deep nesting | Deeply nested `<div><div>...` or `<a><a>...` | Tree conversion and traversal (`parseHTML`, `parseXML`, `assignOrder`, `TextContent`, `serializeHTML`, `collectDescendants`) use explicit iterative stacks and enforce `Limits.MaxNestingDepth` (default 256). |
| Selector parsing DoS / ReDoS | Pathological CSS selectors, deep `:is()`/`:where()`/`:has()` nesting, huge selector chains | Pure-Go linear scanner (no backtracking regexes); `cssselector.Limits` bounds `MaxSelectorBytes` (64 KiB), `MaxParts` (512), `MaxNestingDepth` (16), `MaxHasNestingDepth` (16), and `MaxCachedItems` (1024 LRU). |
| XPath CPU / recursion DoS | Deeply nested XPath expressions or quadratic `//*//*//*` paths | `Limits.MaxXPathBytes` (64 KiB), `Limits.MaxXPathDepth` (64), and `Limits.MaxXPathSteps` (1,000,000) bound parse depth and evaluation work per query. |
| Temp-file race / symlink abuse on `FileFormField.Upload` | Predictable temp filename or unlink-then-recreate TOCTOU | `FileFormField.Upload` creates files exclusively via `os.CreateTemp` (mode `0600`), sanitizes extensions, verifies the source is a regular file, enforces `Limits.MaxUploadFileBytes` (32 MiB), and provides `Cleanup()` on both `FileFormField` and `Form`. |
| URL scheme confusion (`javascript:`, `file:`, `data:`) | Malicious `href`, `src`, or `action` attributes | `ResolveURI` preserves schemes faithfully for PHP parity without issuing network requests. `docs/security.md` documents scheme allowlisting before navigation or HTTP dispatch. |

## Verification

- Unit tests in `security_test.go` exercise XXE, billion laughs, document size/depth/node limits, XPath limits, and `FileFormField` permissions and cleanup.
- Fuzz targets with committed seed corpora cover all parsers of untrusted input:
  - `cssselector/fuzz_test.go::FuzzToXPath`
  - `fuzz_test.go::FuzzParseHTML`
  - `fuzz_test.go::FuzzParseXML`
  - `fuzz_test.go::FuzzEvaluateXPath`
  - `fuzz_test.go::FuzzResolveURI`
