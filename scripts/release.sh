#!/bin/bash
# 发布一条 Phelow 版本（plan.md M4，D19）：上游跟随 + 自身变更的全流程。
# 更新 = 整包（壳 + 运行时一起）：上游核心变了重跑本脚本即可，运行时不单独走通道（D20）。
#
# 前置（各自已就绪即可跳过对应步骤）：
#   - 上游 checkout 接了真实 remote（跟进上游的前提，见 docs/plan.md §7）
#   - pieces/（上游打包）、payload/（装配）有现成产物；--from-upstream 重跑前两步
#   - 更新签名密钥（mygo keygen，见 LAUNCH.md「发布与更新」）
#   - feed 托管：updates.github 指向的 GitHub 仓库（或 updates.url 的 HTTPS 目录可写）
#
# 用法：
#   scripts/release.sh                  # 用现成 payload/feed 出包 + 暂存 feed 文件
#   scripts/release.sh --from-upstream  # 从上游 pull 开始全量重跑（含 --rebuild-payload）
#   scripts/release.sh --scratch        # 同上，但包在克隆里出（mygo/build 的 app 正在运行时必须）
#   scripts/publish-release.sh          # 把归档 + manifest + DMG 发到 GitHub Release（应用从这里更新）
#
# 版本号：手工改 mygo/mygo.config.ts（规则：壳功能 minor +1；纯上游跟进 patch +1）；
# CHANGELOG.md 必须有对应 `## [x.y.z] - 日期` 小节（更新器读它做 release notes）。
set -euo pipefail
unset CDPATH

REPO="$(cd "$(dirname "$0")/.." && pwd)"
FROM_UPSTREAM=0
SCRATCH=0
UPLOAD_CMD=""
while [ $# -gt 0 ]; do
	case "$1" in
	--from-upstream) FROM_UPSTREAM=1; shift ;;
	--scratch) SCRATCH=1; shift ;;
	--upload) UPLOAD_CMD="$2"; shift 2 ;;
	*) echo "usage: $0 [--from-upstream] [--scratch] [--upload <命令 %s 为 feed 目录>]" >&2; exit 2 ;;
	esac
done

echo "release: 1/4 上游"
if [ "$FROM_UPSTREAM" = 1 ]; then
	git -C ~/code/projects/pi-roam pull --ff-only
	"$REPO/scripts/build-pieces.sh"
fi

echo "release: 2/4 运行时装配"
if [ "$FROM_UPSTREAM" = 1 ]; then
	PIECES="$(ls -d "$REPO"/pieces/*/ 2>/dev/null | sort | tail -1)"
	"$REPO/scripts/assemble-payload.sh" "${PIECES%/}"
fi

echo "release: 3/4 内置插件同步"
"$REPO/scripts/sync-plugin.sh" --all

echo "release: 4/4 打包（签名 + 更新归档 + DMG）"
"$REPO/scripts/build-mac.sh" $([ "$FROM_UPSTREAM" = 1 ] && echo --rebuild-payload || true) $([ "$SCRATCH" = 1 ] && echo --scratch || true)

FEED="$REPO/feed"
ls "$FEED"/update-darwin-arm64.json >/dev/null 2>&1 || fail() {
	echo "release: feed 里没有 manifest（构建未签名？）"; exit 1
}
if [ -n "$UPLOAD_CMD" ]; then
	# %s 占位替换为 feed 目录；上传完成后才算发布
	echo "release: 上传 feed"
	${UPLOAD_CMD//%s/$FEED}
	echo "release: 已发布——已安装的应用将在下次检查时看到新版本"
else
	echo "release: feed 文件在 ${FEED}——手动上传（建议 manifest 最后传）"
fi
if [ "$SCRATCH" = 1 ]; then
	echo "release: 包在 $REPO/.build-scratch/ 下；发布用 PHELOW_BUILD_DIR=$REPO/.build-scratch/src/mygo/build/darwin-arm64 scripts/publish-release.sh"
fi
echo "release: 完成。安装：打开 DMG 拖进「应用程序」覆盖；已装应用等更新提示或托盘「检查更新…」"
