## [0.15.11] - 2026-12-31

**侧栏动作区与列表结构拆分：滚动收给列表自己，滚动条从动作区下缘开始**（皮肤 phelow.skin 0.10.1；用户看过 0.15.10：「左侧栏顶部操作区应该是有背景色的。滚动的时候，滚动条应该从下面开始。而不是整个侧边栏去滚动。现在顶部操作区是类似 sticky 的。我觉得不太对。」）：0.15.10 把动作区 sticky 在整个侧栏高的滚动容器里——「浮」在上面的做法，行从它底下穿过、滚动条纵贯全栏。现在上游的滚动容器装进恰好等高的内容、永远不滚；列表节成为唯一的滚动容器，滚动条从「新建/所有应用/搜索」下缘开始；动作区回到普通文档流、画上侧栏同面的底色，任何内容都到不了它底下。侧栏与抽屉同一结构；顶带与壳抽屉的让位不变。

## [0.15.10] - 2026-12-31

**侧栏最重要的操作入口常驻顶部**（皮肤 phelow.skin 0.10.0；用户 2026-12-31：「新建到搜索这个区域，实际是侧边栏固定在顶部的区域。如果下面的对话变多了，这个区域也应该一直可见，因为它是最重要的操作入口。参考 zcode 的左侧栏」）：新建、搜索所在的动作区在侧栏里 sticky 钉顶，会话列表从它底下穿过、滚多长都不把入口带走；底色与侧栏同面，无缝。

**所有应用的入口不再认错地方**（同一批，用户贴了 radius 浏览器与窄壳窗口两张截图指出「在不同地方显示有问题」）：0.15.5 的入口只按壳桌面侧栏一种形态布置——浏览器里 `<html>` 没有壳标记、窗口窄过手机断点后 rail 整个搬进抽屉，定位规则两头失配，入口退化成一整行无字的光杆图标；窄窗抽屉里更糟，抽屉顶垫读的是宿主经 host-bridge 写的变量而壳不写，「+ 新建」直接被红绿灯压住半截。现在：壳桌面侧栏照旧是顶带角标；其余一律是「新建」和「搜索」之间带字的一行（同一契约）；壳抽屉补上 40px 顶带，「新建」从彩点底下出来。

**空白处右键不再弹浏览器的返回/前进/重新加载**（壳；2026-12-30 用户：「在空白地方右键会看到这样的菜单。你认为有用吗？」）：单页聊天界面没有导航心智，误点「重新加载」整个渲染层重载——无可编辑、无选中文字、无链接/图片的空白处整份不弹菜单；输入框与选中文字处保留原生编辑项（复制/粘贴/查询等），只摘掉那几项。macOS 上改 WKWebView 菜单原位（willOpenMenu 语义由 mygo 的 OnContextMenu 承接），查询/服务/拼写建议不受影响。

## [0.15.9] - 2026-12-29

**找回被瘦身砍掉的官方指南文档**（0.15.5–0.15.8 的包里缺失；2026-12-29 用户指出 `pi:pi-roam` / `pi:writing-plugins` 读不到，核实属实）：0.15.x 的 DMG 瘦身把运行时 node_modules 下所有 `docs/` 目录和 `*.md` 一并删了，连带砍掉了 Pi Roam 运行时真正会读的两样——docs 插件供给代理的 `pi:<topic>` 官方指南（`pi:pi-roam`、`pi:writing-plugins`、`pi:target-api` 等 14 篇，按包根 `docs/<topic>.md` 读，读不到就当没有）和 `pi plugin new` 脚手架的模板（`docs/recipes/rc-counter/`）。装配瘦身现在把 `@earendil-works/pi-roam/docs/` 整目录列入保护（约 2.5MB），其余依赖包的 docs/README 照旧砍；装配断言加了对四篇代表文件的检查。payload 332→334MB。

## 仓库位置与标识符（2026-12-29，未发版）

- **仓库转进组织**：壳仓库从 `amoydavid/phelow` 转到 GitHub 组织 **`phelow-works/phelow`**，更新源（`updates.github`）改指新位置；旧地址由 GitHub 自动跳转（更新检查、下载、网页、git 推拉都验过），已装的版本照常收到更新。
- **应用标识符改为 `com.phelow.app`**（原 `dev.phelow.app`；改成所有者域名 phelow.com 的反写）。标识符一变，macOS 就把它当成另一个应用：**已装旧版的这一次自动更新会被更新器拒收**（更新包绑定标识符），要手动下载安装一次，之后恢复正常；系统可能重新询问文件夹访问权限。数据不受影响——Pi 的数据目录和壳自己的设置目录都按应用名存放，不随标识符走。

## 仓库整理（2026-12-28，未发版）

为开源做准备：**移除 Electron 回退壳**（`electron/`、`src/`、根 `package.json`、`scripts/build-dmg.sh`），本仓库此后只含 mygo 发行版。Electron 时代的源码已归档到仓库外 `~/code/projects/phelow-electron-legacy.tar.gz`；历史见下方 0.2.0–0.5.1 各条与 `docs/plan.md` 的 M2/M2.5。README/LAUNCH 重写为 mygo-only，`.gitignore` 清理，`mygo/build`、`mygo/resources` 等可再生产物清出工作区（`build-mac.sh` 会重建）。

# Changelog

## [0.15.8] - 2026-12-29

**修复：从网上下载安装后第一次打开，停在「请把 Phelow 拖进「应用程序」文件夹」——明明已经拖进去了。** 壳启动时的运行位置检查，把「app 还带着系统的下载隔离标记」一律当成没装好而拒绝启动（0.15.7 及更早）。这个标记是所有下载来的文件都有的，拖进「应用程序」、在系统设置里点过「仍要打开」之后也仍然带着（系统只改旗标、不抹掉它），并不妨碍运行——所以旧版会一直停在这一屏，退出重开也没用。现在检查只看真正妨碍运行的两件事——从只读的安装盘里直接运行，或被系统挪到只读的临时路径运行——遇到这两种情况才提示拖进「应用程序」。

**已装 0.15.7 卡在这一屏的**：等托盘菜单出现「重启以完成更新 v0.15.8」点它（更新装好后出现）；等不及的话在终端执行 `xattr -dr com.apple.quarantine /Applications/Phelow.app`，再重新打开。

## [0.15.7] - 2026-12-29

