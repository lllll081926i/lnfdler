package gui

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/motion"
)

// 全局动效语汇。
//
// 全部基于框架原生能力：ui.Animation 的弹簧/曲线、ui.ElementTransition 的
// Enter/Exit/Match/Fly/Collapse/AfterExits、Element.AnimateTo/AnimatePose/
// AnimateColor、ContentTransition、以及 lobe-mygo 的 motion 预设。
// 没有自定义插值，所有动效都是框架自己在驱动。
var (
	// 交互反馈：轻快、克制，无过冲回弹。
	springHover = ui.Animation{Duration: 140 * time.Millisecond, Ease: motion.SoftEase}
	// 按压反馈：干脆收敛。
	springPress = ui.Animation{Duration: 100 * time.Millisecond, Ease: motion.EaseOut}
	// 卡片微抬与重排：临界阻尼平滑过渡，无弹簧弹跳。
	springLift = motion.Smooth(180 * time.Millisecond)
	// 一镜到底的封面飞行。
	springFly = motion.Smooth(280 * time.Millisecond)
	// 数字滚动。
	springCount = motion.Smooth(240 * time.Millisecond)

	// 曲线。
	curveIn   = motion.SoftEase
	curveOut  = motion.ExitEase
	curveFast = motion.EaseOut
)

// 时长常量，界面里统一引用，避免各处各写一个数。
const (
	durInstant = 80 * time.Millisecond
	durFast    = 140 * time.Millisecond
	durBase    = 180 * time.Millisecond
	durSlow    = 240 * time.Millisecond
)

// pageTransition 页面切换：进出统一为克制的左右横向滑动，去掉多余缩放与弹跳。
func pageTransition(dir int32, match any) ui.ElementTransition {
	if dir == 0 {
		dir = 1
	}
	shift := float32(22) * float32(dir)
	return ui.ElementTransition{
		Duration:     durBase,
		Ease:         curveIn,
		ExitDuration: durFast,
		ExitEase:     curveOut,
		Position:     true,
		Enter:        &ui.Motion{X: shift, Opacity: 0, Scale: 0.995},
		Exit:         &ui.Motion{X: -shift * 0.5, Opacity: 0, Scale: 0.995},
		Match:        match,
		Fly:          match != nil,
	}
}

// rowEnter 列表行入场：取消垂直 Collapse 弹跳，改为轻量渐显。
func rowEnter(i int) ui.ElementTransition {
	capped := i
	if capped > 10 {
		capped = 10
	}
	a := ui.Animation{
		Duration: durFast,
		Ease:     curveIn,
		Delay:    time.Duration(capped) * 8 * time.Millisecond,
	}
	return ui.ElementTransition{
		Animation: &a,
		Enter:     &ui.Motion{Opacity: 0},
		Exit:      &ui.Motion{Opacity: 0},
	}
}

// gridEnter 网格卡片入场：极轻度的平滑渐显，无大弹簧或上下跳动。
func gridEnter(i int) ui.ElementTransition {
	capped := i
	if capped > 8 {
		capped = 8
	}
	a := ui.Animation{
		Duration: durFast,
		Ease:     curveIn,
		Delay:    time.Duration(capped) * 6 * time.Millisecond,
	}
	return ui.ElementTransition{
		Animation: &a,
		Enter:     &ui.Motion{Opacity: 0, Scale: 0.985},
		Exit:      &ui.Motion{Opacity: 0},
	}
}

// expandTransition 卷内章节展开：高度折叠 + 淡入。
func expandTransition() ui.ElementTransition {
	return ui.ElementTransition{
		Duration:     durBase,
		Ease:         curveIn,
		ExitDuration: durFast,
		ExitEase:     curveOut,
		Height:       true,
		Enter:        &ui.Motion{Collapse: true, Y: -6, Opacity: 0},
		Exit:         &ui.Motion{Collapse: true, Y: -6, Opacity: 0},
	}
}

