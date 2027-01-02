# PK95 Patch

Update management for Linux servers (apt, dnf/yum): monitor updates, install them by policy (maintenance
windows), and show important software (PHP, MySQL, Nginx, Apache, …) with vulnerabilities (OSV.dev) and end of
life (endoflife.date). Single Go binary, SQLite, embedded vanilla-JS SPA in the PK95 Design
(`~/code/pk95design`). Hosts are reached by the agent (`cmd/pk95patch-agent`, HTTPS long poll) or over SSH.
Installation and env: `README.md`; every feature with its rules: `docs/funktionen.md` (keep both current). Shared types: `internal/model` (read it first – it is the contract).

- Run tests: `go test -race ./...`; all static checks: `make check` (vet incl. GOOS=linux, gofmt, `node --check`, `sh -n`).
  Known vulnerabilities: `make vuln` (govulncheck; part of CI and `make release`). `toolchain` in `go.mod` is the minimum Go for
  releases – raise it (and the digest in `Dockerfile`) when Go publishes security fixes.
- Demo UI: `.claude/launch.json` → `demo` (port 18098, simulated hosts in `internal/fake`); login in `data/demo/test-login`.
- Public demo: `.claude/launch.json` → `public-demo` (port 18644), see "Public demo" below.
- Agent cross-build: `make agents` → `dist/agents/` (linux amd64/arm64, CGO-free).
- Code is English (identifiers, comments, routes, JSON keys, logs); only user-facing texts are German.
- One installation = one customer (it runs at the customer; data may later go to a central PK95 Core). Never add a
  customer dimension inside the app – group by site, policy, state or OS instead.
- User-facing name for a managed host is „Client“ / „Clients“ (servers, PCs, VMs, containers); „Server“ only for the
  PK95 Patch server itself and product names (Windows Server, Proxmox Backup Server, SMTP-Server).
- Mutating UI requests need the header `X-PK95: 1` (CSRF guard); `web/app.js` sets it in `api()`.

## Layout

