# Funktionen im Einzelnen

Zurück zur [README](../README.md).

- **Clients anbinden – zwei Wege:**
  - **Agent** (`pk95patch-agent`, empfohlen): Einzeiler unter *Agents & SSH*, als root ausführen. Der Agent
    meldet sich per HTTPS beim Server (Long-Polling, keine offenen Ports auf dem Client, funktioniert hinter NAT),
    prüft das Server-Zertifikat per Fingerabdruck und führt **nur seine eingebauten Skripte** aus – der Server
    schickt Auftragsart und geprüfte Parameter, nie Shell-Code.
  - **SSH** (agentlos): PK95 Patch hat einen eigenen Ed25519-Schlüssel (Datei `ssh_ed25519` im Datenverzeichnis).
    Öffentlichen Schlüssel bei root hinterlegen (oder einem Benutzer mit `sudo` ohne Passwort). Host-Schlüssel
    werden beim ersten Kontakt gemerkt; ein geänderter Schlüssel wird abgelehnt, bis er zurückgesetzt wird.
  - *Agents & SSH* zeigt je eine Karte für Linux und Windows, jeweils mit dem Befehl zum Installieren und zum
    Deinstallieren. Beim Deinstallieren gehen Dienst, Programm und Zugangsdaten, unter Windows auch eigene Skripte; Windows
    Update installiert dann wieder selbst. Den Client danach in PK95 Patch entfernen.
- **Distributionen:** Debian, Ubuntu, Proxmox VE (apt) sowie Rocky, AlmaLinux, RHEL, Fedora (dnf/yum).
- **Updates überwachen:** Paketlisten aktualisieren, verfügbare Updates mit Version und Quelle,
  Sicherheitsupdates (apt: Security-Quellen; dnf: `updateinfo` mit RHSA/RLSA/ALSA und Schwere), Neustart nötig
  (`/var/run/reboot-required`, `needs-restarting -r`, neuerer Kernel), gesperrte Pakete (`apt-mark hold`,
  `versionlock`), nicht erreichbare Paketquellen, Hinweis auf parallel laufende Automatiken (unattended-upgrades, dnf-automatic).
- **Automatisch installieren über Update-Richtlinien:** Jeder Client gehört zu einer Richtlinie: *Nur melden*,
  *Sicherheitsupdates* oder *Alle Updates*; Wartungsfenster (Wochentage, Beginn, Dauer – auch über Mitternacht);
  Neustart *nie* oder *wenn erforderlich*; Ausschlüsse mit Mustern (`mysql-*`, `linux-image-*`); Updates
  zurückhalten, bis sie *n* Tage bekannt sind (installiert wird genau die abgewartete Version; eine seit der Prüfung
  erschienene neuere wartet auf den nächsten Lauf). Pro Fenster einmal: frische Prüfung, dann Installation, dann ggf.
  Neustart und erneute Prüfung. Neue Clients landen in „Standard“ (*Nur melden*). Endet eine Installation erst nach dem
  Wartungsfenster oder in einer Sperrzeit, folgt der Neustart im nächsten Fenster. Eine Meldung kommt auch, wenn ein
  Neustart nicht gereicht hat (z. B. startet der Client weiter mit einem älteren Kernel). Automatische Neustarts warten bis zu
  5 Minuten, solange dpkg oder rpm arbeitet, und werden zurückgestellt, wenn Proxmox nicht vollständig antwortet.
- **Neustart, der nicht kommt:** Lehnt Windows den Neustart ab, schlägt der Auftrag mit dem Grund fehl. Läuft ein Client
  25 Minuten nach dem ausgelösten Neustart weiter durch, meldet PK95 Patch „Neustart hat nicht stattgefunden“. In Containern
  zählt ein installierter Kernel nicht: dort läuft immer der Kernel des Hosts.
