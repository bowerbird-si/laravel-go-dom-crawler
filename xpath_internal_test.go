package domcrawler

// How `Crawler::evaluate()` answers, as libxml2 does for PHP 8.5, and where the port keeps to
// XPath 1.0 where libxml2 2.9.14 reads otherwise.

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
)

// htmlCrawler is a crawler on an HTML document.
func htmlCrawler(t *testing.T, content string) *Crawler {
	t.Helper()
	crawler, err := NewFromHTML(content)
	if err != nil {
		t.Fatalf("the HTML parses: %v", err)
	}
	return crawler
}

// numberOf is the number an expression gives.
func numberOf(t *testing.T, crawler *Crawler, xpath string) float64 {
	t.Helper()
	values := scalars(t, crawler, xpath)
	if len(values) != 1 {
		t.Fatalf("`%s` gives %v; want one number", xpath, values)
	}
	number, ok := values[0].(float64)
	if !ok {
		t.Fatalf("`%s` gives %v; want a number", xpath, values)
	}
	return number
}

// stringOf is the string an expression gives.
func stringOf(t *testing.T, crawler *Crawler, xpath string) string {
	t.Helper()
	values := scalars(t, crawler, xpath)
	if len(values) != 1 {
		t.Fatalf("`%s` gives %v; want one string", xpath, values)
	}
	text, ok := values[0].(string)
	if !ok {
		t.Fatalf("`%s` gives %v; want a string", xpath, values)
	}
	return text
}

// listed is what an expression's nodes give through what, in their order.
func listed(t *testing.T, crawler *Crawler, xpath string, what func(*Crawler) string) []string {
	t.Helper()
	result, err := crawler.Evaluate(xpath)
	if err != nil || result.Crawler == nil {
		t.Fatalf("`%s` gives %v; want nodes", xpath, err)
	}
	var out []string
	for _, value := range result.Crawler.Each(func(node *Crawler, _ int) any { return what(node) }) {
		out = append(out, value.(string))
	}
	return out
}

// namesOf are the node names an expression's nodes have.
func namesOf(t *testing.T, crawler *Crawler, xpath string) []string {
	t.Helper()
	return listed(t, crawler, xpath, func(node *Crawler) string {
		name, err := node.NodeName()
		if err != nil {
			t.Fatalf("a node name: %v", err)
		}
		return name
	})
}

// textsOf are the texts an expression's nodes have, as they stand.
func textsOf(t *testing.T, crawler *Crawler, xpath string) []string {
	t.Helper()
	return listed(t, crawler, xpath, func(node *Crawler) string {
		text, err := node.Text(false)
		if err != nil {
			t.Fatalf("a text: %v", err)
		}
		return text
	})
}

// isValueError tells whether the expression fails as libxml2's "Invalid type" does.
func isValueError(t *testing.T, crawler *Crawler, xpath string) bool {
	t.Helper()
	_, err := crawler.Evaluate(xpath)
	var portErr *Error
	return errors.As(err, &portErr) && portErr.Kind == KindXPathSyntax && strings.Contains(portErr.Message, "Invalid type")
}

// sameStrings tells whether two lists of strings agree, an empty list and none alike.
func sameStrings(got, want []string) bool {
	return len(got) == 0 && len(want) == 0 || reflect.DeepEqual(got, want)
}

const fiveP = `<html><body><p class="x">p1</p><p>p2</p><p class="x">p3</p><p>p4</p><p class="x">p5</p></body></html>`

