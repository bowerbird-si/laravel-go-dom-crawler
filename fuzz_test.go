package domcrawler_test

import (
	"testing"

	domcrawler "github.com/bowerbird-si/laravel-go-dom-crawler"
)

func FuzzParseHTML(f *testing.F) {
	seeds := []string{
		"",
		"<html><body><p>Hello</p></body></html>",
		"<html><head><base href='/sub/'></head><body><a href='page'>Link</a></body></html>",
		"<form action='/submit'><input name='a[b][]' value='1'><select name='s'><option>One</option></select></form>",
		"<template><input name='ignored'></template><turbo-stream><template><input name='kept'></template></turbo-stream>",
		"<div><span><p>unclosed",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	limits := domcrawler.DefaultLimits()
	limits.MaxDocumentBytes = 8192
	limits.MaxNestingDepth = 64
	limits.MaxNodes = 2000

	f.Fuzz(func(t *testing.T, input string) {
		c, err := domcrawler.NewFromHTML(input, domcrawler.WithURI("https://example.com/"), domcrawler.WithLimits(limits))
		if err != nil {
			return
		}
		_, _ = c.Filter("a, p, form")
		_, _ = c.Text()
		_, _ = c.HTML()
	})
}

func FuzzParseXML(f *testing.F) {
	seeds := []string{
		"",
		`<?xml version="1.0"?><root><item id="1">hello</item></root>`,
		`<?xml version="1.0"?><feed xmlns="http://example.com/ns" xmlns:a="http://example.com/a"><a:entry>ok</a:entry></feed>`,
		`<!DOCTYPE foo [<!ENTITY xxe SYSTEM "file:///etc/passwd">]><root>&xxe;</root>`,
		`<broken><tag></wrong>`,
	}
	for _, s := range seeds {
		f.Add(s)
	}
	limits := domcrawler.DefaultLimits()
	limits.MaxDocumentBytes = 8192
	limits.MaxNestingDepth = 64
	limits.MaxNodes = 2000

	f.Fuzz(func(t *testing.T, input string) {
		c, err := domcrawler.NewFromXML(input, domcrawler.WithLimits(limits))
		if err != nil {
			return
		}
		_, _ = c.FilterXPath("//*")
		_, _ = c.Text()
	})
}

func FuzzEvaluateXPath(f *testing.F) {
	seeds := []string{
		"//p",
		"count(//li)",
		"string(//a/@href)",
		"descendant-or-self::div[@class and contains(concat(' ', normalize-space(@class), ' '), ' card ')]",
		"//li[position() = last() - 1]",
		"substring('example', 2, 4)",
		"translate('ABC', 'AB', 'ab')",
		"invalid[[[xpath",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	limits := domcrawler.DefaultLimits()
	limits.MaxXPathBytes = 2048
	limits.MaxXPathDepth = 32
	limits.MaxXPathSteps = 10_000

	c, err := domcrawler.NewFromHTML(
		`<html><body><div class="card"><p>One</p><ul><li>A</li><li>B</li></ul><a href="https://example.com/x">Go</a></div></body></html>`,
		domcrawler.WithLimits(limits),
	)
	if err != nil {
		f.Fatal(err)
	}

	f.Fuzz(func(t *testing.T, expr string) {
		_, _ = c.Evaluate(expr)
		_, _ = c.FilterXPath(expr)
	})
}

func FuzzResolveURI(f *testing.F) {
	f.Add("/a/../b/./c?x=1#top", "https://example.com/dir/page")
	f.Add("//cdn.example.com/asset.js", "https://example.com/")
	f.Add("#section", "https://example.com/page?q=1#old")
	f.Add("?k=v", "https://example.com/page?old=1")
	f.Add("mailto:user@example.com", "")

	f.Fuzz(func(t *testing.T, uri, base string) {
		if len(uri) > 2048 || len(base) > 2048 {
			return
		}
		_, _ = domcrawler.ResolveURI(uri, base)
	})
}
