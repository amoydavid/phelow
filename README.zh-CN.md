# Phelow

开箱即用的 Pi Roam macOS 桌面版：自带完整运行时、更安静的界面、一个设置弹窗——不需要任何开发者环境。

[English](README.md) | 简体中文

[![Release](https://img.shields.io/github/v/release/phelow-works/phelow)](https://github.com/phelow-works/phelow/releases/latest)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
![Platform: macOS · Apple Silicon](https://img.shields.io/badge/platform-macOS%20%C2%B7%20Apple%20Silicon-lightgrey)

Phelow 是 [Pi Roam](https://github.com/earendil-works/pi)（Earendil Works 出品的开源「一人一 Pi」agent 平台）的 macOS 桌面发行版，适合想在 Mac 上直接用 Pi Roam、不想配 Node 和终端的人：应用自带完整运行时，机器上什么都不用装、终端一步都不用敲，打开即跑，服务就位。在原封不动的上游核心之上，Phelow 自己带了三样东西：更安静的界面（Phelow Skin）、一个设置弹窗（Phelow Settings）、带你选好第一家模型提供商的首跑首页（Phelow Home）。壳是一个用 [mygo](https://github.com/egoist/mygo) 写的小 Go 程序，不改上游一行源码。

## 亮点

- **自带运行时**——官方 Node.js 26、上游 Pi Roam 核心、pi-env daemon 全在 `Phelow.app` 里面。服务就地从包里跑，不依赖、不借用机器上的任何东西。
- **更安静的界面**——Phelow Skin 隐藏原生标题栏、内容铺满窗口、常驻侧栏；皮肤随包内置、始终开着。
- **一个设置弹窗**——Phelow Settings 把上游散在几处的设置收进一个弹窗，按要办的事分类；左下角齿轮是唯一入口。
- **首跑直达能用的模型**——Phelow Home 的首跑一屏走完选模型提供商、会话默认值；之后同一页就是首页。
- **常驻托盘**——关窗只是隐藏。菜单栏图标显示后台服务在不在跑，可以重新拉起，还有「开机时启动」开关。
- **自动更新**——发布经 Ed25519 签名、走 GitHub Releases，能用增量包就用增量包；装完起不来会自动回滚上一版。
- **上游零补丁**——Pi Roam 原样进包。跟进上游新版本是重新打包，不是合并。

## 截图

![首跑：选择模型提供商](docs/screenshots/zh-first-run.png)

| 开始一个会话 | 会话进行中 | 设置弹窗 |
|---|---|---|
| ![开始一个会话](docs/screenshots/start.png) | ![会话进行中](docs/screenshots/chat.png) | ![设置弹窗](docs/screenshots/zh-settings.png) |

首跑与设置两张截自浏览器里的同一套运行时（1440 × 900）；中间两张是应用里的样子——没有原生标题栏，内容铺满窗口，红绿灯浮在页面上。

## 安装

需要 Apple Silicon 的 Mac，macOS 26.2 或更高版本（界面用到这一版 WebKit 才有的 API，与上游自家 macOS 壳同一约束）。

1. 从 [Releases](https://github.com/phelow-works/phelow/releases/latest) 页下载 DMG（名字形如 `phelow-<版本>-arm64.dmg`）。
2. 打开 DMG，把 **Phelow** 拖进「应用程序」。
3. 从「应用程序」启动 Phelow。

应用是 ad-hoc 签名、还没有公证，macOS 会拦第一次启动。放行一次即可：被拦之后打开「系统设置 → 隐私与安全性」，点「仍要打开」（旧版 macOS 也可以在 Finder 里右键 Phelow →「打开」），之后就能正常打开。

别从挂载的 DMG 里直接运行：应用就地运行自带的运行时，会检查自己所在的位置——在只读卷上会停下来，提示先拖进「应用程序」。

## 上手

- 首次启动会拉起自带的服务并进入首跑：选一家模型提供商、确认会话默认值，然后进编程应用；之后同一页就是首页。
- 应用住在菜单栏。左键托盘图标显示窗口（服务停了会先拉起）；右键是菜单：显示窗口、重新登录、启动/停止服务、开机时启动、检查更新、退出。
- 关窗（⌘W 或红色按钮）只是隐藏，服务继续跑。
- 退出（⌘Q 或托盘菜单）会问要不要连后台服务一起停，并记住你的选择下次当默认。

## 工作原理

Phelow.app 是一个小 Go 壳（用 [mygo](https://github.com/egoist/mygo) 构建，渲染交给系统 WKWebView），套着一层自带的运行时。启动时壳在包内找到运行时，先把自带的 Node 预热一次，再用它启动 Pi Roam 服务——`node .../pi-roam.js --pi phelow start`，家目录、登录 shell 环境。它跑在自己的进程组里、Pi Roam 自己再 fork 一个 supervisor，壳退了服务也不亡。壳随后拿一条一次性 owner 登录链接进服务的网页界面；同一个 webview 里，服务启动中显示壳自己的启动封面，哪一步失败就停在失败页——一句话原因加「重试」「打开日志」两个出口。壳的日志在 `~/Library/Application Support/Phelow/logs/phelow-shell-mygo.log`。

壳管的是名叫 `phelow` 的这个 Pi，每 10 秒探一次端口；托盘图标跟着变（实心点 = 在跑，空心点 = 停了），外部 `stop` 也会被探测到。页面从壳这里几乎拿不到任何能力：桥上只绑了一个原生选目录面板（只读的 `NSOpenPanel`）；退出、停服务这类壳控制从不暴露给页面。

**内置插件**。运行时里带三个 Phelow 插件：`phelow.skin`（界面）、`phelow.home`（首跑与首页）、`phelow.settings`（设置弹窗）。上游把内置插件目录下每个子文件夹都当插件，拷贝发生在装配 payload 这一步；同一步里，上游自己的 `home` 与 `onboarding` 插件源被剔除、由 `phelow.home` 顶上——它们的编译产物契约保留，因为上游 translations 插件要 import。`phelow.home` 沿用了上游 home 的身份：清单名 `pi.home`、应用 `pi.home.app`、落在 `plugins/home` 目录，所以依赖 `pi.home`、import 它契约或报 `homePart` 磁贴的第三方插件照常工作。这是唯一一处内容级替换，上游没有任何源文件被打补丁。皮肤是锁开的：每次 start 前壳往这个 Pi 自己的 `pi.json` 写 `plugins.on: ["phelow.skin"]`——上游定义的文件锁——插件页上它的开关变灰。三个内置插件都没有卸载入口，因为「卸载」只对可安装的插件源存在。

**打包了什么**，由 `scripts/assemble-payload.sh` 装配进 `Phelow.app/Contents/Resources/runtime/`：

| 内容 | 是什么 |
|---|---|
| `node/bin/node` | 官方 Node.js 26 二进制（上游为 Pi Roam 钉死的版本），装配时再核一遍校验和 |
| `pi-roam/node_modules/` | Pi Roam 核心（`@earendil-works/pi-roam`）及其依赖 |
| `pi-roam/node_modules/@earendil-works/pi-env/bin/` | Apple Silicon 的 pi-env daemon：Pi Roam 在它操作的机器上要跑的助手——本机，或经 SSH 连上的同款 Mac；别的平台的 daemon 有意不进包 |
| `pi-roam/node_modules/@earendil-works/pi-roam/plugins/` | 上游内置插件，加 Phelow Skin、Phelow Home、Phelow Settings |
| `build.json`、`manifest.json` | 这份 payload 来自上游哪个 build |

**数据在哪**——Phelow 沿用 Pi Roam 自己的布局，壳自己几乎没有东西：

| 路径 | 放什么 |
|---|---|
| `~/Library/Application Support/Pi/pis/phelow/` | 这个 Pi 的数据：会话、项目。应用菜单可以在 Finder 打开这个目录 |
| `~/.config/pi/server/phelow/pi.json` | 这个 Pi 自己的配置；壳的插件锁写在这里 |
| `~/Library/Application Support/Phelow/` | 壳自己的文件：`logs/phelow-shell-mygo.log`、退出行为的记忆 |

代码地图：

| 文件 | 干什么 |
|---|---|
| `mygo/main.go` | 壳：窗口与托盘、启动状态机、退出流程、登录项 |
| `mygo/runtime.go` | 找运行时、查运行位置、预热 Node、执行 start/stop/status/link 契约 |
| `mygo/parse.go` | 解析 Pi Roam 的输出：端口、一次性 owner 链接、日志路径 |
| `mygo/pluginlock.go` | 每次 start 前写插件锁（`plugins.on`） |
| `mygo/shellbridge.go` | 唯一绑定的方法：原生选目录面板 |
| `mygo/updates.go` | 更新检查与应用内安装流程 |
| `mygo/traystate.go` | 托盘状态机：运行中 / 已停止 / 探测中 |
| `mygo/shell/` | 壳自己窗口里的启动封面、失败页与驻留页 |
| `mygo/icons/` | 应用与托盘图标（`make.sh` 再生成） |
| `mygo/mygo.config.ts` | 打包配置：应用名、标识符、版本号、更新源 |

## 开发

前置条件——脚本实际会查的：

| 要什么 | 说明 |
|---|---|
| Node.js v26.15.1 | 钉死的版本；脚本把它放到 PATH 最前，别的版本直接拒绝 |
| Go ≥ 1.27.3 | 壳用（见 `mygo/go.mod`） |
| jq 与 rsync | 装配 payload、拷内置插件 |
| mygo CLI | `go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.17`；以 `mygo/go.mod` 里的版本为准 |
| 上游 checkout | `git clone https://github.com/earendil-works/pi`（默认 `~/code/projects/pi-roam`，`PHELOW_UPSTREAM` 可改）。它只是构建输入，绝不被改动 |
| pi-env daemon | checkout 的 `packages/env/bin/` 里要有 daemon，按上游文档的方式就位 |
| 插件仓库 | 三个内置插件，默认 `~/code/projects/pi-roam-plugins/<名字>`（`PHELOW_SKIN`、`PHELOW_HOME`、`PHELOW_SETTINGS` 可改） |

一条命令出包：

```sh
scripts/build-mac.sh              # payload 不在就先装配，出 Phelow.app + DMG
scripts/build-mac.sh --scratch    # mygo/build/ 里的 Phelow.app 正在运行时必须用这个
```

`.app` 和 `Phelow-<版本>.dmg` 默认落在桌面（`--out` 可改）。版本号的唯一来源是 `mygo/mygo.config.ts`。

想分步做的话：

```sh
scripts/build-pieces.sh                     # 上游打包 → pieces/<日期>/
PHELOW_FORCE=1 scripts/build-pieces.sh      # 同一天已有 pieces 时强制重打
scripts/assemble-payload.sh pieces/<日期>   # 校验 + 装配 payload/，装入内置插件
```

跑开发版，跑测试：

```sh
cd mygo
go run .              # 用仓库的 payload/，连名叫 phelow 的 Pi
go test ./...
go vet ./... && gofmt -l .
```

`go run` 认 [LAUNCH.md](LAUNCH.md) 里写明的环境变量：`PI_NAME`（连别的 Pi——测试一律用 `test-…`）、`PHELOW_PAYLOAD`（运行时来源）、`HOME`（数据与日志的根）。

改内置插件时，把插件工作区同步进 payload：

```sh
scripts/sync-plugin.sh phelow.skin    # 或 phelow.home、phelow.settings、--all
```

不经壳管服务：

```sh
PI_NAME=<名> HOME=<home> scripts/phelow.sh start|stop|status|link
```

`start` 幂等；`link` 打一条一次性 owner 登录链接。不带 `PI_NAME` 与 `HOME` 直接 `stop` 会停掉真的 phelow——务必显式带上。

发布流程一段话说完：在 `mygo/mygo.config.ts` 改版本号（壳功能 minor +1，纯上游跟进 patch +1），并在 `CHANGELOG.md` 加对应的 `## [x.y.z] - 日期` 小节——更新器拿它当 release notes。`scripts/release.sh` 同步内置插件、出包，把签名归档、增量包和更新清单暂存进 `feed/`（`--from-upstream` 从上游 pull 开始全量跑；`--scratch` 在克隆里出包，给正在运行的那个 app 让路）。`scripts/publish-release.sh` 把 GitHub Release 发出去，应用从这里更新。更新签名密钥用 `mygo keygen` 生成，永不进仓库。

项目布局：

| 路径 | 是什么 |
|---|---|
| `mygo/` | 壳（Go） |
| `scripts/` | 发行流水线与辅助脚本 |
| `payload/` | 装配好的运行时（构建产物，不进 git） |
| `pieces/` | 每天的上游打包产物（构建输入，不进 git） |
| `feed/` | 暂存的更新归档与清单（不进 git） |
| `docs/plan.md` | 架构与决策记录 |
| `LAUNCH.md` | 出包与运行的操作手册 |
| `CHANGELOG.md` | 版本历史 |

## 设计说明

[docs/plan.md](docs/plan.md) 是项目的唯一事实源：架构、每条编号决策的依据、每个里程碑实际跑下来的实测结论。[LAUNCH.md](LAUNCH.md) 是本机出包与运行的操作手册，[CHANGELOG.md](CHANGELOG.md) 记录每次改动及其原因。本 README 刻意不重复它们。

## 现状

- 今天能用的：macOS（Apple Silicon）上的完整应用——自带运行时、托盘常驻、首跑、设置弹窗、GitHub Releases 的 Ed25519 签名自动更新（含增量包）。
- 还没做：Developer ID 签名与公证——这也是 macOS 要你放行首启的原因。
- Windows 与 Linux：壳是纯 Go、装配管线按平台参数化，但没有任何构建、发行或测试。最多只能说「计划中」。

## 常见问题

**macOS 拒绝打开 Phelow，是坏了吗？**
没坏。应用是 ad-hoc 签名、未公证，Gatekeeper 会拦下所有没经 Apple 审核的应用首启。在「系统设置 → 隐私与安全性」里点一次「仍要打开」，再打开就好。

**已经拖进「应用程序」了，还是提示「请把 Phelow 拖进「应用程序」文件夹」？**
这是 0.15.7 及更早版本的问题：壳把系统的下载隔离标记误当成了没装好，0.15.8 已修。等托盘菜单出现「重启以完成更新 v0.15.8」点它；等不及就在终端执行 `xattr -dr com.apple.quarantine /Applications/Phelow.app`，再重新打开。

**要装 Node.js 吗？**
不用——这正是自带运行时的意义。应用带着 Pi Roam 要求的那个确切 Node 版本，从不借用 PATH 上的。

**Phelow 改 Pi Roam 吗？**
不改源码。payload 出自干净的上游 checkout；唯一的内容级替换发生在装配时——上游的 `home` 与 `onboarding` 插件源被剔除、`phelow.home` 顶着上游 home 的 `pi.home` 身份顶上（它们的编译契约保留，因为上游要 import）。

**内置插件能停用或卸载吗？**
不能。它们随运行时内置，壳每次启动都往 Pi 的 `pi.json` 写 `plugins.on` 把皮肤重新锁上——用的是上游自己的锁机制。想要原版 Pi Roam，直接用上游自己的发行版。

**数据在哪，怎么从头再来？**
会话与项目在 `~/Library/Application Support/Pi/pis/phelow/`，Pi Roam 自己的布局。重置：托盘菜单停服务，删掉那个目录（配置也要清就一并删 `~/.config/pi/server/phelow/`），再启动 Phelow。

## 参与

Issue 和 pull request 请用英文——我们在 GitHub 的 [phelow-works](https://github.com/phelow-works) 组织。报 bug 时附上壳日志（`~/Library/Application Support/Phelow/logs/phelow-shell-mygo.log`）最有用。

## 许可

MIT——见 [LICENSE](LICENSE)。捆绑 Pi Roam（MIT，© Earendil Inc.）、它的 pi-env daemon 与 Node.js（MIT）。「Phelow」名称与品牌归本项目所有。

## 致谢

- [Pi](https://github.com/earendil-works/pi) 与 Pi Roam，Earendil Works 出品——Phelow 发行的就是它。
- [mygo](https://github.com/egoist/mygo)——Phelow 所用的 Go 桌面壳。
- Phelow Skin、Phelow Home、Phelow Settings——提供界面、首跑首页与设置弹窗的三个兄弟插件。
