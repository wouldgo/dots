// glyphlock: Wayland lock screen with a solid drawn in characters, spinning
// with inertia while the password is typed. Needs ext-session-lock-v1.
//
//	glyphlock [-f] [-figure NAME|random] [-font FAMILY] [-size PX]
//	          [-config FILE] [-pam SERVICE]
//	glyphlock -preview out.png [-preview-size WxH] [...]
//	glyphlock -list | -version
//
// Font, colors, figure and user are resolved before locking, so the screen
// never locks with something broken on it.
package main

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"log"
	"os"
	"os/exec"
	"os/user"
	"strings"
	"syscall"

	"golang.org/x/image/font/sfnt"

	"glyphlock/internal/figure"
	_ "glyphlock/internal/figure/solids" // registers cube, pyramid, d12
	"glyphlock/internal/lock"
	"glyphlock/internal/render"
	"glyphlock/internal/scene"
	"glyphlock/internal/theme"
	"glyphlock/internal/wayland"
)

// version is set at build time by the Makefile (-ldflags -X).
var version = "dev"

// readyEnv marks the child of -f; its value is the fd to report the lock on.
const (
	readyEnv = "GLYPHLOCK_READY_FD"
	readyFD  = 3 // first of exec.Cmd.ExtraFiles
)

// Preview motion: a few keys, then a fraction of a second of spin.
const (
	previewKeys  = 3
	previewSteps = 24
	previewStep  = 1.0 / 60
)

type options struct {
	daemon      bool
	figure      string
	family      string
	size        float64
	configPath  string
	pamService  string
	preview     string
	previewSize string
	list        bool
	version     bool
}

func parseFlags() options {
	var o options
	flag.BoolVar(&o.daemon, "f", false, "detach once locked, as swaylock -f (for swayidle)")
	flag.StringVar(&o.figure, "figure", figure.Random, "figure to draw, or "+figure.Random+" for any at each lock")
	flag.StringVar(&o.family, "font", "JetBrainsMono Nerd Font Mono", "monospace font family, as fc-list shows it")
	flag.Float64Var(&o.size, "size", 16, "font size in pixels at scale 1")
	flag.StringVar(&o.configPath, "config", "", "colors, TOML (default $XDG_CONFIG_HOME/glyphlock/glyphlock.toml)")
	flag.StringVar(&o.pamService, "pam", "swaylock", "PAM service in /etc/pam.d to check the password with")
	flag.StringVar(&o.preview, "preview", "", "draw one frame to this PNG and exit, without locking")
	flag.StringVar(&o.previewSize, "preview-size", "1280x720", "size of -preview, WxH")
	flag.BoolVar(&o.list, "list", false, "list the figures and exit")
	flag.BoolVar(&o.version, "version", false, "print the version and exit")
	flag.Parse()
	return o
}

func main() {
	log.SetFlags(0)
	log.SetPrefix("glyphlock: ")
	o := parseFlags()

	if o.version {
		fmt.Println(version)
		return
	}
	if o.list {
		fmt.Println(strings.Join(figure.Names(), "\n"))
		return
	}
	if o.size <= 0 {
		log.Fatalf("-size must be positive, got %v", o.size)
	}
	path, required, err := configPath(o.configPath)
	if err != nil {
		log.Fatal(err)
	}
	theme, err := theme.Load(path, required)
	if err != nil {
		log.Fatal(err)
	}
	fig, name, err := figure.New(o.figure)
	if err != nil {
		log.Fatal(err)
	}
	// loadFont panics on a missing family, by design
	font := render.LoadFont(o.family)

	if o.preview != "" {
		if err := writePreview(o, &theme, fig, font); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%s: %s\n", name, o.preview)
		return
	}

	u, err := user.Current()
	if err != nil {
		log.Fatalf("current user: %v", err)
	}
	if o.daemon && os.Getenv(readyEnv) == "" {
		os.Exit(detach())
	}

	cfg := lock.Config{
		Font:       font,
		Size:       o.size,
		Theme:      &theme,
		Figure:     fig,
		PAMService: o.pamService,
		User:       u.Username,
	}
	if os.Getenv(readyEnv) != "" {
		cfg.Ready = os.NewFile(readyFD, "ready")
	}
	c, err := wayland.Dial()
	if err != nil {
		log.Fatal(err)
	}
	l, err := lock.Connect(c, cfg)
	if err != nil {
		log.Fatal(err)
	}
	l.Lock()
	l.Run()
}

// configPath requires an explicitly given file; the default may be absent.
func configPath(flagValue string) (string, bool, error) {
	if flagValue != "" {
		return flagValue, true, nil
	}
	path, err := theme.DefaultPath()
	return path, false, err
}

func writePreview(o options, theme *theme.Theme, fig figure.Figure, font *sfnt.Font) error {
	var w, h int
	if _, err := fmt.Sscanf(o.previewSize, "%dx%d", &w, &h); err != nil || w <= 0 || h <= 0 {
		return fmt.Errorf("-preview-size must be WxH, got %q", o.previewSize)
	}
	img := renderPreview(font, o.size, theme, fig, w, h)
	f, err := os.Create(o.preview)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		return errors.Join(fmt.Errorf("%s: %w", o.preview, err), f.Close())
	}
	return f.Close()
}

// renderPreview draws one frame the way a lock surface would, without Wayland.
func renderPreview(font *sfnt.Font, size float64, theme *theme.Theme, fig figure.Figure, w, h int) image.Image {
	keys := make([]figure.Event, previewKeys)
	for i := range keys {
		keys[i] = figure.Typed
	}
	fig.Update(0, keys)
	for range previewSteps {
		fig.Update(previewStep, nil)
	}
	g := render.NewGlyphs(font, size)
	c := render.NewCanvas(w, h, g.CellW, g.CellH, theme)
	scene.Draw(c, fig, scene.Status{Typed: previewKeys})
	frame := render.NewFrame(make([]byte, w*h*4), w, h)
	frame.Paint(c, g)
	return frame.RGBA()
}

// detach returns 0 once the re-run child reports the lock, 1 if it dies
// first: swayidle's before-sleep waits on this exit.
func detach() int {
	self, err := os.Executable()
	if err != nil {
		log.Print(err)
		return 1
	}
	r, w, err := os.Pipe()
	if err != nil {
		log.Print(err)
		return 1
	}
	cmd := exec.Command(self, os.Args[1:]...)
	cmd.Env = append(os.Environ(), fmt.Sprintf("%s=%d", readyEnv, readyFD))
	cmd.ExtraFiles = []*os.File{w}
	cmd.Stderr = os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		log.Print(err)
		return 1
	}
	// Our copy of the write end must go, or a dead child never reads as EOF
	if err := w.Close(); err != nil {
		log.Print(err)
		return 1
	}
	var b [1]byte
	n, err := r.Read(b[:])
	if n == 1 {
		return 0
	}
	// EOF is the child dying before the lock, which it reported itself
	if err != nil && !errors.Is(err, io.EOF) {
		log.Print(err)
	}
	return 1
}
