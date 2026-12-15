# DOM crawler security

Understand the XXE protections, resource limits, temporary file upload handling, and application trust boundaries enforced by `laravel-go-dom-crawler`.

## Trust boundaries

Treat every external HTML or XML document, caller-supplied CSS selector or XPath expression, and extracted URL as untrusted input. Review the full threat model in [`design/threat-model.md`](../design/threat-model.md).

## XML external entities (XXE) and DTD expansion

`NewFromXML` and `AddXMLContent` parse XML using Go's `encoding/xml.Decoder.RawToken()` with custom entity expansion disabled (`Entity = nil`) and `xml.Directive` (`<!DOCTYPE ...>`, `<!ENTITY ...>`) ignored:

- External DTDs and `SYSTEM`/`PUBLIC` entities are never fetched over the network or read from the filesystem.
- Internal DTD entity expansion bombs (billion laughs) never expand.
- Malformed XML yields an empty document without panicking.

## Resource limits

`domcrawler.DefaultLimits()` and `cssselector.DefaultLimits()` bound memory and CPU consumption by default:

| Limit | Default | Protects against |
| --- | --- | --- |
| `Limits.MaxDocumentBytes` | 16 MiB | Oversized HTML/XML documents and `CrawlHTTPResponse` bodies |
| `Limits.MaxNestingDepth` | 256 | Deeply nested tags causing stack exhaustion |
| `Limits.MaxNodes` | 200,000 | Node-count memory exhaustion |
| `Limits.MaxXPathBytes` | 64 KiB | Oversized XPath expressions |
| `Limits.MaxXPathDepth` | 64 | Deeply nested XPath AST recursion |
| `Limits.MaxXPathSteps` | 1,000,000 | Quadratic or exponential XPath evaluation work |
| `Limits.MaxUploadFileBytes` | 32 MiB | Oversized copies in `FileFormField.Upload` |
| `cssselector.Limits.MaxSelectorBytes` | 64 KiB | Oversized CSS selector strings |
| `cssselector.Limits.MaxParts` | 512 | Long simple-selector/combinator chains |
| `cssselector.Limits.MaxNestingDepth` | 16 | Deep `:is()` / `:where()` nesting |
| `cssselector.Limits.MaxHasNestingDepth` | 16 | Deep `:has()` nesting |
| `cssselector.Limits.MaxCachedItems` | 1,024 | Unbounded LRU cache growth per `Converter` |

Exceeding any limit returns `domcrawler.ErrLimitExceeded` (or `cssselector.ErrLimitExceeded`). Tree traversal and HTML serialization use explicit iterative stacks rather than recursion.

## File form uploads

- `FileFormField.Upload(path)` verifies the source path is a regular file, copies up to `MaxUploadFileBytes` into an exclusive `os.CreateTemp` file (mode `0600`) with a sanitized extension, and never unlinks-then-recreates a predictable temp path.
- Never pass untrusted user-supplied filesystem paths directly to `FileFormField.Upload`.
- Always call `defer form.Cleanup()` (or `fileField.Cleanup()`) to remove temporary upload copies when finished.

## URI schemes and SSRF

`ResolveURI`, `Link.URI()`, `Image.URI()`, and `Form.URI()` perform string resolution only and never initiate network connections. Extracted links can carry any scheme present in the HTML (such as `javascript:`, `data:`, `file:`, or internal hostnames). Before issuing an HTTP request to any resolved URI:

1. Parse the URI with `net/url.Parse` and allowlist `http` and `https` schemes only.
2. Enforce host/IP allowlists or SSRF egress blocks in your HTTP client.
3. Never inject `Crawler.HTML()` or `Crawler.OuterHTML()` into a browser response without an HTML sanitizer.

## Reporting vulnerabilities

See the [security policy](../SECURITY.md) for reporting vulnerabilities privately.
