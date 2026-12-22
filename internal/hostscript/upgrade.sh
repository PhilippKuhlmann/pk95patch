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
if [ -n "$pk_simerr" ]; then
	rm -f "$avail"
	sec error
	echo "$pk_simerr"
	sec status
	echo 3
	sec end
	exit 3
fi
held=""
case $PM in
apt) held=$(apt-mark showhold 2>/dev/null) ;;
esac
set -f # patterns in PK95_PACKAGES / PK95_EXCLUDE must not expand to file names
list=""
blockhold=""
waithold=""
while IFS='	' read -r name cur new secu origin; do
	[ -n "$new" ] || continue
	case $PK95_MODE in
	security) [ "$secu" = 1 ] || continue ;;
	packages)
		if ! pk_match "$name" $PK95_PACKAGES; then
			# a policy run with approved versions: what is not approved may not come in as a
			# dependency either (new packages, "-", have nothing to hold)
			if [ -n "${PK95_PIN:-}" ] && [ "$cur" != - ]; then waithold="$waithold ${name%%:*}"; fi
			continue
		fi
		;;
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
# Blocked and excluded packages must not come in as dependencies either: hold them for this run
# (released at the end, by the EXIT trap or by the next script) – before anything is simulated:
# with holds apt may find another way, e.g. remove a package.
if [ "$PM" = apt ] && [ -n "$list" ]; then
	xhold=""
	if [ -n "$PK95_EXCLUDE" ]; then
		for ipkg in $(dpkg-query -W -f='${db:Status-Abbrev}\t${Package}\n' 2>/dev/null | awk -F'\t' '$1 ~ /^[ih]i/ { print $2 }'); do
			if pk_match "$ipkg" $PK95_EXCLUDE; then xhold="$xhold $ipkg"; fi
		done
	fi
	# shellcheck disable=SC2046
	pk_hold $(for b in $blockhold $waithold $xhold; do printf '%s\n' "$held" | grep -qxF "$b" || echo "$b"; done | sort -u)
fi
# pk_full_check: may dist-upgrade do what apt plans now? Otherwise refuse says why not.
# Proxmox: never when it would remove Proxmox itself (wrong or missing repositories). Mode full:
# only the removals the user saw in the preview and allowed.
gone="" refuse=""
pk_full_check() {
	refuse=""
	if ! gone=$(apt-get -s -q -o Debug::NoLocking=1 dist-upgrade 2>/dev/null); then
		refuse="apt kann das Upgrade nicht berechnen."
		return 1
	fi
	gone=$(printf '%s\n' "$gone" | awk '/^Remv / { print $2 }')
	bad=$(printf '%s\n' "$gone" | grep -xE 'proxmox-ve|pve-manager|qemu-server|pve-cluster|pve-container|pve-ha-manager|proxmox-backup-server|proxmox-kernel-helper|pve-kernel-helper|ceph-common' | tr '\n' ' ')
	extra=""
	if [ "$PK95_MODE" = full ]; then
		for g in $gone; do
			case " $PK95_ALLOW " in *" $g "*) ;; *) extra="$extra $g" ;; esac
		done
	fi
	if [ -n "$bad" ]; then
		refuse="das Upgrade würde Proxmox-Pakete entfernen ($bad). Paketquellen prüfen (pve-no-subscription bzw. Enterprise-Repo)."
	elif [ -n "$extra" ]; then
		refuse="full-upgrade würde zusätzlich entfernen:$extra – nicht freigegeben. Neu prüfen und die Vorschau ansehen."
	fi
	[ -z "$refuse" ]
}
pm_mode=$PM
if [ "$PM" = apt ] && [ -n "$list" ] && { [ "$PK95_MODE" = full ] || { [ "$PK95_MODE" = all ] && pk_is_proxmox; }; }; then
	pm_mode=full # Proxmox: full-upgrade as the vendor requires
	# a policy run (PK95_FALLBACK=1) installs the rest without removals instead of giving up
	if ! pk_full_check && [ "$PK95_MODE" = full ] && [ "${PK95_FALLBACK:-}" = 1 ]; then
		log "Kein Full-Upgrade: $refuse Installiere stattdessen ohne Entfernungen."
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
	log "Zurückgestellt (brauchen full-upgrade oder ein gesperrtes Paket):$skipped"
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
		# checked again right before installing (the hook scripts took their time) and before each retry
		if pk_full_check; then
			if [ -n "$gone" ]; then log "Wird entfernt (ersetzt): $(printf '%s ' $gone)"; fi
			pk_recheck=pk_full_check
			pk_apt_retry apt-get -q -y -o DPkg::Lock::Timeout=600 -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold dist-upgrade
			rc=$?
			pk_recheck=""
		fi
		if [ -n "$refuse" ]; then
			sec error
			echo "Abgebrochen: $refuse"
			rc=4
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
pk_release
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
