// Phelow 壳（mygo 版，2026-12-27 起为正式壳；Electron 版在 electron/ 留作回退）的打包配置。前端零构建：壳封面由 main.go 用 //go:embed 塞进
// 二进制（mygo.SetFrontend），所以不写 devUrl / devCommand / buildCommand / frontendDist。
// 运行时（payload）放 resources/runtime/，`mygo build` 会把它拷进 .app 的
// Contents/Resources/runtime/（壳直接从那里跑，D3：不复制）。
// 注：不 import mygo-cli 的 defineConfig——本仓库没有 npm 依赖，普通对象就够
// （mygo CLI 的配置加载器只要 default export 是配置对象）。
// 自动更新（M4，D18–D21）：mygo 内建更新器——Ed25519 公钥编进应用，feed 指向 HTTPS 目录。
// url 的正式托管未定稿（GitHub releases / R2 / 自有服务器三选一），构建时可用
// PHELOW_FEED_URL 环境变量改写；未配置时更新器安静失败，其余功能不受影响。
// CHANGELOG 用 Keep a Changelog 标题（## [x.y.z] - 日期），更新器读它做 release notes。
export default {
  name: "Phelow",
  // 应用标识符：所有者域名 phelow.com 的反写（2026-12-29 由 dev.phelow.app 改来；标识符一变系统就当成另一个应用、
  // 更新器也会拒收跨标识符的包，改这一次之后不要再动）。
  identifier: "com.phelow.app",
  version: "0.15.12",
  out: "build",
  slug: "phelow",
  updates: {
    publicKey: "MxJ6lIARECJb4rTwjw/1Id1NGc3SovFjzQeVy4VtFdo=",
    privateKey: "~/Library/Application Support/mygo/update-keys/mygo-update.key",
    github: "phelow-works/phelow",
    changelog: "../CHANGELOG.md",
    deltas: 3,
  },
  macos: {
    // 品牌图标（media-desk/assets/brand 的 phelow-mark 双竖笔，深底圆角，icons/make.sh 再生成）
    icon: "./icons/Phelow.icns",
    // 系统面板（打开/保存、新建文件夹）跟系统语言走中文：0.9.1 的 plist 后处理改由配置声明
    infoPlist: { CFBundleLocalizations: ["zh-Hans", "en"] },
  },
};
