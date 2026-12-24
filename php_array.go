// Provenance: PHP's array functions as symfony/dom-crawler v8.2.1 (MIT) uses them for a form's
// URI and values, modelled here. See NOTICE.

package domcrawler

import (
	"math"
	"strconv"
	"strings"
)

// phpKey is a key of a PHP array: a string, or the integer PHP makes of every string that is a
// decimal integer.
type phpKey struct {
	isInt bool
	int   int64
	str   string
}

// newPHPKey is the key PHP uses for name as an array index: an integer when name is a decimal
// integer that fits an `int`, written with no leading zero or plus sign.
func newPHPKey(name string) phpKey {
	if value, ok := phpIntKey(name); ok {
		return phpKey{isInt: true, int: value}
	}
	return phpKey{str: name}
}

// phpIntKey is the integer a PHP array key keeps, or false when PHP leaves name a string.
func phpIntKey(name string) (int64, bool) {
	digits := strings.TrimPrefix(name, "-")
	if digits == "" || !allASCIIDigits(digits) {
		return 0, false
	}
	// A leading zero makes the key a string: `-0` stays a string too, only `0` is the integer 0.
	if strings.HasPrefix(digits, "0") && name != "0" {
		return 0, false
	}
	value, err := strconv.ParseInt(name, 10, 64)
	if err != nil {
		return 0, false
	}
	return value, true
}

func allASCIIDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isASCIIDigit(s[i]) {
			return false
		}
	}
	return true
}

// name is the key's name, which for an integer is its decimal form.
func (k phpKey) name() string {
	if k.isInt {
		return strconv.FormatInt(k.int, 10)
	}
	return k.str
}

// The kinds of value a PHP array holds in the form methods: PHP's `null` never reaches them.
const (
	phpValueBool = iota
	phpValueInt
	phpValueStr
	phpValueArray
)

type phpValue struct {
	kind  int
	b     bool
	i     int64
	s     string
	array *phpArray
}

func (v *phpValue) clone() *phpValue {
	if v.kind == phpValueArray {
		return &phpValue{kind: phpValueArray, array: v.array.clone()}
	}
	copied := *v
	return &copied
}

// phpArray is a PHP array: an ordered map from phpKey to a value.
type phpArray struct {
	keys   []phpKey
	values map[phpKey]*phpValue
	// nextIndex is where `[]` appends: one more than the largest integer key ever set, even
	// after that key is removed.
	nextIndex int64
}

func newPHPArray() *phpArray {
	return &phpArray{values: map[phpKey]*phpValue{}}
}

func (a *phpArray) get(key phpKey) *phpValue {
	return a.values[key]
}

// set is `$array[$key] = $value`.
func (a *phpArray) set(key phpKey, value phpValue) {
	if key.isInt {
		if next := saturatingAdd(key.int, 1); next > a.nextIndex {
			a.nextIndex = next
		}
	}
	if _, exists := a.values[key]; !exists {
		a.keys = append(a.keys, key)
	}
	a.values[key] = &value
}

// push is `$array[] = $value`; it returns the index the value got.
func (a *phpArray) push(value phpValue) int64 {
	index := a.nextIndex
	a.set(phpKey{isInt: true, int: index}, value)
	return index
}

func (a *phpArray) isEmpty() bool { return len(a.keys) == 0 }

func (a *phpArray) clone() *phpArray {
	copied := newPHPArray()
	copied.nextIndex = a.nextIndex
	for _, key := range a.keys {
		copied.keys = append(copied.keys, key)
		copied.values[key] = a.values[key].clone()
	}
	return copied
}

// firstKey is the first key, as PHP's `key()` gives it; false for an empty array, where PHP gives
// `null`.
func (a *phpArray) firstKey() (string, bool) {
	if a.isEmpty() {
		return "", false
	}
	return a.keys[0].name(), true
}

// first is the first value, as PHP's `current()` gives it; nil for an empty array, where PHP
// gives `false`.
func (a *phpArray) first() *phpValue {
	if a.isEmpty() {
		return nil
	}
	return a.values[a.keys[0]]
}

// isList tells whether the keys are 0 to n-1 in order: what PHP's `array_is_list()` says.
func (a *phpArray) isList() bool {
	for position, key := range a.keys {
		if !key.isInt || key.int != int64(position) {
			return false
		}
	}
	return true
}

// saturatingAdd adds two integers, and stays at the largest one where PHP's would overflow.
func saturatingAdd(a, b int64) int64 {
	if a > 0 && b > 0 && a > math.MaxInt64-b {
		return math.MaxInt64
	}
	return a + b
}