**界面字号基准降为 14px**（用户 2026-12-29 在对比了 ZCode 对话区字体方案后：「我需要改为14px基准。这个才更舒服。」）：皮肤 phelow.skin 0.9.0 把整个字阶从上游的 16px 下移一档，全在令牌上改——回答、气泡、输入框等正文 14px（行盒 20px，与参照应用同节奏）、标签说明等次要字 13px、时间计数 12px 不变、对话里的代码块和行内代码 12px（路径/@/按键芯片 14px）；回答栏最大宽从 768px 收到 600px，一行约 43 个汉字；标题 24/21/18、字重三档不变。侧栏头部动作行保持 14px（比 13px 的列表行大半档）。

## [0.15.6] - 2026-12-29

**红绿灯上移一点；home 顶栏和 coding 头部统一 40px**（用户 2026-12-29：「红绿灯能移一下，往上移一点。因为现在的这个红绿灯在 coding 和在 home 下的展示并不统一。home 的顶栏我希望高度和 coding 的头部统一」）：壳窗口设 `mygo.WindowOptions.TitleBarHeight: 40`——mygo 把红绿灯在 40px 顶栏里纵向居中（比 AppKit hiddenInset 默认高几 pt，中线和 32px 按钮/标志同一条 y=20）并注入 `--mygo-titlebar-height: 40px`。皮肤 phelow.skin 0.8.1 的 `--phelow-header-height` 读它（全屏 floor 40）：home 等整页视图的顶栏高度（连同覆盖 frame.module.css 的 min-block-size 44）与 coding 侧栏头部顶垫都改成这个值，顶栏家徽/账户名、所有应用入口和红绿灯共一条中线；浏览器保持原样。

## [0.15.5] - 2026-12-29

**编码侧栏右上角加所有应用的入口**（皮肤 phelow.skin 0.8.0）：新建上方的顶带最右端（红绿灯同一条带）多了一枚「所有应用」图标按钮，点开列出所有在列应用（当前应用打勾），选一个就切过去并带上当前页面的目标。壳里入口贴近侧栏右上角、在滚动区之外；浏览器与手机抽屉里它是 New 下面的普通图标行。实现走 coding 的 `CodingRailSections` header 节 + 上游 `Menu`。

## [0.15.4] - 2026-12-29

**修复 0.15.3 首页插件在页面加载时报错**（phelow.home 0.2.0 修正）：

- `home` 插件曾把上游 home 与 Phelow 的翻译目录分两次交给 `Translations` 注册表，页面报
  `registry chord.translations is contributed to twice`、整块插件加载失败现已合成一次 contribution。
- 同时去掉与内置 translations 抢同一 `PluginTexts` key 的覆盖（它报 `registry_conflict`）：插件页中文标题/描述沿用内置条目。
- 新增真实 Chrome 页面冒烟测试（`npm run test:page`，`test/page-load.test.ts`）：web facet 加载、首页 hero 画出、页面与服务器无报错。

## [0.15.3] - 2026-12-29

**首页插件恢复上游 `pi.home` 身份**（phelow.home 0.2.0）：很多第三方插件依赖 `pi.home`——清单里 `requires: ["pi.home"]`、import `/v1/home` 或 `/v1/web/home` 的 `HomeApp`/组件 token/`HomeParts`、报 `homePart` 磁贴。0.1.x 把插件改名叫 `phelow.home` 后这些全断了：依赖它的插件无法启用，磁贴挂不上，存量默认应用 `pi.home.app` 也对不上。现在 `phelow.home` 以 `pi.home` 身份顶替上游 home（装进 `plugins/home`，manifest 名 `pi.home`，app id `pi.home.app`），第三方无需改动；默认应用不用重选。Phelow 自己的文案移到 `pi.home.phelow` 命名空间，插件页中文标题/描述仍保持「首页」与 Phelow 口径；页面契约补回 `BuildingLogo` token（11 个组件 token 与上游齐平）。发行版内置清单支持替换项（`phelow.home=PHELOW_HOME:home:pi.home`）。

## [0.15.2] - 2026-12-29

**更新后的那次重启会把后台服务一起换成新核心**（用户 2026-12-29：「是的，更新后要启用新核心」）：皮肤、设置这些插件和核心都是 Pi 服务启动时加载的——0.15.0→0.15.1 更新后壳已是新版，可跑着的 Pi 还是旧进程，新皮肤要手动停一次服务才看得到。现在更新装好后进入「等重启」时壳就记一个标记（`mygo/update-restart`），下次壳启动先把旧服务停掉，再用新运行时重新拉起（你点「重启以完成更新」或自己退出重开都算）；「更新」节 ready 下的提示也改成「会同时重启后台服务，正在进行的对话会中断」（设置插件 0.5.2）。**从 0.15.2 起生效——升到这一版时旧版还没有这个标记，仍需手动停一次服务；之后再更新就不用了。**

## [0.15.1] - 2026-12-29

**设置弹窗改成固定高度，左右两栏各自滚动**（用户 2026-12-29 贴了「外观」与「账户」两张截图：「它的高度在变化。它应该是固定高度的。左侧栏和右栏都是可以独立上下滚动的」）：原来弹窗高度跟着每节内容走，从「外观」切到「账户」整个框会变高变矮；现在所有节都是同一块尺寸、居中显示，左栏标题固定、分类列表自己滚，右栏内容自己滚。设置插件 0.5.1。

**编码应用的左侧栏回到红绿灯下面**（用户 2026-12-29 贴图：「『新建』没有在红绿灯下面。而是隔了一块」）：0.15.0 的顶栏让位把 chrome 的标题条盒子从红绿灯右侧起算，upstream 的「标题行自由区」不再包含左侧栏，侧栏于是多吃了 40px 的标题行占位（叠在原本给红绿灯留的 41px 顶垫上，「新建」到 81px）；皮肤 0.7.1 在壳里把侧栏的占位归零，「新建」回到 41px，首页顶栏不动。

## [0.15.0] - 2026-12-29

**自动更新换了一种打扰方式**（0.12.0 的更新弹窗是无父窗口的应用模态框——弹出期间所有窗口都点不了，几个版本的更新日志拼一起塞进弹窗还会溢出；用户：「更新日志这么长全堆在弹窗里」）：现在后台发现只在托盘和设置里安静说一声，下载与重启都由用户挑时机，更新详情住进设置弹窗新开的「更新」节。

