# Phelow

Phelow 是 [Pi Roam](https://github.com/earendil-works/pi-roam)（MIT）的 macOS 发行版：一个**自带完整运行时**的桌面应用——打开就跑，不依赖机器上装的任何 Node。

- **壳**：[mygo](https://github.com/egoist/mygo)（Go，系统 WKWebView）。隐藏原生标题栏、常驻托盘、关窗只隐藏、开机自启。
- **运行时**：原生上游的 Pi Roam 核心 + 官方 Node 26 + pi-env daemon，装配成 `payload/` 打进 `.app`（`Contents/Resources/runtime/`），就地运行、不复制。
- **内置插件不可卸**：`phelow.skin`（皮肤）与 `phelow.home`（首页）作为上游内置插件打进运行时；壳启动时把它们锁开（`pi.json` 的 `plugins.on`，上游的文件锁），插件页上没有卸载/停用入口。
- **选目录是原生的**：页面里的文件夹选择接 macOS 的 NSOpenPanel（壳经 mygo Bind 暴露唯一的只读方法）；浏览器里打开同一页面则保持上游的页内浏览器。
- **构建输入是原生上游 checkout**：上游更新后重跑两条脚本即可跟进，源码零补丁。

## 效果

| 开始一个会话 | 会话进行中 |
|---|---|
| ![开始一个会话](docs/screenshots/start.png) | ![会话进行中](docs/screenshots/chat.png) |

左侧是常驻侧栏（新建/搜索/归档），右侧主区顶部的绿色双竖笔即品牌 mark；两张图里都没有原生标题栏——内容铺满窗口，红绿灯浮在页面上。

## 目录

| 路径 | 是什么 |
|---|---|
| `mygo/` | 壳（Go）：`main.go` 窗口/托盘/启动状态机，`runtime.go` 运行时契约，`pluginlock.go` 内置插件锁，`shellbridge.go` 原生选目录桥，`shell/` 启动封面，`icons/` 品牌图标（`make.sh` 再生成） |
| `scripts/` | 发行流水线：`build-pieces.sh`（上游打包）→ `assemble-payload.sh`（装配 + 瘦身 + 内置插件）→ `build-mac.sh`（一条命令出 .app + DMG）；`phelow.sh` 不经壳管运行时；`sync-plugin.sh` 内置插件开发环（清单在 `lib/builtin-plugins.sh`） |
| `docs/plan.md` | 唯一事实源：架构、每条决策的编号与依据（D1–D16）、各里程碑的实测结论 |
| `payload/`、`pieces/` | 构建产物与输入（不进 git） |
| `LICENSE` | MIT |

## 本机构建

前置与完整流程见 [`LAUNCH.md`](LAUNCH.md)。最短路径：

```sh
scripts/build-mac.sh          # → ~/Desktop/Phelow-<版本>.dmg（约 60MB）
```

## 状态与路线

0.10.1（2026-12-28）。未签名（ad-hoc）、未公证、无自动更新；分发前需要 Developer ID 签名与公证。收尾事项见 `docs/plan.md` 的 M3。

## 许可

[MIT](LICENSE)。上游 Pi Roam 同为 MIT；「Phelow」名称与品牌归本项目所有。
