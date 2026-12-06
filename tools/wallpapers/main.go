// Wallpaper pictures in the gruvbox dark palette, 2560x1440 PNG; build.sh
// saves them as JPEG. Standard library only.
//
//	wallpapers function <name> <ramp> <out.png>
//	    name: mandelbrot, clifford, lorenz, harmonograph
//	    ramp: three palette colors, faintest to brightest, e.g. red,orange_b,yellow_b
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
	"strings"
)

const (
	W = 2560
	H = 1440
)

var functions = map[string]func() field{
	"mandelbrot":   mandelbrot,
	"clifford":     clifford,
	"lorenz":       lorenz,
	"harmonograph": harmonograph,
}

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "function":
		if len(os.Args) != 5 {
			usage()
		}
		function, ok := functions[os.Args[2]]
		if !ok {
			log.Fatalf("unknown function %q", os.Args[2])
		}
		ramp := strings.Split(os.Args[3], ",")
		if len(ramp) != 3 {
			log.Fatalf("ramp needs three colors, got %q", os.Args[3])
		}
		save(os.Args[4], colorize(function(), ramp))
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
	fmt.Fprintln(os.Stderr, "usage: wallpapers function <name> <ramp> <out.png>")
	fmt.Fprintln(os.Stderr, "       wallpapers recolor <in.jpg> <out.png> <strength>")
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
