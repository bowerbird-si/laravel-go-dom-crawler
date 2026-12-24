# DOM crawler security

What `laravel-go-dom-crawler` refuses, what it bounds, and where its trust boundary lies.

## Trust boundaries

Treat every HTML or XML document from outside, every CSS selector and XPath expression a caller hands over, and every URI read from a document as untrusted. The full threat model is in [`design/threat-model.md`](../design/threat-model.md).

## XML: DTDs and external entities

`NewFromXML` and `AddXMLContent` read XML with Go's `encoding/xml.Decoder` in strict mode and build the tree themselves:

- Every `<!DOCTYPE …>` is refused with `domcrawler.ErrXmlParse`. No external DTD and no `SYSTEM` or `PUBLIC` entity is ever fetched over the network or read from the file system, and an internal entity bomb (billion laughs) never expands. PHP reads a DTD and expands the entities it declares; the port refuses it.
- A namespace prefix the document never declares is refused too, where libxml2 keeps the name as written, without a namespace.
- XML that is not well-formed is `ErrXmlParse`, without a panic, where PHP's `loadXML()` fails without a word and leaves the crawler empty.

## Resource limits

`domcrawler.DefaultLimits()` and `cssselector.DefaultLimits()` bound memory and CPU by default. A zero `Limits` is the default one.

| Limit | Default | Bounds |
| --- | --- | --- |
| `Limits.MaxDocumentBytes` | 16 MiB | The size of an HTML or XML document |
| `Limits.MaxNestingDepth` | 256 | The depth of a document's tree, text nodes included. For an HTML document the depth is at most 512, the bound of the HTML parser: a deeper one is over this limit too, and the error names 512 |
| `Limits.MaxNodes` | 200,000 | The nodes of a document |
| `Limits.MaxXPathBytes` | 64 KiB | The length of an XPath expression |
| `Limits.MaxXPathDepth` | 256 | The depth of an XPath expression: every operator chain, bracket, predicate and function argument nests one level |
| `Limits.MaxXPathSteps` | 1,000,000 | The work of one XPath evaluation |
| `Limits.MaxFormFieldDepth` | 64 | The brackets in a form field's name, as in `a[b][c]` |
| `Limits.MaxInputVars` | 1,000 | The variables read from the query of a `GET` form's action, where PHP stops after its `max_input_vars` |
| `cssselector.Limits.MaxSelectorBytes` | 16 KiB | The length of a CSS selector |
| `cssselector.Limits.MaxParts` | 512 | The simple selectors and combinators of a CSS selector, as in Symfony |
| `cssselector.Limits.MaxNestingDepth` | 16 | The nesting of `:is()` and `:where()`, as in Symfony |
| `cssselector.Limits.MaxHasNestingDepth` | 16 | The nesting of `:has()`, as in Symfony |
| `cssselector.Limits.MaxCachedItems` | 1,024 | The translations a `Converter` keeps in its cache |

Over a limit of the port's own, the call answers `domcrawler.ErrLimitExceeded` or `cssselector.ErrLimitExceeded`. The three limits Symfony has too give Symfony's own error, `cssselector.ErrSyntax`. PHP has no such limits: a document that is in order for PHP can be over one for the port, and the limits are the caller's to raise with `WithLimits`.

Walking a document's tree, writing it back as HTML and evaluating an XPath expression use stacks of their own, not the call stack. The CSS selector and XPath readers are scanners written for the purpose, without regular expressions, and what recurses in them is bounded by a nesting limit.

## File form uploads

- `FileFormField.Upload(path)` copies a regular file into a new temporary file that it creates exclusively (`os.CreateTemp`, mode `0600`). The copy's name starts with the file's own name and ends with its extension, as PHP's `tempnam()` makes it.
- A path that is not a readable regular file leaves the field with `UPLOAD_ERR_NO_FILE`, as in PHP.
- Never pass a path an outsider chose to `FileFormField.Upload`: it is read and copied as it is.
- Call `form.Cleanup()` when the form is done, to remove the copies.

## URI schemes and SSRF

`ResolveURI`, `Link.URI()`, `Image.URI()` and `Form.URI()` work on strings only and never open a connection. A link read from a document can carry any scheme it holds, such as `javascript:`, `data:` or `file:`, and any host. Before requesting a URI the package resolved:

1. Parse it with `net/url.Parse` and allow the `http` and `https` schemes only.
2. Enforce the host and IP allowlist, or the egress block, of your HTTP client.
3. Never write `Crawler.HTML()` or `Crawler.OuterHTML()` into a page without an HTML sanitizer.

## Reporting vulnerabilities

See the [security policy](../SECURITY.md) for reporting vulnerabilities privately.
