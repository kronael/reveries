package query

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
)

func marshalNode(node *Node) ([]byte, error) {
	var buffer bytes.Buffer
	buffer.WriteByte('{')
	first := true
	write := func(name string, value any) error {
		var nameBuf, valueBuf bytes.Buffer
		nameEnc := json.NewEncoder(&nameBuf)
		nameEnc.SetEscapeHTML(false)
		if err := nameEnc.Encode(name); err != nil {
			return err
		}
		var err error
		if child, ok := value.(*Node); ok {
			encoded, encodeErr := marshalNode(child)
			err = encodeErr
			valueBuf.Write(encoded)
		} else if children, ok := value.([]*Node); ok {
			valueBuf.WriteByte('[')
			for index, child := range children {
				if index > 0 {
					valueBuf.WriteByte(',')
				}
				encoded, encodeErr := marshalNode(child)
				if encodeErr != nil {
					return encodeErr
				}
				valueBuf.Write(encoded)
			}
			valueBuf.WriteByte(']')
		} else {
			valueEnc := json.NewEncoder(&valueBuf)
			valueEnc.SetEscapeHTML(false)
			err = valueEnc.Encode(value)
		}
		if err != nil {
			return err
		}
		if !first {
			buffer.WriteByte(',')
		}
		first = false
		buffer.Write(bytes.TrimSuffix(nameBuf.Bytes(), []byte{'\n'}))
		buffer.WriteByte(':')
		buffer.Write(bytes.TrimSuffix(valueBuf.Bytes(), []byte{'\n'}))
		return nil
	}
	if err := write("type", node.Type); err != nil {
		return nil, err
	}
	switch node.Type {
	case "query":
		if node.HasValue {
			if err := write("value", node.Value); err != nil {
				return nil, err
			}
		}
		if node.HasOrderBy {
			if err := write("orderBy", node.OrderBy); err != nil {
				return nil, err
			}
		}
	case "keyValue", "inList", "inRange", "allIn":
		if err := write("key", node.Key); err != nil {
			return nil, err
		}
		if err := write("value", node.Value); err != nil {
			return nil, err
		}
	case "cmp":
		if err := write("key", node.Key); err != nil {
			return nil, err
		}
		if err := write("op", node.Operation); err != nil {
			return nil, err
		}
		if err := write("value", node.Value); err != nil {
			return nil, err
		}
	case "cmpFn":
		if err := write("fn", node.Function); err != nil {
			return nil, err
		}
		if err := write("key", node.Key); err != nil {
			return nil, err
		}
		if err := write("op", node.Operation); err != nil {
			return nil, err
		}
		if err := write("value", node.Value); err != nil {
			return nil, err
		}
	case "existsFn":
		if err := write("key", node.Key); err != nil {
			return nil, err
		}
	case "orderBy":
		if err := write("value", node.Value); err != nil {
			return nil, err
		}
		if err := write("direction", node.Direction); err != nil {
			return nil, err
		}
	case "orderFn":
		if err := write("fn", node.Function); err != nil {
			return nil, err
		}
		if err := write("value", node.Value); err != nil {
			return nil, err
		}
	default:
		if node.HasFunction {
			if err := write("fn", node.Function); err != nil {
				return nil, err
			}
		}
		if node.HasKey {
			if err := write("key", node.Key); err != nil {
				return nil, err
			}
		}
		if node.HasOperation {
			if err := write("op", node.Operation); err != nil {
				return nil, err
			}
		}
		if node.HasValue {
			if err := write("value", node.Value); err != nil {
				return nil, err
			}
		}
	}
	if err := write("col", node.Col); err != nil {
		return nil, err
	}
	buffer.WriteByte('}')
	return buffer.Bytes(), nil
}

