// Package icons 内嵌软件图标，单文件运行时不需要访问资源目录。
package icons

import (
	_ "embed"
	"encoding/binary"
	"sync"

	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

// 设计稿的 ICO 已包含多档独立的 PNG，直接取用，避免解码 1024px 原画。
var (
	//go:embed icon_03_emblem.ico
	emblem []byte
	//go:embed icon_04_fluent.ico
	fluent []byte
	//go:embed icon_05_mascot.ico
	mascot []byte
)

func frame(ico []byte, size byte) []byte {
	le := binary.LittleEndian
	for i := range int(le.Uint16(ico[4:6])) {
		entry := ico[6+i*16:][:16]
		if entry[0] == size && entry[1] == size {
			offset, length := le.Uint32(entry[12:]), le.Uint32(entry[8:])
			return ico[offset : offset+length]
		}
	}
	panic("内嵌图标缺少指定尺寸")
}

func TrayPNG() []byte { return frame(emblem, 32) }

func source(id model.AppIcon) []byte {
	if id == model.IconFluent {
		return fluent
	}
	return mascot
}

func WindowPNG(id model.AppIcon) []byte { return frame(source(id), 64) }

func bitmap(id model.AppIcon) func() *ui.Bitmap {
	return sync.OnceValue(func() *ui.Bitmap {
		b, err := ui.DecodeBitmap(frame(source(id), 128))
		if err != nil {
			panic(err)
		}
		return b
	})
}

var folderImage, mascotImage = bitmap(model.IconFluent), bitmap(model.IconMascot)

func Bitmap(id model.AppIcon) *ui.Bitmap {
	if id == model.IconFluent {
		return folderImage()
	}
	return mascotImage()
}
