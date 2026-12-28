#!/bin/bash
# 兼容壳：等于 scripts/sync-plugin.sh phelow.skin（插件清单与拷贝规则见 scripts/lib/builtin-plugins.sh）。
#   scripts/sync-skin.sh            # 皮肤来源 ${PHELOW_SKIN}，目标 ${PHELOW_PAYLOAD}（默认都是仓库里的）
set -euo pipefail
exec "$(dirname "$0")/sync-plugin.sh" phelow.skin