func TestParseCorpus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input string
		raw   string
		text  string
	}{
		{"foo", `{"type":"query","value":{"type":"value","value":"foo","col":1},"col":1}`, "foo"},
		{"foo or bar baz", `{"type":"query","value":{"type":"terms","value":[{"type":"or","value":[{"type":"value","value":"foo","col":1},{"type":"value","value":"bar","col":8}],"col":1},{"type":"value","value":"baz","col":12}],"col":1},"col":1}`, "terms(or(foo, bar), baz)"},
		{"foo bar or baz", `{"type":"query","value":{"type":"terms","value":[{"type":"value","value":"foo","col":1},{"type":"or","value":[{"type":"value","value":"bar","col":5},{"type":"value","value":"baz","col":12}],"col":5}],"col":1},"col":1}`, "terms(foo, or(bar, baz))"},
		{"not(foo bar)", `{"type":"query","value":{"type":"not","value":{"type":"terms","value":[{"type":"value","value":"foo","col":5},{"type":"value","value":"bar","col":9}],"col":5},"col":1},"col":1}`, "not(terms(foo, bar))"},
		{"order by date", `{"type":"query","orderBy":{"type":"orderBy","value":{"type":"orderKey","value":"date","col":10},"direction":false,"col":1},"col":1}`, "orderBy(date)"},
		{"foo order by COUNT(date) DESC", `{"type":"query","value":{"type":"value","value":"foo","col":1},"orderBy":{"type":"orderBy","value":{"type":"orderFn","fn":"COUNT","value":"date","col":14},"direction":"desc","col":5},"col":1}`, "foo orderBy(COUNT(date)) desc"},
		{"tag all in (\"a b\", c)", `{"type":"query","value":{"type":"allIn","key":"tag","value":[{"type":"text","value":"a b","col":13},{"type":"value","value":"c","col":20}],"col":1},"col":1}`, `tag all in ("a b", c)`},
		{"size>=10", `{"type":"query","value":{"type":"cmp","key":"size","op":">=","value":{"type":"value","value":"10","col":7},"col":1},"col":1}`, "size >= 10"},
		{"COUNT(face) != 2", `{"type":"query","value":{"type":"cmpFn","fn":"count","key":"face","op":"!=","value":{"type":"value","value":"2","col":16},"col":1},"col":1}`, "count(face) != 2"},
		{"exists(tag)", `{"type":"query","value":{"type":"existsFn","key":"tag","col":1},"col":1}`, "exists(tag)"},
		{"x in [a : z]", `{"type":"query","value":{"type":"inRange","key":"x","value":[{"type":"value","value":"a","col":7},{"type":"value","value":"z","col":11}],"col":1},"col":1}`, "x in [a : z]"},
		{"🌌 foo", `{"type":"query","value":{"type":"terms","value":[{"type":"value","value":"🌌","col":1},{"type":"value","value":"foo","col":4}],"col":1},"col":1}`, "terms(🌌, foo)"},
		{"\"a\nb\" c", "{\"type\":\"query\",\"value\":{\"type\":\"terms\",\"value\":[{\"type\":\"text\",\"value\":\"a\\nb\",\"col\":1},{\"type\":\"value\",\"value\":\"c\",\"col\":4}],\"col\":1},\"col\":1}", "terms(\"a\nb\", c)"},
		{"a1", `{"type":"query","value":{"type":"value","value":"a1","col":1},"col":1}`, "a1"},
		{"tag:a1", `{"type":"query","value":{"type":"keyValue","key":"tag","value":{"type":"value","value":"a1","col":5},"col":1},"col":1}`, "tag:a1"},
		{"e\u0301", `{"type":"query","value":{"type":"value","value":"é","col":1},"col":1}`, "é"},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			t.Parallel()
			ast, err := Parse(test.input)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := marshalNode(ast)
			if err != nil {
				t.Fatal(err)
			}
			if string(raw) != test.raw {
				t.Fatalf("raw AST mismatch\n got: %s\nwant: %s", raw, test.raw)
			}
		})
	}
}

