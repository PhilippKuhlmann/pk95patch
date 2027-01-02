# PK95 Patch – shared functions of the host scripts (POSIX sh, runs as root).
# stdout carries sections "@@name" that the server parses; the human-readable log goes to stderr.
export LC_ALL=C LANG=C DEBIAN_FRONTEND=noninteractive NEEDRESTART_MODE=l APT_LISTCHANGES_FRONTEND=none UCF_FORCE_CONFFOLD=1
# PK95_TEST_PATH: stub package managers for the tests (never set by the agent or over SSH)
PATH=${PK95_TEST_PATH:+$PK95_TEST_PATH:}/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
export PATH
# A dropped SSH connection must not kill a running package manager: no SIGHUP/SIGPIPE (the
# package managers inherit this and write their output to a file anyway, see pk_run).
trap '' HUP PIPE
# EXIT: remove the last log; release the holds of this run (pk_hold)
trap 'rm -f "${pk_lastlog:-}" "${pk_hookrun:-}"; pk_release' EXIT
# TERM (the agent's time limit, a shutdown): a running package manager may finish its transaction –
# cut off it leaves half-configured packages; the script ends right after it (pk_run). Whatever
# else runs is given up at once. Both ways the EXIT trap releases the holds.
pk_busy="" pk_term="" pk_tmphold=""
trap 'pk_term=1; if [ -n "$pk_busy" ]; then log "Zeitlimit erreicht – der Paketmanager bringt die laufende Installation noch zu Ende."; else exit 143; fi' TERM

sec() { printf '\n@@%s\n' "$1"; }
log() { printf '%s\n' "$*" >&2; }
have() { command -v "$1" >/dev/null 2>&1; }

pk_manager() {
	if have apt-get && have dpkg-query; then echo apt
	elif have dnf; then echo dnf
	elif have yum; then echo yum
	else echo none
	fi
}

# pk_statedir: what the next script must know, for root only (the server's own data directory
# /var/lib/pk95patch belongs to its service user). PK95_TEST_STATE: tests only.
pk_statedir=/var/lib/pk95patch-host
if [ -n "${PK95_TEST_PATH:-}" ]; then pk_statedir=${PK95_TEST_STATE:-/nonexistent/pk95patch}; fi
pk_bootid() { echo "${PK95_TEST_BOOTID:-$(cat /proc/sys/kernel/random/boot_id 2>/dev/null)}"; }
# pk_state_ok: the directory exists and nobody but root (tests: the test user) can write there
pk_state_ok() {
	[ -d "$pk_statedir" ] || mkdir -m 700 "$pk_statedir" 2>/dev/null || return 1
	[ -n "$(find "$pk_statedir" -maxdepth 0 -type d -user "$(id -u)" ! -perm -020 ! -perm -002 2>/dev/null)" ]
}
# pk_state_put FILE LINE…
pk_state_put() {
	pk_state_ok || return 1
	psf="$pk_statedir/$1"
	shift
	printf '%s\n' "$@" >"$psf.new" 2>/dev/null && mv -f "$psf.new" "$psf"
}

# pk_hold pkg…: apt holds for this run. The names are written down first: when the script gets
# killed, the next one releases them (pk_release_stale) – otherwise the packages would look like
# locked by the admin and never get an update again.
pk_hold() {
	[ $# -gt 0 ] || return 0
	pk_tmphold="$*"
	pk_state_put tmphold "$$ $(pk_bootid)" "$@"
	apt-mark hold "$@" >/dev/null 2>&1
	log "Für diesen Lauf gesperrt: $pk_tmphold"
}
pk_release() {
	[ -n "$pk_tmphold" ] || return 0
	# shellcheck disable=SC2086
	apt-mark unhold $pk_tmphold >/dev/null 2>&1 && rm -f "$pk_statedir/tmphold"
	pk_tmphold=""
}
pk_release_stale() {
	[ -f "$pk_statedir/tmphold" ] && pk_state_ok || return 0
	read -r psp psb <"$pk_statedir/tmphold"
	# still running (over SSH a script goes on after the server's time limit): its holds stay
	if [ "$psb" = "$(pk_bootid)" ] && kill -0 "$psp" 2>/dev/null; then return 0; fi
	psn=$(sed 1d "$pk_statedir/tmphold" | grep -xE '[A-Za-z0-9][A-Za-z0-9.+:_-]*' | tr '\n' ' ')
	# shellcheck disable=SC2086
	if [ -z "$psn" ] || apt-mark unhold $psn >/dev/null 2>&1; then rm -f "$pk_statedir/tmphold"; fi
	[ -z "$psn" ] || log "Sperren eines abgebrochenen Laufs aufgehoben: $psn"
}

# pk_run CMD… runs a package manager with its output in a log file (copied to stderr after),
# without a terminal and without stdin. Returns its exit code.
pk_run() {
	rm -f "${pk_lastlog:-}"
	plog=$(mktemp)
	case $1 in apt-get | dnf | yum | dpkg | do-release-upgrade) pk_busy=1 ;; esac # see the TERM trap
	"$@" >"$plog" 2>&1 </dev/null &
	ppid_=$!
	# pass the log on while it grows (shown live); if stderr is gone, the command runs on
	poff=0
	while kill -0 "$ppid_" 2>/dev/null; do
		sleep 1
		pn=$(wc -c <"$plog" | tr -d ' ')
		if [ "$pn" -gt "$poff" ]; then
			tail -c +$((poff + 1)) "$plog" | head -c $((pn - poff)) >&2
			poff=$pn
		fi
	done
	wait "$ppid_"
	prc=$?
	tail -c +$((poff + 1)) "$plog" >&2
	pk_lastlog=$plog # kept until the next call: pk_fetch_failed reads it
	pk_busy=""
	[ -z "$pk_term" ] || exit 143
	return $prc
}

# pk_fetch_failed: did the last pk_run fail while downloading (a mirror being synced, a hash
# mismatch, the network)? apt downloads everything before it installs: nothing changed yet.
pk_fetch_failed() {
	[ -f "${pk_lastlog:-}" ] && grep -qE 'Hash Sum mismatch|File has unexpected size|Mirror sync in progress|Failed to fetch|Unable to fetch some archives|Temporary failure resolving|Could not connect to|Connection timed out' "$pk_lastlog"
}

# pk_apt_retry cmd…: pk_run; after a download error refresh the lists and try again – twice,
# two minutes apart (PK95_TEST_RETRY_WAIT: tests only). pk_recheck (a command, "" = none) must
# agree before each new try: with the new lists apt may plan something else (exit code 4).
pk_recheck=""
pk_apt_retry() {
	pk_run "$@"
	prc=$?
	ptry=0
	while [ $prc -ne 0 ] && [ $ptry -lt 2 ] && pk_fetch_failed; do
		ptry=$((ptry + 1))
		log "Download fehlgeschlagen (Paketspiegel wird gerade aktualisiert?) – neuer Versuch $ptry/2 in ${PK95_TEST_RETRY_WAIT:-120} Sekunden."
		sleep "${PK95_TEST_RETRY_WAIT:-120}"
		apt-get -q -o DPkg::Lock::Timeout=600 update </dev/null >&2 2>&1
		if [ -n "$pk_recheck" ] && ! $pk_recheck; then return 4; fi
		pk_run "$@"
		prc=$?
	done
	return $prc
}

# pk_container: the kind of container this host is (lxc, docker, podman …) or "none".
pk_container() {
	pct=$(systemd-detect-virt -c 2>/dev/null)
	if [ -z "$pct" ] || [ "$pct" = none ]; then
		pct=none
		if grep -qa 'container=lxc' /proc/1/environ 2>/dev/null; then pct=lxc; fi
	fi
	echo "$pct"
}

# pk_newest_kernel RUNNING: the newest installed kernel of the same flavour as the running one
# (for the reboot check when the distribution has no marker). Flavour: what follows the version,
# "amd64", "cloud-amd64", "rpi-2712", "pve", on Red Hat "+rt" – a cloud or realtime kernel next to
# the normal one never starts, and would ask for a restart for ever.
# find, not a glob: the upgrade script runs with "set -f". PK95_TEST_BOOT: tests only.
pk_newest_kernel() {
	find "${PK95_TEST_BOOT:-/boot}" -maxdepth 1 -name 'vmlinuz-*' 2>/dev/null | sed 's|.*/vmlinuz-||' | grep -v -e rescue -e '\.old$' |
		awk -v run="$1" 'function flavour(v, f) {
				f = v
				sub(/^[0-9][^-]*(-[0-9][^-]*)*/, "", f)
				if (f == "" && match(v, /\+[a-z0-9_]+$/)) f = substr(v, RSTART)
				return f
			}
			flavour($0) == flavour(run)' | sort -V | tail -n 1
}

