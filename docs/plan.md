# Phelow 壳（发行版轻壳）规划

> 本文件面向本仓库的读者与维护者：它是项目的唯一事实源——架构、每条决策的编号与依据（§4 D1–D16）、
> 各里程碑的实测结论（§6）。构建与启动的操作手册在 [`../LAUNCH.md`](../LAUNCH.md)；版本历史在
> [`../CHANGELOG.md`](../CHANGELOG.md)。许可见 [`../LICENSE`](../LICENSE)（MIT）。

状态：规划 v3，2026-12-27。本文件是这个仓库的唯一事实源；决策编号以 §4 为准。
用户定案（2026-12-27）：壳用 **mygo**（当天先定 Tauri → 实测「点两下」后换 Electron → 用 mygo 对照后定 mygo，见 D1）；**自带运行时是硬要求**（壳不依赖机器上的任何 node）；
**直接从 app 包跑、不复制**（D3）；**壳常驻托盘、关窗只隐藏**（D5）；**phelow.skin 内置且不可卸载**（D14，2026-12-27 晚追加）；
**构建输入用原生上游 checkout 的打包**（phelow 副本与本仓库无关）——上游更新后 `git pull` + 重跑 pieces 即可跟进。

---

## §0 一句话

Phelow.app：一个 mygo 轻壳（pure Go，系统 webview），自带 Node 26 + **原生上游** Pi Roam 核心 + pi-env daemon 的运行时，
常驻托盘、后台服务一直跑着，打开窗口即以 owner 身份进入 `phelow` 这个 Pi 的页面；上游 checkout 源码一行不改。

## §1 定位与边界

| 路径 | 角色 |
|---|---|
| `~/code/projects/pi-roam-distro` | **本仓库**：壳（mygo app，`mygo/`；Electron 对照版在 `electron/`）+ 装配脚本（`scripts/`）+ 本规划 |
| `~/code/projects/pi-roam` | **构建输入**：上游 checkout 原生打包——`pieces:roam:local` 从它出 pieces（产物只写 `--out` 到本仓库），`packages/env/bin/` 八系统 daemon 已就位。跟进上游 = 在这里 `git pull` + 重跑 pieces |
| `~/code/projects/pi-roam-plugins/` | 插件层，照旧经插件根挂载到 `phelow` 这个 Pi，壳不碰 |

`~/code/projects/phelow`（旧发行版副本）与本仓库无关：不进构建、不被引用（用户 2026-12-27 定）。

品牌分两层，都不碰源码：**app 级品牌**（名字、图标、窗口标题）落在壳里；**页面外观**归 `phelow.skin` 插件。
我们捆绑的就是上游怎么发我们怎么包的核心，源码零补丁。

## §2 已核实的先例（2026-12-27，全部对着源码/文档读出）

1. **上游已有同款轻壳** `apps/roam-mac`：SwiftUI + 系统 WKWebView，打包版自带运行时
   （README「The app carries its own Node and this commit's Pi Roam in `Contents/Resources/runtime/`」）。
   架构 = 薄窗口 + 自带 node + 受监督的 server。我们做的不是新发明，是把这套模式换成 Tauri 通用化。
2. **上游打包 node 和核心代码的机制**：`npm run pieces:roam:local`
   （`apps/roam/scripts/install-pieces.ts`）产出 dl 通道目录（`manifest.json` + `files/*.tar.gz`），
   三件 piece：node（官方 nodejs.org 二进制 + esbuild，对 `pins.env` 校验）、pi-env（八系统 daemon）、
   pi-roam（`release:roam:local` 的安装树 + 链接化）。详见附录 A。
3. **payload 装配的现成范本**：`apps/roam-mac/scripts/payload.sh` 逐件按 manifest 校验（size + sha256）
   后解包拼出运行时目录，断言零符号链接，写 `build.json`。逐条步骤见附录 B。
4. **启动契约的现成范本**：`PiKit/Sources/PiKit/LocalPi.swift`——复制 payload → 预热 node →
   `node dist/pi-roam.js [--pi <名>] start`（cwd=家目录、登录 shell 环境、有 deadline）→
   stop（≤30s，等结束）。supervisor 独立会话，Pi 活得比 app 久。详见附录 C。
5. **Electron 不可用的硬事实**：Electron 45（2026-12 最新）内置 Node 24.22.0，
   而 pi-roam 硬性要求 ≥ 26.15.1（`apps/roam/src/minimum-node.ts` 的 `MINIMUM_NODE`，不满足直接 exit 1）；
   26.15.1 还是 CVE-2026-143945（Node `JSON.parse()` 内存破坏）的修复版，Electron 的内置 Node 现在还带着洞。
   结论：无论选谁，server 都得用单独捆绑的 node 26 跑——Electron 唯一的卖点（自带 node）作废。
6. **Tauri 版本**：当前稳定 2.13.1（2026-12-12）。CVE-2026-42184 影响 ≤2.11，锁 `>= 2.12`，用 2.13.x。
7. **引擎一致性**：macOS 26.2+ 的 WKWebView 才有页面要用的 Navigation API（roam-mac README 明写，
   上游原生壳因此要求 macOS 26.2+、Apple Silicon only）。Tauri 在 macOS 用同一个 WKWebView，
   渲染行为与上游自家的壳一致；Electron 的 Chromium 是上游没按它调过的第二引擎。
8. **本机环境已就绪**：node v26.15.1（nvm）、jq（Homebrew）、cargo/rustc 1.99.1、
   上游 checkout `packages/env/bin/` 八系统 daemon 齐（`pi-env-android-arm64` … `pi-env-windows-x64`）——
   原生上游 `pieces:roam:local` 可直接跑，不需要补任何构建输入。

## §3 架构

### 3.1 进程模型（D3/D5 推翻后）

```
Phelow.app (mygo；壳常驻，托盘是它的家)
  ├─ 启动：找运行时 → Resources/runtime/（打包）或仓库 payload/（dev）→ 不复制，直接用
  ├─ 预热：<runtime>/node/bin/node --version     （一次；Gatekeeper 首次运行检查）
  ├─ 启动服务：<runtime>/node/bin/node <runtime>/pi-roam/.../dist/pi-roam.js --pi phelow start
  │        （幂等：已在跑只打一条新 owner link；fork 独立会话的 supervisor 后命令返回）
  ├─ 窗口 → login --link 拿新 owner link → 导航（签入后页面自跳根地址）
  ├─ 托盘：左键 = 显示窗口（服务没跑就先拉起）；状态点每 10 秒按端口探测刷新（D13）
  ├─ 关窗 / ⌘W / 红按钮 = 隐藏窗口，壳留在托盘
  └─ ⌘Q / 托盘「退出」= 退壳，问一句是否同时 stop 服务（stop ≤30s）
```

### 3.2 payload（运行时）布局

| 路径 | 来自 | 校验 | 说明 |
|---|---|---|---|
| `build.json` | 装配时写 | — | `{ commit, committedAt, node }`，标明这是哪个 build |
| `manifest.json` | pieces 通道的 manifest，原样拷入 payload（M1 起） | — | 自描述：sha256 写进壳日志标明 build（D9 作废后仅此用途） |
| `node/bin/node` | node piece（darwin-arm64） | piece sha256 + 二进制对 pins | 官方 Node v26.15.1 |
| `node/LICENSE` | 同上 | — | |
| `pi-roam/node_modules/` | pi-roam piece | piece sha256 | 核心代码在 `@earendil-works/pi-roam/dist/pi-roam.js`（1.11.0），含全部依赖 |
| `pi-roam/node_modules/@earendil-works/pi-env/bin/pi-env-<system>/` | pi-env piece × 8 | 每件 sha256 | 八系统 daemon（发给 SSH 机器用），真实文件夹替代 piece 里的链接 |
| `pi-roam/node_modules/@esbuild/darwin-arm64/bin/esbuild` | node piece 的 esbuild | 对 lock 版本 | 替换 pi-roam piece 里的同名；其余平台 @esbuild 删掉 |
| （整树） | — | `find . -type l` 为空 | 打包/签名不允许符号链接；piece 里的链接全部落实 |

实测体积（2026-12-27，上游核心 1.11.0）：**payload 502 MB**（node 141 MB + pi-roam 360 MB，35,246 个文件），pieces 全平台 355 MB。D3 推翻后 .app = Electron 壳（约 250 MB，含 Chromium）+ payload 502 MB ≈ **750 MB**，磁盘只有这一份，不再有 App Support 里的副本。`build.json.committedAt` 取 pieces manifest 的写盘时间（UTC）——快照 checkout 无上游提交时间可考（见 §7），不是上游提交时间。

### 3.3 磁盘布局（D3 推翻后）

| 位置 | 放什么 | 谁写 |
|---|---|---|
| `Phelow.app/Contents/Resources/runtime/` | payload 全部（node、pi-roam、daemon）——**直接从这里跑**，不复制 | `mygo build`（`mygo/resources/runtime/`） |
| `~/Library/Application Support/Phelow/` | 只有壳自己的东西：日志 `logs/phelow-shell-mygo.log`（Electron 版另写 `phelow-shell.log`） | 壳 |
| `~/Library/Application Support/Pi/pis/phelow/` | 这个 Pi 的数据 | pi-roam 自己（壳不选位置；与源码直跑的 phelow 共用，数据保留） |
| `~/Library/Application Support/Pi/pis/phelow/` | 这个 Pi 的数据 | pi-roam 自己（壳不选位置；与源码直跑的 phelow 共用，数据保留） |
| `~/Library/Application Support/Pi/runtime/<key>/` | （上游 Pi Roam.app 的副本位置） | 与我们无关，key 不同不会撞 |

### 3.4 启动契约（壳 ↔ pi-roam）

| 项 | 契约 | 依据 |
|---|---|---|
| 启动命令 | `<copy>/node/bin/node <copy>/pi-roam/node_modules/@earendil-works/pi-roam/dist/pi-roam.js --pi phelow start` | LocalPi.swift:159-171, 214-218；package.json `bin` |
| cwd | 家目录 | LocalPi.swift:165（`directory: .homeDirectory`） |
| env | 登录 shell 环境（读一次缓存）。M1 实现：`$SHELL -lc env` 输出用标记包裹解析（防 profile 打印噪声），8s deadline；`SHELL` 未设用 `/bin/zsh`；拿不到 PATH 时回退本环境并把 `/opt/homebrew/bin:/usr/local/bin:~/.local/bin` 前置——`phelow.sh` 同款，`env -i` 下实测可用 | roam-mac README「LoginEnvironment.swift」；LoginEnvironment.swift（上游用 `env -0`，行为等价） |
| 幂等 | 已在跑则不重启，只打一条新 owner link | LAUNCH.md §1；bin.ts:533 |
| stdout 解析 | start 的真实输出行（M1 对 1.11.0 实测定死）：`Pi Roam on <数据目录>, port <端口>. Open <owner-link>`——host 为 0.0.0.0 时端口后有 ` on every IPv4 interface (0.0.0.0)`；TTY 才多一行提示；插件失败另有 `failing:` 行。解析只认形态不认品牌词：端口 = 首个 ` port ([0-9]+)`，owner link = 首个 `https?://\S+`（实测形如 `http://127.0.0.1:<端口>/_pi-roam/sign-in/owner/#<token>`，一次性 10 分钟）；输出里没有 URL 即无 sign-in 插件，原文回显。`login --link` 的输出同一条 `Open <link>`，同正则。M2 补充：`pi.sign-in` 在上游是 BASE_REQUIRED（required-plugins.ts），本 payload 的 Pi 永远有 sign-in——「无 URL」形态实际到不了，解析器仍防御性认它（fixture 合成，见 M2 实测结论）；Pi 自己的 pi.json 在 `~/.config/pi/server/<名>/pi.json`（不是数据目录里） | bin.ts:702, 1655-1661；正则落在壳的 `mygo/parse.go`（与 phelow.sh 同一套正则，go test 有 fixture；Electron 版在 `electron/parse.js`） |
| owner link | `... --pi phelow login --link`：一次性 owner link，本机打开、10 分钟有效。**壳每次启动都经它进**（签入后页面自跳根地址）——壳的 webview 首次打开没签入过，直接进根地址会落在 Signed out；已签入时重签无害；菜单「重新登录」同一条路 | bin.ts:101-105；M2 实测结论 |
| 停止 | `... --pi phelow stop`，≤30s deadline，命令等 server 没了才返回 | LocalPi.swift:198-205 |
| 状态 | `... --pi phelow status`：端口、pid、supervisor、数据目录、版本、启动时间 | bin.ts 命令表 |
| supervisor | 独立会话，壳退出服务不亡 | roam-mac README「The supervisor has a session of its own」 |

## §4 决策记录

