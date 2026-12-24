# Troubleshooting

The errors `laravel-go-dom-crawler` answers, and what to do about each.

Every error of the `domcrawler` package is an `*domcrawler.Error`. Its message is the text of the exception PHP throws for the same condition, and `domcrawler.PHPErrorClass(err)` names the class of that exception. A sentinel such as `ErrEmptyNodeList` answers `errors.Is` for every error of its kind.

## `domcrawler.ErrEmptyNodeList`

- **Symptom:** `Text()`, `InnerText()`, `HTML()`, `OuterHTML()`, `Attr()`, `NodeName()`, `Siblings()`, `Children()`, `Ancestors()`, `Closest()`, `Link()`, `Links()`, `Image()`, `Images()` or `Form()` returns `ErrEmptyNodeList`.
- **Cause:** The crawler has no node: a `Filter()`, `FilterXPath()`, `SelectLink()` or `SelectButton()` before it matched nothing.
- **Fix:** Check `Count()` first, or take the variant that returns a default: `TextOr(default)`, `HTMLOr(default)` and `AttrOr(name, default)`.

## "The selected node should be instance of DOMElement"

- **Symptom:** `Attr()`, `HTML()`, `Form()`, `Link()` or `Image()` returns an error that starts with `The selected node should be instance of DOMElement`.
- **Cause:** The first node of the crawler is not an element, as after `FilterXPath("//p/text()")` or `FilterXPath("//a/@href")`.
- **Fix:** Select elements: add `..` for the element that owns an attribute, or `parent::*`.

## `domcrawler.ErrUninitialized`

- **Symptom:** `Evaluate(xpath)` returns `ErrUninitialized`.
- **Cause:** The crawler was made with `domcrawler.New()` and holds no document, or `AddContent` was given a content type that is neither HTML nor XML, such as `text/plain`, which PHP ignores too.
- **Fix:** Load a document with `NewFromHTML`, `NewFromXML`, `AddHTMLContent` or `AddXMLContent` before `Evaluate`.

## `domcrawler.ErrUnknownNamespace`

- **Symptom:** `FilterXPath` on an XML document fails with `ErrUnknownNamespace`.
- **Cause:** The expression uses a prefix, such as `atom:entry`, that the document does not declare and the crawler was not told of. An element in the default namespace of the document is reached through the default prefix, `default` unless `SetDefaultNamespacePrefix` names another.
- **Fix:** Call `crawler.RegisterNamespace("a", "http://example.com/a")`, or `crawler.SetDefaultNamespacePrefix("atom")`, before the query.

## `domcrawler.ErrRelativeURIWithoutBase`

- **Symptom:** `ResolveURI`, `Link()`, `Image()` or `Form()` fails with `ErrRelativeURIWithoutBase`.
- **Cause:** The `href`, `src` or `action` is relative, and the crawler has no URI: it was made without `WithURI`.
- **Fix:** Give the page's absolute URI with `domcrawler.WithURI("https://example.com/page")`, or `Config.DefaultURI` in the `laraveldomcrawler` package.

## `domcrawler.ErrLimitExceeded` or `cssselector.ErrLimitExceeded`

- **Symptom:** Reading a document, translating a CSS selector or evaluating an XPath expression returns `ErrLimitExceeded`. The error names the limit in its `Limit` field and its bound in `Max`.
- **Cause:** The input is over one of the limits of [Security](security.md#resource-limits): `MaxDocumentBytes`, `MaxNestingDepth`, `MaxNodes`, `MaxXPathBytes`, `MaxXPathDepth`, `MaxXPathSteps`, `MaxFormFieldDepth`, `MaxInputVars`, or `cssselector.Limits.MaxSelectorBytes`.
- **Fix:** Refuse such input at the edge, or raise the one limit that is in the way with `domcrawler.WithLimits(limits)` for documents you trust.

## `cssselector.ErrSyntax` for a long or deeply nested selector

- **Symptom:** `Filter` or `ToXPath` returns `cssselector.ErrSyntax` for a selector with more than 512 simple selectors and combinators, or more than 16 nested `:is()`, `:where()` or `:has()`.
- **Cause:** Symfony's parser has these limits too, and throws `SyntaxErrorException` there.
- **Fix:** Shorten the selector, or raise `MaxParts`, `MaxNestingDepth` or `MaxHasNestingDepth` in `cssselector.Limits`.

## `cssselector.ErrExpression` on `::before` or `*:first-of-type`

- **Symptom:** `Filter` or `ToXPath` returns `cssselector.ErrExpression`.
- **Cause:** XPath 1.0 cannot stand for a pseudo-element (`::before`, `::after`, `:first-line`) or for an `*-of-type` selector without an element (`*:first-of-type`, `*:nth-of-type(2)`). Symfony refuses them too.
- **Fix:** Leave the pseudo-element out, and name the element before `:first-of-type` or `:nth-of-type()`, as in `li:first-of-type`.

## `domcrawler.ErrFieldNotFound` or `domcrawler.ErrInvalidArgument` when setting form values

- **Symptom:** `SetValues`, `SetField` or `Select` returns `ErrFieldNotFound` ("Unreachable field ...") or `ErrInvalidArgument` ("Input ... cannot take ... as a value").
- **Cause:** The name reaches no field of the form, or the value is not among the `value` attributes of the `<option>`, radio or checkbox elements of the field.
- **Fix:** Check `form.Has(name)` and `choice.AvailableOptionValues()`. To submit a value the document does not offer, call `form.DisableValidation()` first.