# pk_kernel_tried NEWEST: did a restart by PK95 Patch already happen for this kernel, and the host
# came up with the same old one (pinned version, other boot order)? Another restart changes nothing.
pk_kernel_tried() {
	[ -f "$pk_statedir/kernel" ] && pk_state_ok || return 1
	read -r pkb pko pkn <"$pk_statedir/kernel"
	[ "$pkb" != "$(pk_bootid)" ] && [ "$pko" = "$(uname -r)" ] && [ "$pkn" = "$1" ]
}

# pk_pkg_locked: is dpkg or rpm working right now (write lock in /proc/locks, compared by inode)?
# PK95_TEST_LOCKS (tests only): a directory with proc/locks and the lock files.
pk_pkg_locked() {
	plk=${PK95_TEST_LOCKS:-${PK95_TEST_PATH:+/nonexistent}}
	[ -r "$plk/proc/locks" ] || return 1
	for plf in /var/lib/dpkg/lock-frontend /var/lib/dpkg/lock /var/lib/rpm/.rpm.lock /usr/lib/sysimage/rpm/.rpm.lock; do
		[ -e "$plk$plf" ] || continue
		pli=$(ls -di "$plk$plf" | awk '{ print $1 }')
		# "1: POSIX ADVISORY WRITE pid maj:min:inode …"; waiting ones have "->" in front
		if awk -v i="$pli" '$4 == "WRITE" { n = split($6, a, ":"); if (a[n] == i) f = 1 } END { exit !f }' "$plk/proc/locks"; then return 0; fi
	done
	return 1
}

# pk_is_proxmox: Proxmox VE or Proxmox Backup Server is installed.
pk_is_proxmox() {
	[ "$PM" = apt ] || return 1
	dpkg-query -W -f='${db:Status-Abbrev}\n' pve-manager proxmox-backup-server 2>/dev/null | grep -q '^ii'
}

# pk_pq CMD…: a Proxmox query, at most 60 seconds
pk_pq() { if have timeout; then timeout 60 "$@" 2>/dev/null; else "$@" 2>/dev/null; fi; }

# pk_pve reports Proxmox facts as key=value: product, version, cluster, quorate, running guests.
# unknown=yes: Proxmox did not answer (e.g. the cluster file system is down) – then the counts of
# guests and tasks say nothing, and nobody may restart the host because of a "0".
pk_pve() {
	sec pve
	pk_is_proxmox || return 0
	pvedir=${PK95_TEST_PVE:-/etc/pve} # PK95_TEST_PVE: tests only
	tasks=0 unknown=""
	if dpkg-query -W -f='${db:Status-Abbrev}\n' pve-manager 2>/dev/null | grep -q '^ii'; then
		echo "product=pve"
		echo "version=$(pveversion 2>/dev/null | sed -n 's|^pve-manager/\([^/ ]*\).*|\1|p')"
		echo "node=$(hostname -s 2>/dev/null || hostname)"
		if [ -f "$pvedir/corosync.conf" ]; then
			echo "cluster=$(sed -n 's/^[[:space:]]*cluster_name:[[:space:]]*//p' "$pvedir/corosync.conf" | head -n 1)"
			pvst=$(pvecm status 2>/dev/null)
			echo "quorate=$(printf '%s\n' "$pvst" | awk '/^Quorate:/ { print tolower($2) }')"
			if printf '%s\n' "$pvst" | grep -qi qdevice; then echo "qdevice=yes"; fi
		fi
		# an empty /etc/pve: the cluster file system is not mounted
		[ -n "$(ls -A "$pvedir" 2>/dev/null)" ] || unknown=yes
		pvo=$(pk_pq qm list) || unknown=yes
		echo "vms=$(printf '%s\n' "$pvo" | awk 'NR > 1 && $3 == "running"' | wc -l | tr -d ' ')"
		pvo=$(pk_pq pct list) || unknown=yes
		echo "cts=$(printf '%s\n' "$pvo" | awk 'NR > 1 && $2 == "running"' | wc -l | tr -d ' ')"
		echo "ha=$(ha-manager status 2>/dev/null | grep -c '^service ')"
		echo "replication=$(pvesr list 2>/dev/null | awk 'NR > 1' | wc -l | tr -d ' ')"
		if [ -f "$pvedir/ceph.conf" ]; then
			echo "ceph=yes"
			echo "ceph_health=$(pk_ceph_health)"
		fi
		# running tasks of this node (backups, migrations, replication …); open consoles do not count
		pvo=$(pk_pq pvenode task list --source active --output-format json) || unknown=yes
		n=$(printf '%s\n' "$pvo" | grep -o '"type" *: *"[^"]*"' |
			grep -cvE 'vncproxy|vncshell|spiceproxy|spiceshell|termproxy')
		tasks=$((tasks + ${n:-0}))
	else
		echo "product=pbs"
		echo "version=$(dpkg-query -W -f='${Version}' proxmox-backup-server 2>/dev/null)"
	fi
	if dpkg-query -W -f='${db:Status-Abbrev}\n' proxmox-backup-server 2>/dev/null | grep -q '^ii'; then
		echo "pbs=yes"
		# running backups, restores, verify, sync, prune and garbage collection
		pvo=$(pk_pq proxmox-backup-manager task list --output-format json) || unknown=yes
		n=$(printf '%s\n' "$pvo" | grep -o '"worker_type" *: *"[^"]*"' | grep -cv termproxy)
		tasks=$((tasks + ${n:-0}))
	fi
	echo "tasks=$tasks"
	if [ -n "$unknown" ]; then echo "unknown=yes"; fi
	if [ "$(pk_pve_product)" = pve ]; then
		pk_pvenodes
		pk_guests
	fi
}

pk_pve_product() {
	if dpkg-query -W -f='${db:Status-Abbrev}\n' pve-manager 2>/dev/null | grep -q '^ii'; then echo pve; fi
}

# pk_ceph_health: ok, noout (only the noout flag is set), warn, err or unknown
pk_ceph_health() {
	if have timeout; then j=$(timeout 20 ceph health --format json 2>/dev/null); else j=$(ceph health --format json 2>/dev/null); fi
	case $j in
	*'"status":"HEALTH_OK"'*) echo ok ;;
	*'"status":"HEALTH_WARN"'*)
		# the checks are the keys of "checks": only OSDMAP_FLAGS means "noout set, all else fine"
		other=$(printf '%s' "$j" | grep -o '"[A-Z_][A-Z_]*":{"severity"' | grep -cv '"OSDMAP_FLAGS"')
		if [ "$other" = 0 ]; then echo noout; else echo warn; fi
		;;
	*'"status":"HEALTH_ERR"'*) echo err ;;
	*) echo unknown ;;
	esac
}

# pk_pvenodes: the nodes of the cluster, "name<TAB>online(0|1)"
pk_pvenodes() {
	sec pvenodes
	pvesh get /cluster/status --output-format json 2>/dev/null | sed 's/},{/}\
{/g' | awk '/"type":"node"/ {
		n = ""
		if (match($0, /"name":"[^"]*"/)) n = substr($0, RSTART + 8, RLENGTH - 9)
		o = ($0 ~ /"online":1/) ? 1 : 0
		if (n != "") print n "\t" o
	}'
}

# pk_guests: the guests of this node, "type<TAB>vmid<TAB>status<TAB>name<TAB>ha(0|1)"
pk_guests() {
	sec guests
	has=" $(ha-manager status 2>/dev/null | awk '$1 == "service" { split($2, a, ":"); printf "%s ", a[2] }')"
	{
		qm list 2>/dev/null | awk 'NR > 1 { st = "unknown"; for (i = 3; i <= NF; i++) if ($i ~ /^(running|stopped|paused|suspended)$/) { st = $i; break }; print "qemu " $1 " " st " " $2 }'
		pct list 2>/dev/null | awk 'NR > 1 { print "lxc " $1 " " $2 " " $NF }'
	} | while read -r t id st name; do
		case $has in *" $id "*) ha=1 ;; *) ha=0 ;; esac
		printf '%s\t%s\t%s\t%s\t%s\n' "$t" "$id" "$st" "${name:--}" "$ha"
	done
}

