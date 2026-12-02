#!/usr/bin/env bash
# 一键验证：单测 → 构建 → 真实抓取 → 导出 → EPUBCheck
set -euo pipefail
cd "$(dirname "$0")"
EC=${EPUBCHECK:-/tmp/ecpy/run.sh}

echo "== 单测（57 个，含 13 本真实书的分章语料回归）=="
go test ./...

echo "== 构建 =="
go build -o bin/lnfdler ./cmd/lnfdler
go build -o bin/lnfdler-gui ./cmd/lnfdler-gui

OUT=$(mktemp -d)
trap 'rm -rf "$OUT"' EXIT

echo "== CLI 帮助 =="
./bin/lnfdler help | head -3

echo "== 搜索（浏览全站）=="
./bin/lnfdler search --size 3

echo "== 搜索（标签 + 完结 + 字数排序）=="
./bin/lnfdler search --tag 恋爱 --status completed --sort words --size 3

echo "== 本地排序（最近更新）=="
./bin/lnfdler search --sort updated --size 3

echo "== 标签表 =="
./bin/lnfdler tags

echo "== 目录 =="
./bin/lnfdler info 1010 | head -6

echo "== 导出 1010 卷1（含压缩）=="
./bin/lnfdler export 1010 1 -o "$OUT" 2>&1 | tail -1

echo "== 导出 9225（整本合一旧书 → 自动分章）=="
./bin/lnfdler export 9225 1 -o "$OUT" 2>&1 | tail -1

if [ -x "$EC" ]; then
  echo "== EPUBCheck =="
  for f in "$OUT"/*.epub; do
    printf '%-56s ' "$(basename "$f")"
    "$EC" "$f" 2>&1 | grep -E '^Messages:' || true
  done
fi
echo "== 完成 =="
