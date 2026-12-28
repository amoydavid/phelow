#!/bin/bash
# 兼容壳：等于 scripts/sync-plugin.sh phelow.home。
#   scripts/sync-home.sh            # 首页 fork 来源 ${PHELOW_HOME}，目标 ${PHELOW_PAYLOAD}
set -euo pipefail
exec "$(dirname "$0")/sync-plugin.sh" phelow.home