| Path | Content |
|---|---|
| `internal/hostscript` | the shell scripts run on the hosts (`lib.sh` + `scan.sh`/`upgrade.sh`/`reboot.sh`), `Build` (validated params as shell vars), `Validate`, `Parse` of the `@@section` output. Same scripts for SSH and agent. |
| `internal/sshx` | SSH runner (`sh -s` / `sudo -n sh -s`), server key `ssh_ed25519`, host key trust on first use |
| `internal/agent`, `cmd/pk95patch-agent` | agent: register, long poll `/agent/v1/poll`, run built-in scripts, post `/agent/v1/result`; systemd unit |
| `internal/agentdist` | agent binaries catalog (SHA-256), `install.sh` template, one-liner |
| `internal/vuln` | software catalog + detection (`Detect`, vendor vs. distro package), OSV client + `Assess`, CVSS v3 and v4 base scores (`cvss4.go`; v4 counts only without v3), endoflife.date client, `Judge`, `ViaDistro` |
| `internal/core` | hosts, groups (policies), jobs (`Enqueue`, `Complete`, agent claim/wait), scheduler + windows (`scheduler.go`), risk worker (`risk.go`), UI views (`views.go`) |
| `internal/store` | SQLite: settings, objects (host, group, state, risk), users/sessions, events, jobs, agent tokens, cache |
| `internal/api` | HTTP: session auth, UI API, agent endpoints, static files |
| `internal/report` | patch report as PDF (`Render`; own minimal PDF writer `pdf.go`: Helvetica, WinAnsi, tables) |
| `internal/selfupdate`, `cmd/pk95patch-release` | signed releases, root update helper, `pk95patch install` (`bootstrap.go`); signing tool |
| `deploy/` | `install.sh` (release asset), `e2e.sh` (install, update, rollback with real systemd; CI only, throwaway machine) |
| `internal/fake` | demo runner (simulated Debian/Ubuntu/Rocky/Proxmox hosts producing real script output) |
| `web/` | SPA without a build step: `helpers.js`, `app.js` (API, sign-in, frame, routing), `common.js` (labels, client and job dialogs), one file per topic (`overview`, `hosts`, `host`, `software`, `activity`, `proxmox`, `policies`, `settings`), `patch.css` (own rules) |
| `web/ui/` | PK95 Design package: tokens, components, icons, fonts, logo, login drawings. Unchanged copy of `~/code/pk95design/ui` (only this app's logo and drawings) – never edit it here |

## Rules

- Never send shell code to agents: new job parameters must be validated in `hostscript.Validate` (agents call it too).
- Jobs: `Complete` ends the job first (`FinishJob`) and applies side effects only if that succeeded (repeated or
  late deliveries change nothing). Jobs have a deadline: policy jobs end with their window, reboots after 15 min,
  others after 24 h (`failStale`). An agent that polls is idle: `reclaim` requeues jobs handed out < 60 s ago,
  confirms reboots and fails the rest; only the newest poll per host waits.
- Installed packages live in their own object (`pkgs`, read via `c.packages`), not in the host state – the lists
  poll `Rows()` often. Risk objects are cached in memory (`c.risks`, written via `putRisk`).
- Host scripts: the body is wrapped in `{ … } </dev/null` (children must not read the script from stdin); package
  managers run via `pk_run` (output to a file, no SIGHUP/SIGPIPE); apt installs with `--no-remove` and restores
  automatic marks; dnf passes excludes as `-x`; `set -f` only around the pattern loop.
- Host script output: sections `@@name`; human log on stderr. Tab-separated fields must never be empty when the
  shell reads them back (`read` merges tabs) – use `-` as placeholder (see `pk_upgradable`).
- apt upgrades: `install --only-upgrade <list>` with `--force-confdef --force-confold`, never `dist-upgrade`/autoremove.
- OSV: the kernel is not queried (>1000 records per version). Distribution packages follow the OS release's
  support (`vuln.ViaDistro`); only vendor packages (`vuln.IsVendor`) and products (Proxmox) use upstream EOL.
- Shared with PK95 Monitoring, keep in sync: `web/helpers.js` (formatting, blocks, dialogs, forms; nothing in it may know
  this app), `internal/api/password.go`, `internal/app/cert.go`, session/setup code in `internal/api/api.go`.
- UI: classes `pk-*` come from PK95 Design, own ones are `pa-*`/`mo-*` with a rule in `web/patch.css`; colours only as
  `var(--pk-…)`. A missing block goes into PK95 Design first, then here. `web/design_test.go` checks classes and colours and that
  `index.html` loads every file with `?v=0` (`pages.go` puts in the hash). A new file also belongs into `web/embed.go`, a
  new page into `PAGES`/`NAV` (`app.js`) and `pagePath` (`internal/api/pages.go`). Live refreshes draw through `redraw`/`every`.
- Input out of range is refused with an error at its field (`Save…` returns the errors, `fieldErrs` → 422), never replaced
  silently; defaults only repair what an old or damaged database holds (`normSettings`).
- Proxmox: `pk_pve` reports product/cluster/quorum/guests; mode "all" on Proxmox is a guarded `dist-upgrade`
  (refused when it would remove Proxmox packages). Reboots of PVE nodes go through `core.RebootHold`
  (`internal/core/proxmox.go`): policy opt-in `reboot_pve` (PVE and PBS), no guests, no running Proxmox tasks
  (`tasks`, consoles excluded), quorum, one node per cluster at a time. Automatic reboots carry `guard` – reboot.sh
  re-checks guests/tasks on the host and refuses ("Neustart zurückgestellt", job canceled, rescan first).
- Agent self-update: the poll answer carries `update` (version, path, sha256) when the agent runs another version
  (`api.agentUpdate`; never for "dev" builds); the agent installs it only when idle (`Agent.SelfUpdate`) and exits
  with `ErrRestart`, systemd restarts it. Setting `no_agent_update` switches it off. The host scripts are compiled
  into the agent: script changes reach agents only with a new version number.
- Download errors: `pk_apt_retry` re-runs apt (after `apt-get update`) twice, 2 min apart, when the last log
  (`pk_lastlog`, kept until the next `pk_run`) shows a fetch error – apt downloads before it installs, so nothing
  changed. The job summary then names the source (`fetchFailure`).
- Live log: `pk_run` passes the package manager's output on while it grows; the agent posts the stderr so far every
  4 s (`/agent/v1/progress`, `livelog.Buf`), SSH and demo jobs store it via `storeProgress`; `SetJobOutput` only
  touches running jobs, `Complete` writes the final log. The server page shows the running job with its log tail.
- Notifications: `internal/notify` is copied from PK95 Monitoring (keep in sync). `core.Alert(kind, …)` writes the
  event and queues a notification when the kind is wanted (`AlertKinds`, `Settings.Notify.Kinds`); `alertLoop` flushes
  every 30 s (several → one combined message) and sends the report (`Digest`). Notify secrets are only changed via
  `SaveNotify`; `SaveSettings` keeps them.
- Kept-back packages: scans add `@@fullplan` (simulated dist-upgrade) when apt holds packages back; mode `full`
  runs dist-upgrade and refuses removals outside `JobParams.Remove` (the preview the user confirmed). Policies may
  do it automatically (`Group.FullUpgrade` safe/remove, `PolicyParams`); their jobs carry `Fallback` (install the rest
  without removals instead of failing). Plain apt upgrades first simulate the list (`pk_apt_sim`) and set aside
  updates that need a removal (`@@skipped`) – one such update must never block the others.
- Service restarts: `pk_restart` (`@@restart`, `unit\tprotected`) from `/proc/*/maps` "(deleted)" + cgroup;
  `pk_protected` in lib.sh is the only list of protected units (the script refuses them). Job kind `restart`
  (`Units`, validated by `hostscript.ValidUnit`); upgrades with `Restart` (policy `restart_services`) restart the
  unprotected ones afterwards (`@@restarted`).
- Patch report: `core.ReportData` / `ReportPDF` / `ReportMessage`; jobs via `store.JobsCreated` (with changes –
  `Jobs()` never loads them). Monthly mail on the 1st at `DigestHour` (`Notify.Report`, `maybeReport`).
- Proxmox patch plan (`internal/core/pveplan.go`, object `pveplan`): `PlanPreview` (topology, moves, blockers),
  `StartPlan`, `AdvancePlans` (scheduler tick + after jobs of plan hosts; `planMu`), steps scan → upgrade → noout →
  evacuate → reboot → back → return → unnoout. Job kind `pve` (`Action` migrate/noout-set/noout-unset, `Moves`
  "type:vmid:from:to", validated by `hostscript.ValidMove`; `pk_migrate` uses `pvesh`/`ha-manager` from the patched
  node). The plan waits until the host state has the job's results (`caught`: `InvJob`, `PVEJob`). Scans report
  `node`, `qdevice`, `ha`, `replication`, `ceph_health` and the sections `@@pvenodes`, `@@guests`. Plan hosts are
  skipped by the scheduler/policy (`planHost`); `RebootHold` holds while a plan of the cluster is open.
- Debian major upgrade (`release.sh`, `internal/core/release.go`): job kinds `release-check` (read-only) and `release`
  (`From`/`To` validated against `hostscript.ReleaseNext`, `Disable` = source file base names). The server builds the
  parameters itself (`ReleaseCheckParams`, `ReleaseParams`: fresh check < 24 h, no blockers, all failing third-party
  sources disabled). release.sh restores the sources when lists fail or vital packages would go; it reports the OS
  facts only at the end (sections with the same name would merge). Tests override `/etc` via `PK95_TEST_ETC`;
  the source rewrite is portable sed (no `-i`, no `\b`).
- Update blocks (`blocks.go`, object `block`): `PolicyParams`/`policyRun`, `BlockParams` (manual) and the patch plan
  pass them as `JobParams.Block` ("pattern@version"); `pk_blocked` in lib.sh skips them and holds them for the run
  (`pk_tmphold`, released by the EXIT trap too). `hostscript.BlockMatches` = the same version rule in Go.
  `currentBlocks` renews the blocks of a waiting upgrade job when it is handed out. Installed versions are blocked from the
  history and the job dialog (`InstalledBlock`, `JobView`; `blockVersion`/`canBlock` in `web/activity.js`: Windows only by KB).
- Clients that are off for a while: `agentSilent` (10 min) decides who gets jobs, `Settings.OfflineAfter` when it is a problem
  (`HostRow.Away` until then: no message, not in `failing`/`isDown`). A policy installation lost with its client is repeated once per
  window after a newer scan (`retryLost`, `LostJob`/`LostWindow`); a job never fetched is canceled quietly (`missedWindow`).
- Freeze periods (`freeze.go`, object `freeze`, cached in `c.freezes`): `policy` does nothing while frozen;
  `nextRunFree` moves the next window behind it. Rollout rings (`ring.go`): `Group.After/AfterDays`, `policyRun`
  restricts the run to versions proven in the earlier ring (`ringOf`, from job changes; cached a minute).
- Docker (`docker.go`, `internal/registry`): scans report `@@docker` ("name|image|id|state|project|service|digests|facts");
  `Assess` asks `c.Registry` for the tag's digest (cache `reg:<image>`, 6 h; the demo runner is the registry) and
  stores `Risk.Docker`; `containerViews` compares with the local repo digests. Job `docker` (`Targets`
  "project/service", validated + checked against the last scan by `DockerParams`); docker.sh reads the project
  directory and compose files from the container labels itself. Versions: `registry.MakeFacts` is the one rule for the local image
  (`Container.Facts`, `pk_image_facts`) and the new one (`Client.Facts`, asked once per digest and only when outdated – a pull at
  Docker Hub); image claims, for display only.
- Windows (`internal/hostscript/win/*.ps1`, `BuildFor("windows", …)`): PowerShell 5.1-compatible scripts with the same
  `@@sections` (pkgmgr `winupdate`, upgradable with KB/severity/title as fields 6–8, names `KB…`, `upd-…`,
  `winget:<id>`). `PK95_TEST_WIN` = fixture directory (tests run under pwsh; `TestWindowsScriptsPS51` rejects
  7-only syntax). Agent: `paths_windows.go` (ProgramData paths, MachineGuid, `.ps1` with BOM via powershell.exe -File,
  self-update renames the running exe to `.old.exe`), `install_windows.go` (service with recovery, AU policy
  AUOptions=3). Reboots get `Countdown` (`windowsCountdown`).
- Maintenance calendar (`calendar.go`, `/api/calendar?days=`): windows per day and policy; update counts
  (`policyRun`) only for each policy's next unfrozen window, later ones `-1`. Sites: `Host.Site` (free text, ≤80),
  `SetSite` (bulk), `Sites()`; report per site via `ReportData(…, site)` / `ReportPDF(month, site)` (`overviewOf` =
  Overview of some rows). Clients list (`hostLine`, `groupHead`, `groupHosts`): one line per client, sort `HSORT`,
  groups `GROUPBY` (site, policy, state, OS) with badges for what is open; grouped by site by default only with ≥ 2 sites.
- Hooks: `pk_hooks`/`pk_hooklist` (lib.sh), `Pk-Hooks`/`Pk-HookList` (win/lib.ps1); dirs `/etc/pk95patch/hooks/<phase>.d`,
  phases pre-upgrade/post-upgrade/pre-reboot; owner root + no g/o write (Windows: ACL only SYSTEM/Admins); pre failure →
  exit 6 with `@@error`; section `@@hooks` "phase\tname\tstate" (ready, unsafe, exit code). `saveInventory` keeps
  Docker/Hooks when a script did not report them (`DockerKnown`, `HooksKnown`). Tests: PK95_TEST_HOOKS(_UID).
- Docker and web applications by policy are two lanes (`lane` in docker.go: `laneDocker`, `laneApps`): `Group.Docker`
  "update" / `Group.Apps`; each once per window (`HostState.DockerWindow` / `AppsWindow`) after the package run
  (`afterPackages`), or with `DockerOwn` / `AppsOwn` in its own window (`…Days/Start/Duration`, `lane.window`, `ownWindows`
  in the tick, independent of `Mode`, scans first when older than 2 h; calendar entries `Kind` "docker"/"apps");
  `policyTargets`; container exclusions are "docker:…" in `Group.Exclude` – `PkExcludes` strips them from job params.
- Web applications (`internal/core/apps.go`, `hostscript/apps.sh`, `pk_apps` in lib.sh): scans report `@@apps`
  ("kind\tpath\tversion\towner\tnew\tplugins\tthemes\tnote\tname"; kinds wordpress, nextcloud, aio). Job `app`
  (`Targets` "wordpress:/path", "nextcloud:/path", "aio" – `hostscript.ValidAppTarget`; `Action` core/all; `Backup` =
  AIO backup) reports `@@appupd` and `@@apps` again. WordPress/Nextcloud run via `pk_as` (runuser) as the file owner,
  never root (root-owned: `Note` root, blocked). AIO: `daily-backup.sh` returns no exit codes – the script checks
  itself; AIO containers are never Compose targets (`aioContainer`). `vuln.DetectApps` adds them to the software
  (category "Web-Anwendung", vendor EOL, no OSV). `Group.Apps` = lane `laneApps` (`policyLane` →
  `queuePolicyApps`), separate from packages and containers; exclusions "app:…" (`PkgExcludes` strips them). Tests: PK95_TEST_APPS.
- Windows feature upgrade: job kinds release-check/release with From/To "win11-24h2"/"win11-25h2"
  (`hostscript.WinReleaseOK`, `ReleaseLabel`), `win/release.ps1` (TargetReleaseVersion policy + feature update via
  `Pk-InstallWU`), `core.winRelease` (target from cached `eol:windows`, H2 only, PCs only), `winFindings`.
- Passkeys (`internal/webauthn`, standard library only; `internal/api/passkey.go`, table `passkeys`): discoverable
  credentials, user verification always required, attestation ignored; a passkey is bound to the origin it was made on
  (stored, RP ID = its host name). Challenges are stateless (HMAC, purpose "login" / "register:<user>", 5 min, once).
  Adding one needs the password, removing one ends the other sessions; the password always stays valid. Tests use the
  software authenticator `webauthn/webauthntest`.
- Trust rules (security review 12/2026): clients, their local users and container images are untrusted.
  Web application code runs only after `pk_wp_safe`/`pk_nc_safe` (`pk_app_safe`: every directory from / and the entry
  files belong to root or the owner; note `unsafe`), through `pk_as` (no HOME, root's timeout, `PK_END` = 5 min per scan);
  queries via `pk_ask` (output through a file), user files only via `pk_head`. docker.sh ignores Compose labels that come
  from the image (`pk_compose_made`). `registry.New` reaches public HTTPS addresses only, internal ones need
  `PK95PATCH_REGISTRIES`. `RegisterAgent` gives a known machine new access only with its current token or after
  `ResetAgent`. Agents need HTTPS (`model.SecureServer`; self-updates only over https, never plain-HTTP localhost:
  `Config.trusted`). Password checks go through `Server.attempt` (counts before checking; IPv6 per /64, table capped).
  Windows: `agent.EnsureDataDir` owns `C:\ProgramData\PK95Patch` (moves it aside when an entry belongs to someone else).
- Audit 12/2026: `hostscript.Validate` rejects quotes/control characters in every parameter of every kind (`plainParams`);
  builders write only the fields of the job's kind. `Sections` caps lines (`maxLine`) and lists (`sectionCap`). Hook names
  are sanitized (`pk_hook_name`, `Clean`); `pk_restart_list` takes only slices between system.slice and the service.
  `pk_app_safe` checks the whole tree (`pk_tree_safe`); app updates have a total budget (`PK_END`). docker.sh runs
  compose only on files of root/docker-group members (`pk_dc_trusted`). Policy runs with delay/ring pin versions
  (`JobParams.Pin`, `pk_pinned`). Agent requests: `agentTake` (rate + in-flight per host); `ClaimJob` reads before it
  locks; progress ≤ every 2 s; `Complete` returns store errors so agents redeliver. Notify secrets are refilled only
  for the same destination (`cleanNotify`); Telegram chats need the page's code (`TelegramChatsWith`). The registry
  guard checks resolved addresses behind a proxy too. PVE plan facts: node lists must agree, online/QDevice = all
  members. The HTTP redirect port never serves the app. CI actions and base images are pinned by digest.
- Overview (`PAGES["/"]` in `web/overview.js`): `openStats` (coloured cards: reachable, up to date),
  `openOutlook` (vulnerabilities, support, restarts, next installation; each a link), "Offene Punkte" – one line per client with the badge of the first entry of `OPEN` that fits
  (`openRank`), filter `OPEN_FILTERS` –, then planned installations, last jobs and events. `updClass` = what a client has
  to install. The cards count with `HMATCH` (`web/hosts.js`), the rules of the filters they link to. `/api/overview` carries the events of the last 24 hours.
- Important packages (`PAGES["/software"]`): one card per program in groups (`SWCAT`) with a bar of its versions by support
  state (`versionBar`); a chosen one (`?sw=`) shows them large with a legend and filters the installations with package and origin (`swPkgs`, `swOrigin`). "aktuell" only when apt holds nothing back: `SoftwareEntry.Kept`/`Holds` → `swUpdate` "zurückgehalten".
- Package history (`internal/core/pkglog.go`, table `pkg_events`, `/api/hosts/{id}/changes`): scans and upgrades report `@@pkglog`
  (`pk_pkglog`: dpkg.log + apt/history.log, rpm INSTALLTIME; `Pk-PkgLog`: Windows Update history) from `JobParams.Since` on, the
  first time up to 400 days back. "PK95 Patch" is decided by the server only (`madeBy`: time inside one of its jobs and our apt
  options / Windows client name), never by the client; `ownChanges` removes foreign changes from `job.Changes`. What no log
  tells comes from comparing inventories (source `scan`, `Since` = earliest time). Job times are stamped with `time.Now`, not
  `c.now`. Kept 2 years. UI: tab "Verlauf", views `#history` (packages) and `#jobs`. Tests: PK95_TEST_LOG, `history.json`.
- Self-update of the server (`internal/selfupdate`, `internal/core/update.go`, `/api/update`): the server process must never get
  write access to its own program. It writes `<data>/update/request.json`; the root helper (`pk95patch update-helper run`, path
  unit) trusts nothing from the data directory but a version number, fetches `release.json` + `.sig` itself (Ed25519,
  `selfupdate.Keys`; empty = no source), accepts only newer versions, swaps agents and program, waits for
  `started.json` (version + MainPID) and restores the previous version otherwise. `StateDir` belongs to root. Migrations must stay
  readable for the previous version (the database is not rolled back). While an update is under way `EnqueueUntil` returns
  `ErrUpdating` and the tick rests. Releases: `make release` (signs; publishing is separate). `Base`, `Keys`, `StateDir` can be
  set with `-ldflags -X` for an end-to-end test. `autoUpdate` (off by default, `SetUpdateAuto`) asks the same helper through
  `InstallUpdate` in a daily window: never while a job or patch plan runs or a freeze for all policies holds, each version once
  (`Tried`, or a failed phase of that version → `AutoHeld`). Unknown arguments of `pk95patch` end with usage, never start a server.
- Sign-out (`core/sessions.go` from PK95 ProxBackup, setting `sessions`): idle limit and maximum (`SessionLimits`, column
  `last_seen`). Only requests the person caused count as use (`userActive`: not GET, or header `X-PK95-Active` that `api()`
  sets within a minute of a click/key/scroll) – page polling never does. Check the session before `TouchSession`, never the
  other way round (an ended session must not come back). The page asks two minutes before the end (`checkSession`).
- Public demo (`PK95_DEMO=1`, `core.Options.Public`; not `PK95PATCH_DEMO`, the unlocked one for development): `app.publicDemo`
  builds its own config and a temporary data directory. `api/demo.go` is the only lock, in front of the mux and closed by
  default: a new route answers 403 until its pattern is in `demoOpen` – only reads that show nothing about the installation
  belong there. Nothing goes out: messages through `core.Send`, lookups from `fake/samples/lookups.json.gz` (`offline.go`;
  after changing simulated packages run `samples/gen.go`, the test names missing versions). `fake/public.go` fills the history;
  example names only (`muster.example`, documentation addresses – the repository is public). Policies do not run.
- Locks in `core`: planMu → rebootMu → jobMu → hostMu → mu (only further right). Automatic restarts only through `queueReboot`;
  policy triggers start with `Richtlinie „` (`policyTrigger`), `EnqueueUntil` enforces window and freeze for them. Plan steps take
  fresh facts through `Core.fresh`; `clusterFacts.blockers` is the only rule set for preview and plan. `PVE.Unknown` = Proxmox did
  not answer: never restart. `c.now()` is a method; replace the clock with `SetNow` only.
- Risk: `Partial` = something is missing, zero findings prove nothing. Alerts compare with `KnownVulns`/`KnownEOL` (only a complete
  assessment replaces them). `vuln.Covered` decides whether an empty OSV answer means clean. `vuln.service` leaves a dead lookup
  service alone for 5 min; `AskAgain` ends that. `last_error` counts as an error in every state (`HostRow.failing`).
- Notifications: one `outbound` per channel (`claim`/`settle`, retries); scheduled reports use `sendMailing` (settings `digest_sent`,
  `report_sent`, `reports_from`). Reports count jobs by `JobsEnded`. `notify.Message.Source` is the client name; "PK95 Patch" for
  own messages.
- Sign-in: password sessions only via `CreatePasswordSession`. `quota` limits successes, `attempt` failures; password checks of
  signed-in users use `ownKey`. Database errors answer 503, never 401 (agents drop results on 401). Public `POST /api/*` need
  `X-PK95`. Reboots of several clients go through `RebootHold` with `Guard`. Never log what was typed as an unknown user name.
- Update helper: `unfinished` (second `PathExists`) + `Status.Beats` (mtime of status.json); `resume` ends a killed update. Copies are
  complete from step `restart` on; the server program is swapped last.
- Host scripts: holds for one run only via `pk_hold`/`pk_release` (noted in `/var/lib/pk95patch-host`, root only; the next script
  releases leftovers). Code of a site only via `pk_site`/`pk_ask`/`pk_cap`; `pk_wp_safe`/`pk_nc_safe` take the user handed to
  `pk_as`. A failed simulation is `@@error` without `@@upgradable` (`UpgradableKnown`), never an empty list. A source
  that did not load is `fetch-failed:<name>` in `@@repoissues` (`sourceError` → client state error). PowerShell 5.1: wrap function results in `@(…)`; redirect native stderr only under
  `$ErrorActionPreference = 'Continue'`. CI runs the Windows tests with powershell.exe.
- Time limit of agent jobs (`agent.stopScript`): a package manager in the script's process group (`packagesBusy`) is never signalled;
  otherwise TERM, after 3 min KILL. The agent reports `AgentProgress.Overdue` every minute, the server keeps the job (`overdueAlive`:
  quiet ≤ 15 min, ≤ 24 h).
- Agent updates: the agent trusts only `release.json` + `.sig` (`signedSum`: key, version newer, file of its platform). They lie next to
  the agent files (helper, `install`, Docker image: CI takes the files of the published release, `pk95patch-release verify`).
- Fixes that never arrive (`pk_offers`, apt): `@@orphans` → `vuln.Found.NoSource` (package left over, `SoftwareRisk.offer` moves `Fixed`
  to `Unoffered`: not fixable), `@@nosecsrc` → `Inventory.NoSecurity` (`sourceError`: client state error; then no package counts as orphan).
- Rings: compare through `ringKey` – a KB counts by its number (open "verfügbar", installed "installiert"); proof also from `pkg_events`.
- Windows install command: the certificate check is compiled (`PK95Pin`, `pinPS`; also in PK95 Endpoint and PK95 Monitoring) – a
  script block fails on .NET threads without a runspace.
- Visitor address: `Server.clientIP` / `fromProxy` (`api/proxy.go`, `PK95_TRUSTED_PROXIES`); never read X-Forwarded-* elsewhere.
- Not yet done: PK95 Core mode (app protocol v1, `/core/*`) multiple users.
