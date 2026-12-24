package journeys

import (
	"math"
	"reflect"
	"strconv"
	"testing"
	"time"
)

const (
	homeLatitude  = 50.025
	homeLongitude = 14.425
)

var trip = time.Date(2024, time.June, 10, 0, 0, 0, 0, time.UTC)

func homePhotos() []Photo {
	var photos []Photo
	for day := range 10 {
		photos = append(photos, Photo{
			ID:      "home" + strconv.Itoa(day),
			Date:    time.Date(2024, time.May, day+1, 9, 0, 0, 0, time.UTC),
			Located: true, Latitude: homeLatitude, Longitude: homeLongitude,
		})
	}
	return photos
}

func abroad(id string, hours int) Photo {
	return Photo{
		ID: id, Date: trip.Add(time.Duration(hours) * time.Hour),
		Located: true, Latitude: 38.72, Longitude: -9.14,
	}
}

func offset(id string, hours int, latitude float64) Photo {
	return Photo{
		ID: id, Date: trip.Add(time.Duration(hours) * time.Hour),
		Located: true, Latitude: homeLatitude + latitude, Longitude: homeLongitude,
	}
}

func unlocated(id string, hours int) Photo {
	return Photo{ID: id, Date: trip.Add(time.Duration(hours) * time.Hour)}
}

func days(count int, latitude, longitude float64) []Photo {
	var photos []Photo
	for day := range count {
		photos = append(photos, Photo{
			ID:      strconv.FormatFloat(latitude, 'f', -1, 64) + "/" + strconv.Itoa(day),
			Date:    time.Date(2024, time.January, day+1, 12, 0, 0, 0, time.UTC),
			Located: true, Latitude: latitude, Longitude: longitude,
		})
	}
	return photos
}

func idsOf(journeys []Journey) [][]string {
	var ids [][]string
	for _, journey := range journeys {
		ids = append(ids, journey.IDs)
	}
	return ids
}

func TestHome(t *testing.T) {
	together := func(photos ...[]Photo) []Photo {
		var all []Photo
		for _, group := range photos {
			all = append(all, group...)
		}
		return all
	}
	tests := []struct {
		name                string
		photos              []Photo
		latitude, longitude float64
		found               bool
	}{
		{"most days wins", together(days(30, 50.025, 14.425), days(5, 38.72, -9.14)), 50.025, 14.425, true},
		{"days count, photos do not", together(days(10, 50.025, 14.425), days(2, 38.72, -9.14), days(2, 38.72, -9.14), days(2, 38.72, -9.14)), 50.025, 14.425, true},
		{"a tie picks the lower latitude", together(days(5, 50.025, 14.425), days(5, 38.72, -9.14)), 38.725, -9.125, true},
		{"a latitude tie picks the lower longitude", together(days(5, 50.025, 20.025), days(5, 50.025, 14.425)), 50.025, 14.425, true},
		{"no located photo", []Photo{{ID: "a", Date: trip}}, 0, 0, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			latitude, longitude, found := inferHome(test.photos)
			if found != test.found || math.Abs(latitude-test.latitude) > 1e-9 || math.Abs(longitude-test.longitude) > 1e-9 {
				t.Fatalf("inferHome = %v, %v, %v; want %v, %v, %v", latitude, longitude, found, test.latitude, test.longitude, test.found)
			}
		})
	}
}

func TestDeriveRuns(t *testing.T) {
	tests := []struct {
		name   string
		photos []Photo
		want   [][]string
	}{
		{"three away photos make one journey", []Photo{abroad("a", 0), abroad("b", 6), abroad("c", 12)}, [][]string{{"a", "b", "c"}}},
		{"a run 20 km out is home", []Photo{offset("a", 0, 0.18), offset("b", 6, 0.18), offset("c", 12, 0.18)}, nil},
		{"a run 40 km out is away", []Photo{offset("a", 0, 0.36), offset("b", 6, 0.36), offset("c", 12, 0.36)}, [][]string{{"a", "b", "c"}}},
		{
			"a home photo splits a run",
			[]Photo{abroad("a", 0), abroad("b", 6), offset("h", 12, 0), abroad("c", 18), abroad("d", 24), abroad("e", 30)},
			[][]string{{"c", "d", "e"}},
		},
		{
			"a gap over 72 h splits a run",
			[]Photo{abroad("a", 0), abroad("b", 6), abroad("c", 12), abroad("d", 85), abroad("e", 91), abroad("f", 97)},
			[][]string{{"a", "b", "c"}, {"d", "e", "f"}},
		},
		{
			"a gap of exactly 72 h keeps a run",
			[]Photo{abroad("a", 0), abroad("b", 6), abroad("c", 12), abroad("d", 84), abroad("e", 90), abroad("f", 96)},
			[][]string{{"a", "b", "c", "d", "e", "f"}},
		},
		{"two away photos are a stray", []Photo{abroad("a", 0), abroad("b", 6)}, nil},
		{
			"an unlocated photo inside is a member, one after the end is not",
			[]Photo{abroad("a", 0), unlocated("u", 3), abroad("b", 6), abroad("c", 12), unlocated("v", 15)},
			[][]string{{"a", "u", "b", "c"}},
		},
		{
			"an undated away photo takes no part",
			[]Photo{abroad("a", 0), abroad("b", 6), {ID: "c", Located: true, Latitude: 38.72, Longitude: -9.14}},
			nil,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := idsOf(Derive(append(homePhotos(), test.photos...), nil))
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("Derive = %v; want %v", got, test.want)
			}
		})
	}
}

