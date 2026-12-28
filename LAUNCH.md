# 构建与启动 Phelow 壳

Phelow 壳 = mygo 窗口 + 自带的 Node 26 + 原生上游 Pi Roam。本文件说明在本机怎么出包、怎么跑开发版、怎么测。
规划与决策在 `docs/plan.md`；这里只写操作。

## 0. 前置条件（本机已就绪，列作复现）

| 要什么 | 哪来的 | 用在哪 |
|---|---|---|
| Node **v26.15.1**（锁死的版本） | `~/.nvm/versions/node/v26.15.1/bin`（PATH 默认是 24，脚本自己会前置） | 上游打包 |
| `jq` | Homebrew | 装配 payload |
| Go **≥ 1.27.3** | 本机 1.27.4 | 壳 |
| mygo CLI | `go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.17` → `~/go/bin/mygo`（版本以 `mygo/go.mod` 为准；CLI 的 `init` 在本机会卡住，别用） | 打包 |
| 上游 checkout | `~/code/projects/pi-roam`（**源码只读**，只作构建输入；它的 `packages/env/bin/` 要有 daemon） | 打包 |

## 1. 出包（一条命令）

```sh
cd /Users/mac/code/projects/pi-roam-distro
scripts/build-mac.sh                      # → ~/Desktop/Phelow-<版本>.dmg
```

它做的事：`payload/` 不在就先装配 → 把 `payload/` 克隆进 `mygo/resources/runtime/` → `mygo build -platform darwin/arm64` → DMG 拷到桌面。全流程约 45 秒；.app 约 345MB、DMG 约 60MB。
版本号的唯一来源是 `mygo/mygo.config.ts` 的 `version`（改它再跑）。

上游更新后跟进：

```sh
git -C ~/code/projects/pi-roam pull           # 必要时 npm ci
scripts/build-pieces.sh                       # 在上游 checkout 跑它的 pieces:roam:local → pieces/<日期>/
scripts/build-mac.sh --rebuild-payload        # 重新装配（校验每件的 sha256）→ 出包
```

> 注意：这份 checkout 目前只有本地快照提交（没有真实 remote），「pull 跟进」要先给它接上 remote，见 `docs/plan.md` §7。

## 2. 跑开发版

```sh
cd /Users/mac/code/projects/pi-roam-distro/mygo
go run .          # 用仓库的 payload/，连名为 phelow 的 Pi
```

壳认这些环境变量（都有默认值，正常启动不用设）：

| 变量 | 作用 |
|---|---|
| `PI_NAME` | 启动/连接哪个 Pi（默认 `phelow`）。**测试一律改成 `test-…`**，别碰真的 |
| `HOME` | 数据和日志的根。测试配临时 HOME（`CFFIXED_USER_HOME` 同值） |
| `PHELOW_PAYLOAD` | 覆盖运行时来源（默认：包内 `Resources/runtime/` → 仓库 `payload/`） |
| — | 壳在每次启动前把这个 Pi 的 `~/.config/pi/server/<名>/pi.json` 里 `plugins.on` 加上 `phelow.skin`（上游的文件锁，D14）；已经锁着不写 |
| `MYGO_AUTOMATION` | 设成 socket 路径就打开自动化通道（`mygo-automation`）；`go run`/`go build` 的开发版才有，`mygo build` 的发布包自动剔除 |
| `PHELOW_TEST_CTRL=1` + `PHELOW_TEST_CTRL_FILE` | 测试控制通道（行协议：`state`/`tray-info`/`close-window`/`tray-click`/`tray-open`/`tray-close`/`tray-right-click`/`probe-now`/`quit`/`dom-text`…），端口写进那个文件 |
| `PHELOW_TEST_QUIT=stop\|keep\|cancel` | 退出时跳过三选弹窗 |

数据落点：Pi 的数据 `~/Library/Application Support/Pi/pis/<名>/`；壳的日志 `~/Library/Application Support/Phelow/logs/phelow-shell-mygo.log`；Pi 自己的配置 `~/.config/pi/server/<名>/pi.json`。

