package slideshow

import (
	"encoding/json"
	"fmt"
	"runtime"
	"testing"

	"github.com/reveries-gallery/reveries/go/internal/query"
)

func entryOf(t testing.TB, fields map[string]any) *query.Entry {
	t.Helper()
	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := query.DecodeEntry(raw)
	if err != nil {
		t.Fatal(err)
	}
	return query.PrepareEntry(entry)
}

func embedding(version string, data ...float64) map[string]any {
	return map[string]any{"model": "siglip", "version": version, "revision": "r1", "dimensions": len(data), "data": data}
}

func TestChooseIsDeterministic(t *testing.T) {
	for _, kind := range []change{changeNormal, changeStrong, changeSimilar} {
		if choose("a", "b", kind) != choose("a", "b", kind) {
			t.Fatalf("kind %d differs between calls", kind)
		}
	}
	if seedOf("a", "b") == seedOf("b", "a") {
		t.Fatal("the seed ignores direction")
	}
}

func TestChooseWeightsMatchTheirBuckets(t *testing.T) {
	for kind, want := range map[change]map[string]int{
		changeNormal: {"fade": 90, "wipe": 7, "zoom": 3},
		changeStrong: {"fade": 60, "wipe": 30, "zoom": 10},
	} {
		counts := map[string]int{}
		for index := range 100000 {
			counts[choose(fmt.Sprint(index), "next", kind).ID]++
		}
		for id, percent := range want {
			if share := float64(counts[id]) / 1000; share < float64(percent)-1 || share > float64(percent)+1 {
				t.Fatalf("kind %d %s = %.1f%%, want %d%%", kind, id, share, percent)
			}
		}
	}
}

func TestChooseDurationsAndStrength(t *testing.T) {
	for index := range 1000 {
		normal := choose(fmt.Sprint(index), "x", changeNormal)
		strong := choose(fmt.Sprint(index), "x", changeStrong)
		want := map[string][2]int{"fade": {300, 300}, "wipe": {450, 550}, "zoom": {500, 600}}[normal.ID]
		if normal.MS != want[0] || strong.MS != map[string]int{"fade": 300, "wipe": 550, "zoom": 600}[strong.ID] ||
			normal.Amount != 0.5 || strong.Amount != 1 || normal.Direction*normal.Direction != 1 {
			t.Fatalf("plans = %+v %+v", normal, strong)
		}
	}
	if similar := choose("a", "b", changeSimilar); similar.ID != "fade" || similar.MS != 160 {
		t.Fatalf("similar = %+v", similar)
	}
}

func TestChooseWithoutExperimentalEffectsOnlyFades(t *testing.T) {
	experimental = false
	t.Cleanup(func() { experimental = true })
	for index := range 1000 {
		if plan := choose(fmt.Sprint(index), "x", changeStrong); plan.ID != "fade" || plan.MS != 300 {
			t.Fatalf("plan = %+v", plan)
		}
	}
}

