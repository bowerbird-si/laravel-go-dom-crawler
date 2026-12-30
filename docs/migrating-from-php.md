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

button, err := crawler.SelectButton("Submit")
form, err := button.Form(domcrawler.InputValues(map[string]any{"handle": "jane_placeholder"}))
defer form.Cleanup()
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
| `Parser::parse($css)` | `cssselector.Parse(css)` |
| `Translator::getXpathLiteral($s)` | `cssselector.XPathLiteral(s)` |
| `CssSelectorConverter::$maxCachedItems` | `cssselector.Limits.MaxCachedItems`, through `cssselector.WithLimits` |

### Crawler (`domcrawler`)

| PHP (`symfony/dom-crawler`) | Go (`domcrawler`) |
| --- | --- |
| `new Crawler($html, $uri, $baseHref)` | `domcrawler.NewFromHTML(html, WithURI(uri), WithBaseHref(baseHref))` |
| `new Crawler($xml, $uri)` | `domcrawler.NewFromXML(xml, WithURI(uri))` |
| `$crawler->addContent($content, $type)` | `crawler.AddContent(content, contentType)` |
| `$crawler->addHtmlContent($html, $charset)` | `crawler.AddHTMLContent(html, charset)` |
| `$crawler->addXmlContent($xml)` | `crawler.AddXMLContent(xml)` |
| `$crawler->addDocument($dom)` / `addNode($n)` / `addNodes($ns)` | `crawler.AddDocument(doc)` / `AddNode(n)` / `AddNodes(ns)` |
| `$crawler->clear()` / `count()` / `getNode($i)` | `crawler.Clear()` / `Count()` / `Node(i)` |
| `$crawler->getUri()` / `getBaseHref()` | `crawler.URI()` / `BaseHref()`, each as the value and whether there is one; PHP's `null` is `false` |
| `$crawler->filter($css)` / `filterXPath($xp)` | `crawler.Filter(css)` / `FilterXPath(xp)` |
| `$crawler->evaluate($xp)` | `crawler.Evaluate(xp)`, which gives an `EvaluateResult` |
| `$crawler->registerNamespace($p, $ns)` | `crawler.RegisterNamespace(p, ns)` |
| `$crawler->setDefaultNamespacePrefix($p)` | `crawler.SetDefaultNamespacePrefix(p)` |
| `Crawler::xpathLiteral($s)` | `domcrawler.XPathLiteral(s)` |
| `$crawler->eq($i)` / `first()` / `last()` / `slice($o, $l)` | `crawler.Eq(i)` / `First()` / `Last()` / `Slice(o, l)` |
| `$crawler->each($fn)` / `reduce($fn)` | `crawler.Each(fn)` / `Reduce(fn)` |
| `$crawler->children($sel)` / `siblings()` / `nextAll()` / `previousAll()` / `ancestors()` | `crawler.Children(sel)` / `Siblings()` / `NextAll()` / `PreviousAll()` / `Ancestors()` |
| `$crawler->matches($sel)` / `closest($sel)` | `crawler.Matches(sel)` / `Closest(sel)` |
| `$crawler->text($default, true)` | `crawler.Text()`, or `crawler.TextOr(default)` |
| `$crawler->text($default, false)` | `crawler.Text(false)`, or `crawler.TextOr(default, false)` |
| `$crawler->innerText($normalize)` | `crawler.InnerText(normalize)` |
| `$crawler->html($default)` / `outerHtml()` | `crawler.HTML()` / `HTMLOr(default)` / `OuterHTML()` |
| `$crawler->attr($name, $default)` / `nodeName()` | `crawler.Attr(name)` / `AttrOr(name, default)` / `NodeName()` |
| `$crawler->extract($attrs)` | `crawler.Extract(attrs)`, which gives a row for every node |
| `UriResolver::resolve($uri, $base)` | `domcrawler.ResolveURI(uri, base)` |
| `$crawler->selectLink($v)` / `link($m)` / `links()` | `crawler.SelectLink(v)` / `Link(m)` / `Links()` |
| `$crawler->selectImage($v)` / `image()` / `images()` | `crawler.SelectImage(v)` / `Image()` / `Images()` |
| `$crawler->selectButton($v)` / `form($vals, $m)` | `crawler.SelectButton(v)` / `Form(vals, m)` |

