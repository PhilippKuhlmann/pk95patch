# PK95 Patch – restart: restart the services in PK95_UNITS (systemd units, validated names),
# then report which services still run replaced code. Protected services are refused.
PM=$(pk_manager)
if ! have systemctl; then
	sec error
	echo "Kein systemd auf dem Client – Dienste bitte von Hand neu starten."
	exit 3
fi
sec restarted
# shellcheck disable=SC2086
pk_restart_units $PK95_UNITS
pk_restart
sec end
