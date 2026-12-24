package domcrawler

import (
	"math"
	"strconv"
	"strings"
	"testing"
)

// phpKv is one entry of a PHP array literal in a test.
type phpKv struct {
	key   string
	value phpValue
}

func phpStr(text string) phpValue { return phpValue{kind: phpValueStr, s: text} }
func phpInt(value int64) phpValue { return phpValue{kind: phpValueInt, i: value} }
func phpBool(value bool) phpValue { return phpValue{kind: phpValueBool, b: value} }
func phpArrValue(a *phpArray) phpValue {
	return phpValue{kind: phpValueArray, array: a}
}

// phpArr is a PHP array literal: integer keys for the values, the given keys for the entries.
func phpArr(entries ...phpKv) *phpArray {
	array := newPHPArray()
	for _, entry := range entries {
		array.set(newPHPKey(entry.key), entry.value)
	}
	return array
}

// phpList is a PHP list.
func phpList(values ...phpValue) *phpArray {
	array := newPHPArray()
	for _, value := range values {
		array.push(value)
	}
	return array
}

// phpEmptyList is an empty list: the cases below build their inputs with functions.
var phpEmptyList = func() *phpArray { return phpList() }

// phpJSON is the value as PHP's `json_encode()` writes it without escaping: a list whose keys are
// 0 to n-1, the empty array included, in brackets, anything else in braces.
func phpJSON(value phpValue) string {
	var out strings.Builder
	writePHPJSON(&out, &value)
	return out.String()
}

func writePHPJSON(out *strings.Builder, value *phpValue) {
	switch value.kind {
	case phpValueStr:
		out.WriteByte('"')
		for _, c := range value.s {
			if c == '"' || c == '\\' {
				out.WriteByte('\\')
			}
			out.WriteRune(c)
		}
		out.WriteByte('"')
	case phpValueInt:
		out.WriteString(strconv.FormatInt(value.i, 10))
	case phpValueBool:
		out.WriteString(strconv.FormatBool(value.b))
	case phpValueArray:
		if value.array.isList() {
			out.WriteByte('[')
		} else {
			out.WriteByte('{')
		}
		for i, key := range value.array.keys {
			if i > 0 {
				out.WriteByte(',')
			}
			if !value.array.isList() {
				writePHPJSON(out, &phpValue{kind: phpValueStr, s: key.name()})
				out.WriteByte(':')
			}
			writePHPJSON(out, value.array.values[key])
		}
		if value.array.isList() {
			out.WriteByte(']')
		} else {
			out.WriteByte('}')
		}
	}
}