# pk_wait_task node upid: wait until a Proxmox task ended (at most 3 hours); prints its exit status
pk_wait_task() {
	i=0
	while [ $i -lt 2160 ]; do
		j=$(pvesh get "/nodes/$1/tasks/$2/status" --output-format json 2>/dev/null)
		case $j in
		*'"status":"stopped"'*)
			printf '%s' "$j" | sed -n 's/.*"exitstatus":"\([^"]*\)".*/\1/p'
			return 0
			;;
		esac
		sleep 5
		i=$((i + 1))
	done
	echo "Zeitüberschreitung"
}

# pk_migrate type vmid from to: migrate one guest (running VMs live, running containers with a
# restart; HA-managed guests through the HA manager): "type<TAB>vmid<TAB>to<TAB>ok|failed<TAB>detail"
pk_migrate() {
	mt=$1 mid=$2 mfrom=$3 mto=$4
	hat=vm
	[ "$mt" = lxc ] && hat=ct
	log "Migriere $mt $mid von $mfrom nach $mto …"
	if ha-manager status 2>/dev/null | grep -q "^service $hat:$mid "; then
		if ! out=$(ha-manager migrate "$hat:$mid" "$mto" 2>&1); then
			printf '%s\t%s\t%s\tfailed\t%s\n' "$mt" "$mid" "$mto" "$(printf '%s' "$out" | tr '\t\n' '  ' | cut -c1-200)"
			return
		fi
		i=0
		while [ $i -lt 720 ]; do
			case $(ha-manager status 2>/dev/null | grep "^service $hat:$mid ") in
			*"($mto, started)"* | *"($mto, stopped)"*)
				printf '%s\t%s\t%s\tok\tHA\n' "$mt" "$mid" "$mto"
				return
				;;
			esac
			sleep 5
			i=$((i + 1))
		done
		printf '%s\t%s\t%s\tfailed\tHA-Migration nicht fertig\n' "$mt" "$mid" "$mto"
		return
	fi
	opts=""
	if pvesh get "/nodes/$mfrom/$mt/$mid/status/current" --output-format json 2>/dev/null | grep -q '"status":"running"'; then
		if [ "$mt" = qemu ]; then opts="--online 1 --with-local-disks 1"; else opts="--restart 1"; fi
	fi
	# shellcheck disable=SC2086
	if ! upid=$(pvesh create "/nodes/$mfrom/$mt/$mid/migrate" --target "$mto" $opts 2>&1); then
		printf '%s\t%s\t%s\tfailed\t%s\n' "$mt" "$mid" "$mto" "$(printf '%s' "$upid" | tr '\t\n' '  ' | cut -c1-200)"
		return
	fi
	upid=$(printf '%s\n' "$upid" | grep -o 'UPID:[^" ]*' | tail -n 1)
	if [ -z "$upid" ]; then
		printf '%s\t%s\t%s\tfailed\tkeine Aufgabe gestartet\n' "$mt" "$mid" "$mto"
		return
	fi
	res=$(pk_wait_task "$mfrom" "$upid")
	if [ "$res" = OK ]; then
		printf '%s\t%s\t%s\tok\t-\n' "$mt" "$mid" "$mto"
	else
		printf '%s\t%s\t%s\tfailed\t%s\n' "$mt" "$mid" "$mto" "${res:-unbekannt}"
	fi
}

pk_facts() {
	sec os
	cat /etc/os-release 2>/dev/null
	sec host
	hostname -f 2>/dev/null || hostname 2>/dev/null || cat /etc/hostname
	sec kernel
	uname -r
	uname -m
	sec uptime
	cut -d' ' -f1 /proc/uptime 2>/dev/null
	sec pkgmgr
	echo "$PM"
	# container (lxc, docker, podman …) or virtual machine (kvm, vmware …); "none" each when bare
	sec virt
	ct=$(pk_container)
	vm=$(systemd-detect-virt -v 2>/dev/null)
	echo "container=$ct"
	echo "vm=${vm:-none}"
}

pk_reboot() {
	sec reboot
	need=no
	case $PM in
	apt)
		if [ -f /var/run/reboot-required ]; then need=yes; fi
		;;
	dnf | yum)
		# exit code 1 also means "error": trust the message
		if have needs-restarting; then
			needs-restarting -r 2>/dev/null | grep -qi 'reboot is required' && need=yes
		elif [ "$PM" = dnf ] && dnf needs-restarting --help >/dev/null 2>&1; then
			dnf -q needs-restarting -r 2>/dev/null | grep -qi 'reboot is required' && need=yes
		fi
		;;
	esac
	# (a container runs the kernel of its host: one installed inside never starts)
	if [ $need = no ] && [ "$(pk_container)" = none ]; then
		newest=$(pk_newest_kernel "$(uname -r)")
		if [ -n "$newest" ] && [ "$newest" != "$(uname -r)" ]; then
			# only when the running kernel is older than the newest installed one
			first=$(printf '%s\n%s\n' "$newest" "$(uname -r)" | sort -V | tail -n 1)
			if [ "$first" = "$newest" ]; then
				if pk_kernel_tried "$newest"; then
					log "Kernel $newest ist installiert, der Client startet aber weiter mit $(uname -r) (festgelegte Version oder andere Startreihenfolge) – kein weiterer Neustart nötig."
				else
					need=kernel
				fi
			fi
		fi
	fi
	echo "$need"
	if [ -f /var/run/reboot-required.pkgs ]; then sort -u /var/run/reboot-required.pkgs; fi
}

# pk_protected unit: services PK95 Patch never restarts (session, network, container and
# cluster infrastructure, itself) – a server restart or an admin handles them.
pk_protected() {
	case $1 in
	dbus.service | dbus-broker.service | systemd-logind.service | user@*.service | getty@*.service | serial-getty@*.service | \
		console-getty.service | container-getty@*.service | \
		gdm*.service | lightdm.service | sddm.service | display-manager.service | emergency.service | rescue.service | \
		pk95patch-agent.service | docker.service | containerd.service | podman*.service | lxc.service | lxcfs.service | \
		libvirtd.service | kubelet.service | k3s*.service | networking.service | NetworkManager.service | \
		systemd-networkd.service | wpa_supplicant.service | firewalld.service | tailscaled.service | \
		zerotier-one.service | openvpn*.service | wg-quick@*.service | strongswan*.service | ipsec.service | \
		pve-cluster.service | corosync.service | \
		pve-ha-crm.service | pve-ha-lrm.service | ceph*.service) return 0 ;;
	esac
	return 1
}

# pk_restart_list prints the systemd services whose processes still map replaced (deleted)
# libraries or programs – they run old code until restarted.
pk_restart_list() {
	proc=${PK95_TEST_PROC:-/proc} # PK95_TEST_PROC: tests only
	[ -r "$proc/1/maps" ] || return 0
	for m in "$proc"/[0-9]*/maps; do
		grep -qE ' /(usr/)?(lib|lib64|lib32|libexec|bin|sbin)/.* \(deleted\)$' "$m" 2>/dev/null || continue
		# only slices may lie between system.slice and the service: below a service or scope
		# (containers, delegated subtrees) the names are not the host's units
		sed -n -e 's#^0::/system\.slice/\([^/]*\.slice/\)*\([^/]*\.service\)\(/.*\)\{0,1\}$#\2#p' \
			-e 's#^[0-9]*:name=systemd:/system\.slice/\([^/]*\.slice/\)*\([^/]*\.service\)\(/.*\)\{0,1\}$#\2#p' \
			"${m%/maps}/cgroup" 2>/dev/null | head -n 1
	done | grep -x '[A-Za-z0-9][A-Za-z0-9@._:\\-]*\.service' | grep -vx 'pk95patch-agent\.service' | sort -u # the agent: this very script runs in its cgroup
}

# pk_restart: "unit<TAB>protected(0|1)" for the services that need a restart
pk_restart() {
	sec restart
	pk_restart_list | while read -r u; do
		if pk_protected "$u"; then printf '%s\t1\n' "$u"; else printf '%s\t0\n' "$u"; fi
	done
}

# pk_restart_units unit…: restart each service: "unit<TAB>ok|failed|protected"
pk_restart_units() {
	for u in "$@"; do
		if pk_protected "$u"; then
			printf '%s\tprotected\n' "$u"
			log "Nicht neu gestartet (geschützt): $u"
		elif systemctl restart "$u" >/dev/null 2>&1; then
			printf '%s\tok\n' "$u"
			log "Neu gestartet: $u"
		else
			printf '%s\tfailed\n' "$u"
			log "Neustart fehlgeschlagen: $u"
		fi
	done
}

