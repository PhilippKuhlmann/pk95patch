# PK95 Patch – hold: lock or unlock packages (PK95_ACTION hold|unhold, PK95_PACKAGES exact
# names) with apt-mark or dnf versionlock; the scan follows.
PM=$(pk_manager)
case $PM in
apt)
	# shellcheck disable=SC2086
	if ! apt-mark "$PK95_ACTION" $PK95_PACKAGES >&2; then
		sec error
		echo "apt-mark $PK95_ACTION ist fehlgeschlagen."
		sec end
		exit 1
	fi
	;;
dnf | yum)
	op=add
	[ "$PK95_ACTION" = unhold ] && op=delete
	# shellcheck disable=SC2086
	if ! $PM -q versionlock $op $PK95_PACKAGES >&2; then
		sec error
		echo "dnf versionlock ist fehlgeschlagen (Paket python3-dnf-plugin-versionlock installiert?)."
		sec end
		exit 1
	fi
	;;
esac
if [ "$PK95_ACTION" = unhold ]; then log "Sperre aufgehoben:$PK95_PACKAGES"; else log "Gesperrt:$PK95_PACKAGES"; fi
