# wallpapers

The workspace wallpapers in `home/dot_local/share/wallpapers`: cloud-free
satellite pictures of places, recolored towards the gruvbox palette.

Pictures: EOxCloudless 2016 by EOX IT Services GmbH (contains modified
Copernicus Sentinel data 2016), CC BY 4.0, https://cloudless.eox.at

## Make

`make` lists the targets. The ones used most:

- `make wallpapers`: fetches missing photos into `~/.cache/wallpapers`,
  then writes `<n>-landscape.jpg` into the repo.
- `make wallpapers STRENGTH=0.5`: less gruvbox, more photo (0 to 1).
- `make check`: format, vet, lint, tests.
- `make release`: `check`, then `wallpapers`.

A cached photo is never downloaded again: delete it (or `make clean-cache`)
to fetch a fresh one. Needs only go.

## Layout

```
cmd/wallpapers        fetch and recolor subcommands
internal/satellite    area around a point, WMS URL, atomic download
internal/recolor      color table and recoloring
internal/palette      gruvbox colors, RGB math
```

## Extending

**A new place or workspace.** Both live at the top of the `Makefile`:

```make
garda := 45.6500 10.6800 30          # latitude longitude width_km
WORKSPACES := 1:rovereto 2:follonica 3:elba 4:ziano 5:garda
```

A workspace past 4 also needs its number in the `for number in 1 2 3 4`
loop of `home/dot_local/bin/executable_wallpaper-ws`, which sets the
wallpapers in sway.

**The look.** `internal/recolor/recolor.go`:

- `lutColors`: the palette colors photos move towards (no grays, or
  everything turns gray);
- `spread`: how far each color pulls;
- `darken`: overall dimming;
- `floorColor`: what black lifts to.

Palette values are in `internal/palette`.

**Another picture source.** `internal/satellite` builds the URL; `Fetch`
works for any https URL that returns the picture.
