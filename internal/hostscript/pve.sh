# PK95 Patch – pve: Proxmox VE operations of the patch plan.
# PK95_ACTION migrate: PK95_MOVES "type:vmid:from:to …" (validated names) – one after the other.
# PK95_ACTION noout-set / noout-unset: the Ceph flag for the restart of a node.
PM=$(pk_manager)
if [ "$(pk_pve_product)" != pve ]; then
	sec error
	echo "Kein Proxmox VE auf dem Client."
	exit 3
fi
rc=0
case $PK95_ACTION in
migrate)
	sec moved
	for m in $PK95_MOVES; do
		t=${m%%:*}
		r=${m#*:}
		id=${r%%:*}
		r=${r#*:}
		pk_migrate "$t" "$id" "${r%%:*}" "${r#*:}"
	done
	;;
noout-set | noout-unset)
	sec ceph
	op=set
	[ "$PK95_ACTION" = noout-unset ] && op=unset
	if out=$(ceph osd $op noout 2>&1); then
		echo ok
		log "ceph osd $op noout"
	else
		echo failed
		log "$out"
		rc=1
	fi
	;;
esac
pk_pve
sec end
exit $rc
