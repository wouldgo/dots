package scene

import (
	"testing"
	"unicode/utf8"
)

func TestDotsFitTheLine(t *testing.T) {
	for _, tc := range []struct{ runes, cols, want int }{
		{3, 80, 5},                // one space between dots
		{1000, 80, 2*maxDots - 1}, // long password
		{1000, 10, 9}, {5, 9, 9},  // narrow screen
	} {
		if got := utf8.RuneCountInString(dots(tc.runes, tc.cols)); got != tc.want {
			t.Errorf("dots(%d, %d) is %d wide, want %d", tc.runes, tc.cols, got, tc.want)
		}
	}
}
