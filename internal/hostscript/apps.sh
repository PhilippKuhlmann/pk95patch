# PK95 Patch – app: update web applications (PK95_TARGETS "wordpress:/path", "nextcloud:/path",
# "aio"; PK95_ACTION core or all; PK95_BACKUP 1 = Nextcloud AIO backup first). WordPress and
# Nextcloud run as the owner of their files, never as root. Section @@appupd: target, ok|failed,
# detail, from, to. Afterwards the applications and containers are reported again (@@apps, @@docker).
PM=$(pk_manager)
rc=0
PK_WP=$(pk_wpcli)

pk_appres() { printf '%s\t%s\t%s\t%s\t%s\n' "$1" "$2" "$(printf '%s' "${3:--}" | tr -d '\t\n')" "${4:--}" "${5:--}"; }

# pk_wpcli_get: WP-CLI from wp-cli.org (checked against its published SHA-512) when none exists
pk_wpcli_get() {
	[ -n "$PK_WP" ] && return 0
	wcd=$(pk_wpcli_dir)
	wcu=https://raw.githubusercontent.com/wp-cli/builds/gh-pages/phar/wp-cli.phar
	have curl && have sha512sum || return 1
	log "WP-CLI laden ($wcu) …"
	mkdir -p "$wcd" && chmod 755 "$wcd" || return 1
	if ! curl -fsSL --max-time 180 -o "$wcd/wp-cli.phar.new" "$wcu"; then
		rm -f "$wcd/wp-cli.phar.new"
		return 1
	fi
	wcs=$(curl -fsSL --max-time 60 "$wcu.sha512" | cut -d ' ' -f 1)
	wch=$(sha512sum "$wcd/wp-cli.phar.new" | cut -d ' ' -f 1)
	if [ -z "$wcs" ] || [ "$wcs" != "$wch" ]; then
		log "WP-CLI: Prüfsumme stimmt nicht – verworfen."
		rm -f "$wcd/wp-cli.phar.new"
		return 1
	fi
	chmod 644 "$wcd/wp-cli.phar.new" && mv "$wcd/wp-cli.phar.new" "$wcd/wp-cli.phar" || return 1
	PK_WP="$wcd/wp-cli.phar"
}