`crawler.Attr(name)` gives three values: the attribute, whether the node has it, and the error. PHP's `null` is `false` in the second.

### Forms, fields, and constraints

| PHP (`symfony/dom-crawler`) | Go (`domcrawler` / `laraveldomcrawler`) |
| --- | --- |
| `$form->getUri()` / `getMethod()` / `getName()` | `form.URI()` / `Method()` / `Name()` |
| `$form->setValues($v)` | `form.SetValues(domcrawler.InputValues(v))` |
| `$form[$name] = $v` | `form.SetField(name, v)` |
| `$form->getValues()` | `form.OrderedValues()`, or `form.Values()` keyed by name |
| `$form->getPhpValues()` | `form.PHPValues()` |
| `$form->getFiles()` / `getPhpFiles()` | `form.OrderedFiles()` / `Files()` / `PHPFiles()` |
| `$form->has($n)` / `get($n)` / `all()` | `form.Has(n)` / `form.Field(n)` / `form.Choice(n)` / `form.File(n)` / `All()` |
| `$form->set($f)` / `remove($n)` | `form.Set(f)` / `Remove(n)` |
| `$form->disableValidation()` | `form.DisableValidation()` |
| `$choice->select($v)` / `selectByText($t)` / `tick()` / `untick()` | `choice.Select(v)` / `SelectByText(t)` / `Tick()` / `Untick()` |
| `$file->upload($p)` / `setFilePath($p)` / `setErrorCode($c)` | `file.Upload(p)` / `SetFilePath(p)` / `SetErrorCode(c)` |
| `CrawlerSelectorExists` and the other constraints of `Test/Constraint` | the `Crawler.Selector*` methods, or `laraveldomcrawler.Assertions.AssertSelector*` |

## Differences from PHP

The README lists what the port answers where PHP answers otherwise, in [Differences from PHP](../README.md#differences-from-php): the HTML and XML parsers, invalid XPath, `extract()` on a text node, and the shape of a form's values.

Go conventions to keep in mind when porting code:

- **Errors as values:** an operation that throws `InvalidArgumentException`, `LogicException`, `SyntaxErrorException` or `ExpressionErrorException` in PHP returns an error. Each is an `*domcrawler.Error` or an error of `cssselector`, and `domcrawler.PHPErrorClass(err)` or `cssselector.PHPErrorClass(err)` names the class of the PHP exception it stands for. The sentinels (`ErrEmptyNodeList`, `ErrInvalidNode`, `ErrInvalidArgument`, `ErrFieldNotFound`, `ErrRelativeURIWithoutBase`, `ErrUnknownNamespace`, `ErrLimitExceeded`, `ErrXmlParse`, `cssselector.ErrSyntax`, `cssselector.ErrExpression`) answer `errors.Is` for every error of their kind.
- **Temporary files:** PHP removes the copies `FileFormField::upload()` makes when the request ends. In Go, call `form.Cleanup()` when the form is done.
- **Safety limits:** the limits of `domcrawler.DefaultLimits()` and `cssselector.DefaultLimits()` are always on; they are PHP's own where it has one, such as Symfony's limit of 512 parts in a selector, and the port's own elsewhere. [Security](security.md) lists them.

## XML diagnostics in 0.3

Namespace errors and duplicate XML attributes now use the same wording in Go and Rust.
For example, `<a b="1" b="2"/>` gives `XML parse error: duplicate attribute 'b' at 1:10`.
Match `ErrXmlParse` instead of comparing the message.