# pk_docker: the containers (when Docker runs): "name|image|image id|state|compose project|
# compose service|repo digests (space separated, - when none)|image facts"; "|" cannot occur in these values.
# An image can bring any label: quoted (%q: no line breaks), and only names Compose allows count.
pk_docker() {
	have docker || return 0
	if have timeout; then pdi=$(timeout 20 docker ps -aq 2>/dev/null) || return 0; else pdi=$(docker ps -aq 2>/dev/null) || return 0; fi
	sec docker
	[ -n "$pdi" ] || return 0
	# shellcheck disable=SC2086
	docker inspect --format '{{.Name}}|{{.Config.Image}}|{{.Image}}|{{.State.Status}}|{{with index .Config.Labels "com.docker.compose.project"}}{{printf "%q" .}}{{else}}-{{end}}|{{with index .Config.Labels "com.docker.compose.service"}}{{printf "%q" .}}{{else}}-{{end}}' $pdi 2>/dev/null |
		while IFS='|' read -r pdn pdimg pdid pdst pdpr pdsv; do
			pdpr=${pdpr#\"} pdsv=${pdsv#\"}
			pdpr=${pdpr%\"} pdsv=${pdsv%\"}
			case $pdpr/$pdsv in *[!A-Za-z0-9_./-]* | */*/*) pdpr=- pdsv=- ;; esac
			pddg=$(docker image inspect --format '{{join .RepoDigests " "}}' "$pdid" 2>/dev/null)
			printf '%s|%s|%s|%s|%s|%s|%s|%s\n' "${pdn#/}" "$pdimg" "$pdid" "$pdst" "$pdpr" "$pdsv" "${pddg:--}" "$(pk_image_facts "$pdid")"
		done
}

# pk_image_facts ID: what the image says about its age and version, "created=… KEY=value …"; the
# server picks the version (registry.MakeFacts). Only known labels and NAME_VERSION variables of the
# image (never of the container: those are the user's), and only harmless characters.
pk_image_facts() {
	docker image inspect --format 'created={{.Created}}{{"\n"}}{{with .Config}}{{range $k, $v := .Labels}}{{$k}}={{$v}}{{"\n"}}{{end}}{{range .Env}}{{.}}{{"\n"}}{{end}}{{end}}' "$1" 2>/dev/null |
		grep -E '^(created|org\.opencontainers\.image\.version|org\.opencontainers\.image\.ref\.name|org\.label-schema\.version|[A-Z][A-Z0-9_]{0,40}_VERSION)=[A-Za-z0-9._+:~-]{1,80}$' |
		head -n 20 | tr '\n' ' '
}

pk_auto() {
	# other automatic update mechanisms that really install (shown as a hint)
	sec auto
	if [ "$PM" = apt ] && have apt-config; then
		apt-config dump APT::Periodic::Unattended-Upgrade 2>/dev/null | grep -q '"1"' && echo "unattended-upgrades"
	fi
	if have systemctl; then
		for u in dnf-automatic-install.timer dnf5-automatic.timer yum-cron.service; do
			if systemctl is-enabled "$u" >/dev/null 2>&1; then echo "$u"; fi
		done
		# dnf-automatic.timer only installs when apply_updates is set
		if systemctl is-enabled dnf-automatic.timer >/dev/null 2>&1 &&
			grep -qiE '^[[:space:]]*apply_updates[[:space:]]*=[[:space:]]*(yes|true|1)' /etc/dnf/automatic.conf 2>/dev/null; then
			echo "dnf-automatic.timer"
		fi
	fi
}

# pk_pkglog: who changed which package since PK95_SINCE (unix time, at most 400 days back) – also
# changes PK95 Patch did not make. Tab-separated, "-" = empty:
#   now <unix>                                        the clock of this host
#   run <start> <end> <user> <command line>           an apt transaction (apt/history.log)
#   chg <unix> <action> <name> <arch> <old> <new>     install, upgrade, remove (dpkg.log) or set (rpm)
# PK95_TEST_LOG: tests only.
pk_pkglog() {
	sec pkglog
	plnow=$(date +%s)
	printf 'now\t%s\n' "$plnow"
	plsince=${PK95_SINCE:-0}
	[ "$plsince" -gt $((plnow - 34560000)) ] || plsince=$((plnow - 34560000))
	case $PM in
	apt)
		pldir=${PK95_TEST_LOG:-/var/log}
		plfrom=$(date -d "@$plsince" '+%Y-%m-%d %H:%M:%S' 2>/dev/null) || return 0
		pltmp=$(mktemp -d) || return 0
		# both logs use the local time: collect first, then convert all times with one "date -f"
		find "$pldir" -maxdepth 1 -type f -name 'dpkg.log*' -exec gzip -cdf {} \; 2>/dev/null |
			awk -v from="$plfrom" 'NF == 6 && ($3 == "install" || $3 == "upgrade" || $3 == "remove") && $5 != $6 && ($1 " " $2) >= from {
				n = $4; a = "-"; i = index(n, ":")
				if (i) { a = substr(n, i + 1); n = substr(n, 1, i - 1) }
				print $1 " " $2 "\tchg\t" $3 "\t" n "\t" a "\t" ($5 == "<none>" ? "-" : $5) "\t" ($6 == "<none>" ? "-" : $6)
			}' | sort | tail -n 6000 >"$pltmp/log"
		find "$pldir/apt" -maxdepth 1 -type f -name 'history.log*' -exec gzip -cdf {} \; 2>/dev/null |
			awk -v from="$plfrom" '
				function out(e) { if (s != "" && (e == "-" || e >= from)) print s "\trun\t" e "\t" u "\t" c; s = "" }
				/^Start-Date:/ { out("-"); s = $2 " " $3; u = "-"; c = "-" }
				/^Commandline:/ { c = $0; sub(/^Commandline: */, "", c); gsub(/[\t\r]/, " ", c); c = substr(c, 1, 300); if (c == "") c = "-" }
				/^Requested-By:/ { if ($2 != "") u = $2 }
				/^End-Date:/ { out($2 " " $3) }
				END { out("-") }' | sort | tail -n 2000 >>"$pltmp/log"
		awk -F'\t' '{ print $1 } $2 == "run" && $3 != "-" { print $3 }' "$pltmp/log" | sort -u >"$pltmp/times"
		date -f "$pltmp/times" '+%Y-%m-%d %H:%M:%S	%s' >"$pltmp/unix" 2>/dev/null
		awk -F'\t' -v OFS='\t' 'FILENAME == ARGV[1] { t[$1] = $2; next }
			!($1 in t) { next }
			$2 == "run" { print "run", t[$1], ($3 in t ? t[$3] : "-"), $4, $5; next }
			{ print "chg", t[$1], $3, $4, $5, $6, $7 }' "$pltmp/unix" "$pltmp/log"
		rm -f "$pltmp/log" "$pltmp/times" "$pltmp/unix"
		rmdir "$pltmp"
		;;
	dnf | yum)
		# the rpm database knows the time of each installation, not the version before
		rpm -qa --qf '%{INSTALLTIME}\t%{NAME}\t%{ARCH}\t%|EPOCH?{%{EPOCH}:}:{}|%{VERSION}-%{RELEASE}\n' 2>/dev/null |
			awk -F'\t' -v from="$plsince" '$1 + 0 >= from + 0 && $2 != "gpg-pubkey" { print "chg\t" $1 "\tset\t" $2 "\t" $3 "\t-\t" $4 }' |
			sort -k2,2n | tail -n 6000
		;;
	esac
}

pk_installed() {
	sec installed
	case $PM in
	apt)
		dpkg-query -W -f='${db:Status-Abbrev}\t${Package}\t${Version}\t${source:Package}\t${source:Version}\t${Architecture}\n' 2>/dev/null |
			awk -F'\t' '$1 ~ /^[ih]i/ { print $2 "\t" $3 "\t" $4 "\t" $5 "\t" $6 }'
		;;
	dnf | yum)
		rpm -qa --qf '%{NAME}\t%|EPOCH?{%{EPOCH}:}:{}|%{VERSION}-%{RELEASE}\t%{SOURCERPM}\t\t%{ARCH}\n' 2>/dev/null | grep -v '^gpg-pubkey'
		;;
	esac
	sec held
	case $PM in
	apt) apt-mark showhold 2>/dev/null ;;
	dnf) dnf -q versionlock list 2>/dev/null | sed -n 's/^\([A-Za-z0-9._+-]*\)-[0-9].*/\1/p' ;;
	esac
	pk_offers
}