- **Lange Installationen:** Nach dem Zeitlimit (Updates 1 Stunde) bricht der Agent einen laufenden Paketmanager nicht ab.
  Der Auftrag läuft weiter und meldet „Dauert länger als 60 Minuten“, sein Ergebnis zählt auch danach. Meldet sich der Agent
  15 Minuten nicht mehr, gilt der Auftrag als fehlgeschlagen, spätestens nach 24 Stunden. Sperren, die nur für einen Lauf
  gelten, hebt die nächste Prüfung auf, wenn der Lauf nicht mehr dazu kam.
- **Unvollständige Prüfung:** Kann der Paketmanager die Updates nicht berechnen oder eine Paketquelle nicht laden, steht der
  Client mit dem Grund auf *Fehler*, nie auf *Aktuell*.
- **Von Hand:** prüfen, Sicherheits-/alle/ausgewählte Updates installieren, neu starten – einzeln oder für
  mehrere Clients auf einmal. apt behält lokale Konfigurationsdateien (`--force-confold`), installiert nur
  Upgrades (`install --only-upgrade`) und entfernt nie Pakete.
- **Zurückgehaltene Pakete:** Was apt zurückhält (neue Abhängigkeiten oder Entfernungen nötig), zeigt die Prüfung mit
  einer Vorschau von `apt full-upgrade` (was installiert, was entfernt würde). Per Klick als Full-Upgrade
  installierbar – entfernt werden dürfen nur die Pakete aus der Vorschau; will apt mehr entfernen, bricht der Client ab.
  Automatisch per Richtlinie („Alle Updates“ ohne Zurückhalten): *wenn nichts entfernt wird* oder *auch mit
  Entfernungen laut Vorschau* (höchstens 10, keine ausgeschlossenen). Ein Update, das eine Entfernung bräuchte,
  blockiert nie die anderen: Es wird zurückgestellt, der Rest installiert.
  Hält eine Paketsperre (`apt-mark hold`) Updates zurück, sagt der Hinweis das; die Sperre lässt sich auf der
  Client-Seite aufheben („Sperre aufheben“, danach wird neu geprüft).
- **Dienste neu starten:** Die Prüfung findet Dienste, die noch ersetzte Bibliotheken oder Programme nutzen
  (`/proc/*/maps` „(deleted)“ → systemd-Unit), z. B. nginx und PHP-FPM nach einem OpenSSL-Update. Neustart per Klick,
  nach einer Installation von Hand oder per Richtlinie. Geschützt und nie neu gestartet: dbus, Anmeldung, Netzwerk,
  VPN (Tailscale, WireGuard, OpenVPN …), Firewall, Docker/containerd/LXC, libvirt, Kubernetes,
  Proxmox-Cluster/HA, Ceph und der Agent selbst.
- **Paketverlauf je Client:** wann welches Paket installiert, aktualisiert oder entfernt wurde (alte → neue Version) und
  ob es PK95 Patch war oder jemand anderes – mit Befehl und Benutzer, soweit der Client sie protokolliert (dpkg- und
  apt-Protokoll, rpm-Datenbank, Windows-Update-Verlauf). Beim ersten Mal rückwirkend bis zu 400 Tage, aufbewahrt zwei Jahre.
- **Wichtige Pakete:** PHP, MySQL, MariaDB, PostgreSQL, Redis/Valkey, MongoDB, Nginx, Apache, Tomcat, HAProxy,
  OpenSSL, OpenSSH, sudo, glibc, systemd, Node.js, Python, Java, Docker, Podman, Postfix, Exim, Dovecot, BIND,
  Samba, Proxmox VE/PBS und der laufende Kernel – auf allen Clients mit Version, Update und Support-Ende.
