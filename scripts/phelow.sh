#!/bin/bash
# Start, stop, status and link for the Phelow Pi (plan.md §6 M1 step 4, the contract of §3.4 and
# 附录 C; D3: no copy — the payload runs in place): the payload's interpreter runs the payload's
# pi-roam on this Pi, from the home folder, in the login shell's environment, with a deadline.
# The payload folder is the repo's `payload/`, or what PHELOW_PAYLOAD names (the shell's test
# hook reads the same). The Pi's name is `phelow`, or what PI_NAME names — tests start their own
# under a temporary HOME with it.
#
#   phelow.sh start     start the Pi's server unless it runs (idempotent: already running, a fresh
#                       owner link is printed and nothing restarts); the port and the owner link are
#                       parsed off its output and printed; the whole output is kept under .logs/
#   phelow.sh stop      stop it, within 30 s, then probe the port: it must not answer
#   phelow.sh status    pi-roam's status, as it prints it
#   phelow.sh link      a fresh one-time owner link: login --link (not interactive, 实测), and when
#                       that does not give one, a start instead (idempotent, as above)
#
# A failure prints pi-roam's last line, and the log its `; see <path>` names, if it names one. The
# interpreter always runs by its absolute path in the payload — nothing on the PATH is invoked, so
# this script runs in a bare environment (env -i, a PATH without any interpreter of its own).
#
#   scripts/phelow.sh start|stop|status|link
set -euo pipefail
unset CDPATH
fail() {
	echo "phelow: $*" >&2
	exit 1
}

REPO="$(cd "$(dirname "$0")/.." && pwd -P)"
PI_NAME="${PI_NAME:-phelow}"
ROAM_REL="pi-roam/node_modules/@earendil-works/pi-roam/dist/pi-roam.js"
PAYLOAD_DIR="${PHELOW_PAYLOAD:-$REPO/payload}"
LOGS="$REPO/.logs"
START_DEADLINE=120
STOP_DEADLINE=30
STATUS_DEADLINE=30
LINK_DEADLINE=30
LOGIN_ENV_DEADLINE=8
COPY_NODE=""
COPY_ROAM=""

# Runs the command after the first two arguments within the first's seconds; the second names the
# file the command's output goes to. Answers 124 on a timeout.
run_deadline() {
	local secs="$1" outfile="$2" code=0
	shift 2
	"$@" >"$outfile" 2>&1 &
	local pid=$!
	local waited=0
	while kill -0 "$pid" 2>/dev/null; do
		if [ "$waited" -ge "$secs" ]; then
			kill "$pid" 2>/dev/null || true
			wait "$pid" 2>/dev/null || true
			return 124
		fi
		sleep 1
		waited=$((waited + 1))
	done
	wait "$pid" || code=$?
	return "$code"
}

# The payload this script runs (D3: in place, no copy under a runtime root).
pick_payload() {
	[ -x "$PAYLOAD_DIR/node/bin/node" ] || fail "no interpreter in $PAYLOAD_DIR: run scripts/assemble-payload.sh first"
	[ -f "$PAYLOAD_DIR/$ROAM_REL" ] || fail "no core in $PAYLOAD_DIR ($PAYLOAD_DIR/$ROAM_REL)"
	COPY_NODE="$PAYLOAD_DIR/node/bin/node"
	COPY_ROAM="$PAYLOAD_DIR/$ROAM_REL"
}