# pk_rpm_updates prints "name<TAB>[epoch:]version-release<TAB>arch<TAB>repo" of the available
# updates (dnf: repoquery; yum on EL7 has no "repoquery --upgrades": check-update).
# Returns 1 when the package manager failed without an answer.
pk_rpm_updates() {
	if [ "$PM" = dnf ]; then
		pro=$(dnf -q -C repoquery --upgrades --latest-limit=1 --qf '%{name}\t%{epoch}:%{version}-%{release}\t%{arch}\t%{repoid}\n' 2>/dev/null) ||
			[ -n "$pro" ] || return 1
		printf '%s\n' "$pro" | grep -v '^$' | sort -u
	else
		pro=$(yum -q -C check-update 2>/dev/null) # exit code 100: there are updates
		case $? in 0 | 100) ;; *) [ -n "$pro" ] || return 1 ;; esac
		# "name.arch  version  repo"; long names wrap onto their own line
		printf '%s\n' "$pro" | awk '
			/^Obsoleting/ { exit }
			NF == 1 && $1 ~ /\./ { buf = $1; next }
			{ if (buf != "") { $0 = buf " " $0; buf = "" } }
			NF >= 3 && $1 ~ /\./ && $2 ~ /^[0-9]/ {
				n = $1; a = $1; sub(/\.[^.]*$/, "", n); sub(/^.*\./, "", a)
				print n "\t" $2 "\t" a "\t" $3
			}' | sort -u
	fi
}

# pk_blocked name version: does a PK95 block (PK95_BLOCK "pattern@version …", version empty =
# all versions) cover this update? "8.4.24" covers 8.4.24-1+deb12u1 and 1:8.4.24, not 8.4.240.
pk_blocked() {
	pbv=${2#*:}
	for pb in $PK95_BLOCK; do
		pk_match "$1" "${pb%@*}" || continue
		pbver=${pb##*@}
		[ -z "$pbver" ] && return 0
		case $pbv in "$pbver" | "$pbver"[!0-9]*) return 0 ;; esac
	done
	return 1
}

# pk_pinned name version: may this update be installed? PK95_PIN "name@version …" names the
# version a policy approved (delay, rollout ring); another (newer) version waits.
pk_pinned() {
	for pp in $PK95_PIN; do
		[ "${pp%@*}" = "$1" ] || continue
		[ "${pp#*@}" = "$2" ]
		return
	done
	return 0
}

# pk_apt_sim pkg…: would "install --only-upgrade" of these packages work without removals?
pk_apt_sim() {
	apt-get -s -q -o Debug::NoLocking=1 --no-remove install --only-upgrade "$@" >/dev/null 2>&1
}

# pk_offers (apt): why a fix may never arrive although it exists.
#   orphans   installed packages no source offers any more, mostly left over from an older release
#   nosecsrc  "missing" when no source of a Debian or Ubuntu release is one for security updates
pk_offers() {
	[ "$PM" = apt ] && have apt-cache || return 0
	sec orphans
	# the version table lists the sources of every version: "500 http://…"; an installed version
	# without one has only "100 /var/lib/dpkg/status"
	dpkg-query -W -f='${db:Status-Abbrev}\t${Package}\n' 2>/dev/null | awk -F'\t' '$1 ~ /^[ih]i/ { print $2 }' | sort -u |
		xargs apt-cache policy 2>/dev/null | awk '
			function out() { if (n != "" && !offered) print n }
			/^[^ ].*:$/ { out(); n = $1; sub(/:.*/, "", n); offered = 0; next }
			/^ +-?[0-9]+ / && $2 != "/var/lib/dpkg/status" { offered = 1 }
			END { out() }'
	sec nosecsrc
	poid=$(sed -n 's/^ID=//p' "${PK95_TEST_ETC:-/etc}/os-release" 2>/dev/null | tr -d '"')
	case $poid in debian | ubuntu) ;; *) return 0 ;; esac
	grep -q '^VERSION_ID=' "${PK95_TEST_ETC:-/etc}/os-release" || return 0 # testing, unstable
	popol=$(apt-cache policy 2>/dev/null | sed '/^Pinned packages:/,$d')
	[ -n "$popol" ] || return 0
	printf '%s\n' "$popol" | grep -qiE -e '-security|security\.(debian|ubuntu)' || echo missing
}

# pk_upgradable prints "name<TAB>current<TAB>new<TAB>security(0|1)<TAB>origin" (needs fresh lists).
# current is "-" for a package that is not installed yet: "read" with a tab IFS would merge
# two tabs and shift the fields.
# When the package manager cannot work the updates out (broken dependencies …), the section is
# missing and "error" says so (pk_simerr): an empty list would mean "no updates".
pk_simerr=""
pk_upgradable() {
	pk_simerr=""
	case $PM in
	apt)
		kept=$(mktemp)
		removed=$(mktemp)
		# Proxmox requires "dist-upgrade" (full-upgrade); elsewhere upgrade without removals
		# mode full (upgrade script): the user chose full-upgrade for this host
		if pk_is_proxmox || [ "${PK95_MODE:-}" = full ]; then sim=dist-upgrade; else sim="upgrade --with-new-pkgs"; fi
		# "Inst name [old] (new origin, origin [arch])" – new packages have no [old]
		simout=$(mktemp)
		# shellcheck disable=SC2086
		if ! apt-get -s -q -o Debug::NoLocking=1 $sim >"$simout" 2>"$simout.err"; then
			simmsg=$(grep '^E:' "$simout.err" | head -n 1 | tr -d '\t\r' | cut -c1-200)
			pk_simerr="apt kann die Updates nicht berechnen (${simmsg:-ohne Fehlermeldung}) – auf dem Client „apt --fix-broken install“ bzw. „dpkg --configure -a“ ausführen."
			rm -f "$simout" "$simout.err" "$kept" "$removed"
			sec error
			echo "$pk_simerr"
			return
		fi
		sec upgradable
		awk -v kept="$kept" -v removed="$removed" '
			/^Remv / { print $2 > removed; next }
			/kept back:$/ { kb = 1; next }
			kb && /^ / { for (i = 1; i <= NF; i++) print $i > kept; next }
			{ kb = 0 }
			/^Inst / {
				name = $2; old = "-"; rest = $0
				if ($3 ~ /^\[/) { old = $3; gsub(/[\[\]]/, "", old) }
				i = index(rest, "("); j = index(rest, ")")
				if (i == 0 || j == 0) next
				inner = substr(rest, i + 1, j - i - 1)
				split(inner, w, " "); ver = w[1]
				origin = substr(inner, length(ver) + 2)
				sub(/ \[[^]]*\]$/, "", origin)
				secu = (origin ~ /-security|Debian-Security/) ? 1 : 0
				print name "\t" old "\t" ver "\t" secu "\t" origin
			}' "$simout"
		rm -f "$simout" "$simout.err"
		# held back because they need a removal or "dist-upgrade"
		sec keptback
		cat "$kept"
		# packages the upgrade would remove (Proxmox dist-upgrade only)
		sec removals
		cat "$removed"
		# what a full-upgrade would do on top, only when apt holds packages back
		sec fullplan
		if [ -s "$kept" ] && [ "$sim" != dist-upgrade ]; then
			# "none": not even a full-upgrade installs them (a hold, missing packages)
			apt-get -s -q -o Debug::NoLocking=1 dist-upgrade 2>/dev/null | awk '/^Inst / { print "inst\t" $2; n++ } /^Remv / { print "remv\t" $2 } END { if (!n) print "none" }'
		fi
		rm -f "$kept" "$removed"
		;;
	dnf | yum)
		rpmout=$(mktemp)
		if ! pk_rpm_updates >"$rpmout"; then
			rm -f "$rpmout"
			pk_simerr="$PM kann die Updates nicht berechnen (Paketquellen nicht lesbar) – auf dem Client „$PM check-update“ prüfen."
			sec error
			echo "$pk_simerr"
			return
		fi
		sec upgradable
		secfile=$(mktemp)
		# advisory lines: "RHSA-2024:1234 Important/Sec. name-1.2-3.el9.x86_64" (dnf5: plus a date)
		$PM -q -C updateinfo list --security --available 2>/dev/null >"$secfile" ||
			$PM -q -C updateinfo list --security 2>/dev/null >"$secfile"
		while IFS='	' read -r name nver arch repo; do
			case $nver in 0:*) nver=${nver#0:} ;; esac
			cur=$(rpm -q --qf '%|EPOCH?{%{EPOCH}:}:{}|%{VERSION}-%{RELEASE}\n' "$name" 2>/dev/null | tail -n 1)
			case $cur in "" | *"not installed"*) cur=- ;; esac
			# exact name comparison: name-[epoch:]version-release.arch in any column
			secu=0
			if awk -v n="$name" '{ for (i = 2; i <= NF; i++) { t = $i; if (t !~ /\.(noarch|x86_64|aarch64|i686|ppc64le|s390x)$/) continue
				sub(/\.[^.]*$/, "", t); sub(/-[^-]*-[^-]*$/, "", t); if (t == n) { f = 1; exit } } } END { exit !f }' "$secfile"; then
				secu=1
			fi
			printf '%s\t%s\t%s\t%s\t%s\n' "$name" "$cur" "$nver" "$secu" "$repo"
		done <"$rpmout"
		rm -f "$rpmout"
		sec advisories
		cat "$secfile"
		rm -f "$secfile"
		;;
	esac
}