// A last predicate that is an integer literal takes the n-th of the nodes the predicates before
// it keep; before it, each predicate counts the nodes it filters.
func TestPositionalLastPredicateTakesTheNthKept(t *testing.T) {
	crawler := htmlCrawler(t, fiveP)
	for xpath, want := range map[string][]string{
		"//p[@class='x'][2]":                 {"p3"},
		"//p[@class='x'][3]":                 {"p5"},
		"//p[@class='x'][4]":                 nil,
		"//p[2][@class='x']":                 nil,
		"//p[3][@class='x']":                 {"p3"},
		"//p[position() >= 2][2]":            {"p3"},
		"//p[@class='x'][position() > 1][2]": {"p5"},
		"//p[@class='x'][2][1]":              {"p3"},
		"//p[@class='x'][1][2]":              nil,
		"//p[2][3]":                          nil,
		"(//p[@class='x'])[2]":               {"p3"},
	} {
		if got := textsOf(t, crawler, xpath); !sameStrings(got, want) {
			t.Errorf("%s = %q, want %q", xpath, got, want)
		}
	}
	// The literal is positional whatever its notation, but not once it is an expression or a
	// negation, and not with an integer an `int` cannot hold.
	for xpath, want := range map[string]float64{
		"count(//p[@class='x'][1e1])":        0,
		"count(//p[@class='x'][2147483647])": 0,
	} {
		if got := numberOf(t, crawler, xpath); got != want {
			t.Errorf("%s = %v, want %v", xpath, got, want)
		}
	}
}

// Once fewer than `n` nodes are left for the predicates before a positional last one, libxml2
// evaluates none of them, and the last of them stops after the n-th node it keeps. The difference
// shows where a predicate fails for a node: PHP warns there, the port fails.
func TestPositionalLastPredicateSkipsWhatItDoesNotNeed(t *testing.T) {
	crawler := htmlCrawler(t, "<html><body><p>p1</p><p>p2</p></body></html>")
	for _, xpath := range []string{"//p[name('x')][3]", "//p[name('x')][1e1]"} {
		if got := textsOf(t, crawler, xpath); len(got) != 0 {
			t.Errorf("%s = %q, want nothing", xpath, got)
		}
	}
	for _, xpath := range []string{
		"//p[name('x')][2]", "//p[name('x')][1]", "//p[name('x')][0]",
		// A predicate that is not last is evaluated for every node, whatever follows it.
		"//p[name('x')][3][@id]", "//p[name('x')][@id][3]",
	} {
		if !isValueError(t, crawler, xpath) {
			t.Errorf("%s must fail", xpath)
		}
	}
	// After `@id` nothing is left for `name('x')`, so that is not evaluated.
	for _, xpath := range []string{"//p[@id][name('x')][3]", "//p[@id = 'nope'][name('x')][3]"} {
		if got := textsOf(t, crawler, xpath); len(got) != 0 {
			t.Errorf("%s = %q, want nothing", xpath, got)
		}
	}
	// It stops after the n-th node it keeps: the third `p` is never looked at.
	three := htmlCrawler(t, "<html><body><p>p1</p><p>p2</p><p>p3</p></body></html>")
	if got, want := textsOf(t, three, "//p[position() < 3 or name('x') = ''][2]"), []string{"p2"}; !sameStrings(got, want) {
		t.Errorf("= %q, want %q", got, want)
	}
	if !isValueError(t, three, "//p[position() < 3 or name('x') = ''][3]") {
		t.Errorf("the third node must be looked at, and fail")
	}
	// An expression that is not a literal has no such shortcut.
	for _, xpath := range []string{"//p[name('x')][position() = 3]", "//p[name('x')][1 + 1]", "//p[name('x')][-1]"} {
		if !isValueError(t, crawler, xpath) {
			t.Errorf("%s must fail", xpath)
		}
	}
}

// The `namespace` axis lists the `xml` prefix and the default namespace an HTML element has in
// scope; a declaration with a prefix is an ordinary attribute there.
func TestNamespaceAxisOfHTMLElements(t *testing.T) {
	crawler := htmlCrawler(t, `<html><body><div xmlns="urn:d" xmlns:b="urn:b"><p xmlns="urn:p">t</p></div><q/></body></html>`)
	numbers := map[string]float64{
		"count(//div/namespace::*)":           2,
		"count(//p/namespace::*)":             2,
		"count(//q/namespace::*)":             1,
		"count(//div/namespace::xml)":         1,
		"count(//div/namespace::node())":      2,
		"count(//div/namespace::b)":           0,
		"count(//div/namespace::text())":      0,
		"count(//*[namespace::*])":            6,
		"count(//*[count(namespace::*) = 2])": 2,
		"count(//text()/namespace::*)":        0,
		"count(//@xmlns/namespace::*)":        0,
		"count(/namespace::*)":                0,
	}
	for xpath, want := range numbers {
		if got := numberOf(t, crawler, xpath); got != want {
			t.Errorf("%s = %v, want %v", xpath, got, want)
		}
	}
	for xpath, want := range map[string]string{
		"name(//div/namespace::*[1])":          "xml",
		"string(//div/namespace::*[1])":        xmlNamespaceURI,
		"local-name(//div/namespace::*[2])":    "",
		"namespace-uri(//div/namespace::*[2])": "",
		"string(//div/namespace::*[2])":        "urn:d",
		"string(//p/namespace::*[2])":          "urn:p",
	} {
		if got := stringOf(t, crawler, xpath); got != want {
			t.Errorf("%s = %q, want %q", xpath, got, want)
		}
	}
}