- **Sicherheitslücken:** Abgleich der wichtigen Pakete mit [OSV.dev](https://osv.dev) (Debian Security
  Tracker, Ubuntu CVE Tracker, Rocky-/Alma-Advisories), Schwere nach CVSS v3 (sonst v4, jeweils der
  Grundwert; v4-Tabellen von FIRST, BSD-Lizenz in `internal/vuln/cvss4.go`), „behoben in“ je Distribution, eindeutig gezählt über alle Clients. Der Kernel wird über seine Sicherheitsupdates bewertet (OSV kennt über
  tausend Einträge pro Kernelversion). Antwortet OSV.dev nicht, bleiben die bekannten Lücken stehen, der Client gilt als nicht
  vollständig abgeglichen, und PK95 Patch versucht es alle 15 Minuten erneut. „Nicht abgeglichen“ heißt: Keine Lücke zu
  sehen beweist hier nichts. Das gilt auch für Pakete aus Hersteller-Repositories ohne Treffer.
  „Per Update behebbar“ ist eine Lücke nur, wenn der Client den Fix auch bekommen kann (Debian und Ubuntu): Steckt ein Paket in
  keiner Paketquelle mehr, meist als Rest eines früheren Systems, steht es als „Altpaket“ mit einem Hinweis auf der
  Client-Seite. Ist gar keine Quelle für Sicherheitsupdates eingerichtet, gilt der Client als Fehler statt als aktuell, mit Meldung.