- **安静告知**：自动检查定时跑（默认每 24 小时，可选 4 小时 / 7 天；托盘「检查更新…」手动触发也一样），发现新版本只更新托盘菜单（「下载更新 vX」）、tooltip（「有可用更新 vX」）和页面事件，不再弹任何对话框；检查失败只记日志。
- **下载看时机**：自动下载可在设置里关（默认开，开着时发现新版就后台备好）；下载进度只在托盘菜单（「正在下载更新… N%」）与设置节显示，不再把整个窗口切到封面进度页——那个封面进度页已删除。下载失败不弹窗，设置节里给原因、可重试。
- **重启自己挑**：下载装好后托盘出现「重启以完成更新 vX」，什么时候重启用户定（点托盘或设置里的按钮才重启）；0.12.0 是装完立刻自动重启，手头的事说断就断。
- **可以对版本说不要**：设置节可「跳过」某个新版本，之后不再自动下载它；出现更新的版本号时跳过自动失效。检查间隔（4 小时 / 每天 / 每周）也在设置节里改，选错自动检查在 Mac 睡眠醒来后会按墙钟补上。
- **皮肤 0.7.0 一起进来**：页面上的安静告知——侧栏底部齿轮右上角一枚 8px 圆点（可装 / 在装 / 装好等重启都亮，跳过的不亮）、页面右上角一条轻提示（每版一次、8 秒自己收、点「查看」进设置弹窗的「更新」节）；**底栏用量数字（上下文占用、缓存命中、花费）改为默认显示**，嫌乱的人在 设置 → 对话 的「用量数字」开关关掉；整页视图顶栏给系统红绿灯让出位置并对齐中线。
- **验收钩子**：`PHELOW_UPDATE_FAKE=<state>` 环境变量让壳直接呈现某个更新状态（available / downloading / ready / error / 开发版不可更新……），皮肤「更新」节的开发与验收不再需要真 feed；正式包不设置它，零行为。

## [0.14.1] - 2026-12-29

**Pi Roam 升到 1.12.0**（纯上游跟进，patch +1：上游从 12/23 的 main 中间提交到 12/25 的 v1.12.0，69 个提交）。跟着变的三个内置插件：phelow.skin 0.6.1、phelow.home 0.1.2、phelow.settings 0.4.1。

- **上游带来的**：侧栏的「归档」独立成一节（列表末尾，可折叠）；会话失败不再显示「Failed: model_error」这样的代码，改说原因（「模型回答时被中断」「中断次数过多」…）；输入框底栏显示这一会话的花费，按 Agent 拆分；消息搜索能搜到句中的中文、日文、韩文词；安全依赖更新（semver、vite）；`pi-roam restart` 重写（换版本时干净交接，只替换指定的那一个服务）。
- **皮肤 0.6.1**：中文目录按规程从新上游重新生成——上面那些失败原因和花费拆分的键都有了中文，「此对话」统一成「此会话」。皮肤其余一行没动，在 1.12.0 上重验过（首页、侧栏含新的归档节、会话视图、输入框、深浅色）。
- **首页 0.1.2**：跟进上游 home 的改动（首页显示每个插件报上来的磁贴，不再只认第一个；上游 onboarding 的导览改动与我们无关，发行版不含它）。开发依赖升到 1.12.0；`plugin check` 报的 package.json 版本/描述与 plugin.json 对齐。
- **设置 0.4.1**：「添加…」面板的提供商过滤在类型上对齐 1.12.0（`KindName` 是带品牌的字符串，照上游契约的写法转型；运行时不变）。
- **验证**：bare 带着 1.11 的旧数据原地升到 1.12.0，看过皮肤、设置弹窗八节、条目页、账户页、深浅色；全新数据的包内 Pi 走通首跑（建兼容端点 → 会话默认值 → 进编程）和回访首页，空节的「添加…」只列模型提供商，整段会话零页面错误；壳的解析器吃的是 1.12.0 真实的启动/状态/停止输出（端口、链接都对）。旧 daemon 不用换：env 的改动是协商启用的新功能（大文件分块写入）和 Windows 专属修复，上游更新日志明说旧 daemon 照旧工作。
- **出包脚本的运行中保护**：`build-mac.sh` 发现 `mygo/build/` 里的 Phelow.app 有进程在跑就拒绝原地重建（会换掉它脚下的文件），这时用 `--scratch` 在克隆里出包；`publish-release.sh` 用 `PHELOW_BUILD_DIR` 指向产物目录。

## [0.14.0] - 2026-12-28

**一个设置弹窗**（phelow.settings 0.4.0，新内置插件；用户：「左下角有配置入口、右上角又有，搞不清楚哪个设置要去哪里」）：所有设置收进**一个弹窗**——左侧分类、右侧内容，**左下齿轮是唯一入口**，右上角账户名直达「账户」节，命令面板有「设置…」。分类按要办的事分：外观｜对话｜模型与提供商｜工具与环境｜插件｜快捷键｜账户｜高级。

- **不重画一行控件**：偏好行、插件行、快捷键节、配置条目的设置面都是上游的组件，弹窗只做壳和导航——上游改了控件自动跟。
- **模型与提供商 / 工具与环境**：列出这台 Pi 上的配置条目，点一条原地切到它的设置面（地址跟着变，刷新不丢）；「添加…」只列本节的东西（模型节只列提供商）。
- **账户**：名字（可改）、角色、登录另一设备、每台登录设备（可逐个退出）、退出登录——接管了原来右上角头像的 Me 弹窗。
- **高级**：一行说明 + 「打开完整设置页」，是 Pi 完整位置设置（继承、覆盖、隐藏、移动）的退路，一个人永远不用点。
- 弹窗顶边钉死、高度跟内容走（矮节不留空白，高节内部滚动），切节不跳。上游设置面里会把人带出弹窗的「‹ 全局设置」已拦掉。
- 已知缺口：工具与环境的「添加…」仍列全部条目（上游的添加面板只接受单一分类）。

## [0.13.0] - 2026-12-28

**图标与品牌配色统一到设计语言**（用户：「图标是绿的，但我们貌似不是以这个颜色为主色的」）：绿 #68ac71 来自早期品牌资产，与设计语言的强调色（DESIGN.md §4.3/D1 靛蓝 #4f46e5，深色文字变体 #96a4fb；logo 渐变靛→紫 #4f46e5→#9333ea）冲突。全部换成靛紫体系、**几何不变**（双竖笔 18×57 r8，skewX(-16)）：

