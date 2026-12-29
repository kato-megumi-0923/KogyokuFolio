package desktop

import "github.com/egoist/mygo/ui"

func ApplyMotion(ctx *ui.Context, pref string) {
	mode := ui.MotionSystem
	if pref == "reduced" || pref == "off" {
		mode = ui.MotionReduced
	}
	ctx.SetMotion(mode)
	if pref == "off" {
		ctx.DisableAnimations()
	}
}
