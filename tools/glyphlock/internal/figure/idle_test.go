package figure

import "testing"

func TestAnUntouchedSolidNeverRests(t *testing.T) {
	s := NewSolid(cubeCorners())
	start := s.Rot
	for range 60 * 60 {
		if !s.Update(1.0/60, nil) {
			t.Fatal("came to rest before any key")
		}
	}
	if s.Rot == start || s.Spin.Len() < restSpeed {
		t.Fatalf("not turning: spin %v", s.Spin)
	}
}
