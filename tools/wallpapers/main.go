// Wallpaper pictures in the gruvbox dark palette, PNG; build.sh saves them
// as JPEG. Standard library only.
//
//	wallpapers recolor <in.jpg> <out.png> <strength>
//	    strength: 0..1, how much gruvbox over the original colors
package main

import (
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"strconv"
)

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "recolor":
		if len(os.Args) != 5 {
			usage()
		}
		strength, err := strconv.ParseFloat(os.Args[4], 64)
		if err != nil || strength < 0 || strength > 1 {
			log.Fatalf("strength must be between 0 and 1, got %q", os.Args[4])
		}
		save(os.Args[3], recolor(load(os.Args[2]), strength))
	default:
		usage()
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: wallpapers recolor <in.jpg> <out.png> <strength>")
	os.Exit(2)
}

func load(path string) image.Image {
	f, err := os.Open(path)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		log.Fatalf("%s: %v", path, err)
	}
	return img
}

func save(path string, img image.Image) {
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		log.Fatalf("%s: %v", path, err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}
