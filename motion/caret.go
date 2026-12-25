package motion

import (
	"math"
	"time"
)

// 光标的呼吸。
//
// 普通编辑器的光标是硬闪：亮 530 毫秒、灭 530 毫秒，一刀切。Incipit
// 把它换成「呼吸」：
//
//   - 一有动作（打字、移动光标），光标实心地亮 CaretSolid。这个时长比
//     两次按键的间隔长，所以连续打字时光标一直是实的，不会打着打着
//     灭掉，看不清在哪。
//   - 停下来之后，透明度按余弦从 1 慢慢降到 0 再升回 1，一个来回
//     CaretBreath。余弦在两端变化最慢，所以光标在最亮和最暗时都会
//     「停留」一下，中间过得快，像呼吸，而不是一盏灯被开关。
//   - 从实心转入呼吸时，余弦的起点正好是 1，接得上，没有跳变。
//
// Incipit 的 internal/ui/motion/caret.go 用的是同样的两个数。

// CaretSolid 是有动作之后光标实心亮着的时间。
const CaretSolid = 450 * time.Millisecond

// CaretBreath 是一次呼吸（亮到暗再到亮）的时长。
const CaretBreath = 1200 * time.Millisecond

// CaretOpacity 是最后一次动作在 activity、此刻是 now 时，光标的透明度。
func CaretOpacity(activity, now time.Time) float32 {
	since := now.Sub(activity)
	if since < CaretSolid {
		return 1
	}
	phase := (since - CaretSolid).Seconds() / CaretBreath.Seconds() * 2 * math.Pi
	return float32(0.5 + 0.5*math.Cos(phase))
}

// CaretWake 是光标开始呼吸的时刻，和这个时刻是否还没到。还没到时，
// 中间不用重画，到那时再画就行。
func CaretWake(activity, now time.Time) (time.Time, bool) {
	at := activity.Add(CaretSolid)
	return at, at.After(now)
}

// Rect 让一个矩形滑到新位置：X、Y、宽、高各一个弹簧。
type Rect struct {
	axes  [4]Spring
	shown bool
}

// Step 把矩形朝 target 推到 now，返回此刻画在哪。之前没画过（或者
// animate 为假）时直接站到目标上：光标刚出现不应该从左上角飞过来。
func (r *Rect) Step(target [4]float32, now time.Time, omega float32, animate bool) [4]float32 {
	if !r.shown || !animate {
		for i, v := range target {
			r.axes[i] = NewSpring(v, now)
		}
		r.shown = true
		return target
	}
	var out [4]float32
	for i, v := range target {
		out[i] = r.axes[i].Step(v, now, omega)
	}
	return out
}

// Shift moves the rectangle and where it goes down by dy, keeping its
// speed, as the text under it moves.
func (r *Rect) Shift(dy float32) { r.axes[1].Shift(dy) }

// Slide moves the rectangle and where it goes across by dx, as Shift does
// down.
func (r *Rect) Slide(dx float32) { r.axes[0].Shift(dx) }

// Moving 是还有一条边没到。
func (r *Rect) Moving() bool {
	for i := range r.axes {
		if r.axes[i].Moving() {
			return true
		}
	}
	return false
}

// Hide 让矩形消失：下次出现时直接站在新位置上。
func (r *Rect) Hide() { r.shown = false }

// Shown 是矩形此刻有位置。
func (r *Rect) Shown() bool { return r.shown }

// Value 是矩形此刻的位置。
func (r *Rect) Value() [4]float32 {
	var out [4]float32
	for i := range r.axes {
		out[i] = r.axes[i].Value()
	}
	return out
}
