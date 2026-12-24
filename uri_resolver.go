// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT), `UriResolver.php` and
// `AbstractUriElement.php`. The resolver asks PHP's `parse_url()` two questions: has this string a
// scheme, and what is the path of this one. PHP answers with rules of its own, which
// [phpParseURL] follows. See NOTICE.

package domcrawler

import (
	"errors"
	"strings"
)

// ResolveURI resolves a relative, fragment, query or protocol-relative URI against a base URI,
// matching Symfony's `UriResolver::resolve($uri, $baseUri)`.
//
// Give one base URI, the empty string included, as PHP keeps `”` apart from null: without one, a
// uri that is not absolute is [ErrRelativeURIWithoutBase].
func ResolveURI(uri string, baseURI ...string) (string, error) {
	switch len(baseURI) {
	case 0:
		return resolveURI(uri, "", false)
	case 1:
		return resolveURI(uri, baseURI[0], true)
	}
	return "", errors.New("domcrawler: ResolveURI takes one base URI")
}

// resolveAgainstURI resolves uri against the URI of the page it was found on, where the empty
// string is no URI at all, as PHP's null.
func resolveAgainstURI(uri, currentURI string) (string, error) {
	return resolveURI(uri, currentURI, currentURI != "")
}

func resolveURI(uri string, baseURI string, hasBase bool) (string, error) {
	uri = phpTrim(uri)

	// Absolute URL? `null !== parse_url($uri (or $uri.'#'), PHP_URL_SCHEME)`: a scheme before any
	// `?` or `#`, or a string `parse_url()` gives up on, which returns `false`.
	if url, ok := phpParseURL(probeWithFragment(uri)); !ok || url.hasScheme {
		return uri, nil
	}
	if !hasBase {
		return "", newError(KindRelativeURIWithoutBase, "The URI is relative, so you must define its base URI passing an absolute URL.")
	}

	// Empty URI -> base URI without fragment
	if uri == "" {
		return cleanupAnchor(baseURI), nil
	}

	// Fragment-only URI
	if strings.HasPrefix(uri, "#") {
		return cleanupAnchor(baseURI) + uri, nil
	}

	baseCleaned := cleanupURI(baseURI)

	// Query-only URI
	if strings.HasPrefix(uri, "?") {
		return baseCleaned + uri, nil
	}

	// Protocol-relative URI (//host/...)
	if strings.HasPrefix(uri, "//") {
		return pregBeforeDoubleSlash(baseCleaned) + uri, nil
	}

	// The authority of the base, and what follows it in the base URI.
	baseOrigin, baseTail := splitAuthority(baseURI, baseCleaned)

	splitPos := strings.IndexAny(uri, "?#")
	if splitPos < 0 {
		splitPos = len(uri)
	}
	uriPath, queryAndFragment := uri[:splitPos], uri[splitPos:]

	var path string
	if strings.HasPrefix(uriPath, "/") {
		// Absolute path.
		path = canonicalizePath(uriPath)
	} else {
		// Relative path: `parse_url(substr($baseUri, strlen($baseUriCleaned)), PHP_URL_PATH) ?? ''`.
		basePath := ""
		if url, ok := phpParseURL(baseTail); ok {
			basePath = url.path
		}
		dir := ""
		if idx := strings.LastIndexByte(basePath, '/'); idx >= 0 {
			dir = basePath[:idx]
		}
		path = canonicalizePath(dir + "/" + uriPath)
	}

	sep := ""
	if path == "" || path[0] != '/' {
		sep = "/"
	}
	return baseOrigin + sep + path + queryAndFragment, nil
}

// hasURIScheme tells whether a URI looks absolute to `AbstractUriElement::__construct`: PHP's
// `parse_url()` finds a scheme before any `?` or `#`. A string PHP cannot parse at all counts as
// relative there.
func hasURIScheme(uri string) bool {
	url, ok := phpParseURL(probeWithFragment(uri))
	return ok && url.hasScheme
}