| 编号 | 决策 | 依据 | 状态 |
|---|---|---|---|
| D1 | **壳用 mygo（github.com/egoist/mygo v1.0.0-beta.17）**（2026-12-27 第三次定案：Tauri → Electron → mygo）。运行时仍用自带的 node 26 sidecar（M1 的 payload、脚本、启动契约全部复用） | **同一天两次推翻的原因都是点击**：① Tauri/WKWebView 有「点两下」问题（tauri#6781）→ 换 Electron；② 用户要求用 mygo 对照，**最小壳亲手验证点击一下就中**——mygo 同样用 WKWebView，所以 Tauri 的根因在 Tauri 自己的事件处理（mygo `WindowOptions.ConsumeActivationClick` 注释：默认激活点击也传给内容），不在 WebKit；之前「根因在 WebKit 内部」的结论是错的。**mygo 的优势**：pure Go 无 cgo，壳二进制 9MB（Electron 250MB）；.app 345MB（Electron ~800MB）；DMG 60MB（Electron 325MB，官方 130MB）；`mygo-automation` 能截窗口画面、发指针事件，验收不用靠人。**风险**：v1.0.0-beta.17 是 beta，API 可能变；macOS 渲染仍是 WKWebView（与上游原生壳同引擎，系统版本要求回到 26.2+，见 D7）。Electron 版保留在 `electron/` 作对照和回退 | 已定 2026-12-27（推翻 v2 的 Electron） |
| D2 | 自带运行时是 M1 硬要求，不是后置里程碑 | 用户 2026-12-27 明确「我需要自带运行时的」；pi-roam 的 min-node 检查让「借机器的 node」本来就不可靠 | 已定 |
| D3 | **直接从 app 包的 `Contents/Resources/runtime/` 跑，不复制**（2026-12-27 推翻「先复制到 App Support」）。前提：app 从可写卷的正常位置运行（`/Applications`）。壳启动时检查，不满足就提示「拖到 Applications」而不是复制 | 上游复制 runtime 的三条理由全是**分发场景**的：① Developer ID 签名/公证——我们将来分发时对 payload 的 Mach-O 逐个 `codesign`（Tauri 版打包已验证这条路），不靠复制绕过；② 从只读 DMG 卷 / quarantine translocation 路径运行——正常安装到 /Applications 后不存在，加检查兜底；③ Sparkle 自动更新替换包时二进制在跑——v1 没有更新。用户 2026-12-27：「每次都复制太傻了」。收益：启动路径少 500MB I/O 和约 7 秒，磁盘少一份副本，少一个 key 状态要维护 | 已定 2026-12-27（推翻 v1）；检查条件 2026-12-29 由 D29 修订（不再看 quarantine 属性） |
| D4 | Pi 名固定 `phelow`，数据目录沿用 `Pi/pis/phelow` | 壳只是同一个 Pi 的另一个启动器：数据、插件挂载、现有会话全部保留 | 已定 |
| D5 | **壳常驻 + 托盘**（2026-12-27 推翻「关窗即退」）：关窗/⌘W/红按钮 = 隐藏窗口、壳留在托盘；⌘Q 或托盘「退出 Phelow」才退壳，退出时问一句是否同时停服务。托盘图标带状态点（绿 = 服务在跑，灰 = 停了），左键单击 = 显示窗口，服务没在跑时点一下会拉起 | 用户 2026-12-27：「系统托盘有个图标，表示后台服务在跑了的状态，也可以从托盘快速唤起主窗口，服务就可以一直跑着，窗口打开就更快」。服务和壳是两个进程，壳常驻托盘才有地方显示状态；否则壳退了托盘也没了，服务在跑却没指示 | 已定 2026-12-27（推翻 v1） |
| D6 | **构建输入 = 上游 checkout 原生打包**；上游更新后随时跟进（`git pull` → 重跑 `build-pieces.sh`，key 变则自动换副本目录）；phelow 副本与本仓库无关、不进构建 | 用户 2026-12-27 定案「使用原生上游的打包进壳，上游更新后随时跟进」；品牌只落壳 + phelow.skin 管页面外观，源码零补丁 | 已定 |
| D7 | v1 平台 = darwin-arm64 only；macOS 版本回到系统 WebKit 的要求（mygo 在 macOS 用 WKWebView，页面依赖 WebKit 26.2 的 Navigation API → macOS 26.2+，与上游原生壳同约束） | D1 改 mygo 后的推论（Electron 自带 Chromium 时不受此约束，mygo 不自带）；装配脚本按平台参数化，Windows（WebView2）留口不排期 | 已定（D1 第三次修订） |
| D8 | 更新 v1 手动换包；updater 开关学上游「feed URL + 公钥两件齐才启用，缺一构建失败」 | v1 没有更新通道；留标准接口，接了就生效 | 已定 |
| D9 | ~~副本目录 key = manifest sha256~~ 随 D3 作废（不再有副本）。manifest 的 sha256 只保留一个用途：写进壳日志，标明这次跑的是哪个 build | D3 推翻后无副本可命名 | 已作废 2026-12-27 |
| D10 | esbuild 取 node piece 的二进制替换 pi-roam piece 的；其余平台 @esbuild 删 | payload.sh 同款，保证 esbuild 与 node 版本同源且经校验 | 已定 |
| D11 | 实测一律用临时 HOME（`CFFIXED_USER_HOME`）另起 test Pi，最后才连真 `phelow` 数据做只读核对 | 用户数据不是试验田（见 see-the-screen-before-done 同款纪律） | 已定 |
| D12 | 开机自启做成托盘菜单里的开关（默认关）；开启 = 登录时壳静默启动到托盘、不开窗口，服务按 D5 拉起 | 用户要「千方百计优化体验」；默认关是因为自启是用户该主动选的事。Electron `app.setLoginItemSettings(openAsHidden: true)` | 已定 2026-12-27 |
| D13 | 服务状态变化要反映到托盘：壳每 10 秒探一次端口（`status`），服务挂了/被外部 stop 了图标变灰、tooltip 改文案；不在壳里另做自动重启（supervisor 已经在做，壳别重复） | 托盘「表示后台服务在跑了的状态」是用户的原话；探测比订阅事件简单且对「被外部 stop」也有效 | 已定 2026-12-27 |
| D14 | **phelow.skin 内置进发行版，且不可卸载、不可停用**（2026-12-27 用户：「我需要内置phelow.skin插件且不可卸载」）。两步，都不改上游一行：① 装配 payload 时把皮肤从它的仓库拷进包内 `…/pi-roam/plugins/phelow.skin/`（上游把 `plugins/` 下每个子目录当内置插件：`plugins/package.json` 的 `chord.plugins: ["*"]`）；② 壳在每次 `start` 前往这个 Pi 自己的 `~/.config/pi/server/<名>/pi.json` 写 `plugins.on: ["phelow.skin"]`（上游定义的「文件锁」） | **不可卸载**：上游的卸载（remove）只对「插件源」存在（删 `<数据目录>/plugin-sources/` 下的链接），内置插件不属于任何源，插件页上没有卸载入口。**不可停用**：必装列表 `BASE_REQUIRED` 写死 6 个（`required-plugins.ts:27-34`），没有 env / pi.json 键 / manifest 字段可以追加；设备策略的 `plugins.required` 要写系统级 `/Library/Application Support/Pi/pi.json`（要管理员权限、全机生效——会连累同一台机器上不带皮肤的其他 Pi），「拖进应用程序」的安装方式给不了。`plugins.on` 是 Pi 自己那层的键，裁决序 required > locked（denied > ALWAYS_ON > pi.json off/on）> 应用开关 > manifest default（`plugin-switches.ts:112-135`）：锁上后插件页的开关变灰，`pi-roam plugin off` 和 agents 的开关工具都被拒。**不选「改 payload 里编译后的必装列表」**：那是对上游代码打补丁（违背源码零补丁），而且必装插件坏了会拒绝整个启动——皮肤还在迭代，不该让一个皮肤 bug 把整个应用拖死；锁的方式下皮肤坏了只是被跳过并报告。**代价与边界**：(a) 用户手改 pi.json 删掉那行，下次启动壳会补回（启动之间的那次运行里开关是自由的）；(b) 同名插件在内置和用户插件目录各有一份时**内置的赢**、用户那份被上游丢掉（实测 2026-12-27；Chord 发现层「a name an earlier root has already」——`plugin-selection.ts:285` 的 duplicate 只管进了候选表的文件夹，被 Chord 先挡掉的不在其中），壳启动时查到只记一句提醒，不替用户删文件；(c) 皮肤从此随 payload 走，改皮肤要重新装配或跑 `scripts/sync-skin.sh`，不再能靠 symlink 热挂。§7「壳不做任何插件特判」相应收窄为：壳只认「发行版自带插件」这一张清单（拷进 payload + 锁开），不特判任何插件的内部 | 已定 2026-12-27 |
| D15 | **壳窗口隐藏原生标题栏**（2026-12-28 用户：「顶部标题栏使用 mac 自己原生的不是很精致。你看像 zcode/codex 都没有这样的标题栏」）：`mygo.TitleBarHiddenInset`（页面铺满窗口，红绿灯压在页面自己的顶行上，空 NSToolbar 让顶条可拖）；页面让位与拖拽区由 phelow.skin 用 mygo 注入的 `--mygo-titlebar-*` 变量与 `--app-region: drag` 实现，变量只在壳窗口存在，浏览器模式零影响 | 上游原生壳走的是另一条路：SwiftUI 透明工具条 + host-bridge（`piHost` script message handler）双向消息，页面自己测让位、回答指针是否控件——mygo 不暴露 script message handler 给远程页面，复刻不了；mygo 的 `--app-region` 引擎（壳层监视按下、页面标拖拽区、豁免原生交互元素）是同一问题的等价解，且是 mygo 官方支持的形态。红绿灯不挪位（上游也不挪），页面左端让位 | 已定 2026-12-28 |
> 仓库整理（2026-12-28，开源准备）：`electron/` 回退壳已移除并归档到仓库外 `~/code/projects/phelow-electron-legacy.tar.gz`；本仓库只含 mygo 发行版。Electron 时代的实现与实测见 M2/M2.5 与 CHANGELOG 0.2.0–0.5.1。

