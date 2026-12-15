# Migrating from PHP

Map every `symfony/dom-crawler` 8.2.1 and `symfony/css-selector` 8.2.1 call to its Go equivalent in `laravel-go-dom-crawler`.

## Side-by-side example

PHP (`symfony/dom-crawler` + `symfony/css-selector`):

```php
$crawler = new Crawler($html, 'https://example.com/posts/1');
$title = $crawler->filter('article > h1')->text();
$link = $crawler->selectLink('Read more')->link();
$uri = $link->getUri();

$form = $crawler->selectButton('Submit')->form(['handle' => 'jane_placeholder']);
$values = $form->getPhpValues();
```

Go (`laravel-go-dom-crawler`):

```go
crawler, err := domcrawler.NewFromHTML(html, domcrawler.WithURI("https://example.com/posts/1"))
heading, err := crawler.Filter("article > h1")
title, err := heading.Text()

linkCrawler, err := crawler.SelectLink("Read more")
link, err := linkCrawler.Link()
uri, err := link.URI()

btn, err := crawler.SelectButton("Submit")
form, err := btn.Form(map[string]any{"handle": "jane_placeholder"})
defer func() { _ = form.Cleanup() }()
values := form.PHPValues()
```

## API mapping

### CSS selector converter (`cssselector`)

| PHP (`symfony/css-selector`) | Go (`cssselector`) |
| --- | --- |
| `new CssSelectorConverter(true)` | `cssselector.NewHTMLConverter()` |
| `new CssSelectorConverter(false)` | `cssselector.NewXMLConverter()` |
| `$converter->toXPath($css)` | `converter.ToXPath(css)` |
| `$converter->toXPath($css, $prefix)` | `converter.ToXPathWithPrefix(css, prefix)` |
| `Translator::getXpathLiteral($s)` | `cssselector.XPathLiteral(s)` |
| `Parser::parseSeries($tokens)` | `cssselector.ParseSeries(tokens)` |
| `CssSelectorConverter::$maxCachedItems` | `cssselector.Limits.MaxCachedItems` via `WithLimits` |

### Crawler (`domcrawler`)

| PHP (`symfony/dom-crawler`) | Go (`domcrawler`) |
| --- | --- |
| `new Crawler($html, $uri, $baseHref)` | `domcrawler.NewFromHTML(html, WithURI(uri), WithBaseHref(baseHref))` |
| `$crawler->addContent($content, $type)` | `crawler.AddContent(content, contentType)` |
| `$crawler->addHtmlContent($html, $charset)` | `crawler.AddHTMLContent(html, charset)` |
| `$crawler->addXmlContent($xml, $charset)` | `crawler.AddXMLContent(xml, charset)` |
| `$crawler->addDocument($dom)` / `addNode($n)` / `addNodes($ns)` | `crawler.AddDocument(doc)` / `AddNode(n)` / `AddNodes(ns)` |
| `$crawler->clear()` / `count()` / `getNode($i)` | `crawler.Clear()` / `Count()` / `Node(i)` |
| `$crawler->getUri()` / `getBaseHref()` | `crawler.URI()` / `BaseHref()` |
| `$crawler->filter($css)` / `filterXPath($xp)` | `crawler.Filter(css)` / `FilterXPath(xp)` |
| `$crawler->evaluate($xp)` | `crawler.Evaluate(xp)` (`EvaluateResult`) |
| `$crawler->registerNamespace($p, $ns)` | `crawler.RegisterNamespace(p, ns)` |
| `$crawler->setDefaultNamespacePrefix($p)` | `crawler.SetDefaultNamespacePrefix(p)` |
| `Crawler::xpathLiteral($s)` | `domcrawler.XPathLiteral(s)` |
| `$crawler->eq($i)` / `first()` / `last()` / `slice($o, $l)` | `crawler.Eq(i)` / `First()` / `Last()` / `Slice(o, l)` |
| `$crawler->each($fn)` / `reduce($fn)` | `crawler.Each(fn)` / `Reduce(fn)` |
| `$crawler->children($sel)` / `siblings()` / `nextAll()` / `previousAll()` / `ancestors()` | `crawler.Children(sel)` / `Siblings()` / `NextAll()` / `PreviousAll()` / `Ancestors()` |
| `$crawler->matches($sel)` / `closest($sel)` | `crawler.Matches(sel)` / `Closest(sel)` |
| `$crawler->text($default, true)` | `crawler.Text()` or `crawler.TextOr(def, true)` |
| `$crawler->text($default, false)` | `crawler.TextRaw()` or `crawler.TextOr(def, false)` |
| `$crawler->innerText($normalize)` | `crawler.InnerText(normalize)` |
| `$crawler->html($default)` / `outerHtml()` | `crawler.HTML()` / `HTMLOr(def)` / `OuterHTML()` |
| `$crawler->attr($name, $default)` / `nodeName()` | `crawler.Attr(name)` / `AttrOr(name, def)` / `NodeName()` |
| `$crawler->extract($attrs)` | `crawler.Extract(attrs)` / `ExtractOne(attr)` |
| `UriResolver::resolve($uri, $base)` | `domcrawler.ResolveURI(uri, base)` |
| `$crawler->selectLink($v)` / `link($m)` / `links()` | `crawler.SelectLink(v)` / `Link(m)` / `Links()` |
| `$crawler->selectImage($v)` / `image()` / `images()` | `crawler.SelectImage(v)` / `Image()` / `Images()` |
| `$crawler->selectButton($v)` / `form($vals, $m)` | `crawler.SelectButton(v)` / `Form(vals, m)` |

