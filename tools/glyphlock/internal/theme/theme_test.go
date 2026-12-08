package theme

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadTheme(t *testing.T) {
	dir := t.TempDir()
	partial := Default()
	partial.Edge = Hex(0x112233)
	partial.Wrong = Hex(0xaabbcc)

	cases := []struct {
		name     string
		path     string
		required bool
		want     Theme
		fails    bool
	}{
		{"absent default file", filepath.Join(dir, "none.toml"), false, Default(), false},
		{"absent required file", filepath.Join(dir, "none.toml"), true, Theme{}, true},
		{"empty file", writeFile(t, dir, "empty.toml", ""), true, Default(), false},
		{"partial override", writeFile(t, dir, "partial.toml", "[colors]\nedge = \"#112233\"\nwrong = \"0xAABBCC\"\n"), true, partial, false},
		{"unknown color", writeFile(t, dir, "color.toml", "[colors]\nshadow = \"#000000\"\n"), true, Theme{}, true},
		{"unknown section", writeFile(t, dir, "section.toml", "[font]\nsize = 3\n"), true, Theme{}, true},
		{"bad value", writeFile(t, dir, "bad.toml", "[colors]\nedge = \"#12345\"\n"), true, Theme{}, true},
		{"broken toml", writeFile(t, dir, "broken.toml", "[colors\n"), true, Theme{}, true},
	}
	for _, tc := range cases {
		got, err := Load(tc.path, tc.required)
		if (err != nil) != tc.fails {
			t.Errorf("%s: err %v", tc.name, err)
			continue
		}
		if !tc.fails && got != tc.want {
			t.Errorf("%s: got %+v", tc.name, got)
		}
	}
}

func TestParseColor(t *testing.T) {
	cases := []struct {
		in    string
		want  uint32
		fails bool
	}{
		{"#fabd2f", 0xfabd2f, false},
		{"0xFABD2F", 0xfabd2f, false},
		{"fabd2f", 0, true},
		{"#0xfabd2f", 0, true},
		{"#fabd2", 0, true},
		{"#fabd2g", 0, true},
	}
	for _, tc := range cases {
		got, err := parseColor(tc.in)
		if (err != nil) != tc.fails || (!tc.fails && got != Hex(tc.want)) {
			t.Errorf("parseColor(%q) = %v, %v", tc.in, got, err)
		}
	}
}

func TestMixClampsT(t *testing.T) {
	a, b := Hex(0x000000), Hex(0xffffff)
	if Mix(a, b, -1) != a || Mix(a, b, 2) != b {
		t.Fatal("t outside 0..1 was not clamped")
	}
}

func writeFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}