// What PHP 8.5's `parse_str()` made of each query string, as `parse_str()` in PHP models it.
func TestParseStrAsPHP(t *testing.T) {
	cases := []struct{ query, want string }{
		{``, `[]`},
		{`a`, `{"a":""}`},
		{`a=`, `{"a":""}`},
		{`=1`, `[]`},
		{`a[]=1`, `{"a":["1"]}`},
		{`a[][]=1`, `{"a":[["1"]]}`},
		{`a[][b]=1`, `{"a":[{"b":"1"}]}`},
		{`a[b][]=1&a[b][]=2`, `{"a":{"b":["1","2"]}}`},
		{`a[b]=1&a=2`, `{"a":"2"}`},
		{`a=1&a[b]=2`, `{"a":{"b":"2"}}`},
		{`a=1&a=2`, `{"a":"2"}`},
		{`[a]=1`, `[]`},
		{`[]=1`, `[]`},
		{`[=1`, `[]`},
		{`a[b=1`, `{"a_b":"1"}`},
		{`a[b]c=1`, `{"a":{"b":"1"}}`},
		{`a]=1`, `{"a]":"1"}`},
		{`0=1`, `["1"]`},
		{`-1=1`, `{"-1":"1"}`},
		{`-0=1`, `{"-0":"1"}`},
		{`01=1`, `{"01":"1"}`},
		{`00=1`, `{"00":"1"}`},
		{`1.5=1`, `{"1_5":"1"}`},
		{`9223372036854775807=1`, `{"9223372036854775807":"1"}`},
		{`9223372036854775808=1`, `{"9223372036854775808":"1"}`},
		{`a[%2B]=1`, `{"a":{"+":"1"}}`},
		{`a[b][+]=1`, `{"a":{"b":["1"]}}`},
		{`a[b%5Dc]=1`, `{"a":{"b":"1"}}`},
		{`a%5B%5D=1`, `{"a":["1"]}`},
		{`a%5B%5B%5D=1`, `{"a":{"[":"1"}}`},
		{`a[][%5B]=1`, `{"a":[{"[":"1"}]}`},
		{`a[0][1]=1&a[0][]=2`, `{"a":[{"1":"1","2":"2"}]}`},
		{`a[x][y]=1&a[x][]=2&a[x][y][]=3`, `{"a":{"x":{"y":["3"],"0":"2"}}}`},
		{`a[b]=1&a[b]=2&a[b][c]=3&a[b]=4`, `{"a":{"b":"4"}}`},
		{`a[%00]=1`, `{"a_":"1"}`},
		{`a[b%00c][d]=1`, `{"a_b":"1"}`},
		{`%20a=1`, `{"a":"1"}`},
		{`+a=1`, `{"a":"1"}`},
		{`a.b=1&a+b=2&a[b.c]=3&a[ ]=4&a[%20]=5`, `{"a_b":"2","a":{"b.c":"3","0":"4","1":"5"}}`},
		{`a%5B%5D%5B%5D=1`, `{"a":[["1"]]}`},
		{`a[ ]=1&a[  ]=1&b[]=1&b[][%20]=2`, `{"a":{"0":"1","  ":"1"},"b":["1",["2"]]}`},
		{`a=hello+world&b=a%26b&c=%C3%A9&d=%ZZ&e=%2`, `{"a":"hello world","b":"a&b","c":"é","d":"%ZZ","e":"%2"}`},
		{`a[]=1&a=2&a[]=3&a[x]=4`, `{"a":{"0":"3","x":"4"}}`},
		{`k[k][k][k][k][k][]=1`, `{"k":{"k":{"k":{"k":{"k":{"k":["1"]}}}}}}`},
		{`a[99999999999999999999]=1&a[9223372036854775808]=2&a[-9223372036854775809]=3`,
			`{"a":{"99999999999999999999":"1","9223372036854775808":"2","-9223372036854775809":"3"}}`},
	}
	for _, c := range cases {
		if got := phpJSON(phpArrValue(parseStr(c.query, 1000))); got != c.want {
			t.Errorf("parse_str(%q) = %s, want %s", c.query, got, c.want)
		}
	}
}

// PHP 8.5 with `-d max_input_vars=3`: three pairs are read, and an empty one is none, as
// `parse_str()` in PHP limits them.
func TestParseStrStopsAtMaxInputVars(t *testing.T) {
	cases := []struct {
		query   string
		maxVars int
		want    string
	}{
		{"a=1&b=2&a[x]=3&c=4&d=5", 3, `{"a":{"x":"3"},"b":"2"}`},
		{"a=1&=2&[b]=3&b=2&c=3&d=4", 3, `{"a":"1"}`},
		{"a=1&&&b=2&&c=3&d=4", 3, `{"a":"1","b":"2","c":"3"}`},
		{"a=1&b=2", 0, `[]`},
		{"a=1&b=2", math.MaxInt, `{"a":"1","b":"2"}`},
	}
	for _, c := range cases {
		if got := phpJSON(phpArrValue(parseStr(c.query, c.maxVars))); got != c.want {
			t.Errorf("parse_str(%q, %d) = %s, want %s", c.query, c.maxVars, got, c.want)
		}
	}
}