ENVV=()
# The login shell's environment, read once (LocalPi's LoginEnvironment): the shell runs as a login
# shell, prints its environment between two markers, and is ended past the deadline. Without a
# usable answer (a PATH above all), this environment with the usual tool folders first on its PATH.
read_login_env() {
	local shell="${SHELL:-/bin/zsh}"
	[ -x "$shell" ] || shell="/bin/zsh"
	local out code=0 line key in_block e has_path i
	out="$(mktemp -t phelow-loginenv)"
	run_deadline "$LOGIN_ENV_DEADLINE" "$out" "$shell" -lc 'printf "__PHELOW_ENV_BEGIN__\n"; /usr/bin/env; printf "__PHELOW_ENV_END__\n"' || code=$?
	ENVV=()
	if [ "$code" = 0 ] && grep -q '^__PHELOW_ENV_BEGIN__$' "$out" && grep -q '^__PHELOW_ENV_END__$' "$out"; then
		in_block=0
		while IFS= read -r line; do
			case "$line" in
				__PHELOW_ENV_BEGIN__) in_block=1; continue ;;
				__PHELOW_ENV_END__) in_block=0; continue ;;
			esac
			[ "$in_block" = 1 ] || continue
			case "$line" in
				[[:alpha:]_]*=*) ;;
				*) continue ;;
			esac
			key="${line%%=*}"
			# The shell's own bookkeeping (LoginEnvironment.parse): a Pi keeps its own.
			case "$key" in
				SHLVL | PWD | OLDPWD | _) continue ;;
			esac
			ENVV+=("$line")
		done < <(sed -n '/^__PHELOW_ENV_BEGIN__$/,/^__PHELOW_ENV_END__$/p' "$out")
	fi
	rm -f "$out"
	has_path=0
	for e in ${ENVV[@]+"${ENVV[@]}"}; do
		case "$e" in
			PATH=?*) has_path=1 ;;
		esac
	done
	if [ "$has_path" != 1 ]; then
		ENVV=()
		while IFS= read -r line; do
			case "$line" in
				[[:alpha:]_]*=*) ;;
				*) continue ;;
			esac
			case "${line%%=*}" in
				SHLVL | PWD | OLDPWD | _) continue ;;
			esac
			ENVV+=("$line")
		done < <(/usr/bin/env)
		ENVV+=("PATH=/opt/homebrew/bin:/usr/local/bin:$HOME/.local/bin:/usr/bin:/bin:/usr/sbin:/sbin")
		local tool_dirs="/opt/homebrew/bin:/usr/local/bin:$HOME/.local/bin" entry
		for i in ${!ENVV[@]+"${!ENVV[@]}"}; do
			entry="${ENVV[$i]}"
			# shellcheck disable=SC2004 # the indexed assignment below reads as arithmetic to shellcheck
			case "$entry" in
				PATH=?*) ENVV[$i]="PATH=${tool_dirs}:${entry#PATH=}" ;;
			esac
		done
	fi
	ENVV+=("HOME=${HOME:?phelow: no HOME in the environment}")
}

# pi-roam of this Pi, running the command $1 (its arguments follow): the payload's interpreter and
# core, cwd the home folder, the login environment. Call it through run_deadline so its output
# lands in a file; with `exec`, the deadline's kill lands on pi-roam itself.
run_roam() {
	cd "$HOME"
	exec /usr/bin/env -i ${ENVV[@]+"${ENVV[@]}"} "$COPY_NODE" "$COPY_ROAM" --pi "$PI_NAME" "$@"
}