- **应用图标 / Dock**（`icons/gen`）：底板改靛→紫对角渐变（原为深灰绿底），竖笔改白。SVG 渲染器组合变换丢 skewX 的老坑已有 Go 光栅化器绕开，只改调色板重出。
- **皮肤 logo**（phelow.skin 0.5.1）：`logo.tsx` 的 MARK_COLOR 改靛蓝，tile 改靛→紫渐变底 + 白笔（favicon、π 标、开始屏 tile、标题栏 Home 同源自动跟随）；`Mark` 组件加 `color` 参数；品牌头像（`person-initial.tsx`）改靛→紫渐变圆底 + 白笔。
- **壳封面强调色**（`shell/shell.css`）：浅色 #4f46e5、深色 #96a4fb（原两模式同为品牌绿）。
- **签入过渡页遮罩**（`main.go` PreloadScript）：双竖笔按深浅模式取靛蓝/浅靛（原固定品牌绿）。
- 托盘图标是黑 + alpha 模板图（系统着色），不涉及。

## [0.12.0] - 2026-12-28

**自动更新**（M4，D18–D21）：mygo 内建更新器接入——Ed25519 签名（`mygo keygen`，私钥在本机配置目录、不进仓库），feed 走 HTTPS 目录（正式托管待定稿，构建时 `PHELOW_FEED_URL` 可配）。壳内 UX：托盘「检查更新…」；有新版时菜单出现「下载并安装更新 vX」；确认后封面切到下载进度页；装完自动重启。启动 30 秒后静默检查一次，有新版只更新菜单不打扰。更新失败自动回滚上一版（mygo 内建）。**上游跟随**：`scripts/release.sh` 全流程（上游 pull → pieces → 装配 → sync → 签名打包 → feed 暂存），版本规则：壳功能 minor，上游跟进 patch。本地化（0.9.1 的 plist 后处理）改由 mygo 原生打包（`infoPlist` + `resources/zh-Hans.lproj`），更新归档因此自带中文、签名不被后处理破坏。

## [0.11.0] - 2026-12-28

**logo 开放定义**（D17，皮肤 phelow.skin 0.5.0；用户：「logo 希望通过 skin 里开放定义」）：`phelow.skin/logo.tsx` 成为品牌唯一定义处——双竖笔 mark 组件、暗底圆角 tile、品牌绿，换 logo 只改这一个文件，sync + Apply 即全页面生效。三处接线：

- **`PersonInitial` token 替换**（replaces: true）：登录人（`useMe()` 比对名字）的头像渲染品牌 mark——账户 chip、首页 hero、账户弹窗；其他人（消息作者等）保持首字母、上游语义不变。
- **标题栏 Home logo**（皮肤自己的 TitleBar）：紫底白 P tile 改为品牌 tile（与 Dock 图标同一形象）。
- **开始屏 π 标 / favicon / 带我看看 pill**：`start-logo.tsx` 与 `brand.tsx` 的 LOGO 改从 `logo.tsx` 取。

生产模式实测：开始屏 hero tile、账户 chip、favicon 三处均为新品牌（computed style/属性核对 + 截图）。**边界**：phelow.home 首页 fork 自己烤的紫 P 仍在其仓库内（可改引 `logo.tsx`）；壳侧 Dock/托盘图标是构建期产物（`mygo/icons/gen`），不经皮肤——二期可给壳桥加受限方法运行时换托盘图标。

## [0.10.2] - 2026-12-28

**两个过渡页品牌化**（用户指出的两处观感问题）：

- **启动封面**（壳自己的页面，`mygo/shell/`）：占位的 ◆ 换成品牌双竖笔（与图标同几何的 SVG，品牌绿），启动两步加了进度点（已过实心/当前呼吸/未到淡），失败/驻留页的按钮药丸化；深浅色照旧。
- **签入过渡页**（上游 `pi.sign-in` 插件的页面，壳经 owner link 导航时的一跳）：该页是极简 HTML、**不加载任何插件 web 代码**（上游源码 link-page.ts 明注「no bundle runs before a sign-in」），插件层改不了它——壳用 `Page.PreloadScript` 注入一段脚本：URL 命中签入页时盖一层品牌遮罩（双竖笔 + 正在签入…，跟系统深浅色），**只盖不拆**——原页面脚本照常消费 token、照常跳转。这与上游原生壳「cover-until-ready」的设计意图一致；浏览器里打开同一页面没有此脚本，仍是上游原样。上游源码零改动。
- **踩坑**：SVG 的 viewBox 必须用 mark 内容的裁剪框 `8.774 33 60.344 57`——直接 `0 0 60.3 57` 会让 skew 后的左笔出界被裁（图标生成器最初同款错，这回在网页上又踩了一次）。PreloadScript 的 JS 在 Go 原始字符串里，正则斜杠的转义层级（Go raw → JS）要按字节核对。

## [0.10.1] - 2026-12-28

**修「装了新版选择仍是页面内浏览器」**（用户实机 0.10.0 复现，0.10.0 的 takes 修复没解决问题）：真正的根因是 **mygo 的 IPC 信任判定**——`window.mygo.call` 只允许「可信来源」，而可信名单里 **loopback 页面只在开发版放行**（window.go isTrusted：`IsDev() && localhost`）；生产构建（mygo build）里 Pi 页面（http://127.0.0.1:端口）是不可信页面，所有调用被拒（"see PageOptions.TrustedOrigins"），皮肤的 catch 吞掉拒绝回退上游菜单——**开发版 go run 永远 trusted，所以本地验证一直通过、实机一直失败**。修法：壳窗口 `Page.TrustedOrigins: ["*"]`（官方字段；绑定的服务面只有一个只读选目录对话框，壳窗口也只加载封面与本地 Pi 页，安全）。**生产模式端到端复测通过**（production 二进制 + automation：调用可达 Go；真实点击全流程：新建项目 → 选择 → 原生面板弹出 → 打开 → 路径回填 `/… · This device`）。

## [0.10.0] - 2026-12-28

**修「选择仍打开页面内浏览器」**（用户实机 0.9.3 复现）：皮肤组件的 `native` 判定写成了 `takes === "folder"`，而上游的 props 联合类型里 folder 变体的 `takes` **可选可缺省**——新建项目什么都没传（undefined），判定永远 false，全部回退上游菜单。改成 `takes !== "choice"`（与上游 `saidOf` 同款）。**端到端实测（真实 UI 点击全流程）**：项目菜单 → 新建项目… → 弹窗渲染我们的组件（探针：This device 的 machine id 在）→ 点「选择」→ 原生面板弹出（不再开页面内菜单）→ 面板按「打开」→ 路径回填显示 `/…  · This device` ✓。

