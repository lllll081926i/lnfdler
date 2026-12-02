# 打包资源

| 文件 | 用途 |
|---|---|
| `../logo.svg` | 矢量源文件（改色/缩放用这个） |
| `../logo-512.png` | 应用图标、文档封面 |
| `../logo-256.png` | 标题栏、任务栏 |
| `../logo-128.png` / `64` / `32` | 小尺寸（favicon / 托盘） |
| `lnfdler.desktop` | Linux 桌面入口 |
| `lnfdler.icns` | macOS 图标（由 logo-512.png 生成） |
| `lnfdler.ico` | Windows 图标（多尺寸） |

重新生成图标：

```bash
python3 - <<'PY'
import cairosvg
for s in (512, 256, 128, 64, 32):
    cairosvg.svg2png(url='assets/logo.svg', write_to=f'assets/logo-{s}.png',
                     output_width=s, output_height=s)
PY

# Windows .ico（需要 ImageMagick）
convert assets/logo-256.png assets/logo-128.png assets/logo-64.png \
        assets/logo-32.png assets/lnfdler.ico

# macOS .icns
mkdir -p lnfdler.iconset
for s in 16 32 64 128 256 512; do
  sips -z $s $s assets/logo-512.png --out lnfdler.iconset/icon_${s}x${s}.png
done
iconutil -c icns lnfdler.iconset -o assets/lnfdler.icns
```
