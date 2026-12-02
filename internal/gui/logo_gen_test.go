package gui

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"
)

func TestGenerateLogo(t *testing.T) {
	outDir := os.Getenv("GEN_LOGO_DIR")
	if outDir == "" {
		t.Skip("set GEN_LOGO_DIR to render logo assets")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// 在 1024×1024 透明画布上矢量绘制，再高质量降采样，保证边缘锐利细腻。
	tt := ui.NewTester(renderLogoView, 1024, 1024)
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	hi := tt.Image()

	sizes := []int{512, 256, 128, 64, 32}
	pngBytes := map[int][]byte{}
	for _, sz := range sizes {
		dst := image.NewNRGBA(image.Rect(0, 0, sz, sz))
		draw.CatmullRom.Scale(dst, dst.Bounds(), hi, hi.Bounds(), draw.Over, nil)
		var buf bytes.Buffer
		if err := png.Encode(&buf, dst); err != nil {
			t.Fatal(err)
		}
		pngBytes[sz] = buf.Bytes()
		name := filepath.Join(outDir, "logo-"+itoa(sz)+".png")
		if err := os.WriteFile(name, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// logo.png 与 internal/gui/assets/logo.png 使用 512px 版本
	if err := os.WriteFile(filepath.Join(outDir, "logo.png"), pngBytes[512], 0o644); err != nil {
		t.Fatal(err)
	}
	// 生成 Windows 多尺寸 .ico（嵌入 256 / 128 / 64 / 32 PNG）
	ico := buildICO([][]byte{pngBytes[256], pngBytes[128], pngBytes[64], pngBytes[32]}, []int{256, 128, 64, 32})
	if err := os.WriteFile(filepath.Join(outDir, "lnfdler.ico"), ico, 0o644); err != nil {
		t.Fatal(err)
	}
}

func renderLogoView(c *ui.Context) {
	ui.Box(c).Fill().Background(ui.Transparent).Draw(func(pt *ui.Painter, r ui.Rect) {
		const S = 2.0 // 512 坐标系放大到 1024

		// 1. Squircle 外框（带柔和底部阴影与大气光晕）
		sq := ui.Rect{X: 24 * S, Y: 24 * S, W: 464 * S, H: 464 * S}
		rad := float32(112 * S)
		pt.Shadow(sq, rad, 0, 10*S, 18*S, 0, ui.RGBA(5, 8, 22, 0.28))
		pt.FillGradient(sq, ui.LinearGradient{
			Angle: 140,
			Oklab: true,
			Stops: []ui.GradientStop{
				{Color: ui.Hex("#1E2C5E"), At: 0},
				{Color: ui.Hex("#141C3D"), At: 0.55},
				{Color: ui.Hex("#0C1126"), At: 1},
			},
		}, rad)

		// 顶部氛围蓝紫光晕（裁剪在 Squircle 内）
		pt.Clip(sq, rad, func() {
			pt.FillRadialGradient(sq, ui.RadialGradient{
				Center: ui.Point{X: 0.50, Y: 0.36},
				Radius: 240 * S,
				Stops: []ui.GradientStop{
					{Color: ui.RGBA(59, 130, 246, 0.38), At: 0},
					{Color: ui.RGBA(99, 102, 241, 0.14), At: 0.55},
					{Color: ui.RGBA(15, 23, 42, 0), At: 1},
				},
			}, rad)
		})

		// 玻璃感内描边高光
		pt.Stroke(ui.Rect{X: 25 * S, Y: 25 * S, W: 462 * S, H: 462 * S}, ui.RGBA(255, 255, 255, 0.18), rad-S, 2*S)

		// 2. 精装硬壳封面底座（底层阴影 + 渐变 + 描边）
		pt.Shadow(ui.Rect{X: 118 * S, Y: 164 * S, W: 276 * S, H: 222 * S}, 18*S, 0, 14*S, 22*S, 0, ui.RGBA(3, 6, 18, 0.55))

		var cover ui.Path
		cover.MoveTo(114*S, 176*S).
			QuadTo(114*S, 158*S, 132*S, 158*S).
			LineTo(232*S, 158*S).
			QuadTo(246*S, 158*S, 256*S, 168*S).
			QuadTo(266*S, 158*S, 280*S, 158*S).
			LineTo(380*S, 158*S).
			QuadTo(398*S, 158*S, 398*S, 176*S).
			LineTo(398*S, 368*S).
			QuadTo(398*S, 386*S, 380*S, 386*S).
			LineTo(278*S, 386*S).
			QuadTo(264*S, 386*S, 256*S, 394*S).
			QuadTo(248*S, 386*S, 234*S, 386*S).
			LineTo(132*S, 386*S).
			QuadTo(114*S, 386*S, 114*S, 368*S).
			Close()

		pt.FillPathGradient(&cover, ui.LinearGradient{
			Angle: 145,
			Oklab: true,
			From:  ui.Hex("#273A75"),
			To:    ui.Hex("#131D40"),
		})
		pt.StrokePath(&cover, 2*S, ui.RGBA(120, 150, 240, 0.32))

		// 3. 展开的左右书页（弧面透视 + 渐变 + 脊线阴影）
		var leftP ui.Path
		leftP.MoveTo(256*S, 164*S).
			CubeTo(226*S, 141*S, 180*S, 135*S, 138*S, 145*S).
			QuadTo(130*S, 147*S, 130*S, 155*S).
			LineTo(130*S, 350*S).
			QuadTo(130*S, 360*S, 141*S, 359*S).
			CubeTo(181*S, 350*S, 224*S, 355*S, 256*S, 376*S).
			Close()

		var rightP ui.Path
		rightP.MoveTo(256*S, 164*S).
			CubeTo(286*S, 141*S, 332*S, 135*S, 374*S, 145*S).
			QuadTo(382*S, 147*S, 382*S, 155*S).
			LineTo(382*S, 350*S).
			QuadTo(382*S, 360*S, 371*S, 359*S).
			CubeTo(331*S, 350*S, 288*S, 355*S, 256*S, 376*S).
			Close()

		pt.FillPathGradient(&leftP, ui.LinearGradient{
			Angle: 155,
			Oklab: true,
			Stops: []ui.GradientStop{
				{Color: ui.Hex("#FFFFFF"), At: 0},
				{Color: ui.Hex("#EFF4FF"), At: 0.72},
				{Color: ui.Hex("#DAE6FB"), At: 1},
			},
		})
		pt.FillPathGradient(&rightP, ui.LinearGradient{
			Angle: 155,
			Oklab: true,
			Stops: []ui.GradientStop{
				{Color: ui.Hex("#EBF2FE"), At: 0},
				{Color: ui.Hex("#D4E2FA"), At: 0.72},
				{Color: ui.Hex("#BCCFF3"), At: 1},
			},
		})

		// 中脊阴影与高光折痕
		pt.Line(256*S, 164*S, 256*S, 376*S, 3*S, ui.RGBA(90, 125, 200, 0.55))
		pt.Line(253*S, 165*S, 253*S, 374*S, 2*S, ui.RGBA(255, 255, 255, 0.75))

		// 4. 精致排版线（模拟轻小说竖排/横排质感）
		lineColL := ui.RGBA(71, 85, 105, 0.26)
		lineColR := ui.RGBA(51, 65, 85, 0.22)
		for _, l := range [][4]float32{
			{156, 194, 226, 194},
			{156, 220, 212, 220},
			{156, 246, 228, 246},
			{156, 272, 200, 272},
			{156, 298, 218, 298},
		} {
			pt.Line(l[0]*S, l[1]*S, l[2]*S, l[3]*S, 5.5*S, lineColL)
		}
		for _, l := range [][4]float32{
			{284, 232, 352, 232},
			{284, 258, 338, 258},
			{284, 284, 348, 284},
			{284, 310, 322, 310},
		} {
			pt.Line(l[0]*S, l[1]*S, l[2]*S, l[3]*S, 5.5*S, lineColR)
		}

		// 5. 珊瑚绯红书签丝带
		var ribbon ui.Path
		ribbon.MoveTo(318*S, 134*S).
			LineTo(346*S, 134*S).
			LineTo(346*S, 214*S).
			LineTo(332*S, 199*S).
			LineTo(318*S, 214*S).
			Close()
		pt.FillPathGradient(&ribbon, ui.LinearGradient{
			Angle: 180,
			Oklab: true,
			From:  ui.Hex("#FB7185"),
			To:    ui.Hex("#E11D48"),
		})
		pt.Line(323*S, 137*S, 323*S, 203*S, 2*S, ui.RGBA(255, 255, 255, 0.35))

		// 6. 「轻」之四角星光 + 柔光晕（Radius 小于半框，确保边缘完全淡出无圆盘轮廓）
		pt.FillRadialGradient(ui.Rect{X: 334 * S, Y: 44 * S, W: 120 * S, H: 120 * S}, ui.RadialGradient{
			Radius: 56 * S,
			Stops: []ui.GradientStop{
				{Color: ui.RGBA(253, 224, 71, 0.36), At: 0},
				{Color: ui.RGBA(251, 191, 36, 0.12), At: 0.48},
				{Color: ui.RGBA(253, 224, 71, 0), At: 1},
			},
		}, 60*S)
		var star ui.Path
		star.MoveTo(394*S, 76*S).
			QuadTo(394*S, 104*S, 422*S, 104*S).
			QuadTo(394*S, 104*S, 394*S, 132*S).
			QuadTo(394*S, 104*S, 366*S, 104*S).
			QuadTo(394*S, 104*S, 394*S, 76*S).
			Close()
		pt.FillPathGradient(&star, ui.LinearGradient{
			Angle: 135,
			Oklab: true,
			From:  ui.Hex("#FEF9C3"),
			To:    ui.Hex("#F59E0B"),
		})
	})
}

func buildICO(images [][]byte, sizes []int) []byte {
	var buf bytes.Buffer
	// ICONDIR: Reserved(0), Type(1=ICO), Count
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(len(images)))

	offset := uint32(6 + 16*len(images))
	for i, img := range images {
		sz := sizes[i]
		w := byte(sz)
		if sz >= 256 {
			w = 0
		}
		buf.WriteByte(w)                                              // bWidth
		buf.WriteByte(w)                                              // bHeight
		buf.WriteByte(0)                                              // bColorCount
		buf.WriteByte(0)                                              // bReserved
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))        // wPlanes
		_ = binary.Write(&buf, binary.LittleEndian, uint16(32))       // wBitCount
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(img))) // dwBytesInRes
		_ = binary.Write(&buf, binary.LittleEndian, offset)           // dwImageOffset
		offset += uint32(len(img))
	}
	for _, img := range images {
		buf.Write(img)
	}
	return buf.Bytes()
}
