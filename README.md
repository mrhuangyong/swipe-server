# dir-serve

原名 Swipe；从 v0.3.0 起，主命令为 `dir-serve`。

一个面向手机的只读本地文件 HTTP 服务。当前文件夹即根目录，打开文件后可以像翻阅媒体合集一样连续上下滑动。

## 一键安装

自动从 GitHub Releases 下载当前系统/架构的最新稳定版（x64 / ARM64），校验 SHA-256 后安装，无需管理员权限、Go、Node.js 或 Docker。v0.3.0 起可直接执行 `dir-serve upgrade` 或 `dir-serve update` 自更新；旧版也可以再次运行同一安装命令升级。

**macOS / Linux** （终端）：

```bash
curl -fsSL https://raw.githubusercontent.com/mrhuangyong/swipe-server/main/install.sh | sh
```

默认安装到 `$HOME/.local/bin/dir-serve`，同时创建指向它的旧命令 `swipe` 兼容链接；如果不在 PATH 中，会为 Bash 或 Zsh 添加用户级配置。安装后打开新终端，或执行 `export PATH="$HOME/.local/bin:$PATH"` 使当前终端立即可用。

**Windows**（PowerShell 5.1 或更新版本）：

```powershell
irm https://raw.githubusercontent.com/mrhuangyong/swipe-server/main/install.ps1 | iex
```

默认安装到 `%LOCALAPPDATA%\Programs\Swipe\dir-serve.exe`，保留 `swipe.exe` 兼容命令并自动加入当前用户 PATH。如果正在运行的 Windows dir-serve 阻止替换程序，先停止相关服务，再重新运行安装命令。

安装完成后：

```bash
dir-serve --version
dir-serve --help
```