// PHP 8.5's `array_merge()`, `array_replace_recursive()` and `http_build_query()` for each pair of
// arrays, given as `array_merge()` sees them in JSON.
func TestArrayFunctionsAsPHP(t *testing.T) {
	cases := []struct {
		first, second                             func() *phpArray
		merged, replaced, firstQuery, secondQuery string
	}{
		{
			func() *phpArray { return phpArr(phpKv{"a", phpArrValue(phpList())}) },
			func() *phpArray { return phpArr(phpKv{"b", phpInt(2)}) },
			`{"a":[],"b":2}`, `{"a":[],"b":2}`, ``, `b=2`,
		},
		{
			func() *phpArray { return phpArr(phpKv{"a", phpArrValue(phpList(phpInt(1)))}) },
			func() *phpArray { return phpArr(phpKv{"", phpInt(2)}) },
			`{"a":[1],"":2}`, `{"a":[1],"":2}`, `a%5B0%5D=1`, `=2`,
		},
		{
			func() *phpArray { return phpArr(phpKv{"", phpStr("x")}) },
			func() *phpArray { return phpArr(phpKv{"a", phpArrValue(phpList(phpInt(1)))}) },
			`{"":"x","a":[1]}`, `{"":"x","a":[1]}`, `=x`, `a%5B0%5D=1`,
		},
		{
			phpEmptyList,
			func() *phpArray { return phpArr(phpKv{"x", phpArrValue(phpList())}) },
			`{"x":[]}`, `{"x":[]}`, ``, ``,
		},
		{
			func() *phpArray { return phpArr(phpKv{"a", phpArrValue(phpList(phpInt(1)))}, phpKv{"", phpInt(2)}) },
			phpEmptyList,
			`{"a":[1],"":2}`, `{"a":[1],"":2}`, `a%5B0%5D=1&=2`, ``,
		},
		{
			func() *phpArray { return phpArr(phpKv{"a", phpArrValue(phpList(phpBool(false), phpBool(true)))}) },
			func() *phpArray { return phpArr(phpKv{"b", phpInt(-1)}) },
			`{"a":[false,true],"b":-1}`, `{"a":[false,true],"b":-1}`, `a%5B0%5D=0&a%5B1%5D=1`, `b=-1`,
		},
		{
			func() *phpArray {
				return phpArr(phpKv{"a", phpArrValue(phpList(phpArrValue(phpList()), phpStr("x")))})
			},
			phpEmptyList,
			`{"a":[[],"x"]}`, `{"a":[[],"x"]}`, `a%5B1%5D=x`, ``,
		},
		{
			phpEmptyList,
			func() *phpArray { return phpList(phpStr("z")) },
			`["z"]`, `["z"]`, ``, `0=z`,
		},
		{
			func() *phpArray { return phpList(phpStr("")) },
			func() *phpArray { return phpList(phpStr("")) },
			`["",""]`, `[""]`, `0=`, `0=`,
		},
		{
			phpEmptyList, phpEmptyList,
			`[]`, `[]`, ``, ``,
		},
		{
			func() *phpArray { return phpArr(phpKv{"a", phpStr("x")}) },
			func() *phpArray { return phpArr(phpKv{"a", phpArrValue(phpArr(phpKv{"b", phpStr("y")}))}) },
			`{"a":{"b":"y"}}`, `{"a":{"b":"y"}}`, `a=x`, `a%5Bb%5D=y`,
		},
		{
			func() *phpArray { return phpArr(phpKv{"a", phpArrValue(phpArr(phpKv{"b", phpStr("x")}))}) },
			func() *phpArray { return phpArr(phpKv{"a", phpStr("y")}) },
			`{"a":"y"}`, `{"a":"y"}`, `a%5Bb%5D=x`, `a=y`,
		},
		{
			func() *phpArray { return phpArr(phpKv{"5", phpStr("a")}) },
			func() *phpArray {
				return phpArr(phpKv{"0", phpStr("b")}, phpKv{"c", phpStr("d")}, phpKv{"2", phpStr("e")})
			},
			`{"0":"a","1":"b","c":"d","2":"e"}`, `{"5":"a","0":"b","c":"d","2":"e"}`, `5=a`, `0=b&c=d&2=e`,
		},
		{
			func() *phpArray { return phpArr(phpKv{"a", phpInt(0)}) },
			func() *phpArray { return phpArr(phpKv{"a", phpStr("0")}) },
			`{"a":"0"}`, `{"a":"0"}`, `a=0`, `a=0`,
		},
		{
			func() *phpArray { return phpArr(phpKv{"1", phpStr("x")}, phpKv{"01", phpStr("y")}) },
			func() *phpArray { return phpArr(phpKv{"1", phpStr("z")}) },
			`{"0":"x","01":"y","1":"z"}`, `{"1":"z","01":"y"}`, `1=x&01=y`, `1=z`,
		},
		{
			func() *phpArray { return phpArr(phpKv{"1", phpStr("y")}, phpKv{"01", phpStr("z")}) },
			phpEmptyList,
			`{"0":"y","01":"z"}`, `{"1":"y","01":"z"}`, `1=y&01=z`, ``,
		},
		{
			func() *phpArray { return phpArr(phpKv{"", phpArrValue(phpArr(phpKv{"c", phpBool(false)}))}) },
			phpEmptyList,
			`{"":{"c":false}}`, `{"":{"c":false}}`, `%5Bc%5D=0`, ``,
		},
		{
			func() *phpArray {
				return phpArr(phpKv{"a", phpArrValue(phpArr(phpKv{"3", phpStr("x")}, phpKv{"b", phpStr("y")}))})
			},
			func() *phpArray {
				return phpArr(phpKv{"a", phpArrValue(phpArr(phpKv{"3", phpStr("z")}, phpKv{"0", phpStr("w")}))})
			},
			`{"a":{"3":"z","0":"w"}}`, `{"a":{"3":"z","b":"y","0":"w"}}`,
			`a%5B3%5D=x&a%5Bb%5D=y`, `a%5B3%5D=z&a%5B0%5D=w`,
		},
		{
			func() *phpArray {
				return phpArr(phpKv{"x", phpArrValue(phpArr(phpKv{"y", phpArrValue(phpArr(phpKv{"z", phpStr("1")}))}))})
			},
			func() *phpArray { return phpArr(phpKv{"x", phpArrValue(phpArr(phpKv{"y", phpStr("2")}))}) },
			`{"x":{"y":"2"}}`, `{"x":{"y":"2"}}`, `x%5By%5D%5Bz%5D=1`, `x%5By%5D=2`,
		},
	}
	for i, c := range cases {
		first, second := c.first(), c.second()
		if got := phpJSON(phpArrValue(arrayMerge(first, second))); got != c.merged {
			t.Errorf("case %d: array_merge = %s, want %s", i, got, c.merged)
		}
		if got := phpJSON(phpArrValue(arrayReplaceRecursive(first, second))); got != c.replaced {
			t.Errorf("case %d: array_replace_recursive = %s, want %s", i, got, c.replaced)
		}
		if got := httpBuildQuery(first); got != c.firstQuery {
			t.Errorf("case %d: http_build_query(first) = %q, want %q", i, got, c.firstQuery)
		}
		if got := httpBuildQuery(second); got != c.secondQuery {
			t.Errorf("case %d: http_build_query(second) = %q, want %q", i, got, c.secondQuery)
		}
	}
}

