package query

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
)

// dump writes a parsed tree with what each node holds: its type, then its key,
// operator, function, direction and value, its order, and its column.
func dump(value any) string {
	node, isNode := value.(*Node)
	if !isNode {
		if children, ok := value.([]*Node); ok {
			texts := make([]string, len(children))
			for index, child := range children {
				texts[index] = dump(child)
			}
			return "[" + strings.Join(texts, " ") + "]"
		}
		return fmt.Sprintf("%#v", value)
	}
	text := node.Type
	for _, part := range []struct {
		has   bool
		value string
	}{{node.HasFunction, node.Function}, {node.HasKey, node.Key}, {node.HasOperation, node.Operation}} {
		if part.has {
			text += " " + part.value
		}
	}
	if node.HasDirection {
		text += fmt.Sprintf(" %v", node.Direction)
	}
	if node.HasValue {
		text += " " + dump(node.Value)
	}
	if node.HasOrderBy {
		text += " order " + dump(node.OrderBy)
	}
	return fmt.Sprintf("(%s @%d)", text, node.Col)
}

func TestParseCorpus(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"foo":                           `(query (value "foo" @1) @1)`,
		"foo or bar baz":                `(query (terms [(or [(value "foo" @1) (value "bar" @8)] @1) (value "baz" @12)] @1) @1)`,
		"foo bar or baz":                `(query (terms [(value "foo" @1) (or [(value "bar" @5) (value "baz" @12)] @5)] @1) @1)`,
		"not(foo bar)":                  `(query (not (terms [(value "foo" @5) (value "bar" @9)] @5) @1) @1)`,
		"order by date":                 `(query order (orderBy false (orderKey "date" @10) @1) @1)`,
		"foo order by COUNT(date) DESC": `(query (value "foo" @1) order (orderBy desc (orderFn COUNT "date" @14) @5) @1)`,
		`tag all in ("a b", c)`:         `(query (allIn tag [(text "a b" @13) (value "c" @20)] @1) @1)`,
		"size>=10":                      `(query (cmp size >= (value "10" @7) @1) @1)`,
		"COUNT(face) != 2":              `(query (cmpFn count face != (value "2" @16) @1) @1)`,
		"exists(tag)":                   `(query (existsFn tag @1) @1)`,
		"x in [a : z]":                  `(query (inRange x [(value "a" @7) (value "z" @11)] @1) @1)`,
		"🌌 foo":                         `(query (terms [(value "🌌" @1) (value "foo" @4)] @1) @1)`,
		"\"a\nb\" c":                    `(query (terms [(text "a\nb" @1) (value "c" @4)] @1) @1)`,
		"a1":                            `(query (value "a1" @1) @1)`,
		"tag:a1":                        `(query (keyValue tag (value "a1" @5) @1) @1)`,
		"e\u0301":                       "(query (value \"e\u0301\" @1) @1)",
		"key:/foo://baz":                `(query (keyValue key (value "/foo://baz" @5) @1) @1)`,
	}

	for input, want := range tests {
		ast, err := Parse(input)
		if err != nil {
			t.Fatal(err)
		}
		if got := dump(ast); got != want {
			t.Errorf("%q\n got: %s\nwant: %s", input, got, want)
		}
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

// People type a folder with its slash, also inside the parentheses that join two filters.
func TestAFolderMayEndWithItsSlash(t *testing.T) {
	for _, text := range []string{"path:holiday/", "(path:holiday/) or (path:2024/)", "not path ~ holiday/ tag:x"} {
		if _, err := Parse(text); err != nil {
			t.Errorf("%s: %v", text, err)
		}
	}
}