## [0.9.1] - 2026-12-28

**系统面板出中文**（用户实机：「弹出的系统选择面板是英文的」）：应用包此前没声明任何语言，AppKit 的系统面板（打开/保存、新建文件夹、取消这些）按开发语言出英文。`build-mac.sh` 在 mygo 打包后补上标准做法——空的 `zh-Hans.lproj` 目录 + `CFBundleLocalizations [zh-Hans, en]`，重签外层签名；顺带 DMG 改为自己封（mygo 的 DMG 在本地化改动前打的，里面是旧包）：**两段式压缩**——先做未压缩镜像、写入后再 `hdiutil convert -format ULMO`（LZMA）。直压 `-srcfolder` 的 ULFO 是 194M、ULMO 也有 167M（内容按目录序排块，LZMA 吃不到局部性）；两段式回到 **60M**，与 mygo 同级。

## [0.9.0] - 2026-12-28

**选目录用 macOS 原生面板**（plan.md D16 / M2.9；用户：「新建项目…选择目录…使用了页面内的交互…交互并不是很好」）：

- 壳新增 `mygo/shellbridge.go`：`mygo.Bind(Shell{})` 暴露**唯一**方法 `PickFolder(start, title)`——`mygo.Dialog.Open{Directory:true, CreateDirectories:true}`（原生 NSOpenPanel，带「新建文件夹」），取消返回 `""`。mygo 的 Bind 对壳窗口里每个页面可调（信任模型默认允许），所以服务面刻意最小，壳控制类绝不进桥。
- 皮肤侧（phelow.skin 0.4.0）：`NativeLocationPicker` 以 `replaces: true` 替换上游 `location-picker` 组件 token——渲染树/样式/文案/无障碍从兄弟插件相对引用原样保留（payload 钉版本），只换按压行为：壳里（`window.mygo` 在）弹原生面板选完回填 `onChange({machine: This device, folder})`；浏览器里（无 `window.mygo`）原样打开上游命令菜单目录浏览器；面板出错也回退。覆盖经 token 的 8 处场景；会话 Configure 的「更改工作位置…」等直连裸视图的入口保持上游（choice 的 scratch 选项原生面板给不了，见 CHANGELOG 皮肤 0.4.0）。
- **端到端实测**（测试实例，自动化）：Pi 页面 `window.mygo.call("Shell.PickFolder", "/tmp/…", "选择文件夹")` → NSOpenPanel 弹出（AX 见 New Folder/Cancel 按钮）→ AX 按取消 → 回值 `ok:`（空串）。
- **踩坑（实验钉死）**：`Dialog.Open` 以 **sheet 挂到隐藏标题栏窗口**（fullSizeContentView；hiddenInset 与 hidden+TrafficLightPosition 两种样式都试了）上面板**永远不出现、回调不返回**（macOS 26 + mygo beta.17）——最初实现就是这么挂的，用户实机点击「选择」毫无反应即此因；应用级模态面板（Parent nil）完全正常，故面板浮在应用中央而非贴边 sheet。等 mygo 修复再挂回。
- IPC 链路实测：Pi 页面 `window.mygo.call` 可达 Go（不存在的方法返回准确 not bound）。

## [0.8.0] - 2026-12-28

**隐藏原生标题栏**（plan.md D15 / M2.8；用户：「顶部标题栏使用 mac 自己原生的不是很精致」，指名 ZCode/Codex 那种）：

- 壳窗口 `TitleBarStyle: TitleBarHiddenInset`（mygo 内建：fullSizeContentView + 透明标题 + 空 NSToolbar 让顶条可拖，红绿灯保持 macOS 标准位置压在页面上）+ `BackgroundColor` 按深浅色给封面底色防闪白。
- **皮肤侧让位与拖拽区**（phelow.skin 的标记层新加一节，全部读 mygo 注入的 `--mygo-titlebar-*` 变量，浏览器里变量不存在、回退 0，不受影响）：
  - 侧栏（`[data-coding-sidebar] [data-coding-rail]`）顶部垫 `controls-bottom + 8px`，新建/搜索让到红绿灯下面；
  - 侧栏顶条与编程的 tab 带（`[data-pane-tabs][data-top-band]`）标 `--app-region: drag`，后代显式回 `no-drag`（mygo 按按下元素的计算值判定，自定义属性继承，不回后代会整片拖窗口；button/input 它本来就豁免）；
  - 壳封面页（shell.css）同款：整页可拖、按钮除外、顶上让位。
- 实测（临时 HOME + 测试 Pi + 编程应用）：mygo 变量注入远程页面确认（height 66 / controls-bottom 33）；侧栏顶垫 41px、动作行从 y=4 让到 y=45；AX 实测红绿灯距窗口顶 18pt、16pt 高（下缘 34pt），与变量 33px 吻合，不压任何内容；截图确认页面铺满窗口、原生标题栏消失（红绿灯本体拍不进窗口截图，是窗口服务器覆盖层的拍摄盲区，AX 证明在）。**没实测的**：真拖一把（拖拽引擎是 mygo 内建并被广泛使用，且真实拖拽会晃用户屏幕）；开着会话时的 tab 带样式（选择器来自皮肤已用的稳定标记，逻辑同侧栏）。
- 上游对照（只读调研）：上游原生壳是 SwiftUI `.toolbar(removing: .title)` + 透明工具条 + 页面 `extendIntoTitleBar`/host-bridge（`piHost` script message handler）——页面↔壳双向消息，mygo 不暴露给远程页面，故不复刻；mygo 的 `--app-region` 引擎是同一问题的等价解。

## [0.7.2] - 2026-12-28

**修图标的斜度**（用户一眼看出：「怎么图标这么正，它是有点角度的」）：

- 量实锤：0.7.1 的应用图标里双竖笔是**直的**——409 行和 665 行的绿色像素左右边界完全相同（314–719），有斜的话该差约 73px。根因：**ImageMagick 的 SVG 渲染器在组合变换里会静默丢掉 skewX**（托盘那张是嵌套写法侥幸没丢，所以托盘斜、图标正——同一份几何两种结果）。
- 修法：渲染不再依赖任何 SVG 渲染器——新增 `mygo/icons/gen`（Go 光栅化器：圆角矩形 SDF + 斜切逆变换自己算，超采样抗锯齿），应用图标和两张托盘图都从它出；`icons/make.sh` 改调 `go run ./icons/gen` + iconutil（ImageMagick 降级为 iconset 缩放的备选）。
- 数值验收：新图标绿色像素左边缘 409 行 344 → 665 行 270，每 256px 高左移 74px，斜率 0.289 = **16.1°**，与品牌 mark 的 skewX(-16) 一致；托盘同斜。

