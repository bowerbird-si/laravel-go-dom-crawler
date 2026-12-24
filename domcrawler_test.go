package domcrawler

import "testing"

func TestVersion(t *testing.T) {
	if Version == "" {
		t.Fatal("Version is empty")
	}
}

// `getUri()` and `getBaseHref()` give null where the Go port gives false: a URI that is the empty
// string is one, and a base that is the empty string is none.
func TestURIAndBaseHrefTellWhetherThereIsOne(t *testing.T) {
	none, err := New()
	if err != nil {
		t.Fatal(err)
	}
	empty, err := New(WithURI(""))
	if err != nil {
		t.Fatal(err)
	}
	page, err := New(WithURI("https://example.com/a/page.html"), WithBaseHref(""))
	if err != nil {
		t.Fatal(err)
	}
	if uri, has := none.URI(); has || uri != "" {
		t.Errorf("URI() of a crawler without one = %q, %v", uri, has)
	}
	if base, has := none.BaseHref(); has || base != "" {
		t.Errorf("BaseHref() of a crawler without a URI = %q, %v", base, has)
	}
	if uri, has := empty.URI(); !has || uri != "" {
		t.Errorf("URI() of a crawler given the empty string = %q, %v; want \"\", true", uri, has)
	}
	if base, has := empty.BaseHref(); !has || base != "" {
		t.Errorf("BaseHref() without a base = %q, %v; want the URI, \"\", true", base, has)
	}
	if base, has := page.BaseHref(); !has || base != "https://example.com/a/page.html" {
		t.Errorf("BaseHref() with a base given as the empty string = %q, %v; want the page's URI", base, has)
	}
	if err := page.AddHTMLContent(`<html><head><base href="/b/"></head><body></body></html>`); err != nil {
		t.Fatal(err)
	}
	if base, has := page.BaseHref(); !has || base != "https://example.com/b/" {
		t.Errorf("BaseHref() below <base href> = %q, %v; want https://example.com/b/", base, has)
	}
}
