package lock

import (
	"time"

	"glyphlock/internal/figure"
)

// maxStep caps one physics step, in seconds, so a figure resumes smoothly
// after frames stopped (screens off) instead of jumping.
const maxStep = 0.05

// idleFrame is the pace until the first event: the screen may stay locked for
// hours, and a slow figure crosses few cells per second.
const idleFrame = 50 * time.Millisecond

// motion is the one figure all outputs show, and the events it has not seen.
type motion struct {
	figure figure.Figure
	events []figure.Event
	moving bool
	idle   bool             // no event yet
	tick   <-chan time.Time // the next idle frame, nil until one is drawn
	last   time.Time        // of the last physics step
}

// newMotion starts moving: only the figure's first Update tells if it rests.
func newMotion(f figure.Figure) motion {
	return motion{figure: f, events: nil, moving: true, idle: true, tick: nil, last: time.Now()}
}

// everyFrame is false while idle, when only tick asks for frames.
func (m *motion) everyFrame() bool { return m.moving && !m.idle }

func (m *motion) add(e figure.Event) {
	m.idle = false
	m.events = append(m.events, e)
	if !m.moving {
		m.last = time.Now() // a figure at rest has no time to catch up on
	}
	m.moving = true
}

// advance runs once per rendered frame: with several outputs the steps are
// shorter, the motion the same.
func (m *motion) advance() {
	now := time.Now()
	dt := min(now.Sub(m.last).Seconds(), maxStep)
	m.last = now
	if !m.moving && len(m.events) == 0 {
		return
	}
	m.moving = m.figure.Update(dt, m.events)
	m.events = m.events[:0]
	if m.idle && m.moving && m.tick == nil {
		m.tick = time.After(idleFrame)
	}
}
