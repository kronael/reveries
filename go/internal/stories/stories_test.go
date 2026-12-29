package stories

import (
	"slices"
	"strings"
	"testing"

	"github.com/kronael/reveries/go/internal/query"
)

func photo(id, date string, tags ...string) *query.Entry {
	values := make([]any, len(tags))
	for index, tag := range tags {
		values[index] = tag
	}
	return query.PrepareEntry(&query.Entry{Fields: map[string]any{
		"id": id, "date": date, "tags": values,
		"previews": []any{id + "-image-preview-320.jpg"},
	}})
}

func inFolder(folder string, entry *query.Entry) *query.Entry {
	filename := folder + "/" + entry.Fields["id"].(string) + ".jpg"
	entry.Fields["files"] = []any{map[string]any{"filename": filename}}
	return entry
}

func withoutPreview(entry *query.Entry) *query.Entry {
	entry.Fields["previews"] = []any{}
	return entry
}

func clip(entry *query.Entry) *query.Entry {
	entry.Fields["previews"] = []any{"b-video-preview-720.mp4"}
	return entry
}

func idsOf(photos []*query.Entry) string {
	ids := make([]string, len(photos))
	for index, entry := range photos {
		ids[index], _ = entry.Fields["id"].(string)
	}
	return strings.Join(ids, " ")
}

