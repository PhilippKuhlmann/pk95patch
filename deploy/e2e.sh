#!/bin/sh
# End-to-end test on a throwaway Linux machine with systemd (CI): install, update with a click,
# take back a version that does not start. Never run it on a machine that is used for anything.
set -eu
[ "${PK95PATCH_E2E:-}" = throwaway ] && [ "$(id -u)" = 0 ] || { echo "only on a throwaway machine" >&2; exit 1; }
cd "$(dirname "$0")/.."
W="$(mktemp -d)"
chmod 755 "$W"
site="$W/site"
arch="$(go env GOARCH)"
pub="$(go run ./cmd/pk95patch-release keygen "$W/key")"
X="-X pk95patch/internal/selfupdate.Base=http://127.0.0.1:18777 -X pk95patch/internal/selfupdate.Keys=$pub"

# main.go of a version that answers "version" but does not serve
sed 's/^	cfg := app.Config{/	log.Fatal("broken on purpose")\n&/' main.go > "$W/broken.go"
printf '{"Replace":{"%s/main.go":"%s/broken.go"}}' "$PWD" "$W" > "$W/broken.json"
echo '{}' > "$W/plain.json"

publish() { # version overlay
	d="$site/download/v$1"
	mkdir -p "$d" "$site/latest"
	for a in amd64 arm64; do
		echo "placeholder" > "$d/pk95patch-linux-$a"
		echo "agent $1" > "$d/pk95patch-agent-linux-$a"
		echo "agent $1" > "$d/pk95patch-agent-windows-$a.exe"
	done
	rm "$d/pk95patch-linux-$arch" # go build replaces only programs
	CGO_ENABLED=0 go build -overlay "$W/$2.json" -ldflags "$X -X main.version=$1" -o "$d/pk95patch-linux-$arch" .
	go run -ldflags "$X" ./cmd/pk95patch-release sign -version "$1" -key "$W/key" "$d"
	ln -sfn "../download/v$1" "$site/latest/download"
}
die() { echo "FAILED: $*" >&2; journalctl -u pk95patch -u pk95patch-update --no-pager | tail -60 >&2; exit 1; }
api() { curl -fsSk -b "$W/jar" -c "$W/jar" -H 'X-PK95: 1' -H 'Content-Type: application/json' "$@"; }
B=https://127.0.0.1:8445
phase() { # wait for the phase $1 with the running version $2
	i=0
	while [ $i -lt 150 ]; do
		u="$(api "$B/api/update" 2>/dev/null || true)"
		case "$u" in *"\"current\":\"$2\""*"\"phase\":\"$1\""*) return 0 ;; esac
		i=$((i + 1)); sleep 1
	done
	die "no $1 with $2: $u"
}
is() { [ "$2" = "$3" ] || die "$1: $2, want $3"; }

publish 0.2.0 plain
python3 -m http.server 18777 --bind 127.0.0.1 --directory "$site" >/dev/null 2>&1 &
trap 'kill %1 2>/dev/null || true' EXIT
sleep 1

echo "== refuse a directory others can write to"
chmod 777 /usr/local/bin
PK95PATCH_RELEASES=http://127.0.0.1:18777 sh deploy/install.sh && die "installed into a writable directory"
[ ! -e /etc/systemd/system/pk95patch.service ] && [ ! -e /usr/local/bin/pk95patch ] || die "something was left behind"
chown root:root /usr/local /usr/local/bin /opt
chmod 755 /usr/local /usr/local/bin /opt

echo "== install"
PK95PATCH_RELEASES=http://127.0.0.1:18777 sh deploy/install.sh
systemctl is-active pk95patch pk95patch-update.path
is "user" "$(ps -o user= -p "$(systemctl show -p MainPID --value pk95patch)" | tr -d ' ')" pk95patch
is "data directory" "$(stat -c '%U %a' /var/lib/pk95patch)" "pk95patch 700"
is "program" "$(stat -c '%U %a' /usr/local/bin/pk95patch)" "root 755"
PK95PATCH_RELEASES=http://127.0.0.1:18777 sh deploy/install.sh && die "installed twice"
api -d "{\"code\":\"$(cat /var/lib/pk95patch/setup-code)\",\"username\":\"admin\",\"password\":\"$(head -c 18 /dev/urandom | base64)\"}" "$B/api/setup" >/dev/null

echo "== update"
publish 0.2.1 plain
api -X POST "$B/api/update/check" | grep -q '"can_install":true' || die "0.2.1 not offered"
api -X POST "$B/api/update/install" >/dev/null
phase done 0.2.1
is "program" "$(/usr/local/bin/pk95patch version | cut -d' ' -f2)" 0.2.1
is "agents" "$(cat /opt/pk95patch/agents/pk95patch-agent-linux-amd64)" "agent 0.2.1"
cmp "$site/download/v0.2.1/release.json" /opt/pk95patch/agents/release.json || die "the agents get no signed description"
cmp "$site/download/v0.2.1/release.json.sig" /opt/pk95patch/agents/release.json.sig || die "the agents get no signature"

echo "== a version that does not start"
publish 0.2.2 broken
api -X POST "$B/api/update/check" >/dev/null
api -X POST "$B/api/update/install" >/dev/null
phase failed 0.2.1
is "program" "$(/usr/local/bin/pk95patch version | cut -d' ' -f2)" 0.2.1
is "agents" "$(cat /opt/pk95patch/agents/pk95patch-agent-linux-amd64)" "agent 0.2.1"
cmp "$site/download/v0.2.1/release.json" /opt/pk95patch/agents/release.json || die "description of the wrong version"
systemctl is-active pk95patch pk95patch-update.path
[ ! -e /var/lib/pk95patch/update/request.json ] || die "the request is still there"

echo "== remove the helper"
/usr/local/bin/pk95patch update-helper uninstall
[ ! -e /etc/systemd/system/pk95patch-update.path ] || die "unit left"
echo "OK"