// httpBuildQuery is PHP's `http_build_query($array, ”, '&')` with the default
// `PHP_QUERY_RFC1738`. Empty arrays are left out.
func httpBuildQuery(array *phpArray) string {
	var out []byte
	name := make([]byte, 0, 32)
	writeQuery(array, false, &name, &out)
	return string(out)
}

// writeQuery writes the entries of array. name holds the encoded name of the enclosing array and
// ends after the entries; a key of the top level is a whole name, and any other joins that name
// between encoded brackets.
func writeQuery(array *phpArray, nested bool, name *[]byte, out *[]byte) {
	base := len(*name)
	for _, key := range array.keys {
		*name = (*name)[:base]
		if nested {
			*name = append(*name, "%5B"...)
		}
		if key.isInt {
			*name = strconv.AppendInt(*name, key.int, 10)
		} else {
			formURLEncode(key.str, name)
		}
		if nested {
			*name = append(*name, "%5D"...)
		}
		value := array.values[key]
		switch value.kind {
		case phpValueArray:
			if !value.array.isEmpty() {
				writeQuery(value.array, true, name, out)
			}
		case phpValueStr:
			writeQueryPair(name, value.s, out)
		case phpValueInt:
			writeQueryPair(name, strconv.FormatInt(value.i, 10), out)
		case phpValueBool:
			digit := "0"
			if value.b {
				digit = "1"
			}
			writeQueryPair(name, digit, out)
		}
	}
}

func writeQueryPair(name *[]byte, value string, out *[]byte) {
	if len(*out) > 0 {
		*out = append(*out, '&')
	}
	*out = append(*out, *name...)
	*out = append(*out, '=')
	formURLEncode(value, out)
}

// parseStr is PHP's `parse_str($query, $result)`: the variables of an
// `application/x-www-form-urlencoded` string, in the order of the string. As `max_input_vars` has
// PHP, it reads at most maxVars pairs and drops the rest.
func parseStr(query string, maxVars int) *phpArray {
	result := newPHPArray()
	read := 0
	for _, pair := range strings.Split(query, "&") {
		if pair == "" {
			continue
		}
		if read >= maxVars {
			break
		}
		read++
		registerVariable(result, []byte(pair))
	}
	return result
}

// registerVariable is PHP's `php_register_variable_ex()` for one `name=value` of the string,
// before decoding.
func registerVariable(result *phpArray, pair []byte) {
	var name, value []byte
	if equals := indexByte(pair, '='); equals >= 0 {
		name, value = pair[:equals], pair[equals+1:]
	} else {
		name, value = pair, nil
	}
	variable := phpValue{kind: phpValueStr, s: decodeUTF8Lossy(formURLDecode(value))}

	// The name is a C string from here on, and leading spaces are not part of it.
	name = formURLDecode(name)
	if nul := indexByte(name, 0); nul >= 0 {
		name = name[:nul]
	}
	if start := indexNotByte(name, ' '); start >= 0 {
		name = name[start:]
	} else {
		name = nil
	}

	// A space or a dot is an underscore in the variable name, which ends at the first bracket.
	open := indexByte(name, '[')
	if open < 0 {
		underscore(name)
		if len(name) != 0 {
			result.set(newPHPKey(string(name)), variable)
		}
		return
	}
	// A name that starts with a bracket names nothing.
	if open == 0 {
		return
	}
	underscore(name[:open])
	closeBracket := indexByte(name[open+1:], ']')
	if closeBracket < 0 {
		// Nothing closes the bracket: it is part of the name too, where it is an underscore.
		underscore(name)
		result.set(newPHPKey(string(name)), variable)
		return
	}
	closeBracket += open + 1

	// The first index runs from after the first bracket to the next close. Each further one
	// follows a `[` and ends at its `]`; what follows an unclosed `[` is ignored.
	indexes := []phpIndex{indexName(name[open+1 : closeBracket])}
	rest := name[closeBracket+1:]
	for len(rest) > 0 && rest[0] == '[' {
		afterOpen := rest[1:]
		closeBracket := indexByte(afterOpen, ']')
		if closeBracket < 0 {
			break
		}
		indexes = append(indexes, indexName(afterOpen[:closeBracket]))
		rest = afterOpen[closeBracket+1:]
	}
	insertIndexed(result, newPHPKey(string(name[:open])), indexes, variable)
}

// phpIndex is the index between brackets of a decoded name; append is true for `[]`.
type phpIndex struct {
	append bool
	raw    []byte
}

// underscore replaces each space, dot and bracket with an underscore.
func underscore(name []byte) {
	for i, b := range name {
		if b == ' ' || b == '.' || b == '[' {
			name[i] = '_'
		}
	}
}

