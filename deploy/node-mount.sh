#!/usr/bin/env bash
# Kapselt den Lebenszyklus eines einzelnen FUSE-Mounts gegen einen
# Remote-Hands-Knoten fuers Projektmenue (/home/franz/projects.json).
# Siehe BRIEF.md, Risiko "FUSE-Mount wird bei Absturz/Netzwerkabbruch
# nicht sauber abgebaut": Timeout beim Mounten, Force-Unmount-Fallback
# beim Unmounten.
set -euo pipefail

STATE_DIR="${REMOTE_HANDS_STATE_DIR:-$HOME/.remotehands}"
MOUNT_TIMEOUT_SECONDS=5

usage() {
	echo "Usage:" >&2
	echo "  node-mount.sh mount <addr> <token_file> <mountpoint> [cacert|-insecure] [subpath]" >&2
	echo "  node-mount.sh unmount <mountpoint>" >&2
	echo "  node-mount.sh status <mountpoint>" >&2
	exit 1
}

pidfile_for() {
	local mountpoint="$1"
	echo "$STATE_DIR/$(echo -n "$mountpoint" | md5sum | cut -d' ' -f1).pid"
}

cmd_status() {
	local mountpoint="$1"
	if mountpoint -q "$mountpoint"; then
		echo "mounted"
		return 0
	fi
	echo "not-mounted"
	return 1
}

cmd_mount() {
	local addr="$1" token_file="$2" mountpoint="$3" cacert="${4:-}" subpath="${5:-}"

	if mountpoint -q "$mountpoint" 2>/dev/null; then
		echo "bereits gemountet: $mountpoint"
		return 0
	fi

	mkdir -p "$STATE_DIR" "$mountpoint"
	local token
	token="$(cat "$token_file")"

	local tls_args=()
	if [ "$cacert" = "-insecure" ] || [ -z "$cacert" ]; then
		tls_args=(-insecure-skip-verify)
	else
		tls_args=(-cacert "$cacert")
	fi

	local subpath_args=()
	if [ -n "$subpath" ]; then
		subpath_args=(-subpath "$subpath")
	fi

	local logfile="$STATE_DIR/$(basename "$mountpoint").log"
	nohup remotehands-mount -addr "$addr" -token "$token" -mount "$mountpoint" "${tls_args[@]}" "${subpath_args[@]}" \
		>"$logfile" 2>&1 &
	echo $! >"$(pidfile_for "$mountpoint")"

	local waited=0
	while ! mountpoint -q "$mountpoint" 2>/dev/null; do
		sleep 0.2
		waited=$((waited + 1))
		if [ "$waited" -ge $((MOUNT_TIMEOUT_SECONDS * 5)) ]; then
			echo "Mount-Timeout nach ${MOUNT_TIMEOUT_SECONDS}s - siehe $logfile" >&2
			return 1
		fi
	done
	echo "gemountet: $addr -> $mountpoint"
}

cmd_unmount() {
	local mountpoint="$1"

	if ! mountpoint -q "$mountpoint" 2>/dev/null; then
		echo "war nicht gemountet: $mountpoint"
		rm -f "$(pidfile_for "$mountpoint")"
		return 0
	fi

	if fusermount3 -u "$mountpoint" 2>/dev/null; then
		echo "abgebaut: $mountpoint"
	else
		echo "normaler Unmount fehlgeschlagen, Force-Unmount (lazy)" >&2
		fusermount3 -uz "$mountpoint"
		echo "abgebaut (force): $mountpoint"
	fi
	rm -f "$(pidfile_for "$mountpoint")"
}

case "${1:-}" in
mount)
	[ $# -ge 4 ] || usage
	cmd_mount "$2" "$3" "$4" "${5:-}" "${6:-}"
	;;
unmount)
	[ $# -ge 2 ] || usage
	cmd_unmount "$2"
	;;
status)
	[ $# -ge 2 ] || usage
	cmd_status "$2"
	;;
*)
	usage
	;;
esac
