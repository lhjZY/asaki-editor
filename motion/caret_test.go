package motion

import (
	"testing"
	"time"
)

func TestCaretStaysSolidThenBreathes(t *testing.T) {
	at := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		after time.Duration
		want  float32
	}{
		{0, 1},
		{CaretSolid - time.Millisecond, 1},
		{CaretSolid, 1},                   // 接上余弦的顶点，不跳
		{CaretSolid + CaretBreath/2, 0},   // 最暗
		{CaretSolid + CaretBreath, 1},     // 一个来回
		{CaretSolid + CaretBreath/4, 0.5}, // 中间
	}
	for _, c := range cases {
		got := CaretOpacity(at, at.Add(c.after))
		if d := got - c.want; d > 0.001 || d < -0.001 {
			t.Errorf("after %v: %v, want %v", c.after, got, c.want)
		}
	}
}
