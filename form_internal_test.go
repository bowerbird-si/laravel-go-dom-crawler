package domcrawler

// The form registry and the form, as PHP 8.5's `FormFieldRegistry`, `Form` and `parse_str()` behave.

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

const testPage = "https://example.com/page"

// formOf is the form of a page, as `new Crawler($html, $uri)` and `$crawler->filter('form')->form()` give it.
func formOf(t *testing.T, html string) *Form {
	t.Helper()
	form, err := formOfWithLimits(html, Limits{})
	if err != nil {
		t.Fatalf("the form of %s: %v", html, err)
	}
	return form
}

// formOfWithLimits is the form of a page read under limits; the zero value is the defaults.
func formOfWithLimits(html string, limits Limits) (*Form, error) {
	crawler, err := New(WithURI(testPage), WithLimits(limits))
	if err != nil {
		return nil, err
	}
	if err := crawler.AddHTMLContent(html, "UTF-8"); err != nil {
		return nil, err
	}
	formNode, err := crawler.Filter("form")
	if err != nil {
		return nil, err
	}
	return formNode.Form(nil)
}

// group is an array with keys, as PHP would receive from `setValues()`.
func group(entries ...ValuePair) InputValue { return InputMapValue(entries...) }

// listOf is a list of strings, as PHP would receive from `setValues()`.
func listOf(values ...string) InputValue { return InputStringsValue(values...) }

// kv is a field's name and value as `Form::getValues()` gives them: a list as `[a, b]`.
type kv struct{ name, value string }

// values is what `Form::getValues()` answers.
func values(t *testing.T, form *Form) []kv {
	t.Helper()
	var out []kv
	for _, item := range form.OrderedValues() {
		switch value := item.Value.(type) {
		case string:
			out = append(out, kv{item.Name, value})
		case []string:
			out = append(out, kv{item.Name, "[" + strings.Join(value, ", ") + "]"})
		default:
			t.Fatalf("`%s` has %#v", item.Name, item.Value)
		}
	}
	return out
}

// outcome names what a call answered.
func outcome(err error) string {
	if err == nil {
		return "no error"
	}
	return err.Error()
}

// unreachable is what [Form.SetFieldValue] answers when it fails with [KindFieldNotFound]: the segment.
func unreachable(t *testing.T, form *Form, name string, value InputValue) string {
	t.Helper()
	err := form.SetFieldValue(name, value)
	var portErr *Error
	if !errors.As(err, &portErr) || portErr.Kind != KindFieldNotFound {
		t.Fatalf("`%s` gives %s", name, outcome(err))
	}
	return strings.TrimSuffix(strings.TrimPrefix(portErr.Message, `Unreachable field "`), `".`)
}

// refused is what [Form.SetFieldValue] answers when it fails with [KindInvalidFieldOperation].
func refused(t *testing.T, form *Form, name string, value InputValue) string {
	t.Helper()
	err := form.SetFieldValue(name, value)
	var portErr *Error
	if !errors.As(err, &portErr) || portErr.Kind != KindInvalidFieldOperation {
		t.Fatalf("`%s` gives %s", name, outcome(err))
	}
	return portErr.Message
}

