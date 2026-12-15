// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT). See NOTICE.

package domcrawler

import (
	"net/url"
	"regexp"
	"strings"
)

var (
	baseSchemeRe = regexp.MustCompile(`^([^/]*)//.*$`)
	baseOriginRe = regexp.MustCompile(`^(.*?//[^/]*)(?:/.*)?$`)
)

// ResolveURI resolves a relative or absolute URI against baseURI according to
// Symfony's UriResolver::resolve($uri, $baseUri).
func ResolveURI(uri, baseURI string) (string, error) {
	uri = phpTrim(uri)

	// Absolute URL?
	if hasURIScheme(uri) {
		return uri, nil
	}

	if baseURI == "" {
		return "", ErrRelativeURIWithoutBase
	}

	// Empty URI returns base URI without fragment.
	if uri == "" {
		return cleanupAnchor(baseURI), nil
	}

	// Fragment-only URI.
	if uri[0] == '#' {
		return cleanupAnchor(baseURI) + uri, nil
	}

	baseURICleaned := cleanupURI(baseURI)

	// Query-only URI.
	if uri[0] == '?' {
		return baseURICleaned + uri, nil
	}

	// Scheme-relative URL ("//example.com/path").
	if strings.HasPrefix(uri, "//") {
		scheme := baseSchemeRe.ReplaceAllString(baseURICleaned, "$1")
		return scheme + uri, nil
	}

	baseOrigin := baseOriginRe.ReplaceAllString(baseURICleaned, "$1")

	pos := strings.IndexAny(uri, "?#")
	var queryAndFragment string
	if pos >= 0 {
		queryAndFragment = uri[pos:]
		uri = uri[:pos]
	}

	var path string
	if strings.HasPrefix(uri, "/") {
		// Absolute path.
		path = canonicalizePath(uri)
	} else {
		// Relative path.
		basePath := ""
		if len(baseURI) >= len(baseOrigin) {
			rest := baseURI[len(baseOrigin):]
			basePath = phpParseURLPath(rest)
		}
		dir := ""
		if idx := strings.LastIndexByte(basePath, '/'); idx >= 0 {
			dir = basePath[:idx]
		}
		path = canonicalizePath(dir + "/" + uri)
	}

	sep := ""
	if path == "" || path[0] != '/' {
		sep = "/"
	}
	return baseOrigin + sep + path + queryAndFragment, nil
}

// hasURIScheme mirrors PHP's:
// null !== parse_url(\strlen($uri) !== strcspn($uri, '?#') ? $uri : $uri.'#', PHP_URL_SCHEME)
func hasURIScheme(uri string) bool {
	probe := uri
	if !strings.ContainsAny(probe, "?#") {
		probe += "#"
	}
	// RFC 3986 scheme: ALPHA *( ALPHA / DIGIT / "+" / "-" / "." ) ":"
	colon := strings.IndexByte(probe, ':')
	if colon <= 0 {
		return false
	}
	scheme := probe[:colon]
	if !isASCIIAlphaByte(scheme[0]) {
		return false
	}
	for i := 1; i < len(scheme); i++ {
		c := scheme[i]
		if !isASCIIAlphaByte(c) && !(c >= '0' && c <= '9') && c != '+' && c != '-' && c != '.' {
			return false
		}
	}
	// PHP's parse_url returns null/false for "http:///"-like edge cases? Let's verify via url.Parse fallback.
	// Wait: for "javascript:void(0)", "mailto:a@example.com", "https://example.com", "foo:bar",
	// PHP parse_url returns the scheme as long as the scheme characters are valid and there is a ':'.
	// Exception in PHP parse_url: if there's a port-only like "example.com:8080/foo" (contains '.' in host before ':')
	// wait: "example.com" has valid scheme chars! PHP parse_url("example.com:8080/foo#") treats "example.com" as host and 8080 as port!
	after := probe[colon+1:]
	if len(after) > 0 && after[0] >= '0' && after[0] <= '9' {
		// Check if it looks like host:port (digits up to '/', '?', '#', or end) and scheme contains a dot or no '//'.
		j := 0
		for j < len(after) && after[j] >= '0' && after[j] <= '9' {
			j++
		}
		if j > 0 && (j == len(after) || after[j] == '/' || after[j] == '?' || after[j] == '#') {
			// PHP parse_url treats "localhost:8080/foo" or "example.com:80/a" as host:port, NOT scheme!
			return false
		}
	}
	return true
}

func phpParseURLPath(s string) string {
	if idx := strings.IndexAny(s, "?#"); idx >= 0 {
		s = s[:idx]
	}
	if u, err := url.Parse(s); err == nil {
		return u.Path
	}
	return s
}

func isASCIIAlphaByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// canonicalizePath implements Symfony's UriResolver::canonicalizePath (RFC 3986 §5.2.4).
func canonicalizePath(path string) string {
	if path == "" || path == "/" {
		return path
	}
	if strings.HasSuffix(path, "/.") || strings.HasSuffix(path, "/..") {
		path += "/"
	}

	var output []string
	for _, seg := range strings.Split(path, "/") {
		if seg == ".." {
			if len(output) > 1 {
				output = output[:len(output)-1]
			}
		} else if seg != "." {
			output = append(output, seg)
		}
	}
	return strings.Join(output, "/")
}

func cleanupURI(uri string) string {
	return cleanupQuery(cleanupAnchor(uri))
}

func cleanupQuery(uri string) string {
	if idx := strings.IndexByte(uri, '?'); idx >= 0 {
		return uri[:idx]
	}
	return uri
}

func cleanupAnchor(uri string) string {
	if idx := strings.IndexByte(uri, '#'); idx >= 0 {
		return uri[:idx]
	}
	return uri
}

func phpTrim(s string) string {
	return strings.Trim(s, " \t\n\r\x00\x0b")
}
