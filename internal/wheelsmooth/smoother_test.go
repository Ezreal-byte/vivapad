package wheelsmooth

import (
	"math"
	"testing"
	"time"
)

func TestSmootherConservesTotalWheelImpulseAndSettles(t *testing.T) {
	if !IsDiscreteWheel(0, 120) || IsDiscreteWheel(4, 12) || IsDiscreteWheel(0, 18) {
		t.Fatal("unexpected IsDiscreteWheel classification")
	}
	var s Smoother
	sum := s.Push(120)
	if sum <= 40 || !s.Active() {
		t.Fatalf("expected responsive initial step and active tail, got step=%v active=%v", sum, s.Active())
	}
	now := time.Now()
	frames := 0
	for s.Active() && frames < 40 {
		now = now.Add(8 * time.Millisecond)
		d, _ := s.Step(now)
		sum += d
		frames++
	}
	if s.Active() || frames < 3 {
		t.Fatalf("expected multi-frame settle, active=%v frames=%d", s.Active(), frames)
	}
	if math.Abs(float64(sum-120)) > 0.01 {
		t.Fatalf("total smoothed scroll = %v, want 120", sum)
	}
}