// PHP's crawler gives no node for a namespace node, so neither does the port: they count in an
// expression and are left out of its node-set.
func TestNamespaceNodesTakePartInAnExpressionOnly(t *testing.T) {
	crawler := htmlCrawler(t, `<html><body><div xmlns="urn:d"><p>t</p></div></body></html>`)
	for xpath, want := range map[string][]string{
		"//div/namespace::*":          nil,
		"//p | //div/namespace::*":    {"p"},
		"//div/namespace::*/..":       {"div"},
		"//*[namespace::d = 'urn:d']": nil,
	} {
		if got := namesOf(t, crawler, xpath); !sameStrings(got, want) {
			t.Errorf("%s = %q, want %q", xpath, got, want)
		}
	}
}

// The order of `xmlGetNsList()`: `xml` first, each ancestor's declarations from the last to the
// first, and a redeclared prefix last.
func TestNamespaceAxisOrdersDeclarationsAsLibxml2(t *testing.T) {
	crawler := xmlCrawler(t, `<?xml version="1.0"?><r xmlns="urn:d" xmlns:q="urn:q"><a xmlns:z="urn:z" xmlns:q="urn:q2" xmlns="urn:d2"/><b xmlns=""><c xmlns:h="urn:h"/></b></r>`)
	if got, want := numberOf(t, crawler, "count(//*/namespace::*)"), 14.0; got != want {
		t.Errorf("count(//*/namespace::*) = %v, want %v", got, want)
	}
	listed := func(path string) []string {
		var out []string
		for index := 1; index <= 5; index++ {
			expression := fmt.Sprintf("%s/namespace::*[%d]", path, index)
			if numberOf(t, crawler, "count("+expression+")") != 1 {
				continue
			}
			out = append(out, stringOf(t, crawler, "name("+expression+")")+"="+stringOf(t, crawler, "string("+expression+")"))
		}
		return out
	}
	const xmlNS = "xml=http://www.w3.org/XML/1998/namespace"
	for path, want := range map[string][]string{
		"/*":                     {xmlNS, "q=urn:q", "=urn:d"},
		"/*/*[local-name()='a']": {xmlNS, "=urn:d2", "q=urn:q2", "z=urn:z"},
		"/*/*[local-name()='b']": {xmlNS, "q=urn:q", "="},
		"/*/*[local-name()='b']/*[local-name()='c']": {xmlNS, "q=urn:q", "=", "h=urn:h"},
	} {
		if got := listed(path); !sameStrings(got, want) {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	if got := numberOf(t, crawler, "count(//*[namespace::z])"); got != 1 {
		t.Errorf("count(//*[namespace::z]) = %v, want 1", got)
	}
	if got := numberOf(t, crawler, "count(/*[namespace::q][namespace::xml])"); got != 1 {
		t.Errorf("count(/*[namespace::q][namespace::xml]) = %v, want 1", got)
	}
}

// `xmlns=""` ends the default namespace: an element under it has none, so a name without a
// prefix matches it, as libxml2 answers.
func TestANameWithoutPrefixMatchesAnElementThatEndsTheDefaultNamespace(t *testing.T) {
	crawler := xmlCrawler(t, `<?xml version="1.0"?><r xmlns="urn:d" xmlns:q="urn:q"><a xmlns=""><z>t</z></a><b xmlns="urn:d"/></r>`)
	for xpath, want := range map[string]float64{
		"count(//a)":       1,
		"count(//z)":       1,
		"count(//r | //b)": 0,
		// The empty declaration takes the place of the default namespace in the element's list,
		// after `xml` and `q`.
		"count(//a/namespace::*)": 3,
	} {
		if got := numberOf(t, crawler, xpath); got != want {
			t.Errorf("%s = %v, want %v", xpath, got, want)
		}
	}
	if got := stringOf(t, crawler, "local-name((//a/namespace::*)[2])"); got != "q" {
		t.Errorf("local-name((//a/namespace::*)[2]) = %q, want q", got)
	}
	if got := stringOf(t, crawler, "string((//a/namespace::*)[3])"); got != "" {
		t.Errorf("string((//a/namespace::*)[3]) = %q, want the empty string", got)
	}
	if got := namesOf(t, crawler, "//z/.."); !sameStrings(got, []string{"a"}) {
		t.Errorf("//z/.. = %q, want [a]", got)
	}
}

// libxml2 2.9.14 reads three malformed expressions silently: a function call without its `)` at
// the end of an expression as the call without arguments (`string(` gives the document's text),
// a trailing `|` as if it were not there, and a step without a node test as an empty one (`///p`
// finds the `p`s). The port refuses what is not XPath 1.0.
func TestMalformedExpressionsLibxml2ReadsAreErrors(t *testing.T) {
	crawler := htmlCrawler(t, "<html><body><p>a</p></body></html>")
	for _, expression := range []string{"string(", "-string(", "false(", "//p|", "///p", "name(///p)"} {
		_, err := crawler.Evaluate(expression)
		var portErr *Error
		if !errors.As(err, &portErr) || portErr.Kind != KindXPathSyntax {
			t.Errorf("%s is accepted: %v", expression, err)
		}
	}
}

// libxml2 2.9.14 refuses an absolute location path whose first name is not ASCII once it is part
// of a larger expression: for a root `<é>`, `count(/é)`, `string(/é/p[1])` and `count(//p[/é])`
// answer `false` in PHP, where the bare path `/é` works. The port evaluates them, as XPath 1.0
// reads them.
func TestAnAbsolutePathCanStartWithANonASCIIName(t *testing.T) {
	crawler := xmlCrawler(t, `<?xml version="1.0"?><é><p>a</p><p>b</p></é>`)
	if got := namesOf(t, crawler, "/é"); !sameStrings(got, []string{"é"}) {
		t.Errorf("/é = %q", got)
	}
	for xpath, want := range map[string]float64{
		"count(/é)":           1,
		"count(/é/p)":         2,
		"count(//p[/é])":      2,
		"count(//p[not(/é)])": 0,
	} {
		if got := numberOf(t, crawler, xpath); got != want {
			t.Errorf("%s = %v, want %v", xpath, got, want)
		}
	}
	if got := stringOf(t, crawler, "string(/é/p[1])"); got != "a" {
		t.Errorf("string(/é/p[1]) = %q, want a", got)
	}
}

// After a value, `*` multiplies, so a name after it is a node test, `div` and `and` included; and
// where an operator can stand, libxml2 reads `and`, `or`, `div` and `mod` from the first two or
// three characters of a name.
func TestOperatorNamesAfterAValueFollowLibxml2(t *testing.T) {
	crawler := htmlCrawler(t, `<html><body><a id="x">1</a><div>2</div><div>3</div><and>7</and><mod>9</mod></body></html>`)
	for xpath, want := range map[string]float64{
		"//*[@id]*(/html/body/div[1])":                     2,
		"//*[@id]*(/html/body/and)":                        7,
		"//*[@id] * (/html/body/mod[1])":                   9,
		"//*[@id]*(/html/body/mod[1])*(/html/body/div[2])": 27,
		"2 * 3div 2":            3,
		"count(//body/*) div 2": 2.5,
	} {
		if got := numberOf(t, crawler, xpath); got != want {
			t.Errorf("%s = %v, want %v", xpath, got, want)
		}
	}
	for _, xpath := range []string{"//*[@id]*(/html/body/or)", "2 divx", "//*[@id] divmod", "//*[@id]*divmod"} {
		if got := numberOf(t, crawler, xpath); !math.IsNaN(got) {
			t.Errorf("%s = %v, want NaN", xpath, got)
		}
	}
	for xpath, want := range map[string][]any{
		"//*[@id]or(.//mod)": {true},
		"//*[@id] andor":     {false},
	} {
		if got := scalars(t, crawler, xpath); !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %v, want %v", xpath, got, want)
		}
	}
	// A `*` at the start of a step is a node test, so `div` after it is the operator.
	if !isValueError(t, crawler, "count(//body/* div 2)") {
		t.Errorf("count(//body/* div 2) must fail")
	}
}

// After a predicate on the context nodes, libxml2 2.9.14 lists the `namespace` nodes it collected
// from the last context node first: for `<div xmlns="urn:d"><p>t</p></div><p>u</p>`,
// `string(//p[1]/namespace::*[last()])` is the `xml` namespace in PHP. The port keeps the document
// order, where XPath 1.0 takes the first node: the default namespace.
func TestNamespaceNodesKeepTheirDocumentOrder(t *testing.T) {
	crawler := htmlCrawler(t, `<html><body><div xmlns="urn:d"><p>t</p></div><p>u</p></body></html>`)
	if got := numberOf(t, crawler, "count(//p[1]/namespace::*[last()])"); got != 2 {
		t.Errorf("count(//p[1]/namespace::*[last()]) = %v, want 2", got)
	}
	if got := stringOf(t, crawler, "string(//p[1]/namespace::*[last()])"); got != "urn:d" {
		t.Errorf("string(//p[1]/namespace::*[last()]) = %q, want urn:d", got)
	}
	if got := stringOf(t, crawler, "local-name(//p[1]/namespace::*[last()])"); got != "" {
		t.Errorf("local-name(//p[1]/namespace::*[last()]) = %q, want the empty string", got)
	}
	// Without the predicate on the `p`s, libxml2 keeps the document order too.
	if got := stringOf(t, crawler, "string(//p/namespace::*[last()])"); got != "urn:d" {
		t.Errorf("string(//p/namespace::*[last()]) = %q, want urn:d", got)
	}
}

// An expression that reads nothing of its context node answers the same for every node of a
// selection, so the port evaluates it once. PHP's libxml2 has no step budget; without this a
// predicate such as `[//th[contains(., 'Total')]]`, read again for every cell of a table, spends
// the port's on a page of a thousand elements.
func TestAContextFreePredicateIsEvaluatedOnce(t *testing.T) {
	var head, body strings.Builder
	for column := 0; column < 10; column++ {
		fmt.Fprintf(&head, "<th>h%d</th>", column)
	}
	for row := 0; row < 100; row++ {
		body.WriteString("<tr>")
		for column := 0; column < 10; column++ {
			fmt.Fprintf(&body, "<td class=\"c%d\">%d.%d</td>", column, row, column)
		}
		if row == 50 {
			body.WriteString("<th>Total</th>")
		}
		body.WriteString("</tr>")
	}
	html := "<html><head><meta name=\"viewport\" content=\"w\"></head><body><table><thead><tr>" + head.String() +
		"</tr></thead><tbody>" + body.String() + "</tbody></table></body></html>"
	limits := DefaultLimits()
	limits.MaxXPathSteps = 20_000
	crawler, err := New(WithLimits(limits))
	if err != nil {
		t.Fatal(err)
	}
	if err := crawler.AddHTMLContent(html, "UTF-8"); err != nil {
		t.Fatalf("the HTML parses: %v", err)
	}
	for expression, want := range map[string]float64{
		"count(//td[//th[contains(., 'Total')]])":     1000,
		"count(//td[(//th)[1] = 'h0'])":               1000,
		"count(//td[//meta/@name = 'viewport'])":      1000,
		"count(//td[not(//th[contains(., 'Nope')])])": 1000,
		"count(//td[lang('en')])":                     0,
	} {
		if got := numberOf(t, crawler, expression); got != want {
			t.Errorf("%s = %v, want %v", expression, got, want)
		}
	}
}

// What reads nothing of its context: literals, absolute paths and filter expressions, and what is
// built from those with functions that take their argument explicitly.
func TestWhatReadsNothingOfItsContext(t *testing.T) {
	contextFree := func(expression string) bool {
		expr, err := parseXPath(expression, DefaultLimits())
		if err != nil {
			t.Fatalf("`%s` parses: %v", expression, err)
		}
		return isContextFree(expr)
	}
	for _, expression := range []string{
		"1", "'x'", "//a", "//a[2]", "//a[.//b]", "//a[parent::x][1]", "(//a)[2]", "//a[1]/@href",
		"count(//a)", "//a/@href = 'x'", "-count(//a)", "1 + count(//a)", "//a | //b", "not(//a)",
		"id('x')", "name(//a)", "string((//a)[last()])", "true()", "contains(//title, 'x')",
		"string-length(//title)",
	} {
		if !contextFree(expression) {
			t.Errorf("%s reads the context", expression)
		}
	}
	// Every function of XPath 1.0 whose argument is optional reads the context without it.
	for _, name := range []string{
		"id", "lang", "local-name", "namespace-uri", "name", "normalize-space", "number", "string",
		"string-length", "position", "last",
	} {
		if contextFree(name + "()") {
			t.Errorf("%s() reads nothing of the context", name)
		}
	}
	for _, expression := range []string{
		".", ".//a", "@href", "..", "position()", "last()", "string()", "name()", "normalize-space()",
		"id()", "lang('en')", "lang(//h/@lang)", "not(string-length())", "1 * string-length()",
		"count(.//a)", ".[//a]", "1 = position()", "count(@*)", "number(..)", "contains(., //title)",
		"(.)[1]", "sum(.)",
	} {
		if contextFree(expression) {
			t.Errorf("%s reads nothing of the context", expression)
		}
	}
}

// An attribute has its owner for a parent, so the axes around the owner start there. `*` and a
// name match an attribute on the attribute axis only.
func TestAttributeNodesHaveTheirOwnerAroundThem(t *testing.T) {
	crawler := htmlCrawler(t, `<html><body><a href="/x">l</a><p title="t">p</p><b/></body></html>`)
	for xpath, want := range map[string]float64{
		"count(//a/@href/..)":                         1,
		"count(//a/@href[self::*])":                   0,
		"count(//a/@href[self::href])":                0,
		"count(//a/@href[self::node()])":              1,
		"count(//a/@href/descendant-or-self::node())": 1,
		"count(//a/@href/descendant::*)":              0,
		"count(//a/@href/following-sibling::*)":       0,
		"count(//a/@x/ancestor-or-self::node())":      0,
	} {
		if got := numberOf(t, crawler, xpath); got != want {
			t.Errorf("%s = %v, want %v", xpath, got, want)
		}
	}
	for xpath, want := range map[string][]string{
		"//a/@href/ancestor-or-self::node()": {"html", "body", "a", "href"},
		"//a/@href/ancestor::*":              {"html", "body", "a"},
		"//a/@href/following::*":             {"p", "b"},
		"//p/@title/preceding::*":            {"head", "a"},
	} {
		if got := namesOf(t, crawler, xpath); !sameStrings(got, want) {
			t.Errorf("%s = %q, want %q", xpath, got, want)
		}
	}
}

// A control character that XML does not allow outside a literal makes the expression one libxml2
// refuses: PHP warns there, the port fails.
func TestControlCharactersStopAnExpression(t *testing.T) {
	crawler := htmlCrawler(t, "<html><body><p>a</p></body></html>")
	for _, expression := range []string{
		"'a\x01b'", "'a\x0bb'", "'a\x0cb'", "//p['\x0c']", "*\x0c", "*\x0b", "1 \x0c + 1",
		"count(//p)\x0c", "//p[1 \x01 + 1]", "//p['a\x0cb' = 'a\x0cb']",
	} {
		_, err := crawler.Evaluate(expression)
		var portErr *Error
		if !errors.As(err, &portErr) || portErr.Kind != KindXPathSyntax {
			t.Errorf("%q is accepted: %v", expression, err)
		}
	}
	// The form feed is no blank in XML, and DEL is a character like any other.
	for expression, want := range map[string][]any{
		"'a\x7fb'":     {"a\x7fb"},
		"'\u0085'":     {"\u0085"},
		"'a\tb\nc\rd'": {"a\tb\nc\rd"},
	} {
		if got := scalars(t, crawler, expression); !reflect.DeepEqual(got, want) {
			t.Errorf("%q = %q, want %q", expression, got, want)
		}
	}
	if got := numberOf(t, crawler, "count(//p)\t"); got != 1 {
		t.Errorf("count(//p) followed by a tab = %v, want 1", got)
	}
}

// `id()` of a value that starts with a blank: libxml2 2.9 drops the first ID of such a value,
// and whitespace alone has none to drop.
func TestIDOfAValueThatStartsWithABlank(t *testing.T) {
	crawler := xmlCrawler(t, `<r xml:id="a"><t xml:id="b"> </t><e xml:id="c"/></r>`)
	for xpath, want := range map[string]float64{
		"count(id('a c'))":    2,
		"count(id(' a   c'))": 1,
		"count(id(text()))":   0,
	} {
		if got := numberOf(t, crawler, xpath); got != want {
			t.Errorf("%s = %v, want %v", xpath, got, want)
		}
	}
}

// Two node-sets compare, for `=`, `!=`, `<`, `<=`, `>` and `>=`, as libxml2 compares them: by
// whether some node of one and some node of the other compare so, a value that is no number
// comparing with nothing. The answers are PHP 8.5's.
func TestNodeSetsCompareAsLibxml2ComparesThem(t *testing.T) {
	crawler := xmlCrawler(t, `<r><a>1</a><a>x</a><b>2</b><b>y</b><c/></r>`)
	for _, c := range []struct {
		xpath string
		want  bool
	}{
		{"//a = //b", false}, {"//a != //b", true}, {"//a[1] != //b[2]", true}, {"//a[1] != //a[1]", false},
		{"//a = //a", true}, {"//c = //a", false}, {"//c != //a", true}, {"//a != //a", true},
		{"//a < //b", true}, {"//a < //b[2]", false}, {"//b > //a", true}, {"//b[2] >= //a", false},
		{"//a[2] <= //b", false}, {"//a <= //b", true}, {"//a >= //b", false}, {"//b >= //a", true},
		{"//b <= //a", false}, {"//c < //a", false}, {"//c > //a", false},
		{"//z = //a", false}, {"//z != //a", false}, {"//z < //a", false}, {"//a = //z", false},
		{"//a > //z", false}, {"//a != //z", false},
	} {
		if values := scalars(t, crawler, c.xpath); len(values) != 1 || values[0] != c.want {
			t.Errorf("%s gives %v, want %v", c.xpath, values, c.want)
		}
	}
	// A set that holds no number compares with nothing, where a number too large to be one is
	// an infinity that compares: `b` is 400 nines and `m` as many with a minus.
	nines := strings.Repeat("9", 400)
	numbers := xmlCrawler(t, `<r><n>a</n><n>b</n><b>`+nines+`</b><m>-`+nines+`</m></r>`)
	for _, c := range []struct {
		xpath string
		want  bool
	}{
		{"//n <= //b", false}, {"//n >= //m", false}, {"//b >= //n", false}, {"//m <= //n", false},
		{"//n < //b", false}, {"//n > //m", false}, {"//b > //n", false}, {"//m < //n", false},
		{"//b <= //b", true}, {"//b >= //m", true}, {"//m <= //b", true}, {"//m >= //m", true},
		{"//b < //b", false}, {"//n <= //n", false}, {"//b = //b", true}, {"//m != //b", true},
	} {
		if values := scalars(t, numbers, c.xpath); len(values) != 1 || values[0] != c.want {
			t.Errorf("%s gives %v, want %v", c.xpath, values, c.want)
		}
	}
}

// Two node-sets are compared in proportion to their size.
func TestNodeSetsAreComparedInProportionToTheirSize(t *testing.T) {
	workGrowsInProportion(t, "two node-sets compared", 2000, func(n int) func() {
		crawler := htmlCrawler(t, strings.Repeat("<x>a</x>", n)+strings.Repeat("<y>b</y>", n))
		return func() {
			if _, err := crawler.Evaluate("//x = //y"); err != nil {
				t.Fatal(err)
			}
		}
	})
}
