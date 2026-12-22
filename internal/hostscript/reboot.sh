# PK95 Patch – reboot: restart the host in 5 seconds (the answer gets out first).
# PK95_GUARD=1 (automatic reboots): on Proxmox hosts check right now that no guests and no
# tasks run – the facts of the last scan may be minutes old – and on every host that no package
# manager is at work: a restart in the middle leaves half-installed packages.
PM=$(pk_manager)
if [ "$PK95_GUARD" = 1 ]; then
	i=0
	while pk_pkg_locked; do
		if [ $i -ge 30 ]; then
			sec error
			echo "Neustart zurückgestellt: auf dem Client installiert gerade ein anderer Vorgang Pakete (dpkg bzw. rpm ist gesperrt)."
			sec end
			exit 5
		fi
		[ $i -gt 0 ] || log "Auf dem Client werden gerade Pakete installiert – der Neustart wartet bis zu 5 Minuten."
		sleep "${PK95_TEST_WAIT:-10}"
		i=$((i + 1))
	done
fi
if [ "$PK95_GUARD" = 1 ] && pk_is_proxmox; then
	facts=$(pk_pve)
	if printf '%s\n' "$facts" | grep -qx 'unknown=yes'; then
		sec error
		echo "Neustart zurückgestellt: Proxmox antwortet nicht vollständig – ob Gäste oder Aufgaben laufen, ist unklar (Dienst pve-cluster prüfen)."
		printf '%s\n' "$facts"
		sec end
		exit 5
	fi
	busy=$(printf '%s\n' "$facts" | awk -F= '$1 == "vms" || $1 == "cts" || $1 == "tasks" { n += $2 } END { print n + 0 }')
	if [ "$busy" -gt 0 ]; then
		sec error
		echo "Neustart zurückgestellt: auf dem Client laufen gerade Gäste oder Proxmox-Aufgaben ($(printf '%s\n' "$facts" | grep -E '^(vms|cts|tasks)=' | tr '\n' ' '))."
		printf '%s\n' "$facts"
		sec end
		exit 5
	fi
fi
if ! pk_hooks pre-reboot; then
	sec error
	echo "Neustart abgebrochen: Vorher-Skript $PK95_HOOK_FAILED fehlgeschlagen."
	pk_hooklist
	sec end
	exit 6
fi
# for pk_kernel_tried: which kernel ran before this restart, and which one should come up
if [ -z "$(systemd-detect-virt -c 2>/dev/null | grep -v '^none$')" ]; then
	knew=$(pk_newest_kernel "$(uname -r)")
	[ -z "$knew" ] || pk_state_put kernel "$(pk_bootid) $(uname -r) $knew"
fi
sec reboot
if have systemctl; then cmd="systemctl reboot"; else cmd="shutdown -r now"; fi
if have setsid; then
	setsid nohup sh -c "sleep 5; $cmd" >/dev/null 2>&1 </dev/null &
else
	nohup sh -c "sleep 5; $cmd" >/dev/null 2>&1 </dev/null &
fi
echo scheduled
log "Neustart in 5 Sekunden ($cmd)."
sec end