### Forms, fields, and constraints

| PHP (`symfony/dom-crawler`) | Go (`domcrawler` / `laraveldomcrawler`) |
| --- | --- |
| `$form->getUri()` / `getMethod()` / `getName()` | `form.URI()` / `Method()` / `Name()` |
| `$form->setValues($v)` / `getValues()` / `getPhpValues()` | `form.SetValues(v)` / `Values()` / `OrderedValues()` / `PHPValues()` |
| `$form->getFiles()` / `getPhpFiles()` | `form.Files()` / `PHPFiles()` |
| `$form->has($n)` / `get($n)` / `set($f)` / `remove($n)` / `all()` | `form.Has(n)` / `Get(n)` / `Set(f)` / `Remove(n)` / `All()` |
| `$form->disableValidation()` | `form.DisableValidation()` |
| `$choice->select($v)` / `selectByText($t)` / `tick()` / `untick()` | `choice.Select(v)` / `SelectByText(t...)` / `Tick()` / `Untick()` |
| `$file->upload($p)` / `setFilePath($p)` / `setErrorCode($c)` | `file.Upload(p)` / `SetFilePath(p)` / `SetErrorCode(c)` |
| `CrawlerSelectorExists` / `Count` / `TextSame` / `TextContains` / `AnySelectorText*` / `AttributeValueSame` | `Crawler.Selector*` methods or `laraveldomcrawler.Assertions.AssertSelector*` |

## Differences from PHP

There are no `diverged` abilities in `parity.toml`: all 36 upstream abilities are `covered` and verified against 234 PHP-generated fixtures.

Go-specific ergonomics to keep in mind when porting code:

- **Explicit error returns:** Operations that throw `InvalidArgumentException`, `LogicException`, `SyntaxErrorException`, or `ExpressionErrorException` in PHP return typed sentinel errors (`ErrEmptyNodeList`, `ErrInvalidNode`, `ErrInvalidArgument`, `ErrRelativeURIWithoutBase`, `ErrUnknownNamespace`, `cssselector.ErrSyntax`, `cssselector.ErrExpression`).
- **Explicit temp-file cleanup:** PHP cleans up temporary files created by `FileFormField::upload()` via `register_shutdown_function`. In Go, call `defer form.Cleanup()` (or `fileField.Cleanup()`) so temporary copies are removed promptly.
- **Default security limits:** Document bytes (16 MiB), nesting depth (256), node count (200,000), XPath depth (64), XPath steps (1,000,000), and selector complexity limits are enforced by default via `DefaultLimits()`.
