package extractor

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/atomicfile"
)

const geoNamesRadius = 25.0

// geoNamesURL is the directory the extract is downloaded from; tests replace it.
var geoNamesURL = "https://download.geonames.org/export/dump"

var geoNamesClient = &http.Client{Timeout: 5 * time.Minute}

type geoPlace struct {
	city      string
	weight    float64
	state     string
	country   string
	latitude  float64
	longitude float64
}

type geoCell struct{ latitude, longitude int }

type geoPlaces map[geoCell][]geoPlace

type geoAddress struct {
	Country string `json:"country,omitempty"`
	State   string `json:"state,omitempty"`
	City    string `json:"city"`
}

type geoArtifact struct {
	AddressType string     `json:"addresstype"`
	Address     geoAddress `json:"address"`
}

func readGeoNames(dir string) (geoPlaces, error) {
	countries := map[string]string{}
	err := readGeoNamesRows(filepath.Join(dir, "countryInfo.txt"), 5, func(row []string) error {
		countries[row[0]] = strings.Clone(row[4])
		return nil
	})
	if err != nil {
		return nil, err
	}
	states := map[string]string{}
	err = readGeoNamesRows(filepath.Join(dir, "admin1CodesASCII.txt"), 2, func(row []string) error {
		states[row[0]] = strings.Clone(row[1])
		return nil
	})
	if err != nil {
		return nil, err
	}
	places := geoPlaces{}
	err = readGeoNamesRows(filepath.Join(dir, "cities500.txt"), 15, func(row []string) error {
		latitude, err := strconv.ParseFloat(row[4], 64)
		if err != nil {
			return err
		}
		longitude, err := strconv.ParseFloat(row[5], 64)
		if err != nil {
			return err
		}
		if row[7] == "PPLX" {
			return nil
		}
		population, _ := strconv.ParseFloat(row[14], 64)
		population = max(population, 1)
		cell := geoCell{int(math.Floor(latitude)), int(math.Floor(longitude))}
		places[cell] = append(places[cell], geoPlace{
			city:      strings.Clone(row[1]),
			weight:    population,
			state:     states[row[8]+"."+row[10]],
			country:   countries[row[8]],
			latitude:  latitude,
			longitude: longitude,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return places, nil
}

func readGeoNamesRows(path string, columns int, add func(row []string) error) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 1<<20), 1<<20)
	for number := 1; scanner.Scan(); number++ {
		line := scanner.Text()
		if strings.HasPrefix(line, "#") {
			continue
		}
		row := strings.Split(line, "\t")
		if len(row) < columns {
			return fmt.Errorf("%s:%d: want %d columns, have %d", path, number, columns, len(row))
		}
		if err := add(row); err != nil {
			return fmt.Errorf("%s:%d: %w", path, number, err)
		}
	}
	return scanner.Err()
}

// best returns the place within the radius with the highest population per
// squared distance, so a city outranks its districts.
func (places geoPlaces) best(latitude, longitude float64) (geoPlace, bool) {
	cell := geoCell{int(math.Floor(latitude)), int(math.Floor(longitude))}
	var best geoPlace
	found := false
	bestScore := 0.0
	for dLatitude := -1; dLatitude <= 1; dLatitude++ {
		for dLongitude := -1; dLongitude <= 1; dLongitude++ {
			neighbour := geoCell{cell.latitude + dLatitude, cell.longitude + dLongitude}
			for _, place := range places[neighbour] {
				distance := distanceKm(latitude, longitude, place.latitude, place.longitude)
				score := place.weight / ((distance + 1) * (distance + 1))
				if distance <= geoNamesRadius && score > bestScore {
					best, found, bestScore = place, true, score
				}
			}
		}
	}
	return best, found
}

func distanceKm(latitude1, longitude1, latitude2, longitude2 float64) float64 {
	const earthRadius = 6371.0088
	phi1 := latitude1 * math.Pi / 180
	phi2 := latitude2 * math.Pi / 180
	dPhi := phi2 - phi1
	dLambda := (longitude2 - longitude1) * math.Pi / 180
	a := math.Sin(dPhi/2)*math.Sin(dPhi/2) +
		math.Cos(phi1)*math.Cos(phi2)*math.Sin(dLambda/2)*math.Sin(dLambda/2)
	return 2 * earthRadius * math.Asin(math.Sqrt(a))
}

// ensureGeoNames downloads the files of the extract that dir lacks.
func ensureGeoNames(ctx context.Context, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, name := range []string{"cities500.txt", "admin1CodesASCII.txt", "countryInfo.txt"} {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			continue
		}
		if err := downloadGeoNames(ctx, name, path); err != nil {
			return fmt.Errorf("download GeoNames %s: %w", name, err)
		}
	}
	return nil
}

func downloadGeoNames(ctx context.Context, name, path string) error {
	remote := name
	if name == "cities500.txt" {
		remote = "cities500.zip"
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, geoNamesURL+"/"+remote, nil)
	if err != nil {
		return err
	}
	response, err := geoNamesClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close() //nolint:errcheck // body read; close error unactionable
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", request.URL, response.Status)
	}
	var content io.Reader = response.Body
	if remote != name {
		body, err := io.ReadAll(response.Body)
		if err != nil {
			return err
		}
		archive, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
		if err != nil {
			return err
		}
		file, err := archive.Open(name)
		if err != nil {
			return err
		}
		defer file.Close() //nolint:errcheck // read-only; close error unactionable
		content = file
	}
	return writeAtomic(path, content)
}

func writeAtomic(path string, content io.Reader) error {
	temporary, err := atomicfile.Create(path, ".geonames-")
	if err != nil {
		return err
	}
	_, err = io.Copy(temporary, content)
	if err = errors.Join(err, temporary.Close()); err == nil {
		err = os.Rename(temporary.Name(), path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(temporary.Name()))
	}
	return nil
}
