package domcrawler_test

import (
	"reflect"
	"testing"

	domcrawler "github.com/bowerbird-si/laravel-go-dom-crawler"
	"github.com/bowerbird-si/laravel-go-dom-crawler/cssselector"
)

func TestCookbookExtractArticles(t *testing.T) {
	rawHTML := `<html><head><base href="/blog/"></head><body>
		<article class="post"><h2><a href="first-post">  First   Post  </a></h2><ul class="tags"><li>Go</li><li>DOM</li></ul></article>
		<article class="post"><h2><a href="/news/second">Second</a></h2><ul class="tags"><li>XML</li></ul></article>
	</body></html>`

	crawler, err := domcrawler.NewFromHTML(rawHTML, domcrawler.WithURI("https://example.com/index.html"))
	if err != nil {
		t.Fatal(err)
	}
	cards, err := crawler.Filter("article.post")
	if err != nil {
		t.Fatal(err)
	}
	if cards.Count() != 2 {
		t.Fatalf("Count = %d, want 2", cards.Count())
	}

	type article struct {
		title string
		url   string
		tags  []string
	}
	var got []article
	for i := range cards.Count() {
		card := cards.Eq(i)
		linkCrawler, err := card.Filter("h2 > a")
		if err != nil {
			t.Fatal(err)
		}
		title, err := linkCrawler.Text()
		if err != nil {
			t.Fatal(err)
		}
		link, err := linkCrawler.Link()
		if err != nil {
			t.Fatal(err)
		}
		absURL, err := link.URI()
		if err != nil {
			t.Fatal(err)
		}
		tagNodes, err := card.Filter("ul.tags > li")
		if err != nil {
			t.Fatal(err)
		}
		var tags []string
		for _, v := range tagNodes.Each(func(n *domcrawler.Crawler, _ int) any {
			txt, _ := n.Text()
			return txt
		}) {
			tags = append(tags, v.(string))
		}
		got = append(got, article{title: title, url: absURL, tags: tags})
	}

	want := []article{
		{title: "First Post", url: "https://example.com/blog/first-post", tags: []string{"Go", "DOM"}},
		{title: "Second", url: "https://example.com/news/second", tags: []string{"XML"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestCookbookParseAtomFeed(t *testing.T) {
	feedXML := `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom" xmlns:media="http://example.com/ns/media">
  <entry>
    <title>Release Notes</title>
    <media:thumbnail url="https://example.com/img/release.png"/>
  </entry>
</feed>`

	crawler, err := domcrawler.NewFromXML(feedXML)
	if err != nil {
		t.Fatal(err)
	}
	crawler.SetDefaultNamespacePrefix("atom")
	crawler.RegisterNamespace("media", "http://example.com/ns/media")

	entries, err := crawler.FilterXPath("//atom:entry")
	if err != nil {
		t.Fatal(err)
	}
	if entries.Count() != 1 {
		t.Fatalf("entries = %d, want 1", entries.Count())
	}
	titleNode, err := entries.Eq(0).FilterXPath(".//atom:title")
	if err != nil {
		t.Fatal(err)
	}
	thumbNode, err := entries.Eq(0).FilterXPath(".//media:thumbnail")
	if err != nil {
		t.Fatal(err)
	}
	if titleNode.TextOr("") != "Release Notes" {
		t.Errorf("title = %q", titleNode.TextOr(""))
	}
	if thumbNode.AttrOr("url", "") != "https://example.com/img/release.png" {
		t.Errorf("thumb = %q", thumbNode.AttrOr("url", ""))
	}
}

func TestCookbookRegistrationForm(t *testing.T) {
	pageHTML := `<html><body>
		<form action="/register" method="post">
			<input type="text" name="user[name]" value="">
			<input type="text" name="user[handle]" value="">
			<select name="user[country]">
				<option value="be">Belgium</option>
				<option value="nl">  The Netherlands </option>
			</select>
			<input type="checkbox" name="accept_terms" value="yes">
			<button type="submit">Register</button>
		</form>
	</body></html>`

	crawler, err := domcrawler.NewFromHTML(pageHTML, domcrawler.WithURI("https://example.com/signup"))
	if err != nil {
		t.Fatal(err)
	}
	button, err := crawler.SelectButton("Register")
	if err != nil {
		t.Fatal(err)
	}
	form, err := button.Form(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = form.Cleanup() }()

	// A Go map gives no order; [domcrawler.InputValues] sets the fields in the order of their names.
	if err := form.SetValues(domcrawler.InputValues(map[string]any{
		"user[name]":   "Jane Van Placeholder",
		"user[handle]": "jane_placeholder",
	})); err != nil {
		t.Fatal(err)
	}
	country, err := form.Choice("user[country]")
	if err != nil {
		t.Fatal(err)
	}
	// `selectByText()` matches the text of the option as PHP's `trim()` leaves it.
	if err := country.SelectByText("The Netherlands"); err != nil {
		t.Fatal(err)
	}
	terms, err := form.Choice("accept_terms")
	if err != nil {
		t.Fatal(err)
	}
	if err := terms.Tick(); err != nil {
		t.Fatal(err)
	}

	targetURI, err := form.URI()
	if err != nil {
		t.Fatal(err)
	}
	if targetURI != "https://example.com/register" {
		t.Errorf("URI = %q", targetURI)
	}
	phpVals := form.PHPValues()
	user, ok := phpVals["user"].(map[string]any)
	if !ok || user["name"] != "Jane Van Placeholder" || user["handle"] != "jane_placeholder" || user["country"] != "nl" || phpVals["accept_terms"] != "yes" {
		t.Errorf("unexpected PHPValues: %#v", phpVals)
	}
}

func TestCookbookUntrustedSelector(t *testing.T) {
	limits := cssselector.DefaultLimits()
	limits.MaxSelectorBytes = 1024
	limits.MaxParts = 64
	limits.MaxNestingDepth = 4
	limits.MaxCachedItems = 256

	conv, err := cssselector.NewConverter(
		cssselector.WithHTML(true),
		cssselector.WithLimits(limits),
	)
	if err != nil {
		t.Fatal(err)
	}
	xp, err := conv.ToXPath("article.post:has(> h2) > a[href^='https://example.com']")
	if err != nil {
		t.Fatal(err)
	}
	if xp == "" {
		t.Fatal("empty XPath")
	}
}
