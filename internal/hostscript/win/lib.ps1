# PK95 Patch – Windows helpers (Windows PowerShell 5.1 and PowerShell 7; no 7-only syntax).
# Output: sections "@@name" on stdout like the Linux scripts; the human log goes to stderr.
# PK95_TEST_WIN (environment, tests only): a directory with fixtures instead of COM, registry,
# winget and shutdown.
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$PkTest = $env:PK95_TEST_WIN

function Sec([string]$name) { [Console]::Out.Write("`n@@$name`n") }
function Out-Line([string]$s) { [Console]::Out.Write("$s`n") }
function Log([string]$s) { [Console]::Error.WriteLine($s) }
# (through a variable: PowerShell 5.1 passes a JSON list on as one object)
function Fixture([string]$name) { $v = Get-Content -Raw -Encoding UTF8 (Join-Path $PkTest $name) | ConvertFrom-Json; $v }
# Clean: one field of a tab-separated line ("-" when empty; no tabs, line breaks or "|")
function Clean($s) {
	if ($null -eq $s) { return '-' }
	$t = ([string]$s -replace "[`t`r`n|]", ' ').Trim()
	if ($t -eq '') { return '-' }
	return $t
}

# Update categories (GUIDs: the names are translated)
$CatSecurity = '0fa1201d-4330-4fa8-8ae9-b877473b6441'
$CatCritical = 'e6cf1350-c01b-414d-a61f-263d14d133b4'
$CatDefinition = 'e0789628-ce08-4437-be74-2495b842f43b'
$CatUpgrades = '3689bdc8-b205-4af4-8d4a-a63924c5e9d5'

function Pk-Facts {
	if ($PkTest) {
		$f = Fixture 'os.json'
	} else {
		$os = Get-CimInstance Win32_OperatingSystem
		$cv = Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion'
		$cs = Get-CimInstance Win32_ComputerSystem
		$vm = 'none'
		if ($cs.Model -match 'Virtual|VMware|KVM|QEMU|HVM|Xen') { $vm = ($cs.Model -replace '\s+', '-').ToLower() }
		$f = [pscustomobject]@{ caption = $os.Caption; version = $os.Version; build = "$($cv.CurrentBuild).$($cv.UBR)"; display = $cv.DisplayVersion
			product = $os.ProductType; arch = $env:PROCESSOR_ARCHITECTURE; host = $env:COMPUTERNAME
			uptime = [int]((Get-Date) - $os.LastBootUpTime).TotalSeconds; vm = $vm }
	}
	$variant = 'server'
	if ($f.product -eq 1) { $variant = 'workstation' }
	Sec 'os'
	Out-Line 'ID=windows'
	Out-Line "VERSION_ID=$($f.version)"
	Out-Line "VERSION_CODENAME=$($f.display)"
	Out-Line ('PRETTY_NAME="{0} {1}"' -f ($f.caption -replace '^Microsoft ', ''), $f.display).Trim()
	Out-Line "VARIANT_ID=$variant"
	Sec 'host'
	Out-Line $f.host
	Sec 'kernel'
	Out-Line $f.build
	$arch = 'x86_64'
	if ($f.arch -eq 'ARM64') { $arch = 'aarch64' }
	Out-Line $arch
	Sec 'uptime'
	Out-Line $f.uptime
	Sec 'pkgmgr'
	Out-Line 'winupdate'
	Sec 'virt'
	Out-Line 'container=none'
	Out-Line "vm=$($f.vm)"
}

# Pk-Installed: programs (registry) and installed updates (KB numbers)
function Pk-Installed {
	Sec 'installed'
	if ($PkTest) {
		$items = @(Fixture 'installed.json')
		$kbs = @(Fixture 'hotfix.json')
	} else {
		$paths = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*', 'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*'
		$items = @(Get-ItemProperty $paths -ErrorAction SilentlyContinue | Where-Object { $_.DisplayName -and -not $_.SystemComponent -and -not $_.ParentKeyName } |
			ForEach-Object { [pscustomobject]@{ name = $_.DisplayName; version = $_.DisplayVersion } })
		$kbs = @(Get-CimInstance Win32_QuickFixEngineering -ErrorAction SilentlyContinue | ForEach-Object { $_.HotFixID })
	}
	$seen = @{}
	foreach ($i in $items) {
		$n = Clean $i.name
		if ($seen.ContainsKey($n)) { continue }
		$seen[$n] = 1
		Out-Line ("{0}`t{1}`t-`t-`tx86_64" -f $n, (Clean $i.version))
	}
	foreach ($k in $kbs) {
		if ($k -and -not $seen.ContainsKey($k)) {
			$seen[$k] = 1
			Out-Line ("{0}`tinstalliert`t-`t-`tx86_64" -f $k)
		}
	}
}

