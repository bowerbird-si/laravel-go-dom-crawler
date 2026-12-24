package cssselector_test

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/bowerbird-si/laravel-go-dom-crawler/cssselector"
)

func TestXPathLiteral(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{`foo`, `'foo'`},
		{`foo's bar`, `"foo's bar"`},
		{`foo's "middle" bar`, `concat('foo', "'", 's "middle" bar')`},
		{`foo's 'middle' "bar"`, `concat('foo', "'", 's ', "'", 'middle', "'", ' "bar"')`},
	}
	for _, tc := range cases {
		if got := cssselector.XPathLiteral(tc.in); got != tc.want {
			t.Errorf("XPathLiteral(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestConverterToXPathWithPrefix(t *testing.T) {
	conv := cssselector.NewHTMLConverter()
	cases := []struct {
		css  string
		want string
	}{
		{"", "descendant-or-self::*"},
		{"h1", "descendant-or-self::h1"},
		{"h1#foo", "descendant-or-self::h1[@id = 'foo']"},
		{"h1.foo", "descendant-or-self::h1[@class and contains(concat(' ', normalize-space(@class), ' '), ' foo ')]"},
		{"foo|h1", "descendant-or-self::foo:h1"},
		{"H1", "descendant-or-self::h1"},
	}
	for _, tc := range cases {
		got, err := conv.ToXPath(tc.css)
		if err != nil {
			t.Fatalf("ToXPath(%q) unexpected error: %v", tc.css, err)
		}
		if got != tc.want {
			t.Errorf("ToXPath(%q) = %q, want %q", tc.css, got, tc.want)
		}
	}

	xmlConv := cssselector.NewXMLConverter()
	if got, err := xmlConv.ToXPath("H1"); err != nil || got != "descendant-or-self::H1" {
		t.Errorf("XML ToXPath(H1) = (%q, %v), want (descendant-or-self::H1, nil)", got, err)
	}
	if got, err := xmlConv.ToXPath("p:lang(en)"); err != nil || got != "descendant-or-self::p[lang('en')]" {
		t.Errorf("XML ToXPath(p:lang(en)) = (%q, %v)", got, err)
	}
	if got, err := conv.ToXPath("p:lang(EN)"); err != nil || got != "descendant-or-self::p[ancestor-or-self::*[@lang][1][starts-with(concat(translate(@lang, 'ABCDEFGHIJKLMNOPQRSTUVWXYZ', 'abcdefghijklmnopqrstuvwxyz'), '-'), 'en-')]]" {
		t.Errorf("HTML ToXPath(p:lang(EN)) = (%q, %v)", got, err)
	}
}

func TestTranslatorParityCases(t *testing.T) {
	conv := cssselector.NewHTMLConverter()
	cases := []struct {
		css  string
		want string
	}{
		{"*", "*"},
		{"e", "e"},
		{"*|e", "e"},
		{"e|f", "e:f"},
		{"e|f:first-child", "*/*[(self::e:f) and (position() = 1)]"},
		{"e|*:nth-child(2)", "*/*[(self::e:*) and (position() = 2)]"},
		{"e + f|g", "e/following-sibling::*[1]/self::f:g"},
		{"e[foo]", "e[@foo]"},
		{"e[foo|bar]", "e[@foo:bar]"},
		{`e[foo="bar"]`, "e[@foo = 'bar']"},
		{`e[foo~="bar"]`, "e[@foo and contains(concat(' ', normalize-space(@foo), ' '), ' bar ')]"},
		{`e[foo^="bar"]`, "e[@foo and starts-with(@foo, 'bar')]"},
		{`e[foo$="bar"]`, "e[@foo and substring(@foo, string-length(@foo) - string-length('bar') + 1) = 'bar']"},
		{`e[foo*="bar"]`, "e[@foo and contains(@foo, 'bar')]"},
		{`e[foo!="bar"]`, "e[not(@foo) or @foo != 'bar']"},
		{`e[foo!="bar"][foo!="baz"]`, "e[(not(@foo) or @foo != 'bar') and (not(@foo) or @foo != 'baz')]"},
		{`e[foo~="0"]`, "e[@foo and contains(concat(' ', normalize-space(@foo), ' '), ' 0 ')]"},
		{`e[foo~="bar baz"]`, "e[0]"},
		{"e[foo~=\"bar\\9 baz\"]", "e[0]"},
		{`e[foo^="0"]`, "e[@foo and starts-with(@foo, '0')]"},
		{`e[foo$="0"]`, "e[@foo and substring(@foo, string-length(@foo) - string-length('0') + 1) = '0']"},
		{`e[foo*="0"]`, "e[@foo and contains(@foo, '0')]"},
		{`e[foo!="0"]`, "e[not(@foo) or @foo != '0']"},
		{"e[a][b][c][d]", "e[(((@a) and (@b)) and (@c)) and (@d)]"},
		{"e[a]:not([b]):not([c])", "e[((@a) and (not(@b))) and (not(@c))]"},
		{"e[a][b] > f[c][d] ~ g[e]", "e[(@a) and (@b)]/f[(@c) and (@d)]/following-sibling::g[@e]"},
		{`e[hreflang|="en"]`, "e[@hreflang and (@hreflang = 'en' or starts-with(@hreflang, 'en-'))]"},
		{"e:nth-child(1)", "*/*[(name() = 'e') and (position() = 1)]"},
		{"e:nth-last-child(1)", "*/*[(name() = 'e') and (position() = last() - 0)]"},
		{"e:nth-last-child(2n+2)", "*/*[(name() = 'e') and (last() - position() - 1 >= 0 and (last() - position() - 1) mod 2 = 0)]"},
		{"e:nth-of-type(1)", "*/e[position() = 1]"},
		{"e:nth-last-of-type(1)", "*/e[position() = last() - 0]"},
		{"div e:nth-last-of-type(1) .aclass", "div/descendant-or-self::*/e[position() = last() - 0]/descendant-or-self::*/*[@class and contains(concat(' ', normalize-space(@class), ' '), ' aclass ')]"},
		{"e:first-child", "*/*[(name() = 'e') and (position() = 1)]"},
		{"e:last-child", "*/*[(name() = 'e') and (position() = last())]"},
		{"e:first-child:last-child", "*/*[((name() = 'e') and (position() = 1)) and (position() = last())]"},
		{"f > e:first-of-type:nth-last-of-type(1)", "f/e[(position() = 1) and (position() = last() - 0)]"},
		{"e:first-of-type:nth-child(2)", "*/*[((not(preceding-sibling::e[1])) and (name() = 'e')) and (position() = 2)]"},
		{"e[a]:first-of-type:first-child", "*/*[(((@a) and (not(preceding-sibling::e[1]))) and (name() = 'e')) and (position() = 1)]"},
		{"e:first-of-type", "*/e[position() = 1]"},
		{"e:last-of-type", "*/e[position() = last()]"},
		{"e:only-child", "*/*[(name() = 'e') and (last() = 1)]"},
		{"e:only-of-type", "e[count(preceding-sibling::e)=0 and count(following-sibling::e)=0]"},
		{"e:empty", "e[not(*) and not(string-length())]"},
		{"e:EmPTY", "e[not(*) and not(string-length())]"},
		{"e:root", "e[not(parent::*)]"},
		{"e:hover", "e[0]"},
		{"e:hover.foo", "e[(0) and (@class and contains(concat(' ', normalize-space(@class), ' '), ' foo '))]"},
		{"e:not(:hover)", "e[not(0)]"},
		{`e:contains("foo")`, "e[contains(string(.), 'foo')]"},
		{"e:ConTains(foo)", "e[contains(string(.), 'foo')]"},
		{"e.warning", "e[@class and contains(concat(' ', normalize-space(@class), ' '), ' warning ')]"},
		{"e#myid", "e[@id = 'myid']"},
		{"e:not(:nth-child(odd))", "e[not((count(preceding-sibling::*) + 1) - 1 >= 0 and ((count(preceding-sibling::*) + 1) - 1) mod 2 = 0)]"},
		{"e:not(e:last-of-type)", "e[not((not(following-sibling::e[1])) and (name() = 'e'))]"},
		{"e:not(:only-child)", "e[not(not(preceding-sibling::*[1]) and not(following-sibling::*[1]))]"},
		{"e:not(:nth-last-child(2n+1))", "e[not(count(following-sibling::*) >= 0 and (count(following-sibling::*)) mod 2 = 0)]"},
		{`e:not([foo="position()"]:first-child)`, "e[not((@foo = 'position()') and (not(preceding-sibling::*[1])))]"},
		{"e:not(:nth-of-type(2))", "e[not((count(preceding-sibling::e) + 1) = 2)]"},
		{"e:first-child:not(:nth-of-type(2))", "*/*[((name() = 'e') and (position() = 1)) and (not((count(preceding-sibling::e) + 1) = 2))]"},
		{"e:not(:first-of-type)", "e[not(not(preceding-sibling::e[1]))]"},
		{"e:not(:only-of-type)", "e[not(count(preceding-sibling::e)=0 and count(following-sibling::e)=0)]"},
		{"e:nOT(*)", "e[0]"},
		{"e f", "e/descendant-or-self::*/f"},
		{"e > f", "e/f"},
		{"e + f", "e/following-sibling::*[1]/self::f"},
		{"e + f.c", "e/following-sibling::*[1]/self::f[@class and contains(concat(' ', normalize-space(@class), ' '), ' c ')]"},
		{"e + *", "e/following-sibling::*[1]/self::*"},
		{"e + f + g", "e/following-sibling::*[1]/self::f/following-sibling::*[1]/self::g"},
		{"e|f + e|g", "e:f/following-sibling::*[1]/self::e:g"},
		{"e + f:last-child", "e/following-sibling::*[1]/self::*[(name() = 'f') and (not(following-sibling::*[1]))]"},
		{"e + f:nth-child(3)", "e/following-sibling::*[1]/self::*[(name() = 'f') and ((count(preceding-sibling::*) + 1) = 3)]"},
		{"e ~ f", "e/following-sibling::f"},
		{"e ~ f:first-child", "e/following-sibling::*[(name() = 'f') and (not(preceding-sibling::*[1]))]"},
		{"e ~ f:first-of-type", "e/following-sibling::f[not(preceding-sibling::f[1])]"},
		{"div#container p", "div[@id = 'container']/descendant-or-self::*/p"},
		{`:scope > div[dataimg="<testmessage>"]`, "*[1]/div[@dataimg = '<testmessage>']"},
		{":scope", "*[1]"},
		{"e:is(f > e)", "e[(name() = 'e') and (parent::*[name() = 'f'])]"},
		{"e:where(f e, f + e, f ~ *, * + e)", "e[((name() = 'e') and (ancestor::*[name() = 'f'])) or ((name() = 'e') and (preceding-sibling::*[1]/self::*[name() = 'f'])) or (preceding-sibling::*[name() = 'f'][1]) or ((name() = 'e') and (preceding-sibling::*[1]))]"},
		{"e:is(:first-child)", "e[not(preceding-sibling::*[1])]"},
		{"e:is(f:last-child > :nth-child(2n))", "e[((count(preceding-sibling::*) + 1) >= 0 and ((count(preceding-sibling::*) + 1)) mod 2 = 0) and (parent::*[(name() = 'f') and (not(following-sibling::*[1]))])]"},
		{"e:is(*, .foo)", "e"},
		{"e:is(section, article) h1", "e[(name() = 'section') or (name() = 'article')]/descendant-or-self::*/h1"},
		{"e:where(section, article) h1", "e[(name() = 'section') or (name() = 'article')]/descendant-or-self::*/h1"},
		{"[hidden]:where(:is(span))", "*[(@hidden) and (name() = 'span')]"},
		{"[hidden]:where(:not(span))", "*[(@hidden) and (not(name() = 'span'))]"},
		{"[hidden]:is(span, div)", "*[(@hidden) and ((name() = 'span') or (name() = 'div'))]"},
		{"[hidden]:where(:not([hidden=until-found]))", "*[(@hidden) and (not(@hidden = 'until-found'))]"},
		{"div:has(> .foo)", "div[./*[@class and contains(concat(' ', normalize-space(@class), ' '), ' foo ')][1]]"},
		{"div:has(~ .foo)", "div[following-sibling::*[@class and contains(concat(' ', normalize-space(@class), ' '), ' foo ')][1]]"},
		{"div:has(+ .foo)", "div[following-sibling::*[1]/self::*[@class and contains(concat(' ', normalize-space(@class), ' '), ' foo ')][1]]"},
		{"div:has(+ p)", "div[following-sibling::*[1]/self::p[1]]"},
		{"div:has(+ p ~ .foo)", "div[following-sibling::*[1]/self::p/following-sibling::*[@class and contains(concat(' ', normalize-space(@class), ' '), ' foo ')][1]]"},
		{"div:has(+ p:last-child)", "div[following-sibling::*[1]/self::*[(name() = 'p') and (not(following-sibling::*[1]))][1]]"},
		{"div:has(~ p:nth-child(2))", "div[following-sibling::*[(name() = 'p') and ((count(preceding-sibling::*) + 1) = 2)][1]]"},
		{"div:has(.foo)", "div[descendant-or-self::*/*[@class and contains(concat(' ', normalize-space(@class), ' '), ' foo ')][1]]"},
		{"div:has(#bar)", "div[descendant-or-self::*/*[@id = 'bar'][1]]"},
		{"div:has([data-x])", "div[descendant-or-self::*/*[@data-x][1]]"},
		{"div:has(.foo .bar)", "div[descendant-or-self::*/*[@class and contains(concat(' ', normalize-space(@class), ' '), ' foo ')]/descendant-or-self::*/*[@class and contains(concat(' ', normalize-space(@class), ' '), ' bar ')][1]]"},
		{"div:has(:not(.foo))", "div[descendant-or-self::*/*[not(@class and contains(concat(' ', normalize-space(@class), ' '), ' foo '))][1]]"},
		{"div:has(> .foo > .bar)", "div[./*[@class and contains(concat(' ', normalize-space(@class), ' '), ' foo ')]/*[@class and contains(concat(' ', normalize-space(@class), ' '), ' bar ')][1]]"},
		{"div:has(.foo, .bar)", "div[(descendant-or-self::*/*[@class and contains(concat(' ', normalize-space(@class), ' '), ' foo ')][1]) or (descendant-or-self::*/*[@class and contains(concat(' ', normalize-space(@class), ' '), ' bar ')][1])]"},
		{"div:has(> .foo, + .bar)", "div[(./*[@class and contains(concat(' ', normalize-space(@class), ' '), ' foo ')][1]) or (following-sibling::*[1]/self::*[@class and contains(concat(' ', normalize-space(@class), ' '), ' bar ')][1])]"},
		{"div:has(:scope > a)", "div[self::*/a[1]]"},
		{"div:has(p:first-child)", "div[descendant-or-self::*/*[(name() = 'p') and (position() = 1)][1]]"},
		{"div:has(b):first-child", "*/*[((descendant-or-self::*/b[1]) and (name() = 'div')) and (position() = 1)]"},
		{"div:has(span:has(b):first-child)", "div[descendant-or-self::*/*[((descendant-or-self::*/b[1]) and (name() = 'span')) and (position() = 1)][1]]"},
		{"h1, h2, h3", "h1 | h2 | h3"},
		{"h1:nth-child(3n+1)", "*/*[(name() = 'h1') and (position() - 1 >= 0 and (position() - 1) mod 3 = 0)]"},
		{`h1[class*="foo bar"]`, "h1[@class and contains(@class, 'foo bar')]"},
		{`h1[foo|class*="foo bar"]`, "h1[@foo:class and contains(@foo:class, 'foo bar')]"},
		{"h1 .foo", "h1/descendant-or-self::*/*[@class and contains(concat(' ', normalize-space(@class), ' '), ' foo ')]"},
		{"h1 #foo", "h1/descendant-or-self::*/*[@id = 'foo']"},
		{"h1 [class*=foo]", "h1/descendant-or-self::*/*[@class and contains(@class, 'foo')]"},
		{"div>.foo", "div/*[@class and contains(concat(' ', normalize-space(@class), ' '), ' foo ')]"},
		// A series that leaves its second number out has a 0 there, and a 0 that stands alone
		// makes a position, not an endless range.
		{":nth-child(2n0)", "*/*[position() >= 0 and (position()) mod 2 = 0]"},
		{"input:nth-child(n+0):nth-child(odd/*c*/)", "*/*[((name() = 'input') and (position() >= 0)) and (position() - 1 >= 0 and (position() - 1) mod 2 = 0)]"},
		{"div/* c */ form:nth-child(0)", "div/descendant-or-self::*/*[(name() = 'form') and (position() = 0)]"},
		{`Form[ a ]:nth-child(0n+5)/* c */ /* d */ a\ b.y`, "*/*[((@a) and (name() = 'form')) and (position() = 5)]/descendant-or-self::*/*[(name() = 'a b') and (@class and contains(concat(' ', normalize-space(@class), ' '), ' y '))]"},
		// Only a `:scope` on nothing else has to stand at the start.
		{"*|SPAN:scope>table#x:first-child", "span[1]/*[((@id = 'x') and (name() = 'table')) and (position() = 1)]"},
	}

	for _, tc := range cases {
		got, err := conv.ToXPathWithPrefix(tc.css, "")
		if err != nil {
			t.Errorf("ToXPathWithPrefix(%q) error: %v", tc.css, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ToXPathWithPrefix(%q)\n got: %s\nwant: %s", tc.css, got, tc.want)
		}
	}
}

func TestConverterErrorsAndLimits(t *testing.T) {
	conv := cssselector.NewHTMLConverter()

	syntaxCases := []string{
		"h1:",
		"div:has(::before)",
		`a[href="unclosed`,
		"div:not(:not(p))",
		"div :scope",
		"div:contains()",
	}
	for _, css := range syntaxCases {
		_, err := conv.ToXPath(css)
		if !errors.Is(err, cssselector.ErrSyntax) {
			t.Errorf("ToXPath(%q) err = %v, want ErrSyntax", css, err)
		}
	}

	exprCases := []string{
		"e::first-line",
		"e:before",
		"*:first-of-type",
		"*:last-of-type",
		"*:nth-of-type(2)",
		"p > :nth-of-type(2)",
		"*:nth-last-of-type(2)",
		":is(:nth-of-type(2))",
		"e:is(:nth-of-type(2) + e)",
		"e:unknown-pseudo",
		"e:unknown-fn(1)",
	}
	for _, css := range exprCases {
		_, err := conv.ToXPath(css)
		if !errors.Is(err, cssselector.ErrExpression) {
			t.Errorf("ToXPath(%q) err = %v, want ErrExpression", css, err)
		}
	}

	// Symfony's parser counts parts and nesting itself, and throws `SyntaxErrorException`.
	deepIs := strings.Repeat(":is(", 17) + "a" + strings.Repeat(")", 17)
	if _, err := conv.ToXPath(deepIs); !errors.Is(err, cssselector.ErrSyntax) {
		t.Errorf("deep :is() err = %v, want ErrSyntax", err)
	}
	deepHas := strings.Repeat("div:has(", 17) + "a" + strings.Repeat(")", 17)
	if _, err := conv.ToXPath(deepHas); !errors.Is(err, cssselector.ErrSyntax) {
		t.Errorf("deep :has() err = %v, want ErrSyntax", err)
	}
	manyParts := "a" + strings.Repeat(".c", 513)
	if _, err := conv.ToXPath(manyParts); !errors.Is(err, cssselector.ErrSyntax) {
		t.Errorf("many parts err = %v, want ErrSyntax", err)
	}
	huge := strings.Repeat("a", 70000)
	if _, err := conv.ToXPath(huge); !errors.Is(err, cssselector.ErrLimitExceeded) {
		t.Errorf("oversized selector err = %v, want ErrLimitExceeded", err)
	}
}

func TestConverterLRUCacheAndConcurrency(t *testing.T) {
	limits := cssselector.DefaultLimits()
	limits.MaxCachedItems = 5
	conv, err := cssselector.NewConverter(cssselector.WithLimits(limits))
	if err != nil {
		t.Fatal(err)
	}

	for i := range 5 {
		if _, err := conv.ToXPath("h" + string(rune('0'+i))); err != nil {
			t.Fatal(err)
		}
	}
	if conv.CacheLen() != 5 {
		t.Fatalf("CacheLen = %d, want 5", conv.CacheLen())
	}
	// Touch h0, then insert h5; cache stays bounded at 5.
	if _, err := conv.ToXPath("h0"); err != nil {
		t.Fatal(err)
	}
	if _, err := conv.ToXPath("h5"); err != nil {
		t.Fatal(err)
	}
	if conv.CacheLen() != 5 {
		t.Fatalf("CacheLen after eviction = %d, want 5", conv.CacheLen())
	}

	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := range 50 {
				sel := "div.item > span"
				if (id+i)%2 == 0 {
					sel = "a[href^='https://example.com']"
				}
				if _, err := conv.ToXPath(sel); err != nil {
					t.Errorf("concurrent ToXPath error: %v", err)
				}
			}
		}(g)
	}
	wg.Wait()
}

func TestSpecificity(t *testing.T) {
	sels, err := cssselector.Parse("div#main .item[data-x]:hover > a::before")
	if err != nil {
		t.Fatal(err)
	}
	if len(sels) != 1 {
		t.Fatalf("len = %d, want 1", len(sels))
	}
	got := sels[0].Specificity()
	want := cssselector.Specificity{A: 1, B: 3, C: 3}
	if got != want {
		t.Errorf("Specificity = %+v, want %+v", got, want)
	}
	if got.Value() != 133 {
		t.Errorf("Value = %d, want 133", got.Value())
	}
}
