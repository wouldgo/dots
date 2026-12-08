// wallpapers builds the workspace wallpapers; the Makefile drives it.
//
//	wallpapers fetch <lat> <lon> <width_km> <out.jpg>
//	wallpapers recolor <in.jpg> <out.jpg|out.png> <strength>
package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"wallpapers/internal/recolor"
	"wallpapers/internal/satellite"
)

const (
	fetchTimeout = 2 * time.Minute
	jpegQuality  = 90 // a tenth of the PNG size, the same look
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("wallpapers: ")
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "fetch":
		err = fetch(os.Args[2:])
	case "recolor":
		err = recolorFile(os.Args[2:])
	default:
		usage()
	}
	if err != nil {
		log.Fatal(err)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: wallpapers fetch <lat> <lon> <width_km> <out.jpg>")
	fmt.Fprintln(os.Stderr, "       wallpapers recolor <in.jpg> <out.jpg|out.png> <strength>")
	os.Exit(2)
}

func fetch(args []string) error {
	if len(args) != 4 {
		usage()
	}
	var nums [3]float64
	for i, a := range args[:3] {
		v, err := strconv.ParseFloat(a, 64)
		if err != nil {
			return fmt.Errorf("%q is not a number", a)
		}
		nums[i] = v
	}
	ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
	defer cancel()
	area := satellite.Around(nums[0], nums[1], nums[2])
	return satellite.Fetch(ctx, http.DefaultClient, satellite.URL(area), args[3])
}

func recolorFile(args []string) error {
	if len(args) != 3 {
		usage()
	}
	strength, err := strconv.ParseFloat(args[2], 64)
	if err != nil || strength < 0 || strength > 1 {
		return fmt.Errorf("strength must be between 0 and 1, got %q", args[2])
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("%s: %w", args[0], err)
	}
	out, err := recolor.Recolor(src, strength)
	if err != nil {
		return err
	}
	return save(args[1], out)
}

// save picks the format from the extension.
func save(path string, img image.Image) error {
	var buf bytes.Buffer
	var err error
	switch ext := filepath.Ext(path); ext {
	case ".jpg", ".jpeg":
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: jpegQuality})
	case ".png":
		err = png.Encode(&buf, img)
	default:
		return fmt.Errorf("%s: unknown format %q", path, ext)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