| D16 | **选目录用 macOS 原生面板，不用页面内目录浏览器**（2026-12-28 用户：「新建项目的时候…选择目录…使用了页面内的交互…交互并不是很好」）：壳经 `mygo.Bind(Shell{})` 暴露唯一方法 `PickFolder(start, title)`（内部 `mygo.Dialog.Open{Directory:true, Parent:壳窗口}`，面板以 sheet 挂在壳窗口上，带「新建文件夹」）；皮肤在页面里接「选择」按钮调 `window.mygo.call("Shell.PickFolder", …)`，**没有 window.mygo（浏览器）就回退上游的页面内浏览器，行为不变** | 桌面应用里原生 NSOpenPanel 是用户预期的交互（侧栏收藏/最近/搜索/新建文件夹，页面内自绘是浏览器时代网页拿不到系统面板的妥协）；mygo Bind 的信任模型默认允许壳窗口里每个页面调用（ipc.go handleCall），所以服务面**刻意最小**：只有这一个只读、无副作用的方法，壳控制类（quit/stop）绝不进桥 | 已定 2026-12-28 |
| D22 | **更新检查的定时档位与默认**（2026-12-29，0.15.0）：自动检查三档 4 / 24 / 168 小时、**默认 24**；启动 30 秒后首查（持久化的最近一次**成功**检查距今 < 1 小时则按档位点查，不挤在启动时）；每次尝试后的下一次 = 尝试时间 +（成功 ? 档位 : 1 小时），手动检查同算一次尝试；偏好与最近检查落盘 `mygo/updates.json`（坏文件当默认）。调度走**墙钟**：每 10 分钟比一次墙钟，Mac 睡眠时 Go 定时器不走、醒来靠墙钟补 | 固定「每天一次」的老办法把失败重试和用户改主意都写死；档位给「常用机器一天一次 / 重度用户四小时 / 轻度一周一次」三种就够，档位之外报错（防止页面乱传）。墙钟补是 Mac 笔电的刚需（合盖过夜醒来就该把错过的检查补上） | 已定 2026-12-29 |
| D23 | **后台发现＝安静告知，绝不用对话框、也不用系统通知**（2026-12-29 推翻 0.12.0 的「弹窗告知 → 确认后下载」）：静默检查发现新版本只动三处——托盘菜单行（「下载更新 vX」）、托盘 tooltip（「 · 有可用更新 vX」）、页面事件（`phelow:update`）；检查失败只写日志。更新路径上**绝不**出现 `mygo.Dialog.Message`（无父窗口的应用模态弹窗弹出期间**所有窗口都点不了**；长 CHANGELOG 原文塞 NSAlert 还会溢出），也**绝不** `showShell()` 切封面页 | 0.12.0 的 `offerUpdate` 用 `Dialog.Message`（Parent 空）把整个应用模态卡住，几个版本的 CHANGELOG 拼一起塞 Detail 也放不下；自动更新是后台事务，用户没要求时任何打断（弹窗/通知横幅）都是打扰。告知的三个落点都是用户主动看才有、不看不挡路 | 已定 2026-12-29 |
| D24 | **自动下载做成开关，默认开；跳过版本不再自动下载**（2026-12-29）：`autoDownload` 默认 true（发现未跳过的新版立即后台下载，装好静待重启）；设置里可关，关了之后「下载更新 vX」只手动触发。托盘/设置可对某个版本「跳过」（持久化 `skippedVersion`）：该版本不再自动下载；feed 出现**不同**版本号时跳过记录自动失效、恢复正常通知 | 下载是一百六十多 MB 的整包归档（payload 332MB 的 gzip 包；有增量包时只有 2MB 级），默认自动备好让「重启即新版」成立；开关给计量网络/磁盘紧张的用户。跳过是用户对**那一个版本**的否决，不是对更新的否决——新版本号出现时用户当年的否决对象已经不存在了 | 已定 2026-12-29 |
| D25 | **安装与重启分离：装好 ≠ 重启**（2026-12-29 推翻 0.12.0 的「装完立刻 `App.Relaunch`」）：`Install` 成功只把状态置 `ready`（托盘行变「重启以完成更新 vX」、tooltip 变「 · 更新已就绪，重启后生效」），**不**自动重启；失败落 `error`（人话原因进状态的 `error` 字段，设置节可重试），**不** `fail()` 不接管窗口；下载进度只经页面事件与托盘行（「正在下载更新… N%」）体现 | 更新打断的是用户正在做的事——写了一半的会话、看着的页面，装完就重启等于应用自己决定什么时候可以丢工作现场。用户挑时机（关掉手头的事再重启）才是桌面应用的礼节。失败也不抢窗口：设置节里有原因和重试，封面页是启动状态机专用，不掺和更新 | 已定 2026-12-29 |
| D26 | **更新详情由设置弹窗承载，壳只出数据与事件**（2026-12-29）：壳不画任何更新 UI（封面页的 update 进度 pane 已删），皮肤在设置弹窗的「更新」节画版本/日志/进度/偏好。壳 ↔ 页面契约：Bind 的 `Shell` 服务加 `UpdateStatus / UpdateSetPrefs / UpdateCheck / UpdateDownload / UpdateSkip / UpdateRelaunch` 六个方法（状态快照见 `UpdateStatus` 的 JSON，字段名即契约），壳每次状态变化经 `Page().Eval` 推 `window` 的 `phelow:update` CustomEvent（`detail = {status, action}`），Pi 页加载完成补推一次，下载进度节流（≥2% 或 ≥500ms）；`action:"open"` 只在托盘「检查更新…」时发（意为把设置弹窗开到「更新」节）| 上游的设置弹窗已经是唯一的设置入口（0.14.0），版本号、更新日志（Markdown 渲染）、进度、偏好开关这些详情控件 skin 都有现成组件；壳再画一套就是两处维护。托盘「检查更新…」时 `revealWindow()` + `action:"open"`，!enabled（开发版/安装位置不可写）也走这条路（设置节解释原因），不再弹「开发版」对话框 | 已定 2026-12-29 |
| D27 | **Shell 桥服务面扩张与 `UpdateRelaunch` 的 ready 门**（2026-12-29）：桥从「一个只读 PickFolder」扩到六个更新方法——Bind 的服务对壳窗口里**每个页面**都可调（ipc handleCall 的信任模型），更新动作本身是页面该有的能力所以进桥；但 `UpdateRelaunch` 带「退出」性质（杀进程换包），**必须以 state==ready 为门**，其余方法无门槛（读状态无副作用、检查/下载/跳过都是幂等且可从状态看出来的动作）| 服务面的原则没变：进桥的都是「页面作为应用 UI 的一部分该能做的事」。`Relaunch` 特殊在它结束当前进程——被恶意/出错页面随口调到就是数据丢失风险；ready 门把「杀进程」限定在「新版本已下载校验好、重启零风险」这一种状态，等价于托盘菜单项的可达条件 | 已定 2026-12-29 |
| D28 | **更新后的那次重启要把后台服务也换成新核心**（2026-12-29，0.15.2，用户：「是的，更新后要启用新核心。」；0.15.0→0.15.1 实机踩到：壳已是新版、新皮肤没生效——插件与核心都是 Pi 启动时在旧进程里加载的，旧服务被新壳沿用，用户得手动停一次服务）：`Install` 成功进 `ready` 时落标记 `mygo/update-restart`（与 updates.json 同目录，假模式不写）；壳 `boot()` 在探测之前消费它——`status` 见服务在跑就 `stop` 等端口关（≤5s），随后照常走 `start` 用新运行时的 CLI 拉起；没服务在跑直接起。标记在 `Install` 成功时就落（不等点「重启」）：用户点重启或自己退出重开都是「下次启动」。ready 提示文案随之改（settings 0.5.2：「会同时重启后台服务，正在进行的对话会中断」） | 两个进程（壳 .app 与 Pi 服务）各自从包里读代码：更新换掉的是包，旧 Pi 进程不死就一直服务旧核心与旧插件；不换服务，任何随包发的皮肤/插件/核心改动都要等用户手动停服务才生效。放「下次启动」而非 install 完成时立刻换：用户挑的时机是重启（或下次打开），不在下载完成那刻打断正在进行的事 | 已定 2026-12-29 |
| D29 | **运行位置检查不再把 quarantine 属性当拦截条件**（2026-12-29，0.15.8；用户：「修改，发版。我没有签名。」）。D3 的检查从此只认两件事：payload 所在位置不可写（只读卷 / 磁盘镜像），或可执行文件 / payload 落在 quarantine translocation 的路径段 `/AppTranslocation/` 下——两者都报 `readonly`、同一句「正在从只读位置运行」。`xattr -p com.apple.quarantine` 那一半整个删掉（连带 `defaultRunXattr` 与「系统对这个位置的 app 还没放行」文案） | 0.15.7 真机（2026-12-29 晚）：朋友从 GitHub 下 DMG、拖进「应用程序」、放行后打开，停在「请把 Phelow 拖进「应用程序」文件夹」。用 0.15.7 的 DMG 复现：给 DMG 打隔离属性 → 挂载 → ditto 拷出，app 带 `0083;…`、payload 可写 → 旧检查判 `quarantine`。隔离属性只是「可能被 translocation」的旁证：网上下载的 app 每个文件都带着它，用户放行后也不消失——系统只把旗标从 `0083` 改成 `01c1`（本机 /Applications 里几十个早已放行的 app 内外文件都还带着 `01c1;…`，含两个 ad-hoc 签名的）；没有 Developer ID 签名/公证时尤其如此（用户明说目前没有签名），拿它当拦截条件等于把每一个装对了的新用户**永久**拦在门外。D3 要防的两件事本来就能直接查：只读位置查可写性（本就如此），translocation 查路径。此前 M3 的首启实测是在「隔离属性清除后」做的，这条真实路径没测过。单测：只读 / translocation（exe 与 payload 两处）/ 相似路径不算 / 正常 / dev 放行五态 mock，加一条真实 xattr 用例（带 `0083;…` 的 app 不再是问题）；生产包实测记在 §6 M3 实测清单 | 已定 2026-12-29（修订 D3 的检查条件） |

## §5 壳的状态与托盘（界面草图）

正常态没有壳 UI——就是纯页面（系统 webview 全幅）。壳只画两种非正常态，外加一个常驻托盘：

启动中（按实际步骤换文案，D3 推翻后两步：准备启动 → 连接服务）：

```
┌──────────────────────────────┐
│                              │
│           ◆ Phelow           │
│                              │
│        正在准备启动…          │
│       准备启动（1/2 步）       │
│                              │
└──────────────────────────────┘
```

失败态（原因一句话 + 出口两个）：

```
┌──────────────────────────────┐
│                              │
│           ◆ Phelow           │
│                              │
│         启动没有成功          │
│   （一句话原因，如：校验不对）  │
│                              │
│    [ 重试 ]      [ 打开日志 ]  │
│                              │
└──────────────────────────────┘
```

运行位置不对时（D3 新增的失败文案，按钮换成「打开「应用程序」文件夹」）：

```
┌──────────────────────────────┐
│                              │
│           ◆ Phelow           │
│                              │
│     请把 Phelow 拖进          │
│       「应用程序」文件夹        │
│   （从磁盘镜像或只读位置运行时） │
│                              │
└──────────────────────────────┘
```

托盘（D5，菜单栏右侧的常驻图标）：

```
菜单栏：  …  ◆●  ◆○  …              ● 绿 = 服务运行中   ○ 灰 = 已停止
              │
              └─ 左键 → 显示窗口（服务没跑先拉起）
                 右键 ─┬─ 显示 Phelow
                       ├─ 重新登录
                       ├─ 停止服务 / 启动服务      （按当前状态二选一）
                       ├─ ☐ 开机时启动            （D12，默认不勾）
                       ├─ ─────────────
                       └─ 退出 Phelow…
                            │
                            └─ 弹窗（D5）：「同时停止后台服务？」
                               [ 停止并退出 ]  [ 只退出 ]  [ 取消 ]
                               （答案记下来，下次默认）
```

- 「打开日志」指向壳自己的日志文件（壳不硬编码 pi-roam 的文件路径，学上游把 pi-roam 报错末行的
  `; see <路径>` 解析出来）；重试从失败的那一步继续。
- 服务已在跑（重开窗口）：不显示启动态，直接进页面，秒连。
- 窗口菜单栏照旧有「Phelow 服务」子菜单（停止 / 打开数据目录 / 重新登录），和托盘菜单共用同一批处理函数。
- 菜单停止后的驻留：窗口不关，导航回壳页显示「服务已停止」+ [启动 Phelow]（停止只停服务，壳还开着，得有地方站着）；托盘同时变灰（D13）。

## §6 里程碑

每个里程碑收尾照 crew 纪律：实现的人自己跑测试、写几行 CHANGELOG、把实测清单亲自过一遍，约十来分钟。

### M1 运行时闭环（纯脚本，无壳）——自带运行时在这里落地

新增：`scripts/build-pieces.sh`、`scripts/assemble-payload.sh`、`scripts/copy-runtime.sh`、`scripts/phelow.sh`（start/stop/status/link）、`CHANGELOG.md`；`pieces/`、`payload/` 进 `.gitignore`。

1. `build-pieces.sh`：在上游 checkout 根跑 `npm run pieces:roam:local -- --out <repo>/pieces/<日期>/`
   （构建由脚本自己完成；发行产物只落本仓库，checkout 不写任何发行产物）；
   前置校验：上游 `packages/env/bin/` 八 daemon 在位（缺了就停，提示用上游 `apps/roam-mac/scripts/nightly-daemons.sh` 或 Cargo 补——那是上游文档化的构建输入流程）；
   PATH 需 node v26.15.1（上游 checkout 本来就按它跑）。
2. `assemble-payload.sh <pieces-dir>`：按附录 B 八步装配出 `payload/`，每步校验失败即停。
3. `copy-runtime.sh <payload>`：复制到 `~/Library/Application Support/Phelow/runtime/<key>/`（key=manifest sha256，已存在则复用），预热 `node --version`（30s deadline）。
4. `phelow.sh start`：spawn 启动命令（§3.4 全套契约），解析 stdout 的端口 + owner link 并打印；`stop`/`status`/`link` 对应各命令。

- 自动测试：装配八步的每个断言（piece 校验、零符号链接、esbuild 就位、`node --version` 输出 v26.15.1）；start 幂等（连跑两次第二次不重启只出新链接）；stop 后端口探测无响应；`login --link` 拿到的链接 curl 200。
- 实测清单（我自己，临时 HOME `CFFIXED_USER_HOME=/tmp/phelow-shell-test-XXXX`）：
  1. 裸环境证明：`env -i` 下（PATH 无任何 node）走完 copy→warm→start，页面 curl 200——自带运行时的直接证据；
  2. 临时 HOME 里 start → owner link 打开 → 建一个会话 → stop → start，会话还在；
  3. 最后连真 `phelow`：start（幂等不重启）→ 浏览器开 owner link 确认数据/插件完好 → 不停它
     （上游核心版本比源码直跑旧版新时，数据迁移 pi-roam 自己管，见上游 `apps/roam/docs/migrate.md`）。
- 产出量一次：payload 目录大小、.app 预估体积，回写 §3.2。

**M1 实测结论（2026-12-27，全部通过，证据在 `.logs/`）**：
- pieces 构建 ~6 分钟（预估 10-30 分内），全平台 pieces 355 MB；上游快照干净（无 `-dirty`）；构建用钉死的 v26.15.1。
- 装配八步全绿：十件 piece 逐件核 size+sha256、`bin/node` 二进制对 `pins.env` 再核、整树零符号链接、esbuild 换同源二进制且 `@esbuild/` 只剩 darwin-arm64、八件 pi-env 全落实、`build.json` 与 manifest 一致、`node --version` = v26.15.1；payload 502 MB（§3.2）。
- copy-runtime：APFS clone 优先（`cp -cR`）、同 key 复用、预热 `--version` 须报 v26.15.1（30s deadline）。
- start 幂等：同 pid/同端口，只打新链接；stop 后端口无响应（`/dev/tcp` 探测 + curl 拒连）；`link`（`login --link`）非交互出链接。
- 会话持久（临时 HOME，PI_NAME=test-m1）：owner token 交换出会话（POST `/…/sign-in/owner/`），stop → start 后旧会话仍被认——对坏 token 的 POST 带旧会话回 403 `{"signedIn":"Mac"}`、不带回 `{}`。
- 裸环境证明：`env -i HOME=<临时HOME> PATH=/usr/bin:/bin`（PATH 无任何解释器）走完 copy→warm→start→页面 200→stop，全程不依赖机器上的 node。
- 静态检查：shellcheck 0.12.0（本机未装，用官方临时二进制）0 findings；裸 `node `/`npx` 调用 grep 0 命中。
- 连真 `phelow`：`status` 先确认未在跑；start 无迁移报错（1.11.0 直接受 2026-12-24 的数据，未走 `apps/roam/docs/migrate.md` 流程）；owner link curl 200；status 报数据目录 `~/Library/Application Support/Pi/pis/phelow`；插件根 `~/.config/pi/server/phelow/plugins/phelow.skin` 在（挂载原本缺失，按插件层 LAUNCH.md 重建 symlink）；幂等 start 同 pid；**保持运行，未停**。

### M2 壳（Tauri 窗口）——**已被 Electron 取代，见 D1 与 M2.5**；保留本节作历史

> 2026-12-27：Tauri 版在 macOS 上有解决不了的「点两下」问题（tauri#6781），先换 Electron，再用 mygo 对照后定 mygo（D1）。
> M2.5 删掉 `src-tauri/`；本节和下面的「M2 实测结论」记录的是 Tauri 版的实现与实测，**不再是要做的事**。
> 启动契约（§3.4）、封面页（§5）、菜单设计被 Electron 版原样继承。