// What PHP 8.5's `FormFieldRegistry::getSegments()` returned for each name.
func TestSplitSegmentsAsPHP(t *testing.T) {
	cases := []struct {
		name string
		want []string
	}{
		{"base[foo][3][]", []string{"base", "foo", "3", ""}},
		{"a", []string{"a"}},
		{"", []string{""}},
		{"[foo]", []string{"[foo]"}},
		{"a[[b]]", []string{"a", "[b", "]"}},
		{"a[b][]c", []string{"a", "b", "", "c"}},
		{"a[b", []string{"a", "[b"}},
		{"a\n[b]", []string{"a\n", "b"}},
		{"a[b\nc]", []string{"a", "[b"}},
		{"a[b\nc].x", []string{"a", "[b"}},
		{"a[b\nc]d", []string{"a", "[b"}},
		{"a[\n]", []string{"a", "["}},
		{"a[b]\n", []string{"a", "b"}},
		{"a[b]\n\n", []string{"a", "b"}},
		{"a[b\n", []string{"a", "[b"}},
		{"a[\n", []string{"a", "["}},
		{"a[b][\n]", []string{"a", "b", "["}},
		{"a[]\n", []string{"a", ""}},
		{"a\n", []string{"a\n"}},
		{"a[b]c\nd", []string{"a", "b", "c"}},
		{"a[b]\r\n", []string{"a", "b", "\r"}},
		{"a[b]x\n", []string{"a", "b", "x"}},
		{"a[]b[]", []string{"a", "", "b[]"}},
		{"a[b]]c", []string{"a", "b", "]c"}},
		{"a\n\n[b]", []string{"a\n\n", "b"}},
		{"a]]", []string{"a]]"}},
		{"a]", []string{"a]"}},
		{" a[b]", []string{" a", "b"}},
		{"a[ b ][c]", []string{"a", " b ", "c"}},
	}
	for _, c := range cases {
		got, err := splitSegments(c.name, 64)
		if err != nil {
			t.Errorf("splitSegments(%q): %v", c.name, err)
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("splitSegments(%q) = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestSplitSegmentsDepthLimit(t *testing.T) {
	_, err := splitSegments("a[b][c][d]", 3)
	var portErr *Error
	if !errors.As(err, &portErr) || portErr.Kind != KindLimitExceeded || portErr.Limit != "max_form_field_depth" || portErr.Max != 3 {
		t.Errorf("splitSegments under a depth of 3 = %v, want the limit max_form_field_depth (max 3)", err)
	}
}

// `FormFieldRegistry::all()` fills an array keyed by name, so a field listed under the name of an
// earlier one replaces it. Only a field under the falsy top-level key `0` brings that about:
// `0[a]` is listed as `a`.
func TestFieldUnderFalsyBaseKeyTakesAnEarlierFieldsPlace(t *testing.T) {
	form := formOf(t, `<form method="post"><textarea name="a">text</textarea><input name="0[a]" type="file" value="x"><textarea name="b">t2</textarea></form>`)
	all := form.All()
	var listed [][2]string
	for _, item := range all {
		listed = append(listed, [2]string{item.Name, item.Field.Name()})
	}
	want := [][2]string{{"a", "0[a]"}, {"b", "b"}}
	if !reflect.DeepEqual(listed, want) {
		t.Fatalf("all() = %v, want %v", listed, want)
	}
	if _, isFile := all[0].Field.(*FileFormField); !isFile {
		t.Errorf("the field listed as `a` is %T, want a *FileFormField", all[0].Field)
	}
	if got := values(t, form); !reflect.DeepEqual(got, []kv{{"b", "t2"}}) {
		t.Errorf("values = %v", got)
	}
	if files := form.OrderedFiles(); len(files) != 1 || files[0].Name != "a" {
		t.Errorf("files = %+v, want one field named `a`", files)
	}
	if phpFiles := form.PHPFiles(); len(phpFiles) != 1 || phpFiles["a"] == nil {
		t.Errorf("php_files = %#v, want one key `a`", phpFiles)
	}
	// The registry itself keeps both.
	if !form.Has("a") || !form.Has("0[a]") || !form.Has("b") {
		t.Errorf("the registry must keep `a`, `0[a]` and `b`")
	}
	field, err := form.Field("a")
	if err != nil {
		t.Fatal(err)
	}
	if value := field.Value(); value.Kind() != StringValueKind || value.String() != "text" {
		t.Errorf("the field `a` has value %#v, want the string `text`", value)
	}
}

// `FormFieldRegistry::set()` lists every leaf of an array first, so it is the first leaf that is
// unreachable which fails, under its whole path; and a falsy base lists its entries under their
// own key.
func TestArrayValuesAreSetLeafByLeaf(t *testing.T) {
	form := formOf(t, `<form method="post"><input name="[a][b]"><input name="t"><input name="0[a]"><input name="g[x]"></form>`)
	steps := []struct {
		name, unreachable string
		value             InputValue
	}{
		{"[a][b]", "[a][b][k][0]", group(ValuePair{"k", listOf("v")})},
		{"[a][b]", "[a][b][k][m]", group(ValuePair{"k", group(ValuePair{"m", InputStringValue("v")})})},
		{"t", "k", group(ValuePair{"k", group(ValuePair{"m", InputStringValue("v")})})},
		{"t", "0", listOf("a", "b")},
		{"g", "y", group(ValuePair{"x", InputStringValue("new")}, ValuePair{"y", listOf("z")})},
		{"nope", "nope", group(ValuePair{"k", listOf("v")})},
		{"nope", "nope", InputListValue()},
		// A falsy base lists its entries under their own key: `0` given `[k]` sets `0` itself.
		{"0", "a", group(ValuePair{"a", InputStringValue("new")})},
	}
	for _, step := range steps {
		if got := unreachable(t, form, step.name, step.value); got != step.unreachable {
			t.Errorf("set `%s` to %#v: unreachable %q, want %q", step.name, step.value, got, step.unreachable)
		}
	}
	if got := refused(t, form, "0", listOf("k")); got != `Cannot set value on a compound field "0".` {
		t.Errorf("set `0` to a list: %q", got)
	}
	if got := refused(t, form, "g", InputStringValue("s")); got != `Cannot set value on a compound field "g".` {
		t.Errorf("set `g` to a string: %q", got)
	}
	// An empty array sets nothing, once its base is reachable; nothing above changed a value.
	for _, step := range []struct {
		name  string
		value InputValue
	}{
		{"t", InputListValue()},
		{"[a][b]", InputMapValue()},
		{"g", group(ValuePair{"x", InputStringValue("new")})},
	} {
		if err := form.SetFieldValue(step.name, step.value); err != nil {
			t.Errorf("set `%s`: %v", step.name, err)
		}
	}
	want := []kv{{"[a][b]", ""}, {"t", ""}, {"a", ""}, {"g[x]", "new"}}
	if got := values(t, form); !reflect.DeepEqual(got, want) {
		t.Errorf("values = %v, want %v", got, want)
	}
}

// `Form::remove()` removes what its name reaches. Where the last segment of the name lies under a
// field, PHP stops with a fatal `Error`: the port answers with that message.
func TestRemoveStopsWherePHPUsesAFieldAsAnArray(t *testing.T) {
	form := formOf(t, `<form method="post"><textarea name="a[b]">t</textarea><input name="c"><select name="d"><option value="1">1</option></select><input name="e" type="file"></form>`)
	fatal := func(name string) string {
		err := form.Remove(name)
		var portErr *Error
		if !errors.As(err, &portErr) || portErr.Kind != KindFieldAsArray {
			t.Fatalf("remove(`%s`) gives %s", name, outcome(err))
		}
		return portErr.Message
	}
	const prefix = `Cannot use object of type Symfony\Component\DomCrawler\Field\`
	for name, class := range map[string]string{
		"a[b][c]": "TextareaFormField",
		"c[d]":    "InputFormField",
		"d[x]":    "ChoiceFormField",
		"e[x]":    "FileFormField",
	} {
		if got := fatal(name); got != prefix+class+" as array" {
			t.Errorf("remove(`%s`) = %q", name, got)
		}
	}
	// Under a field, only the last segment makes PHP use the field as an array: a name that goes
	// deeper still removes nothing, as one that reaches nothing does.
	for _, name := range []string{"nope", "", "nope[x]", "a[z]", "c[d][e]", "e[x][y]"} {
		if err := form.Remove(name); err != nil {
			t.Errorf("remove(`%s`) = %v; a name that reaches nothing removes nothing", name, err)
		}
	}
	for _, name := range []string{"a[b]", "d"} {
		if err := form.Remove(name); err != nil {
			t.Fatalf("remove(`%s`): %v", name, err)
		}
	}
	if form.Has("a[b]") || form.Has("d") || !form.Has("e") {
		t.Errorf("`a[b]` and `d` must be gone, `e` must stay")
	}
	if got := values(t, form); !reflect.DeepEqual(got, []kv{{"c", ""}}) {
		t.Errorf("values = %v", got)
	}
}

// A choice names itself, with its name attribute as it is, in the errors of `setValue()`, and
// takes its values in their order, stopping at the first it cannot take.
func TestChoiceErrorsNameTheFieldAndComeInOrder(t *testing.T) {
	form := formOf(t, "<form method=\"post\"><select name=\"a[b]\n\n\" multiple><option value=\"1\">1</option><option value=\"2\">2</option></select><select name=\"s\"><option value=\"v\">v</option></select></form>")
	// The name attribute holds two line feeds at its end, and the errors name it as it is.
	name := "a[b]\n\n"
	if field, err := form.Choice("a[b]"); err != nil || field.Name() != name {
		t.Fatalf("the choice's name = %q, %v; want %q", field.Name(), err, name)
	}
	cannotTake := func(value string) string {
		return "Input \"" + name + "\" cannot take \"" + value + "\" as a value (possible values: \"1\", \"2\")."
	}
	steps := []struct {
		name, message string
		value         InputValue
	}{
		{"a[b]", cannotTake("nope"), listOf("nope", "v")},
		{"a[b]", cannotTake("v"), listOf("1", "v")},
		// An array among the values stops PHP with a `TypeError`; the port refuses it in place.
		{"a[b]", cannotTake("an array"), InputListValue(InputStringValue("1"), InputListValue(InputStringValue("x")), InputStringValue("nope"))},
		// The port's value for a field that takes several values is a list; PHP keeps the keys of
		// an array with keys, and refuses its values as it refuses those of a list.
		{"a[b]", cannotTake("nope"), group(ValuePair{"k", InputStringValue("nope")})},
		{"a[b]", "The value for \"" + name + "\" is a map: a field that takes several values takes a list.", group(ValuePair{"k", InputStringValue("1")})},
		{"s", "The value for \"s\" cannot be an array.", listOf("v")},
		{"s", "Input \"s\" cannot take \"nope\" as a value (possible values: \"v\").", InputStringValue("nope")},
	}
	for _, step := range steps {
		if got := refused(t, form, step.name, step.value); got != step.message {
			t.Errorf("set `%s` to %#v:\n got %q\nwant %q", step.name, step.value, got, step.message)
		}
	}
	if err := form.SetFieldValue("a[b]", listOf("2", "1")); err != nil {
		t.Fatalf("both are options: %v", err)
	}
	want := []kv{{"a[b]", "[2, 1]"}, {"s", "v"}}
	if got := values(t, form); !reflect.DeepEqual(got, want) {
		t.Errorf("values = %v, want %v", got, want)
	}
}

// A choice matches an option where PHP's `==` says two strings are equal: `1` takes `1.0` and
// `01`, `2` takes ` 2`.
func TestChoiceFieldsCompareOptionValuesAsPHPDoes(t *testing.T) {
	form := formOf(t, `<form method="post"><select name="s"><option value="1.0">a</option><option value="01">b</option><option value=" 2">c</option><option value="3 ">d</option><option value="abc">e</option><option value="">f</option></select><select name="m" multiple><option value="01">a</option><option value="1">b</option><option value="1.0">c</option></select><input type="checkbox" name="c" value="1.0"><input type="radio" name="r" value="1.0"><input type="radio" name="r" value="2"></form>`)
	value := func(name string) string {
		for _, item := range values(t, form) {
			if item.name == name {
				return item.value
			}
		}
		t.Fatalf("`%s` has no value", name)
		return ""
	}
	set := func(name string, value InputValue) {
		if err := form.SetFieldValue(name, value); err != nil {
			t.Fatalf("set `%s` to %#v: %v", name, value, err)
		}
	}
	set("s", InputStringValue("1"))
	if got := value("s"); got != "1" {
		t.Errorf("`1` equals `1.0`: value = %q", got)
	}
	set("s", InputStringValue(" 2"))
	if got := value("s"); got != " 2" {
		t.Errorf("`2` equals ` 2`: value = %q", got)
	}
	if err := form.SetFieldValue("s", InputStringValue("1abc")); err == nil {
		t.Errorf("`1abc` is no number")
	}
	if got := refused(t, form, "s", InputStringValue("9")); got != `Input "s" cannot take "9" as a value (possible values: "1.0", "01", " 2", "3 ", "abc", "").` {
		t.Errorf("set `s` to `9`: %q", got)
	}
	set("m", listOf("1", "01", "1.0"))
	if got := refused(t, form, "m", listOf("1", "2", "1.0")); got != `Input "m" cannot take "2" as a value (possible values: "01", "1", "1.0").` {
		t.Errorf("set `m` to `1`, `2`, `1.0`: %q", got)
	}
	set("r", InputStringValue("1"))
	set("c", InputBoolValue(true))
	for name, want := range map[string]string{"m": "[1, 01, 1.0]", "r": "1", "c": "1.0"} {
		if got := value(name); got != want {
			t.Errorf("value of `%s` = %q, want %q", name, got, want)
		}
	}
}

// `getUri()` of a GET form reads the query of the action as PHP's `parse_str()` does, merges it
// with the values and writes it back with `http_build_query()`; `getPhpValues()` undoes the change
// `parse_str()` makes to a name.
func TestURIRoundTripsTheQueryOfTheActionAsPHPDoes(t *testing.T) {
	form := formOf(t, `<form action="/s?a.b=1&-1=x&1=y&0=z&a[0]=q&a=q&=e&x[+1]=v&x[ 1]=w&k[]=1&k[2]=3&f=%20&a%5B%5D=1" method="get"><input name="a" value="text"><input name="b" value="v"></form>`)
	uri, err := form.URI()
	if err != nil {
		t.Fatal(err)
	}
	if want := "https://example.com/s?a_b=1&0=x&1=y&2=z&a=text&x%5B+1%5D=w&k%5B0%5D=1&k%5B2%5D=3&f=+&b=v"; uri != want {
		t.Errorf("URI = %s, want %s", uri, want)
	}
	if want := map[string]any{"a": "text", "b": "v"}; !reflect.DeepEqual(form.PHPValues(), want) {
		t.Errorf("PHPValues = %#v, want %#v", form.PHPValues(), want)
	}

	form = formOf(t, `<form action="/s" method="get"><input name="a. b" value="1"><input name="a b" value="2"><input name="a.b" value="3"><input name="a[ b]" value="4"></form>`)
	uri, err = form.URI()
	if err != nil {
		t.Fatal(err)
	}
	if want := "https://example.com/s?a.+b=1&a+b=2&a.b=3&a%5B+b%5D=4"; uri != want {
		t.Errorf("URI = %s, want %s", uri, want)
	}
	want := map[string]any{"a. b": "1", "a b": "2", "a.b": "3", "a": map[string]any{" b": "4"}}
	if got := form.PHPValues(); !reflect.DeepEqual(got, want) {
		t.Errorf("PHPValues = %#v, want %#v", got, want)
	}
}

// `parse_str()` reads no more variables than PHP's `max_input_vars`, 1000 by default, where PHP's
// `-1` reads every variable. In Go, as in a zero [Limits], the value 0 is the default.
func TestURIReadsAsManyVariablesAsMaxInputVars(t *testing.T) {
	var query strings.Builder
	for index := 1; index <= 1003; index++ {
		if index > 1 {
			query.WriteByte('&')
		}
		query.WriteString("k" + strconv.Itoa(index) + "=1")
	}
	html := `<form action="/s?` + query.String() + `" method="get"><input name="z" value="9"></form>`
	uri := func(limits Limits) string {
		form, err := formOfWithLimits(html, limits)
		if err != nil {
			t.Fatal(err)
		}
		resolved, err := form.URI()
		if err != nil {
			t.Fatal(err)
		}
		return resolved
	}
	if got := uri(Limits{}); !strings.HasPrefix(got, "https://example.com/s?k1=1&k2=1&k3=1&") || !strings.HasSuffix(got, "&k999=1&k1000=1&z=9") {
		t.Errorf("under the default: %s", got)
	}
	unlimited := Limits{MaxInputVars: math.MaxInt}
	if got := uri(unlimited); !strings.HasSuffix(got, "&k1003=1&z=9") {
		t.Errorf("unlimited: %s", got)
	}
}

// Where integer keys make PHP's `getPhpValues()` and `getPhpFiles()` a list, the port returns its
// map with the keys as strings: two fields named `0[]` give PHP `["", ""]`.
func TestPHPValuesStayAMapWherePHPAnswersAList(t *testing.T) {
	form := formOf(t, `<form method="post"><input name="0[]"><input name="0[]"></form>`)
	if want := map[string]any{"0": "", "1": ""}; !reflect.DeepEqual(form.PHPValues(), want) {
		t.Errorf("PHPValues = %#v, want %#v", form.PHPValues(), want)
	}
	if got := form.PHPFiles(); len(got) != 0 {
		t.Errorf("PHPFiles = %#v, want none", got)
	}

	form = formOf(t, `<form method="post"><input type="file" name="0[]"><input type="file" name="0[]"></form>`)
	if got := form.PHPValues(); len(got) != 0 {
		t.Errorf("PHPValues = %#v, want none", got)
	}
	files := form.PHPFiles()
	if len(files) != 2 || files["0"] == nil || files["1"] == nil {
		t.Fatalf("PHPFiles has keys %v, want 0 and 1", files)
	}
	for _, value := range files {
		file, ok := value.(map[string]any)
		if !ok {
			t.Fatalf("a file is a map, not %#v", value)
		}
		if file["name"] != "" || file["error"] != int64(UploadErrNoFile) {
			t.Errorf("file = %#v", file)
		}
	}
}

// `setFilePath()` stores the path as it is, where `upload()` and `setErrorCode()` store an
// uploaded file: for `doc[main]` given error code 2 and `doc[extra]` given a path, PHP's
// `getFiles()` answers `["doc[main]" => [..., "error" => 2, ...], "doc[extra]" => "/tmp/x"]`,
// and `getPhpFiles()` expands the path as a string.
func TestAFileFieldSetWithAPathHoldsThePath(t *testing.T) {
	form := formOf(t, `<form method="post"><input type="file" name="doc[main]"><input type="file" name="doc[extra]"></form>`)
	main, err := form.File("doc[main]")
	if err != nil {
		t.Fatal(err)
	}
	if err := main.SetErrorCode(UploadErrFormSize); err != nil {
		t.Fatal(err)
	}
	extra, err := form.File("doc[extra]")
	if err != nil {
		t.Fatal(err)
	}
	extra.SetFilePath("/tmp/example-upload.txt")

	files := map[string]any{}
	for _, item := range form.OrderedFiles() {
		files[item.Name] = item.Value
	}
	if upload, ok := files["doc[main]"].(FileUpload); !ok || upload.Error != UploadErrFormSize {
		t.Errorf("files[doc[main]] = %#v", files["doc[main]"])
	}
	if files["doc[extra]"] != "/tmp/example-upload.txt" {
		t.Errorf("files[doc[extra]] = %#v", files["doc[extra]"])
	}
	doc, ok := form.PHPFiles()["doc"].(map[string]any)
	if !ok {
		t.Fatalf("php_files[doc] is a map, not %#v", form.PHPFiles()["doc"])
	}
	if file, ok := doc["main"].(map[string]any); !ok || file["error"] != int64(UploadErrFormSize) {
		t.Errorf("php_files[doc][main] = %#v", doc["main"])
	}
	if doc["extra"] != "/tmp/example-upload.txt" {
		t.Errorf("php_files[doc][extra] = %#v", doc["extra"])
	}
}

// The error of a relative action without a base URI names PHP's `AbstractUriElement`, as `Link`
// and `Image` do too.
func TestRelativeActionWithoutABaseURINamesAbstractUriElement(t *testing.T) {
	crawler, err := NewFromHTML(`<form action="/s" method="post"><input name="a"></form>`)
	if err != nil {
		t.Fatal(err)
	}
	formNode, err := crawler.Filter("form")
	if err != nil {
		t.Fatal(err)
	}
	_, err = formNode.Form(nil)
	want := "The URL of the element is relative, so you must define its base URI passing an absolute URL to the constructor of the \"Symfony\\Component\\DomCrawler\\AbstractUriElement\" class (\"\" was passed)."
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %s", err, want)
	}
}

// The `disabled` of a fieldset ends at its first `legend`, wherever the legend stands among the
// fieldset's children and however many fields lie in it: which legend is the first is kept with
// the tree as it changes, and an element without a document has its children read.
func TestADisabledFieldsetEndsAtItsFirstLegend(t *testing.T) {
	doc, err := parseHTMLString(`<form><fieldset disabled><i></i><legend><input name="first"></legend><legend><input name="second"></legend><input name="after"></fieldset></form>`, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	find := func(name string) *Node {
		var found *Node
		var visit func(*Node)
		visit = func(n *Node) {
			if n.Type == ElementNode && n.GetAttribute("name") == name {
				found = n
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				visit(c)
			}
		}
		visit(doc.Root)
		return found
	}
	first, second, after := find("first"), find("second"), find("after")
	disabled := func() [3]bool {
		return [3]bool{isNodeDisabled(first), isNodeDisabled(second), isNodeDisabled(after)}
	}
	firstLegend, fieldset := first.Parent, first.Parent.Parent
	for _, c := range []struct {
		change func()
		want   [3]bool
	}{
		{func() {}, [3]bool{false, true, true}},
		// Without the first legend the next one is the first, and what it held is in no fieldset.
		{func() { fieldset.removeChild(firstLegend) }, [3]bool{false, false, true}},
		// Appended again it is the last legend, which does not end the fieldset's `disabled`.
		{func() { fieldset.AppendChild(firstLegend) }, [3]bool{true, false, true}},
		{func() { fieldset.removeChild(second.Parent) }, [3]bool{false, false, true}},
	} {
		c.change()
		if got := disabled(); got != c.want {
			t.Errorf("disabled = %v, want %v", got, c.want)
		}
	}

	bare := &Node{Type: ElementNode, Name: "fieldset", Attrs: []Attr{{Name: "disabled"}}}
	other := &Node{Type: ElementNode, Name: "input"}
	bare.AppendChild(other)
	if !isNodeDisabled(other) {
		t.Errorf("an input of a disabled fieldset without a document is not disabled")
	}
	bare.AppendChild(&Node{Type: ElementNode, Name: "legend"})
	if !isNodeDisabled(other) {
		t.Errorf("with a legend after it, the input is still disabled")
	}
	inside := &Node{Type: ElementNode, Name: "input"}
	bare.LastChild.AppendChild(inside)
	if isNodeDisabled(inside) {
		t.Errorf("an input in the first legend of a disabled fieldset is disabled")
	}
}

// The `disabled` of a field's fieldset is read in proportion to the form, without a legend and
// with the legend behind as many siblings as there are fields.
func TestADisabledFieldsetIsReadInProportionToTheForm(t *testing.T) {
	for _, c := range []struct {
		name, before, legend string
	}{
		{"a disabled fieldset without a legend", "", ""},
		{"a disabled fieldset with its legend behind as many siblings", "<i></i>", "<legend>"},
	} {
		workGrowsInProportion(t, c.name, 300, func(n int) func() {
			var page strings.Builder
			page.WriteString(`<form><fieldset disabled>` + strings.Repeat(c.before, n) + c.legend)
			for i := range n {
				fmt.Fprintf(&page, `<input name="f%d">`, i)
			}
			if c.legend != "" {
				page.WriteString("</legend>")
			}
			page.WriteString("</fieldset></form>")
			doc, err := parseHTMLString(page.String(), DefaultLimits())
			if err != nil {
				t.Fatal(err)
			}
			var fields []*Node
			var collect func(*Node)
			collect = func(node *Node) {
				if node.Type == ElementNode && node.Name == "input" {
					fields = append(fields, node)
				}
				for child := node.FirstChild; child != nil; child = child.NextSibling {
					collect(child)
				}
			}
			collect(doc.Root)
			return func() {
				for range 10 {
					for _, field := range fields {
						isNodeDisabled(field)
					}
				}
			}
		})
	}
}