func TestAmbiguousSlashParsesAsOneValue(t *testing.T) {
	t.Parallel()

	selected, err := Parse("key:/foo://baz")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := marshalNode(selected)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"type":"query","value":{"type":"keyValue","key":"key","value":{"type":"value","value":"/foo://baz","col":5},"col":1},"col":1}`
	if string(raw) != want {
		t.Fatalf("result mismatch: got %s, want %s", raw, want)
	}
}

func TestParseErrorNamesTheFirstMistake(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("z", 100)
	for input, want := range map[string]string{
		"foo )":               `unexpected ")" at line 1, column 5`,
		"foo:":                "the query ends too early at line 1, column 5",
		"foo and":             "the query ends too early at line 1, column 8",
		"order by":            "the query ends too early at line 1, column 9",
		"count(foo)":          "the query ends too early at line 1, column 11",
		"foo: bar":            `unexpected " " at line 1, column 5`,
		"foo all IN (bar)":    `unexpected "IN" at line 1, column 9`,
		"foo in (bar,)":       `unexpected ")" at line 1, column 13`,
		"foo\nbar":            `unexpected "\n" at line 1, column 4`,
		"\"a\nb\" )":          `unexpected ")" at line 2, column 4`,
		"a ) b !":             `unexpected ")" at line 1, column 3`,
		"a ! b )":             `unexpected "!" at line 1, column 3`,
		"a ) " + long:         `unexpected ")" at line 1, column 3`,
		`a "b" ` + long + ":": "the query ends too early at line 1, column 108",
		`tag:x (in "` + long:  `unexpected "in" at line 1, column 8`,
		"x in (a) " + `"` + long + `" order by "` + long + `"`: `unexpected "\"` + long[:39] + `..." at line 1, column 122`,
	} {
		_, err := Parse(input)
		if _, ok := err.(*ParseError); !ok || err.Error() != want {
			t.Errorf("%.40q: %v, want %s", input, err, want)
		}
	}
}

func TestParseRefusesAQueryPastTheConditionLimit(t *testing.T) {
	t.Parallel()

	words := strings.Repeat("a or ", maxConditions-1) + "a"
	for _, text := range []string{words, "not (" + words + ")", "tags in (" + strings.Repeat("a,", 2*maxConditions) + "a)"} {
		if _, err := Parse(text); err != nil {
			t.Errorf("%.20q: %v", text, err)
		}
	}
	_, err := Parse(words + " or a")
	parseError, ok := err.(*ParseError)
	if !ok || parseError.Message != "the query has more than 500 conditions at line 1, column 2501" {
		t.Fatalf("one condition too many: %v", err)
	}
}

func TestParseRefusesAQueryPastTheLengthLimit(t *testing.T) {
	t.Parallel()

	if _, err := Parse(strings.Repeat("a", MaxLength)); err != nil {
		t.Fatalf("a %d-byte query: %v", MaxLength, err)
	}
	_, err := Parse(strings.Repeat("a", MaxLength+1))
	parseError, ok := err.(*ParseError)
	if !ok || parseError.Message != "the query is longer than 65,536 bytes" {
		t.Fatalf("over-limit query: %T %v", err, err)
	}
}

func TestAListOfIdsParsesAsOneValuePerId(t *testing.T) {
	t.Parallel()

	first := "da4b9237bacccdf19c0760cab7aec4a8359010b0"
	second := "4b9237bacccdf19c0760cab7aec4a8359010b0"
	tests := []struct {
		input string
		want  []string
	}{
		{"id in (" + first + ")", []string{first}},
		{"id in (" + first + ", " + second + ")", []string{first, second}},
		{"tags in (b2b)", []string{"b2b"}},
		{"tags in (trip/alps trip/coast trip/forest trip/lake trip/city trip/river trip/park trip/hill trip/island trip/road)",
			[]string{"trip/alps", "trip/coast", "trip/forest", "trip/lake", "trip/city", "trip/river", "trip/park", "trip/hill", "trip/island", "trip/road"}},
	}
	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			t.Parallel()
			result, err := Parse(test.input)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, child := range childrenOf(result.Value.(*Node)) {
				got = append(got, child.Value.(string))
			}
			if strings.Join(got, " ") != strings.Join(test.want, " ") {
				t.Fatalf("values = %q, want %q", got, test.want)
			}
		})
	}
}

func TestAHundredLetterLedIdsParse(t *testing.T) {
	t.Parallel()

	ids := make([]string, 100)
	for index := range ids {
		sum := sha1.Sum([]byte{byte(index)})
		ids[index] = "a" + hex.EncodeToString(sum[:])[1:]
	}
	for _, separator := range []string{", ", " "} {
		ast, err := Parse("id in (" + strings.Join(ids, separator) + ")")
		if err != nil {
			t.Fatalf("separator %q: %v", separator, err)
		}
		if got := len(childrenOf(ast.Value.(*Node))); got != 100 {
			t.Fatalf("separator %q: %d values, want 100", separator, got)
		}
	}
}