// probeWithFragment is Symfony's probe for `UriResolver::resolve()` and
// `AbstractUriElement::__construct()`:
// `parse_url(str_contains($uri, '?') || str_contains($uri, '#') ? $uri : $uri.'#', ...)`.
func probeWithFragment(uri string) string {
	if strings.ContainsAny(uri, "?#") {
		return uri
	}
	return uri + "#"
}

// phpURL is what PHP's `parse_url()` reads in a string.
type phpURL struct {
	// scheme is the scheme, without the colon.
	scheme    string
	hasScheme bool
	// path is the path, with control bytes replaced by `_`.
	path    string
	hasPath bool
}

// phpParseURL is PHP's `parse_url()`: false is its `false`, for a string it refuses as a URL.
//
// A scheme is a `:` that is not the first byte, whose left side holds only letters, digits, `+`,
// `-` and `.`, and that is not followed by a port-like rest (`host:8080/x` has a host, not a
// scheme). What follows decides between no scheme and `false`: an empty host, a port that is not
// a number up to 65535, or nothing but a colon.
func phpParseURL(input string) (phpURL, bool) {
	const (
		stepPort = iota
		stepHost
		stepPath
	)

	b := input
	ue := len(b)
	s := 0
	var scheme string
	hasScheme := false
	strcspnQH := func(from int) int {
		if i := strings.IndexAny(b[from:], "?#"); i >= 0 {
			return from + i
		}
		return ue
	}
	strcspnSlashQH := func(from int) int {
		if i := strings.IndexAny(b[from:], "/?#"); i >= 0 {
			return from + i
		}
		return ue
	}
	twoSlashes := func(at int) bool { return at+1 < ue && b[at] == '/' && b[at+1] == '/' }

	step := stepPath
	portAt := 0
	colon := strings.IndexByte(b, ':')
	switch {
	case colon > 0 && !isSchemeName(b[:colon]):
		if colon+1 < ue && colon < strcspnQH(s) {
			step, portAt = stepPort, colon
		} else if twoSlashes(s) {
			s += 2
			step = stepHost
		} else {
			step = stepPath
		}
	case colon > 0:
		if colon+1 == ue {
			// Only the scheme is there.
			return phpURL{scheme: b[:colon], hasScheme: true}, true
		}
		digits := 0
		for colon+1+digits < ue && isASCIIDigit(b[colon+1+digits]) {
			digits++
		}
		portEnd := colon + 1 + digits
		if b[colon+1] != '/' && (portEnd == ue || b[portEnd] == '/') && portEnd-colon < 7 {
			// What follows the colon looks like a port, so the left side is a host, not a scheme.
			step, portAt = stepPort, colon
		} else if b[colon+1] == '/' && colon+2 < ue && b[colon+2] == '/' {
			scheme, hasScheme = b[:colon], true
			s = colon + 3
			if asciiEqualFoldString(scheme, "file") && colon+3 < ue && b[colon+3] == '/' {
				// file:///c:/dir/file: a Windows drive letter.
				if colon+5 < ue && b[colon+5] == ':' {
					s = colon + 4
				}
				step = stepPath
			} else {
				step = stepHost
			}
		} else {
			scheme, hasScheme = b[:colon], true
			s = colon + 1
			step = stepPath
		}
	case colon == 0:
		step, portAt = stepPort, 0
	default:
		if twoSlashes(s) {
			s += 2
			step = stepHost
		} else {
			step = stepPath
		}
	}

	if step == stepPort {
		portStart := portAt + 1
		portEnd := portStart
		for portEnd < ue && portEnd-portStart < 6 && isASCIIDigit(b[portEnd]) {
			portEnd++
		}
		switch {
		case portEnd-portStart > 0 && portEnd-portStart < 6 && (portEnd == ue || b[portEnd] == '/'):
			if !isPort(b[portStart:portEnd]) {
				return phpURL{}, false
			}
			if twoSlashes(s) {
				s += 2
			}
			step = stepHost
		case portStart == portEnd && portEnd == ue:
			return phpURL{}, false
		case twoSlashes(s):
			s += 2
			step = stepHost
		default:
			step = stepPath
		}
	}

	if step == stepHost {
		end := strcspnSlashQH(s)
		// A `user@` or `user:password@` part is not the host.
		if at := strings.LastIndexByte(b[s:end], '@'); at >= 0 {
			s += at + 1
		}
		// The host ends before its port, except between brackets.
		bracketed := s < ue && b[s] == '[' && end > 0 && b[end-1] == ']'
		hostEnd := end
		if !bracketed {
			if at := strings.LastIndexByte(b[s:end], ':'); at >= 0 {
				portStart := s + at + 1
				if end-portStart > 5 || end > portStart && !isPort(b[portStart:end]) {
					return phpURL{}, false
				}
				hostEnd = s + at
			}
		}
		if hostEnd < s || hostEnd-s < 1 {
			return phpURL{}, false
		}
		if end == ue {
			return phpURL{scheme: scheme, hasScheme: hasScheme}, true
		}
		s = end
	}

	// The path ends before the fragment and the query.
	end := ue
	if hash := strings.IndexByte(b[s:], '#'); hash >= 0 {
		end = s + hash
	}
	if question := strings.IndexByte(b[s:end], '?'); question >= 0 {
		end = s + question
	}
	if s < end || s == ue {
		return phpURL{scheme: scheme, hasScheme: hasScheme, path: replaceControlBytes(b[s:end]), hasPath: true}, true
	}
	return phpURL{scheme: scheme, hasScheme: hasScheme}, true
}

