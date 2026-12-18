package motion

import (
	"testing"
	"time"
)

func TestInterruptAndDisable(t *testing.T) {
	now := time.Unix(1, 0)
	var tr Transition
	if a, m := tr.Step(17, now, HeadingDuration, true); a != 17 || m {
		t.Fatal(a, m)
	}
	tr.Step(28, now, HeadingDuration, true)
	now = now.Add(HeadingDuration / 2)
	a, m := tr.Step(17, now, HeadingDuration, true)
	if !m || a != 26.625 {
		t.Fatal(a, m)
	}
	if b, m := tr.Step(17, now.Add(20*time.Millisecond), HeadingDuration, true); !m || b >= a || b <= 17 {
		t.Fatal(b, m)
	}
	if b, m := tr.Step(17, now.Add(25*time.Millisecond), HeadingDuration, false); m || b != 17 {
		t.Fatal(b, m)
	}
	if b, m := tr.Step(17, now.Add(30*time.Millisecond), HeadingDuration, true); m || b != 17 {
		t.Fatal(b, m)
	}
}
func TestEffectiveSettings(t *testing.T) {
	s := DefaultSettings()
	s.CaretBreath = false
	if s.Effective(true) != (Settings{}) {
		t.Fatal("system override")
	}
	s.Enabled = false
	if s.Effective(false) != (Settings{}) {
		t.Fatal("master override")
	}
	s.Enabled = true
	if s.Effective(false).CaretBreath || !s.Effective(false).CaretSlide {
		t.Fatal("lost preference")
	}
}

func TestSelectionFadesOut(t *testing.T) {
	var s Selection
	start := time.Unix(0, 0)
	row := [][4]float32{{10, 20, 30, 16}}
	s.Step(row, start, 30, false)
	got := s.Step(nil, start, 30, true)
	if len(got) != 1 || s.Opacity() != 1 || !s.Moving() {
		t.Fatal(got, s.Opacity())
	}
	got = s.Step(nil, start.Add(70*time.Millisecond), 30, true)
	if len(got) != 1 || got[0] != row[0] || s.Opacity() <= 0 || s.Opacity() >= 0.5 {
		t.Fatal(got, s.Opacity())
	}
	got = s.Step(nil, start.Add(SelectionFadeOut), 30, true)
	if len(got) != 0 || s.Moving() {
		t.Fatal(got)
	}
	// A new selection during the fade starts afresh.
	s.Step(row, start, 30, false)
	s.Step(nil, start, 30, true)
	got = s.Step([][4]float32{{50, 20, 10, 16}}, start.Add(20*time.Millisecond), 30, true)
	if len(got) != 1 || got[0] != [4]float32{50, 20, 10, 16} {
		t.Fatal(got)
	}
	// Unanimated, it goes at once.
	s.Step(row, start, 30, false)
	if got := s.Step(nil, start, 30, false); len(got) != 0 {
		t.Fatal(got)
	}
}