// indexName reads the index between brackets of the decoded name; `[]` is one to append.
//
// A single whitespace character between the brackets is an empty index too.
func indexName(raw []byte) phpIndex {
	if len(raw) == 1 && isASCIIWhitespace(raw[0]) {
		raw = nil
	}
	if len(raw) == 0 {
		return phpIndex{append: true}
	}
	return phpIndex{raw: append([]byte(nil), raw...)}
}

func isASCIIWhitespace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\f' || b == '\r'
}

func indexByte(bytes []byte, b byte) int {
	for i, c := range bytes {
		if c == b {
			return i
		}
	}
	return -1
}

func indexNotByte(bytes []byte, b byte) int {
	for i, c := range bytes {
		if c != b {
			return i
		}
	}
	return -1
}

// insertIndexed sets the variable: `$result[$var]` is an array from here, a scalar there replaced
// by an empty one. The indexes walk into it through arrays, and the last one gets the value.
// `[]` takes the next free index.
func insertIndexed(result *phpArray, variable phpKey, indexes []phpIndex, value phpValue) {
	if existing := result.get(variable); existing == nil || existing.kind != phpValueArray {
		result.set(variable, phpValue{kind: phpValueArray, array: newPHPArray()})
	}
	current := result.get(variable).array
	last := len(indexes) - 1
	for position, index := range indexes {
		var key phpKey
		if index.append {
			// `[]` appends. Is an index left after it, the appended element is an array.
			if position < last {
				key = phpKey{isInt: true, int: current.push(phpValue{kind: phpValueArray, array: newPHPArray()})}
			} else {
				current.push(value)
				return
			}
		} else {
			key = newPHPKey(string(index.raw))
		}
		if position == last {
			current.set(key, value)
			return
		}
		if existing := current.get(key); existing == nil || existing.kind != phpValueArray {
			current.set(key, phpValue{kind: phpValueArray, array: newPHPArray()})
		}
		current = current.get(key).array
	}
}

// arrayMerge is PHP's `array_merge($first, $second)`: integer keys are numbered again from 0,
// string keys keep their place and take the second value.
func arrayMerge(first, second *phpArray) *phpArray {
	merged := newPHPArray()
	for _, array := range []*phpArray{first, second} {
		for _, key := range array.keys {
			if key.isInt {
				merged.push(*array.values[key].clone())
			} else {
				merged.set(key, *array.values[key].clone())
			}
		}
	}
	return merged
}

// arrayReplaceRecursive is PHP's `array_replace_recursive($array, $replacement)`: each element
// of replacement replaces the element with the same key, except that two arrays are merged the
// same way.
func arrayReplaceRecursive(array, replacement *phpArray) *phpArray {
	result := array.clone()
	for _, key := range replacement.keys {
		value := replacement.values[key]
		if existing := result.get(key); existing != nil && existing.kind == phpValueArray && value.kind == phpValueArray {
			result.set(key, phpValue{kind: phpValueArray, array: arrayReplaceRecursive(existing.array, value.array)})
		} else {
			result.set(key, *value.clone())
		}
	}
	return result
}

// formURLEncode is PHP's `urlencode()`, which `http_build_query()` uses with `PHP_QUERY_RFC1738`:
// letters, digits, `-`, `_` and `.` stay, a space is `+`, anything else is `%XX`.
func formURLEncode(value string, out *[]byte) {
	for i := 0; i < len(value); i++ {
		b := value[i]
		switch {
		case b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' || isASCIIDigit(b) || b == '-' || b == '_' || b == '.':
			*out = append(*out, b)
		case b == ' ':
			*out = append(*out, '+')
		default:
			*out = append(*out, '%', hexDigits[b>>4], hexDigits[b&0xF])
		}
	}
}

// formURLDecode is PHP's `urldecode()`: `+` is a space and `%XX` the byte `0xXX`; anything else
// stays.
func formURLDecode(value []byte) []byte {
	out := make([]byte, 0, len(value))
	for i := 0; i < len(value); {
		b := value[i]
		switch {
		case b == '+':
			out = append(out, ' ')
			i++
		case b == '%' && i+2 < len(value) && isHexDigitASCII(value[i+1]) && isHexDigitASCII(value[i+2]):
			out = append(out, hexValue(value[i+1])<<4|hexValue(value[i+2]))
			i += 3
		default:
			out = append(out, b)
			i++
		}
	}
	return out
}

func isHexDigitASCII(b byte) bool {
	return isASCIIDigit(b) || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F'
}

func hexValue(b byte) byte {
	switch {
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10
	}
	return b - '0'
}
