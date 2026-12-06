package wheelsmooth

import (
	"math"
	"time"
)

// Smoother converts coarse discrete mouse-wheel ticks into a responsive initial
// step followed by display-cadence exponential damping, while leaving continuous
// trackpad gestures untouched.
type Smoother struct {
	pending  float32
	lastTick time.Time
}

// IsDiscreteWheel reports whether a scroll event looks like a notched physical
// mouse wheel tick rather than a continuous 2D trackpad gesture.
func IsDiscreteWheel(deltaX, deltaY float32) bool {
	return deltaX == 0 && math.Abs(float64(deltaY)) >= 40
}

// Push absorbs a discrete wheel impulse, returning the immediate frame-0 delta
// (~42% for zero perceived latency) and banking the remainder for smooth decay.
func (s *Smoother) Push(deltaY float32) float32 {
	if (deltaY > 0 && s.pending < 0) || (deltaY < 0 && s.pending > 0) {
		s.pending = 0
	}
	total := s.pending + deltaY
	immediate := total * 0.42
	s.pending = total - immediate
	s.lastTick = time.Time{}
	return immediate
}

// Step advances banked momentum by elapsed time now, returning the frame delta
// and whether additional display frames are still required.
func (s *Smoother) Step(now time.Time) (float32, bool) {
	if math.Abs(float64(s.pending)) < 0.45 {
		rem := s.pending
		s.pending = 0
		s.lastTick = time.Time{}
		return rem, false
	}
	dt := 8 * time.Millisecond
	if !s.lastTick.IsZero() && now.After(s.lastTick) {
		dt = min(32*time.Millisecond, now.Sub(s.lastTick))
	}
	s.lastTick = now
	frames60 := float64(dt) / float64(16667*time.Microsecond)
	alpha := float32(1.0 - math.Pow(0.65, frames60))
	alpha = min(max(0.12, alpha), 0.75)
	step := s.pending * alpha
	s.pending -= step
	if math.Abs(float64(s.pending)) < 0.45 {
		step += s.pending
		s.pending = 0
		s.lastTick = time.Time{}
		return step, false
	}
	return step, true
}

// Active reports whether sub-frame momentum remains in flight.
func (s *Smoother) Active() bool {
	return math.Abs(float64(s.pending)) >= 0.45
}

// Reset clears any banked scroll momentum.
func (s *Smoother) Reset() {
	s.pending = 0
	s.lastTick = time.Time{}
}