func TestToLowerRendersNonStrings(t *testing.T) {
	tests := []struct {
		value any
		want  string
	}{
		{value: "Hello", want: "hello"},
		{value: "ALREADY", want: "already"},
		{value: float64(42), want: "42"},
		{value: float64(-1), want: "-1"},
		{value: 1.5, want: "1.5"},
		{value: true, want: "true"},
		{value: nil, want: "null"},
		// Only the whole value is tested for being a string, so the elements
		// of a list keep their case.
		{value: []any{"a", "B"}, want: "a,B"},
		{value: []any{}, want: ""},
		{value: map[string]any{"a": float64(1)}, want: "[object Object]"},
	}

	for _, test := range tests {
		if got := ToLower(test.value); got != test.want {
			t.Errorf("ToLower(%v) = %q, want %q", test.value, got, test.want)
		}
	}
}

func TestDateFieldReadsIsoPositions(t *testing.T) {
	date := "2026-01-02T03:04:05.000Z"
	tests := []struct {
		key  string
		want float64
		ok   bool
	}{
		{key: "year", want: 2026, ok: true},
		{key: "month", want: 1, ok: true},
		{key: "day", want: 2, ok: true},
		{key: "hour", want: 3, ok: true},
		{key: "minute", want: 4, ok: true},
		{key: "second"},
	}

	for _, test := range tests {
		got, ok := DateField(date, test.key)
		if ok != test.ok {
			t.Errorf("DateField(%q) ok = %v, want %v", test.key, ok, test.ok)
			continue
		}
		if ok && got != test.want {
			t.Errorf("DateField(%q) = %v, want %v", test.key, got, test.want)
		}
	}

	// A date too short for the field yields an empty slice, which is zero.
	if got, _ := DateField("2026", "month"); got != 0 {
		t.Errorf("short date month = %v, want zero", got)
	}
}

func TestQueryTextPatterns(t *testing.T) {
	numbers := []string{"42", "0", "2026"}
	for _, value := range numbers {
		if !IsNumberText(value) {
			t.Errorf("%q is not a number", value)
		}
	}
	for _, value := range []string{"-1", "1.5", "abc", "", "1."} {
		if IsNumberText(value) {
			t.Errorf("%q read as a number", value)
		}
	}

	for _, value := range []string{"42", "-1", "1.5", "-1.5"} {
		if !IsFloatText(value) {
			t.Errorf("%q is not a float", value)
		}
	}
	for _, value := range []string{"1.", ".5", "abc", ""} {
		if IsFloatText(value) {
			t.Errorf("%q read as a float", value)
		}
	}

	for _, value := range []string{"2026", "2026-01", "2026-01-02"} {
		if !IsDateText(value) {
			t.Errorf("%q is not a date", value)
		}
	}
	for _, value := range []string{"2026-1-2", "20260102", "2026-01-02T03:04", ""} {
		if IsDateText(value) {
			t.Errorf("%q read as a date", value)
		}
	}
}

func TestPathHelpersSplitOnTheLastSeparator(t *testing.T) {
	tests := []struct {
		path     string
		basename string
		dirname  string
		ext      string
	}{
		{
			path: "photos/holiday/beach.jpg", basename: "beach.jpg",
			dirname: "photos/holiday", ext: "jpg",
		},
		{path: "beach.jpg", basename: "beach.jpg", dirname: "", ext: "jpg"},
		{path: "/beach.jpg", basename: "beach.jpg", dirname: "", ext: "jpg"},
		{path: "photos/", basename: "", dirname: "photos", ext: "photos/"},
		{path: "archive.tar.gz", basename: "archive.tar.gz", dirname: "", ext: "gz"},
		// A name with no dot reports itself, unlike the extractor helper.
		{path: "noextension", basename: "noextension", dirname: "", ext: "noextension"},
		{path: ".hidden", basename: ".hidden", dirname: "", ext: "hidden"},
	}

	for _, test := range tests {
		if got := Basename(test.path); got != test.basename {
			t.Errorf("Basename(%q) = %q, want %q", test.path, got, test.basename)
		}
		if got := Dirname(test.path); got != test.dirname {
			t.Errorf("Dirname(%q) = %q, want %q", test.path, got, test.dirname)
		}
		if got := Extension(test.path); got != test.ext {
			t.Errorf("Extension(%q) = %q, want %q", test.path, got, test.ext)
		}
	}
}

