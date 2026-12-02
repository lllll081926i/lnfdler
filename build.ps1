# 构建 Windows 本地二进制到 dist\ 目录（GUI 无控制台窗口）。
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

New-Item -ItemType Directory -Force -Path "dist" | Out-Null

Write-Host "== 生成并嵌入 Windows 应用图标资源 (.syso) =="
go run ./tools/mksyso

Write-Host "== 构建 Windows CLI & GUI（绿色便携，内嵌图标） =="
go build -trimpath -ldflags "-s -w" -o "dist\lnfdler.exe" ./cmd/lnfdler
go build -trimpath -ldflags "-s -w -H windowsgui" -o "dist\lnfdler-gui.exe" ./cmd/lnfdler-gui
Copy-Item "assets\lnfdler.ico" "dist\lnfdler.ico" -Force
Copy-Item "assets\logo-256.png" "dist\lnfdler.png" -Force
Copy-Item "README.md" "dist\README.md" -Force

Compress-Archive -Path "dist\lnfdler.exe","dist\lnfdler-gui.exe","dist\lnfdler.ico","dist\README.md" -DestinationPath "dist\lnfdler-windows-amd64.zip" -Force

Write-Host "== 完成 → dist\ =="
Get-ChildItem "dist\lnfdler*.exe" | Select-Object Name, Length
