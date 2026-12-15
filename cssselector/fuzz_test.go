package cssselector_test

import (
	"testing"

	"github.com/bowerbird-si/laravel-go-dom-crawler/cssselector"
)

func FuzzToXPath(f *testing.F) {
	seeds := []string{
		"",
		"*",
		"div.card > p#intro + span ~ a[href^='https://example.com']",
		"li:nth-child(2n+1):not(.active)",
		"section:is(article, main) :where(h1, h2)",
		"div:has(> p + span, ~ a)",
		":scope > div[data-x='1']",
		"ns|el[ns|attr*='val']",
		"e:first-of-type:nth-last-child(3)",
		"/* comment */ a[href]",
		`#id\3a escaped.cls\20 name`,
		"a:not(:not(b))",
		"div:has(div:has(div:has(p)))",
		"e[attr='unclosed",
	}
	for _, s := range seeds {
		f.Add(s, true)
		f.Add(s, false)
	}

	limits := cssselector.DefaultLimits()
	limits.MaxCachedItems = -1
	htmlConv, err := cssselector.NewConverter(cssselector.WithHTML(true), cssselector.WithLimits(limits))
	if err != nil {
		f.Fatal(err)
	}
	xmlConv, err := cssselector.NewConverter(cssselector.WithHTML(false), cssselector.WithLimits(limits))
	if err != nil {
		f.Fatal(err)
	}

	f.Fuzz(func(t *testing.T, input string, htmlMode bool) {
		if len(input) > 4096 {
			return
		}
		if htmlMode {
			_, _ = htmlConv.ToXPath(input)
		} else {
			_, _ = xmlConv.ToXPath(input)
		}
	})
}
