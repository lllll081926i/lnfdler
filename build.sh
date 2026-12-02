#!/usr/bin/env bash
# 构建：三个平台的二进制 + 图标资源。
#
# MyGo 在桌面平台上全部是纯 Go：
#   linux   → X11/Wayland 通过纯 Go 绑定
#   windows → win32 通过 syscall.NewLazyDLL（Go 标准库，非 cgo）
#   darwin  → ObjC runtime 通过 purego（纯 Go FFI）
# cgo 只出现在 internal/mobile（Android/iOS）与 cmd/mygo 的 vet 工具里，
# 桌面构建完全不需要。所以三个平台都能在这里交叉编译。
set -euo pipefail
cd "$(dirname "$0")"

OUT=dist
mkdir -p "$OUT"
VERSION=$(git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS="-s -w"

echo "== 生成 Windows 图标资源 (.syso) 与 macOS .icns =="
go run ./tools/mksyso

echo "== 本机 Linux（amd64）=="
go build -trimpath -ldflags "$LDFLAGS" -o "$OUT/lnfdler" ./cmd/lnfdler
go build -trimpath -ldflags "$LDFLAGS" -o "$OUT/lnfdler-gui" ./cmd/lnfdler-gui
cp assets/lnfdler.ico "$OUT/" 2>/dev/null || true
cp assets/build/lnfdler.desktop "$OUT/" 2>/dev/null || true
cp assets/logo-256.png "$OUT/lnfdler.png"

echo "== 交叉编译 Windows（amd64）=="
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
  go build -trimpath -ldflags "$LDFLAGS" -o "$OUT/lnfdler.exe" ./cmd/lnfdler \
  && echo "  CLI ok"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
  go build -trimpath -ldflags "$LDFLAGS -H windowsgui" -o "$OUT/lnfdler-gui.exe" ./cmd/lnfdler-gui \
  && echo "  GUI ok"

echo "== 交叉编译 macOS（arm64 / amd64）=="
for arch in arm64 amd64; do
  CGO_ENABLED=0 GOOS=darwin GOARCH=$arch \
    go build -trimpath -ldflags "$LDFLAGS" -o "$OUT/lnfdler-gui-darwin-$arch" ./cmd/lnfdler-gui \
    && echo "  darwin/$arch ok" || echo "  darwin/$arch 失败"
  CGO_ENABLED=0 GOOS=darwin GOARCH=$arch \
    go build -trimpath -ldflags "$LDFLAGS" -o "$OUT/lnfdler-darwin-$arch" ./cmd/lnfdler \
    && echo "  darwin/$arch CLI ok" || echo "  darwin/$arch CLI 失败"
done

echo "== 打包 =="
for f in "$OUT"/lnfdler "$OUT"/lnfdler-gui; do
  [ -f "$f" ] && ls -la "$f"
done
echo "版本: $VERSION"

tar -czf "$OUT/lnfdler-linux-amd64.tar.gz" -C "$OUT" \
  lnfdler lnfdler-gui lnfdler.png lnfdler.desktop 2>/dev/null && echo "  linux ok"
# Windows 包用 Go 自带的 archive/zip 思路：这里用 tar 更省事，
# 但 Windows 用户更习惯 zip，所以有 zip 就用，没有就退化成 tar.gz。
rm -f "$OUT/lnfdler-windows-amd64.zip" "$OUT/lnfdler-windows-amd64.tar.gz"
if command -v zip >/dev/null 2>&1; then
  (cd "$OUT" && zip -q lnfdler-windows-amd64.zip lnfdler.exe lnfdler-gui.exe lnfdler.ico) \
    && echo "  windows ok"
else
  tar -czf "$OUT/lnfdler-windows-amd64.tar.gz" -C "$OUT" \
    lnfdler.exe lnfdler-gui.exe lnfdler.ico && echo "  windows ok (tar.gz)"
fi
tar -czf "$OUT/lnfdler-darwin.tar.gz" -C "$OUT" \
  lnfdler-darwin-arm64 lnfdler-darwin-amd64 \
  lnfdler-gui-darwin-arm64 lnfdler-gui-darwin-amd64 2>/dev/null && echo "  darwin ok"
echo "== 完成 → $OUT =="