# pk_rpm_refreshed RC: the result of makecache and the repositories it could not load. With
# skip_if_unavailable dnf leaves them out and returns 0.
pk_rpm_refreshed() {
	failed=$(sed -nE "s/^Ignoring repositories: *//p; s/.*Failed to download metadata for repo '([^']+)'.*/\1/p; s/^failure: .* from ([^ :]+):.*/\1/p" "$pk_lastlog" 2>/dev/null |
		tr ', ' '\n\n' | grep -xE '[A-Za-z0-9][A-Za-z0-9._:-]*' | sort -u | head -n 10)
	if [ "$1" -eq 0 ] && [ -n "$failed" ]; then echo 1; else echo "$1"; fi
	sec repoissues
	for f in $failed; do echo "fetch-failed:$f"; done
}

pk_refresh() {
	sec refresh
	case $PM in
	apt)
		# the lists lock is not covered by DPkg::Lock::Timeout: retry while apt-daily holds it
		n=0
		issues=""
		while :; do
			out=$(mktemp)
			apt-get -q -o DPkg::Lock::Timeout=600 update >"$out" 2>&1 </dev/null
			rc=$?
			cat "$out" >&2
			# Proxmox enterprise repository without a subscription (the default after installing)
			if grep -q 'enterprise.proxmox.com' "$out" && grep -qE '401|Unauthorized' "$out"; then
				issues="enterprise-unauthorized"
			fi
			# sources apt could not load: it goes on with their old lists and mostly returns 0.
			# Only the host name – the address may carry a password.
			failed=$(sed -nE "s#^(Err:[0-9]+|[WE]: Failed to fetch|W: .*GPG error:|E: The repository) '?[a-z+-]+:/*([^/@ ']*@)?([A-Za-z0-9.-]+).*#\3#p" "$out" |
				grep -vx 'enterprise\.proxmox\.com' | sort -u | head -n 10)
			locked=no
			if grep -qiE 'could not get lock|unable to lock' "$out"; then locked=yes; fi
			rm -f "$out"
			if [ $rc -eq 0 ] || [ $locked = no ] || [ $n -ge 4 ]; then break; fi
			n=$((n + 1))
			log "Paketlisten gesperrt (apt läuft gerade) – neuer Versuch in 30 Sekunden."
			sleep 30
		done
		if [ $rc -eq 0 ] && [ -n "$failed" ]; then rc=100; fi
		echo $rc
		sec repoissues
		if [ -n "$issues" ]; then echo "$issues"; fi
		for f in $failed; do echo "fetch-failed:$f"; done
		;;
	dnf)
		# --refresh: the cache-only queries below must not use metadata hours old
		pk_run dnf -q -y makecache --refresh
		pk_rpm_refreshed $?
		;;
	yum)
		yum -q clean expire-cache >/dev/null 2>&1
		pk_run yum -q -y makecache fast
		pk_rpm_refreshed $?
		;;
	*) echo 0 ;;
	esac
}

# pk_match NAME PATTERNS… – succeeds when NAME (or NAME without ":arch") matches a shell pattern.
# Shell variables are global: the names here (pkm_*) must not clash with the callers' loops.
pk_match() {
	pkm_n=$1
	shift
	for pkm_p in "$@"; do
		# shellcheck disable=SC2254
		case $pkm_n in $pkm_p) return 0 ;; esac
		# shellcheck disable=SC2254
		case ${pkm_n%%:*} in $pkm_p) return 0 ;; esac
	done
	return 1
}

