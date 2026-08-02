package stream

import (
	"errors"
	"math"
	"reflect"
	"testing"
	"unicode/utf16"
)

type testEntry struct {
	id    string
	key   string
	value int
}

func TestMapFilterEachOrderAndErrors(t *testing.T) {
	t.Parallel()

	entry := &testEntry{id: "entry", value: 2}
	trace := make([]string, 0)
	mapped := Map(func(value *testEntry) (*testEntry, error) {
		trace = append(trace, "callback")
		value.value *= 2
		return value, nil
	})
	if err := mapped.Write(entry, func(value *testEntry) error {
		trace = append(trace, "push")
		if value != entry {
			t.Fatal("map did not preserve mapped pointer identity")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	trace = append(trace, "complete")
	if !reflect.DeepEqual(trace, []string{"callback", "push", "complete"}) {
		t.Fatalf("map trace = %#v", trace)
	}

	wantError := errors.New("callback failed")
	failingMap := Map(func(*testEntry) (*testEntry, error) {
		return nil, wantError
	})
	if err := failingMap.Write(entry, func(*testEntry) error {
		t.Fatal("map emitted after mapper error")
		return nil
	}); !errors.Is(err, wantError) {
		t.Fatalf("map error = %v", err)
	}

	filtered := Filter(func(*testEntry) (bool, error) { return false, wantError })
	if err := filtered.Write(entry, func(*testEntry) error {
		t.Fatal("filter emitted after predicate error")
		return nil
	}); !errors.Is(err, wantError) {
		t.Fatalf("filter error = %v", err)
	}

	visited := false
	each := Each(func(value *testEntry) error {
		visited = true
		return nil
	})
	if err := each.Write(entry, func(value *testEntry) error {
		if !visited || value != entry {
			t.Fatal("each emitted before visit or changed identity")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	failingEach := Each(func(*testEntry) error { return wantError })
	if err := failingEach.Write(entry, func(*testEntry) error {
		t.Fatal("each emitted after callback error")
		return nil
	}); !errors.Is(err, wantError) {
		t.Fatalf("each error = %v", err)
	}
}

func TestFlattenNoopPurgeAndEmitErrors(t *testing.T) {
	t.Parallel()

	entries := []*testEntry{{id: "a"}, {id: "b"}, {id: "c"}}
	wantError := errors.New("downstream failed")
	emitted := make([]string, 0)
	flatten := Flatten[*testEntry]()
	err := flatten.Write(entries, func(entry *testEntry) error {
		emitted = append(emitted, entry.id)
		if entry.id == "b" {
			return wantError
		}
		return nil
	})
	if !errors.Is(err, wantError) || !reflect.DeepEqual(emitted, []string{"a", "b"}) {
		t.Fatalf("flatten result = %#v, %v", emitted, err)
	}

	noop := Noop[*testEntry]()
	if err := noop.Write(entries[0], func(entry *testEntry) error {
		if entry != entries[0] {
			t.Fatal("noop changed identity")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	purge := Purge[*testEntry]()
	if err := purge.Write(entries[0], func(*testEntry) error {
		t.Fatal("purge emitted an entry")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestLimitAndSkipMatchJavaScriptNumericBoundaries(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		stage  *Stage[int, int]
		input  []int
		expect []int
	}{
		{name: "limit zero", stage: Limit[int](0), input: []int{0, 1}, expect: []int{0, 1}},
		{name: "limit negative", stage: Limit[int](-1), input: []int{0, 1}, expect: []int{0, 1}},
		{name: "limit fraction", stage: Limit[int](1.5), input: []int{0, 1, 2}, expect: []int{0, 1}},
		{name: "limit NaN", stage: Limit[int](math.NaN()), input: []int{0, 1}, expect: []int{}},
		{name: "limit infinity", stage: Limit[int](math.Inf(1)), input: []int{0, 1}, expect: []int{0, 1}},
		{name: "skip zero", stage: Skip[int](0), input: []int{0, 1}, expect: []int{0, 1}},
		{name: "skip negative", stage: Skip[int](-1), input: []int{0, 1}, expect: []int{0, 1}},
		{name: "skip fraction", stage: Skip[int](1.5), input: []int{0, 1, 2}, expect: []int{2}},
		{name: "skip NaN", stage: Skip[int](math.NaN()), input: []int{0, 1}, expect: []int{0, 1}},
		{name: "skip infinity", stage: Skip[int](math.Inf(1)), input: []int{0, 1}, expect: []int{}},
	}
	for _, testCase := range cases {
		actual := make([]int, 0)
		for _, value := range testCase.input {
			if err := testCase.stage.Write(value, func(value int) error {
				actual = append(actual, value)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		}
		if !reflect.DeepEqual(actual, testCase.expect) {
			t.Errorf("%s = %#v, want %#v", testCase.name, actual, testCase.expect)
		}
	}
}

func TestSortMutatesAndPreservesSliceIdentity(t *testing.T) {
	t.Parallel()

	entries := []*testEntry{
		{id: "unicode-high", key: "｡"},
		{id: "astral", key: "𐀀"},
		{id: "ascii", key: "z"},
		{id: "equal", key: "z"},
	}
	original := &entries[0]
	sortStage := Sort(func(left, right *testEntry) (bool, error) {
		return compareUTF16(left.key, right.key) < 0, nil
	}, false)
	if err := sortStage.Write(entries, func(sorted []*testEntry) error {
		if &sorted[0] != original {
			t.Fatal("sort replaced the backing slice")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	assertIDs(t, entries, "ascii", "equal", "astral", "unicode-high")

	wantError := errors.New("comparison failed")
	failing := Sort(func(int, int) (bool, error) { return false, wantError }, false)
	if err := failing.Write([]int{2, 1}, func([]int) error {
		t.Fatal("sort emitted after comparison error")
		return nil
	}); !errors.Is(err, wantError) {
		t.Fatalf("sort error = %v", err)
	}
}

func TestGroupMatchesEagerMaxCountAndObjectKeyOrder(t *testing.T) {
	t.Parallel()

	entries := []*testEntry{
		{id: "ten", key: "10"},
		{id: "two", key: "2"},
		{id: "a", key: "a"},
		{id: "two-2", key: "2"},
	}
	group := Group(GroupOptions[*testEntry]{
		Key: func(entry *testEntry) (string, error) { return entry.key, nil },
	})
	groups := make([][]*testEntry, 0)
	emit := func(entries []*testEntry) error {
		groups = append(groups, entries)
		return nil
	}
	for _, entry := range entries {
		if err := group.Write(entry, emit); err != nil {
			t.Fatal(err)
		}
	}
	if err := group.Flush(emit); err != nil {
		t.Fatal(err)
	}
	assertGroupIDs(t, groups, []string{"two", "two-2"}, []string{"ten"}, []string{"a"})

	eager := Group(GroupOptions[*testEntry]{
		Key:      func(entry *testEntry) (string, error) { return entry.key, nil },
		Eager:    true,
		MaxCount: 2,
	})
	eagerGroups := make([][]*testEntry, 0)
	for _, entry := range []*testEntry{
		{id: "empty", key: ""}, {id: "b", key: "b"}, {id: "c", key: "c"},
	} {
		if err := eager.Write(entry, func(group []*testEntry) error {
			eagerGroups = append(eagerGroups, group)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := eager.Flush(func(group []*testEntry) error {
		eagerGroups = append(eagerGroups, group)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	assertGroupIDs(t, eagerGroups, []string{"empty"}, []string{"b"}, []string{"c"})
}

func TestGroupRejectsPrototypeKeysAndCallbackErrors(t *testing.T) {
	t.Parallel()

	group := Group(GroupOptions[string]{
		Key: func(value string) (string, error) { return value, nil },
	})
	emit := func([]string) error { return nil }
	err := group.Write("constructor", emit)
	var prototypeError *PrototypeKeyError
	if !errors.As(err, &prototypeError) || prototypeError.Key != "constructor" {
		t.Fatalf("prototype error = %v", err)
	}

	wantError := errors.New("key failed")
	failing := Group(GroupOptions[string]{
		Key: func(string) (string, error) { return "", wantError },
	})
	if err := failing.Write("entry", emit); !errors.Is(err, wantError) {
		t.Fatalf("key callback error = %v", err)
	}

	partial := Group(GroupOptions[string]{
		Key: func(value string) (string, error) { return value, nil },
	})
	for _, value := range []string{"a", "b"} {
		if err := partial.Write(value, emit); err != nil {
			t.Fatal(err)
		}
	}
	emitted := make([]string, 0)
	emitError := errors.New("emit failed")
	err = partial.Flush(func(group []string) error {
		emitted = append(emitted, group[0])
		if group[0] == "b" {
			return emitError
		}
		return nil
	})
	if !errors.Is(err, emitError) || !reflect.DeepEqual(emitted, []string{"a", "b"}) {
		t.Fatalf("group partial emit = %#v, %v", emitted, err)
	}
}

func TestGroupPreservesJavaScriptMaxCountNumbers(t *testing.T) {
	t.Parallel()

	for _, maxCount := range []float64{1.5, math.NaN(), math.Inf(1)} {
		stage := Group(GroupOptions[int]{
			Key:      func(int) (string, error) { return "same", nil },
			MaxCount: maxCount,
		})
		groups := make([][]int, 0)
		emit := func(group []int) error {
			groups = append(groups, group)
			return nil
		}
		for _, value := range []int{1, 2, 3} {
			if err := stage.Write(value, emit); err != nil {
				t.Fatal(err)
			}
		}
		if err := stage.Flush(emit); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(groups, [][]int{{1, 2, 3}}) {
			t.Errorf("maxCount %v groups = %#v", maxCount, groups)
		}
	}
}

func TestCollectWriteAndFlushOrder(t *testing.T) {
	t.Parallel()

	collect := Collect[int]()
	for _, value := range []int{1, 2} {
		if err := collect.Write(value, func([]int) error {
			t.Fatal("collect emitted before flush")
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	trace := make([]string, 0)
	if err := collect.Flush(func(values []int) error {
		trace = append(trace, "push")
		if !reflect.DeepEqual(values, []int{1, 2}) {
			t.Fatalf("collected values = %#v", values)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	trace = append(trace, "complete")
	if !reflect.DeepEqual(trace, []string{"push", "complete"}) {
		t.Fatalf("flush trace = %#v", trace)
	}
	if err := collect.Flush(func([]int) error { return nil }); !errors.Is(err, ErrStageFlushed) {
		t.Fatalf("second flush error = %v", err)
	}

	sinkTrace := make([]string, 0)
	sink := Write(func(value int) error {
		sinkTrace = append(sinkTrace, "callback")
		return nil
	})
	if err := sink.Write(1); err != nil {
		t.Fatal(err)
	}
	sinkTrace = append(sinkTrace, "complete")
	if !reflect.DeepEqual(sinkTrace, []string{"callback", "complete"}) {
		t.Fatalf("sink trace = %#v", sinkTrace)
	}

	wantError := errors.New("sink failed")
	failingSink := Write(func(int) error { return wantError })
	if err := failingSink.Write(1); !errors.Is(err, wantError) {
		t.Fatalf("sink error = %v", err)
	}
}

func assertIDs(t *testing.T, entries []*testEntry, expected ...string) {
	t.Helper()
	actual := make([]string, len(entries))
	for index, entry := range entries {
		actual[index] = entry.id
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("IDs = %#v, want %#v", actual, expected)
	}
}

func assertGroupIDs(t *testing.T, groups [][]*testEntry, expected ...[]string) {
	t.Helper()
	actual := make([][]string, len(groups))
	for groupIndex, group := range groups {
		actual[groupIndex] = make([]string, len(group))
		for entryIndex, entry := range group {
			actual[groupIndex][entryIndex] = entry.id
		}
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("group IDs = %#v, want %#v", actual, expected)
	}
}

func compareUTF16(left, right string) int {
	leftUnits := utf16.Encode([]rune(left))
	rightUnits := utf16.Encode([]rune(right))
	limit := min(len(leftUnits), len(rightUnits))
	for index := 0; index < limit; index++ {
		if leftUnits[index] < rightUnits[index] {
			return -1
		}
		if leftUnits[index] > rightUnits[index] {
			return 1
		}
	}
	if len(leftUnits) < len(rightUnits) {
		return -1
	}
	if len(leftUnits) > len(rightUnits) {
		return 1
	}
	return 0
}