# Pk-Session: the Windows Update session (once)
$script:WUSession = $null
function Pk-Session {
	if (-not $script:WUSession) {
		$script:WUSession = New-Object -ComObject Microsoft.Update.Session
		$script:WUSession.ClientApplicationID = 'PK95 Patch'
	}
	return $script:WUSession
}

# Pk-WUSearch: open updates: name (KB… or upd-…), kb, title, severity, type
# (software, definition, driver, feature), security; .com is the IUpdate (not in tests)
function Pk-WUSearch {
	if ($PkTest) { return @(Fixture 'wu.json') }
	$r = (Pk-Session).CreateUpdateSearcher().Search('IsInstalled=0 and IsHidden=0')
	$out = @()
	foreach ($u in $r.Updates) {
		$cats = @($u.Categories | ForEach-Object { ([string]$_.CategoryID).ToLower() })
		$type = 'software'
		if ($u.Type -eq 2) { $type = 'driver' }
		elseif ($cats -contains $CatUpgrades) { $type = 'feature' }
		elseif ($cats -contains $CatDefinition) { $type = 'definition' }
		$kb = ''
		if ($u.KBArticleIDs.Count -gt 0) { $kb = 'KB' + $u.KBArticleIDs.Item(0) }
		$name = $kb
		if (-not $name) { $name = 'upd-' + ([string]$u.Identity.UpdateID).Substring(0, 8).ToLower() }
		$sec = [bool]($u.MsrcSeverity) -or ($cats -contains $CatSecurity) -or ($cats -contains $CatCritical) -or ($type -eq 'definition')
		$out += [pscustomobject]@{ name = $name; kb = $kb; title = $u.Title; severity = [string]$u.MsrcSeverity; type = $type; security = $sec; com = $u }
	}
	return $out
}

$WUOrigin = @{ software = 'Windows Update'; definition = 'Defender-Signaturen'; driver = 'Treiber'; feature = 'Feature-Upgrade' }

# Programs with redirected stderr run with $ErrorActionPreference 'Continue': under 'Stop'
# PowerShell 5.1 ends the script at the first line they write there.

# Pk-Winget: path of winget.exe ($null when missing; the service runs as SYSTEM)
function Pk-Winget {
	if ($PkTest) {
		if (Test-Path (Join-Path $PkTest 'winget.txt')) { return 'test' }
		return $null
	}
	$c = Get-Command winget.exe -ErrorAction SilentlyContinue
	if ($c) { return $c.Source }
	$p = Get-ChildItem "$env:ProgramFiles\WindowsApps\Microsoft.DesktopAppInstaller_*_x64__8wekyb3d8bbwe\winget.exe" -ErrorAction SilentlyContinue | Sort-Object FullName | Select-Object -Last 1
	if ($p) { return $p.FullName }
	return $null
}

