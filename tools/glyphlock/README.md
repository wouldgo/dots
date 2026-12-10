# glyphlock

Wayland lock screen: a solid drawn in characters that spins with inertia
while you type the password, and shatters over the desktop on the right one.
It needs a compositor with `ext-session-lock-v1` (sway, Hyprland, niri,
river); without `wlr-layer-shell` it unlocks with no animation.

## Use

```
make install                  # ~/.local/bin/glyphlock
glyphlock -f -figure random   # as swaylock -f, for swayidle
```

`chezmoi apply` runs `make install` on sway machines, again whenever a
commit changes this directory. Sway locks through `~/.local/bin/sway-lock`,
which falls back to swaylock while glyphlock is missing.

| Flag | Default | |
|---|---|---|
| `-figure` | `random` | `cube`, `pyramid`, `d12`, or `random` (a new one at each lock) |
| `-font` | `JetBrainsMono Nerd Font Mono` | family as `fc-list : family` prints it; missing → panic before locking |
| `-size` | `16` | font pixels at scale 1; the status line is 2.5 times larger |
| `-config` | `~/.config/glyphlock/glyphlock.toml` | colors |
| `-pam` | `swaylock` | service in `/etc/pam.d` |
| `-preview out.png` | | one frame, no lock |

Build needs go, gcc, pkg-config and the headers of pam, libxkbcommon and
fontconfig (Fedora: `pam-devel libxkbcommon-devel fontconfig-devel`).

## Make

`make` lists the targets. The ones used most:

- `make try ARGS='-figure d12'`: locks a nested sway in a window, which
  closes on unlock. Test changes here, not on the real session.
- `make preview`: every figure to `bin/<figure>.png`.
- `make check`: format, vet, lint, tests.
- `make release`: `check`, then `bin/glyphlock-<version>` with its sha256.

If a lock ever hangs: switch to a TTY, `pkill glyphlock`, then
`SWAYSOCK=$(ls /run/user/$UID/sway-ipc.*) swaymsg exec swaylock`.

## Layout

```
cmd/glyphlock        flags, preview, -f
internal/lock        the session lock: Wayland objects, frames, keys → events,
                     and the overlay the unlock animation runs on
internal/shatter     the unlock animation: cells break off in a wave
internal/scene       figure + status line, each on its canvas
internal/figure      Figure contract, registry, Solid (convex mesh + inertia)
  figure/solids      cube, pyramid, d12
internal/render      character grid, pixel frame, font
internal/theme       colors and their TOML file
internal/geom        vectors, rotations, polygons
internal/wayland     wire protocol: socket, messages, fds
internal/input       keyboard (xkbcommon)
internal/auth        password buffer, PAM
```

Imports go down the list, never up: `figure` knows nothing of Wayland or
PAM.

## Extending

**A new convex solid.** Add a file to `internal/figure/solids` with its
corners. `figure.NewSolid` finds faces and edges, centers and scales it.

```go
func init() { figure.Register("octahedron", newOctahedron) }

func newOctahedron() figure.Figure {
	return figure.NewSolid([]geom.Vec3{
		{X: 1}, {X: -1}, {Y: 1}, {Y: -1}, {Z: 1}, {Z: -1},
	})
}
```

**Anything else** (a torus, text, particles): implement `figure.Figure`
and register it the same way.

- `Update(dt, events)` moves it. `events` are `Typed`, `Deleted`,
  `Cleared`, `Submitted` and `Wrong`. Return `false` when at rest, so frames
  stop until the next key. Before the first key frames come at 20 per second.
- `Draw(canvas, cx, cy, r)` paints with `canvas.Plot` (pixel coordinates)
  or `canvas.Set` (cells). A larger `z` is nearer.

**Motion and look of solids.** `Solid` fields (`Friction`, `Kick`,
`MaxSpin`, `Glow`) can be set per figure after `NewSolid`. The constants
in `internal/figure/solid.go` (brakes, camera, lighting, `glowRamp`)
apply to all solids, as `idleSpin`, the slow turn before the first key.

**Unlock animation.** The constants in `internal/shatter/shatter.go`: speed
of the wave, debris, gravity, and `debrisRamp`, the characters pieces wear
down to.

**Colors.** Edit `glyphlock.toml`: `background`, `edge`, `back_edge`,
`glow`, `text`, `verifying`, `wrong`. A new color is a field of
`theme.Theme`, a key in `theme.Load` and a line in the TOML.

**Status line.** `internal/scene` lays out the figure and the text under
it. `scene.Status` is everything it knows about the lock, `statusScale` the
size of the text.