func TestClassifyPairs(t *testing.T) {
	base := map[string]any{"id": "a", "date": "2024-06-01T23:00:00Z", "latitude": 48.8566, "longitude": 2.3522}
	with := func(fields map[string]any) map[string]any {
		result := map[string]any{"id": "b"}
		for key, value := range base {
			if key != "id" {
				result[key] = value
			}
		}
		for key, value := range fields {
			if value == nil {
				delete(result, key)
			} else {
				result[key] = value
			}
		}
		return result
	}
	for _, test := range []struct {
		name        string
		left, right map[string]any
		want        change
	}{
		{"same hour and similar", with(map[string]any{"id": "a", "semanticEmbedding": embedding("v1", 1, 0)}),
			with(map[string]any{"date": "2024-06-01T23:30:00Z", "semanticEmbedding": embedding("v1", 1, 0.1)}), changeSimilar},
		{"similar across midnight in one place", with(map[string]any{"id": "a", "semanticEmbedding": embedding("v1", 1, 0)}),
			with(map[string]any{"date": "2024-06-02T01:00:00Z", "semanticEmbedding": embedding("v1", 1, 0)}), changeSimilar},
		{"across midnight in one place", base, with(map[string]any{"date": "2024-06-02T01:00:00Z"}), changeStrong},
		{"same hour without facts", base, with(map[string]any{"date": "2024-06-01T23:30:00Z"}), changeNormal},
		{"same hour far apart", base, with(map[string]any{"date": "2024-06-01T23:30:00Z", "latitude": 48.9566}), changeStrong},
		{"same hour different scene", with(map[string]any{"id": "a", "semanticEmbedding": embedding("v1", 1, 0)}),
			with(map[string]any{"date": "2024-06-01T23:30:00Z", "semanticEmbedding": embedding("v1", 0, 1)}), changeStrong},
		{"version mismatch gives no similarity", with(map[string]any{"id": "a", "semanticEmbedding": embedding("v1", 1, 0)}),
			with(map[string]any{"date": "2024-06-01T23:30:00Z", "semanticEmbedding": embedding("v2", 1, 0)}), changeNormal},
		{"dimension mismatch gives no similarity", with(map[string]any{"id": "a", "semanticEmbedding": embedding("v1", 1, 0)}),
			with(map[string]any{"date": "2024-06-01T23:30:00Z", "semanticEmbedding": embedding("v1", 1, 0, 0)}), changeNormal},
		{"zero vector gives no similarity", with(map[string]any{"id": "a", "semanticEmbedding": embedding("v1", 0, 0)}),
			with(map[string]any{"date": "2024-06-01T23:30:00Z", "semanticEmbedding": embedding("v1", 0, 1)}), changeNormal},
		{"three hours apart", base, with(map[string]any{"date": "2024-06-01T20:00:00Z", "latitude": 49.8566}), changeNormal},
		{"missing date", base, with(map[string]any{"date": nil, "latitude": 49.8566}), changeNormal},
		{"journey within a day and a half", with(map[string]any{"id": "a", "tags": []any{"journey/holiday/Coast"}}),
			with(map[string]any{"date": "2024-06-03T08:00:00Z", "latitude": 40.0, "tags": []any{"Journey/holiday/coast"}}), changeStrong},
		{"journey beyond a day and a half", with(map[string]any{"id": "a", "tags": []any{"journey/holiday/Coast"}}),
			with(map[string]any{"date": "2024-06-03T12:00:00Z", "latitude": 40.0, "tags": []any{"journey/holiday/Coast"}}), changeNormal},
		{"next day in another place", base, with(map[string]any{"date": "2024-06-02T01:00:00Z", "latitude": 40.0}), changeNormal},
		{"zero coordinates fall back to the city", with(map[string]any{"id": "a", "latitude": 0.0, "longitude": 0.0, "city": "Paris", "country": "France"}),
			with(map[string]any{"date": "2024-06-02T01:00:00Z", "latitude": 0.0, "longitude": 0.0, "city": "paris", "country": "France"}), changeStrong},
		{"zero coordinates without a city", with(map[string]any{"id": "a", "latitude": 0.0, "longitude": 0.0}),
			with(map[string]any{"date": "2024-06-02T01:00:00Z", "latitude": 0.0, "longitude": 0.0}), changeNormal},
	} {
		if got := classify(photoOf(entryOf(t, test.left)), photoOf(entryOf(t, test.right))); got != test.want {
			t.Errorf("%s = %d, want %d", test.name, got, test.want)
		}
	}
}

func TestScheduleChainsPlansAndLoops(t *testing.T) {
	entries := []*query.Entry{
		entryOf(t, map[string]any{"id": "a", "date": "2024-06-01T10:00:00Z", "semanticEmbedding": embedding("v1", 1, 0)}),
		entryOf(t, map[string]any{"id": "b", "date": "2024-06-01T10:05:00Z", "semanticEmbedding": embedding("v1", 1, 0)}),
		entryOf(t, map[string]any{"id": "c", "date": "2024-06-01T10:10:00Z"}),
	}
	plans := Schedule(entries, true)
	if len(plans) != 3 || plans[0].From != "c" || plans[1].From != "a" || plans[2].From != "b" {
		t.Fatalf("plans = %+v", plans)
	}
	if plans[1].MS != 160 || plans[0] != choose("c", "a", changeNormal) {
		t.Fatalf("plans = %+v", plans)
	}
	if unordered := Schedule(entries, false); unordered[1] != choose("a", "b", changeNormal) {
		t.Fatalf("unordered = %+v", unordered[1])
	}
	if Schedule(entries[:1], true) != nil {
		t.Fatal("one entry has a plan")
	}
}

func BenchmarkSchedule(b *testing.B) {
	entries := make([]*query.Entry, 100000)
	data := make([]float64, 768)
	for index := range entries {
		data[index%768] = 1
		entries[index] = entryOf(b, map[string]any{"id": fmt.Sprintf("%040x", index),
			"date": fmt.Sprintf("2024-06-01T%02d:%02d:00Z", index/60%24, index%60), "latitude": 48.0, "longitude": 2.0,
			"semanticEmbedding": embedding("v1", data...)})
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	plans := Schedule(entries, true)
	runtime.ReadMemStats(&after)
	b.ReportMetric(float64(after.TotalAlloc-before.TotalAlloc)/(1<<20), "MiB/schedule")
	for b.Loop() {
		Schedule(entries, true)
	}
	runtime.KeepAlive(plans)
}