1. Tauri 2.13.x 脚手架：产品名 `Phelow`、bundle id `dev.phelow.app`、窗口关闭即退（旧 D5）、payload 进 resources；
   Rust 工具链 1.99.1 已在位。
2. Rust 侧状态机：copy → warm → start（解析 stdout）→ navigate(owner link)；每步失败进失败态，重试从失败步续。
3. 两种非正常态的封面（§5 草图）；正常态隐藏一切壳 UI。
4. 单实例（tauri-plugin-single-instance）：二次打开只聚焦已有窗口。
5. 菜单三项（§5）；stdout 解析逻辑与 M1 的 `phelow.sh` 同源（抽成一处）。

**M2 实测结论（2026-12-27，全部跑通；与计划不同处如实列出）**：
- 脚手架：npm 装 `@tauri-apps/cli`（构建器），crate `tauri 2.13.1`（锁 ≥2.12 满足）；壳页面 `src/`（index.html + shell.js + shell.css，无框架无构建步），Rust `src-tauri/`（parse.rs 解析、runtime.rs 契约、shell.rs 状态机/菜单）。产品名 Phelow、identifier dev.phelow.app、窗口标题 Phelow、关窗即退（D5）、单实例插件二次只聚焦。
- **resources 映射**：`{"../payload": "runtime"}`（普通目录映射）。**计划没写的坑**：glob 形式（`../payload/*`）在 tauri-utils 里跳过目录，只有两个顶层 json 落地——必须用目录映射（walk 保留结构）；dev 下 tauri-build 也会把 resources 复制进 `target/debug/runtime`，壳的 payload 解析按序取第一个**完整**候选（manifest+build.json+node 齐）：`PHELOW_PAYLOAD` 覆盖 → bundle 的 `Contents/Resources/runtime/` → 仓库 `payload/`，dev 用仓库 payload 与计划一致。
- .app 核实：`Contents/Resources/runtime/` 501MB、35,246 个文件（与 payload 逐一对应），bundle 407MB；bundle 二进制在临时 HOME + 裸 PATH（/usr/bin:/bin，无任何 node）冷启动全程通过——M1「裸环境」证据链对 .app 成立。
- 状态机实测（临时 HOME、PI_NAME=test-m2）：冷启动 clone 约 7 秒（`/bin/cp -cR`）→ 预热 v26.15.1 → start 出端口+owner link → 导航 → owner 签入后页面重定向（page load 日志全程）；关壳重开走 status 探测直连端口页（秒连，无启动态）；菜单停止（钩子驱动，见下）stop → 端口探测不再应答 → 驻留「已停止」页 → 重开壳服务拉起（同端口、新 owner link）。
- **kill supervisor 的实录**：`kill -9` supervisor 后 worker 变孤儿（ppid 1）**继续服务**，壳重开探测到在跑 → 直连（这是对的行为，服务确实活着）；supervisor+worker 全 kill 后重开壳自动重启成功，不出现失败态。失败态用真故障演示：换掉副本的解释器 → 「准备启动失败：预热失败：node --version 退出 1；fake broken node: cannot run」一句话原因上屏；修好后重跑 boot（与「重试」按钮同一入口 spawn_boot）成功。
- fixture：真实录到 0.0.0.0 后缀与 `failing:` 行两种；「无 URL」形态录不到——`pi.sign-in` 是上游 BASE_REQUIRED（required-plugins.ts），pi.json 的 plugins.off 关不掉（实测两次），该 fixture 按上游 bin.ts:707 的打印形态合成进 cargo test 并注明。cargo test 8 项全绿。
- **GUI 自动化的边界（如实）**：本环境 AXPress 按不动任何菜单（对照实验连 Finder 的都无反应），screencapture 无屏录授权只出壁纸；窗口证据改用 CGWindowList（1100×741 在屏）+ 壳日志 + page load 事件 + curl 200。菜单处理代码经 `PHELOW_TEST_STOP/RELOGIN/OPEN_DATA=1` 测试钩真实跑通（跳过确认弹窗；弹窗本身未自动化）；菜单结构经 AX 枚举核对（「Phelow 服务」三项 + app 菜单 About/Quit + 编辑/窗口）。
- **动作子菜单命名「Phelow 服务」**（计划只说菜单项）：与 app 菜单同名的子菜单在 bundle 的 AX 树里混叠成两个相同内容，独立命名后清晰。
- 壳日志在 `~/Library/Application Support/Phelow/logs/phelow-shell.log`（每步一条：probe/copy/warm/start/stop/page load/FAILED）；IPC 面只有 shell_retry、shell_open_log 两个命令且只对本地壳页开（capabilities 无 remote），远端页面拿不到任何壳能力。
- **主对话验收补看画面（2026-12-27），发现并修复两处视觉 bug**：子代理的日志证据能证明状态机正确，但封面长什么样没人看过——在内置浏览器里加载同一套壳页面 DOM、驱动 `__phelowSetState` 逐状态查看，发现：① **四个 pane 同屏叠显**——`.pane { display:flex }` 把 UA 样式表对 `hidden` 属性的默认处理盖掉了（作者样式 > UA 样式），加 `.pane[hidden] { display:none }` 修复；② **深色模式白底白字**——`body` 背景透明，真壳的 WKWebView 默认画白底，CSS 出的却是浅色字；改为 CSS 自画背景（`--bg`：浅 #ffffff / 深 #1e1e20），不赌窗口默认值。修复后逐状态复核：每个状态恰好一个面板可见（evaluate 枚举 + 截图双证），失败态与 §5 草图一致；bundle 已重打包带上修复。
- **真实使用暴露（用户首次打开壳，2026-12-27）**：服务已在跑的秒连路径直接进根地址，但壳的 webview 是全新的、从未签入 → 落在「Signed out」页（M1 查实会话是 Bearer 存 localStorage，不走 cookie，所以服务端在跑不等于这个 webview 签入了；M2 的热启动实测没抓到，因为测试里同一临时 HOME 的 webview 在冷启动时已签过）。修复：秒连也先 `login --link` 拿新 owner link 导航（签入后页面自跳根地址；已签入时重签无害，过期会话顺带自愈），拿不到链接才退回根地址。§3.4 的 owner-link 契约从「冷启动用」改为「每次启动都用」。

- 自动测试：cargo test 覆盖 stdout 解析（用 M1 实测录下的真实输出做 fixture）；单实例。
- 实测清单（我自己，临时 HOME）：
  1. 删掉 `~/Library/Application Support/Phelow/` → 冷启动壳，三步启动态走完进页面；
  2. 关壳 → 重开，秒连（无启动态）；
  3. 菜单「停止 Phelow」→ 端口没了 → 重开壳服务被拉起；
  4. 手动 `kill` supervisor 后重开壳：失败态显示原因，重试成功；
  5. 二次 `open -a Phelow` 只聚焦不重复。
- 与 M1 一起复测「裸环境」证据链（.app 在无 node 机器语义下仍能起）。

### M2.5 体验调整：Electron 壳 + 不复制 + 托盘常驻（2026-12-27 用户定的三件事）

**前提**：M2-Electron（`electron/`）已跑通——parse 8/8 测试过、冷启动三态走完、用户上手确认点击一下就中（Tauri 的「点两下」在 Electron 上消失，与 Chromium 26/26 的证据一致）。本里程碑改三处行为，都对应一条推翻的决策。

1. **去复制（D3）**：`runtime.js` 的 `ensureCopy` 整段删掉，启动直接用 `Resources/runtime/`（打包）或仓库 `payload/`（dev）。保留两样：`usablePayload` 的完整性检查（manifest + build.json + node 齐）、manifest sha256 写进日志。新增**运行位置检查**：payload 所在卷只读（`fs.accessSync(W_OK)` 失败）或 app 带 quarantine 属性（`xattr -p com.apple.quarantine`；**D29 起去掉这一半**，改为识别 translocation 路径段 `/AppTranslocation/`）→ 失败态改文案「请把 Phelow 拖进「应用程序」文件夹再打开」，不复制。`copy-runtime.sh` 和 `phelow.sh` 里对应的复制步骤同步去掉（脚本的 `start` 直接用 `payload/`）。
2. **托盘常驻（D5）**：`main.js`——`window.on('close')` 拦成 `hide()`（`app.quit()` 流程里放行）；`Tray` 用一张 16×16 模板图（黑/白两版，macOS 菜单栏自动反色），图标右下角叠状态点；左键单击 = 显示窗口（服务没跑先走 boot）；右键菜单：显示 Phelow / 重新登录 / 停止服务 / 开机启动（勾选项，D12）/ 退出…。`⌘Q` 和托盘「退出」走同一条路：弹一次「同时停止服务？」三选（停 / 不停 / 取消），答案记进 userData 下次默认。
3. **状态探测（D13）**：10 秒一次 `status` 命令（已有 `statusPi`），结果刷托盘图标 + tooltip（`Phelow · 运行中` / `Phelow · 已停止`（用户 2026-12-27：端口是内部细节，不展示））。探测失败（命令超时）不改状态，连续 3 次失败才变灰。
4. **开机自启（D12）**：托盘菜单勾选项 ↔ `app.setLoginItemSettings({ openAtLogin, openAsHidden: true })`；自启启动时不开窗口，只在托盘出现 + 拉服务。
5. **收尾**：`src-tauri/` 整个删掉（Tauri 版的历史在 git 和本文件里）；CHANGELOG 0.4.0；`.gitignore` 加 `electron/dist/`。

- 自动测试：`node --test`——parse 8 项不变；新增「运行位置检查」的判定函数单测（mock 只读 / quarantine / 正常三态）；托盘 tooltip 文案的生成函数单测（跑/停/探测失败中三态）。
- 实测清单（临时 HOME + `PI_NAME=test-tray`，我自己做）：
  1. 冷启动到页面后关窗（红按钮）→ 托盘图标还在、`pgrep` 壳进程还在、服务端口还在；
  2. 托盘左键 → 窗口回来，不重新 boot（秒开）；
  3. `⌘Q` → 弹三选 → 选「停」→ 壳退、端口没了；选「不停」→ 壳退、端口还在；
  4. 外部 `phelow.sh stop` → 10 秒内托盘变灰、tooltip 变「已停止」→ 托盘左键 → 服务拉起、窗口出来；
  5. 开机启动勾上 → `osascript -e 'tell application "System Events" to get the name of every login item'` 里有 Phelow → 取消勾选 → 没了；
  6. 把 .app 放进只读 DMG 镜像里打开 → 失败态显示「拖进应用程序」文案（有 hdiutil 就做，做不了就记为目检项）；
  7. 冷启动计时：从 `open` 到页面加载完，对比 M2-Electron 的数字（预期少约 7 秒）。
- **真机核对**（最后一步，连真 `phelow`）：托盘在、状态绿、关窗再开秒连；不动服务。

**M2.5 实测结论（2026-12-27，全部通过；证据 = 壳日志 + 控制通道回包 + `electron/test/tray-live.mjs` 逐条 PASS 输出）**：

- 单测 19 项全绿（`node --test electron/test/`：parse 8 不变 + 运行位置检查 5 + 托盘状态/tooltip 6）。
- 实测清单七条（临时 HOME + `PI_NAME=test-tray`）：
  1. 冷启动到页面后关窗（`BrowserWindow.close()` 经控制通道触发）→ 壳进程 pgrep 在、托盘对象在（图标非空）、tooltip「运行中 · 端口 X」、端口仍应答、`isVisible()=false`；
  2. 托盘左键（`tray-click`，与真点击同一处理函数）→ `isVisible()=true`，日志 `boot gen` 计数不变（无第二次 boot）；
  3. 退出三选三条路各过一遍（`PHELOW_TEST_QUIT=stop|keep|cancel` 驱动，跳过弹窗）：停 → 壳退且端口没了；不停 → 壳退且端口在（事后手动 stop）；取消 → 壳不退、端口在；
  4. 外部 `scripts/phelow.sh stop` → **4 秒**后托盘变「已停止」（10 秒一跳，下一跳即判，远快于 30 秒上限）→ 托盘左键 → 2 秒 `boot done` 服务拉起，托盘回「运行中 · 端口 X」；
  5. 开机自启勾上 → `getLoginItemSettings().openAtLogin===true` → 取消 → `false`。系统侧枚举（osascript System Events / `sfltool dumpbtm`）在本机挂起（自动化权限/慢），未取得第二证据；遗留核对：末态 off + 旧版 `LoginItems.plist` 不存在。SMAppService 对未签名 dev 二进制的读写往返实测可用；
  6. 只读 DMG（APFS 700m、payload 拷入后 `chmod -R a-w`、`PHELOW_PAYLOAD` 指入）→ 壳页 moveneeded 态，DOM 文本核对含「请把 Phelow 拖进「应用程序」文件夹」「打开「应用程序」文件夹」，日志记「运行位置不对（readonly）」，服务未被拉起；做完卸载删镜像；
  7. 冷启动计时（进程起步 → `boot: done`，日志打一行）：1321–1376 ms。M2-Electron 的复制路径约 7 秒，D3 后少了这一步，符合预期。
