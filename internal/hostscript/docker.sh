# PK95 Patch – docker: update Docker Compose services (PK95_TARGETS "project/service …",
# validated names): pull the image, recreate the service, check that it runs. Where the project
# lives (working directory, compose files) the script reads from the containers' labels itself.
PM=$(pk_manager)
if ! have docker; then
	sec error
	echo "Docker ist auf dem Client nicht installiert."
	sec end
	exit 3
fi
if docker compose version >/dev/null 2>&1; then
	dc() { docker compose "$@"; }
elif have docker-compose; then
	dc() { docker-compose "$@"; }
else
	sec error
	echo "Docker Compose fehlt (docker compose bzw. docker-compose)."
	sec end
	exit 3
fi
# pk_label KIND ID LABEL: a Compose label of a container ("inspect") or its image ("image inspect")
pk_label() {
	# shellcheck disable=SC2086
	docker $1 --format "{{with .Config.Labels}}{{with index . \"com.docker.compose.project.$3\"}}{{.}}{{end}}{{end}}" "$2" 2>/dev/null
}

# pk_compose_made CONTAINER: do the project directory and files come from Compose? An image can
# bring these labels itself and would choose which compose file root runs – labels with the
# image's own value do not count.
pk_compose_made() {
	pci=$(docker inspect --format '{{.Image}}' "$1" 2>/dev/null)
	[ -n "$pci" ] || return 1
	for pcl in working_dir config_files; do
		pcv=$(pk_label "image inspect" "$pci" "$pcl") || return 1
		[ -z "$pcv" ] || [ "$pcv" != "$(pk_label inspect "$1" "$pcl")" ] || return 1
	done
	return 0
}

# pk_dc_owner UID: may this user decide what root runs with docker compose? root, and members of
# the docker group (they control the daemon, i.e. root, anyway).
pk_dc_owner() {
	[ "$1" = 0 ] || [ "$1" = "${PK95_TEST_DC_UID:-0}" ] && return 0 # PK95_TEST_DC_UID: tests only
	pdn=$(id -nu "$1" 2>/dev/null) || return 1
	id -nG "$pdn" 2>/dev/null | tr ' ' '\n' | grep -qx docker
}
# pk_dc_trusted PATH: PATH and every directory above it belong to such a user and nobody else
# can write there (group write only for root's or the docker group, world write only on sticky
# directories above, no ACLs for others). Otherwise a local user could change the compose file root
# runs. A project directory writable for everyone does not pass, sticky or not: anybody could add
# an .env after the check.
pk_dc_trusted() {
	pdg=$(getent group docker 2>/dev/null | cut -d: -f3)
	pdt=$1
	pdp=$1
	while :; do
		# shellcheck disable=SC2046
		set -- $(ls -ldn "$pdp" 2>/dev/null | awk 'NR == 1 { print $1, $3, $4 }')
		[ $# -eq 3 ] || return 1
		pk_dc_owner "$2" || return 1
		case $1 in
		d????????[tT]*) [ "$pdp" != "$pdt" ] || return 1 ;;
		????????w*) return 1 ;;
		?????w*)
			[ "$3" = 0 ] || [ "$3" = "${pdg:-x}" ] || return 1
			! pk_acl_open "$pdp" -maxdepth 0 || return 1
			;;
		esac
		[ "$pdp" = / ] && return 0
		pdp=$(dirname "$pdp")
	done
}

rc=0
sec dockerupd
for t in $PK95_TARGETS; do
	pr=${t%%/*}
	sv=${t#*/}
	cid=
	why="Container nicht gefunden"
	for c in $(docker ps -a --filter "label=com.docker.compose.project=$pr" --filter "label=com.docker.compose.service=$sv" --format '{{.ID}}' 2>/dev/null); do
		if pk_compose_made "$c"; then
			cid=$c
			break
		fi
		why="Projektangaben stammen aus dem Image, nicht von Compose – nicht aktualisiert"
	done
	if [ -z "$cid" ]; then
		printf '%s\tfailed\t%s\n' "$t" "$why"
		rc=1
		continue
	fi
	wd=$(pk_label inspect "$cid" working_dir)
	cf=$(pk_label inspect "$cid" config_files)
	if [ -z "$wd" ] || [ ! -d "$wd" ]; then
		printf '%s\tfailed\tProjektverzeichnis unbekannt\n' "$t"
		rc=1
		continue
	fi
	wd=$(cd "$wd" && pwd -P)
	if ! pk_dc_trusted "$wd" || { [ -e "$wd/.env" ] && ! pk_dc_trusted "$wd/.env"; }; then
		printf '%s\tfailed\tProjektverzeichnis gehört nicht root bzw. der Docker-Gruppe oder ist für andere beschreibbar – nicht aktualisiert\n' "$t"
		rc=1
		continue
	fi
	set -- -p "$pr" --project-directory "$wd"
	nf=0
	bad=
	files=$(printf '%s\n' "$cf" | tr ',' '\n')
	oldifs=$IFS
	IFS='
'
	for f in $files; do
		IFS=$oldifs
		[ -f "$f" ] || continue
		f=$(cd "$(dirname "$f")" && pwd -P)/$(basename "$f") # the checked path, no links on the way
		if [ ! -h "$f" ] && pk_dc_trusted "$f"; then
			set -- "$@" -f "$f"
			nf=$((nf + 1))
		else
			bad=$f
		fi
	done
	IFS=$oldifs
	if [ -n "$bad" ]; then
		printf '%s\tfailed\tCompose-Datei %s gehört nicht root bzw. der Docker-Gruppe oder ist für andere beschreibbar – nicht aktualisiert\n' "$t" "$bad"
		rc=1
		continue
	fi
	if [ $nf = 0 ]; then
		printf '%s\tfailed\tKeine Compose-Datei gefunden – nicht aktualisiert\n' "$t"
		rc=1
		continue
	fi
	log "$t: neues Image laden ($wd) …"
	if ! pk_run dc "$@" pull "$sv"; then
		printf '%s\tfailed\tImage ließ sich nicht laden\n' "$t"
		rc=1
		continue
	fi
	log "$t: Container neu erstellen …"
	if ! pk_run dc "$@" up -d --no-deps "$sv"; then
		printf '%s\tfailed\tdocker compose up schlug fehl\n' "$t"
		rc=1
		continue
	fi
	# running (and healthy, when the image has a health check) within a minute?
	st=""
	i=0
	while [ $i -lt 12 ]; do
		ncid=$(docker ps -a --filter "label=com.docker.compose.project=$pr" --filter "label=com.docker.compose.service=$sv" --format '{{.ID}}' 2>/dev/null | head -n 1)
		st=$(docker inspect --format '{{.State.Status}}{{with .State.Health}}/{{.Status}}{{end}}' "$ncid" 2>/dev/null)
		case $st in
		running | running/healthy) break ;;
		esac
		sleep 5
		i=$((i + 1))
	done
	case $st in
	running | running/healthy | running/starting) printf '%s\tok\t%s\n' "$t" "$st" ;;
	*)
		printf '%s\tfailed\tläuft danach nicht (%s)\n' "$t" "${st:-unbekannt}"
		rc=1
		;;
	esac
done
pk_docker
sec end
exit $rc
