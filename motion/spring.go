// Package motion provides clock-driven animation without UI dependencies.
package motion

import (
	"math"
	"time"
)

// Spring 是一个临界阻尼的弹簧：从当前值朝目标走，不越过目标，也不来回
// 晃。它有三个要点：
//
//  1. 解析解。微分方程 x” = -ω²(x-target) - 2ωx' 在临界阻尼时有精确解
//     x(t) = target + (d + (v + ω·d)·t)·e^(-ωt)，d 是起点离目标的距离，
//     v 是起点速度。每一帧按真实经过的时间代进去算，不管一帧是 8 毫秒
//     还是 16 毫秒，走的路都一样，60 帧和 120 帧的屏幕上轨迹相同，只是
//     采样密度不同。
//  2. 换目标时保留速度。动到一半目标变了（打字时光标还在滑，又打了
//     一个字），新的一段从此刻的位置和速度出发，所以不会顿一下。
//  3. 时间由调用者给。弹簧自己不看钟，测试可以一帧一帧推，慢放只要
//     把时间放慢。
//
// Incipit 的 internal/ui/motion/spring.go 是同一个思路。
type Spring struct {
	value, velocity, target float32
	updated                 time.Time
	// rest 是多近算到了：长度用 0.25 DIP，0 到 1 的比例值用它的百分之一。
	rest float32
}

// NewSpring 是停在 v 的弹簧，值的单位是 DIP。
func NewSpring(v float32, now time.Time) Spring {
	return Spring{value: v, target: v, updated: now, rest: 0.25}
}

// NewUnitSpring 是停在 v 的弹簧，值是 0 到 1 的比例（透明度、展开程度）。
func NewUnitSpring(v float32, now time.Time) Spring {
	return Spring{value: v, target: v, updated: now, rest: 0.0025}
}

// Frequency 把「大约多久走完」换成弹簧的角频率 ω = 2π / 周期。
// 临界阻尼的弹簧在一个周期后已经走完 99% 以上。
func Frequency(d time.Duration) float32 {
	return float32(2 * math.Pi / d.Seconds())
}

// Step 把弹簧推到 now，然后把目标设为 target，返回此刻的值。
func (s *Spring) Step(target float32, now time.Time, omega float32) float32 {
	if dt := float32(now.Sub(s.updated).Seconds()); dt > 0 {
		d := s.value - s.target
		decay := float32(math.Exp(float64(-omega * dt)))
		k := s.velocity + omega*d
		s.value = s.target + (d+k*dt)*decay
		s.velocity = (k - omega*(d+k*dt)) * decay
		s.updated = now
		if !s.Moving() {
			s.value, s.velocity = s.target, 0
		}
	}
	s.target = target
	return s.value
}

// Jump 让弹簧立刻停在 v，不动画。
func (s *Spring) Jump(v float32, now time.Time) {
	s.value, s.velocity, s.target, s.updated = v, 0, v, now
}

// Shift moves the spring and its target by d, keeping its speed, as the
// text under it moves.
func (s *Spring) Shift(d float32) { s.value, s.target = s.value+d, s.target+d }

// Value 是此刻的值。
func (s *Spring) Value() float32 { return s.value }

// Target 是目标。
func (s *Spring) Target() float32 { return s.target }

// Moving 说它还在动：离目标还远，或者还有速度。
func (s *Spring) Moving() bool {
	return abs(s.value-s.target) > s.rest || abs(s.velocity) > s.rest*32
}

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