- **真机核对**（连真 `phelow`，全程不动服务）：托盘在、tooltip「Phelow · 运行中 · 端口 63217」；关窗 → 托盘留、窗口藏；托盘左键 → 窗口回来秒连（`boot: done (probe fast path)` 532 ms，无重启）；状态 `piUrl=http://127.0.0.1:63217/?app=pi.home.app`（页面在）。
- 与计划不同处（如实）：
  1. **托盘状态点的「绿/灰」落成实心/空心**：macOS 模板图只吃 alpha（菜单栏自动反色），颜色表达不了——§5 草图的 ●/○ 正好是实心/空心，按它做；真彩色留 M3 换正式图标时议。
  2. **「文件名带 @2x」用 `addRepresentation({scaleFactor:2})` 实现**（位图直接画，同一效果免落盘两个 PNG 文件），不是磁盘文件名。
  3. **Tray 不用 `setContextMenu`**（那样左键也弹菜单，左键「显示窗口」就没了）：`click` = 显示窗口、`right-click` = `popUpContextMenu(现建菜单)`，勾选框状态每次弹出读自系统。
  4. **退出弹窗（NSAlert 模态）期间主进程事件循环停摆**：控制通道、日志、10 秒探测全部暂停，弹窗关了才恢复。真弹窗有一次实弹记录（CGWindowList：410×437 对话框窗口在屏）；自动化走 `PHELOW_TEST_QUIT` 钩。Electron/macOS 的模态行为，非壳 bug，影响限于弹窗在屏的几秒。
  5. `status` 对没在跑的 Pi 输出 `not running` 且**退出 1**（实录）——探测慢路按「输出无端口即没在跑」判，不把退出非 0 当探测失败。
  6. dev 的位置检查只豁免「仓库 `payload/`」这一处；`PHELOW_PAYLOAD` 指去别处（如只读 DMG）仍检查——否则第 6 条没法在 dev 下测。
  7. `phelow.sh` 同步去复制：`pick_payload` 直用 `payload/`（认同一个 `PHELOW_PAYLOAD` 钩子）；`copy-runtime.sh` 删除。
  8. **事故（如实记）**：收尾清理时一次**不带临时 HOME 环境**的 `phelow.sh stop` 把真 phelow 停了，随即发现并用 `phelow.sh start` 拉回：同端口 63217、数据目录 `~/Library/Application Support/Pi/pis/phelow`、页面 200、版本 1.11.0。违背了「不许 stop」纪律，已恢复；教训是清理脚本必须显式带 `PI_NAME`/`HOME`。

**M2.5 瘦身（2026-12-27，用户要 DMG 小）**：`assemble-payload.sh` 装配后新增瘦身步骤，payload 501MB → 331MB，DMG 473MB → 356MB。砍：非 `$PLATFORM` 的 daemon（`pi-env` 的 `localDaemon()` 按 `process.arch` 取；`deployDaemon` 给 SSH 远程机器用——砍了别的系统，连非 arm64 机器时部署会失败，有意取舍）、`*.d.ts` / `*.map`、docs/test/examples/`*.md`。**不砍任何 `src/`**：第一次砍了 `pi-roam/src` 启动就炸（`src/web/public/` 是运行时 readFile 读的网页资源），所有包的 src/ 合计才 14MB。不砍 `pi-roam/plugins/` 的 .ts（内置插件源码，esbuild `tsconfigRaw:"{}"` 现场编译，不查类型）。装配脚本加了断言：`plugins/` 的 .ts 数量 >100、`src/web/public` 在、`dist/src/api/v1/index.js` 在。验证：临时 HOME 起 Pi + 浏览器打开首页和编程应用（全部内置插件加载）正常；从 DMG 拷出的 .app 裸 PATH 启动 1.8 秒进页面。

> **2026-12-29 修正（与上述计划不同处）**：`docs/` 一刀切砍漏了两样运行时读者——shipped-docs 按包根 `docs/<topic>.md` 供 `pi:<topic>` 官方指南 14 篇（docs 插件，读不到就当没有），scaffold（`pi plugin new`）按 `docs/recipes/rc-counter/` 读模板。`@earendil-works/pi-roam/docs/` 现已加进保护名单（约 2.5MB，连同 recipes），`.md` 删除规则同步放行；装配断言核对 `docs/pi-roam.md`、`writing-plugins.md`、`target-api.md`、`recipes/rc-counter/plugin.ts` 四篇。其余依赖包的 docs/README 无运行时读者，照旧砍。payload 332→334MB。

### M2.6 mygo 完整版（2026-12-27，用户定 mygo 为后续框架）

**起因**：用户要求用 mygo 做对照壳。最小壳（`mygo/main.go` 早期版本：窗口直连真 Pi + 托盘）用户亲手验证点击一下就中——mygo 同样用 WKWebView，证明 Tauri 的点两下根因在 Tauri 不在 WebKit（之前判断错了）。用户随后定案「使用 mygo 作为后续框架」。

1. 代码在 `mygo/`：`main.go`（boot 状态机、窗口、托盘、菜单）、`runtime.go`（payload 查找/完整性/运行位置检查/预热/登录环境/start-stop-status-link/端口探测）、`parse.go`（端口与 owner link 解析）、`traystate.go`（托盘状态机与 tooltip）、`shell/`（壳封面页，`src/` 的副本）。**前端零构建**：Go → 页面用 `Page.Eval` 调 `__phelowSetState`，页面 → Go 用 `phelow-action://retry|open_log|open_applications` scheme，`OnWillNavigate` 拦截。不用 `Bind`（Pi 页面和壳封面共用一个 webview，Bind 做不到隔离）。
2. 行为照 Electron 版：每次启动经 owner link；不复制（D3）；关窗只隐藏、托盘左键显示、退出三选（D5）；开机自启勾选项（D12）；10 秒探测刷 tooltip、不显示端口（D13）。日志 `~/Library/Application Support/Phelow/logs/phelow-shell-mygo.log`。
3. 打包：`mygo/resources/runtime/` 放 payload（`cp -cR ../payload`），`mygo build -platform darwin/arm64` 出 .app + DMG（lzma 压缩）。
4. Electron 版保留在 `electron/` 作对照和回退；`scripts/build-dmg.sh` 改用 `-format ULFO`（lzfse——官方 DMG 小的根因是压缩格式不是内容：官方 .app 526MB 什么都没砍，DMG 130MB）。

- 测试：`go test ./...`（parse 8 + runtime-location 5 + tray-state 6，从 JS 版原样搬）。
- 实测清单：冷启动封面截图、关窗托盘在、托盘左键秒开无二次 boot、外部 stop 托盘变灰后左键拉起、从 .app 裸 PATH 启动、只读 DMG 触发「拖进应用程序」。**点击不测**（用户 2026-12-27：「不要再测试双击问题了，mygo 不存在这个问题」）。
- 体积（2026-12-27）：壳二进制 9MB；.app 345MB；**DMG 60MB**（Electron 325MB，官方 130MB）。
- **M2.6 实测结论（2026-12-27，主对话自己验收，不照搬子代理汇报）**：
  - `go test -count=1 ./...` 19/19、`go vet`、`gofmt` 干净。发布包里 automation 插件确实被剔除：`go version -m` 显示 `-tags=mygo_nodownload,mygo_noinspector`（`mygo build` 的生产构建自动加；带插件的开发版用 `go build` 才有）。
  - 托盘（控制通道 + `mygo-automation trays/tray/tray-menu`）：tooltip「Phelow · 运行中」不带端口；关窗 → `winVisible:false`、壳进程和托盘都在；托盘左键 → 窗口回来、日志 `boot: done` 计数不变（无二次 boot）；右键菜单六项齐全（显示 Phelow / 重新登录 / 停止服务 / ☐开机时启动 / 分隔线 / 退出 Phelow…）。
  - 外部 `phelow.sh stop`（显式带 `PI_NAME`/`HOME`）→ 9 秒内 tooltip「Phelow · 已停止」→ 托盘左键 3 秒拉起、同端口。
  - 从 .app 裸 PATH（`PATH=/usr/bin:/bin`、临时 HOME）启动：payload 取自 `Contents/Resources/runtime/`、预热 v26.15.1、`boot: done` 1456ms、页面 200，Pi 的 node 进程路径在 .app 内。
  - 只读 DMG 挂载后直接打开：停在「请把 Phelow 拖进「应用程序」文件夹」（dom-text 逐字核对）、日志 `FAILED (gen 1): 运行位置不对（readonly）`、**没有拉起服务**。
  - 隔离：测试 Pi 的数据目录在临时 HOME 下（`…/Pi/pis/test-accept`）、端口与真 Pi 不同；真 phelow（63217）全程 200。
  - 封面画面：主对话**自己的运行**（修后的开发版，2026-12-27 20:08）截到了封面①「正在连接服务…」、封面②「正在准备启动… / 连接服务（2/2 步）」（各一帧，连截 4 帧一致）和签入过渡页「Signing in…」，亲眼看过无叠显、无白底白字；「拖进应用程序」态和进页面后的首页（含首次运行的「选择模型提供商」引导页）看的是子代理截的真实窗口（`/tmp/phelow-mygo-run/`）。**锁屏的边界**：验收时屏幕锁着（`lsappinfo front` = loginwindow），嵌入的封面页照常出画面，但 Pi 的页面在锁屏/被完全遮住时 `visibilityState=hidden` 不渲染（系统的正常行为，不是 bug），所以主对话自己的运行里 Pi 首页没画出画面——这一张和下面「真实鼠标验托盘」两项，挂在后台脚本里等「解锁 + 键鼠闲置 5 分钟」自动补（`/tmp/phelow-accept/after-unlock.sh`；第一次等了 4 小时屏幕一直锁着超时，2026-12-28 凌晨重挂成 12 小时，并把插件页截图一并加进去）。
  - **验收发现并修掉一个真 bug（子代理没测出来）**：右键菜单弹出后菜单一直挂在状态栏项上，AppKit 对挂了菜单的状态栏项左键也弹菜单、不再发点击——**用户右键过一次之后，托盘左键就再也显示不了窗口**。根因：右键处理器先 `SetMenu(m)` 再 `PopUpMenu()`，而 mygo 的 `PopUpMenu` 收起后只是把弹出期间换上的那份还原成「之前那份」，之前那份正是 `SetMenu` 挂上的。子代理的自动化「托盘点击」直接调处理函数、绕过原生路径，所以测不出。修法：`PopUpMenu()` 返回后紧跟着 `SetMenu(nil)` 摘掉（`trayRightClick`）。依据是三段独立 AppKit 实验（Swift，和 mygo darwin 层同款调用）：① 没菜单 → `performClick:` 触发 action；② `setMenu:` 挂上菜单后 → `performClick:` **不触发 action、阻塞在菜单跟踪循环直到收起**（同时证明 `PopUpMenu` 是同步的、不会重入递归）；③ 挂上再 `setMenu:nil` → action 重新可达。**待补**：解锁后用真实鼠标在托盘上「右键一次 → 左键」验一遍（控制通道已加 `tray-right-click` 走真实处理器）。
  - 版本收口：子代理把它当「对照版 0.1.0 / 实验性」，用户定案后改成 **0.6.0**（接产品线 0.5.1 → 0.6.0；`mygo.config.ts` 的 version、CHANGELOG 标题、`main.go` 头注释一并改）。成品 `~/Desktop/Phelow-0.6.0.dmg`（59.6MB，.app 345MB）；旧的 `Phelow-mygo-0.1.0.dmg`、Electron 的 0.5.0 / 0.5.1 是历史对照，删不删由用户定。
  - 与 Electron 版的四处偏离（均无害，记在 CHANGELOG）：退出答案存 `App Support/Phelow/mygo/`；托盘右键现建现弹（现多一步摘菜单）；开机自启只有 `SetOpenAtLogin`（自启不开窗靠 `WasOpenedAtLogin()` 分支）；关于面板未定制（M3 连图标一起）。

### M2.7 内置 phelow.skin 且不可卸载（2026-12-27，D14）

1. 装配：`scripts/assemble-payload.sh` 新增「发行版自带插件」一步（瘦身之后、断言之前），拷贝规则在 `scripts/lib/builtin-plugins.sh`：从 `$PHELOW_SKIN`（默认 `~/code/projects/pi-roam-plugins/phelow.skin`，**第二个构建输入**）拷 `plugin.json`、`*.ts`、`*.tsx`、`catalogs/`、`README.md` 到 `<payload>/pi-roam/node_modules/@earendil-works/pi-roam/plugins/phelow.skin/`；不拷 `.git`、`DESIGN.*`、`CHANGELOG.md`、`scripts/`；拷贝里的 `plugin.json` 去掉 `version`（上游：内置插件带 version 会报 warning，版本算 Pi Roam 的），原版本记进 `payload/build.json` 的 `plugins`。断言：名字是 `phelow.skin`、不以 `pi.`/`earendil.` 开头、四个 facet 文件在、零符号链接。
2. 装配的落位改成**最后换入**（原来是先删旧 payload 再装）：旧 payload 一直在，到新的整体装好才换——这个 payload 现在是用户真 phelow 的在用运行时，中间不能有空窗。
3. 壳（`mygo/pluginlock.go`）：`start` 前 `ensurePluginLock(pi, home)`：读 `~/.config/pi/server/<pi>/pi.json`，`plugins.on` 没有就加、`plugins.off` 有就去掉，其它键和数字字面量原样保留（`json.Number`），已经锁着的一个字节不写；写用临时文件 + rename。文件读不了 / 不是 JSON / `plugins` 不是对象：记 warning、照常启动（皮肤是内置且默认开，只是少了锁）。启动时另查同名副本（`~/.config/pi/server/<pi>/plugins/phelow.skin`、`~/.config/pi/plugins/phelow.skin`），有就记一句提醒（内置的赢，副本不会被加载）。`scripts/phelow.sh start` 同样两步（bash + jq）。
4. 皮肤开发环：`scripts/sync-skin.sh` 把工作区同步进 `payload/…/plugins/phelow.skin/`（同一套拷贝规则），Pi 里 Apply / 重启生效。
5. 本机迁移：摘掉 `~/.config/pi/server/phelow/plugins/phelow.skin`（2026-12-27 12:25 按 LAUNCH.md 建的 symlink，留着会撞名）。