# Whether the port answers on this machine (the probe after a stop).
port_open() {
	(exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null || return 1
	return 0
}

parse_port() {
	grep -Eo 'port [0-9]+' "$1" 2>/dev/null | head -1 | cut -d' ' -f2 || true
}

parse_status_port() {
	sed -n 's/^[[:space:]]*port[[:space:]]\{1,\}\([0-9][0-9]*\)[[:space:]]*$/\1/p' "$1" 2>/dev/null | head -1 || true
}

# The first link-shaped token of the output: the owner link (its line's shape is recorded in
# plan.md §3.4; the parse reads the URL alone, not the words around it).
parse_link() {
	grep -Eo 'https?://[^[:space:]]+' "$1" 2>/dev/null | head -1 || true
}

# A failed pi-roam: its last line, and the log that line names with `; see <path>`.
show_failure() {
	local line logpath
	echo "phelow: pi-roam failed:" >&2
	line="$(grep -v '^[[:space:]]*$' "$1" 2>/dev/null | tail -1 || true)"
	if [ -n "$line" ]; then
		echo "  $line" >&2
		case "$line" in
		 *"; see "*)
			logpath="${line##*; see }"
			logpath="${logpath%"${logpath##*[! ]}"}"
			[ -e "$logpath" ] && echo "  its log: $logpath" >&2
			[ -e "$logpath" ] || echo "  the log it names is not there: $logpath" >&2
			;;
		esac
	fi
	echo "  full output: $1" >&2
}

# 发行版自带插件的锁（plan.md D14；与 mygo/pluginlock.go 同一套规则）：start 前把这个 Pi 自己的 pi.json
# 里 plugins.on 加上 phelow.skin——上游的「文件锁」，插件页的开关变灰、plugin off 被拒。不可卸载不用做：
# 上游的卸载只对插件源存在，内置插件不属于任何源。已经锁着一个字节不写；读不了 / 不是 JSON / 结构不对
# 就不碰、记一句照常启动（皮肤仍是内置且默认开，只是少了锁）。用户插件目录里有同名副本时内置的赢
# （实测 2026-12-27），这里只提醒，不替人删。
BUILTIN_PLUGIN="phelow.skin"
lock_builtin_plugins() {
	local name="$BUILTIN_PLUGIN" file="$HOME/.config/pi/server/$PI_NAME/pi.json" clash tmp has_on=false has_off=false
	for clash in "$HOME/.config/pi/server/$PI_NAME/plugins/$name" "$HOME/.config/pi/plugins/$name"; do
		if [ -e "$clash" ] || [ -L "$clash" ]; then
			echo "phelow: plugin clash: 用户插件目录里有一份同名的 ${name}（${clash}）；内置的那份优先，这份不会被加载——用不着就删掉" >&2
		fi
	done
	if [ ! -e "$file" ]; then
		mkdir -p "$(dirname "$file")"
		printf '{\n  "plugins": {\n    "on": [\n      "%s"\n    ]\n  }\n}\n' "$name" >"$file"
		chmod 600 "$file"
		echo "phelow: plugin lock: $name 已锁开（${file}）" >&2
		return 0
	fi
	if ! jq -e 'type == "object"' "$file" >/dev/null 2>&1; then
		echo "phelow: WARNING $file 不是 JSON 对象，没锁 ${name}（它仍是内置且默认开）" >&2
		return 0
	fi
	if ! jq -e '(.plugins // {} | type) == "object" and ((.plugins.on? // []) | type) == "array" and ((.plugins.off? // []) | type) == "array"' "$file" >/dev/null 2>&1; then
		echo "phelow: WARNING $file 的 plugins 段不是预期的形状，没锁 ${name}（它仍是内置且默认开）" >&2
		return 0
	fi
	jq -e --arg n "$name" '(.plugins.on // []) | index($n) != null' "$file" >/dev/null 2>&1 && has_on=true
	jq -e --arg n "$name" '(.plugins.off // []) | index($n) != null' "$file" >/dev/null 2>&1 && has_off=true
	if $has_on && ! $has_off; then
		return 0
	fi
	tmp="$(mktemp "$(dirname "$file")/.pi.json.XXXXXX")"
	if ! jq --arg n "$name" '
		.plugins = ((.plugins // {})
			| .on = ((.on // []) | map(select(. != $n)) + [$n])
			| (if has("off") then .off = (.off | map(select(. != $n))) else . end))
	' "$file" >"$tmp" 2>/dev/null; then
		rm -f "$tmp"
		echo "phelow: WARNING 改不了 ${file}，没锁 ${name}（它仍是内置且默认开）" >&2
		return 0
	fi
	chmod "$(stat -f %Lp "$file")" "$tmp"
	mv "$tmp" "$file"
	echo "phelow: plugin lock: $name 已锁开（${file}）" >&2
}

do_start() {
	local logfile code=0 port link
	pick_payload
	read_login_env
	lock_builtin_plugins
	mkdir -p "$LOGS"
	logfile="$LOGS/start-$(date +%Y%m%d-%H%M%S)-$$.log"
	run_deadline "$START_DEADLINE" "$logfile" run_roam start || code=$?
	if [ "$code" = 124 ]; then
		echo "phelow: start did not finish within ${START_DEADLINE}s" >&2
		show_failure "$logfile"
		exit 124
	fi
	if [ "$code" != 0 ]; then
		show_failure "$logfile"
		exit "$code"
	fi
	port="$(parse_port "$logfile")"
	link="$(parse_link "$logfile")"
	echo "payload: $PAYLOAD_DIR"
	if [ -n "$port" ]; then
		echo "port: $port"
	fi
	if [ -n "$link" ]; then
		echo "owner link: $link"
	else
		echo "phelow: no owner link in the start output:" >&2
		cat "$logfile" >&2
	fi
	echo "log: $logfile"
}

do_stop() {
	local code=0 slog stoplog port
	pick_payload
	read_login_env
	mkdir -p "$LOGS"
	# The port before the stop, for the probe after it.
	slog="$(mktemp -t phelow-status)"
	run_deadline "$STATUS_DEADLINE" "$slog" run_roam status || true
	port="$(parse_status_port "$slog")"
	rm -f "$slog"
	stoplog="$LOGS/stop-$(date +%Y%m%d-%H%M%S)-$$.log"
	run_deadline "$STOP_DEADLINE" "$stoplog" run_roam stop || code=$?
	if [ "$code" = 124 ]; then
		echo "phelow: stop did not finish within ${STOP_DEADLINE}s" >&2
		show_failure "$stoplog"
		exit 124
	fi
	if [ "$code" != 0 ]; then
		show_failure "$stoplog"
		exit "$code"
	fi
	echo "stop said: $(grep -v '^[[:space:]]*$' "$stoplog" | tail -1 || true)"
	echo "log: $stoplog"
	if [ -n "$port" ]; then
		if port_open "$port"; then
			echo "phelow: the port $port still answers" >&2
			exit 1
		fi
		echo "port $port no longer answers"
	else
		echo "phelow: no port to probe (the status before the stop named none)"
	fi
}

do_status() {
	local code=0 logfile
	pick_payload
	read_login_env
	mkdir -p "$LOGS"
	logfile="$LOGS/status-$(date +%Y%m%d-%H%M%S)-$$.log"
	run_deadline "$STATUS_DEADLINE" "$logfile" run_roam status || code=$?
	if [ "$code" = 124 ]; then
		echo "phelow: status did not finish within ${STATUS_DEADLINE}s" >&2
		exit 124
	fi
	cat "$logfile"
	exit "$code"
}

do_link() {
	local code=0 logfile link
	pick_payload
	read_login_env
	mkdir -p "$LOGS"
	logfile="$LOGS/link-$(date +%Y%m%d-%H%M%S)-$$.log"
	run_deadline "$LINK_DEADLINE" "$logfile" run_roam login --link || code=$?
	link="$(parse_link "$logfile")"
	if [ "$code" = 0 ] && [ -n "$link" ]; then
		echo "owner link: $link"
		echo "log: $logfile"
		exit 0
	fi
	# Not a link from login --link (it refused, or it asked and nobody answered): a start instead,
	# which is idempotent — already running, it prints a fresh link and restarts nothing.
	echo "phelow: login --link gave no link (exit $code); a start makes one" >&2
	echo "  its output: $logfile" >&2
	do_start
}

case "${1:-}" in
start) do_start ;;
stop) do_stop ;;
status) do_status ;;
link) do_link ;;
*)
	echo "usage: phelow.sh start|stop|status|link   (PI_NAME overrides the Pi's name, now $PI_NAME)" >&2
	exit 2
	;;
esac
