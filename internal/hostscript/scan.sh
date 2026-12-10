# PK95 Patch – scan: refresh the package lists, report installed and upgradable packages.
PM=$(pk_manager)
pk_facts
if [ "$PM" = none ]; then
	sec error
	echo "Kein unterstützter Paketmanager gefunden (apt oder dnf)."
	exit 3
fi
pk_refresh
pk_installed
pk_upgradable
pk_reboot
pk_restart
pk_docker
pk_apps
pk_auto
pk_pve
pk_hooklist
pk_pkglog
sec end