# Hook scripts the admin placed on the host: /etc/pk95patch/hooks/<phase>.d/* with the phases
# pre-upgrade, post-upgrade (only when something gets installed) and pre-reboot. Run in name
# order, each with a 10-minute limit, only when executable, owned by root and not writable by
# group or others (directory too). The server never sends the commands – only the host has them.
# Environment: PK95_PHASE, PK95_PACKAGES (the update list), PK95_RESULT (post-upgrade: exit code).
# PK95_TEST_HOOKS / PK95_TEST_HOOKS_UID: tests only.
pk_hookdir=${PK95_TEST_HOOKS:-/etc/pk95patch/hooks}
pk_hookrun=""
PK95_HOOK_FAILED=""
pk_hook_safe() { # file or directory: owner root (tests: the test user), no group/other write
	[ -n "$(find "$1" -maxdepth 0 -user "${PK95_TEST_HOOKS_UID:-0}" ! -perm -020 ! -perm -002 2>/dev/null)" ]
}
# pk_hook_name file: the base name as it may appear in the report – a file name can hold tabs and
# line breaks (a local user in an unsafe hook directory chooses it), the report is line-framed.
pk_hook_name() {
	printf '%s' "${1##*/}" | tr -c 'A-Za-z0-9._@+=,-' '?'
}
pk_hook_skip() {
	case ${1##*/} in *~ | *.dpkg-* | *.rpmnew | *.rpmsave | *.disabled | *.md | *.txt | .*) return 0 ;; esac
	return 1
}
# pk_hooks phase [result]: runs the scripts of a phase; a failing pre-* script stops the phase
# (returns 1, PK95_HOOK_FAILED names it), post-* scripts all run.
pk_hooks() {
	# upgrade.sh runs with globbing off (patterns): the script list needs it
	case $- in
	*f*)
		set +f
		pk_hooks_ "$@"
		hret=$?
		set -f
		return $hret
		;;
	esac
	pk_hooks_ "$@"
}
pk_hooks_() {
	hphase=$1
	hdir="$pk_hookdir/$1.d"
	[ -d "$hdir" ] || return 0
	[ -n "$pk_hookrun" ] || pk_hookrun=$(mktemp)
	if ! pk_hook_safe "$pk_hookdir" || ! pk_hook_safe "$hdir"; then
		log "Skripte in $hdir übersprungen: Verzeichnis gehört nicht root oder ist für andere beschreibbar."
		return 0
	fi
	for hf in "$hdir"/*; do
		[ -f "$hf" ] && [ -x "$hf" ] || continue
		pk_hook_skip "$hf" && continue
		hname=$(pk_hook_name "$hf")
		if ! pk_hook_safe "$hf"; then
			log "Skript übersprungen (gehört nicht root oder ist für andere beschreibbar): $hf"
			printf '%s\t%s\tunsafe\n' "$hphase" "$hname" >>"$pk_hookrun"
			continue
		fi
		log "▶ Skript $hphase/$hname"
		if have timeout; then
			pk_run env PK95_PHASE="$hphase" PK95_PACKAGES="${2:-}" PK95_RESULT="${3:-}" timeout 600 "$hf"
		else
			pk_run env PK95_PHASE="$hphase" PK95_PACKAGES="${2:-}" PK95_RESULT="${3:-}" "$hf"
		fi
		hrc=$?
		printf '%s\t%s\t%s\n' "$hphase" "$hname" "$hrc" >>"$pk_hookrun"
		if [ $hrc -ne 0 ]; then
			[ $hrc = 124 ] && log "Skript $hphase/$hname: nach 10 Minuten abgebrochen." || log "Skript $hphase/$hname: Exit-Code $hrc."
			case $hphase in pre-*)
				PK95_HOOK_FAILED="$hphase/$hname (Exit-Code $hrc)"
				return 1
				;;
			esac
		fi
	done
	return 0
}
# pk_hooklist: section hooks – "phase\tname\tstate" for every script (state: ready, unsafe or the
# exit code of this run)
pk_hooklist() {
	sec hooks
	for hphase in pre-upgrade post-upgrade pre-reboot; do
		hdir="$pk_hookdir/$hphase.d"
		[ -d "$hdir" ] || continue
		for hf in "$hdir"/*; do
			[ -f "$hf" ] && [ -x "$hf" ] || continue
			pk_hook_skip "$hf" && continue
			hname=$(pk_hook_name "$hf")
			hst=$( [ -n "$pk_hookrun" ] && awk -F'\t' -v p="$hphase" -v n="$hname" '$1 == p && $2 == n { s = $3 } END { print s }' "$pk_hookrun")
			if [ -z "$hst" ]; then
				if pk_hook_safe "$pk_hookdir" && pk_hook_safe "$hdir" && pk_hook_safe "$hf"; then hst=ready; else hst=unsafe; fi
			fi
			printf '%s\t%s\t%s\n' "$hphase" "$hname" "$hst"
		done
	done
}

# ---- web applications: WordPress, Nextcloud, Nextcloud All-in-One ----
# WordPress and Nextcloud run as the owner of their files (never as root: their PHP code is the
# site's code) – and only when nobody but root and this owner decides what that code is
# (pk_app_safe). Section @@apps: kind, path, version, owner, new, plugins, themes, note, name
# (tab-separated, "-" when empty).

# pk_app_roots: where installations are looked for (PK95_TEST_APPS in the tests). /home last:
# its users must not use up the time (PK_END) of the others.
pk_app_roots() {
	if [ -n "${PK95_TEST_APPS:-}" ]; then
		echo "$PK95_TEST_APPS"
		return
	fi
	for ard in /var/www /srv /usr/share/nginx /opt /home; do
		[ -d "$ard" ] && echo "$ard"
	done
}

pk_owner() { ls -ld "$1" 2>/dev/null | awk 'NR == 1 { print $3 }'; }

# pk_acl_open PATH [find options]: do ACLs let further users or groups write to something below
# PATH? They show as "group write" (the mask), whoever that group is, so only such entries are
# looked at. Without getfacl every ACL on them counts.
pk_acl_open() {
	if have timeout; then pto="timeout -k 5 60"; else pto=; fi
	if have getfacl; then
		# shellcheck disable=SC2086
		{ $pto find "$@" ! -type l -perm -020 -exec getfacl -cpns {} + 2>/dev/null; pk_acl_end $?; } | grep -Eq '^(user|group):[^:]+:.w'
	else
		# shellcheck disable=SC2086
		{ $pto find "$@" ! -type l -perm -020 -exec ls -ldn {} + 2>/dev/null; pk_acl_end $?; } | grep -Eq '^(.{10}[+]|user:)'
	fi
}
pk_acl_end() { case $1 in 124 | 137) echo "user:timeout:rwx" ;; esac; } # not finished: counts as open

# pk_trusted PATH: only root or the user ptu (primary group ptg) decides what is there.
# Directories with the sticky bit are fine: nobody can replace entries of others in them.
pk_trusted() {
	ptp=$1
	# shellcheck disable=SC2046
	set -- $(ls -ldn "$1" 2>/dev/null | awk 'NR == 1 { print $1, $3, $4 }')
	[ $# -eq 3 ] || return 1
	[ "$2" = 0 ] || [ "$2" = "$ptu" ] || return 1
	case $1 in
	l* | d????????[tT]*) return 0 ;; # a link: its owner chose the target
	????????w*) return 1 ;;          # writable for everyone
	?????w*) # group write: only root's or the owner's group, and no ACL for others
		[ "$3" = 0 ] || [ "$3" = "$ptg" ] || return 1
		! pk_acl_open "$ptp" -maxdepth 0 || return 1
		;;
	esac
	return 0
}

# pk_app_safe USER DIR REF ENTRY…: may the code in DIR run as USER, the owner of DIR/REF? Every
# directory from / to DIR (no links) and the entries must pass pk_trusted. Otherwise a local user
# could point parts of an installation of their own to someone else's and run code as that user.
# USER is what the caller hands to pk_as: checked against that very user, not against whoever owns
# DIR/REF by now – a link swapped between two looks would give the one's code the other's rights.
# After the check nobody else can swap anything either: from / downwards each directory belongs
# to root or USER, and its entries are theirs alone.
pk_app_safe() {
	ptu=$(id -u "$1" 2>/dev/null)
	ptg=$(id -g "$1" 2>/dev/null)
	shift
	pap=$1
	[ -n "$ptu" ] && [ "$ptu" = "$(ls -ldn "$1/$2" 2>/dev/null | awk 'NR == 1 { print $3 }')" ] || return 1
	shift
	pk_trusted / || return 1
	pac=
	par=${pap#/}/
	while [ -n "$par" ]; do
		pac="$pac/${par%%/*}"
		par=${par#*/}
		[ ! -h "$pac" ] && pk_trusted "$pac" || return 1
	done
	for pae in "$@"; do
		if [ -e "$pap/$pae" ] || [ -h "$pap/$pae" ]; then pk_trusted "$pap/$pae" || return 1; fi
	done
	pk_tree_safe "$pap"
}

# pk_tree_safe DIR: the application loads code from anywhere below DIR (plugins, themes, apps):
# everything there must belong to root or the owner ptu and be writable by nobody else (group
# write only for root's or the owner's group, no ACLs for others). Sticky directories writable for
# everyone do not pass here: anybody could add a plugin after the check. Uploads and Nextcloud's
# data are not code. A tree too big to check in a minute counts as unsafe.
pk_tree_safe() {
	ptd=$1
	ptf=$(mktemp) || return 1
	if have timeout; then set -- timeout -k 5 60; else set --; fi
	"$@" find "$ptd" -xdev \( -path "$ptd/wp-content/uploads" -o -path "$ptd/data" \) -prune -o \
		\( \( ! -user 0 ! -user "$ptu" \) -o \( -perm -002 ! -type l \) -o \
		\( -perm -020 ! -type l ! -group 0 ! -group "${ptg:-0}" \) \) -print -quit >"$ptf" 2>/dev/null
	ptr=$?
	ptb=$(head -n 1 "$ptf")
	rm -f "$ptf"
	[ -z "$ptb" ] && [ $ptr -ne 124 ] && [ $ptr -ne 137 ] || return 1
	! pk_acl_open "$ptd" -xdev \( -path "$ptd/wp-content/uploads" -o -path "$ptd/data" \) -prune -o
}
# pk_wp_safe USER DIR. Without a wp-config.php WordPress takes the one in the directory above:
# there nobody may be able to add it later.
pk_wp_safe() {
	[ -e "$2/wp-config.php" ] || [ -e "$2/../wp-config.php" ] || [ -z "$(find "$2/.." -maxdepth 0 -perm -002)" ] || return 1
	pk_app_safe "$1" "$2" wp-includes wp-includes/version.php wp-load.php wp-settings.php wp-config.php ../wp-config.php
}
pk_nc_safe() { pk_app_safe "$1" "$2" config/config.php config occ console.php version.php lib core 3rdparty apps updater updater/updater.phar; }

# pk_head FILE: the beginning of a regular file. The files belong to local users: no waiting for
# a named pipe, no endless device.
pk_head() {
	[ -f "$1" ] || return 1
	if have timeout; then
		timeout -k 5 10 head -c 262144 "$1" 2>/dev/null
	else
		head -c 262144 "$1" 2>/dev/null
	fi
}

# pk_as USER CMD…: run a command as USER (timeout PK_TO seconds, default 30 minutes; never past
# PK_END when set). No home directory: programs must not load configuration or code from a place
# others can write to (WP-CLI: ~/.wp-cli). The timeout runs as root – USER cannot stop it.
pk_as() {
	pau=$1
	shift
	pat=${PK_TO:-1800}
	if [ -n "${PK_END:-}" ]; then
		pal=$((PK_END - $(date +%s)))
		[ $pal -gt 0 ] || return 124
		[ $pal -ge "$pat" ] || pat=$pal
	fi
	if have runuser; then
		set -- runuser -u "$pau" -- env HOME=/nonexistent "$@"
	elif have sudo; then
		set -- sudo -n -u "$pau" -- env HOME=/nonexistent "$@"
	else
		log "Weder runuser noch sudo vorhanden."
		return 127
	fi
	if have timeout; then set -- timeout -k 10 "$pat" "$@"; fi
	"$@"
}