- 测试：`go test`（新增 pluginlock 表驱动：缺文件→建、保留其它键与数字、加 on 去 off、坏文件不动、已锁不重写）；`scripts/phelow.sh` 的锁在临时 HOME 上跑一遍核对。
- 实测清单（临时 HOME + `PI_NAME=test-skin`）：`pi-roam plugin list --json` 里 phelow.skin 的 origin 是 earendil、switch 是 locked on；`plugin off phelow.skin` 被拒；pi.json 写入且再次启动不重写（mtime 不变）；放一份同名用户副本 → 两份都拒 + 日志有 warning；从 .app 裸 PATH 启动同样；插件页上 phelow.skin 一行没有可点的开关（截图，解锁后补）。
- **M2.7 实测结论（2026-12-27，主对话）**：
  - 装配 11 秒：`plugins/phelow.skin/` 156KB、内置插件 46 个；`plugin.json` 无 version、0644；`build.json` 记 `plugins.phelow.skin = 0.2.0`；旧 payload 到最后才换入，无临时目录残留；真 phelow 全程 200。
  - 测试 Pi（临时 HOME，`PI_NAME=test-accept`）：壳启动写出 `~/.config/pi/server/test-accept/pi.json` = `{"plugins":{"on":["phelow.skin"]}}`（0600）。`pi-roam plugin list --json`：phelow.skin `origin=earendil`、`switch={kind:locked,on:true,by:{kind:file,…}}`、`state=loaded`（对照：`pi.sign-in` 是 required，`pi.docs` 是 free）。`plugin off phelow.skin`（带不带 `--only`）→「phelow.skin is locked: set in …/pi.json」退出 1；`plugin remove phelow.skin` →「is no plugin source」（卸载只对源存在）。连做 3 次「外部 stop → 托盘左键拉起」都成功，pi.json 的 mtime 不变（没重写）。首次启动 3.6 秒（皮肤现场编译），之后 1.4 秒。
  - **撞名实测与读代码的预期不同**：用户插件目录放一份同名副本后，内置的那份照常加载（`origin=earendil, loaded`），副本被上游丢掉，不是两份都拒。对产品是好事：用户目录里的同名副本顶不掉内置皮肤。日志文案已按实测改成提醒。本机旧 symlink 已摘（留着也只是多一行提醒）。
  - **验收路上抓到并修掉一个壳的真 bug（间歇）**：第 2、3 次启动（停服务后托盘拉起）失败在预热——`node --version`「退出 0、输出为空」且那一步耗时 4 秒。根因：`runWithDeadline` 用 `cmd.StdoutPipe()` 边读边 `Wait()`，而 os/exec 的 `Wait` 在进程退出时关掉读端，文档写明必须读完再 Wait；系统一慢、读协程没来得及调度，管道里的输出就丢了。影响面不止预热：`start` 输出的最后一行（端口、owner link）、`status` 的输出都可能间歇丢。独立程序空闲时 300 次不复现（读得够快），壳里 9 次连测也不复现，但失败形态（退出 0 + 空 + 同一步慢）与该缺陷吻合。修法：管道自己建（`os.Pipe`，写端给子进程、父进程留读端），`Wait` 不认识它；进程退出后最多再等 1.5 秒到 EOF（子孙进程占着写口也不拖到 deadline）。加 5 条契约测试（快退出的子进程连跑 200 次输出完整、退出码与 stderr 合并、超时 kill、子孙占管道不拖、spawn 失败不炸），`-race` 过；`runOut` 加 `Dur/State/WaitErr` 诊断字段。修后 3 次拉起预热都是 22–25ms。
  - `phelow.sh` 的锁在临时 HOME 上验过（新建、合并保留别的键、不重写、坏文件不动、撞名提醒），严格模式下跑。顺手把这个坑第三次修掉：`$变量` 后面紧跟中文在 `set -u` 下会炸，脚本里统一 `${变量}`。
  - 从 0.7.0 的 .app 裸 PATH 启动（临时 HOME、`PI_NAME=test-app`）：预热 24ms、`boot: done` 1436ms、锁已写；包里 46 个内置插件含 `phelow.skin`、`build.json` 记 0.2.0；用包内的 node 和核心问 Pi：`origin=earendil, locked on, loaded`，`plugin off phelow.skin` 被拒；Pi 跑在包内 node 上。成品 `~/Desktop/Phelow-0.7.0.dmg`（60MB），0.6.0 已删。
  - 还没做：插件页上 phelow.skin「没有可点的开关」的截图（屏幕锁着；已并进后台补验脚本，`/?app=pi.chrome.plugins`，解锁后自动截）。

### M2.8 隐藏原生标题栏（2026-12-28，D15）

1. 壳：窗口选项 `TitleBarStyle: TitleBarHiddenInset` + `BackgroundColor: light-dark(#ffffff,#1e1e20)`；封面页（shell.css）整页可拖、按钮 no-drag、顶上让位。
2. 皮肤（phelow.skin 标记层新节）：侧栏顶部垫 `calc(var(--mygo-titlebar-controls-bottom,0px) + 8px)`；侧栏顶条与 `[data-pane-tabs][data-top-band]` 标 `--app-region: drag`、后代回 `no-drag`；全部变量回退 0，浏览器零影响。
3. `scripts/sync-skin.sh` 同步 + 重启服务重编插件后生效；皮肤仓库与壳仓库各自记版（皮肤 plugin.json 0.3.0）。

- 实测清单（临时 HOME）：变量注入远程页面；侧栏让位（动作行 y=4→45）；AX 量红绿灯（dy 18pt + 16pt 高 = 下缘 34pt ≈ 变量 33px）；截图确认铺满无原生条。**未测**：真实拖拽（会晃用户屏幕；引擎是 mygo 内建）、开会话的 tab 带实况（选择器同已验证的稳定标记）。
- **M2.8 实测结论**：见 CHANGELOG 0.8.0（同一批实测，主对话亲验）。

### M2.9 选目录走原生面板（2026-12-28，D16）

1. 壳：`mygo/shellbridge.go` 绑 `Shell{PickFolder(start, title) (string, error)}`（`mygo.Dialog.Open{Directory:true, CreateDirectories:true, Parent:壳窗口}`；取消返回 `""`）；`main.go` 里 `mygo.Bind(Shell{})`。服务面只有这一个方法。
2. 皮肤：接「选择」按钮/目录浏览器入口（组件接法等上游调研回填：优先 token 替换，退而文档级拦截）；`window.mygo` 不存在时回退上游行为。
3. 影响面：调研列出页面内目录浏览器的全部使用处，一并接原生（或明确只接新建项目）。

- 实测：IPC 通道 + 信任路径已验（调不存在方法返回准确 not bound）；真面板待用户上手（我弹面板会占用户屏幕）。浏览器回退零影响。
- **M2.9 实测结论（2026-12-28）**：IPC 链路（Pi 页面 `window.mygo.call` → Go Bind）通；`PickFolder` 端到端通（面板弹出含「新建文件夹」/取消按钮，AX 按取消回值空串）。**重要踩坑**：面板以 sheet 挂隐藏标题栏窗口（fullSizeContentView，hiddenInset/hidden+TrafficLightPosition 两样式均试）永远不出现、回调不返回（macOS 26 + mygo beta.17）——第一版正是这么实现的，用户实机点击「选择」无反应；改应用级模态面板（Parent nil）解决，等 mygo 修复再挂回 sheet。浏览器回退与 choice 场景边界见 CHANGELOG 0.9.0 与皮肤 0.4.0。**覆盖边界**：会话 Configure「更改工作位置…」、默认位置命令、会话默认值设置行三处仍为上游页面内浏览器（直连裸视图不经 token；scratch 选项原生面板给不了）。**0.10.0 补**：用户实机 0.9.3 仍开页面内浏览器——`native` 判定的 `takes === "folder"` 写错了（folder 变体的 takes 可缺省，新建项目传 undefined），改 `!== "choice"` 后真实 UI 全流程点通（弹窗 → 选择 → 原生面板 → 打开 → 路径回填 `/… · This device`）。教训：**联合类型的可缺省判别字段用「排除其它」而非「等于本变体」**（上游 saidOf 即如此）。**0.10.1 再补（这才是用户实机失败的真正根因）**：mygo 的 IPC 信任判定 `IsDev() && localhost` 才可信——生产构建里 Pi 页面不可信、所有 `window.mygo.call` 被拒，catch 回退菜单；开发版永远 trusted，本地验证全是绿灯，实机全红。修法 `Page.TrustedOrigins: ["*"]`（服务面最小化前提下安全）。**教训：涉及壳↔页面通道的功能，必须在生产模式的构建（MYGO_ENV=production 或 mygo build 的旗标）上验，开发版的信任放行是假象。**

### M4 自动更新与发布机制（2026-12-28，D18–D21，已实现并端到端验证）

**自身更新**走 mygo 内建更新器：`mygo keygen` 的 Ed25519 公钥编进应用，`mygo build` 用私钥（本机 mygo 配置目录，不进仓库）产出签名的整包归档、delta（bsdiff，对最近 3 版）与 manifest；feed = `updates.url` 指向的 HTTPS 静态目录（正式托管待定稿：自有服务器 / R2 / GitHub Releases 均可，构建时 `PHELOW_FEED_URL` 可改写）。壳内 UX 自绘：托盘「检查更新…」+ 启动 30 秒后静默检查；有新版 → 菜单「下载并安装更新 vX」→ 确认后封面切到下载进度页 → `Install` → `App.Relaunch`。新包启动失败自动回滚上一版（mygo 内建）。

**上游跟随**（D20，运行时不单独走通道）：`scripts/release.sh` 全流程——上游 pull → pieces → 装配 → sync 内置插件 → 签名打包 → feed 暂存/上传。版本规则：壳功能 minor +1；纯上游跟进 patch +1。上游核心的更新随整包带进应用；更新重启后运行中的旧核心服务继续跑到下次服务重启才换新核心（文档写明）。上游 checkout 已是真 clone（2026-12-29，见 §7），`git pull`/`git fetch --tags` 跟进。

