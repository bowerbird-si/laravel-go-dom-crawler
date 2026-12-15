package laraveldomcrawler_test

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/httpclient"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	domcrawler "github.com/bowerbird-si/laravel-go-dom-crawler"
	"github.com/bowerbird-si/laravel-go-dom-crawler/laraveldomcrawler"
)

func TestPackageRegistrationAndServiceMiddleware(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{
			laraveldomcrawler.New(func(cfg *laraveldomcrawler.Config) {
				cfg.DefaultURI = "https://example.com/app/"
				cfg.Limits.MaxDocumentBytes = 1024
			}),
		},
		Routes: laravel.Routes{
			Bare: func(r *routing.Router, _ *config.Config) {
				r.Get("/page", func(req *web.Request) *web.Response {
					svc := laraveldomcrawler.From(req)
					c, err := svc.ParseHTML(`<html><body><h1>Catalog</h1><ul><li class="item">Alpha</li><li class="item">Beta Item</li></ul><a href="docs">Guide</a></body></html>`)
					if err != nil {
						return web.Fail(err)
					}
					link, err := c.SelectLink("Guide")
					if err != nil {
						return web.Fail(err)
					}
					resolved, err := link.Link()
					if err != nil {
						return web.Fail(err)
					}
					u, err := resolved.URI()
					if err != nil {
						return web.Fail(err)
					}
					return web.HTML(`<html><body><h1>Catalog</h1><ul><li class="item">Alpha</li><li class="item">Beta Item</li></ul><a href="` + u + `">Guide</a></body></html>`)
				})
				r.Get("/too-big", func(req *web.Request) *web.Response {
					svc := laraveldomcrawler.From(req)
					_, err := svc.ParseHTML(strings.Repeat("x", 2048))
					if errors.Is(err, domcrawler.ErrLimitExceeded) {
						return web.Text("limit-enforced")
					}
					return web.Text("unexpected")
				})
			},
		},
	})

	res := client.Get("/page").AssertOK()

	laraveldomcrawler.FromTestResponse(t, res).
		AssertSelectorExists("h1").
		AssertSelectorNotExists("h2").
		AssertSelectorCount(2, "li.item").
		AssertSelectorTextSame("h1", "Catalog").
		AssertSelectorTextContains("h1", "Cat").
		AssertAnySelectorTextSame("li.item", "Alpha").
		AssertAnySelectorTextContains("li.item", "Beta").
		AssertSelectorAttributeValueSame("a", "href", "https://example.com/app/docs")

	client.Get("/too-big").AssertOK().AssertSee("limit-enforced")
}

func TestCrawlClientAndHTTPResponses(t *testing.T) {
	svc := laraveldomcrawler.From(nil)

	u, _ := url.Parse("https://example.com/posts/1")
	clientResp := &httpclient.Response{
		Status: http.StatusOK,
		Header: http.Header{"Content-Type": []string{"text/html; charset=utf-8"}},
		Body:   []byte(`<html><body><a href="../about">About</a></body></html>`),
		URL:    u,
	}
	c, err := svc.CrawlClientResponse(clientResp)
	if err != nil {
		t.Fatalf("CrawlClientResponse: %v", err)
	}
	link, err := c.SelectLink("About")
	if err != nil {
		t.Fatal(err)
	}
	l, err := link.Link()
	if err != nil {
		t.Fatal(err)
	}
	gotURI, err := l.URI()
	if err != nil || gotURI != "https://example.com/about" {
		t.Fatalf("got (%q, %v), want https://example.com/about", gotURI, err)
	}

	req, _ := http.NewRequest(http.MethodGet, "https://example.com/feed.xml", nil)
	httpResp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/xml"}},
		Body:       io.NopCloser(strings.NewReader(`<?xml version="1.0"?><feed><title>Updates</title></feed>`)),
		Request:    req,
	}
	xmlC, err := svc.CrawlHTTPResponse(httpResp)
	if err != nil {
		t.Fatalf("CrawlHTTPResponse: %v", err)
	}
	title, err := xmlC.Filter("title")
	if err != nil {
		t.Fatal(err)
	}
	if txt, err := title.Text(); err != nil || txt != "Updates" {
		t.Fatalf("title = (%q, %v), want Updates", txt, err)
	}
}

func TestConfigValidation(t *testing.T) {
	cfg := laraveldomcrawler.DefaultConfig()
	cfg.Limits.MaxDocumentBytes = -1
	if err := cfg.Validate(); !errors.Is(err, domcrawler.ErrInvalidArgument) {
		t.Errorf("Validate() = %v, want ErrInvalidArgument", err)
	}
}
