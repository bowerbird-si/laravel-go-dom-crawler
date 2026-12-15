# Troubleshooting

Diagnose common sentinel errors, XML namespace prefix mismatches, selector syntax errors, and resource-limit rejections in `laravel-go-dom-crawler`.

## `domcrawler.ErrEmptyNodeList`

- **Symptom:** `Text()`, `HTML()`, `OuterHTML()`, `Attr()`, `NodeName()`, `Siblings()`, `Children()`, `Ancestors()`, `Closest()`, `Link()`, `Image()`, or `Form()` returns `domcrawler.ErrEmptyNodeList`.
- **Cause:** A preceding `Filter()`, `FilterXPath()`, `SelectLink()`, `SelectButton()`, or `Eq()` matched zero nodes.
- **Fix:** Check `crawler.Count() > 0` before calling single-node accessors, or use the default-returning variants `TextOr(def)`, `HTMLOr(def)`, and `AttrOr(name, def)`.

## `domcrawler.ErrUninitialized`

- **Symptom:** `Evaluate(xpath)` returns `domcrawler.ErrUninitialized`.
- **Cause:** The crawler was constructed with `domcrawler.New()` (or cleared with `Clear()`) and has no attached document, or `AddContent` ignored a non-HTML/XML content type (such as `text/plain`).
- **Fix:** Load an HTML or XML document with `NewFromHTML`, `NewFromXML`, `AddHTMLContent`, or `AddXMLContent` before calling `Evaluate`.

## `domcrawler.ErrUnknownNamespace`

- **Symptom:** `Filter` or `FilterXPath` on an XML document fails with `domcrawler.ErrUnknownNamespace`.
- **Cause:** The XPath expression uses a prefix (such as `atom:entry` or `missing:tag`) that is neither declared in the XML document nor registered on the crawler, OR the document declares both a default `xmlns` and `xmlns:prefix` and you queried without the default prefix (`default`).
- **Fix:** Call `crawler.RegisterNamespace("prefix", "http://example.com/ns")` or `crawler.SetDefaultNamespacePrefix("atom")` before querying.

## `domcrawler.ErrRelativeURIWithoutBase`

- **Symptom:** `ResolveURI`, `Link()`, `Image()`, or `Form()` fails with `domcrawler.ErrRelativeURIWithoutBase`.
- **Cause:** The element has a relative `href`, `src`, or `action` (or an empty `action`), and the crawler was created without `domcrawler.WithURI("https://example.com/...")` or `domcrawler.WithBaseHref(...)`.
- **Fix:** Pass an absolute `http://`, `https://`, or `file://` base URL via `domcrawler.WithURI(...)` (or configure `Config.DefaultURI` in `laraveldomcrawler`).

## `domcrawler.ErrLimitExceeded` or `cssselector.ErrLimitExceeded`

- **Symptom:** Parsing a document, compiling a CSS selector, or running an XPath query returns `ErrLimitExceeded`.
- **Cause:** Input exceeded one of `domcrawler.DefaultLimits()` (`MaxDocumentBytes`, `MaxNestingDepth`, `MaxNodes`, `MaxXPathBytes`, `MaxXPathDepth`, `MaxXPathSteps`, `MaxUploadFileBytes`) or `cssselector.DefaultLimits()` (`MaxSelectorBytes`, `MaxParts`, `MaxNestingDepth`, `MaxHasNestingDepth`).
- **Fix:** Reject abusive inputs at the edge, or raise only the specific limit needed via `domcrawler.WithLimits(limits)` for trusted large documents.

## `cssselector.ErrExpression` on `::before` or `*:first-of-type`

- **Symptom:** `Filter` or `ToXPath` returns `cssselector.ErrExpression`.
- **Cause:** XPath 1.0 cannot represent CSS pseudo-elements (`::before`, `::after`, `:first-line`) or untyped `*-of-type` selectors (`*:first-of-type`, `*:nth-of-type(2)`), matching `symfony/css-selector` v8.2.1.
- **Fix:** Remove pseudo-elements from selectors and specify an element type before `:first-of-type` / `:nth-of-type()` (for example `li:first-of-type`).

## `domcrawler.ErrInvalidArgument` when setting form values

- **Symptom:** `form.SetValues(...)` or `choice.Select(...)` returns `domcrawler.ErrInvalidArgument`.
- **Cause:** Either the field name does not exist in the form, or the value is not one of the `<option>` / radio / checkbox values present in the HTML.
- **Fix:** Check `form.Has(name)` and `choice.AvailableOptionValues()`, or call `form.DisableValidation()` when intentionally submitting an out-of-range value in a test.
