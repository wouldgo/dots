// Package satellite fetches cloud-free satellite pictures: EOxCloudless 2016
// by EOX IT Services GmbH (contains modified Copernicus Sentinel data 2016),
// CC BY 4.0, https://cloudless.eox.at
package satellite

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
)

// Width and Height are the size of every picture, the wallpapers' 16:9.
const (
	Width  = 2560
	Height = 1440
)

const (
	wmsEndpoint = "https://tiles.maps.eox.at/wms"
	kmPerDegree = 111.32 // along a meridian, and along the equator
)

// Area is lon_min, lat_min, lon_max, lat_max in degrees, as WMS 1.1.1 orders
// a bbox in EPSG:4326.
type Area struct{ LonMin, LatMin, LonMax, LatMax float64 }

// Around returns the Width:Height area centered on lat, lon, widthKm across.
// Degrees of longitude shrink with latitude; far from the poles only.
func Around(lat, lon, widthKm float64) Area {
	halfLon := widthKm / (kmPerDegree * math.Cos(lat*math.Pi/180)) / 2
	halfLat := widthKm * Height / Width / kmPerDegree / 2
	return Area{lon - halfLon, lat - halfLat, lon + halfLon, lat + halfLat}
}

// URL asks for a JPEG of exactly Width x Height pixels.
func URL(a Area) string {
	q := url.Values{}
	q.Set("service", "WMS")
	q.Set("request", "GetMap")
	q.Set("version", "1.1.1")
	q.Set("layers", "s2cloudless")
	q.Set("srs", "EPSG:4326")
	q.Set("format", "image/jpeg")
	q.Set("width", fmt.Sprint(Width))
	q.Set("height", fmt.Sprint(Height))
	q.Set("bbox", fmt.Sprintf("%.4f,%.4f,%.4f,%.4f", a.LonMin, a.LatMin, a.LonMax, a.LatMax))
	return wmsEndpoint + "?" + q.Encode()
}

// Fetch never overwrites path and never leaves a partial file there.
// Only https URLs are accepted.
func Fetch(ctx context.Context, client *http.Client, rawURL, path string) (err error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	if u.Scheme != "https" {
		return fmt.Errorf("refusing %s: https only", u.Scheme)
	}
	switch _, err := os.Stat(path); {
	case err == nil:
		return fmt.Errorf("%s exists, delete it to fetch again", path)
	case !errors.Is(err, os.ErrNotExist):
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", u.Host, resp.Status)
	}
	return saveNew(path, resp.Body)
}

// saveNew fails if path exists. The content lands in a temporary file beside
// path, linked to it only when complete.
func saveNew(path string, content io.Reader) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".fetch-*")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, removeIfExists(tmp.Name())) }()
	if _, err := io.Copy(tmp, content); err != nil {
		return errors.Join(err, tmp.Close())
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// Link, not Rename: Rename would replace a path that appeared meanwhile
	return os.Link(tmp.Name(), path)
}

// removeIfExists counts an absent path as removed.
func removeIfExists(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
