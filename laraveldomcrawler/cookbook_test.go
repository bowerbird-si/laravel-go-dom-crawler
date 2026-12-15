package laraveldomcrawler_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-dom-crawler/laraveldomcrawler"
)

func TestCookbookAssertRenderedHTML(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{
			laraveldomcrawler.New(func(cfg *laraveldomcrawler.Config) {
				cfg.DefaultURI = "https://example.com/"
			}),
		},
		Routes: laravel.Routes{
			Bare: func(r *routing.Router, _ *config.Config) {
				r.Get("/docs", func(_ *web.Request) *web.Response {
					return web.HTML(`<html><body><h1>Guide</h1><ul><li>Install</li><li>Configure</li></ul><a href="/cookbook">Cookbook</a></body></html>`)
				})
			},
		},
	})

	res := client.Get("/docs").AssertOK()
	laraveldomcrawler.FromTestResponse(t, res).
		AssertSelectorExists("h1").
		AssertSelectorTextSame("h1", "Guide").
		AssertSelectorCount(2, "ul > li").
		AssertAnySelectorTextSame("ul > li", "Configure").
		AssertSelectorAttributeValueSame("a", "href", "/cookbook")
}
