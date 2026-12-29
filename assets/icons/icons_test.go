package icons

import (
	"bytes"
	"image/png"
	"testing"

	"kogyokufolio/internal/model"
)

func TestEmbeddedIcons(t *testing.T) {
	for _, icon := range []struct {
		data []byte
		ico  []byte
		size int
	}{
		{TrayPNG(), emblem, 32},
		{WindowPNG(model.IconFluent), fluent, 64},
		{WindowPNG(model.DefaultAppIcon), mascot, 64},
	} {
		im, err := png.Decode(bytes.NewReader(icon.data))
		if err != nil || !bytes.Contains(icon.ico, icon.data) || im.Bounds().Dx() != icon.size || im.Bounds().Dy() != icon.size {
			t.Fatalf("软件图标来源或尺寸有误，预期 %dpx：%v", icon.size, err)
		}
	}
	if Bitmap(model.IconFluent) == Bitmap(model.IconMascot) || Bitmap(model.DefaultAppIcon) != Bitmap(model.IconMascot) {
		t.Fatal("软件图标预览应分别缓存，默认显示 05")
	}
}