// tabTransition 站点/筛选切换：轻量横向微移 + 淡入。
func tabTransition() ui.ElementTransition {
	return ui.ElementTransition{
		Duration: durFast,
		Ease:     curveFast,
		Enter:    &ui.Motion{X: 8, Opacity: 0},
		Exit:     &ui.Motion{X: -8, Opacity: 0},
	}
}

// cardLift 卡片的悬停/按压姿态（克制：仅 2px 微移，无缩放抖动，流畅不卡顿）。
func cardLift(el ui.Element, hovered, pressed bool) {
	lift := el.AnimateTo("lift", boolF(hovered), springHover)
	pr := el.AnimateTo("press", boolF(pressed), springPress)
	el.AnimatePose(ui.Pose{
		Y: -2*lift + 1.5*pr,
	}, springHover)
}

// cardShadow 静态轻阴影，避免每帧重绘 30 张卡片的模糊阴影造成卡顿。
func cardShadow(el ui.Element, p pal, hovered bool) {
	el.Shadow(0, 2, 6, 0, ui.RGBA(0, 0, 0, 0.05))
	border := p.line()
	if hovered {
		border = p.tk.PrimaryBorderHover
	}
	el.Border(1, el.AnimateColor("cardBorder", border, ui.Animation{Duration: durFast, Ease: curveFast, Oklab: true}))
}

// hoverFill 悬停底色（颜色插值）。
func hoverFill(el ui.Element, c *ui.Context, p pal, active bool) {
	target := p.fill()
	if active {
		target = p.fillHover()
	}
	if !active && !el.Hovered() {
		target = ui.RGBA(0, 0, 0, 0)
	}
	el.Background(el.AnimateColor("bg", target, ui.Animation{Duration: durFast, Ease: curveFast, Oklab: true}))
}

// numeric 数字内容滚动（ContentTransition）。
func numeric(el ui.Element, down bool) {
	el.ContentTransition(ui.ContentTransition{
		Numeric:   true,
		Down:      down,
		Animation: &springCount,
	})
}

// morphText 文本变化时做字形 morph。
func morphText(el ui.Element) {
	el.ContentTransition(ui.ContentTransition{Morph: true, Animation: &springCount})
}

// boolF bool → float32。
func boolF(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// shake 输入错误时抖一下（用 AnimatePose 做一次衰减抖动）。
func shake(el ui.Element, nonce int) {
	k := "shake" + itoa(nonce)
	v := el.AnimateTo(k, 0, motion.Spring(0.35, 0.001, 340*time.Millisecond))
	el.AnimatePose(ui.Pose{X: v}, motion.Spring(0.35, 0.001, 340*time.Millisecond))
}

// itoa 小工具，避免引入 strconv。
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// toastTransition 提示条从下方滑入 + 淡入。
func toastTransition() ui.ElementTransition {
	return ui.ElementTransition{
		Duration:     durBase,
		Ease:         motion.ToastEase,
		ExitDuration: durFast,
		ExitEase:     curveOut,
		Enter:        &ui.Motion{YPercent: 120, Opacity: 0, Scale: 0.96},
		Exit:         &ui.Motion{YPercent: 120, Opacity: 0, Scale: 0.96},
	}
}

// modalTransition 弹窗（原生 Modal 预设）。
func modalTransition() ui.ElementTransition { return motion.Modal() }

// backdropTransition 弹窗遮罩。
func backdropTransition() ui.ElementTransition { return motion.Backdrop() }

// popupTransition 下拉/菜单。
func popupTransition() ui.ElementTransition { return motion.Popup() }

// accordionTransition 折叠面板。
func accordionTransition() ui.ElementTransition { return motion.Collapse() }

// switchAnimation 开关滑块弹簧（框架自带 SwitchThumb 同款）。
var switchAnimation = motion.SwitchThumb

// chapterFade 章节切换：淡入 + 轻微上移。
func chapterFade() ui.ElementTransition {
	return ui.ElementTransition{
		Duration: durBase,
		Ease:     curveIn,
		Enter:    &ui.Motion{Y: 14, Opacity: 0},
		Exit:     &ui.Motion{Y: -10, Opacity: 0},
	}
}

// choseF bool → float32。
func choseF(b bool) float32 { return boolF(b) }
