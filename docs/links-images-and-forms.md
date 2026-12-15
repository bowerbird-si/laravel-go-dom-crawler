# Links, images, and forms

Resolve relative URIs against base URLs, extract `Link` and `Image` elements, and populate, validate, and serialize HTML forms and form fields.

## Base-URI resolution

`domcrawler.ResolveURI(uri, baseURI)` turns a relative, scheme-relative, query-only, or fragment URI into an absolute URI using RFC 3986 path canonicalization:

- Absolute URIs (with any scheme such as `https:`, `mailto:`, `data:`) are returned trimmed as-is.
- Empty `uri` returns `baseURI` without its `#fragment`.
- `#section` replaces any fragment on `baseURI`; `?k=v` replaces both query and fragment.
- `//cdn.example.com/app.js` inherits the scheme of `baseURI`.
- Passing a relative URI with an empty `baseURI` returns `domcrawler.ErrRelativeURIWithoutBase`.

When `AddHTMLContent` loads an HTML document containing `<base href="...">`, the crawler resolves that `<base>` tag against the initial URI and stores it as `BaseHref()`.

## Links and images

- `crawler.SelectLink(text)` selects `<a>` elements whose normalized text or child `<img alt>` contains `text`.
- `crawler.Link(method...)` returns a `*domcrawler.Link` for the first element (`<a>`, `<area>`, or `<link>`); `Links()` returns links for every element in the selection. Call `link.URI()` and `link.Method()`.
- `crawler.SelectImage(alt)` selects `<img>` elements whose normalized `alt` contains `alt`.
- `crawler.Image()` and `crawler.Images()` wrap `<img>` nodes and resolve `src` via `img.URI()`.

Calling `Link()` or `Image()` on a non-matching tag (such as `<div>`) returns `domcrawler.ErrInvalidNode`.

## HTML forms

Select either a submit button (`SelectButton(value)`) or a `<form>` element (`Filter("form")`) and call `Form(values, method...)`:

- `Form` resolves the `<form>` element through the button's HTML5 `form="id"` attribute or ancestor `<form>`.
- HTML5 `formaction` and `formmethod` attributes on the submit button override the form's `action` and `method`.
- `<input type="image" name="coord">` submits `coord.x=0` and `coord.y=0`.
- Fields outside `<form>` linked via `form="id"` are included when the form has an `id`; fields inside `<template>` are ignored unless inside `<turbo-stream>`.
- When `<base href>` is present, it applies to non-empty `action` attributes, while an empty `action` resolves against the document's `URI()`.
- For non-body methods (such as `GET`), `form.URI()` merges existing action query parameters with `form.OrderedValues()`.

### Form fields

| Field type | HTML elements | Key methods |
| --- | --- | --- |
| `*InputFormField` | `<input>` (text, hidden, email, etc.), `<button>` | `Value()`, `StringValue()`, `SetValue()`, `IsDisabled()`, `Label()` |
| `*TextareaFormField` | `<textarea>` | `Value()`, `StringValue()`, `SetValue()`, `IsDisabled()`, `Label()` |
| `*ChoiceFormField` | `<select>`, `<input type="checkbox">`, `<input type="radio">` | `Select()`, `SelectByText()`, `Tick()`, `Untick()`, `AddChoice()`, `DisableValidation()`, `AvailableOptionValues()`, `IsMultiple()`, `Type()` |
| `*FileFormField` | `<input type="file">` | `Upload(path)`, `SetFilePath(path)`, `SetErrorCode(code)`, `FileValue()`, `Cleanup()` |

### Reading submitted values

- `form.Values()` returns a flat map of non-disabled, non-file fields keyed by fully qualified name (for example `user[name]`).
- `form.OrderedValues()` preserves deterministic DOM/registry order.
- `form.PHPValues()` expands bracket notation (`user[roles][0]`) into nested Go maps and slices, matching PHP's `Form::getPhpValues()`.
- `form.Files()` and `form.PHPFiles()` return non-disabled file fields for `POST`, `PUT`, `DELETE`, and `PATCH` forms (and an empty map for `GET`).
- Always `defer form.Cleanup()` when using `FileFormField.Upload(path)` so temporary upload copies are removed.