可选：设置环境变量 `SWIPE_VERSION`（例如 `v0.2.0`）安装指定版本；`SWIPE_INSTALL_DIR` 自定义安装目录；`SWIPE_NO_PATH=1` 不自动修改 PATH。脚本源码：[install.sh](install.sh)、[install.ps1](install.ps1)。如不希望直接运行在线脚本，可先查看源码，或从 [GitHub Releases](https://github.com/mrhuangyong/swipe-server/releases/latest) 下载对应安装包手动解压。

## 自动更新

```bash
dir-serve upgrade
dir-serve update             # 同 upgrade
```

自动查询 GitHub 最新稳定发行版、按平台下载并校验 SHA-256，然后替换当前可执行文件。已是最新或本机版本更高时跳过，不会降级；下载、校验或版本验证失败不覆盖旧程序。无需 Go、Node、Shell 安装脚本或管理员权限（前提是当前安装目录可写）；不会改变服务配置、开机登录启动记录或主动重启正在运行的服务。已运行服务需自行重启才能使用新版本；Windows 如果旧进程阻止替换，先停止相应服务再试。安装于系统目录时需要对应写权限。同一版本号的重复构建不重复安装。v0.2.x 及更早版本请先执行上面的一键安装命令一次，以添加新命令；旧 `swipe` 仍可使用。两个命令共享既有服务注册表、日志及登录启动设置，不迁移或删除这些文件。

## 使用

```bash
dir-serve                    # 当前目录，前台
dir-serve ./videos           # 指定目录
dir-serve -d                 # 后台运行
dir-serve --boot -p 9000     # 后台运行 + 开机登录启动（无需 -d）
dir-serve boot 9000          # 为运行中的服务开启自启动
dir-serve unboot 9000        # 取消自启动，不停止当前服务
dir-serve restore 9000       # 手动恢复指定自启动服务
dir-serve restore            # 恢复所有已保存服务
dir-serve -d -p 9000         # 指定端口后台运行
dir-serve -d --download      # 允许下载（默认关闭）
dir-serve -d -t "我的素材库" # 自定义网页标签及顶部标题（默认使用服务目录名）
dir-serve ls                 # 表格：PORT STATUS BOOT PID TITLE PATH URL
dir-serve upgrade            # 检查并升级
dir-serve update             # 同 upgrade
dir-serve stop 9000          # 停止指定实例
dir-serve stop --all         # 停止全部实例（保留自启动）
dir-serve remove 9000        # 停止并删除指定服务及自启动配置
dir-serve remove -a          # 停止并删除全部服务及自启动配置
dir-serve logs 9000          # 查看最近 100 行日志（运行中或最近一次已停止）
dir-serve logs 9000 -f       # 持续跟踪，Ctrl+C 只退出日志查看
dir-serve logs 9000 -n 200   # 查看最近 200 行
dir-serve --help
```

默认 8080，若占用自动向后寻找可用端口；显式 -p 指定的端口冲突会报错。支持目录参数前后混用。默认监听局域网，只读、免密；终端显示全部可用 IPv4 地址。手机与电脑同一 Wi-Fi 时访问对应地址。仅共享可信目录，切勿把整个家目录或含隐私的目录开放给陌生网络。使用 `dir-serve --host 127.0.0.1` 仅允许本机访问。

`dir-serve remove -a`（也支持 `--all`）会停止当前用户的所有 dir-serve/旧 Swipe 服务、删除保存的自启动记录，并取消系统登录启动入口；与 `stop --all` 不同，删除后不会在下次登录恢复。被浏览的文件/目录、历史日志以及其他程序的 HTTP 服务不会被删除或停止。

## 文件浏览

- 文件夹导航、文件名搜索、类型筛选、网格/列表、自然排序、修改时间/大小排序、升降序。预览页顶部支持目录树抽屉，按需加载文件夹、自动定位当前文件，可直接切换到其他目录文件，无需返回列表。开启包含子目录时，选中已有递归列表中的文件会保留原滑动序列。
- 默认浏览当前文件夹；设置内可打开包含子目录。文件列表中的当前排序/筛选就是滑动序列。
- 图片和视频支持按比例显示；视频缩略图按需解码，播放采用原生 HTML5，支持 Range 请求（可拖动进度）。
- 图片/视频/音频等单屏内容上滑下一项，下滑上一项；长文本、Markdown、PDF 和静态 HTML 先正常滚动，到达边界后下一次独立滑动换文件。切换文件时有 260ms 的纵向滑入/滑出动画（遵循系统减少动态效果设置），向下滑回上一份长文档时从其末尾继续。上一项、下一项按钮和桌面方向键也可操作。
- Markdown 自动排版，代码块支持一键复制围栏内的原文（局域网 HTTP 也可复制），PDF 使用本地 PDF.js 懒加载页，无外部 CDN；HTML 采用只读安全沙箱，禁用脚本、表单和外部资源。部分网页依赖动态脚本，无法完整显示。
- 未被浏览器支持的格式（例如某些 HEVC/MKV/HEIC、Office、压缩文件）在开启下载时提供原文件下载。默认关闭下载，隐藏下载按钮、屏蔽主动下载接口和不可预览文件的原始请求，并尽量关闭浏览器播放器的下载菜单。注意：可预览的内容必须传送给浏览器，因此不代表 DRM 或防复制。文本、Markdown 和静态 HTML 保留系统原生长按选字与复制，不受下载开关限制；选中文字时不触发滑动换文件，跨屏扩选仅限正文，不包含标题和底部导航栏。默认切换到视频自动尝试有声播放；若浏览器阻止有声自动播放，则退回静音自动播放，提供开启声音按钮。保留用户手动静音偏好，停止上一视频；不会自动切换下一文件。
- 默认隐藏点文件和符号链接；`--hidden` 可访问点文件，但仍禁止符号链接及服务管理状态。服务不修改浏览目录内的任何文件。

## 开机登录启动

`--boot` 自动使用后台模式，不需要额外 `-d`。每个自启动服务保存其目录（完整 PATH）、固定端口、监听地址、标题、下载及隐藏文件设置。保存的端口不会被其他 dir-serve 配置自动占用；如果端口被其他进程占用或目录不存在，恢复失败并保留 stopped/on 记录，不悄悄更换端口。`dir-serve stop` 停止本次运行，保留下次登录启动，`dir-serve unboot` 只取消自启动，不影响正在运行的服务。

- macOS：用户级 LaunchAgent（登录后运行）。
- Windows：当前用户的任务计划程序，登录触发，普通权限。
- Linux：systemd 用户级 unit；无 systemd 的桌面使用 XDG Autostart。

没有额外常驻管理进程。真正系统级开机、尚未登录即启动不在本版本范围；Linux 用户服务如需登录前运行需额外系统管理员配置。启动入口记录当前 dir-serve 可执行文件的绝对路径，移动/删除可执行文件前请先取消自启动并在新位置重新注册。自启动依然是默认免密局域网访问，谨慎选择目录及监听地址。

## 开发

Go 1.24+，Vue 3、TypeScript、Vite、PDF.js、Markdown-it、DOMPurify。运行时为含全部网页资源的单一 Go 可执行文件，无需 Node、Docker 或外部服务。

```bash
make build
make install
make test
```

若未全局安装 Go，本 Mac 项目内有经 SHA-256 校验的本地编译器 `.toolchain/go/bin/go`，可以 `make GO=.toolchain/go/bin/go build`。可使用标准 Go GOOS/GOARCH 交叉编译；目前 Mac arm64 是实际验证运行的平台。

状态及前后台日志位于 OS 用户配置目录下的 `swipe/services`，而非被浏览目录。管理通过随机令牌鉴别 dir-serve 实例，不会向不相关 HTTP 服务发送进程信号。访问日志包含启动/停止、请求路径、HTTP 状态、传输字节、耗时和客户端地址，不记录请求头、认证令牌或查询参数；历史日志保存在本机。

## 测试

`go test ./...` 验证路径、只读 API、范围请求和内容安全。浏览器测试使用本机 Chrome + Playwright Core；`web/test-browser.mjs` 配合测试 fixture 服务运行，验证实际 390×844 手机视口触控与桌面导航。Mac 安装 Chrome、FFmpeg、Python3 后可直接运行 `scripts/smoke-mac.sh`（先构建），自动生成虚拟测试文件并启动、验证、停止只监听本机的测试服务。用真实手机还需在同一 Wi-Fi 上打开启动时显示的地址进行最终体验验证。

## 自动打包（GitHub Actions）

每次推送分支、Pull Request 或手动触发都会先在 Windows、macOS、Linux 原生 Runner 构建前端，执行 Go 单元测试、vet、真实 CLI 后台启停、原生登录启动入口及一键安装器、自更新及服务删除集成测试，全部通过后打包：

| 平台 | 架构 | 产物 |
|---|---|---|
| macOS | Intel x64 / Apple Silicon ARM64 | .tar.gz |
| Linux | x64 / ARM64 | .tar.gz |
| Windows | x64 / ARM64 | .zip |

main 分支每次提交，在三系统测试和六平台打包全部通过后，会自动创建版本 tag 并发布到 [GitHub Releases](https://github.com/mrhuangyong/swipe-server/releases)，六个安装包和 SHA256SUMS 校验文件都可直接下载。Actions 运行详情仍保留 `swipe-packages` artifact。为兼容旧版自更新，六个压缩包的文件名保留 `swipe-*`，内部提供 `dir-serve` / `dir-serve.exe` 和旧名兼容程序；解压后把新命令放进 PATH 即可。推荐使用一键安装器以保持两个命令同步。macOS/Linux 需要可执行权限（打包已保留）。Windows 可把解压目录加入用户 PATH。此发行版不依赖运行时 Node.js、Go 或 Docker。

自动版本 tag 优先使用 main.go 中版本号（例如 v0.1.3）；同一版本再提交时使用 v0.1.3-build.<运行编号>，不会覆盖已发布的版本。其他分支、PR 和手动运行只构建产物，不自动发布。手动推送 v* 标签仍可按标签发布。
