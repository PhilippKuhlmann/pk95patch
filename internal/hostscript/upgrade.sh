# PK95 Patch – upgrade: install updates (PK95_MODE security|all|packages, PK95_PACKAGES and
# PK95_EXCLUDE are space-separated names or shell patterns), then report like a scan.
PM=$(pk_manager)
pk_facts
if [ "$PM" = none ]; then
	sec error
	echo "Kein unterstützter Paketmanager gefunden (apt oder dnf)."
	exit 3
fi
pk_refresh
avail=$(mktemp)
pk_upgradable >"$avail"
held=""
case $PM in
apt) held=$(apt-mark showhold 2>/dev/null) ;;
esac
set -f # patterns in PK95_PACKAGES / PK95_EXCLUDE must not expand to file names
list=""
blockhold=""
while IFS='	' read -r name cur new secu origin; do
	[ -n "$new" ] || continue
	case $PK95_MODE in
	security) [ "$secu" = 1 ] || continue ;;
	packages) pk_match "$name" $PK95_PACKAGES || continue ;;
	esac
	if [ -n "$PK95_EXCLUDE" ] && pk_match "$name" $PK95_EXCLUDE; then
		log "Ausgeschlossen: $name"
		continue
	fi
	if [ -n "$held" ] && printf '%s\n' "$held" | grep -qx "${name%%:*}"; then
		log "Gesperrt (hold): $name"
		continue
	fi
	if [ -n "${PK95_BLOCK:-}" ] && pk_blocked "$name" "$new"; then
		log "Gesperrt (Update-Sperre in PK95 Patch): $name $new"
		blockhold="$blockhold ${name%%:*}"
		continue
	fi
	if [ -n "${PK95_PIN:-}" ] && ! pk_pinned "$name" "$new"; then
		log "Noch nicht freigegeben (Verzögerung bzw. Rollout-Ring): $name $new – kommt im nächsten Lauf"
		blockhold="$blockhold ${name%%:*}"
		continue
	fi
	list="$list $name"
done <"$avail"
rm -f "$avail"
# blocked updates must not come in as dependencies either: hold them for this run (released at
# the end and by the EXIT trap)
pk_tmphold=""
if [ "$PM" = apt ] && [ -n "$blockhold" ]; then
	for b in $blockhold; do
		printf '%s\n' "$held" | grep -qx "$b" || pk_tmphold="$pk_tmphold $b"
	done
	if [ -n "$pk_tmphold" ]; then
		# shellcheck disable=SC2086
		apt-mark hold $pk_tmphold >/dev/null 2>&1
		log "Für diesen Lauf gesperrt:$pk_tmphold"
	fi
fi
pm_mode=$PM
gone="" bad="" extra=""
if [ "$PM" = apt ] && [ -n "$list" ] && { [ "$PK95_MODE" = full ] || { [ "$PK95_MODE" = all ] && pk_is_proxmox; }; }; then
	pm_mode=full
	# Proxmox: full-upgrade as the vendor requires – but never when it would remove
	# Proxmox itself (wrong or missing repositories)
	gone=$(apt-get -s -q -o Debug::NoLocking=1 dist-upgrade 2>/dev/null | awk '/^Remv / { print $2 }')
	bad=$(printf '%s\n' "$gone" | grep -xE 'proxmox-ve|pve-manager|qemu-server|pve-cluster|pve-container|pve-ha-manager|proxmox-backup-server|proxmox-kernel-helper|pve-kernel-helper|ceph-common' | tr '\n' ' ')
	# mode full: only the removals the user saw in the preview and allowed
	if [ "$PK95_MODE" = full ]; then
		for g in $gone; do
			case " $PK95_ALLOW " in *" $g "*) ;; *) extra="$extra $g" ;; esac
		done
	fi
	# a policy run (PK95_FALLBACK=1) installs the rest without removals instead of giving up
	if [ "$PK95_MODE" = full ] && [ "${PK95_FALLBACK:-}" = 1 ] && [ -n "$bad$extra" ]; then
		log "Full-Upgrade würde entfernen:$extra $bad– nicht freigegeben. Installiere stattdessen ohne Entfernungen."
		pm_mode=apt
	fi
fi
# apt without removals: one update that needs a removal (a new dependency replaces an old
# package) would let the whole transaction fail – set such updates aside, install the rest
skipped=""
if [ "$pm_mode" = apt ] && [ -n "$list" ] && ! pk_apt_sim $list; then
	log "Einige Updates brauchen eine Paketentfernung – prüfe die Pakete einzeln …"
	okl=""
	for p in $list; do
		if pk_apt_sim "$p"; then okl="$okl $p"; else skipped="$skipped $p"; fi
	done
	list=$okl
	log "Zurückgestellt (brauchen full-upgrade):$skipped"
