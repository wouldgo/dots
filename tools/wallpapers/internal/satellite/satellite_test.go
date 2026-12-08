package satellite

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
)

func TestAroundIsCenteredWithThePictureAspect(t *testing.T) {
	const lat, lon, km = 45.89, 11.04, 25.0
	a := Around(lat, lon, km)
	if math.Abs((a.LonMin+a.LonMax)/2-lon) > 1e-9 || math.Abs((a.LatMin+a.LatMax)/2-lat) > 1e-9 {
		t.Fatalf("not centered: %+v", a)
	}
	widthKm := (a.LonMax - a.LonMin) * kmPerDegree * math.Cos(lat*math.Pi/180)
	heightKm := (a.LatMax - a.LatMin) * kmPerDegree
	if math.Abs(widthKm-km) > 1e-9 || math.Abs(heightKm/widthKm-float64(Height)/Width) > 1e-9 {
		t.Fatalf("%v x %v km", widthKm, heightKm)
	}
}

func TestURLAsksForTheAreaAtPictureSize(t *testing.T) {
	u, err := url.Parse(URL(Area{10.1, 42.2, 10.3, 42.4}))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Scheme != "https" || q.Get("bbox") != "10.1000,42.2000,10.3000,42.4000" ||
		q.Get("width") != strconv.Itoa(Width) || q.Get("height") != strconv.Itoa(Height) {
		t.Fatalf("%s", u)
	}
}

func TestFetch(t *testing.T) {
	var hits counter
	srv := httptest.NewTLSServer(&hits)
	defer srv.Close()
	plain := httptest.NewServer(&hits)
	defer plain.Close()

	cases := []struct {
		name     string
		url      string
		existing string // content already at path, "" for none
		want     string // content at path afterwards, "" for none
		requests int64  // reaching a server
		fails    bool
	}{
		{"new download", srv.URL + "/ok", "", "picture", 1, false},
		{"server error", srv.URL + "/missing", "", "", 1, true},
		{"already cached", srv.URL + "/ok", "old", "old", 0, true},
		{"plain http", plain.URL + "/ok", "", "", 0, true},
	}
	for _, tc := range cases {
		hits.n.Store(0)
		dir := t.TempDir()
		path := filepath.Join(dir, "place.jpg")
		if tc.existing != "" {
			if err := os.WriteFile(path, []byte(tc.existing), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		err := Fetch(context.Background(), srv.Client(), tc.url, path)
		if (err != nil) != tc.fails {
			t.Errorf("%s: err %v", tc.name, err)
		}
		if n := hits.n.Load(); n != tc.requests {
			t.Errorf("%s: %d requests, want %d", tc.name, n, tc.requests)
		}
		got, readErr := os.ReadFile(path)
		if tc.want == "" && readErr == nil || tc.want != "" && string(got) != tc.want {
			t.Errorf("%s: path holds %q (%v)", tc.name, got, readErr)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) > 1 {
			t.Errorf("%s: left %d files behind", tc.name, len(entries))
		}
	}
}

// counter serves "picture" at /ok and 404 elsewhere, counting requests.
type counter struct{ n atomic.Int64 }

func (c *counter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.n.Add(1)
	if r.URL.Path != "/ok" {
		http.NotFound(w, r)
		return
	}
	if _, err := w.Write([]byte("picture")); err != nil {
		panic(err)
	}
}
