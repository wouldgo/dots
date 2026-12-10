package render

/*
#cgo pkg-config: fontconfig
#include <stdlib.h>
#include <string.h>
#include <strings.h>
#include <fontconfig/fontconfig.h>

// find_font returns NULL when no installed font has exactly this family,
// case aside: fontconfig always matches something, so its pick is checked.
// The caller frees the path.
static char *find_font(const char *family, int *index) {
	if (!FcInit())
		return NULL;
	FcPattern *pat = FcPatternCreate();
	FcPatternAddString(pat, FC_FAMILY, (const FcChar8 *)family);
	FcConfigSubstitute(NULL, pat, FcMatchPattern);
	FcDefaultSubstitute(pat);
	FcResult res;
	FcPattern *match = FcFontMatch(NULL, pat, &res);
	FcPatternDestroy(pat);
	if (match == NULL)
		return NULL;

	int found = 0;
	FcChar8 *name;
	for (int i = 0; FcPatternGetString(match, FC_FAMILY, i, &name) == FcResultMatch; i++) {
		if (strcasecmp((const char *)name, family) == 0) {
			found = 1;
			break;
		}
	}
	char *path = NULL;
	FcChar8 *file;
	if (found && FcPatternGetString(match, FC_FILE, 0, &file) == FcResultMatch) {
		path = strdup((const char *)file);
		if (FcPatternGetInteger(match, FC_INDEX, 0, index) != FcResultMatch)
			*index = 0;
	}
	FcPatternDestroy(match);
	return path;
}
*/
import "C"

import (
	"fmt"
	"image"
	"math"
	"os"
	"unsafe"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// LoadFont panics when family is not installed: a lock screen must not
// start with a fallback font the user never chose.
func LoadFont(family string) *sfnt.Font {
	cFamily := C.CString(family)
	defer C.free(unsafe.Pointer(cFamily))
	var index C.int
	cPath := C.find_font(cFamily, &index)
	if cPath == nil {
		panic(fmt.Sprintf("font %q is not installed (fc-list : family)", family))
	}
	path := C.GoString(cPath)
	C.free(unsafe.Pointer(cPath))

	data, err := os.ReadFile(path)
	if err != nil {
		panic(fmt.Sprintf("font %q: %v", family, err))
	}
	coll, err := opentype.ParseCollection(data)
	if err != nil {
		panic(fmt.Sprintf("font %q (%s): %v", family, path, err))
	}
	f, err := coll.Font(int(index))
	if err != nil {
		panic(fmt.Sprintf("font %q (%s): %v", family, path, err))
	}
	return f
}

// Glyphs cells are sized by 'M', so the font must be monospace for glyphs
// to fit.
type Glyphs struct {
	face     font.Face
	CellW    int
	CellH    int
	ascent   int
	cache    map[rune]*image.Alpha
	fallback rune
}

// NewGlyphs takes px in buffer pixels, output scale included. It panics on a
// font it cannot size.
func NewGlyphs(f *sfnt.Font, px float64) *Glyphs {
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: px, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		panic(fmt.Sprintf("font face: %v", err))
	}
	m := face.Metrics()
	adv, ok := face.GlyphAdvance('M')
	if !ok {
		panic("font has no 'M': not a usable monospace font")
	}
	g := &Glyphs{
		face:     face,
		CellW:    int(math.Ceil(float64(adv) / 64)),
		CellH:    (m.Ascent + m.Descent).Ceil(),
		ascent:   m.Ascent.Ceil(),
		cache:    map[rune]*image.Alpha{},
		fallback: '?',
	}
	return g
}

// Mask is clipped to the cell; a rune the font lacks draws as fallback.
func (g *Glyphs) Mask(r rune) *image.Alpha {
	if m, ok := g.cache[r]; ok {
		return m
	}
	cell := image.NewAlpha(image.Rect(0, 0, g.CellW, g.CellH))
	dot := fixed.P(0, g.ascent)
	dr, mask, mp, _, ok := g.face.Glyph(dot, r)
	if !ok && r != g.fallback {
		m := g.Mask(g.fallback)
		g.cache[r] = m
		return m
	}
	if ok {
		for y := dr.Min.Y; y < dr.Max.Y; y++ {
			for x := dr.Min.X; x < dr.Max.X; x++ {
				if x < 0 || y < 0 || x >= g.CellW || y >= g.CellH {
					continue
				}
				_, _, _, a := mask.At(mp.X+x-dr.Min.X, mp.Y+y-dr.Min.Y).RGBA()
				cell.Pix[y*cell.Stride+x] = uint8(a >> 8)
			}
		}
	}
	g.cache[r] = cell
	return cell
}
