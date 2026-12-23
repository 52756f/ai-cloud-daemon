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

# Referenzzaehler + Lock pro Mountpoint: mehrere Sessions (z.B. zwei parallele
# Claude-Code-Instanzen) koennen sich denselben Mount teilen; unmount baut ihn
# erst ab, wenn die letzte Session fertig ist.
refsfile_for() {
	local mountpoint="$1"
	echo "$STATE_DIR/$(echo -n "$mountpoint" | md5sum | cut -d' ' -f1).refs"
}

lockfile_for() {
	local mountpoint="$1"
	echo "$STATE_DIR/$(echo -n "$mountpoint" | md5sum | cut -d' ' -f1).lock"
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

	mkdir -p "$STATE_DIR" "$mountpoint"
	local refsfile; refsfile="$(refsfile_for "$mountpoint")"
	exec 200>"$(lockfile_for "$mountpoint")"
	flock -x 200

	if mountpoint -q "$mountpoint" 2>/dev/null; then
		local refs=$(( $(cat "$refsfile" 2>/dev/null || echo 0) + 1 ))
		echo "$refs" >"$refsfile"
		echo "bereits gemountet: $mountpoint (refs=$refs)"
		return 0
	fi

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
	# 200>&- schliesst den Lock-fd im Hintergrundprozess: der laeuft dauerhaft
	# weiter und wuerde sonst den Lock fuer immer offen halten (Deadlock bei
	# jedem spaeteren mount/unmount auf denselben Mountpoint).
	nohup remotehands-mount -addr "$addr" -token "$token" -mount "$mountpoint" "${tls_args[@]}" "${subpath_args[@]}" \
		>"$logfile" 2>&1 200>&- &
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
	echo 1 >"$refsfile"
	echo "gemountet: $addr -> $mountpoint"
}

cmd_unmount() {
	local mountpoint="$1"

	mkdir -p "$STATE_DIR"
	local refsfile; refsfile="$(refsfile_for "$mountpoint")"
	exec 200>"$(lockfile_for "$mountpoint")"
	flock -x 200

	if ! mountpoint -q "$mountpoint" 2>/dev/null; then
		echo "war nicht gemountet: $mountpoint"
		rm -f "$(pidfile_for "$mountpoint")" "$refsfile"
		return 0
	fi

	local refs=$(( $(cat "$refsfile" 2>/dev/null || echo 1) - 1 ))
	if [ "$refs" -gt 0 ]; then
		echo "$refs" >"$refsfile"
		echo "noch in Benutzung (refs=$refs), nicht abgebaut: $mountpoint"
		return 0
	fi

	if fusermount3 -u "$mountpoint" 2>/dev/null; then
		echo "abgebaut: $mountpoint"
	else
		echo "normaler Unmount fehlgeschlagen, Force-Unmount (lazy)" >&2
		fusermount3 -uz "$mountpoint"
		echo "abgebaut (force): $mountpoint"
	fi
	rm -f "$(pidfile_for "$mountpoint")" "$refsfile"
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