# pk_cap BYTES CMD…: at most BYTES (rounded up; twice that with a sh that counts in KB) of CMD's
# output into the file stdout points to; the rest is read and thrown away. The code of a site must
# not fill root's disk, and never gets one of our files to write to. A process it leaves behind
# with the output open must not block the script: reading ends 5 seconds after CMD. The limit is a
# file size limit on cat, not "head -c": head keeps output in its buffer, which would be lost then.
pk_cap() {
	pcn=$((($1 + 511) / 512))
	shift
	pcd=$(mktemp -d) && mkfifo -m 600 "$pcd/p" || return 1
	{ (ulimit -c 0; ulimit -f "$pcn"; exec cat); cat >/dev/null; } <"$pcd/p" 2>/dev/null &
	pcp=$!
	"$@" >"$pcd/p"
	pcr=$?
	( # ends itself on TERM: bash would report a killed job
		trap 'exit 0' TERM
		sleep 5 &
		wait $!
		kill "$pcp"
	) >/dev/null 2>&1 </dev/null &
	pcw=$!
	wait "$pcp" 2>/dev/null
	kill "$pcw" 2>/dev/null
	rm -rf "$pcd"
	return $pcr
}
pk_errout() { "$@" 2>&1; }

# pk_site CMD…: pk_run for the code of a site – at most 4 MB of log
pk_site() {
	pk_run pk_cap 4194304 pk_errout "$@"
	psr=$?
	rm -f "$pk_lastlog" # often in a subshell: the EXIT trap does not know this file
	pk_lastlog=""
	return $psr
}

# pk_ask SECONDS CMD…: the output of a query, at most 64 KB. Through a file, for the same reason.
pk_ask() {
	PK_TO=$1
	shift
	pqf=$(mktemp) || return 1
	pk_cap 65536 "$@" >"$pqf" 2>/dev/null </dev/null
	pqr=$?
	cat "$pqf"
	rm -f "$pqf"
	return $pqr
}

pk_wpcli_dir() { echo "${PK95_TEST_WPCLI:-/usr/local/lib/pk95patch}"; }

# pk_wpcli: the WP-CLI to use ("" = none) – wp in PATH or the copy PK95 Patch loaded
pk_wpcli() {
	if have wp; then
		command -v wp
	elif [ -f "$(pk_wpcli_dir)/wp-cli.phar" ]; then
		echo "$(pk_wpcli_dir)/wp-cli.phar"
	fi
}

# pk_wp OWNER PATH ARGS…: WP-CLI for the installation in PATH (from /: WP-CLI also looks for a
# wp-cli.yml in the current directory)
pk_wp() {
	pwo=$1
	pwp=$2
	shift 2
	case $PK_WP in
	*.phar) (cd / && pk_as "$pwo" php "$PK_WP" --path="$pwp" --no-color "$@") ;;
	*) (cd / && pk_as "$pwo" "$PK_WP" --path="$pwp" --no-color "$@") ;;
	esac
}

# pk_phpver VARIABLE: its value in the PHP code on stdin ($wp_version = '6.5.2';)
pk_phpver() { awk -F"'" -v v="\$$1" 'index($0, v) == 1 && substr($0, length(v) + 1, 1) ~ /[ =]/ { print $2; exit }' | tr -cd '0-9A-Za-z.+-' | cut -c 1-40; }
pk_wpver() { pk_head "$1/wp-includes/version.php" | pk_phpver wp_version; }
pk_ncver() { pk_head "$1/version.php" | pk_phpver OC_VersionString; }
pk_aiocat() {
	if have timeout; then timeout -k 5 20 docker exec "$@" 2>/dev/null; else docker exec "$@" 2>/dev/null; fi | head -c 262144
}
pk_aiover() { pk_aiocat nextcloud-aio-nextcloud cat /var/www/html/version.php | pk_phpver OC_VersionString; }

# pk_app_line kind path version owner new plugins themes note name
pk_app_line() {
	printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n' "$1" "${2:--}" "${3:--}" "${4:--}" "${5:--}" "${6:--}" "${7:--}" "${8:--}" "$(printf '%s' "${9:--}" | tr -d '\t\n' | cut -c 1-200)"
}

pk_app_wp() {
	awp=$1
	awv=$(pk_wpver "$awp")
	[ -n "$awv" ] || return 0
	awo=$(pk_owner "$awp/wp-includes")
	awn= awpl= awth= awnote= awname=
	if [ -z "$awo" ] || [ "$awo" = root ]; then
		awnote=root
	elif ! pk_wp_safe "$awo" "$awp"; then
		awnote=unsafe
	elif ! have php; then
		awnote=nophp
	elif [ -z "$PK_WP" ]; then
		awnote=nowpcli
	else
		awn=$(pk_ask 60 pk_wp "$awo" "$awp" core check-update --field=version --skip-plugins --skip-themes | head -n 1 | tr -cd '0-9A-Za-z.+-')
		case $awn in [0-9]*) ;; *) awn= ;; esac
		if awx=$(pk_ask 90 pk_wp "$awo" "$awp" plugin list --update=available --field=name --skip-plugins --skip-themes); then
			awpl=$(printf '%s' "$awx" | grep -c .)
		fi
		if awx=$(pk_ask 90 pk_wp "$awo" "$awp" theme list --update=available --field=name --skip-plugins --skip-themes); then
			awth=$(printf '%s' "$awx" | grep -c .)
		fi
		awname=$(pk_ask 60 pk_wp "$awo" "$awp" option get home --skip-plugins --skip-themes | head -n 1)
	fi
	pk_app_line wordpress "$awp" "$awv" "$awo" "$awn" "$awpl" "$awth" "$awnote" "$awname"
}

pk_app_nc() {
	anp=$1
	anv=$(pk_ncver "$anp")
	[ -n "$anv" ] && [ -f "$anp/config/config.php" ] || return 0
	ano=$(pk_owner "$anp/config/config.php")
	ann= anapps= annote=
	anname=$(pk_head "$anp/config/config.php" | grep "'overwrite.cli.url'" | head -n 1 | awk -F"'" '{ print $4 }')
	if [ -z "$ano" ] || [ "$ano" = root ]; then
		annote=root
	elif ! pk_nc_safe "$ano" "$anp"; then
		annote=unsafe
		anname= # config.php may belong to another installation
	elif pk_head "$anp/config/config.php" | grep -q "'maintenance' *=> *true"; then
		annote=maintenance
	elif ! have php; then
		annote=nophp
	elif anx=$(cd "$anp" && pk_ask 90 pk_as "$ano" php "$anp/occ" update:check); then
		ann=$(printf '%s\n' "$anx" | sed -n 's/^Nextcloud \([0-9][0-9.]*\) is available.*/\1/p' | head -n 1)
		anapps=$(printf '%s\n' "$anx" | grep -c '^Update for ')
	fi
	pk_app_line nextcloud "$anp" "$anv" "$ano" "$ann" "$anapps" - "$annote" "$anname"
}

pk_app_aio() {
	have docker || return 0
	docker inspect nextcloud-aio-mastercontainer >/dev/null 2>&1 || return 0
	aav=$(pk_aiover)
	aacf=$(pk_aiocat nextcloud-aio-mastercontainer cat /mnt/docker-aio-config/data/configuration.json)
	aanote=
	if printf '%s' "$aacf" | grep -Eq '"borg_backup_host_location" *: *"[^"]'; then aanote=backup; fi
	aaname=$(printf '%s' "$aacf" | sed -n 's/.*"domain" *: *"\([^"]*\)".*/\1/p' | head -n 1)
	pk_app_line aio - "$aav" - - - - "$aanote" "$aaname"
}

# pk_apps: the section @@apps (installations below pk_app_roots, at most 50 each). Asking them
# takes at most 5 minutes in total; after that only the version is reported.
pk_apps() {
	PK_WP=$(pk_wpcli)
	PK_END=$(($(date +%s) + 300))
	sec apps
	pk_app_roots | while read -r aroot; do
		if have timeout; then set -- timeout 60; else set --; fi
		"$@" find "$aroot" -maxdepth 6 \( -name wp-content -o -name 3rdparty -o -name node_modules -o -name .git -o -name 'updater-*' -o -name 'appdata_*' \
			-o -name files_trashbin -o -name files_versions -o -name Maildir -o -name .snapshot -o -name .cache \) -prune -o \
			\( -path '*/wp-includes/version.php' -o -name occ \) -type f -print 2>/dev/null | sort -u | head -n 50
	done | while read -r af; do
		case $af in *[!A-Za-z0-9._/@+-]*) continue ;; esac
		case $af in
		*/wp-includes/version.php) pk_app_wp "${af%/wp-includes/version.php}" ;;
		*/occ) pk_app_nc "${af%/occ}" ;;
		esac
	done
	PK_END=
	pk_app_aio
}

# Every script first releases what a killed one left locked.
pk_release_stale
