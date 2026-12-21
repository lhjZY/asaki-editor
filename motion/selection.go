package motion

import "time"

// 选区的扩展。
//
// 选区画出来是每行一个矩形。普通编辑器每次都直接画新的矩形；这里每个
// 矩形的四条边各有一个弹簧（Rect），朝新位置滑：
//
//   - 行数没变（同一行里 Shift+→ 往右多选一个字），每一行接着从它画着的
//     地方滑到新的宽度，速度也保留。
//   - 行数变了（Shift+↓ 多选了一行），旧的弹簧全部重建：每一个新行从
//     「画着的行里离它最近的那一行」出发，滑到自己的位置。于是新的一行
//     像是从原来的选区里「长」出来、铺开，而不是凭空出现。
//   - 从没有选区到有选区，整个选区额外淡入 SelectionFade，用三次方的
//     ease-out：一开始就清楚可见，最后轻轻落定。
//
// Incipit 的 internal/ui/motion/selection.go 是同一个做法。

// SelectionFade 是选区从无到有淡入的时间。
const SelectionFade = 160 * time.Millisecond

// SelectionFadeOut 是选区取消后淡出的时间：留在原处，透明度按三次方
// 降到 0。Incipit 的选区不淡出，这里取它通用淡出（motion/fade.go）的
// 140 毫秒。
const SelectionFadeOut = 140 * time.Millisecond

// Selection 是一个正在滑动的选区。
type Selection struct {
	rows    []Rect
	drawn   [][4]float32
	shown   time.Time
	fading  bool
	alpha   float32
	leaving bool // 选区已取消，画着的行正在淡出
	left    time.Time
}

// Step 让选区朝 target 的这些行滑，返回此刻画出来的行。animate 为假时
// （比如拖鼠标选的时候，选区要紧跟着鼠标）直接站到目标上，但弹簧留着，
// 之后的变化从这里接着滑。
func (s *Selection) Step(target [][4]float32, now time.Time, omega float32, animate bool) [][4]float32 {
	if !animate {
		s.leaving = false
		s.rows = make([]Rect, len(target))
		for i, r := range target {
			s.rows[i].Step(r, now, omega, false)
		}
		s.drawn = append(s.drawn[:0], target...)
		s.alpha, s.fading = 1, false
		return s.drawn
	}
	if len(target) == 0 && len(s.drawn) > 0 {
		// 选区取消了：画着的行留在原地淡出。
		if !s.leaving {
			s.leaving, s.left = true, now
		}
		progress := float32(now.Sub(s.left)) / float32(SelectionFadeOut)
		if progress < 1 {
			rest := 1 - max(0, progress)
			s.alpha = rest * rest * rest
			return s.drawn
		}
		s.leaving, s.drawn, s.rows = false, s.drawn[:0], nil
	}
	if s.leaving {
		// 淡出途中又有了新选区：从无开始，重新淡入。
		s.leaving, s.drawn, s.rows = false, s.drawn[:0], nil
	}
	if !s.sameRows(target) {
		if len(s.drawn) == 0 && len(target) > 0 {
			s.shown, s.fading = now, true
		}
		drawn := append([][4]float32(nil), s.drawn...)
		s.rows = make([]Rect, len(target))
		if len(drawn) > 0 {
			for i, r := range target {
				// 新的一行从画着的最近一行出发。
				s.rows[i].Step(nearestRow(drawn, r), now, omega, false)
			}
		}
	}
	s.fade(len(target) > 0, now)
	s.drawn = s.drawn[:0]
	for i, r := range target {
		s.drawn = append(s.drawn, s.rows[i].Step(r, now, omega, true))
	}
	return s.drawn
}

// sameRows 是目标的每一行还在原来那一行上（Y 一样），可以接着滑。
func (s *Selection) sameRows(target [][4]float32) bool {
	if len(s.rows) != len(target) {
		return false
	}
	for i := range s.rows {
		if !s.rows[i].Shown() || s.rows[i].axes[1].Target() != target[i][1] {
			return false
		}
	}
	return true
}

func (s *Selection) fade(visible bool, now time.Time) {
	s.alpha = 1
	if !visible {
		s.fading = false
	}
	if !s.fading {
		return
	}
	progress := float32(now.Sub(s.shown)) / float32(SelectionFade)
	if progress >= 1 {
		s.fading = false
		return
	}
	rest := 1 - max(0, progress)
	s.alpha = 1 - rest*rest*rest
}

// Shift moves the selection's rows and where they go down by dy, as the
// text under them moves.
func (s *Selection) Shift(dy float32) {
	for i := range s.rows {
		s.rows[i].Shift(dy)
	}
	for i := range s.drawn {
		s.drawn[i][1] += dy
	}
}

// Opacity 是这一帧选区的透明度。
func (s *Selection) Opacity() float32 { return s.alpha }

// Moving 是还有行在滑，或者还在淡入。
func (s *Selection) Moving() bool {
	if s.fading || s.leaving {
		return true
	}
	for i := range s.rows {
		if s.rows[i].Moving() {
			return true
		}
	}
	return false
}

// nearestRow 是 rows 里垂直中点离 target 最近的一行。
func nearestRow(rows [][4]float32, target [4]float32) [4]float32 {
	best, distance := rows[0], float32(-1)
	middle := target[1] + target[3]/2
	for _, row := range rows {
		gap := abs(row[1] + row[3]/2 - middle)
		if distance < 0 || gap < distance {
			best, distance = row, gap
		}
	}
	return best
}

// Rows 是上一次 Step 画出来的行。
func (s *Selection) Rows() [][4]float32 { return s.drawn }