pk_upd_wp() {
	uwp=$1
	uwt="wordpress:$uwp"
	if [ ! -f "$uwp/wp-includes/version.php" ]; then
		pk_appres "$uwt" failed "Keine WordPress-Installation gefunden"
		return 1
	fi
	uwo=$(pk_owner "$uwp/wp-includes")
	uwf=$(pk_wpver "$uwp")
	if [ -z "$uwo" ] || [ "$uwo" = root ]; then
		pk_appres "$uwt" failed "Die Dateien gehören root – Updates laufen nur als Eigentümer der Dateien" "$uwf"
		return 1
	fi
	if ! pk_wp_safe "$uwo" "$uwp"; then
		pk_appres "$uwt" failed "Auch andere Benutzer können das Verzeichnis oder wichtige Dateien ändern" "$uwf"
		return 1
	fi
	if ! have php; then
		pk_appres "$uwt" failed "PHP für die Kommandozeile (php) fehlt" "$uwf"
		return 1
	fi
	if ! pk_wpcli_get; then
		pk_appres "$uwt" failed "WP-CLI fehlt und ließ sich nicht laden" "$uwf"
		return 1
	fi
	# the database first (root-only directory, the last three per site)
	uwb=${PK95_TEST_BACKUP:-/var/backups/pk95patch}
	mkdir -p "$uwb/wordpress" && chmod 700 "$uwb" "$uwb/wordpress"
	uwk=$(printf '%s' "$uwp" | tr '/' '_')
	uwbf="$uwb/wordpress/wp$uwk-$(date +%Y%m%d-%H%M%S).sql"
	# the owner's code (wp-config.php, plugins) runs in every call: all of them together get
	# 40 minutes, so one site cannot hold the client's job slot (and its package window)
	PK_END=$(($(date +%s) + ${PK95_TEST_APP_BUDGET:-2400}))
	log "$uwt: Datenbank sichern …"
	# at most half of the free space: what comes here is the output of the site's code
	uwmax=${PK95_TEST_BACKUP_MAX:-$(df -Pk "$uwb" | awk 'NR == 2 { printf "%.0f", $4 * 512 }')}
	if ! pk_cap "${uwmax:-0}" pk_wp "$uwo" "$uwp" db export - --skip-plugins --skip-themes >"$uwbf" 2>/dev/null </dev/null || [ ! -s "$uwbf" ]; then
		PK_END=
		rm -f "$uwbf"
		pk_appres "$uwt" failed "Sicherung der Datenbank schlug fehl – nichts geändert" "$uwf"
		return 1
	fi
	if [ "$(wc -c <"$uwbf")" -ge "$uwmax" ]; then
		PK_END=
		rm -f "$uwbf"
		pk_appres "$uwt" failed "Die Sicherung der Datenbank braucht mehr als die Hälfte des freien Platzes ($uwb) – nichts geändert" "$uwf"
		return 1
	fi
	chmod 600 "$uwbf"
	if have gzip; then gzip -f "$uwbf" && uwbf="$uwbf.gz"; fi
	# with the date in the pattern: "shop-*" would also match the backups of "shop-test"
	uwd='[0-9][0-9][0-9][0-9]'
	# shellcheck disable=SC2086
	ls -1t "$uwb/wordpress/wp$uwk-"$uwd$uwd-$uwd[0-9][0-9].sql* 2>/dev/null | tail -n +4 | while read -r uwold; do rm -f "$uwold"; done
	log "$uwt: WordPress aktualisieren …"
	if ! pk_site pk_wp "$uwo" "$uwp" core update; then
		PK_END=
		pk_appres "$uwt" failed "wp core update schlug fehl (Sicherung: $uwbf)" "$uwf" "$(pk_wpver "$uwp")"
		return 1
	fi
	pk_site pk_wp "$uwo" "$uwp" core update-db
	uwbad=
	if [ "$PK95_ACTION" = all ]; then
		log "$uwt: Plugins und Themes aktualisieren …"
		pk_site pk_wp "$uwo" "$uwp" plugin update --all || uwbad="Plugins"
		pk_site pk_wp "$uwo" "$uwp" theme update --all || uwbad="${uwbad:+$uwbad, }Themes"
		pk_site pk_wp "$uwo" "$uwp" language core update
		pk_site pk_wp "$uwo" "$uwp" language plugin update --all
		pk_site pk_wp "$uwo" "$uwp" language theme update --all
	fi
	uwto=$(pk_wpver "$uwp")
	# does the site still load (with its plugins)?
	uwok=1
	PK_TO=120 pk_wp "$uwo" "$uwp" option get home >/dev/null 2>&1 </dev/null || uwok=
	uwlate=
	[ "$(date +%s)" -lt "$PK_END" ] || uwlate=1
	PK_END=
	if [ -n "$uwlate" ]; then
		pk_appres "$uwt" failed "Abgebrochen: die Website brauchte länger als 40 Minuten – Sicherung: $uwbf" "$uwf" "$uwto"
		return 1
	fi
	if [ -z "$uwok" ]; then
		pk_appres "$uwt" failed "WordPress lädt nach dem Update nicht – Sicherung: $uwbf" "$uwf" "$uwto"
		return 1
	fi
	if [ -n "$uwbad" ]; then
		pk_appres "$uwt" failed "$uwbad: nicht alle aktualisiert (siehe Protokoll)" "$uwf" "$uwto"
		return 1
	fi
	pk_appres "$uwt" ok "$([ "$PK95_ACTION" = all ] && echo "mit Plugins und Themes" || echo "WordPress-Kern")" "$uwf" "$uwto"
}