# Pk-WingetUpgrades: id, current, new – parsed from the (translated) table of
# "winget upgrade" by the column starts of its header line
function Pk-WingetUpgrades {
	$w = Pk-Winget
	if (-not $w) { return @() }
	if ($PkTest) { $text = Get-Content -Raw -Encoding UTF8 (Join-Path $PkTest 'winget.txt') }
	else { $text = (& { $ErrorActionPreference = 'Continue'; & $w upgrade --include-unknown --accept-source-agreements --disable-interactivity 2>$null } | Out-String) }
	$lines = @($text -split "`n" | ForEach-Object { ($_ -split "`r")[-1].TrimEnd() })
	$sep = -1
	for ($i = 1; $i -lt $lines.Count; $i++) { if ($lines[$i] -match '^-{10,}$') { $sep = $i; break } }
	if ($sep -lt 1) { return @() }
	$starts = @([regex]::Matches($lines[$sep - 1], '\S+') | ForEach-Object { $_.Index })
	if ($starts.Count -lt 4) { return @() }
	$out = @()
	for ($i = $sep + 1; $i -lt $lines.Count; $i++) {
		$l = $lines[$i]
		if ($l.Length -lt $starts[3]) { break }
		$id = $l.Substring($starts[1], $starts[2] - $starts[1]).Trim()
		$cur = $l.Substring($starts[2], $starts[3] - $starts[2]).Trim()
		$end = $l.Length
		if ($starts.Count -gt 4 -and $starts[4] -lt $l.Length) { $end = $starts[4] }
		$new = $l.Substring($starts[3], $end - $starts[3]).Trim()
		if ($id -match '^[A-Za-z0-9][A-Za-z0-9.+_-]*$' -and $new) { $out += [pscustomobject]@{ id = $id; current = $cur; new = $new } }
	}
	return $out
}

# Pk-Upgradable: "name<TAB>current<TAB>new<TAB>security<TAB>origin<TAB>advisory<TAB>severity<TAB>title"
function Pk-Upgradable($wu, $wg) {
	Sec 'upgradable'
	foreach ($u in $wu) {
		$s = 0
		if ($u.security) { $s = 1 }
		Out-Line ("{0}`t-`tverfügbar`t{1}`t{2}`t{3}`t{4}`t{5}" -f $u.name, $s, $WUOrigin[$u.type], (Clean $u.kb), (Clean $u.severity), (Clean $u.title))
	}
	foreach ($g in $wg) {
		Out-Line ("winget:{0}`t{1}`t{2}`t0`twinget`t-`t-`t{0}" -f $g.id, (Clean $g.current), (Clean $g.new))
	}
}