- **D18 更新器 = mygo 内建 + 自绘 UX**（不用 updater 插件的 Sparkle 窗口，保持封面状态机一致性；`mygo.Updater` API 直用）
- **D19 feed = HTTPS 静态目录**（GitHub Releases 与 R2 为备选；发布脚本把 manifest 最后传）
- **D20 运行时不单独更新**（整包携带；二期可选 payload 独立通道，需修订 D3 增加「已下载运行时」来源）
- **D21 密钥 = Ed25519**（PQ 算法 ML-DSA-65 记入文档，二期加；私钥永不进仓库）
- 实测（生产模式 e2e，全链路）：低版本 0.11.0 测试包 → 本地 HTTPS feed（127.0.0.1，自签证书 + `PHELOW_UPDATES_INSECURE=1` 测试钩，仅测试构建携带）→ `update-check` ready=0.12.0 → `update-install` → 下载/验签/退出替换/重启 → 运行 0.12.0 ✓。中途验证了安全机制：identifier 不匹配的归档被拒、应用原样保留（mygo 的 signature2 绑定 identifier/平台/版本）。
- **教训两条**：① 壳↔页面/壳↔feed 的通道行为要在 `MYGO_ENV=production`（或 mygo build 产物）上验；② 测试副本从主仓库拷源码后，后续源码改动必须重新同步（本次 e2e 第一次跑的包就是旧源码，缺新钩子）。
- **0.15.0 重写实现记录（2026-12-29，D22–D27）**：`mygo/updates.go` 全量重写为状态机（`updateSvc`：一把互斥锁、检查/下载各只一个后台 goroutine、`checkFn/installFn/enabledFn/nowFn/relaunchFn/pushFn` 全部可注入）；`Shell` 桥加六个 `Update*` 方法，状态变化推 `phelow:update` 事件（下载进度 ≥2% 或 ≥500ms 节流），Pi 页 `OnDidFinishLoad` 补推；定时=墙钟循环（10 分钟一跳 + 启动 35 秒一次性踢醒首查 + `UpdateSetPrefs` 踢醒重排），偏好落盘 `mygo/updates.json`；托盘菜单/tooltip/「检查更新…」照 D22–D26 重接；测试通道 `update-status/-check/-install/-relaunch/-skip/-prefs`；封面页 `update` pane 删除。单测 29 个新用例（`updates_test.go`，check/install/时钟全注入，不联网）：间隔计算（成功档位/失败 1 小时/首查 boot+30s/睡眠补墙钟/改间隔重排）、prefs 校验与落盘往返/坏文件回默认、跳过版本与失效、autoDownload 触发（检查发现 + 偏好刚打开两路）、ready 暂停定时检查、`UpdateRelaunch` 的 ready 门、下载失败落 error 保留 available、进度节流、状态 JSON 契约字段、假状态映射。`go test -count=1` 全仓 58 用例、`go vet`、`gofmt` 干净。
- **0.15.0 假状态钩子验收（开发壳，automation）**：`PHELOW_UPDATE_FAKE=available` + 临时 HOME + 测试 Pi（`PI_NAME=phelow-updates-test`，端口 51071，真 Pi 63217 全程未碰）：Pi 页 `window.mygo.call("Shell.UpdateStatus")` 返回完整契约 JSON（0.14.1/0.15.0、CHANGELOG 0.14.1 节原文、`lastCheckOk:true`）；`UpdateSkip`→`skipped:true` 且事件到页；`UpdateSetPrefs` 合法档位生效、非法（7）按 `CallError` 拒（中文原因）；`UpdateCheck`→`"checking"`、约 1 秒落 available；`UpdateDownload`→`"downloading"`（进度事件到页）→ 约 3 秒 `ready`/progress 1、**进程不重启**；非 ready 调 `UpdateRelaunch` 被拒（「没有已就绪的更新」）；托盘 tooltip/菜单逐态核对：available「 · 有可用更新 v0.15.0」+「下载更新 v0.15.0」、downloading「正在下载更新… 0%→17%→33%→50%」（Disabled，`tray-menu` 带 disabled 标）、ready「 · 更新已就绪，重启后生效」+「重启以完成更新 v0.15.0」；托盘点「检查更新…」页面收到 `{action:"open"}`，托盘点「下载更新 vX」直接开下载。
- **0.15.0 生产模式 e2e（2026-12-29）**：scratch 克隆（payload 332MB 带入）改测试配置 `com.phelow.e2e` / `Phelow e2e`、测试 Ed25519 密钥（自写生成器落 /tmp，不碰真 keygen 的真钥匙）、`updates.url` 指本地 HTTPS（自签证书 + feed 服务器），`mygo build -skip-dmg`（带 `MYGO_INSPECTOR=1` 让 automation 插件留在 release 构建里——`mygo_noinspector` 默认剔除它）出 0.0.1/0.0.2 两个签名包，`MYGO_UPDATER_PRIVATE_KEY` 传的是密钥**内容**不是路径。运行 0.0.1（临时 HOME、预设 prefs `autoDownload:false`）→ 结果：0.0.1 查到 0.0.2（`update-check`）→ `update-install` 下载验签 → 状态 `ready`、进程未重启 → `update-relaunch` → 新进程运行 0.0.2（`update-status` 报 0.0.2、app 包被换、临时 HOME 的数据目录保留）。
- **主对话复核（2026-12-29）**：核对 e2e 现场——`/tmp/phelow-e2e/app` 的 Info.plist 已是 0.0.2、有进程从它运行（新进程启动时日志被重写，0.0.1 那一半的日志看不到）；主对话重跑验定时首查时合成修好的 `updates.go` 重建 0.0.1，启动到 `idle` 后被外部退出（测试窗弹在用户屏幕上被关掉），**30 秒定时首查的整条链路没在真 feed 上看到**——定时那一段由单测 `TestTickDueLaunchesTheCheck` 与 `TestDue*`/`TestNextCheckTime*` 覆盖。重跑没再起测试窗（避免打扰用户）。
- **主对话核对修的五处**（0.15.0 写完后）：① `tickDue` 原来只置 `checking` 与 `lastCheckAt`、**没起 `go c.runCheck()`**——定时检查会卡死在「检查中」再也不查，已修并补 `TestTickDueLaunchesTheCheck`；② 单测的 `log()` 写进了用户真实的壳日志（`~/Library/Application Support/Phelow/logs/phelow-shell-mygo.log` 里混进「用户要求重启进入 v0.15.0」之类假记录）——`updates_test.go` 加 `TestMain` 把日志家换到临时目录（目录要先 `MkdirAll`：`runWithDeadline` 没给 Cwd 时拿 `logHome()` 当子进程工作目录，不存在就 spawn 失败）；③ plan D24 把整包体积写成「几 GB」（实为 160 多 MB）已更正；④ 假状态钩子验收时 e2e 的结果行原先没填，已补；⑤ 看屏时抓到「跳过此版本」后点「仍然更新」下载，`skippedVersion` 没清——状态一直带 `skipped:true`，皮肤不亮圆点、不弹提示、托盘不出「重启以完成更新」：`requestDownload` 现在把手动下载的版本从跳过记录里清掉并落盘，补 `TestRequestDownloadOfSkippedVersionClearsSkip`。
- **0.15.0 主对话看屏验收（开发壳 + `PHELOW_UPDATE_FAKE`，2026-12-29，临时 HOME、克隆 payload、假 Pi `phelow-vtest`）**：available（导航九项、卡+按钮+发布说明 Markdown 渲染+256px 自滚区+跳过链接、通用组四行）、跳过→「仍然更新」→ 下载（卡内进度条与百分比）→ ready（「重启以完成更新」+「正在进行的对话不会中断。」）→ 刷新后提示「已下载，重启后生效」；latest（「已是最新」）、error（红字失败原因+重试）、dev / location（只有版本号与原因、无偏好组）、idle（只有版本号）；深色更新节；皮肤：右上角胶囊提示（避开标题栏与账户名，8 秒收）、齿轮 8px 圆点（深色也在）、点「查看」落 `?modal=phelow.settings.phelow-settings/update`；托盘 tooltip「有可用更新 v0.15.0」。深色 toast 没亲眼看到（那一次页面 `visibilityState` 为 hidden，按设计不弹——皮肤单测与子代理读值覆盖）。
- **0.15.1（2026-12-29）**：用户实机两点：① settings 0.5.1 弹窗固定高度（`block-size: min(80dvh, 45rem)` 居中，左栏标题固定+列表独立滚 `data-phelow-settings-nav-scroll`，右栏 paneBody 独立滚；逆转 0.4.0 的高度跟内容走+顶边钉住）；② skin 0.7.1 编码侧栏不吃标题行——0.7.0 的 `--titlebar-area-x/width` 让 chrome 标题条盒子从 x=95 起，upstream `SharedRow.free` 的自由区不再含侧栏，`data-row-free` 掉、`.titleRow` 占位 40px 叠在皮肤顶垫 41px 上（新建 81px）；`[data-coding-sidebar] { --title-row-block-size: 0 }` + `[data-coding-splitter] { margin-block-start: 0 }` 修回 41px。量过的数在 settings/skin 的 CHANGELOG。发布 v0.15.1（含 0.15.0→0.15.1 960KB delta）。**用户更新后仍没变化——查出是跑着的 Pi 还是更新前的旧进程，新壳探到「服务已在跑」就沿用了它**（日志 `the service already runs on port 63217`，PID 早于更新时刻）→ 引出 D28。
- **0.15.2 实现记录（更新后换新核心，D28）**：`updates.go` 加 `updateRestartMarkerName = "mygo/update-restart"`、`writeUpdateRestartMarkerAt` / `consumeUpdateRestartMarkerAt`（读+删）、`updateSvc.markerPath`（单测注入临时目录）；`runDownload` 成功进 `ready` 时落标记（`c.fake != ""` 不写）。`main.go` `boot()` 在 payload/位置检查之后、step 1 probe 之前：消费标记 → `statusPi` → 在跑就 `stopPi` + `waitPortClosed(port, 5s)` → 然后交给原流程（probe 看到没跑 → `startPi`）。单测 3 个（成功落标记、假模式不落、消费一次即删+空内容也算在），全仓 61 个过。**注意**：0.15.1 及更早没有这个标记，所以升到 0.15.2 这一跳仍要手动停一次服务；0.15.2 之后的更新自动换核心。

### M3 收尾（壳定为 mygo 后）

1. 图标：.icns + 托盘图标——**已做（2026-12-28，0.7.1）**：用户给了品牌资源（media-desk/assets/brand 的 phelow-mark/wordmark），应用图标 = 双竖笔在深绿渐变圆角方上（.icns 十个尺寸），托盘 = 双竖笔 + 状态点的模板图（运行实心/停止空心），`mygo/icons/make.sh` 从品牌源再生成。窗口标题已是 `Phelow`。**0.7.2 修正**：0.7.1 的图标竖笔是直的——ImageMagick 的 SVG 渲染器在组合变换里静默丢 skewX（托盘嵌套写法侥幸没丢，同一份几何两种结果）；改由 `mygo/icons/gen`（Go 光栅化器）自己渲染，数值验收斜率 16.1°。教训：**斜切这类变换别交给 IM 的 SVG 渲染，量像素验证，别只看渲染没报错。**
2. 打包：`mygo build` 出 .app / DMG；payload 进 `Contents/Resources/runtime/`；DMG 拖 Applications 流程。**已做（2026-12-27）**：一条命令 `scripts/build-mac.sh`（payload 不在就装配 → 克隆进 `mygo/resources/runtime/` → `mygo build -platform darwin/arm64` → 核对 .app 版本号 → DMG 拷到桌面），全流程约 45–60 秒；版本唯一来源 `mygo/mygo.config.ts`。
3. 签名/公证清单（有 Developer ID 账号才做，见 §8）：
   payload 的 Mach-O 逐个签名、绝不 `--deep`（D3 推翻后这是**必须**做的，不再靠复制绕过）+ 壳自己的 entitlements（node 要 V8 JIT）。
4. 更新开关（D8）：`PIFELOW_FEED_URL` + `PIFELOW_FEED_KEY` 两件齐才启用更新，缺一构建失败（mygo 的更新器 API 待查）；更新时若服务在跑，先 stop 再替换包（D3 推翻后 node 二进制在包里，替换前不能在跑）。
5. 文档：根目录 `README.md`（这是什么）+ `LAUNCH.md`（本机怎么构建/跑，学 phelow 插件那份的格式）。**已做（2026-12-27）**。
6. 上游跟随流程：上游 checkout `git pull`（必要时 `npm ci`）→ 重跑 `build-pieces.sh` → 重打 .app（D3 推翻后没有副本目录可换，换包就是换运行时）；`pins.env` 的 node 版本变了脚本会明白报错。

- 实测清单：签名包拷去 `/Applications` 双开；DMG 在另一台装了干净系统的卷（若有）或至少隔离属性清除后首启；更新开关开/关两种构建各过一遍。
- **带隔离属性的真实下载路径（2026-12-29 晚，0.15.8 / D29，生产包、锁屏下做的）**：① 机制复现——给 0.15.7 的 DMG 打 `0083;…` → 挂载 → ditto 拷出，包里**每个文件**（主程序、node、esbuild、pi-env、.js）都带 `0083;…`；旧检查判 `quarantine`。② 放行的真实形态——本机 `/Applications` 里几十个早已放行的 app（含两个 ad-hoc 签名的）内外文件都还带着 `com.apple.quarantine`，旗标 `01c1`：系统只改旗标、不抹属性 → 旧检查对装对了的人是永久拦截。③ Gatekeeper 在 exec 时按**整个 .app** 评估（包根 `0083` 就拦，哪怕主程序文件没属性）：未放行的包直接 exec 会 `Prompt shown (6, 0), waiting for response` 挂住；整包 `01c1` 则无提示。④ 修后的包：整包 `01c1` + 临时 HOME + 独立 `PI_NAME`/`XDG_RUNTIME_DIR`（单实例锁按标识符+应用名哈希、全局唯一，不隔开会撞正在运行的真壳）直接运行 → 8 秒 `boot: done`、Pi 起在临时端口、带隔离标记的 node 与 ad-hoc 的 esbuild 照常执行、零 Gatekeeper 提示；同一个 DMG 不带隔离属性、从只读挂载里直接运行 → `FAILED … 运行位置不对（readonly）`。单测另有一条真实 xattr 用例。**没验到的**：封面画面（锁屏截不了；文案用假 DOM 驱动 `shell.js` 验过各状态）；Finder 双击触发的真实 translocation（按路径段直接判，不依赖只读假设）；Pi 名带大写字母会让 pi-roam CLI 打印用法（测试时踩到，产品用固定名 `phelow` 不受影响）。
- **M3 进度（2026-12-27）**：#2 打包脚本、#5 文档已做。**待用户定**：#1 图标方向（给两三个再定）、#3 有没有 Developer ID 账号（签名/公证要 $99/年）、#4 更新走哪条路（要不要做、feed 放哪）。**待做**：#6 上游跟随要先给 checkout 接真实 remote。

## §7 不许动清单