## [0.7.1] - 2026-12-28

**品牌图标**（M3 #1，用户给了品牌资源）：

- **应用图标**：`mygo/icons/Phelow.icns`——media-desk/assets/brand 的 phelow-mark 双竖笔（wordmark 里 w 的两笔，#68AC71）放在深绿渐变的圆角方上（Apple 惯用 22.3% 圆角），16–256pt 十个尺寸进 iconset。`mygo.config.ts` 的 `macos.icon` 指到它，打包自动变成 `AppIcon.icns`。
- **托盘模板图**：双竖笔 + 右下状态点（@2x 32×32，黑+alpha，菜单栏自动反色）。运行中：双笔实、点实心；已停止：双笔 40%、点空心（evenodd 路径挖孔——ImageMagick 的 SVG 渲染器不吃 stroke 圆环，踩了）。取代原来代码里画的 ◆。
- `icons/make.sh` 从品牌资源再生成全部图标（`$PHELOW_BRAND` 可指别的品牌目录）；产物提交进仓库，品牌变了才跑。托盘 PNG 由 `//go:embed` 进二进制。

## [0.7.0] - 2026-12-27

**phelow.skin 内置进发行版，且不可卸载、不可停用**（plan.md D14 / M2.7；用户：「我需要内置phelow.skin插件且不可卸载」）。不改上游一行。

- **内置**：装配 payload 时把皮肤从它的仓库（`~/code/projects/pi-roam-plugins/phelow.skin`，第二个构建输入，`$PHELOW_SKIN` 可指）拷进包内 `…/pi-roam/plugins/phelow.skin/`——上游把 `plugins/` 下每个子目录当内置插件。只拷运行时用得到的（`plugin.json`、`*.ts`、`*.tsx`、`catalogs/`、`README.md`），拷贝里的 `plugin.json` 去掉 `version`（上游规定内置插件的版本算 Pi Roam 的），皮肤的真实版本记进 `payload/build.json` 的 `plugins`。规则在 `scripts/lib/builtin-plugins.sh`，带断言（名字、保留前缀、四个 facet 文件、零符号链接）。
- **不可卸载**：上游的卸载（remove）只对「插件源」存在，内置插件不属于任何源，插件页上没有卸载入口。
- **不可停用**：壳在每次 `start` 前往这个 Pi 自己的 `~/.config/pi/server/<名>/pi.json` 写 `plugins.on: ["phelow.skin"]`——上游的「文件锁」：插件页开关变灰，`pi-roam plugin off` 与 agents 的开关工具都被拒。已经锁着一个字节不写；读不了 / 不是 JSON / 结构不对就不碰、记 warning 照常启动（皮肤是内置且默认开，只是少了锁）。`mygo/pluginlock.go` + 22 条测试；`scripts/phelow.sh start` 同一套（bash + jq）。
- **没选「改 payload 里编译后的必装列表」**：那是对上游打补丁，而且必装插件坏了会拒绝整个启动；锁的方式下皮肤坏了只是被跳过并报告。
- **同名撞车**：用户插件目录里另有一份 `phelow.skin` 时内置的那份赢、副本被上游丢掉（实测）——壳和脚本启动时查到只记一句提醒，不替人删。本机原来挂在 `~/.config/pi/server/phelow/plugins/` 的 symlink 已摘掉。
- **验收修掉的壳 bug（间歇）**：`runWithDeadline` 用 `cmd.StdoutPipe()` 边读边 `Wait()`，os/exec 的 `Wait` 会在进程退出时关掉读端（文档：必须读完再 Wait），系统一慢管道里的输出就丢——实测表现为预热 `node --version`「退出 0、输出为空」导致启动失败；`start` 最后一行（端口、登录链接）和 `status` 的输出同样可能丢。改成自己建管道，`Wait` 不碰它；进程退出后最多再等 1.5 秒到 EOF。新增 5 条契约测试（`-race` 过），`runOut` 加诊断字段（耗时、进程状态、Wait 的错误）。
- 装配改成**最后换入**：旧 payload 一直在，到新的整体装好才换（它现在是在用 Pi 的运行时，不能有空窗）。
- 新增 `scripts/sync-skin.sh`：皮肤开发环（工作区 → `payload/`），Pi 里 Apply 生效；皮肤不再靠 symlink 热挂。
- 顺手修：`scripts/phelow.sh` / `sync-skin.sh` 里「`$变量` 后面紧跟中文」在 `set -u` 下会炸（这个坑第三次了），统一写成 `${变量}`。

## [0.6.0] - 2026-12-27

**壳换成 mygo**（`mygo/`，github.com/egoist/mygo v1.0.0-beta.17）。用户 2026-12-27 晚定案「我觉得我们可以使用mygo作为后续框架」——同一天三次选型都是点击定的：Tauri 点两下无解 → Electron 一下就中 → 用 mygo 对照也一下就中，而 mygo 同样是 WKWebView（所以 Tauri 的根因在它自己的事件处理，不在 WebKit）。本版把 Electron 版逐函数移植成 Go（main.go + runtime.go + parse.go + traystate.go），行为、文案、决策照抄。**Electron 版留在 `electron/` 作对照和回退，不再发版。** 二进制 9MB 级（Electron 壳 250MB）；.app 345MB；DMG 60MB（Electron 0.5.1 是 325MB，官方 130MB）。版本号接着产品线走（0.5.1 → 0.6.0）。