func TestExistsFilterTestsByKeyKind(t *testing.T) {
	tests := []struct {
		label string
		key   string
		entry map[string]any
		want  bool
	}{
		{label: "a set text", key: "make", entry: map[string]any{"make": "TestCam"}, want: true},
		{label: "an empty text", key: "make", entry: map[string]any{"make": ""}},
		{label: "a missing text", key: "make", entry: map[string]any{}},
		{label: "a null text", key: "country", entry: map[string]any{"country": nil}},
		{
			label: "a coordinate", key: "latitude",
			entry: map[string]any{"latitude": 48.1}, want: true,
		},
		// The origin counts as unset, so an entry there is not located.
		{label: "the origin", key: "latitude", entry: map[string]any{"latitude": float64(0)}},
		{
			label: "a coordinate written as text", key: "latitude",
			entry: map[string]any{"latitude": "48.1"},
		},
		{
			label: "a filled list", key: "tags",
			entry: map[string]any{"tags": []any{"holiday"}}, want: true,
		},
		{label: "an empty list", key: "tags", entry: map[string]any{"tags": []any{}}},
		{label: "a missing list", key: "faces", entry: map[string]any{}},
		// A key the query cannot test matches everything.
		{label: "an unknown key", key: "unknown", entry: map[string]any{}, want: true},
	}

	for _, test := range tests {
		if got := ExistsFilter(test.entry, test.key); got != test.want {
			t.Errorf("%s: ExistsFilter = %v, want %v", test.label, got, test.want)
		}
	}

	if existsTests["unknown"] != nil {
		t.Error("an unknown key was classified")
	}
	want := "Unknown exists mapping. key=unknown is unknown"
	if UnknownExistsMessage("unknown") != want {
		t.Errorf("message = %q", UnknownExistsMessage("unknown"))
	}
}

func TestATagListMatchesTagsWithoutCase(t *testing.T) {
	tests := []struct {
		label    string
		tags     any
		any, all bool
	}{
		{label: "both, in other case", tags: []any{"holiday", "BEACH"}, any: true, all: true},
		{label: "one of them", tags: []any{"holiday"}, any: true},
		{label: "an unrelated tag", tags: []any{"other"}},
		{label: "no tags", tags: []any{}},
		{label: "a missing field"},
		// A tags value that is not a list cannot be searched.
		{label: "a text field", tags: "holiday"},
	}

	for _, test := range tests {
		entry := &Entry{Fields: map[string]any{"tags": test.tags}}
		if got := matchesQuery(t, "tags in (Holiday, beach, holiday)", entry); got != test.any {
			t.Errorf("%s: in = %v, want %v", test.label, got, test.any)
		}
		if got := matchesQuery(t, "tags all in (Holiday, beach, holiday)", entry); got != test.all {
			t.Errorf("%s: all in = %v, want %v", test.label, got, test.all)
		}
	}
}

func TestParseDurationReadsEveryForm(t *testing.T) {
	tests := []struct {
		value string
		want  float64
		ok    bool
	}{
		{value: "5", want: 5, ok: true},
		{value: "90", want: 90, ok: true},
		{value: "1:30", want: 90, ok: true},
		{value: "01:30", want: 90, ok: true},
		{value: "1:00:00", want: 3600, ok: true},
		{value: "10:00:00", want: 36000, ok: true},
		{value: "abc"},
		{value: ""},
		{value: "1:2:3:4"},
	}

	for _, test := range tests {
		got, ok := ParseDuration(test.value)
		if ok != test.ok {
			t.Errorf("ParseDuration(%q) ok = %v, want %v", test.value, ok, test.ok)
			continue
		}
		if ok && got != test.want {
			t.Errorf("ParseDuration(%q) = %v, want %v", test.value, got, test.want)
		}
	}
}