- **Support-Ende:** über [endoflife.date](https://endoflife.date) für Betriebssystem und Software. Pakete aus dem
  Archiv der Distribution gelten als unterstützt, solange die Distributionsversion es ist (Backports von
  Sicherheitsfixes); bei Fremdquellen (deb.sury.org, nginx.org, MySQL-/MariaDB-/Docker-/PGDG-Repositories, PPAs,
  Remi) zählt das Upstream-Ende.
- **Proxmox VE / Backup Server:** erkannt (Version, Cluster, Quorum, laufende VMs/CTs, Ceph). „Alle Updates“ läuft
  dort als `apt-get dist-upgrade`, wie Proxmox es vorschreibt – bricht aber ab, wenn dabei Proxmox-Pakete
  (`proxmox-ve`, `pve-manager`, `qemu-server` …) entfernt würden; Ausschlüsse werden währenddessen per `apt-mark hold`
  gesperrt. Automatische Neustarts von PVE-Knoten nur, wenn die Richtlinie es erlaubt, keine Gäste laufen, der
  Cluster Quorum hat und kein anderer Knoten des Clusters gerade neu startet (also einer nach dem anderen);
  Ceph-Knoten nie. Proxmox Backup Server: Neustart nur, wenn keine Aufgabe läuft (Sicherung, Restore, Verify,
  Sync, Prune, Garbage Collection); auf PVE-Knoten zählen laufende Aufgaben (z. B. vzdump) ebenso. Automatische
  Neustarts prüfen das direkt vor dem Neustart noch einmal auf dem Client selbst und brechen sonst ab. Hinweise bei Enterprise-Repo ohne Abo (401) und bei „Nur Sicherheitsupdates“ (Proxmox-Pakete
  haben keine Security-Quelle).
- **Windows-PCs und -Server** (Windows 10/11, Server 2016+; nur per Agent): Einzeiler für eine Administrator-PowerShell
  (*Agents & SSH*), der Agent läuft als Dienst und stellt Windows Update auf „nur herunterladen“. Prüfung: offene Windows-
  Updates mit KB-Nummer und Schwere (Sicherheit, kumulativ, .NET, Defender-Signaturen), Treiber, Feature-Upgrades und
  Programme über winget. Richtlinien installieren Sicherheits- bzw. alle Updates; Treiber und winget-Programme nur,
  wenn die Richtlinie es erlaubt (Schalter *Treiber*, *winget*), Feature-Upgrades nur per Auswahl. Support-Ende von
  Windows 10/11 (je Version, z. B. 22H2/24H2, Home/Pro vs. Enterprise/Education) und Windows Server über
  endoflife.date; Programme (Chrome, Firefox, 7-Zip, Office, Java, Veeam …) mit Lücken und Support-Ende. Neustart mit Meldung und Countdown für angemeldete Benutzer (PC: 15 Minuten im
  Wartungsfenster, 5 Minuten von Hand; Server: 1 Minute).
- **Docker-Container** (*Container*, Reiter auf der Client-Seite): Prüfungen melden die Container (Image, Stand,
  Compose-Projekt/-Dienst). PK95 Patch fragt die Registry (Docker Hub, ghcr.io, quay.io …, anonym per HEAD, 6 h
  zwischengespeichert, nur bei erlaubten Online-Abfragen) nach dem aktuellen Digest des Tags und zeigt Container mit
  neuerem Image, dazu von welcher auf welche Version das Update führt. Die Version nennt das Image selbst (Label oder
  Variable wie `NGINX_VERSION`); fehlt sie, steht dort das Baudatum. Die des neuen Images liest PK95 Patch einmal je Image
  aus der Registry, die des installierten meldet der Client bei jeder Prüfung. Compose-Dienste lassen sich per Auswahl aktualisieren (`docker compose pull` + `up -d --no-deps`, danach
  Prüfung, ob der Container läuft) – nur wenn Projektverzeichnis (samt aller übergeordneten Ordner), Compose-Dateien und
  `.env` root oder einem Mitglied der Gruppe `docker` gehören und für niemanden sonst beschreibbar sind, denn
  `docker compose` läuft als root; mit `docker run` gestartete werden nur angezeigt („Nur von Hand“, mit Anleitung) und zählen nicht als offene Updates. Private Registries und lokal
  gebaute Images: „nicht prüfbar“. Antwortet eine Registry nicht, wird sie 10 Minuten ausgelassen; je Client dauert die
  Abfrage höchstens 2 Minuten.
- **Update-Sperren** (*Update-Sperren*, Schloss in der Update-Liste und im Verlauf): ein Update sperren – ein Paket oder Muster
  (`php8.4-*`), eine Version (`8.4.24` sperrt alle Builds davon, nicht 8.4.25) oder alle Versionen; für alle Clients,
  eine Richtlinie oder einen Client; optional mit Ablaufdatum. Gesperrte Updates installiert PK95 Patch weder per
  Richtlinie noch von Hand noch im Patchplan, auch nicht als Abhängigkeit (für den Lauf per `apt-mark hold`
  festgehalten). Freigeben per Klick.
  Stellt sich ein Update erst nach der Installation als schlecht heraus, lässt es sich im *Verlauf* des Clients oder im
  Auftrag sperren, vorgeschlagen für alle Clients, wählbar je Richtlinie. Wo es schon installiert ist, bleibt es; weitere
  Clients bekommen es nicht mehr, auch nicht durch Aufträge, die noch warten. Bei Windows geht das im Verlauf für
  Updates mit KB-Nummer, für Programme in der Update-Liste.
- **Sperrzeiten**: Zeiträume ohne automatische Installation und Neustarts (alle Richtlinien oder eine). Prüfungen
  laufen weiter; das nächste Wartungsfenster wird hinter die Sperrzeit gelegt. Wartende Aufträge der betroffenen Richtlinien
  werden beim Eintragen zurückgezogen; laufende enden normal, starten den Client aber nicht mehr neu.
- **Eigene Skripte vor/nach Updates**: Skripte auf dem Client unter `/etc/pk95patch/hooks/pre-upgrade.d/`,
  `post-upgrade.d/`, `pre-reboot.d/` (Windows: `C:\ProgramData\PK95Patch\hooks\…\*.ps1|.cmd|.bat`) laufen bei jeder
  Installation bzw. jedem Neustart – nach Namen, je höchstens 10 Minuten, nur wenn root gehört und nicht für andere
  beschreibbar (Windows: nur für Administratoren änderbar). Ein fehlgeschlagenes Vorher-Skript bricht ab; Fehler
  eines Nachher-Skripts stehen im Auftrag und lösen eine Benachrichtigung aus. Umgebung `PK95_PHASE`,
  `PK95_PACKAGES`, `PK95_RESULT`. PK95 Patch schickt nie Befehle – die Client-Seite zeigt nur, welche Skripte es gibt.
- **Docker per Richtlinie**: Richtlinien aktualisieren Compose-Dienste mit neuerem Image automatisch – in einem eigenen
  Zeitfenster (Wochentage, Beginn, Dauer; unabhängig vom Paket-Modus, auch bei „Nur melden“) oder im Paket-Fenster nach
  den Updates; einmal pro Fenster, Ausnahmen mit `docker:projekt/dienst` oder `docker:image*`. Eigene Docker-Fenster
  stehen im Wartungskalender.
- **Web-Anwendungen** (Reiter *Anwendungen* auf der Client-Seite, oben auf *Container*): Prüfungen finden WordPress
  und Nextcloud unter `/var/www`, `/srv`, `/home`, `/usr/share/nginx`, `/opt` (bis 6 Ebenen tief) und Nextcloud
  All-in-One (Mastercontainer). Neue Versionen meldet die Anwendung selbst (WP-CLI, `occ update:check`), sonst
  endoflife.date; bei AIO zählen die Images seiner Container. Aktualisieren (von Hand, Umfang „nur die Anwendung“ oder
  „mit Plugins, Themes bzw. Apps“) läuft immer als Eigentümer der Dateien, nie als root (Dateien von root: nicht
  möglich) und nur, wenn niemand sonst den Code ändern kann: Das Verzeichnis, alle übergeordneten Ordner und alles
  darin (Plugins, Themes, Apps; Uploads und Nextcloud-Daten ausgenommen) müssen root oder dem Eigentümer gehören und
  dürfen nur für ihn bzw. seine Gruppe beschreibbar sein – sonst zeigt PK95 Patch die Anwendung nur an. Eine
  Aktualisierung darf insgesamt 40 Minuten (WordPress) bzw. 90 Minuten (Nextcloud) dauern. WordPress mit WP-CLI nach einer Datenbank-Sicherung (`/var/backups/pk95patch/wordpress`, die letzten drei;
  fehlt WP-CLI, wird es von wp-cli.org geladen und gegen die veröffentlichte SHA-512 geprüft), Nextcloud mit dem
  eigenen Updater (`updater.phar --no-interaction`, danach `occ status`), AIO über `daily-backup.sh` im Mastercontainer
  (`AUTOMATIC_UPDATES`, wahlweise mit seiner Borg-Sicherung; danach Prüfung, ob der Nextcloud-Container läuft).
  Richtlinien aktualisieren sie auf Wunsch – getrennt von Paketen und Containern: nach den Paket-Updates im
  Wartungsfenster oder in einem eigenen Zeitfenster (auch bei „Nur melden“); Ausnahmen `app:wordpress`, `app:nextcloud`,
  `app:aio` oder `app:wordpress:/var/www/pfad`. Die AIO-Container sind keine Compose-Ziele.
- **Windows-Feature-Upgrade** (von Hand auf der PC-Seite, z. B. 11 24H2 → 25H2 oder 10 → 11): erst eine Prüfung
  (Platz, RAM, TPM 2.0, Secure Boot, die Kompatibilitäts-Einschätzung von Windows, ob Windows Update die Version
  anbietet), dann Zielversion per `TargetReleaseVersion` einstellen, Feature-Update installieren, Neustart mit
  Countdown. Ziel: die neueste H2-Version laut endoflife.date (sonst 25H2). Nicht für Windows Server.
- **Wartungskalender** (Menü *Wartungskalender*): die Wartungsfenster der nächsten 7/14/31 Tage je Richtlinie mit
  ihren Clients – für das nächste Fenster die Zahl der Updates (Stand letzte Prüfung) und was noch auf den
  Rollout-Ring wartet, erlaubte Neustarts, erledigte Fenster und Sperrzeiten (durchgestrichen, mit Grund).
- **Standorte**: freies Feld je Client (Bearbeiten oder Mehrfachauswahl in der Client-Liste); Filter und Gruppierung
  in der Client-Liste, Patch-Bericht je Standort. Kunden gibt es nicht: eine Installation gehört immer einem Kunden.
- **Client-Liste für viele Clients**: eine Zeile je Client, sortierbare Spalten, Gruppen nach Standort, Richtlinie,
  Zustand oder System mit Zustandsleiste, einzeln oder alle einklappbar; das Kästchen im Gruppenkopf wählt die Gruppe.
- **Rollout-Ringe**: eine Richtlinie „kommt nach“ einer anderen – sie installiert eine Version erst, wenn sie dort seit
  N Tagen erfolgreich installiert ist (Pakete, die es dort nicht gibt: N Tage nach Erscheinen) – genau diese Version,
  eine neuere wartet. Windows-Updates zählen nach ihrer KB-Nummer. Schlägt im früheren Ring eine Installation fehl, wartet der spätere.
- **Distributions-Upgrade** (Debian 11 → 12, 12 → 13; von Hand auf der Client-Seite): erst eine Prüfung, die nichts
  ändert (freier Platz, `dpkg --audit`, gesperrte Pakete, ob jede Paketquelle die neue Version anbietet – mit
  temporären Paketlisten getestet), dann das Upgrade: Paketquellen sichern (`/var/backups/pk95patch-release-…`),
  alte Version auf Stand bringen, Quellen umstellen (Fremdquellen ohne neue Version werden deaktiviert), `apt upgrade
  --without-new-pkgs`, `apt full-upgrade`, bei Bedarf Neustart. Bricht vor jeder Installation ab und stellt die Quellen
  zurück, wenn Paketlisten fehlen oder wichtige Pakete (openssh-server, systemd, sudo, Kernel …) entfernt würden. Der
  Server nimmt das Upgrade nur nach einer höchstens 24 Stunden alten Prüfung ohne Hindernisse an. Ubuntu (LTS → LTS,
  z. B. 22.04 → 24.04) über `do-release-upgrade` im nicht-interaktiven Modus, sobald Ubuntu das Upgrade anbietet
  (meist ab dem ersten Punkt-Release). Nicht für Proxmox-Server (pve8to9).
- **Proxmox-Patchplan** (Menü *Proxmox-Patchplan*): aktualisiert die Knoten eines Clusters oder einen Einzelknoten
  einen nach dem anderen – prüfen, full-upgrade, bei Ceph `noout` setzen, Gäste wegmigrieren (VMs live, Container
  mit kurzem Neustart, HA-Gäste über den HA-Manager, über `pvesh` vom Knoten selbst aus), neu starten (nur wenn
  nötig), warten bis Quorum und Ceph wieder gesund sind, Gäste zurückmigrieren, `noout` aufheben. Alternativ
  *ohne Verschieben*: Proxmox fährt die Gäste beim Neustart herunter und startet die mit „onboot“ wieder. Vorher
  eine Vorschau mit Reihenfolge, Migrationszielen und Hindernissen (Knoten melden verschiedene Knotenlisten, kein
  Quorum, Ceph nicht gesund, 2 Knoten ohne
  QDevice mit HA, zu wenige Knoten online). Bei jedem Problem hält der Plan an: fortsetzen, Schritt überspringen
  oder abbrechen. Knoten ohne Agent dienen nur als Ziel. Während ein Plan läuft, lässt die Richtlinie die Knoten in Ruhe.
  Unmittelbar vor jedem Neustart prüft der Plan Knoten, Quorum und Ceph noch einmal. Nach fünf zurückgestellten Neustarts
  eines Knotens hält er an. Abbrechen zieht einen wartenden Auftrag zurück.
- **Benachrichtigungen** (eigener Menüpunkt unter Einrichtung, Reiter *Kanäle*, *Was melden*, *Berichte*) per E-Mail,
  Telegram, ntfy, Gotify oder Webhook (Code aus PK95 Monitoring): Auslöser einzeln wählbar (fehlgeschlagene Installation, Client nicht erreichbar, Agent offline/wieder da, Neustart
  fehlgeschlagen oder zurückgestellt, neue kritische behebbare Lücke, Support-Ende, geänderter SSH-Host-Schlüssel,
  verpasste Frist …). Alles innerhalb von 30 Sekunden geht gebündelt als eine Nachricht raus. Dazu ein täglicher
  oder wöchentlicher Bericht (Vorschau unter *Benachrichtigungen → Berichte*). Telegram: „Chat-ID ermitteln“ nennt einen Code, den man
  dem Bot schickt (`/pk95 <code>`, bei Gruppen in die Gruppe) – nur Chats mit diesem Code werden angeboten. Gespeicherte
  Passwörter und Tokens bleiben nur für dasselbe Ziel erhalten: Wer SMTP-Server, -Benutzer, Webhook-Adresse oder -Art
  ändert, gibt sie neu ein. Gotify bekommt das Token im Header `X-Gotify-Key`.
  Meldungen nennen den Client im Titel; der JSON-Webhook hat dafür das Feld `client`. Weiterleitungen folgt der Webhook nicht:
  die endgültige Adresse eintragen. Nicht zustellbare Meldungen versucht PK95 Patch 24 Stunden lang erneut, je Kanal; Berichte
  werden am selben Tag bzw. im selben Monat nachgeholt. Nach einem Serverstart haben Agents 10 Minuten Zeit, sich zu
  melden, bevor „ohne Kontakt“ gemeldet wird.
- **Clients, die zeitweise aus sind** (*Einstellungen → Allgemein*, „Offline melden nach“): Ein Client mit Agent gilt nach
  10 Minuten ohne Kontakt als offline und bekommt keine neuen Aufträge. Als Fehler zählt er erst nach der eingestellten
  Zeit (Standard 60 Minuten, 10 Minuten bis 7 Tage), dann kommt auch die Meldung. Kommt er im Wartungsfenster zurück,
  holt die Richtlinie die Updates nach, sonst im nächsten Fenster. Bricht der Client mitten in der Installation weg, prüft
  PK95 Patch ihn nach der Rückkehr und wiederholt sie im selben Fenster einmal. Ein nur verpasstes Fenster steht als
  Ereignis im Protokoll, ohne Meldung. Container und Web-Anwendungen folgen nach einem Abbruch im nächsten Fenster.
- **Patch-Bericht als PDF** pro Monat: Installationen, aktualisierte Pakete je Client (vorher/nachher), Neustarts,
  Dienst-Neustarts, offene Punkte und der aktuelle Stand – zum Herunterladen (*Aufträge*) und auf Wunsch am 1. des
  Monats automatisch per Mail/Telegram.
- **Einstellungen** in Reitern: *Allgemein* (Name, Adresse für Agents, Prüfintervall, Verlauf, Agent-Updates, Abgleich),
  *Aktualisierung* (PK95 Patch selbst), *Anmeldung* (Passwort, Passkeys, Abmeldung), *System* (Version, Pfade, HTTPS,
  SSH-Schlüssel). Alte Links auf `/settings#update` führen zum Reiter *Aktualisierung*.
- **PK95 Patch automatisch aktualisieren** (*Einstellungen → Aktualisierung*, anfangs aus; nicht im Container): täglich ab der
  gewählten Uhrzeit (Standard 05:00), zwei Stunden lang. Vorher sieht der Server noch einmal nach der neuesten Version. Er
  wartet, solange ein Auftrag oder ein Proxmox-Patchplan läuft, und ruht in Sperrzeiten für alle Richtlinien. Jede Version
  versucht er nur einmal: Nach einem Fehlschlag geht es von Hand oder mit der nächsten Version weiter. Braucht die regelmäßige
  Suche nach neuen Versionen. Danach aktualisieren sich die Agents wie gewohnt.
- **Agent-Update auf Probe:** Der Agent behält die bisherige Version, bis die neue den Server erreicht hat und eine Minute
  läuft. Stürzt die neue dreimal ab, holt er die bisherige zurück, ebenso wenn die neue den Server 30 Minuten lang nicht
  erreicht, die bisherige aber schon. PK95 Patch meldet es mit dem Grund. Dieselbe Version versucht der Agent nach einem Tag
  noch einmal, eine neuere sofort. Das gilt für Updates, die ein Agent mit dieser Funktion ausführt.
- **Anmeldung mit Passkey** (*Einstellungen → Mein Konto*): Fingerabdruck, Gesicht oder Geräte-PIN statt Passwort, auch
  über einen Passwortmanager oder Sicherheitsschlüssel. Hinzufügen braucht das Passwort; Entfernen meldet alle anderen
  Geräte ab; das Passwort bleibt gültig. Voraussetzung: HTTPS mit gültigem Zertifikat und ein Name statt einer
  IP-Adresse. Ein Passkey gilt nur für die Adresse, unter der er angelegt wurde.
- **Automatische Abmeldung** (*Einstellungen → Mein Konto*): nach einer Zeit ohne Benutzung (15 Minuten bis 8 Stunden,
  Standard 1 Stunde) und spätestens nach einer Höchstdauer (8 Stunden bis 7 Tage, Standard 12 Stunden). Als Benutzung
  zählen Klicks, Tasten und Scrollen, nicht das Selbst-Aktualisieren der Seiten. Zwei Minuten vorher fragt die Oberfläche
  nach („Angemeldet bleiben“). Eine abgelaufene Anmeldung kommt auch nicht zurück, wenn der Browser später wieder
  geöffnet wird.
- **Protokoll der Anmeldung**: Fehlgeschlagene Anmeldungen und Passwortänderungen stehen mit Adresse in den Ereignissen
  (Fehlversuche je Adresse höchstens einmal pro Stunde, alle im Protokoll des Servers). Pro Stunde können sich 300 Clients
  je Adresse neu anmelden, insgesamt 1000.
- **Sammelaktionen** treffen nur Clients, die der aktuelle Filter zeigt; der Dialog nennt sie beim Namen. Beim
  Sammelneustart überspringt PK95 Patch Proxmox-Knoten, die gerade nicht neu starten dürfen, und nennt den Grund. Eine
  fehlgeschlagene Prüfung zählt unter „Fehler“, auch wenn Sicherheitsupdates offen sind.
- **Oberfläche** im PK95 Design, hell und dunkel, auch auf dem Handy (Tabellen werden zu Karten). Gelb heißt: Update offen
  oder Neustart nötig; Rot: Fehler, kritisch, ohne Support oder Löschen; Blau: läuft gerade. Dialoge schließen nur über
  *Abbrechen* oder das X, ungespeicherte Eingaben gehen nie ohne Rückfrage verloren. Bricht die Verbindung ab oder läuft
  die Anmeldung ab, bleibt Eingetipptes stehen. Unbekannte Adressen und andere Fehler haben eigene Seiten.
- **Paketsuche** über alle Clients (z. B. `xz-utils`, `log4j`), **Aufträge** mit Protokoll und geänderten Paketen,
  **Ereignisse**.
- **Öffentliche Demo** (`PK95_DEMO=1`): erfundene Clients mit gefülltem Verlauf, nur zum Ansehen. Die Zugangsdaten stehen auf
  der Anmeldeseite, ein Hinweis auf jeder Seite. Jede ändernde Anfrage, die Agent-Schnittstelle und Geheimnisse (Anmeldeschlüssel,
  SSH-Schlüssel, Passkeys) sind gesperrt („In der Demo nicht möglich.“). Keine Verbindung nach außen, Richtlinien installieren
  nichts, und die Sperre nach Fehlversuchen gilt nur je Adresse, nicht für das gemeinsame Konto.
- **Hinter einem Reverse-Proxy**: `PK95_TRUSTED_PROXIES` nennt die Proxys, deren `X-Forwarded-For` zählt. Es gilt der erste
  Eintrag von rechts, der kein Proxy ist; fehlt der Kopf oder ist er ungültig, zählt der direkte Absender.