func isSchemeName(name string) bool {
	for i := 0; i < len(name); i++ {
		if c := name[i]; !isASCIIAlphanumeric(c) && c != '+' && c != '-' && c != '.' {
			return false
		}
	}
	return true
}

func isASCIIDigit(c byte) bool { return c >= '0' && c <= '9' }

// isPort tells whether PHP's `strtol()` reads a port of 0 to 65535 in bytes.
func isPort(bytes string) bool {
	i := 0
	for i < len(bytes) && strings.ContainsRune(" \t\n\x0b\x0c\r", rune(bytes[i])) {
		i++
	}
	negative := i < len(bytes) && bytes[i] == '-'
	if i < len(bytes) && (bytes[i] == '+' || bytes[i] == '-') {
		i++
	}
	digitsStart := i
	value := uint64(0)
	for i < len(bytes) && isASCIIDigit(bytes[i]) {
		value = value*10 + uint64(bytes[i]-'0')
		i++
	}
	return i > digitsStart && value <= 65_535 && (!negative || value == 0)
}

// replaceControlBytes is PHP's `php_replace_controlchars()`: every ASCII control byte becomes `_`.
func replaceControlBytes(text string) string {
	var out strings.Builder
	out.Grow(len(text))
	for _, c := range text {
		if c < 0x20 || c == 0x7F {
			out.WriteByte('_')
		} else {
			out.WriteRune(c)
		}
	}
	return out.String()
}

// isAbsoluteBaseURI tells whether a base URI is absolute to `AbstractUriElement::__construct`: an
// `http` or `file` prefix, case-insensitive.
func isAbsoluteBaseURI(baseURI string) bool {
	return len(baseURI) >= 4 && (asciiEqualFold([]byte(baseURI[:4]), "http") || asciiEqualFold([]byte(baseURI[:4]), "file"))
}