// The pairs on which PHP 8.5's `==` said yes, and those with a near miss where it said no, as
// `smart_strcmp()` in PHP compares two strings.
func TestSmartStrcmpAsPHP(t *testing.T) {
	equal := [][2]string{
		{"1", "1.0"}, {"01", "1"}, {" 1", "1.0"}, {"2", " 2"}, {"2 ", " 2"}, {"10", "1e1"}, {"1E1", "1e1"},
		{"", ""}, {"abc", "abc"}, {"-0", "0"}, {"-0.0", "0"}, {".5", "0.5"}, {"1.", "1"}, {"1e999", "1e999"},
		{"0.1e1", "1"}, {"\t\n1", "1"}, {"1", "\t1"}, {"+1", "1"}, {"-1", "-1.0"}, {"1e-3", "0.001"},
		{"00", "0"}, {"0", "-0"}, {"1e1", "1E+1"}, {"1.", "1.0"}, {"10000000000000000000", "1e19"},
		{"10000000000000000001", "1e19"}, {"1e19", "1.0e19"}, {"1e-999", "1e-1000"}, {"1e-999", "0"},
		{"9223372036854775808", "9223372036854775808.1"}, {"-9223372036854775809", "-9223372036854775809.0"},
		{"1e18", "1000000000000000001"}, {"1e17", "100000000000000001"},
		{"1.0000000000000000000000000000000001", "1"}, {"1.0000000000000002", "1.0000000000000003"},
		{"10000000000000000000", "100000000000000000.0e2"}, {"10000000000000000000", "0.1e20"},
		{"1234567890123456789", "1234567890123456789.5"}, {"9999999999999999999.5", "9999999999999999999.9"},
		{"-1e999", "-1e999"}, {"9223372036854775807 ", "9223372036854775807"},
		{" -9223372036854775808", "-9223372036854775808"}, {"-09223372036854775808", "-9223372036854775808"},
		{"-9223372036854775808.0", "-9223372036854775808"}, {"+9223372036854775808", "0.9223372036854775808e19"},
		{"9223372036854775807 ", "9223372036854775807.0"},
	}
	for _, pair := range equal {
		if smartStrcmp(pair[0], pair[1]) != 0 || smartStrcmp(pair[1], pair[0]) != 0 {
			t.Errorf("smartStrcmp(%q, %q) = %d, %d; want equal", pair[0], pair[1], smartStrcmp(pair[0], pair[1]), smartStrcmp(pair[1], pair[0]))
		}
	}
	different := [][2]string{
		{"0", "1.0"}, {"abc", "0"}, {"1", "1abc"}, {"2 ", "3 "}, {"1e999", "1e1000"}, {"1e999", "1.0e999"},
		{"1e999", "-1e999"}, {"1e999", " 1e999"}, {"1e999", "1e999 "}, {" ", ""}, {" ", "0"}, {" ", "00"},
		{"9223372036854775807", "9223372036854775808"}, {"9223372036854775807", "9223372036854775806"},
		{"9007199254740993", "9007199254740992"}, {"10000000000000000000", "10000000000000000001"},
		{"10000000000000000000", "10000000000000000000.0"}, {"10000000000000000000", "10000000000000000000.5"},
		{"10000000000000000000", "10000000000000000000e0"}, {"10000000000000000000", "10000000000000000000 "},
		{"10000000000000000000", "1000000000000000000000e-2"}, {"10000000000000000000", "1000000000000000e1"},
		{"10000000000000000000", "0000000000000000000001"}, {"10000000000000000001", "10000000000000000001.0"},
		{"10000000000000000001", "010000000000000000001"}, {"10000000000000000001", " 10000000000000000001"},
		{"10000000000000000001", "10000000000000000001 "}, {"10000000000000000001", "99999999999999999999"},
		{"100000000000000000001e0", "100000000000000000000"}, {"-10000000000000000000", "-10000000000000000001"},
		{"-10000000000000000000", "-10000000000000000000.0"}, {"18446744073709551616", "18446744073709551624"},
		{"99999999999999999999", "99999999999999999999.0"}, {"999999999999999999999", "9999999999999999999999"},
		{"12345678901234567890", "123456789012345678901"}, {"12345678901234567890", "12345678901234567890.5"},
		{"99999999999999999999.5", "99999999999999999999.9"}, {"1.7976931348623157e308", "1.7976931348623159e308"},
		{"1", "10000000000000000000"}, {"9375560103779206273 ", "1"}, {"9223372036854775808 ", "9223372036854775807"},
		{"\t-9223372036854775808\n", "-9223372036854775808"}, {"-92233720368547758080", "-1e19"},
	}
	for _, pair := range different {
		if smartStrcmp(pair[0], pair[1]) == 0 || smartStrcmp(pair[1], pair[0]) == 0 {
			t.Errorf("smartStrcmp(%q, %q) says equal; want different", pair[0], pair[1])
		}
	}
}