func TestBuild(t *testing.T) {
	const lisbon = "journey/trip/Lisbon June 2025"
	tests := []struct {
		name   string
		photos []*query.Entry
		want   []string
	}{
		{name: "an empty library shows no story"},
		{
			name: "photos exactly four hours apart stay one outing",
			photos: []*query.Entry{
				photo("a", "2025-05-01T10:00:00.000Z"),
				photo("b", "2025-05-01T14:00:00.000Z"),
			},
			want: []string{"2025-05: a b"},
		},
		{
			name: "a longer gap starts a second outing in the same month",
			photos: []*query.Entry{
				photo("a", "2025-05-01T10:00:00.000Z"),
				photo("b", "2025-05-01T14:00:01.000Z"),
			},
			want: []string{"2025-05: a | b"},
		},
		{
			name: "two months are two stories, oldest first",
			photos: []*query.Entry{
				photo("a", "2025-05-01T10:00:00.000Z"),
				photo("b", "2025-06-01T10:00:00.000Z"),
			},
			want: []string{"2025-05: a", "2025-06: b"},
		},
		{
			name: "an outing past midnight into June stays whole in May",
			photos: []*query.Entry{
				photo("a", "2025-05-31T23:00:00.000Z"),
				photo("b", "2025-06-01T01:00:00.000Z"),
			},
			want: []string{"2025-05: a b"},
		},
		{
			name: "a trip on most photos of an outing names its story",
			photos: []*query.Entry{
				photo("a", "2025-06-01T10:00:00.000Z", lisbon),
				photo("b", "2025-06-01T11:00:00.000Z", lisbon),
				photo("c", "2025-06-01T12:00:00.000Z"),
			},
			want: []string{lisbon + ": a b c"},
		},
		{
			name: "a trip without a name leaves the outing in its month",
			photos: []*query.Entry{
				photo("a", "2025-06-01T10:00:00.000Z", "journey/trip/ "),
			},
			want: []string{"2025-06: a"},
		},
		{
			name: "a journey of any kind and letter case is a trip",
			photos: []*query.Entry{
				photo("a", "2025-06-01T10:00:00.000Z", "Journey/holiday/Norway 2025"),
			},
			want: []string{"Journey/holiday/Norway 2025: a"},
		},
		{
			name: "a trip on half of the photos leaves the outing in its month",
			photos: []*query.Entry{
				photo("a", "2025-06-01T10:00:00.000Z", lisbon),
				photo("b", "2025-06-01T11:00:00.000Z"),
			},
			want: []string{"2025-06: a b"},
		},
		{
			name: "a trip over two months is one story beside the month",
			photos: []*query.Entry{
				photo("a", "2025-05-01T10:00:00.000Z"),
				photo("b", "2025-05-31T10:00:00.000Z", lisbon),
				photo("c", "2025-06-01T10:00:00.000Z", lisbon),
				photo("d", "2025-06-20T10:00:00.000Z"),
			},
			want: []string{"2025-05: a", lisbon + ": b | c", "2025-06: d"},
		},
		{
			name: "outings before and after a trip share the month story",
			photos: []*query.Entry{
				photo("a", "2025-06-01T10:00:00.000Z"),
				photo("b", "2025-06-10T10:00:00.000Z", lisbon),
				photo("c", "2025-06-20T10:00:00.000Z"),
			},
			want: []string{"2025-06: a | c", lisbon + ": b"},
		},
		{
			name: "photos taken at the same moment keep their order",
			photos: []*query.Entry{
				photo("b", "2025-05-01T10:00:00.000Z"),
				photo("a", "2025-05-01T10:00:00.000Z"),
			},
			want: []string{"2025-05: b a"},
		},
		{
			name: "undated photos come last, one story per folder by path",
			photos: []*query.Entry{
				photo("a", "2025-05-01T10:00:00.000Z"),
				inFolder("scans", photo("b", "")),
				inFolder("old/film", photo("c", "")),
				inFolder("scans", photo("d", "")),
			},
			want: []string{"2025-05: a", "folder/old/film: c", "folder/scans: b d"},
		},
		{
			name: "a folder made for an event names the outings in it",
			photos: []*query.Entry{
				inFolder("2025/Anna's wedding", photo("a", "2025-05-03T10:00:00.000Z")),
				inFolder("2025/Anna's wedding", photo("b", "2025-05-04T10:00:00.000Z")),
				inFolder("2025/phone", photo("c", "2025-05-20T10:00:00.000Z")),
				inFolder("2025/phone", photo("d", "2025-07-20T10:00:00.000Z")),
				inFolder("2025/Anna's wedding", photo("e", "")),
			},
			want: []string{"folder/2025/Anna's wedding: a | b | e", "2025-05: c", "2025-07: d"},
		},
		{
			name: "a folder named by a number alone names nothing",
			photos: []*query.Entry{
				inFolder("2025/05-04", photo("a", "2025-05-04T10:00:00.000Z")),
				photo("b", "2025-05-05T10:00:00.000Z"),
			},
			want: []string{"2025-05: a | b"},
		},
		{
			name: "a trip wins over a folder, and half a folder names nothing",
			photos: []*query.Entry{
				inFolder("party", photo("a", "2025-06-01T10:00:00.000Z", lisbon)),
				inFolder("party", photo("b", "2025-06-10T10:00:00.000Z")),
				inFolder("other", photo("c", "2025-06-10T11:00:00.000Z")),
			},
			want: []string{lisbon + ": a", "2025-06: b c"},
		},
		{
			name: "an unreadable or impossible date counts as none",
			photos: []*query.Entry{
				inFolder("scans", photo("a", "0999-05-01T10:00:00.000Z")),
				inFolder("scans", photo("b", "last summer")),
			},
			want: []string{"folder/scans: a b"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var got []string
			for _, story := range Build(test.photos, func(string) bool { return true }) {
				episodes := make([]string, len(story.Episodes))
				for index, episode := range story.Episodes {
					episodes[index] = idsOf(episode)
				}
				got = append(got, story.Key+": "+strings.Join(episodes, " | "))
			}
			if !slices.Equal(got, test.want) {
				t.Errorf("Build() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestPictures(t *testing.T) {
	tests := []struct {
		name    string
		episode []*query.Entry
		scores  map[string]float64
		want    string
	}{
		{
			name: "a burst shows one picture",
			episode: []*query.Entry{
				photo("a", "2025-05-01T10:00:00.000Z"),
				photo("b", "2025-05-01T10:00:01.000Z"),
				photo("c", "2025-05-01T10:00:02.000Z"),
				photo("d", "2025-05-01T10:00:03.000Z"),
				photo("e", "2025-05-01T10:00:04.000Z"),
			},
			want: "a",
		},
		{
			name: "a long outing shows the middle photo of each quarter",
			episode: []*query.Entry{
				photo("a", "2025-05-01T10:00:00.000Z"),
				photo("b", "2025-05-01T10:10:00.000Z"),
				photo("c", "2025-05-01T10:20:00.000Z"),
				photo("d", "2025-05-01T11:10:00.000Z"),
				photo("e", "2025-05-01T12:10:00.000Z"),
				photo("f", "2025-05-01T13:10:00.000Z"),
				photo("g", "2025-05-01T14:00:00.000Z"),
			},
			want: "b d e g",
		},
		{
			name: "a favourite is shown instead of the middle photo",
			episode: []*query.Entry{
				photo("a", "2025-05-01T10:00:00.000Z", "Favorite"),
				photo("b", "2025-05-01T10:05:00.000Z"),
				photo("c", "2025-05-01T10:10:00.000Z"),
				photo("d", "2025-05-01T14:00:00.000Z"),
			},
			want: "a d",
		},
		{
			name: "the best score of a quarter is shown instead of the middle photo",
			episode: []*query.Entry{
				photo("a", "2025-05-01T10:00:00.000Z"),
				photo("b", "2025-05-01T10:05:00.000Z"),
				photo("c", "2025-05-01T10:10:00.000Z"),
				photo("d", "2025-05-01T14:00:00.000Z"),
			},
			scores: map[string]float64{"a": 4, "b": 5, "c": 6},
			want:   "c d",
		},
		{
			name: "a favourite is shown instead of a better score",
			episode: []*query.Entry{
				photo("a", "2025-05-01T10:00:00.000Z", "favorite"),
				photo("b", "2025-05-01T10:05:00.000Z"),
				photo("c", "2025-05-01T14:00:00.000Z"),
			},
			scores: map[string]float64{"a": 4, "b": 6},
			want:   "a c",
		},
		{
			name: "equal scores show the middle photo",
			episode: []*query.Entry{
				photo("a", "2025-05-01T10:00:00.000Z"),
				photo("b", "2025-05-01T10:05:00.000Z"),
				photo("c", "2025-05-01T10:10:00.000Z"),
				photo("d", "2025-05-01T14:00:00.000Z"),
			},
			scores: map[string]float64{"a": 5, "b": 5, "c": 5},
			want:   "b d",
		},
		{
			name: "a quarter too close to the picture before shows nothing",
			episode: []*query.Entry{
				photo("a", "2025-05-01T10:00:00.000Z"),
				photo("b", "2025-05-01T10:01:00.000Z"),
				photo("c", "2025-05-01T10:04:00.000Z"),
			},
			want: "a c",
		},
		{
			name: "a photo without a preview is never shown",
			episode: []*query.Entry{
				photo("a", "2025-05-01T10:00:00.000Z"),
				withoutPreview(photo("b", "2025-05-01T12:00:00.000Z", "favorite")),
				photo("c", "2025-05-01T14:00:00.000Z"),
			},
			want: "a c",
		},
		{
			name: "a clip without a still image is never shown",
			episode: []*query.Entry{
				photo("a", "2025-05-01T10:00:00.000Z"),
				clip(photo("b", "2025-05-01T12:00:00.000Z", "favorite")),
			},
			want: "a",
		},
		{
			name: "an outing without any preview still shows a photo",
			episode: []*query.Entry{
				withoutPreview(photo("a", "2025-05-01T10:00:00.000Z")),
			},
			want: "a",
		},
		{
			name:    "an undated folder shows one picture",
			episode: []*query.Entry{photo("a", ""), photo("b", ""), photo("c", "")},
			want:    "b",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			score := func(entry *query.Entry) float64 {
				id, _ := entry.Fields["id"].(string)
				return test.scores[id]
			}
			if got := idsOf(Pictures(test.episode, score)); got != test.want {
				t.Errorf("Pictures() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestTitle(t *testing.T) {
	tests := []struct{ name, key, want string }{
		{"a month story is titled by month and year", "2025-05", "May 2025"},
		{"a trip is titled by its name", "journey/trip/Lisbon June 2025", "Lisbon June 2025"},
		{"a journey of any kind is titled by its name", "Journey/holiday/Norway 2025", "Norway 2025"},
		{"a folder is titled by its path", "folder/old/film", "old/film"},
		{"undated photos outside any folder have a title", "folder/", "Without a date"},
		{"a key typed by hand is shown as typed", "holiday", "holiday"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := Title(test.key); got != test.want {
				t.Errorf("Title(%q) = %q, want %q", test.key, got, test.want)
			}
		})
	}
}