# Pk-Reboot: "yes" when Windows waits for a restart
function Pk-Reboot {
	Sec 'reboot'
	if ($PkTest) { $need = (Fixture 'os.json').reboot }
	else {
		$need = (New-Object -ComObject Microsoft.Update.SystemInfo).RebootRequired -or
			(Test-Path 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending')
	}
	if ($need) { Out-Line 'yes' } else { Out-Line 'no' }
}

# Pk-Auto: Windows installs updates by itself (a second automatic next to PK95 Patch)
function Pk-Auto {
	Sec 'auto'
	if ($PkTest) { $au = (Fixture 'os.json').auoptions }
	else {
		$p = Get-ItemProperty 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU' -ErrorAction SilentlyContinue
		$au = 4
		if ($p -and $p.NoAutoUpdate -eq 1) { $au = 1 } elseif ($p -and $p.AUOptions) { $au = $p.AUOptions }
	}
	if ($au -ge 4) { Out-Line 'Windows Update (installiert automatisch)' }
}

# Pk-Match name patterns…: wildcard match like pk_match
function Pk-Match([string]$name, [string[]]$patterns) {
	foreach ($p in $patterns) { if ($p -and $name -like $p) { return $true } }
	return $false
}

# Pk-PkgLog: the Windows Update history since PK95_SINCE (unix time, at most 400 days back), also of
# updates PK95 Patch did not install: "now <unix>", "chg <unix> <action> <name> <arch> <old> <new>
# <client> <title>". Left out: the Defender signatures (several a day) and Store apps.
function Pk-PkgLog {
	Sec 'pkglog'
	$epoch = New-Object DateTime 1970, 1, 1, 0, 0, 0, ([DateTimeKind]::Utc)
	$now = [int64]([DateTime]::UtcNow - $epoch).TotalSeconds
	Out-Line "now`t$now"
	$since = [Math]::Max([int64]$PK95_SINCE, $now - 34560000)
	try {
		if ($PkTest) {
			$items = @()
			if (Test-Path (Join-Path $PkTest 'history.json')) { $items = @(Fixture 'history.json' | ForEach-Object { $_ }) }
		} else {
			$s = (Pk-Session).CreateUpdateSearcher()
			$n = $s.GetTotalHistoryCount()
			$items = @()
			if ($n -gt 0) {
				$items = @($s.QueryHistory(0, [Math]::Min($n, 1000)) | ForEach-Object {
					[pscustomobject]@{ ts = [int64]([DateTime]::SpecifyKind($_.Date, [DateTimeKind]::Utc) - $epoch).TotalSeconds
						op = [int]$_.Operation; result = [int]$_.ResultCode; client = $_.ClientApplicationID; title = $_.Title } })
			}
		}
		foreach ($i in $items) {
			if ($i.ts -lt $since -or ($i.result -ne 2 -and $i.result -ne 3)) { continue }
			$t = Clean $i.title
			if ($t -eq '-' -or $t -match 'KB2267602' -or $t -cmatch '^9[A-Z0-9]{11}-') { continue }
			$name = $t
			if ($t -match 'KB\d{6,8}') { $name = $Matches[0] }
			$act = 'install'
			if ($i.op -eq 2) { $act = 'remove' }
			Out-Line ("chg`t{0}`t{1}`t{2}`t-`t-`t-`t{3}`t{4}" -f $i.ts, $act, $name, (Clean $i.client), $t)
		}
	} catch { Log ('Windows-Update-Verlauf nicht lesbar: ' + $_.Exception.Message) }
}

function Pk-Report($wu, $wg) {
	Pk-Installed
	Pk-Upgradable $wu $wg
	Pk-Reboot
	Pk-Auto
	Pk-PkgLog
}

# Hook scripts the admin placed on the PC/server: C:\ProgramData\PK95Patch\hooks\<phase>.d\*.ps1,
# *.cmd, *.bat (phases pre-upgrade, post-upgrade, pre-reboot). The data directory is writable by
# SYSTEM and Administrators only; a script others may change is skipped. Each runs at most 10
# minutes; environment PK95_PHASE, PK95_PACKAGES, PK95_RESULT. A failing pre-* script stops.
# PK95_TEST_HOOKS: tests only.
$PkHookDir = $env:PK95_TEST_HOOKS
if (-not $PkHookDir) { $PkHookDir = Join-Path ([Environment]::GetFolderPath('CommonApplicationData')) 'PK95Patch\hooks' }
$PkHookRun = @{}
$PkHookFailed = ''
function Pk-HookFiles([string]$phase) {
	$d = Join-Path $PkHookDir "$phase.d"
	if (-not (Test-Path -LiteralPath $d -PathType Container)) { return @() }
	return @(Get-ChildItem -LiteralPath $d -File | Where-Object { @('.ps1', '.cmd', '.bat') -contains $_.Extension.ToLower() } | Sort-Object Name)
}
function Pk-HookSafe($f) {
	if ($env:PK95_TEST_HOOKS) { return -not $f.Name.Contains('unsafe') }
	# SYSTEM, Administrators, TrustedInstaller, CREATOR OWNER
	$ok = @('S-1-5-18', 'S-1-5-32-544', 'S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464', 'S-1-3-0')
	foreach ($item in @($f.FullName, $f.DirectoryName, $PkHookDir)) {
		try { $acl = Get-Acl -LiteralPath $item } catch { return $false }
		# the owner can always change the permissions
		try { $own = $acl.GetOwner([System.Security.Principal.SecurityIdentifier]).Value } catch { return $false }
		if ($own -eq 'S-1-3-0' -or $ok -notcontains $own) { return $false }
		foreach ($r in $acl.Access) {
			if ($r.AccessControlType -ne 'Allow') { continue }
			# write data, append, write attributes, delete, change permissions, take ownership
			if (([int]$r.FileSystemRights -band 0xD0116) -eq 0) { continue }
			try { $sid = $r.IdentityReference.Translate([System.Security.Principal.SecurityIdentifier]).Value } catch { return $false }
			if ($ok -notcontains $sid) { return $false }
		}
	}
	return $true
}
function Pk-Hooks([string]$phase, [string]$packages, [string]$result) {
	foreach ($f in (Pk-HookFiles $phase)) {
		$key = "$phase`t$($f.Name)"
		if (-not (Pk-HookSafe $f)) {
			Log "Skript übersprungen (für Nicht-Administratoren änderbar): $($f.FullName)"
			$PkHookRun[$key] = 'unsafe'
			continue
		}
		Log "▶ Skript $phase/$($f.Name)"
		$env:PK95_PHASE = $phase; $env:PK95_PACKAGES = $packages; $env:PK95_RESULT = $result
		if ($f.Extension.ToLower() -eq '.ps1') {
			$exe = (Get-Process -Id $PID).Path
			$al = "-NoProfile -NonInteractive -ExecutionPolicy Bypass -File `"$($f.FullName)`""
		} else {
			$exe = 'cmd.exe'
			$al = "/d /c `"`"$($f.FullName)`"`""
		}
		$o = [System.IO.Path]::GetTempFileName(); $e = [System.IO.Path]::GetTempFileName()
		$code = 1
		try {
			$p = Start-Process -FilePath $exe -ArgumentList $al -NoNewWindow -PassThru -RedirectStandardOutput $o -RedirectStandardError $e
			$null = $p.Handle # keeps the exit code readable
			if ($p.WaitForExit(600000)) { $p.WaitForExit(); $code = $p.ExitCode }
			else { try { $p.Kill() } catch { }; $code = 124; Log "Skript $phase/$($f.Name): nach 10 Minuten abgebrochen." }
		} catch { Log "Skript $phase/$($f.Name): $($_.Exception.Message)"; $code = 1 }
		foreach ($x in @($o, $e)) {
			$t = Get-Content -Raw -LiteralPath $x -ErrorAction SilentlyContinue
			if ($t) { Log $t.TrimEnd() }
			Remove-Item -LiteralPath $x -ErrorAction SilentlyContinue
		}
		if ($null -eq $code) { $code = 0 }
		$PkHookRun[$key] = [string]$code
		if ($code -ne 0) {
			Log "Skript $phase/$($f.Name): Exit-Code $code."
			if ($phase.StartsWith('pre-')) { $script:PkHookFailed = "$phase/$($f.Name) (Exit-Code $code)"; return $false }
		}
	}
	return $true
}
function Pk-HookList {
	Sec 'hooks'
	foreach ($phase in @('pre-upgrade', 'post-upgrade', 'pre-reboot')) {
		foreach ($f in (Pk-HookFiles $phase)) {
			$key = "$phase`t$($f.Name)"
			$st = $PkHookRun[$key]
			if (-not $st) { if (Pk-HookSafe $f) { $st = 'ready' } else { $st = 'unsafe' } }
			Out-Line "$phase`t$(Clean $f.Name)`t$st"
		}
	}
}

# Pk-InstallWU: download (second try after 2 minutes) and install Windows updates; returns
# name, ok, code per update
function Pk-InstallWU($sel) {
	if ($PkTest) {
		$fx = @()
		if (Test-Path (Join-Path $PkTest 'wuresult.json')) { $fx = @(Fixture 'wuresult.json') }
		Add-Content -Encoding UTF8 (Join-Path $PkTest 'installed.log') (($sel | ForEach-Object { $_.name }) -join ' ')
		$results = @()
		foreach ($u in $sel) {
			$r = @($fx | Where-Object { $_.name -eq $u.name })
			if ($r.Count -gt 0) { $results += $r[0] } else { $results += [pscustomobject]@{ name = $u.name; ok = $true; code = 2 } }
		}
		return $results
	}
	$coll = New-Object -ComObject Microsoft.Update.UpdateColl
	foreach ($u in $sel) {
		if (-not $u.com.EulaAccepted) { $u.com.AcceptEula() }
		[void]$coll.Add($u.com)
	}
	$session = Pk-Session
	for ($try = 1; $try -le 2; $try++) {
		Log 'Lade Updates herunter …'
		$dl = $session.CreateUpdateDownloader()
		$dl.Updates = $coll
		$dr = $dl.Download()
		if ($dr.ResultCode -eq 2 -or $dr.ResultCode -eq 3) { break }
		if ($try -eq 1) { Log "Download fehlgeschlagen (Code $($dr.ResultCode)) – neuer Versuch in 2 Minuten."; Start-Sleep -Seconds 120 }
	}
	Log 'Installiere …'
	$inst = $session.CreateUpdateInstaller()
	$inst.Updates = $coll
	$ir = $inst.Install()
	$results = @()
	for ($i = 0; $i -lt $coll.Count; $i++) {
		$code = $ir.GetUpdateResult($i).ResultCode
		$results += [pscustomobject]@{ name = $sel[$i].name; ok = ($code -eq 2 -or $code -eq 3); code = $code }
	}
	return $results
}
