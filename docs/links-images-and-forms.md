# Links, images, and forms

Resolve relative URIs, read the `Link` and `Image` elements of a document, and fill an HTML form as its fields submit it.

## Base-URI resolution

`domcrawler.ResolveURI(uri, baseURI)` resolves a relative, protocol-relative, query-only or fragment URI as Symfony's `UriResolver::resolve()` does:

- An absolute URI, with any scheme (`https:`, `mailto:`, `data:`), comes back trimmed as it is.
- An empty `uri` gives `baseURI` without its `#fragment`.
- `#section` replaces the fragment of `baseURI`; `?k=v` replaces its query and its fragment.
- `//cdn.example.com/app.js` takes the scheme of `baseURI`.
- Without a base URI, a `uri` that is not absolute is `domcrawler.ErrRelativeURIWithoutBase`. Give one base URI as the second argument, or none; as in PHP, the empty string is a base URI of its own.

When an HTML document has a `<base href="...">`, the crawler resolves it against the page's URI and `BaseHref()` gives the result.

## Links and images

- `crawler.SelectLink(text)` selects the `<a>` elements whose text, or the `alt` of an `<img>` in it, has `text` as a word.
- `crawler.Link(method...)` gives the `*domcrawler.Link` of the first node, an `<a>`, `<area>` or `<link>` element; `crawler.Links()` gives one for every node. `link.URI()` resolves the `href` and `link.Method()` gives the method.
- `crawler.SelectImage(alt)` selects the `<img>` elements whose `alt` has `alt` as a word.
- `crawler.Image()` and `crawler.Images()` give the `*domcrawler.Image` of the nodes; `img.URI()` resolves the `src`.

A method that needs one node on an empty crawler returns `domcrawler.ErrEmptyNodeList`. `Link()` and `Image()` on an element of another tag, such as `<div>`, return `domcrawler.ErrInvalidNode`, where PHP throws `LogicException`.

## HTML forms

Select a submit button with `SelectButton(value)`, or the `<form>` element with `Filter("form")`, then call `Form(values, method...)`:

```go
button, err := crawler.SelectButton("Register")
if err != nil {
	return err
}
form, err := button.Form(domcrawler.InputValues(map[string]any{"handle": "jane_placeholder"}))
if err != nil {
	return err
}
defer form.Cleanup()
```

- `values` is a `[]domcrawler.ValuePair`, in the order PHP's array has them: `Form` sets them in that order and stops at the first field that refuses its value. `domcrawler.InputValues` builds the list from a Go map, with its keys in order.
- `Form` finds the `<form>` through the button's `form` attribute or its ancestors.
- The button's `formaction` and `formmethod` attributes override the form's `action` and `method`, and `method`, when it is not empty, overrides both.
- `<input type="image" name="coord">` submits `coord.x` and `coord.y`.
- The `action` resolves against the URI of the page, or against the document's `<base href>` when the crawler has one and the form has an `action`.
- For a form that sends its fields in the query string, such as a `GET` form, `form.URI()` reads the query of the action as PHP's `parse_str()` does and adds the fields to it.

### Fields

`form.Field(name)` gives the field a name reaches, and `form.Choice(name)` and `form.File(name)` a choice or a file field; `form.Has(name)` tells whether the name reaches a field. A name reaches into a group of fields by its brackets: `user[name]`.

| Field type | HTML elements | Methods |
| --- | --- | --- |
| `*InputFormField` | `<input>`, and a `<button>` that submits | `Value()`, `SetValue(value)`, `IsDisabled()`, `Label()`, `LabelText()` |
| `*TextareaFormField` | `<textarea>` | `Value()`, `SetValue(value)`, `IsDisabled()`, `Label()`, `LabelText()` |
| `*ChoiceFormField` | `<select>`, `<input type="checkbox">`, `<input type="radio">` | `Select(value)`, `SelectByText(text)`, `SelectTexts(texts)`, `Tick()`, `Untick()`, `AvailableOptionValues()`, `IsMultiple()`, `Type()`, `DisableValidation()` |
| `*FileFormField` | `<input type="file">` | `Upload(path)`, `SetFilePath(path)`, `SetErrorCode(code)`, `Value()`, `Cleanup()` |

`form.SetValues(values)` sets several fields, `form.SetField(name, value)` one; `form.Remove(name)` takes one out.

### What the form submits

- `form.OrderedValues()` gives the fields that are not disabled and have a value, with their values, in the order the form lists them, as `Form::getValues()` does; `form.Values()` gives the same keyed by name.
- `form.PHPValues()` gives them as `Form::getPhpValues()` does: `user[roles][0]` becomes a nested map, or a slice where the keys count from 0.
- `form.OrderedFiles()` and `form.Files()` give the file fields, and `form.PHPFiles()` the same as PHP's `getPhpFiles()`: none for a form that sends its fields in the query string.
- `FileFormField.Upload(path)` copies the file to a temporary file. Call `form.Cleanup()` when the form is done: PHP removes its copies when the request ends, Go has no such moment.

## Differences from PHP

- A field that takes several values, such as a `<select multiple>`, takes a list in Go: `SetValues` refuses a map where PHP keeps the keys of the array.
- `PHPValues()` and `PHPFiles()` are maps keyed by name where PHP returns a list: two fields named `0[]` give PHP `["", ""]` and the port `{"0": "", "1": ""}`.
- Where `Remove(name)` ends in PHP with a fatal `Error`, because the last segment of the name lies under a field, it answers `domcrawler.ErrFieldAsArray`.
