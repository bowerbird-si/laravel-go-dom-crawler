package domcrawler_test

import (
	"fmt"

	domcrawler "github.com/bowerbird-si/laravel-go-dom-crawler"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	html := `<html><body><main><h1>Docs</h1><a href="/guides/start">Start here</a></main></body></html>`
	crawler, err := domcrawler.NewFromHTML(html, domcrawler.WithURI("https://example.com/"))
	if err != nil {
		panic(err)
	}

	heading, err := crawler.Filter("main > h1")
	if err != nil {
		panic(err)
	}
	title, err := heading.Text()
	if err != nil {
		panic(err)
	}

	links, err := crawler.SelectLink("Start here")
	if err != nil {
		panic(err)
	}
	link, err := links.Link()
	if err != nil {
		panic(err)
	}
	uri, err := link.URI()
	if err != nil {
		panic(err)
	}

	fmt.Println(title, uri)
	// Output: Docs https://example.com/guides/start
}