func TestParseRatioReadsNumbersAndFractions(t *testing.T) {
	tests := []struct {
		value string
		want  float64
		ok    bool
	}{
		{value: "1.5", want: 1.5, ok: true},
		{value: "2", want: 2, ok: true},
		{value: "16/9", want: 16.0 / 9.0, ok: true},
		{value: "4/3", want: 4.0 / 3.0, ok: true},
		{value: "1/1", want: 1, ok: true},
		{value: "abc"},
		{value: ""},
		// A fraction may not start from zero.
		{value: "0/1"},
	}

	for _, test := range tests {
		got, ok := ParseRatio(test.value)
		if ok != test.ok {
			t.Errorf("ParseRatio(%q) ok = %v, want %v", test.value, ok, test.ok)
			continue
		}
		if ok && got != test.want {
			t.Errorf("ParseRatio(%q) = %v, want %v", test.value, got, test.want)
		}
	}
}

func TestParseBytesMultipliesByPowersOfTwo(t *testing.T) {
	tests := []struct {
		value string
		want  float64
		ok    bool
	}{
		{value: "1024", want: 1024, ok: true},
		// A suffix is a power of two, not a power of ten.
		{value: "1k", want: 1024, ok: true},
		{value: "1K", want: 1024, ok: true},
		{value: "1kb", want: 1024, ok: true},
		{value: "1M", want: 1048576, ok: true},
		{value: "2g", want: 2147483648, ok: true},
		{value: "1t", want: 1099511627776, ok: true},
		{value: "abc"},
		{value: ""},
		{value: "1x"},
	}

	for _, test := range tests {
		got, ok := ParseBytes(test.value)
		if ok != test.ok {
			t.Errorf("ParseBytes(%q) ok = %v, want %v", test.value, ok, test.ok)
			continue
		}
		if ok && got != test.want {
			t.Errorf("ParseBytes(%q) = %v, want %v", test.value, got, test.want)
		}
	}
}

func TestCompareAppliesTheOperator(t *testing.T) {
	if !CompareNumbers(1, "<", 2) || CompareNumbers(2, "<", 1) {
		t.Error("less than is wrong")
	}
	if !CompareNumbers(2, ">=", 2) || !CompareNumbers(1, "!=", 2) {
		t.Error("comparison is wrong")
	}
	// An unknown operator matches nothing, and the loose one does not apply
	// to a number.
	if CompareNumbers(1, "?", 1) || CompareNumbers(1, "~", 1) {
		t.Error("an unusable operator matched")
	}

	if !CompareText("abc", "~", "b") || CompareText("abc", "~", "z") {
		t.Error("the loose text comparison is wrong")
	}
}

func TestCompareTextListMatchesAnyValue(t *testing.T) {
	values := []string{"a", "b"}

	if !CompareTextList(values, "=", "a", true) {
		t.Error("a present value did not match")
	}
	if CompareTextList(values, "=", "c", true) {
		t.Error("an absent value matched")
	}
	if !CompareTextList(values, "!=", "c", true) {
		t.Error("the negated operator did not match")
	}
	if CompareTextList(values, "!=", "a", true) {
		t.Error("the negated operator matched a present value")
	}
	if !CompareTextList([]string{"abc"}, "~", "B", true) {
		t.Error("the loose comparison ignores case on both sides")
	}

	// An entry without the list matches only the negated operator.
	if !CompareTextList(nil, "!=", "a", false) {
		t.Error("a missing list did not match the negated operator")
	}
	if CompareTextList(nil, "=", "a", false) {
		t.Error("a missing list matched an equality")
	}
}

