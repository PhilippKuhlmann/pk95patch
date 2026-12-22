# PK95 Patch – release: Debian major upgrade (e.g. bookworm → trixie).
# PK95_ACTION check: read-only – free space, dpkg state, held packages and whether every package
#   source that names PK95_FROM also exists for PK95_TO (tested with temporary lists).
# PK95_ACTION upgrade: back up the sources, bring the old release up to date, switch the sources
#   (files in PK95_DISABLE are disabled instead), refuse when apt would remove vital packages,
#   then "upgrade --without-new-pkgs" and "full-upgrade" as the Debian release notes describe.
PM=$(pk_manager)
etc=${PK95_TEST_ETC:-/etc}               # tests only
bkroot=${PK95_TEST_BACKUP:-/var/backups} # tests only
osid=$(sed -n 's/^ID=//p' "$etc/os-release" 2>/dev/null | tr -d '"')
cur=$(sed -n 's/^VERSION_CODENAME=//p' "$etc/os-release" 2>/dev/null | tr -d '"')
fail() {
	sec error
	echo "$*"
	sec end
	exit 3
}
if [ "$PM" != apt ] || { [ "$osid" != debian ] && [ "$osid" != ubuntu ]; }; then
	pk_facts
	fail "Distributions-Upgrade gibt es nur für Debian und Ubuntu."
fi
if [ "$cur" != "$PK95_FROM" ]; then
	pk_facts
	fail "Der Client läuft mit „$cur“, nicht mit „$PK95_FROM“ – erst neu prüfen."
fi
if pk_is_proxmox; then
	pk_facts
	fail "Proxmox-Server werden mit den Werkzeugen von Proxmox aktualisiert (pve8to9 bzw. pbs3to4 und Anleitung im Proxmox-Wiki)."
fi

# pk_rel_backup: copy the package sources to $bk. Without a complete copy nothing starts: the
# way back (restore) replaces the sources with it.
pk_rel_backup() {
	bk=$bkroot/pk95patch-release-$(date +%Y%m%d-%H%M%S)
	bkok=1
	mkdir -p "$bk" || bkok=
	for f in "$etc/apt/sources.list" "$etc/apt/sources.list.d"; do
		[ ! -e "$f" ] || cp -a "$f" "$bk/" || bkok=
	done
	if [ -z "$bkok" ]; then
		pk_facts
		fail "Abgebrochen: Die Paketquellen ließen sich nicht nach $bk sichern (Platz auf /var prüfen). Nichts geändert."
	fi
	log "Paketquellen gesichert: $bk"
}