// validateElementBaseURI checks that a relative URI element has an absolute base URI, as the
// `AbstractUriElement` constructor does; its name the message carries, whatever the element is.
func validateElementBaseURI(rawURI, currentURI string) error {
	if !hasURIScheme(phpTrim(rawURI)) && !isAbsoluteBaseURI(currentURI) {
		return newError(KindRelativeURIWithoutBase,
			"The URL of the element is relative, so you must define its base URI passing an absolute URL to the constructor of the \"Symfony\\Component\\DomCrawler\\AbstractUriElement\" class (\"%s\" was passed).",
			currentURI)
	}
	return nil
}

// phpTrim is PHP's `trim()`: it strips ASCII space, tab, LF, CR, NUL and vertical tab.
func phpTrim(s string) string {
	return strings.Trim(s, " \t\n\r\x00\x0b")
}

func cleanupAnchor(uri string) string {
	if pos := strings.IndexByte(uri, '#'); pos >= 0 {
		return uri[:pos]
	}
	return uri
}

func cleanupQuery(uri string) string {
	if pos := strings.IndexByte(uri, '?'); pos >= 0 {
		return uri[:pos]
	}
	return uri
}

func cleanupURI(uri string) string {
	return cleanupQuery(cleanupAnchor(uri))
}

// pregBeforeDoubleSlash is `preg_replace('#^([^/]*)//.*$#', '$1', $base)`: the text before the
// first `//` that has no `/` before it. `.` matches no newline, so a newline in the rest leaves the
// base as it is. A final newline is outside the match (`$` also matches in front of it) and stays.
func pregBeforeDoubleSlash(base string) string {
	pos := strings.Index(base, "//")
	if pos < 0 || strings.Contains(base[:pos], "/") {
		return base
	}
	last := len(base) - 1
	if pos+2 <= last && strings.Contains(base[pos+2:last], "\n") {
		return base
	}
	prefix := base[:pos]
	if pos+2 < len(base) && base[last] == '\n' {
		prefix += "\n"
	}
	return prefix
}

// splitAuthority is `preg_replace('#^(.*?//[^/]*)(?:\/.*)?$#', '$1', $base)` on a base URI: its
// authority, up to and including the first `//` and the host after it. `.*?` crosses no newline, so
// a newline before the `//` leaves the base as it is; `(?:\/.*)?` is a `/…` tail without a newline,
// a final one excepted, which stays. It returns the replacement and the rest of baseURI after it,
// which is `substr($baseUri, strlen($replacement))` when nothing was left over.
func splitAuthority(baseURI, baseCleaned string) (string, string) {
	from := 0
	for {
		rel := strings.Index(baseCleaned[from:], "//")
		if rel < 0 {
			break
		}
		slashes := from + rel
		if strings.Contains(baseCleaned[:slashes], "\n") {
			break
		}
		authorityEnd := len(baseCleaned)
		if tail := strings.IndexByte(baseCleaned[slashes+2:], '/'); tail >= 0 {
			authorityEnd = slashes + 2 + tail
		}
		rest := baseCleaned[authorityEnd:]
		if rest == "" || rest[0] == '/' && !strings.Contains(rest[:len(rest)-1], "\n") {
			authority := baseCleaned[:authorityEnd]
			if authorityEnd < len(baseCleaned) && baseCleaned[len(baseCleaned)-1] == '\n' {
				authority += "\n"
			}
			return authority, baseURI[authorityEnd:]
		}
		from = slashes + 2
	}
	return baseCleaned, baseURI[len(baseCleaned):]
}

// canonicalizePath canonicalizes a URI path as RFC 3986 section 5.2.4 says, matching
// `UriResolver::canonicalizePath`.
func canonicalizePath(path string) string {
	if path == "" || path == "/" {
		return path
	}
	if strings.HasSuffix(path, "/.") || strings.HasSuffix(path, "/..") {
		path += "/"
	}
	var output []string
	for _, segment := range strings.Split(path, "/") {
		switch segment {
		case "..":
			if len(output) > 1 {
				output = output[:len(output)-1]
			}
		case ".":
		default:
			output = append(output, segment)
		}
	}
	return strings.Join(output, "/")
}