pk_upd_nc() {
	unp=$1
	unt="nextcloud:$unp"
	if [ ! -f "$unp/occ" ] || [ ! -f "$unp/config/config.php" ]; then
		pk_appres "$unt" failed "Keine Nextcloud-Installation gefunden"
		return 1
	fi
	uno=$(pk_owner "$unp/config/config.php")
	unf=$(pk_ncver "$unp")
	if [ -z "$uno" ] || [ "$uno" = root ]; then
		pk_appres "$unt" failed "config.php gehört root – Updates laufen nur als Eigentümer der Dateien" "$unf"
		return 1
	fi
	if ! pk_nc_safe "$uno" "$unp"; then
		pk_appres "$unt" failed "Auch andere Benutzer können das Verzeichnis oder wichtige Dateien ändern" "$unf"
		return 1
	fi
	if ! have php; then
		pk_appres "$unt" failed "PHP für die Kommandozeile (php) fehlt" "$unf"
		return 1
	fi
	if pk_head "$unp/config/config.php" | grep -q "'maintenance' *=> *true"; then
		pk_appres "$unt" failed "Nextcloud steht im Wartungsmodus – bitte erst prüfen" "$unf"
		return 1
	fi
	# the owner's code runs in every call: all of them together get 90 minutes (the updater
	# copies and backs up the whole installation)
	PK_END=$(($(date +%s) + ${PK95_TEST_APP_BUDGET:-5400}))
	unx=$(cd "$unp" && pk_ask 120 pk_as "$uno" php "$unp/occ" update:check)
	unnew=$(printf '%s\n' "$unx" | sed -n 's/^Nextcloud \([0-9][0-9.]*\) is available.*/\1/p' | head -n 1)
	if [ -n "$unnew" ]; then
		if [ ! -f "$unp/updater/updater.phar" ]; then
			PK_END=
			pk_appres "$unt" failed "updater/updater.phar fehlt" "$unf"
			return 1
		fi
		log "$unt: Nextcloud $unf → $unnew (Updater mit eigener Sicherung) …"
		if ! (cd "$unp" && pk_site pk_as "$uno" php "$unp/updater/updater.phar" --no-interaction); then
			PK_END=
			pk_appres "$unt" failed "Der Nextcloud-Updater schlug fehl (siehe Protokoll)" "$unf" "$(pk_ncver "$unp")"
			return 1
		fi
	else
		log "$unt: Nextcloud $unf ist aktuell."
	fi
	unbad=
	if [ "$PK95_ACTION" = all ]; then
		log "$unt: Apps aktualisieren …"
		(cd "$unp" && pk_site pk_as "$uno" php "$unp/occ" app:update --all) || unbad=1
	fi
	unst=$(cd "$unp" && pk_ask 120 pk_as "$uno" php "$unp/occ" status --output=json)
	unto=$(pk_ncver "$unp")
	unlate=
	[ "$(date +%s)" -lt "$PK_END" ] || unlate=1
	PK_END=
	if [ -n "$unlate" ]; then
		pk_appres "$unt" failed "Abgebrochen: Nextcloud brauchte länger als 90 Minuten (siehe Protokoll)" "$unf" "$unto"
		return 1
	fi
	case $unst in
	*'"maintenance":false'*'"needsDbUpgrade":false'*) ;;
	*)
		pk_appres "$unt" failed "Nextcloud ist danach nicht betriebsbereit (Wartungsmodus oder Datenbank-Upgrade offen)" "$unf" "$unto"
		return 1
		;;
	esac
	if [ -n "$unbad" ]; then
		pk_appres "$unt" failed "Apps: nicht alle aktualisiert (siehe Protokoll)" "$unf" "$unto"
		return 1
	fi
	pk_appres "$unt" ok "$([ "$PK95_ACTION" = all ] && echo "mit Apps" || echo "Nextcloud-Server")" "$unf" "$unto"
}

# pk_aio_state CONTAINER: status (and health) of a container
pk_aio_state() { docker inspect --format '{{.State.Status}}{{with .State.Health}}/{{.Status}}{{end}}' "$1" 2>/dev/null; }

pk_upd_aio() {
	uam=nextcloud-aio-mastercontainer
	if ! have docker || ! docker inspect "$uam" >/dev/null 2>&1; then
		pk_appres aio failed "Nextcloud AIO (nextcloud-aio-mastercontainer) nicht gefunden"
		return 1
	fi
	uaf=$(pk_aiover)
	uab=0
	[ "${PK95_BACKUP:-}" = 1 ] && uab=1
	# daily-backup.sh with AUTOMATIC_UPDATES updates all containers including the mastercontainer;
	# when the mastercontainer updated itself the script ends with it: wait, then run it again.
	# It returns no error codes – the result is checked below.
	uai=0
	while [ $uai -lt 3 ]; do
		uami=$(docker inspect --format '{{.Image}}' "$uam" 2>/dev/null)
		log "Nextcloud AIO: Aktualisierung über den Mastercontainer$([ $uab = 1 ] && echo " (vorher Sicherung)") …"
		pk_site docker exec --env AUTOMATIC_UPDATES=1 --env DAILY_BACKUP=$uab "$uam" /daily-backup.sh
		uab=0
		uaw=0
		while [ $uaw -lt 60 ]; do
			case $(pk_aio_state "$uam") in running | running/healthy) break ;; esac
			sleep "${PK95_TEST_WAIT:-10}"
			uaw=$((uaw + 1))
		done
		[ "$(docker inspect --format '{{.Image}}' "$uam" 2>/dev/null)" = "$uami" ] && break
		log "Nextcloud AIO: Mastercontainer wurde erneuert – zweiter Durchgang …"
		uai=$((uai + 1))
	done
	uas=
	uaw=0
	while [ $uaw -lt 60 ]; do
		uas=$(pk_aio_state nextcloud-aio-nextcloud)
		case $uas in running | running/healthy) break ;; esac
		sleep "${PK95_TEST_WAIT:-10}"
		uaw=$((uaw + 1))
	done
	uato=$(pk_aiover)
	case $uas in
	running | running/healthy) pk_appres aio ok "Container erneuert" "$uaf" "$uato" ;;
	*)
		pk_appres aio failed "Der Nextcloud-Container läuft danach nicht (${uas:-fehlt}) – AIO-Oberfläche prüfen" "$uaf" "$uato"
		return 1
		;;
	esac
}

sec appupd
for t in $PK95_TARGETS; do
	case $t in
	wordpress:*) pk_upd_wp "${t#wordpress:}" || rc=1 ;;
	nextcloud:*) pk_upd_nc "${t#nextcloud:}" || rc=1 ;;
	aio) pk_upd_aio || rc=1 ;;
	esac
done
pk_apps
pk_docker
sec end
exit $rc
