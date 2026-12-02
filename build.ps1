# 构建 Windows 本地二进制到 dist\ 目录（GUI 无控制台窗口）。
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

New-Item -ItemType Directory -Force -Path "dist" | Out-Null

Write-Host "== 构建 Windows CLI & GUI =="
go build -trimpath -ldflags "-s -w" -o "dist\lnfdler.exe" ./cmd/lnfdler
go build -trimpath -ldflags "-s -w -H windowsgui" -o "dist\lnfdler-gui.exe" ./cmd/lnfdler-gui
Copy-Item "assets\lnfdler.ico" "dist\lnfdler.ico" -Force
Copy-Item "assets\logo-256.png" "dist\lnfdler.png" -Force

Write-Host "== 完成 → dist\ =="
Get-ChildItem "dist\lnfdler*.exe" | Select-Object Name, Length
