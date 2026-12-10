# PK95 Patch – reboot: restart the host in 5 seconds (the answer gets out first).
# PK95_GUARD=1 (automatic reboots): on Proxmox hosts check right now that no guests and no
# tasks run – the facts of the last scan may be minutes old.
PM=$(pk_manager)
if [ "$PK95_GUARD" = 1 ] && pk_is_proxmox; then
	facts=$(pk_pve)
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
