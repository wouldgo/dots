package shatter

import (
	"bytes"
	"testing"

	"glyphlock/internal/figure"
	_ "glyphlock/internal/figure/solids"
	"glyphlock/internal/render"
	"glyphlock/internal/scene"
	"glyphlock/internal/theme"
)

// testFont must be installed where the tests run; it is the -font default.
const testFont = "JetBrainsMono Nerd Font Mono"

// Not a multiple of the cell, so some cells stick out.
const testW, testH = 645, 363

func newFrame() *render.Frame {
	return render.NewFrame(make([]byte, testW*testH*render.BytesPerPixel), testW, testH)
}

// lockScreen returns a shatter and the pixels the lock screen had.
func lockScreen(t *testing.T) (*Shatter, *render.Frame) {
	t.Helper()
	colors := theme.Default()
	fig, _, err := figure.New("cube")
	if err != nil {
		t.Fatal(err)
	}
	s := scene.NewScreen(testW, testH, scene.NewGlyphs(render.LoadFont(testFont), 16), &colors)
	s.Draw(fig, scene.Status{Typed: 3})
	before := newFrame()
	s.Paint(before)
	return New(s), before
}

func TestTheAnimationGoesFromTheIntactLockScreenToNothing(t *testing.T) {
	s, before := lockScreen(t)
	f := newFrame()
	b := s.NewBuffer(f)
	s.Paint(b, 0)
	if !bytes.Equal(f.Pix, before.Pix) {
		t.Error("the first frame differs from the lock screen")
	}
	s.Paint(b, s.Duration()/2)
	s.Paint(b, s.Duration())
	if !bytes.Equal(f.Pix, make([]byte, len(f.Pix))) {
		t.Error("something is left over the session at the end")
	}
}

// The compositor keeps what it showed outside the damage, whatever buffer
// that came from.
func TestDamageCoversEveryChangeBetweenAlternatingBuffers(t *testing.T) {
	s, _ := lockScreen(t)
	frames := [2]*render.Frame{newFrame(), newFrame()}
	buffers := [2]*Buffer{s.NewBuffer(frames[0]), s.NewBuffer(frames[1])}
	shown := newFrame()
	shown.Copy(shown.Bounds(), frames[0])
	for i := 0; float64(i)/60 < s.Duration(); i++ {
		at := float64(i) / 60
		f := frames[i%2]
		shown.Copy(s.Paint(buffers[i%2], at), f)
		if !bytes.Equal(shown.Pix, f.Pix) {
			t.Fatalf("at %.2fs a change is outside the damage", at)
		}
	}
}

func TestPiecesBlendWithTheSessionBehind(t *testing.T) {
	s, _ := lockScreen(t)
	f := newFrame()
	s.Paint(s.NewBuffer(f), s.Duration()/2)
	translucent := false
	for i := 0; i < len(f.Pix); i += render.BytesPerPixel {
		a := f.Pix[i+3]
		if f.Pix[i] > a || f.Pix[i+1] > a || f.Pix[i+2] > a {
			t.Fatalf("pixel %d is not premultiplied: %v", i/render.BytesPerPixel, f.Pix[i:i+render.BytesPerPixel])
		}
		translucent = translucent || (a > 0 && a < 255)
	}
	if !translucent {
		t.Fatal("no glyph has soft edges")
	}
}
