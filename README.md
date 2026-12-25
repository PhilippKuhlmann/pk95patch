# PK95 Patch

Updates für Linux- und Windows-Clients an einer Stelle: sehen, was offen ist, nach festen Regeln im Wartungsfenster
installieren und nachweisen, was wann aktualisiert wurde. Läuft auf einem eigenen Server, ohne Cloud und ohne Konto.

Teil von PK95, mehr auf [pk95.de](https://pk95.de/produkte/patch/).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/uebersicht-dunkel.webp">
  <img alt="Übersicht: Zustand aller Clients, offene Updates, Sicherheitslücken und nächste Installation" src="docs/screenshots/uebersicht.webp">
</picture>

[Installation](#installation) · [Clients anbinden](#clients-anbinden) · [Aktualisieren](#pk95-patch-aktualisieren) ·
[Einstellungen](#einstellungen) · [Alle Funktionen](docs/funktionen.md)

## Was es kann

- **Updates überwachen** auf Debian, Ubuntu, Proxmox, Rocky, AlmaLinux, RHEL, Fedora, Windows 10/11 und Windows Server
- **Automatisch installieren** nach Richtlinien: nur Sicherheitsupdates oder alle, mit Wartungsfenstern, Sperrzeiten,
  Ausnahmen und Neustart nach Bedarf. Neue Clients werden erst einmal nur beobachtet.
- **Sicherheitslücken und Support-Ende** für PHP, Datenbanken, Webserver, OpenSSL, Proxmox, Browser und mehr
- **Paketverlauf je Client:** wann welches Paket aktualisiert wurde und ob PK95 Patch es war
- **Proxmox-Cluster** Knoten für Knoten aktualisieren, Gäste werden vorher verschoben
- **Docker-Compose-Dienste, WordPress und Nextcloud** aktualisieren
- **Benachrichtigungen** per E-Mail, Telegram, ntfy, Gotify oder Webhook und ein monatlicher Patch-Bericht als PDF

Jede Funktion mit ihren Regeln und Grenzen: [docs/funktionen.md](docs/funktionen.md).

## Einblicke

| | |
|---|---|
| **Clients** nach Standort, Richtlinie oder Zustand<br>![Liste der Clients](docs/screenshots/clients.webp) | **Paketverlauf** eines Clients<br>![Paketverlauf mit Herkunft der Änderungen](docs/screenshots/verlauf.webp) |
| **Wichtige Pakete** auf allen Clients<br>![Wichtige Pakete](docs/screenshots/pakete.webp) | **Sicherheitslücken**, die schlimmsten zuerst<br>![Sicherheitslücken](docs/screenshots/luecken.webp) |
| **Update-Richtlinien** mit Wartungsfenstern<br>![Update-Richtlinien](docs/screenshots/richtlinien.webp) | **Wartungskalender** der nächsten Wochen<br>![Wartungskalender](docs/screenshots/kalender.webp) |

Die Bilder zeigen die Demo mit erfundenen Clients.

## Installation

Es gibt zwei Wege. Auf einem Linux-Server oder in einem LXC-Container lässt sich PK95 Patch später per Klick
aktualisieren, mit Docker über `docker compose pull`.

**Voraussetzungen:** x86-64 oder ARM64, ein freier Port (Standard 8445) und Internetzugang. Die Clients müssen den Server
per HTTPS erreichen. Ohne Docker braucht es eine Distribution mit systemd, zum Beispiel Debian 12 oder 13.

### Linux-Server oder LXC-Container

Als root:

```bash
curl -fsSL https://github.com/PhilippKuhlmann/pk95patch/releases/latest/download/install.sh | sh
```

Das Skript lädt das Programm, dieses holt und prüft die signierten Dateien der Version, legt den Benutzer `pk95patch` und
den systemd-Dienst an und richtet Updates per Klick ein. Am Ende stehen Adresse und Einrichtungscode im Terminal.

Mit eigenem Port und fester Adresse:

```bash
curl -fsSL https://github.com/PhilippKuhlmann/pk95patch/releases/latest/download/install.sh | sh -s -- --listen :443 --url https://patch.example.de
```

| Was | Wo |
|---|---|
| Programm | `/usr/local/bin/pk95patch` |
| Einstellungen | `/etc/pk95patch/pk95patch.env`, danach `systemctl restart pk95patch` |
| Daten | `/var/lib/pk95patch` |
| Protokoll | `journalctl -u pk95patch` |

Die Wartungsfenster richten sich nach der Zeitzone des Servers (`timedatectl set-timezone Europe/Berlin`).

### Docker

```bash
curl -fsSLO https://raw.githubusercontent.com/PhilippKuhlmann/pk95patch/main/docker-compose.yml
```

```bash
docker compose up -d
```

```bash
docker compose logs pk95patch
```

Im Protokoll steht der Einrichtungscode. Zeitzone und Adresse stehen in der `docker-compose.yml`.

### Erster Start

1. `https://<server>:8445` öffnen. Das Zertifikat ist selbst erstellt, der Browser warnt deshalb einmal.
2. Einrichtungscode eingeben und das Konto anlegen.
3. Unter *Einstellungen* die Adresse prüfen, unter der die Clients den Server erreichen.
4. Unter *Agents & SSH* den ersten Client anbinden.

### Zertifikat und Reverse-Proxy

- **Eigenes Zertifikat:** `cert.pem` und `key.pem` ins Datenverzeichnis legen und neu starten. Beide müssen vorhanden sein und
  zusammengehören, sonst startet der Server nicht. Vertraut der Server dem Zertifikat nicht (z. B. interne CA), merken sich
  neue Agents genau dieses Zertifikat und verlieren nach dessen Erneuerung den Kontakt. Deshalb zuerst die CA auf Server und
  Clients hinterlegen, dann die Agents installieren.
- **Reverse-Proxy** (nginx, Caddy, Traefik …): mit `--proxy --url https://patch.example.de` installieren oder
  `PK95PATCH_NO_TLS=1` und `PK95PATCH_PUBLIC_URL` setzen. Der Proxy muss `X-Forwarded-Proto` und `X-Forwarded-For`
  mitgeben und auf Antworten mindestens 60 Sekunden warten, weil die Agents ihre Verbindung offen halten.

## Clients anbinden

**Mit Agent (empfohlen).** Unter *Agents & SSH* steht ein fertiger Befehl, für Linux als root und für Windows in einer
PowerShell als Administrator. Der Agent meldet sich selbst per HTTPS beim Server. Auf dem Client ist kein offener Port
nötig, auch hinter einer Firewall. Dort steht für beide Systeme auch der Befehl zum Deinstallieren.

**Per SSH, ohne Installation (nur Linux).** Den öffentlichen Schlüssel von dort beim Benutzer root hinterlegen, oder bei
einem Benutzer mit `sudo` ohne Passwort, und den Client unter *Clients* hinzufügen.

Neue Clients kommen in die Richtlinie „Standard“, die nur meldet. Installiert wird erst, wenn du sie unter
*Update-Richtlinien* einer Richtlinie mit Wartungsfenster zuordnest oder von Hand auf „Installieren“ klickst.

<details>
<summary>Agent: Befehle, Anmeldung und Selbstaktualisierung</summary>

```bash
PK95PATCH_KEY=SCHLÜSSEL pk95patch-agent install --server URL [--fingerprint SHA256]   # oder --key (sichtbar für alle Benutzer)
pk95patch-agent scan        # Prüfung lokal ausführen und anzeigen
pk95patch-agent check       # antwortet der Server, und kennt er diesen Client?
pk95patch-agent uninstall   # Windows: den Befehl von „Agents & SSH“ nehmen, er löscht auch das Programm
```

Dienst `pk95patch-agent` (systemd), Konfiguration `/etc/pk95patch-agent/agent.json`.

Agents verbinden sich nur über HTTPS (ohne HTTPS zeigt die Oberfläche keinen Installationsbefehl). Ein schon
angemeldeter Client bekommt nur mit seinen bisherigen Zugangsdaten neue – der Anmeldeschlüssel allein reicht nicht.
Fehlen sie (Agent entfernt und neu installiert): beim Client unter *Bearbeiten* den *Agent-Zugang zurücksetzen*, dann den
Installationsbefehl erneut ausführen. Abgelehnte Anmeldungen stehen in den Ereignissen.

Selbstaktualisierung (ab Agent 0.1.2, abschaltbar unter *Einstellungen*): Läuft ein Agent mit einer älteren Version
als der Server, bekommt er bei der nächsten Abfrage die signierte Beschreibung der neuen Version, lädt die passende Datei
über dieselbe abgesicherte Verbindung und installiert sie nur, wenn die Signatur zum eingebauten öffentlichen Schlüssel
passt, die Version neuer ist und die Prüfsumme für sein System stimmt. Startet sie (`version`), ersetzt er
`/usr/local/bin/pk95patch-agent` atomar und beendet sich; systemd startet die neue Version. Nie während eines Auftrags; nach einem Fehler erst nach
einer Stunde erneut. Agents vor 0.1.2 kennen das noch nicht und werden einmal mit dem Einzeiler neu installiert.

Selbst gebaute Versionen tragen keine Signatur. Agents nehmen sie nicht von selbst an: nach jeder Version den Einzeiler
erneut ausführen, oder mit eigenem Schlüssel bauen und signieren (`-ldflags "-X pk95patch/internal/selfupdate.Keys=…"`,
`pk95patch-release sign`; `release.json` und `release.json.sig` kommen in das Verzeichnis der Agents).

</details>

## PK95 Patch aktualisieren

*Einstellungen → Aktualisierung* zeigt neue Versionen und installiert sie per Klick. Gesucht wird alle 12 Stunden. Die
Agents ziehen danach von selbst nach. Startet die neue Version nicht, kommt die bisherige zurück.

Auf Wunsch geht das auch ohne Klick: *Neue Versionen automatisch installieren* einschalten und eine Uhrzeit wählen (nicht mit
Docker). Laufende Aufträge und Sperrzeiten für alle Richtlinien gehen vor.

Mit Docker:

```bash
docker compose pull && docker compose up -d
```

Wer den Dienst ohne das Installationsskript eingerichtet hat, schaltet die Updates per Klick einmalig als root frei:

```bash
pk95patch update-helper install
```

<details>
<summary>Wie das Update abgesichert ist</summary>

Der Webdienst darf sein eigenes Programm nicht ändern, er legt nur eine Anforderung ins Datenverzeichnis. Ein Helfer mit
Root-Rechten (`pk95patch-update.path` und `.service`) lädt die Version selbst, prüft Signatur, Prüfsummen und dass sie
neuer ist, macht einen Probelauf, tauscht Server und Agent-Dateien aus und startet den Dienst neu. Meldet sich die neue
Version nicht innerhalb von 90 Sekunden, holt er die bisherige zurück. Während Aufträge laufen, startet kein Update.

Die Datenbank von vorher liegt als `update/before-update.db` im Datenverzeichnis, das vorige Programm unter
`/var/lib/pk95patch-update/previous`. Programm und Ordner der Agent-Dateien müssen root gehören, ebenso die Ordner darüber.

Wird der Helfer mitten im Update beendet (z. B. Stromausfall), bringt er es beim nächsten Start zu Ende oder holt die
bisherige Version zurück. Installationen bis 0.1.43 brauchen dafür einmal `pk95patch update-helper install`.

</details>

## Sicherung

Gesichert werden muss nur das Datenverzeichnis: `/var/lib/pk95patch` oder das Volume `pk95patch-data`. Darin liegen
Datenbank, Zertifikat und der SSH-Schlüssel. Wer diese Dateien hat, kommt auf die Clients, also entsprechend schützen. Den
Dienst für die Kopie kurz anhalten oder den ganzen Container sichern.

## Einstellungen

Fast alles steht in der Oberfläche. Diese Umgebungsvariablen gelten beim Start:

| Variable | Standard | Bedeutung |
|---|---|---|
| `PK95PATCH_LISTEN` | `:8445` | Adresse und Port (HTTPS, mit `NO_TLS` HTTP) |
| `PK95PATCH_PUBLIC_URL` | | Adresse für die Agents, sonst die aus dem Browser |
| `PK95PATCH_NO_TLS` | | `1`: HTTP hinter einem Reverse-Proxy |
| `PK95PATCH_HTTP_REDIRECT` | | z. B. `:8080`: leitet HTTP auf HTTPS um (immer, auch mit `X-Forwarded-*`; ein Reverse-Proxy spricht den HTTPS-Port an) |
| `PK95PATCH_INSTANCE` | | Name der Installation, z. B. der Firma |
| `PK95PATCH_REGISTRIES` | | eigene Container-Registries im internen Netz, z. B. `registry.firma.lan:5000` (Komma-getrennt, HTTPS). Sonst fragt der Server nur öffentliche Adressen ab |
| `PK95PATCH_DATA_DIR` | `/data` | Datenverzeichnis |
| `PK95PATCH_AGENT_DIR` | `/opt/pk95patch/agents` | Ordner der Agent-Programme |
| `PK95_TRUSTED_PROXIES` | | Reverse-Proxys, deren `X-Forwarded-For` als Adresse des Besuchers gilt (Sperre nach Fehlversuchen), z. B. `192.0.2.10`; IPs oder CIDRs mit Komma. Leer: jeder Absender im privaten Netz gilt als Proxy, solange PK95 Patch selbst HTTP spricht |
| `PK95_DEMO` | | `1`: öffentliche [Demo](#demo), nur zum Ansehen. Die übrigen Einstellungen und das Datenverzeichnis bleiben dabei unbenutzt |
| `PK95PATCH_DEMO` | | `1`: Demo für die Entwicklung, mit erfundenen Clients und ohne Sperre |
| `TZ` | | Zeitzone der Wartungsfenster |

## Sicherheit und Datenschutz

- Der Server schickt den Agents nie Befehle, nur die Art des Auftrags und geprüfte Parameter. Ausgeführt werden die
  Skripte, die im Agent eingebaut sind.
- Agents sprechen nur HTTPS und prüfen ein selbst erstelltes Zertifikat anhand seines Fingerabdrucks. Neue
  Agent-Programme nehmen sie nur über eine so geprüfte HTTPS-Verbindung an, nie über HTTP (auch nicht von localhost).
- Clients gelten als nicht vertrauenswürdig: Was sie melden, ist in Länge und Anzahl begrenzt, jeder Agent hat ein
  Anfragelimit, und Cluster-Angaben eines Clients können den Proxmox-Patchplan nicht leichtsinniger machen.
- Anmeldung mit Passwort oder Passkey. Ohne Benutzung endet sie nach einer Stunde, spätestens nach 12 Stunden (einstellbar).
- Nach außen gehen Paketname, Version und Distribution (OSV.dev, endoflife.date), die Namen der Container-Images (an ihre
  Registry) und die Versionsnummer von PK95 Patch (GitHub). Das lässt sich unter *Einstellungen* abschalten.
  Benachrichtigungen gehen an die Dienste, die du einträgst.

## Demo

Zum Ausprobieren mit erfundenen Clients der Muster GmbH:

```bash
docker run --rm -p 8445:8445 -e PK95_DEMO=1 ghcr.io/philippkuhlmann/pk95patch:latest
```

Danach <http://localhost:8445> öffnen und als `demo` mit dem Passwort `pk95-demo-2026` anmelden.

- Alles lässt sich ansehen, auch der Patch-Bericht als PDF. Speichern, Ändern, Prüfungen und Installationen sind gesperrt,
  ebenso die Schnittstelle der Agents.
- Es gehen keine Verbindungen nach außen. Sicherheitslücken und Support-Enden stammen aus einer mitgelieferten Momentaufnahme
  von [OSV.dev](https://osv.dev) und [endoflife.date](https://endoflife.date).
- Die Daten entstehen bei jedem Start neu in einem temporären Ordner und verschwinden beim Beenden.

Die Demo spricht HTTP. Für einen öffentlichen Server gehört ein Reverse-Proxy mit HTTPS davor, dessen Adresse in
`PK95_TRUSTED_PROXIES` steht. Sonst teilen sich womöglich alle Besucher die Sperre nach Fehlversuchen.

## Entwicklung

Ein Go-Programm mit SQLite und eingebetteter Oberfläche ohne Build-Schritt. Nötig sind Go und für `make check` Node.

```bash
make demo
```

startet die Demo auf <http://127.0.0.1:18098>, der Einrichtungscode steht in `data/demo/setup-code`. `make test` führt die
Tests aus, `make check` die statischen Prüfungen und `make vuln` die Suche nach bekannten Lücken in Go und den Bibliotheken.
Die Go-Version für Builds steht in `go.mod` (`toolchain`). Aufbau und Konventionen: [CLAUDE.md](CLAUDE.md).

<details>
<summary>Eine Version veröffentlichen</summary>

```bash
make release VERSION=0.1.34 NOTES=notizen.md
```

baut und signiert nach `dist/release/`. Der Inhalt wird als GitHub-Release mit dem Tag `vX.Y.Z` veröffentlicht, das
Docker-Image baut GitHub Actions aus dem Tag; die signierten Agents holt es sich aus dem Release, das deshalb mit allen
Dateien zusammen mit dem Tag veröffentlicht sein muss. Der Ed25519-Schlüssel liegt nur auf dem Entwicklungsrechner
(`~/.config/pk95patch/release.key`), sein öffentlicher Teil steht in `internal/selfupdate` (`Keys`). Ohne den Schlüssel
nimmt keine Installation mehr Updates an, also gut sichern.

</details>

## Lizenz

PK95 Patch ist freie Software unter der [GNU Affero General Public License, Version 3](LICENSE)
(AGPL-3.0-only), Copyright © 2026 Philipp Kuhlmann. Du darfst es nutzen, ändern und weitergeben. Gibst du es weiter
oder bietest du eine geänderte Version über ein Netzwerk an, gehört der Quellcode unter derselben Lizenz dazu.
Mitgelieferte Bibliotheken, Schriften und Daten behalten ihre eigenen Lizenzen.

Schrift: [Space Grotesk](https://github.com/floriankarsten/space-grotesk) (SIL Open Font License,
[Text](web/OFL.txt)). CVSS-v4-Tabellen: FIRST (BSD-Lizenz, siehe `internal/vuln/cvss4.go`).