func TestDeriveIgnoresInputOrder(t *testing.T) {
	photos := append(homePhotos(),
		abroad("a", 0), unlocated("u", 3), abroad("b", 6), abroad("c", 12),
		abroad("d", 85), abroad("e", 91), abroad("f", 97),
	)
	want := Derive(photos, nil)
	if len(want) != 2 {
		t.Fatalf("Derive found %d journeys; want 2", len(want))
	}
	reversed := make([]Photo, len(photos))
	for index, photo := range photos {
		reversed[len(photos)-1-index] = photo
	}
	if got := Derive(reversed, nil); !reflect.DeepEqual(got, want) {
		t.Fatalf("reversed Derive = %v; want %v", got, want)
	}
}

func TestTitle(t *testing.T) {
	at := func(city, state, country string, day int) Photo {
		return Photo{
			Date:    time.Date(2024, time.June, day, 12, 0, 0, 0, time.UTC),
			Located: true, City: city, State: state, Country: country,
		}
	}
	cities := func(names ...string) []Photo {
		var members []Photo
		for index, name := range names {
			members = append(members, at(name, "", "", index+1))
		}
		return members
	}
	offsetDate, err := time.Parse(time.RFC3339, "2024-06-30T23:30:00-02:00")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		members []Photo
		want    string
	}{
		{"most of the city", cities("Lisbon", "Lisbon", "Lisbon", "Porto", "Porto"), "Lisbon June 2024"},
		{"half is enough, a tie takes the smaller name", cities("Porto", "Lisbon", "Porto", "Lisbon"), "Lisbon June 2024"},
		{
			"falls back to the shared state",
			[]Photo{at("Lisbon", "A", "", 1), at("Porto", "A", "", 2), at("Faro", "B", "", 3)},
			"A June 2024",
		},
		{
			"falls back to the country",
			[]Photo{at("Lisbon", "A", "Portugal", 1), at("Porto", "B", "Portugal", 2), at("Faro", "C", "Portugal", 3)},
			"Portugal June 2024",
		},
		{"no address", cities("", "", ""), "June 2024"},
		{
			"only located members count",
			[]Photo{
				{Date: time.Date(2024, time.June, 1, 0, 0, 0, 0, time.UTC)},
				at("Lisbon", "", "", 2), at("Lisbon", "", "", 3),
				{Date: time.Date(2024, time.June, 4, 0, 0, 0, 0, time.UTC)},
				{Date: time.Date(2024, time.June, 5, 0, 0, 0, 0, time.UTC)},
			},
			"Lisbon June 2024",
		},
		{
			"two months",
			[]Photo{at("Lisbon", "", "", 29), {Date: time.Date(2024, time.July, 2, 12, 0, 0, 0, time.UTC), Located: true, City: "Lisbon"}},
			"Lisbon June to July 2024",
		},
		{
			"two years",
			[]Photo{
				{Date: time.Date(2024, time.December, 30, 12, 0, 0, 0, time.UTC)},
				{Date: time.Date(2025, time.January, 2, 12, 0, 0, 0, time.UTC)},
			},
			"December 2024 to January 2025",
		},
		{"the written offset decides the month", []Photo{{Date: offsetDate}}, "June 2024"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := title(test.members); got != test.want {
				t.Fatalf("title = %q; want %q", got, test.want)
			}
		})
	}

	photos := homePhotos()
	for _, photo := range []Photo{abroad("a", 0), abroad("b", 6), abroad("c", 12)} {
		photo.City = "Lisbon"
		photos = append(photos, photo)
	}
	got := Derive(photos, nil)
	if len(got) != 1 || got[0].Tag != "journey/trip/Lisbon June 2024" {
		t.Fatalf("Derive = %v; want one journey/trip/Lisbon June 2024", got)
	}
}
