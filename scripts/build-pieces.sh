#!/bin/bash
# Builds the pieces the payload assembles from (plan.md §6 M1 step 1, 附录 A): runs upstream's
# `npm run pieces:roam:local -- --out <repo>/pieces/<date>/` at the upstream checkout's root.
#
# The checkout is the build input only: everything it writes stays inside its own documented build
# places (dist outputs and the like); the distribution pieces land in this repository under
# pieces/<date>/ and nowhere else. The build needs the pinned interpreter v26.15.1 on the PATH and
# the eight system daemons of packages/env/bin in the checkout (apps/roam-mac/scripts/nightly-daemons.sh
# or Cargo make them; that is the upstream-documented flow for build inputs).
#
#   scripts/build-pieces.sh                    → pieces/<today>/
#
# Re-running the same day reuses pieces/<date>/ when its manifest.json is already there;
# PHELOW_FORCE=1 rebuilds into it (passes --force to the upstream script).
set -euo pipefail
unset CDPATH
fail() {
	echo "build-pieces: $*" >&2
	exit 1
}

REPO="$(cd "$(dirname "$0")/.." && pwd -P)"
UPSTREAM="${PHELOW_UPSTREAM:-/Users/mac/code/projects/pi-roam}"
PINNED="$HOME/.nvm/versions/node/v26.15.1"

[ -d "$UPSTREAM" ] || fail "no upstream checkout at $UPSTREAM (set PHELOW_UPSTREAM)"
[ -f "$UPSTREAM/package.json" ] || fail "$UPSTREAM is not the upstream checkout root"
[ -x "$PINNED/bin/node" ] || fail "the pinned interpreter v26.15.1 is missing: $PINNED/bin/node"

# The build runs the pinned interpreter (v26.15.1): it goes first on the PATH, where the
# checkout's own npm script picks it up.
export PATH="$PINNED/bin:$PATH"
VERSION="$("$PINNED/bin/node" --version)"
[ "$VERSION" = "v26.15.1" ] || fail "the pinned interpreter reports $VERSION, want v26.15.1"

# The eight system daemons must sit in the checkout before the build (install-pieces.ts refuses
# otherwise). A missing one is a build input to make the upstream way, not something to patch.
SYSTEMS="android-arm64 android-x64 darwin-arm64 darwin-x64 linux-arm64 linux-x64 windows-arm64 windows-x64"
missing=""
for system in $SYSTEMS; do
	[ -n "$(ls "$UPSTREAM/packages/env/bin/pi-env-$system/" 2>/dev/null || true)" ] || missing="$missing $system"
done
[ -z "$missing" ] || fail "packages/env/bin lacks the daemons of:$missing
  make them the upstream way: $UPSTREAM/apps/roam-mac/scripts/nightly-daemons.sh (nightly artifacts)
  or build them from source with Cargo (packages/env, npm run build:daemon)"
command -v unzip >/dev/null 2>&1 || fail "unzip is missing (the build unpacks the official archives with it)"

DATE="$(date +%Y-%m-%d)"
OUT="$REPO/pieces/$DATE"
if [ -f "$OUT/manifest.json" ] && [ "${PHELOW_FORCE:-0}" != "1" ]; then
	echo "build-pieces: reusing $OUT (manifest.json is there; PHELOW_FORCE=1 rebuilds)"
	exit 0
fi
if [ "${PHELOW_FORCE:-0}" = "1" ]; then
	FORCE_ARG="--force"
else
	FORCE_ARG=""
fi

echo "build-pieces: upstream $UPSTREAM"
echo "build-pieces: interpreter $VERSION, out $OUT"
echo "build-pieces: this takes a while (all-platform pieces, hundreds of MB) — watch this log"
cd "$UPSTREAM"
# shellcheck disable=SC2086 # FORCE_ARG is empty or the single word --force
npm run pieces:roam:local -- --out "$OUT" $FORCE_ARG
echo "build-pieces: done: $OUT"
