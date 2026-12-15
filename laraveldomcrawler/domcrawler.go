package laraveldomcrawler

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"

	laravel "go.laravel.com"
	"go.laravel.com/httpclient"
	"go.laravel.com/web"

	domcrawler "github.com/bowerbird-si/laravel-go-dom-crawler"
	"github.com/bowerbird-si/laravel-go-dom-crawler/cssselector"
)

// Package installs the DOM Crawler adapter in a Laravel for Go application.
// Its zero value installs [DefaultConfig]. See [ExampleNew].
type Package struct {
	configure []func(*Config)
}

var _ laravel.Package = (*Package)(nil)

// New creates a Laravel package for DOM Crawler. Callbacks amend
// [DefaultConfig] in order when the application boots. See [ExampleNew].
func New(configure ...func(*Config)) *Package {
	return &Package{configure: slices.Clone(configure)}
}

type serviceKey struct{}

// Register validates and installs the DOM Crawler service and middleware.
func (p *Package) Register(app *laravel.Registrar) error {
	if p == nil {
		return fmt.Errorf("laraveldomcrawler: %w: nil package", domcrawler.ErrInvalidArgument)
	}
	cfg := DefaultConfig()
	for _, change := range p.configure {
		if change != nil {
			change(&cfg)
		}
	}
	if err := cfg.Validate(); err != nil {
		return err
	}

	svc := Service{config: cfg}
	app.Services(svc)
	app.Middleware(func(m *laravel.Middleware) {
		m.Global.Prepend(web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
			return next(r.WithContext(context.WithValue(r.Context(), serviceKey{}, svc)))
		}))
	})
	return nil
}

// Service parses and crawls HTML and XML documents using the application's
// configured [Config]. Obtain one with [From].
type Service struct {
	config Config
}

// From returns a [Service] for r's application, or a service with
// [DefaultConfig] if the package was not registered or r is nil.
func From(r *web.Request) *Service {
	if r != nil && r.Request != nil {
		if svc, ok := r.Context().Value(serviceKey{}).(Service); ok {
			return &svc
		}
	}
	return &Service{config: DefaultConfig()}
}

// ConfigFrom returns a copy of the DOM Crawler settings used by [From].
func ConfigFrom(r *web.Request) Config {
	return From(r).config
}

// ParseHTML parses HTML5 content using the service's default configuration and opts.
func (s *Service) ParseHTML(htmlContent string, opts ...domcrawler.Option) (*domcrawler.Crawler, error) {
	return domcrawler.NewFromHTML(htmlContent, s.config.crawlerOptions(opts)...)
}

// ParseXML parses XML content safely using the service's default configuration and opts.
func (s *Service) ParseXML(xmlContent string, opts ...domcrawler.Option) (*domcrawler.Crawler, error) {
	return domcrawler.NewFromXML(xmlContent, s.config.crawlerOptions(opts)...)
}

// ParseContent parses HTML or XML content based on contentType using the
// service's default configuration and opts.
func (s *Service) ParseContent(content, contentType string, opts ...domcrawler.Option) (*domcrawler.Crawler, error) {
	return domcrawler.NewFromContent(content, contentType, s.config.crawlerOptions(opts)...)
}

// Converter returns a [cssselector.Converter] configured with the service's
// selector limits.
func (s *Service) Converter(htmlMode bool) (*cssselector.Converter, error) {
	return cssselector.NewConverter(
		cssselector.WithHTML(htmlMode),
		cssselector.WithLimits(s.config.Limits.SelectorLimits),
	)
}

// CrawlClientResponse parses a Laravel [httpclient.Response] into a
// [*domcrawler.Crawler], propagating its final URL and Content-Type header.
func (s *Service) CrawlClientResponse(resp *httpclient.Response, opts ...domcrawler.Option) (*domcrawler.Crawler, error) {
	if resp == nil {
		return nil, fmt.Errorf("laraveldomcrawler: %w: nil httpclient response", domcrawler.ErrInvalidArgument)
	}
	allOpts := s.config.crawlerOptions(nil)
	if resp.URL != nil {
		allOpts = append(allOpts, domcrawler.WithURI(resp.URL.String()))
	}
	allOpts = append(allOpts, opts...)
	contentType := ""
	if resp.Header != nil {
		contentType = resp.Header.Get("Content-Type")
	}
	return domcrawler.NewFromContent(string(resp.Body), contentType, allOpts...)
}

// CrawlHTTPResponse reads up to MaxDocumentBytes from a standard [*http.Response]
// and parses it into a [*domcrawler.Crawler]. It rejects bodies larger than
// the configured document size limit without buffering unbounded memory.
func (s *Service) CrawlHTTPResponse(resp *http.Response, opts ...domcrawler.Option) (*domcrawler.Crawler, error) {
	if resp == nil || resp.Body == nil {
		return nil, fmt.Errorf("laraveldomcrawler: %w: nil HTTP response or body", domcrawler.ErrInvalidArgument)
	}
	maxBytes := s.config.Limits.MaxDocumentBytes
	if maxBytes <= 0 {
		maxBytes = domcrawler.DefaultLimits().MaxDocumentBytes
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, int64(maxBytes)+1))
	if err != nil {
		return nil, fmt.Errorf("laraveldomcrawler: read response body: %w", err)
	}
	if len(body) > maxBytes {
		return nil, fmt.Errorf("laraveldomcrawler: %w: response body exceeds %d bytes", domcrawler.ErrLimitExceeded, maxBytes)
	}
	allOpts := s.config.crawlerOptions(nil)
	if resp.Request != nil && resp.Request.URL != nil {
		allOpts = append(allOpts, domcrawler.WithURI(resp.Request.URL.String()))
	}
	allOpts = append(allOpts, opts...)
	return domcrawler.NewFromContent(string(body), resp.Header.Get("Content-Type"), allOpts...)
}