fi
sec plan
for p in $list; do echo "$p"; done
sec skipped
for p in $skipped; do echo "$p"; done
rc=0
hooked=""
if [ -z "$list" ]; then
	log "Nichts zu installieren."
elif ! pk_hooks pre-upgrade "${list# }"; then
	sec error
	echo "Abgebrochen: Vorher-Skript $PK95_HOOK_FAILED fehlgeschlagen – nichts installiert."
	rc=6
	list=""
else
	hooked=1
	log "Installiere:$list"
	case $pm_mode in
	full)
		if [ -n "$bad" ]; then
			sec error
			echo "Abgebrochen: das Upgrade würde Proxmox-Pakete entfernen ($bad). Paketquellen prüfen (pve-no-subscription bzw. Enterprise-Repo)."
			rc=4
		elif [ -n "$extra" ]; then
			sec error
			echo "Abgebrochen: full-upgrade würde zusätzlich entfernen:$extra – nicht freigegeben. Neu prüfen und die Vorschau ansehen."
			rc=4
		else
			if [ -n "$gone" ]; then log "Wird entfernt (ersetzt): $(printf '%s ' $gone)"; fi
			# exclusions: hold the matching installed packages during the upgrade
			tmphold=""
			if [ -n "$PK95_EXCLUDE" ]; then
				for ipkg in $(dpkg-query -W -f='${Package}\n' 2>/dev/null); do
					if pk_match "$ipkg" $PK95_EXCLUDE && ! printf '%s\n' "$held" | grep -qx "$ipkg"; then tmphold="$tmphold $ipkg"; fi
				done
			fi
			if [ -n "$tmphold" ]; then
				# shellcheck disable=SC2086
				apt-mark hold $tmphold >/dev/null 2>&1
				log "Für dieses Upgrade gesperrt:$tmphold"
			fi
			pk_apt_retry apt-get -q -y -o DPkg::Lock::Timeout=600 -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold dist-upgrade
			rc=$?
			if [ -n "$tmphold" ]; then
				# shellcheck disable=SC2086
				apt-mark unhold $tmphold >/dev/null 2>&1
			fi
		fi
		;;
	apt)
		# "install" marks the named packages as manually installed: remember the automatic ones
		auto=$(apt-mark showauto 2>/dev/null)
		# --no-remove: never remove a package to satisfy a dependency (aborts instead)
		# shellcheck disable=SC2086
		pk_apt_retry apt-get -q -y --no-remove -o DPkg::Lock::Timeout=600 -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold \
			install --only-upgrade $list
		rc=$?
		reauto=""
		for p in $list; do
			if printf '%s\n' "$auto" | grep -qx "$p"; then reauto="$reauto $p"; fi
		done
		if [ -n "$reauto" ]; then
			# shellcheck disable=SC2086
			apt-mark auto $reauto >/dev/null 2>&1
		fi
		;;
	dnf | yum)
		# the exclusions also hold for dependencies of the listed packages
		xs=""
		for x in $PK95_EXCLUDE $blockhold; do xs="$xs -x $x"; done
		# shellcheck disable=SC2086
		pk_run $PM -y $xs upgrade $list
		rc=$?
		;;
	esac
fi
if [ -n "$pk_tmphold" ]; then
	# shellcheck disable=SC2086
	apt-mark unhold $pk_tmphold >/dev/null 2>&1
	pk_tmphold=""
fi
set +f
if [ -n "$hooked" ]; then
	pk_hooks post-upgrade "${list# }" "$rc"
fi
PK95_MODE=report # the report below looks like a scan
sec status
echo $rc
# PK95_RESTART=1: restart the services that still run replaced code (protected ones excepted)
if [ "${PK95_RESTART:-}" = 1 ] && [ $rc = 0 ] && [ -n "$list" ]; then
	units=$(pk_restart_list | while read -r u; do pk_protected "$u" || echo "$u"; done)
	if [ -n "$units" ]; then
		sec restarted
		set -f # the names are plain unit names (pk_restart_list), never patterns
		# shellcheck disable=SC2086
		pk_restart_units $units
		set +f
	fi
fi
pk_installed
pk_upgradable
pk_reboot
pk_restart
pk_auto
pk_pve
pk_hooklist
pk_pkglog
sec end
exit $rc