func TestComparisonsServeByKeyOperatorAndValue(t *testing.T) {
	tests := []struct {
		key   string
		op    string
		value string
		want  bool
	}{
		{key: "id", op: "=", value: "abcde", want: true},
		{key: "id", op: "!=", value: "abcde", want: true},
		{key: "id", op: "~", value: "abcde", want: true},
		{key: "make", op: "=", value: "x", want: true},
		{key: "type", op: "=", value: "image", want: true},
		// The type must name one the gallery knows.
		{key: "type", op: "=", value: "bogus", want: false},
		{key: "filesize", op: ">", value: "1k", want: true},
		{key: "year", op: "=", value: "2026", want: true},
		{key: "date", op: "=", value: "2026-01-02", want: true},
		{key: "width", op: ">", value: "100", want: true},
		// A width has to be written as a whole number.
		{key: "width", op: ">", value: "abc", want: false},
		{key: "ratio", op: "=", value: "16/9", want: true},
		{key: "duration", op: "=", value: "1:30", want: true},
		{key: "latitude", op: ">", value: "-48.1", want: true},
		{key: "tag", op: "=", value: "x", want: true},
		{key: "object", op: "=", value: "x", want: true},
		{key: "unknown", op: "=", value: "x", want: false},
		{key: "type", op: "<", value: "image", want: false},
	}

	for _, test := range tests {
		got := newComparison(test.key, test.op, test.value, nil) != nil
		if got != test.want {
			t.Errorf("newComparison(%q, %q, %q) = %v, want %v",
				test.key, test.op, test.value, got, test.want)
		}
	}
}

func TestCompareEntryReadsTheEntry(t *testing.T) {
	entry := map[string]any{
		"id": "abcdef0123456789", "type": "image", "make": "TestCam",
		"date": "2026-01-02T03:04:05.000Z", "width": float64(1920),
		"height": float64(1080), "duration": float64(0),
		"files": []any{map[string]any{
			"index": "files", "filename": "holiday/beach.jpg", "size": float64(2048),
		}},
		"tags":    []any{"Holiday"},
		"objects": []any{map[string]any{"class": "Dog"}},
	}

	tests := []struct {
		label string
		key   string
		op    string
		value string
		want  bool
	}{
		{label: "an id prefix", key: "id", op: "=", value: "abcde", want: true},
		// A short id never matches, so a stray word cannot select everything.
		{label: "a short id", key: "id", op: "=", value: "abc"},
		{label: "a camera", key: "make", op: "=", value: "testcam", want: true},
		{label: "a loose camera", key: "make", op: "~", value: "cam", want: true},
		{label: "a type", key: "type", op: "=", value: "image", want: true},
		{label: "a file index", key: "index", op: "=", value: "files", want: true},
		{label: "a path", key: "path", op: "=", value: "holiday", want: true},
		{label: "a basename", key: "filename", op: "=", value: "beach.jpg", want: true},
		{label: "an extension", key: "ext", op: "=", value: "jpg", want: true},
		{label: "a size above", key: "filesize", op: ">", value: "1k", want: true},
		{label: "a year", key: "year", op: "=", value: "2026", want: true},
		{label: "a month", key: "month", op: "=", value: "1", want: true},
		{label: "a date", key: "date", op: "=", value: "2026-01-02", want: true},
		{label: "a width", key: "width", op: ">", value: "1000", want: true},
		{label: "a ratio", key: "ratio", op: "=", value: "16/9", want: true},
		{label: "a tag", key: "tag", op: "=", value: "holiday", want: true},
		{label: "an object", key: "object", op: "=", value: "dog", want: true},
		{label: "a missing object", key: "object", op: "=", value: "cat"},
		// An unusable comparison matches everything.
		{label: "an unknown key", key: "unknown", op: "=", value: "x", want: true},
	}

	for _, test := range tests {
		if got := CompareEntry(entry, test.key, test.op, test.value); got != test.want {
			t.Errorf("%s: CompareEntry = %v, want %v", test.label, got, test.want)
		}
	}
}

func TestCompareEntryHandlesEntriesWithoutFiles(t *testing.T) {
	entry := map[string]any{"id": "no-files", "type": "image", "date": "2024-01-01T00:00:00.000Z"}

	// An entry without files matches only the negated operator.
	if CompareEntry(entry, "ext", "=", "jpg") {
		t.Error("an entry without files matched an equality")
	}
	if !CompareEntry(entry, "ext", "!=", "jpg") {
		t.Error("an entry without files did not match the negated operator")
	}
	// A missing numeric field never matches.
	if CompareEntry(entry, "width", ">", "100") {
		t.Error("an entry without a width matched")
	}
	if CompareEntry(entry, "ratio", ">", "1") {
		t.Error("an entry without dimensions matched a ratio")
	}
}