- 架构差异一处：Pi 页面和壳封面共用同一个窗口（mygo 没有 WebContentsView 叠层）——启动加载壳封面（`//go:embed` 进二进制，`mygo.SetFrontend`），boot 成功后 `LoadURL` 到 owner link。**不用 Bind**（同一个 webview，桥面为零）：壳 → 页面走 `Page().Eval(window.__phelowSetState…)`，页面 → 壳走 `phelow-action://` 自定义 scheme（`OnWillNavigate` 拦截，`src/shell.js` 的副本 `mygo/shell/shell.js` 把 `__TAURI__ invoke` 改成 `location.href`；两个 CSS 修复原样保留）。
- 移植面：payload 查找/完整性/就地跑（D3）、运行位置检查（readonly/quarantine）、预热 v26.15.1（30s）、登录 shell 环境（双标记法 8s）、start 120s/stop 30s/status/link、Setpgid 独立会话、端口探测；托盘常驻（关窗只隐藏、左键显示窗口、右键六项、模板图标实心/空心状态点 `SetIconSize(16pt@2x)`）；10 秒探测刷 tooltip（`Phelow · 运行中/已停止`，不显示端口，连续 3 次判停）；开机自启 `App.SetOpenAtLogin`（D12）；退出三选弹窗 + `quit-behavior.json` 记忆默认（存 `App Support/Phelow/mygo/`，Electron 版在 `Phelow/electron/`）；单实例；`--hidden`/登录拉起不开窗。
- 测试：`go test` 19 条 = parse 8 + 托盘状态 6 + 运行位置 5，fixture 逐字照抄 Electron 版。测试钩同名移植（`PHELOW_TEST_QUIT/STOP/RELOGIN/OPEN_DATA/CTRL`、`PI_NAME`、`PHELOW_PAYLOAD`、`PHELOW_PROBE_INTERVAL_MS`），控制通道新增 `tray-open`；`mygo-automation`（`MYGO_AUTOMATION` socket）可截窗口/驱动页面。
- 打包：`mygo.config.ts`（不 import mygo-cli，普通对象；无 buildCommand/frontendDist——前端零构建）+ `resources/runtime/`（`cp -cR` 自 payload，gitignore）；`mygo build -platform darwin/arm64` 出 .app + DMG（全程 50 秒，ad-hoc 签名）；release 构建自动剔除 automation 插件。
- 实测（临时 HOME + `PI_NAME=test-mygo`，真 phelow 未动）：`go test` 19/19；冷启动 boot 1.6–2.1s（封面两帧「正在连接服务…」「连接服务（2/2 步）」+ 签入 + 页面四张截图）；关窗 → 壳进程/托盘在 → 托盘左键窗口回来、无第二次 boot；外部 `phelow.sh stop` → 下一跳 tooltip 变「已停止」→ 托盘左键服务拉起（同端口）；`phelow-action://open_applications` 经真实鼠标点击验证（OnWillNavigate 拦截 → /Applications 打开）；.app 裸 PATH（PATH=/usr/bin:/bin）冷启动 1.8s 进页面；只读 DMG 挂载启动 → 「请把 Phelow 拖进「应用程序」文件夹」文案、服务未拉起。
- **验收修掉的 bug（2026-12-27，主对话）**：托盘右键菜单弹出后菜单一直挂在状态栏项上——AppKit 对挂了菜单的状态栏项左键也弹菜单、不再发点击，所以**右键过一次之后左键就再也显示不了窗口**。右键处理器现在在 `PopUpMenu()` 返回后紧跟着 `SetMenu(nil)` 把菜单摘掉（`trayRightClick`）。自动化的「托盘点击」直接调处理函数、绕过原生路径，测不出这个；依据是三段独立 AppKit 实验（`performClick:` 在没菜单 / 挂了菜单 / 挂上再摘三种状态下的行为），详见 plan.md「M2.6 实测结论」。控制通道新增 `tray-close`、`tray-right-click`。
- 版本：接产品线 0.5.1 → **0.6.0**（`mygo.config.ts`），成品 `~/Desktop/Phelow-0.6.0.dmg`。
- 收尾：新增 `scripts/build-mac.sh`（一条命令出包，含版本号核对）、根目录 `README.md` 与 `LAUNCH.md`（构建/开发版/测试/纪律）。
- 踩坑记录：① Go 版 `accessSync(W_OK)` 要用 `syscall.Access(p, 0x2)`（darwin 的 syscall 不导出 W_OK；用 `os.Stat` 判存在会漏掉只读卷——第一次打包就漏了，已修）；② 托盘不能常驻 SetMenu（macOS 左键会弹菜单、OnClick 失效），右键时 `SetMenu+PopUpMenu` 现建现弹；③ `mygo-automation` 的 pointer/click 只支持原生 UI 窗口，页窗口只有 `eval`，真实点击要走 CGEvent（窗口须先 frontmost）。

## [0.5.0] - 2026-12-27

DMG 瘦身：**473MB → 356MB**（payload 501MB → 331MB）。

- 砍了四类运行时用不到的东西（`assemble-payload.sh` 新增瘦身步骤，每条打印省了多少）：非本机 daemon（8 个系统只留 darwin-arm64，省 50MB——代价：SSH 连非 arm64 机器时无法部署 daemon）；`*.d.ts` 和 `*.map`（类型声明、source map，108MB）；docs / test / examples / `*.md`（约 15MB）。
- **没砍 `src/`**，而且是有原因的：第一次把 `pi-roam/src` 当源码砍了，启动直接炸——上游把网页静态资源（manifest、图标、service worker）放在 `src/web/public/`，运行时 `readFile` 读。「src = 源码」这个假设不成立；所有包的 src/ 合计才 14MB，不值得冒险。`pi-roam/plugins/` 的 .ts（内置插件源码，esbuild 现场编译）也一个没动。
- 剩下的 331MB 是合理下限：node 141MB + 运行代码 178MB（pi-roam 核心 20MB、内置插件源码 17MB、图标集 16MB 按需加载……）。再砍要动功能。
- 验证：临时 HOME 起 Pi、首页和编程应用（加载全部内置插件）都正常；从 DMG 拷出的 .app 在裸 PATH 下 1.8 秒进页面、页面 200。
- 顺手修：`build-dmg.sh` 里 `$VERSION` 后面紧跟中文括号被 bash 当成变量名的一部分（`unbound variable`），改成 `${VERSION}`。

## [0.4.0] - 2026-12-27

M2.5 体验调整（plan.md §6；D3/D5/D12/D13，全部推翻 0.2.0/0.3.0 的对应行为）：