# pk_rel_files: package sources that name the old release (outside comments)
pk_rel_files() {
	for f in "$etc/apt/sources.list" "$etc"/apt/sources.list.d/*.list "$etc"/apt/sources.list.d/*.sources; do
		[ -f "$f" ] || continue
		if grep -v '^[[:space:]]*#' "$f" | grep -qw "$PK95_FROM"; then echo "$f"; fi
	done
}

# pk_rel_official file: only Debian's own mirrors and the security archive
pk_rel_official() {
	! grep -v '^[[:space:]]*#' "$1" | grep -E '^(deb|URIs:)' | grep -qvE '://([a-z0-9-]+\.)*debian\.org/'
}

# pk_rel_switch file: name the new release (and add non-free-firmware for bookworm). The word
# pattern runs twice: one match takes the separator the next one needs ("bookworm bookworm-updates").
pk_rel_switch() {
	w="(^|[^[:alnum:]])$PK95_FROM([^[:alnum:]]|\$)"
	r="\\1$PK95_TO\\2"
	sed -E -e "s/$w/$r/g" -e "s/$w/$r/g" "$1" >"$1.pk95tmp" || return 1
	if [ "$PK95_TO" = bookworm ]; then
		sed -E '/debian/{/non-free-firmware/!s/ non-free( |$)/ non-free non-free-firmware\1/;}' "$1.pk95tmp" >"$1.pk95tmp2" && mv "$1.pk95tmp2" "$1.pk95tmp"
	fi
	cat "$1.pk95tmp" >"$1" # keeps owner and mode
	rm -f "$1.pk95tmp"
}

# Ubuntu: Canonical's do-release-upgrade (disables third-party sources itself)
if [ "$osid" = ubuntu ]; then
	export DEBIAN_FRONTEND=noninteractive NEEDRESTART_SUSPEND=1 UCF_FORCE_CONFFOLD=1
	case $PK95_ACTION in
	check)
		pk_facts
		sec release
		echo "from=$cur"
		echo "to=$PK95_TO"
		echo "tool=do-release-upgrade"
		df -Pm / /var /boot 2>/dev/null | awk 'NR > 1 && !seen[$6]++ { print "free:" $6 "=" $4 }'
		echo "held=$(apt-mark showhold 2>/dev/null | wc -l | tr -d ' ')"
		if [ -z "$(dpkg --audit 2>/dev/null)" ]; then echo "audit=ok"; else echo "audit=fail"; fi
		if ! have do-release-upgrade; then
			echo "offer=missing"
		elif LANG=C do-release-upgrade -c 2>&1 </dev/null | grep -qi "new release .* available"; then
			echo "offer=yes"
		else
			echo "offer=no"
		fi
		sec sources
		;;
	upgrade)
		opts="-q -y -o DPkg::Lock::Timeout=600 -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold"
		pk_rel_backup
		log "1/2 Aktuellen Stand von $PK95_FROM installieren …"
		pk_refresh >/dev/null
		# shellcheck disable=SC2086
		if ! pk_apt_retry apt-get $opts full-upgrade; then
			pk_facts
			fail "Abgebrochen vor dem Upgrade: Die Updates für $PK95_FROM ließen sich nicht installieren. Nichts umgestellt."
		fi
		log "2/2 do-release-upgrade auf $PK95_TO (nicht interaktiv) …"
		pk_run do-release-upgrade -f DistUpgradeViewNonInteractive
		rc=$?
		new=$(sed -n 's/^VERSION_CODENAME=//p' "$etc/os-release" 2>/dev/null | tr -d '"')
		pk_facts
		sec release
		echo "from=$PK95_FROM"
		echo "to=$PK95_TO"
		echo "backup=$bk"
		if [ "$new" != "$PK95_TO" ]; then
			sec error
			echo "Upgrade auf $PK95_TO nicht abgeschlossen (do-release-upgrade Exit-Code $rc, jetzt „$new“). Protokolle unter /var/log/dist-upgrade/."
			rc=1
		fi
		sec status
		echo $rc
		pk_installed
		pk_upgradable
		pk_reboot
		pk_restart
		pk_auto
		pk_pkglog
		;;
	esac
	sec end
	exit 0
fi

case $PK95_ACTION in
check)
	pk_facts
	sec release
	echo "from=$cur"
	echo "to=$PK95_TO"
	df -Pm / /var /boot 2>/dev/null | awk 'NR > 1 && !seen[$6]++ { print "free:" $6 "=" $4 }'
	echo "held=$(apt-mark showhold 2>/dev/null | wc -l | tr -d ' ')"
	if [ -z "$(dpkg --audit 2>/dev/null)" ]; then echo "audit=ok"; else echo "audit=fail"; fi
	sec sources
	tmp=$(mktemp -d)
	mkdir -p "$tmp/lists/partial" "$tmp/parts"
	: >"$tmp/empty.list"
	for f in $(pk_rel_files); do
		rm -f "$tmp/parts/"* "$tmp/one.list"
		if [ "$f" = "$etc/apt/sources.list" ]; then
			cp "$f" "$tmp/one.list"
			list="$tmp/one.list"
			pk_rel_switch "$tmp/one.list"
		else
			cp "$f" "$tmp/parts/"
			list="$tmp/empty.list"
			pk_rel_switch "$tmp/parts/$(basename "$f")"
		fi
		out=$(apt-get -q -o Debug::NoLocking=1 -o Dir::Etc::sourcelist="$list" -o Dir::Etc::sourceparts="$tmp/parts" \
			-o Dir::State::Lists="$tmp/lists" -o APT::Get::List-Cleanup=0 update 2>&1 </dev/null)
		ok=1
		detail=$(printf '%s\n' "$out" | grep -E '^(E:|Err:|W: Failed)' | head -n 1 | tr '\t' ' ' | cut -c1-200)
		if [ -n "$detail" ]; then ok=0; fi
		off=0
		pk_rel_official "$f" && off=1
		printf '%s\t%s\t%s\t%s\n' "$(basename "$f")" "$off" "$ok" "${detail:--}"
	done
	rm -rf "$tmp"
	;;
upgrade)
	export DEBIAN_FRONTEND=noninteractive APT_LISTCHANGES_FRONTEND=none NEEDRESTART_SUSPEND=1 UCF_FORCE_CONFFOLD=1
	opts="-q -y -o DPkg::Lock::Timeout=600 -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold"
	pk_rel_backup
	dpkg --get-selections >"$bk/selections" 2>/dev/null
	restore() {
		if [ -d "$bk/sources.list.d" ]; then
			rm -rf "$etc/apt/sources.list.d"
			cp -a "$bk/sources.list.d" "$etc/apt/"
		fi
		if [ -f "$bk/sources.list" ]; then cp -a "$bk/sources.list" "$etc/apt/sources.list"; fi
		apt-get -q update >/dev/null 2>&1 </dev/null
		log "Paketquellen zurückgesetzt."
	}
	log "1/4 Aktuellen Stand von $PK95_FROM installieren …"
	pk_refresh >/dev/null
	# shellcheck disable=SC2086
	if ! pk_apt_retry apt-get $opts full-upgrade; then
		pk_facts
		fail "Abgebrochen vor dem Wechsel: Die Updates für $PK95_FROM ließen sich nicht installieren. Nichts umgestellt."
	fi
	log "2/4 Paketquellen auf $PK95_TO umstellen …"
	files=$(pk_rel_files)
	for f in $files; do
		case " $PK95_DISABLE " in
		*" $(basename "$f") "*)
			mv "$f" "$f.pk95-disabled"
			log "Deaktiviert (gibt es für $PK95_TO nicht): $f"
			;;
		*)
			pk_rel_switch "$f"
			log "Umgestellt: $f"
			;;
		esac
	done
	out=$(apt-get -q update 2>&1 </dev/null)
	printf '%s\n' "$out" >&2
	if printf '%s\n' "$out" | grep -qE '^(E:|Err:)'; then
		restore
		pk_facts
		fail "Abgebrochen: Die Paketlisten für $PK95_TO ließen sich nicht laden ($(printf '%s\n' "$out" | grep -E '^(E:|Err:)' | head -n 1 | cut -c1-160)). Paketquellen zurückgesetzt, nichts installiert."
	fi
	gone=$(apt-get -s -q -o Debug::NoLocking=1 full-upgrade 2>/dev/null | awk '/^Remv / { print $2 }')
	bad=$(printf '%s\n' "$gone" | grep -xE 'openssh-server|systemd|systemd-sysv|sudo|ifupdown|network-manager|netplan\.io|systemd-networkd|qemu-guest-agent|cloud-init|linux-image-(amd64|arm64|cloud-amd64|cloud-arm64)|apt|dpkg' | tr '\n' ' ')
	if [ -n "$bad" ]; then
		restore
		pk_facts
		fail "Abgebrochen: Das Upgrade würde wichtige Pakete entfernen ($bad). Paketquellen zurückgesetzt, nichts installiert – von Hand prüfen."
	fi
	if [ -n "$gone" ]; then log "Wird entfernt (veraltet oder ersetzt): $(printf '%s ' $gone)"; fi
	log "3/4 Minimales Upgrade (apt upgrade --without-new-pkgs) …"
	# shellcheck disable=SC2086
	pk_apt_retry apt-get $opts upgrade --without-new-pkgs
	log "4/4 Vollständiges Upgrade (apt full-upgrade) …"
	# shellcheck disable=SC2086
	pk_apt_retry apt-get $opts full-upgrade
	rc=$?
	if [ $rc -ne 0 ]; then
		log "Fehler – Reparaturversuch (dpkg --configure -a, apt-get -f install) …"
		pk_run dpkg --configure -a --force-confdef --force-confold
		# shellcheck disable=SC2086
		pk_apt_retry apt-get $opts -f install
		# shellcheck disable=SC2086
		pk_apt_retry apt-get $opts full-upgrade
		rc=$?
	fi
	pk_facts
	sec release
	echo "from=$PK95_FROM"
	echo "to=$PK95_TO"
	echo "backup=$bk"
	if [ $rc -ne 0 ]; then
		sec error
		echo "Upgrade auf $PK95_TO nicht vollständig (Exit-Code $rc). Die Paketquellen stehen auf $PK95_TO, Sicherung in $bk – auf dem Client „apt full-upgrade“ von Hand fortsetzen."
	fi
	sec status
	echo $rc
	pk_installed
	pk_upgradable
	pk_reboot
	pk_restart
	pk_auto
	pk_pkglog
	;;
esac
sec end