## 2b. 改皮肤（phelow.skin）

皮肤已内置进 payload（D14），**不要再往 `~/.config/pi/server/<名>/plugins/` 里 symlink 皮肤仓库**——那会和内置的那份撞名，上游把两份都拒，皮肤直接消失。

```sh
scripts/sync-skin.sh        # 皮肤工作区 → payload/…/plugins/phelow.skin/（拷贝规则和装配同一份）
# 然后在 Pi 里 Apply（或重启）生效
```

正式出包时皮肤随 `scripts/assemble-payload.sh` 进 payload；皮肤仓库默认在 `~/code/projects/pi-roam-plugins/phelow.skin`（`$PHELOW_SKIN` 可指）。皮肤的版本看 `payload/build.json` 的 `plugins`（包内 `plugin.json` 不带 version：上游规定内置插件的版本算 Pi Roam 的）。

## 2c. 改首页（phelow.home）

和皮肤同款的内置 + 同步机制：

```sh
scripts/sync-home.sh       # phelow.home 工作区 → payload/…/plugins/phelow.home/
# 然后在 Pi 里 Apply（或重启）生效
```

首页仓库默认在 `~/code/projects/pi-roam-plugins/phelow.home`（`$PHELOW_HOME` 可指）。注意：`assemble-payload.sh` 目前只自动装配 phelow.skin，phelow.home 靠 `sync-home.sh` 进 payload——出正式包前先跑一次 sync，确认 `payload/…/plugins/` 里两份都在。

## 3. 测试

```sh
cd /Users/mac/code/projects/pi-roam-distro/mygo
go test ./...            # 46 条：输出解析 8 + 托盘状态 6 + 运行位置检查 5 + 插件锁 22 + 带超时运行 5
go vet ./... && gofmt -l .
```

## 4. 不经壳管运行时

```sh
PI_NAME=<名> HOME=<home> scripts/phelow.sh start|stop|status|link
```

和壳调的是同一套命令（`start` 幂等、`link` 打一条 owner 登录链接）。**不带环境变量直接跑 `stop` 会停掉真的 phelow**——清理时必须显式带 `PI_NAME` 和 `HOME`。

## 5. 发布与自动更新

一次性：`gh auth login`（GitHub CLI 授权）+ `gh repo edit amoydavid/phelow --visibility public`（更新检查与开源都需要公开仓库，确认后执行）。

每个版本：

发布（有更新签名密钥后，`mygo build` 自动产出签名归档/manifest/delta）：

```sh
scripts/release.sh              # 全流程：同步内置插件 → 打包 → feed/ 暂存归档+manifest
scripts/release.sh --upload "rclone copy %s remote:updates.phelow.app"   # 含上传（manifest 最后传）
```

feed 托管在 `updates.url`（mygo.config.ts；构建时可用 `PHELOW_FEED_URL` 改写）指向的 HTTPS 目录——自有服务器、R2 等任何静态 HTTPS 均可，GitHub Releases 也可（`updates.github`）。更新签名私钥在本机 mygo 配置目录（`mygo keygen` 生成），**不进仓库**；丢了它已装应用就无法再更新。

每个版本出包后跑 `scripts/publish-release.sh`（上传归档 + manifest 到 GitHub Release 并发布）。已安装的应用：启动 30 秒后静默查一次 + 托盘「检查更新…」；有新版时菜单出现「下载并安装更新 vX」，确认后封面显示下载进度，装完自动重启（新包启动失败自动回滚上一版，mygo 内建）。

## 6. 纪律

- `~/code/projects/pi-roam` 上游源码只读；发行产物只落本仓库 `pieces/`、`payload/`。
- `~/code/projects/phelow` 与本仓库无关，不进构建、不引用。
- 真 phelow 的 Pi（端口 63217）不许停；测试用临时 HOME + `PI_NAME=test-*`，完事先 stop 再删目录。
- 验收看画面用 `mygo-automation screenshot`（不需录屏权限）；**它没有系统截屏替代品**，屏幕锁着时 WKWebView 不出画面。
- 仓库不主动提交，等用户发话。