- **不复制（D3）**：删 `ensureCopy` 与 `scripts/copy-runtime.sh`，壳和 `phelow.sh` 都直接从 payload 所在位置跑（打包 `Contents/Resources/runtime/`、dev 仓库 `payload/`；`PHELOW_PAYLOAD` 覆盖保留）。manifest sha256 只写日志标 build。新增运行位置检查：payload 位置不可写（只读卷/DMG）或 .app 带 quarantine → 壳页「请把 Phelow 拖进「应用程序」文件夹」+「打开「应用程序」文件夹」按钮（新 IPC `shell_open_applications`）；dev 不检查。
- **托盘常驻（D5）**：关窗/⌘W 只隐藏，壳留在菜单栏；托盘 16×16 模板图标（代码画的 ◆ + 状态点，@2x representation；模板图只有 alpha，绿/灰落成实心/空心 ○●）；左键显示窗口（服务停了先拉起），右键六项菜单（显示/重新登录/停止⇄启动服务/开机时启动勾选/退出…）；⌘Q 与托盘退出同一流程：三选弹窗「停止并退出/只退出/取消」，答案记 userData 的 `quit-behavior.json` 下次做默认按钮。窗口菜单「Phelow 服务」保留，与托盘共用处理函数。
- **状态探测（D13）**：10 秒一跳（已知端口 TCP 快探 + `status` 命令慢路），托盘图标和 tooltip（`Phelow · 运行中 · 端口 <port>` / `Phelow · 已停止`）跟随；探测超时/失败不改状态，连续 3 次才判「已停止」。
- **开机自启（D12）**：托盘勾选 ↔ `app.setLoginItemSettings({ openAtLogin, openAsHidden: true })`；自启（`--hidden` 或 `wasOpenedAtLogin`）不开窗口，只在托盘 + 拉服务。
- 启动态文案两步：准备启动（1/2 步）→ 连接服务（2/2 步）；壳日志新增冷启动计时（进程起步 → `boot: done` 的毫秒）。
- **收尾**：`src-tauri/` 整个删除；根 `package.json` 去 Tauri（`npm run dev` → `npm --prefix electron run start`）；`.gitignore` 加 `electron/dist/`、`electron/test/out/`。
- 测试：`node --test` 19 项（parse 8 不变 + 运行位置检查 5 + 托盘状态/tooltip 6）；实测清单 7 条见 plan.md「M2.5 实测结论」。测试钩新增：`PHELOW_TEST_QUIT=stop|keep|cancel`（跳过退出弹窗）、控制通道 `close-window`/`tray-click`/`tray-info`/`probe-now`/`login-item*`/`quit`/`dom-text`、`PHELOW_PROBE_INTERVAL_MS`（探测间隔，默认 10000）。

## [0.3.0] - 2026-12-27

M2-Electron（plan.md D1，壳换 Electron；未单独发条目，行为并入本文件的 0.2.0 描述）。

## [0.2.0] - 2026-12-27

M2 壳（plan.md §6，Tauri 2.13 窗口）：

- `src-tauri/`：Rust 壳（Phelow / dev.phelow.app）——payload 进 resources（`Contents/Resources/runtime/`），运行时副本、预热、start/stop/status/login --link、登录 shell 环境、输出解析全部在 Rust 里实现（不依赖仓库脚本），解释器一律副本内绝对路径。
- `src/`：壳页面三态（启动中三步文案、失败态一句话原因 + 重试/打开日志、停止驻留页）；正常态无壳 UI。IPC 只开两个本地命令（shell_retry / shell_open_log），远端页面拿不到任何能力。
- 启动：服务已在跑直接连端口页（秒连）；冷启动走 复制运行时 → 准备启动 → 连接服务，成功后导航一次性 owner link。单实例（二次启动只聚焦）。菜单：停止 Phelow（确认 + stop + 端口探测）、打开 Phelow 数据目录、重新登录（login --link）、关于。关窗即退壳，服务常驻。
- 测试：cargo test 8 项（真实 start 输出 fixture：0.0.0.0 后缀、failing 行、status、幂等、无 URL 合成形态）。壳自己的日志在 `~/Library/Application Support/Phelow/logs/phelow-shell.log`。
- 测试钩：`PHELOW_TEST_STOP/RELOGIN/OPEN_DATA=1` 复跑菜单处理代码（跳过确认弹窗，为自动化实测设，正常启动无行为）；`PHELOW_PAYLOAD` 覆盖 payload 来源。
- 已知偏离见 plan.md「M2 实测结论」：resources 目录用目录映射而非 glob；动作子菜单独立命名「Phelow 服务」。
- 验收修复：封面四个 pane 同屏叠显（`.pane` 的 flex 盖掉了 `hidden` 属性）与深色模式白底白字（透明背景撞 WKWebView 默认白底）——CSS 两处修复，内置浏览器逐状态复核通过。
- 真实使用修复：服务已在跑时壳首次打开直接进根地址，壳的 webview 还没签入过 → 「Signed out」页。秒连路径改为每次先拿一条新 owner link 导航（签入后页面自跳根地址；已签入时重签无害，过期会话顺带自愈），拿不到链接才退回根地址。
- **未解决**：app 失焦后，窗口里的东西要点两下才响应（第一下只激活窗口，macOS 默认行为）；且用户报告有焦点时也间歇要点两下。两次修法都**失败并已回滚**：① Tauri 配置 `acceptFirstMouse` 无效（只作用在 wry 的 `WryWebView` 类上）；② 运行时遍历视图树替换 `acceptsFirstMouse:`（实测装前 false、装后 true）——但日志证明**真正接点击的 `WKContentView` 根本不在 AppKit 可遍历的 `subviews` 树里**（页面加载后多出来的只有滚动条装饰层），替换够不着目标，反而把 `NSScrollPocket` 等一批系统滚动条类改了，可能引入新症状。已核实页面本身无罪：同一页面在内置浏览器（Chromium）里 26 次真实/脚本点击 100% 命中。下一步要找 WebKit 内容视图的真正入口（`WKWebView` 的子视图在进程外），不是改 AppKit 层。

## [0.1.0] - 2026-12-27

M1 运行时闭环（plan.md §6，纯脚本、无壳）：

- `scripts/build-pieces.sh`：在上游 checkout 跑 `pieces:roam:local`，发行 pieces 只落本仓库 `pieces/<日期>/`。
- `scripts/assemble-payload.sh`：按附录 B 八步装配 `payload/`（逐件校验、pi-env 八件落实、esbuild 换同源二进制、零符号链接、临时目录原子落位）。
- `scripts/copy-runtime.sh`：payload 复制到 `~/Library/Application Support/Phelow/runtime/<key>/`（APFS clone 优先，预热 node --version = v26.15.1）。
- `scripts/phelow.sh`：start / stop / status / link——自带运行时的 Pi 启动闭环（登录 shell 环境、120 秒 deadline、输出解析、日志落 `.logs/`）。
- 已知偏离：上游 checkout 缺 git 元数据，已补本地快照提交以跑通其文档化构建流程（详见 plan.md「与计划不同处」）。
