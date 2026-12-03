<div align="center">

<img src="assets/logo-256.png" width="112" alt="lnfdler logo" />

# lnfdler · 轻之国度桌面客户端

纯 Go + [MyGo](https://github.com/egoist/mygo) / [Lobe MyGo](https://github.com/lobehub/lobe-mygo) 打造的轻之国度（`lightnovel.fun`）第三方桌面客户端与 CLI 工具。  
**全站浏览 · 榜单推荐 · 选卷导出 EPUB 3 · 专业护眼阅读器 · 账号书架同步**，零 WebView、GPU 原生绘制。

</div>

---

## 核心特性

### 1. 榜单推荐与全站发现
* **浏览发现**：支持 `轻小说 / 原创 / 同人 / EPUB` 四大频道，53 个站内标签分组筛选，支持全站热度、最近更新、评分、字数以及未读进度（未读过 / 未读 50 章+ / 未读 100 章+）筛选。
* **榜单推荐**：内置站点实时排行榜与首页推荐板块，涵盖**好书推荐**、**综合热度榜 Top 30**、**新书榜 Top 30**、**全站热门**与**最近更新**。
* **全局标题栏检索**：标题栏集成独立搜索框，不打断当前阅读或浏览流程即可随时检索书名、作者或译者。

### 2. 高性能多线程下载与 EPUB 3 导出
* **先选卷再下载**：点击「下载 EPUB」弹出分卷选择器，可自由勾选单卷、多卷或整本，并可切换「分别导出」或「合并为一本 EPUB」，仅拉取目标分卷章节避免冗余请求。
* **多线程并发管线**：章节抓取、去重插图下载、超大图片多核缩放压缩以及多卷并发打包全面并行；已压缩位图格式采用无重压缩 ZIP `Store` 存储，避免末尾合并卡顿与高 CPU 占用。
* **规范 EPUB 3 输出**：严格生成合法可重排 EPUB 3（`mimetype` 首条不压缩、`nav.xhtml` 分级目录、`Cover.xhtml` 封面、旧版「整本合一」文本自动分章识别、重复章标题智能去重）。

### 3. 专业轻小说阅读器
* **5 种护眼配色**：纸白、暖黄护眼、羊皮纸、豆沙绿护眼、深邃夜读（独立主题隔离）。
* **精细连续排版**：自由滑动调节字号（12–32 px）、行高（1.3–2.6×）、段落间距（0.25–1.60 em）、正文列宽（520–1040 px）、左右留白（12–96 px）及段首两字符缩进开关。
* **翻章零等待**：当前章加载完成后后台静默预缓存下一章，支持方向键 / `Space` / `PgUp` / `PgDn` 顺滑翻章、本地书签与阅读进度追踪。

### 4. 我的书库与账号同步
* **本地书库**：统一管理全部藏书、已缓存离线书籍、站点收藏、章节书签与最近打开记录。
* **账号同步**：支持站点账号密码登录，同步个人资料、在线书架、云端阅读历史与站内信；登录态自动附带至受限章节与目录请求，解锁登录后可读内容。

---

## 页面导览与快捷键

| 模块 | 说明 | 快捷键 |
|---|---|---|
| **浏览发现** | 全站检索、频道切换、标签面板与多维排序筛选 | `Ctrl + 1` |
| **榜单推荐** | 好书推荐、综合热度榜、新书榜、全站热门与最近更新 | `Ctrl + 2` |
| **我的书库** | 全部 / 已缓存 / 收藏 / 书签 / 最近打开 | `Ctrl + 3` |
| **下载与导出** | 四阶段进度看板、取消/重试、一键打开导出目录 | `Ctrl + 4` |
| **偏好设置** | 外观主题、并发数、导出路径、排版参数与缓存清理 | `Ctrl + 5` |
| **全局交互** | 折叠侧栏 / 返回上一页 / 快捷键一览 / 选卷下载 | `Ctrl + B` / `Esc` / `F1` / `Ctrl + D` |
| **阅读控制** | 上一章 / 下一章 / 放大缩小重置字号 / 加减书签 | `←` `→` `Space` / `Ctrl +=` `Ctrl +-` `Ctrl + 0` / `Ctrl + M` |

---

## 快速开始

### 方式一：下载预编译版本

前往本仓库 [Releases](../../releases) 页面，按系统下载对应压缩包解压即可使用（Windows 无后台黑框，绿色便携）：

* Windows (`x64`): `lnfdler-windows-amd64.zip`（含桌面端 `lnfdler-gui.exe` 与命令行 `lnfdler.exe`）
* Linux (`x64`): `lnfdler-linux-amd64.tar.gz`
* macOS (`Apple Silicon` / `Intel`): `lnfdler-macos-arm64.tar.gz` / `lnfdler-macos-amd64.tar.gz`

### 方式二：命令行 CLI 用法

```bash
# 搜索与浏览目录
lnfdler search [关键词] [--work lightnovel|original|fanfic|epub] [--tag 恋爱] [--status completed] [--sort score|words|updated]

# 查看全部站点标签
lnfdler tags

# 查看书籍分卷目录
lnfdler info <bookId>

# 终端直接阅读
lnfdler read <bookId> [章号]

# 导出 EPUB 3（支持指定卷号、按卷拆分、跳过插图）
lnfdler export <bookId> [卷号...] [-o 输出目录] [--volume-split] [--skip-images]
```

### 方式三：本地从源码构建

要求 **Go 1.27+**（三平台均纯 Go 构建，无需 C/C++ 工具链或 CGO）：

```powershell
# Windows (PowerShell)
.\build.ps1
```

```bash
# Linux / macOS / 跨平台交叉编译
./build.sh
```

```bash
# 运行全部静态检查与单元测试
go vet ./...
go test -count=1 ./...
```

---

## 网络与代理

站点 `www.lightnovel.fun` 部署在 Cloudflare 后面，**直连其 IP 会在 TLS 握手中途被重置**
（`wsarecv: An existing connection was forcibly closed`）。程序必须经代理访问站点。

代理解析顺序（显式优先）：

| 优先级 | 来源 | 说明 |
|---|---|---|
| 1 | 应用内设置 | 「偏好设置 → 网络与代理」，可选自动 / 自定义 / 直连 |
| 2 | 环境变量 | `HTTPS_PROXY` / `ALL_PROXY`，`NO_PROXY` 为排除表 |
| 3 | Windows 系统代理 | Internet 选项（`ProxyEnable` + `ProxyServer` + `ProxyOverride`），即浏览器实际使用的那份 |
| 4 | 直连 | 以上皆无时 |

因此**只要代理软件打开了「系统代理」开关就能连通**，不需要设置任何环境变量，
也不需要开启 TUN 虚拟网卡。

设置页的「当前链路」会显示本次请求实际使用的代理，并提供「测试连接」自检；
目录加载失败时可直接点「网络设置」跳转排查。

> 早期版本只读 `http.ProxyFromEnvironment`，而该函数在 `HTTPS_PROXY` 未设置时
> 恒返回直连（`NO_PROXY` 只负责排除、不会帮忙找代理），导致必须开 TUN 才能用。
> v1.0.3 起改为读取系统代理设置。

---

## 便携数据目录

程序默认将所有配置与缓存保存在可执行文件同级的 `data/` 目录下（若无写权限则自动回退到 `~/.lnfdler`）：

```text
data/
├── settings.json      应用、导出与阅读排版配置
├── account.json       登录会话凭证（本地保存）
├── account-data.json  在线书架与云端阅读历史镜像
├── library.json       本地书库与收藏记录
├── progress.json      章节阅读进度
├── bookmarks.json     阅读书签
├── history.json       最近打开记录
├── jobs.json          下载与导出任务队列
├── cache/             已下载书籍内容缓存
├── covers/            书封图片本地缓存
└── epub/              默认 EPUB 导出目录
```

---

## 云端自动打包（GitHub Actions）

仓库已内置自动化流水线：

* **持续集成** [`.github/workflows/ci.yml`](.github/workflows/ci.yml)：每次 `push` / `pull_request` 自动运行 `gofmt` 检查、`go vet`、全量单元测试，并验证三平台编译。
* **云端打包发布** [`.github/workflows/release.yml`](.github/workflows/release.yml)：
  * 推送版本标签（例如 `git tag v1.0.0 && git push origin v1.0.0`），或直接在 GitHub Actions 页点击 **Run workflow** 手动触发；
  * 自动构建 Windows / Linux / macOS 全平台压缩包及 `SHA256SUMS.txt` 校验文件，生成并发布至 GitHub Release。

---

## 开源协议与说明

本项目仅作学习与技术交流使用，内容数据来源于公开网络接口，作品版权归原作者及轻之国度所有。
