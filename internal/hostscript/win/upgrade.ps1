# PK95 Patch – Windows upgrade: install Windows updates and winget updates.
# PK95_MODE security (security, critical and definition updates), all (every software update
# and winget), packages (exactly PK95_PACKAGES – drivers and feature upgrades only this way).
# PK95_EXCLUDE and PK95_BLOCK (pattern@version; Windows: by name) leave updates out.
Pk-Facts
Sec 'refresh'
Out-Line '0'
$packages = @($PK95_PACKAGES -split ' ' | Where-Object { $_ })
$exclude = @($PK95_EXCLUDE -split ' ' | Where-Object { $_ })
$blocks = @($PK95_BLOCK -split ' ' | Where-Object { $_ } | ForEach-Object { ($_ -split '@')[0] })
$wu = @(Pk-WUSearch)
$wg = @(Pk-WingetUpgrades)
function Pk-Wanted([string]$name, [bool]$sec, [string]$type) {
	if (Pk-Match $name $exclude) { Log "Ausgeschlossen: $name"; return $false }
	if (Pk-Match $name $blocks) { Log "Gesperrt (Update-Sperre in PK95 Patch): $name"; return $false }
	switch ($PK95_MODE) {
		'security' { return ($sec -and ($type -eq 'software' -or $type -eq 'definition')) -or ($type -eq 'winget' -and $PK95_WINGET -eq 'always') }
		'all' {
			if ($type -eq 'winget') { return $PK95_WINGET -ne 'never' }
			if ($type -eq 'driver') { return $PK95_DRIVERS -eq '1' }
			return ($type -eq 'software' -or $type -eq 'definition')
		}
		'packages' { return (Pk-Match $name $packages) }
	}
	return $false
}
$selWU = @($wu | Where-Object { Pk-Wanted $_.name ([bool]$_.security) $_.type })
$selWG = @($wg | Where-Object { Pk-Wanted ('winget:' + $_.id) $false 'winget' })
Sec 'plan'
foreach ($u in $selWU) { Out-Line $u.name }
foreach ($g in $selWG) { Out-Line ('winget:' + $g.id) }
$rc = 0
if ($selWU.Count -eq 0 -and $selWG.Count -eq 0) { Log 'Nichts zu installieren.' }
$hooked = $false
$pkgs = (@($selWU | ForEach-Object { $_.name }) + @($selWG | ForEach-Object { 'winget:' + $_.id })) -join ' '
if ($selWU.Count -gt 0 -or $selWG.Count -gt 0) {
	if (Pk-Hooks 'pre-upgrade' $pkgs '') { $hooked = $true }
	else {
		Sec 'error'
		Out-Line "Abgebrochen: Vorher-Skript $PkHookFailed fehlgeschlagen – nichts installiert."
		$rc = 6; $selWU = @(); $selWG = @()
	}
}
if ($selWU.Count -gt 0) {
	Log ('Windows Update: ' + (($selWU | ForEach-Object { $_.name + ' – ' + $_.title }) -join "`n  "))
	$results = Pk-InstallWU $selWU
	foreach ($r in $results) {
		if ($r.ok) { Log "Installiert: $($r.name)" } else { Log "Fehlgeschlagen: $($r.name) (Code $($r.code))"; $rc = 1 }
	}
}
if ($selWG.Count -gt 0) {
	$w = Pk-Winget
	foreach ($g in $selWG) {
		Log "winget: $($g.id) $($g.current) → $($g.new) …"
		if ($PkTest) { Add-Content -Encoding UTF8 (Join-Path $PkTest 'winget.log') $g.id; $code = 0 }
		else {
			$global:LASTEXITCODE = 1 # stays when winget does not even start
			& { $ErrorActionPreference = 'Continue'; & $w upgrade --id $g.id --exact --silent --accept-package-agreements --accept-source-agreements --disable-interactivity 2>&1 } | ForEach-Object { Log ([string]$_) }
			$code = $global:LASTEXITCODE
		}
		if ($code -ne 0) { Log "Fehlgeschlagen: winget $($g.id) (Code $code)"; $rc = 1 }
	}
}
if ($hooked) { [void](Pk-Hooks 'post-upgrade' $pkgs ([string]$rc)) }
Sec 'status'
Out-Line $rc
if ($PkTest -and (Test-Path (Join-Path $PkTest 'after'))) { $PkTest = Join-Path $PkTest 'after' }
Pk-Report (Pk-WUSearch) (Pk-WingetUpgrades)
Pk-HookList
Sec 'end'
exit $rc
