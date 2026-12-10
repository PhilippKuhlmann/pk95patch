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
	set -- -p "$pr" --project-directory "$wd"
	oldifs=$IFS
	IFS=,
	for f in $cf; do
		if [ -f "$f" ]; then set -- "$@" -f "$f"; fi
	done
	IFS=$oldifs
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
