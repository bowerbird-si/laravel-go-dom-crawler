# Querying and selectors

Load HTML5 or XML documents, compile CSS3 selectors to XPath 1.0, evaluate XPath expressions, traverse the DOM tree, and extract text, HTML, and attributes.

## Loading documents

Choose the constructor that matches your input:

- `domcrawler.NewFromHTML(html, opts...)` parses HTML5, resolves `<base href>` against `WithURI` / `WithBaseHref`, and sets HTML mode for CSS selectors.
- `domcrawler.NewFromXML(xml, opts...)` parses XML, refusing a DTD and an external entity, and sets XML mode (case-sensitive element and attribute names).
- `domcrawler.NewFromContent(content, contentType, opts...)` takes HTML or XML by the content type, or by whether the content starts with `<?xml`, reads the charset as PHP does (a byte order mark, a `<meta charset>`, then whether the text is UTF-8 or ISO-8859-1), and ignores a content type that is neither.
- `domcrawler.New(opts...)` starts an empty crawler that you populate with `AddContent`, `AddHTMLContent`, `AddXMLContent`, `AddDocument`, `AddNode`, or `AddNodes`.

Attaching nodes from two different documents to the same crawler returns `domcrawler.ErrMultipleDocuments`. Duplicate nodes are ignored.

## Compiling CSS selectors directly

Import `github.com/bowerbird-si/laravel-go-dom-crawler/cssselector` when you only need CSS-to-XPath translation. The subpackage uses the Go standard library only.

```go
converter := cssselector.NewHTMLConverter()
xpath, err := converter.ToXPath("div.card > a[href^='https://example.com']")
```

Supported selectors match `symfony/css-selector` v8.2.1:

- Basic: type, `*`, `.class`, `#id`, selector lists (`,`), namespaces (`ns|el`, `*|el`), and CSS escapes.
- Combinators: descendant (` `), child (`>`), adjacent sibling (`+`), general sibling (`~`).
- Attributes: `[a]`, `=`, `~=`, `|=`, `^=`, `$=`, `*=`, `!=`, and namespaced attributes `[ns|attr]`.
- Structural pseudo-classes: `:root`, `:scope`, `:first-child`, `:last-child`, `:first-of-type`, `:last-of-type`, `:only-child`, `:only-of-type`, `:empty`.
- HTML pseudo-classes (HTML mode): `:checked`, `:link`, `:disabled`, `:enabled`, `:selected`, `:invalid`, `:hover`, `:visited`.
- Functions: `:nth-child()`, `:nth-last-child()`, `:nth-of-type()`, `:nth-last-of-type()`, `:contains()`, `:lang()`.
- Selector lists: `:not()`, `:is()`, `:where()`, and `:has()` with relative combinators.

Use `cssselector.NewXMLConverter()` for case-sensitive XML translation. `Converter` caches translations in a thread-safe LRU cache bounded by `Limits.MaxCachedItems` (default `1024`).

## Filtering and XPath evaluation

- `crawler.Filter(selector)` compiles `selector` in the crawler's HTML/XML mode and returns a sub-crawler of matching elements.
- `crawler.FilterXPath(xpath)` relativizes `xpath` against each node as a fake root (matching Symfony's `Crawler::filterXPath`), so `div` or `./div` matches nodes in the current selection while `//div` searches descendants.
- `crawler.Evaluate(xpath)` runs a raw XPath 1.0 expression against each node. Inspect `result.IsCrawler()`: when true, `result.Crawler` holds the matched node-set; otherwise `result.Values` holds scalar results (`bool`, `float64`, or `string`). Calling `Evaluate` on an empty uninitialized crawler returns `domcrawler.ErrUninitialized`.

### XML namespaces

When an XML document declares only a default `xmlns="..."` and no `xmlns:prefix`, `AddXMLContent` renames that declaration away, as Symfony does, so queries like `Filter("item")` work without prefixes. Otherwise:

- Default-namespace elements are queried with the default prefix (`default` by default, changeable via `SetDefaultNamespacePrefix("atom")`).
- Prefixes declared in the document are discovered automatically.
- Register custom prefixes explicitly with `RegisterNamespace("a", "http://example.com/a")`.
- Querying an unregistered prefix returns `domcrawler.ErrUnknownNamespace`.

## Traversal and extraction

| Operation | Methods | Empty-list behavior |
| --- | --- | --- |
| Positional | `Eq(i)`, `First()`, `Last()`, `Slice(offset, length...)` | Returns empty crawler |
| Callbacks | `Each(fn)`, `Reduce(fn)` | Returns empty slice / crawler |
| Tree navigation | `Children(sel...)`, `Siblings()`, `NextAll()`, `PreviousAll()`, `Ancestors()`, `Closest(sel)` | Returns `ErrEmptyNodeList` (`Closest` returns `nil, nil` if no ancestor matches) |
| Matching | `Matches(selector)` | Returns `false, nil` |
| Text | `Text()`, `Text(false)`, `TextOr(def, norm...)`, `InnerText(norm...)` | `Text` and `InnerText` return `ErrEmptyNodeList`; `TextOr` returns `def` |
| Markup | `HTML()`, `HTMLOr(def)`, `OuterHTML()` | `HTML`/`OuterHTML` return `ErrEmptyNodeList`; `HTMLOr` returns `def` |
| Attributes | `Attr(name)`, `AttrOr(name, def)`, `NodeName()` | `Attr`/`NodeName` return `ErrEmptyNodeList`; `AttrOr` returns `def` |
| Bulk extract | `Extract(attrs)` (`_text`, `_name`, or attribute names), `ExtractOne(attr)` | Returns empty slice |
