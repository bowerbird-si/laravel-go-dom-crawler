package laraveldomcrawler_test

import (
	laravel "go.laravel.com"
	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-dom-crawler/laraveldomcrawler"
)

func ExampleNew() {
	options := laravel.Options{
		Packages: []laravel.Package{
			laraveldomcrawler.New(func(cfg *laraveldomcrawler.Config) {
				cfg.DefaultURI = "https://example.com/"
				cfg.Limits.MaxDocumentBytes = 4 << 20
			}),
		},
	}
	_ = options // Pass to laravel.Run or laravel.New.
}

func ExampleFrom() {
	handler := func(r *web.Request) *web.Response {
		crawler, err := laraveldomcrawler.From(r).ParseHTML(`<html><body><h1>Hello</h1></body></html>`)
		if err != nil {
			return web.Fail(err)
		}
		heading, err := crawler.Filter("h1")
		if err != nil {
			return web.Fail(err)
		}
		title, err := heading.Text()
		if err != nil {
			return web.Fail(err)
		}
		return web.Text(title)
	}
	_ = handler // Register on a Laravel router.
}