- `~/code/projects/pi-roam`（上游 checkout，同时是构建输入）：**源码只读**。
  能变的只有它自己文档化构建流程本来就会写的地方（`packages/*/dist` 构建产物、`packages/env/bin` 的 daemon 就位）——那是构建输入/产物，不是对上游的改动。发行产物一律落本仓库 `pieces/`、`payload/`（gitignore）。
  **实况（2026-12-27，M1）**：这份 checkout 当时没有 `.git`（源码快照，不是 clone），而上游打包脚本硬性读 git（build 号、manifest `.sha`、dirty 判定）。已补**本地快照提交** `8c045dbe5aab…`：源码文件零改动，只加 git 元数据（node_modules、dist、daemon 目录本就被上游 .gitignore 忽略，提交后 `git status` 干净）。后果如实记：manifest `.sha` 是本机快照号，不是上游历史里的提交；「`.sha` 对 HEAD」的核对退化为「自快照以来源码未变」的完整性核对；D6 的「git pull 跟进」在给 checkout 接上真实 remote 之前不成立。可逆（`rm -rf .git` 即回快照状态）。

  **2026-12-29 迁移为真 clone**（用户：「上游目录应该由 git clone 出来比较好」）：那份 zip 实为 GitHub「Download ZIP」下的 main 中间提交——用 lockfile + 五个 12/23 改过的源文件交叉定位，再 checkout 候选做文件系统级比对，**10587 个追踪文件逐一一致**，钉死为 `a6f957f27`（2026-12-23 23:16 UTC，v1.11.0 与 v1.12.0 之间，不对应任何 tag；之前 manifest 里的 `8c045db` 是假号）。做法：`git clone --filter=blob:none` 到 `pi-roam-git`，checkout `a6f957f27`，`npm ci` → `hydrate:model-data` → `build:offline` → `apps/roam` 自己的 `build`（顶层脚本不含它），八个 daemon 从旧目录原样拷（逐字节一致、gitignore 的），`build-pieces` → `assemble` → 起全链路跑通后换名；旧目录留作 `pi-roam-zip-20261224`（1.5G，确认没问题后可删）。**与 0.14.0 已发包的唯一差别**：模型数据 `providers/data/*.json` 是 12/28 重新 hydrate 的（12 家提供商的模型表更新了，`main.js`/`worker.js` 因编入 hash 跟着变），源码零变化。`assemble-payload.sh` 的「pieces 的 commit 对 HEAD」检查现在真的在工作（迁移中它正确拒绝了用旧 HEAD 配新 pieces）。
  **2026-12-29 升到 v1.12.0**（用户：「升」；出 0.14.1）：`git checkout v1.12.0`（`145f6b3a1`，2026-12-25）→ 重跑①–④（lockfile 变了，`npm ci` 必须重跑；`npm ls` 零问题）→ `PHELOW_FORCE=1 build-pieces`（同一天的 pieces 目录已存在，要强制）→ 装配核对提交号。**三个内置插件跟着过**：phelow.home 0.1.2（上游 home 改了 6 个文件：5 个 fork 没动过直接取新版、`contract.web.ts` 三方合并；onboarding 的改动与我们无关——发行版剔除它；上游没有别的插件引用 home 契约或依赖 onboarding）、phelow.skin 0.6.1（`sync-catalogs.mjs` 重生，零键改名）、phelow.settings 0.4.1（`AddThing.kind` 的名字是品牌字符串 `KindName`，照上游契约写法转型；elanor-react 被提到仓库根 `node_modules`，开发用的符号链接重指）。**daemon 不换**：env 的改动是协商启用的 `stagedWrite` 和 Windows 专属修复，更新日志明说旧 daemon 照旧。**验证**：bare 带旧数据原地升级（皮肤、设置弹窗八节、条目页、账户页、深浅色、crew）；临时 HOME 的包内 Pi 全新数据走通首跑全程（兼容端点用本地假 OpenAI 服务应答）和回访首页，「添加…」只列提供商，零页面错误，无「插件已更改」；壳的 Go 解析器吃真实 start 输出（临时 Go 测试），`status` 多一行 `build`、`stop` 仍打印 `stopped`。**出包时发现真 Pi 正从 `mygo/build/` 的 app 运行**（用户 12/28 23:40 从构建目录启动的）——`build-mac.sh` 加运行中保护与 `--scratch`（克隆布局必须和仓库一样：`updates.changelog` 是 `../CHANGELOG.md`，第一次漏了它构建失败），`publish-release.sh` 认 `PHELOW_BUILD_DIR` 并补传增量包（0.12.0–0.14.0 都没传，更新器只能整包）。

- 品牌改动只落壳；页面外观归 `phelow.skin` 插件。壳不做任何插件特判——唯一的例外是 D14：壳认「发行版自带插件」这一张清单（装配时拷进 payload、启动前锁开），不特判任何插件的内部。
- `~/code/projects/phelow`（旧发行版副本）：与本仓库无关，不进构建、不引用。

## §8 风险与未决

| 项 | 说明 | 处置 |
|---|---|---|
| Apple Developer 账号 | 签名/公证需要 Developer ID；没有就只能发未签名包（用户手动放行 Gatekeeper） | M3 前问用户 |
| 品牌图标 | 未定 | M3 开工前给方向选 |
| pieces 构建需外网 | nodejs.org 官方包 + npm 的 esbuild | 构建机要求写进 README |
| payload 体积 | — | 已量并瘦身（2026-12-27）：payload 502→331MB；mygo .app 345MB、DMG 60MB，见 §3.2 与 M2.5 瘦身 |
| stdout 正则 | 依赖 start 输出的行形；上游措辞可能随版本变（现为「prints its port, an owner link」） | 已定死（M1 实测回写 §3.4）：端口认首个 ` port <数字>`、链接认首个 `https?://\S+`，不认品牌词 |
| 上游跟进成本 | `git pull` 上游后可能要 `npm ci`、重建、重跑 pieces；node pin（pins.env）变更时连带校验值变；checkout 已是真 clone（2026-12-29，见 §7） | 跟随流程写进 M3 的 README；`build-pieces.sh` 每次全量校验，pin 变了脚本会明白报错 |
| Windows | WebView2 路线成立（装配参数化）但未排期 | 后议 |

---

## 附录 A：pieces 机制（`apps/roam/scripts/install-pieces.ts` + `docs/install.md`）

- 输出目录 = dl 通道布局：`manifest.json` + `files/<piece>`；每件 piece 在 manifest 里有 `file`/`sha256`/`size`，消费方（payload.sh、nightly-daemons.sh、安装器）各自再校验。
- manifest 顶层（payload.sh 实际用到的）：`.sha`（commit，dirty 后缀）、`.node`（node 版本）、`.pieces.node[<platform>]`、`.pieces["pi-roam"]`、`.pieces.piEnv[<system>]`。
- piece 三件：
  - **node**：`node-<node>-esbuild-<esbuild>-<os>-<arch>(-linux 加 -atomic-<digest>).tar.gz`，内容 = 官方 `bin/node` + `bin/esbuild`（pi-roam 依赖的版本，对 lock 校验）+ LICENSE；Linux 另带自带 libatomic；node 版本由 `apps/roam-mac/scripts/pins/pins.env` 钉死（`NODE_VERSION=v26.15.1`），安装/签名时再对 pins 核。
  - **pi-env**：`pi-env-<version>-<system>.tar.gz`，一个系统一件，内容 `pi-env-<system>/pi-env(.exe)`；八系统齐了 `pieces:roam:local` 才肯跑。
  - **pi-roam**：`pi-roam-<build>.tar.gz` = `release:roam:local` 的安装树，凡不是全平台相同的都拿出来换成相对链接（`pi-env`、`node`），链接由消费方落实。
- 全平台 pieces 约 360MB；壳只取 darwin-arm64 的 node + pi-roam + 八件 pi-env。
- 前置：macOS/Linux 宿主 + unzip + `packages/env/bin/` 八 daemon（上游 checkout 已齐，2026-12-27 核实）；构建用钉死的 node 26.15.1。
- **从上游 checkout 出 pieces**（本仓库的定法）：发行产物只写 `--out`，checkout 不落发行产物；`.sha` 即上游 HEAD，dirty 带后缀。

## 附录 B：payload 装配八步（对照 `apps/roam-mac/scripts/payload.sh`）

1. 读 `manifest.json`，核 `.sha` 与上游 checkout 的 HEAD 一致（dirty 即 `-dirty`；M1 实况：快照 git 见 §7，此核对是快照完整性核对——dirty 剥后缀再比、脏了警告继续；checkout 无 git 元数据且未给 `PHELOW_EXPECT_COMMIT` 时跳过核对并警告）。
2. `checked()`：每件 piece 先对 manifest 核 size + sha256，再解包；文件名必须 `^[A-Za-z0-9._-]+\.tar\.gz$`。
3. node piece → `node/bin/node`、`node/LICENSE`；对 `pins.env` 的 darwin-arm64 二进制 sha256 再核一遍。
4. pi-roam piece → `pi-roam/node_modules/`（核心在 `@earendil-works/pi-roam/dist/pi-roam.js`）。
5. 落实 pi-env 链接：删 `@earendil-works/pi-env/bin`（链接），建真目录，八件 pi-env piece 逐件校验解包进去（`bin/pi-env-<system>/pi-env`）。
6. esbuild：删其余平台 `@esbuild/*`；`@esbuild/darwin-arm64/bin/esbuild` 换成 node piece 的（D10）。
7. 写 `build.json`：`{ commit, committedAt(UTC), node }`。（M1 实况：committedAt 取 pieces manifest 的写盘时间 UTC——快照 checkout 无上游提交时间可考；上游 payload.sh 用的是 `git log` 的提交时间。）
8. 断言整树零符号链接（`find . -type l` 为空）后整体落位；失败不留半成品（临时目录 + 原子换名）。

## 附录 C：启动契约事实（文件:行）

- `apps/roam-mac/PiKit/Sources/PiKit/LocalPi.swift`
  - :152-157 预热：`node --version`（deadline），过了才 start；
  - :159-171 start：`ChildProcess.run(copy.node, arguments, environment: piRoamEnvironment(...), directory: .homeDirectory, deadline:)`；
  - :198-205 stop：`arguments(copy, name, "stop")`，deadline，等结束（失败也只记日志）；
  - :214-218 `arguments()`：`[copy.roam 路径] + (名字非 default 时 `["--pi", name]`) + [command]`——即 `node <…>/dist/pi-roam.js --pi phelow start`；
  - `logNamed(in:)`：报错行 `; see <绝对路径>` → 日志路径（壳的「打开日志」同款解析）。
- `apps/roam/src/bin.ts`
  - 命令表（:95 起）：`(none)/start` 后台启动并打印端口与 owner link；`login --link` 一次性 owner link（本机、10 分钟）；`status` 报端口/pid/supervisor/数据目录/版本/启动时间；`stop` 等没了才返回；`list` 列本机 Pi。
  - :533 supervisor 日志不含 owner link，`pi-roam` 打新的——壳每次 start 都能拿到新链接。
  - :702 start「prints its port, an owner link…」；:1655-1661 端口行后加 `Open <link>`。
- `apps/roam/src/minimum-node.ts`：`MINIMUM_NODE = "26.15.1"`，bin.ts 先 import 它，不满足 exit 1。
- `apps/roam/package.json`：`@earendil-works/pi-roam` 1.11.0，`bin: { "pi-roam": "dist/pi-roam.js" }`。
- roam-mac README：运行时原件在 `Contents/Resources/runtime/`，从不从 bundle 直跑，副本到 `~/Library/Application Support/Pi/runtime/<key>/`；登录环境来自 login shell；supervisor 独立会话；Mach-O 逐个签、不 `--deep`、公证接受 Resources 放置（备选 `Contents/Helpers/`）；node entitlements 是 V8 JIT。
- **M1 实测补充（2026-12-27，对 1.11.0）**：
  - `login --link` 非交互可用：带 `--link` 不进任何提问，直接打一条 `Open <link>`（一次性、10 分钟）；server 没跑会顺带把 Pi 拉起（`startedOn` 前置）。源码依据 `apps/roam/src/login-command.ts:52`（`way === "link"` 直达 `sayLink`，`choose` 只在未指定方式时才用）。`phelow.sh link` 默认走它，拿不到链接再退回跑一次 start。
  - start 的输出行形与解析正则见 §3.4（已按真实输出定死）。owner link 的 token 在 `#` 片段里，供页面 JS 用：POST `/_pi-roam/sign-in/owner/` `{"token":…}` 换会话令牌（`Authorization: Bearer`，localStorage，不走 cookie）——会话持久测试即以此验证。
  - copy key 的上游语义 = payload manifest 文件的 sha256（`PiKit/Sources/Pi/Runtime.swift:90-97`）；M1 的 payload 自带 `manifest.json`（pieces manifest 原样拷入），key = 它的 sha256，语义一致。

## 附录 D：本机环境（2026-12-27 核实）

| 件 | 状态 |
|---|---|
| node v26.15.1 | `~/.nvm/versions/node/v26.15.1`（PATH 默认 24，构建时要 export） |
| jq | `/opt/homebrew/bin/jq` |
| Rust | cargo/rustc 1.99.1（Homebrew） |
| shellcheck | 本机未装；M1 用官方 v0.12.0 临时二进制（下载到 /tmp 跑，不落系统），0 findings |
| 上游 checkout git | **真 clone**（2026-12-29 起，remote `earendil-works/pi`），停在 **`v1.12.0`**（`145f6b3a1`，0.14.1 所用；0.14.0 用的是 `a6f957f27`——旧 zip 对应的 main 中间提交）；此前是 zip 快照 + 本地假提交 `8c045dbe5aab…`（见 §7 实况） |
| 上游 checkout daemon | `packages/env/bin/` 八系统齐（`pi-env-<system>/pi-env`），2026-12-27 核实 |
| mygo | v1.0.0-beta.17（`~/go/bin/mygo`，Go 模块 `github.com/egoist/mygo`），pure Go 无 cgo，系统 webview |
| Tauri（已弃用，M2 历史） | 2.13.1（2026-12-12），锁 ≥2.12 |
| Electron（对照/回退，`electron/`） | 45.8.2，内置 Node 24.22.0（跑不了 Pi 的 26 要求，故只能做壳） |

## 附录 E：参考文件路径

- 上游壳：`~/code/projects/pi-roam/apps/roam-mac/`（README、`scripts/payload.sh`、`scripts/pins/pins.env`、`PiKit/Sources/PiKit/LocalPi.swift`）
- 上游打包：`~/code/projects/pi-roam/apps/roam/scripts/install-pieces.ts`、`release-local.ts`、`docs/install.md`
- 插件层与本机启动参考：`~/code/projects/pi-roam-plugins/LAUNCH.md`（phelow Pi 的挂载与启动方式）
- `~/code/projects/phelow` 为旧发行版副本：与本仓库无关，不引用
