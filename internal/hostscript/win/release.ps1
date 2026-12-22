# PK95 Patch – Windows feature upgrade (e.g. Windows 11 23H2 → 25H2, Windows 10 → 11).
# PK95_KIND check: read-only facts (disk, RAM, TPM, Secure Boot, Windows' own compatibility
# verdict, whether Windows Update offers the version). PK95_KIND upgrade: pin the target with the
# Windows Update policy TargetReleaseVersion (stays: no later feature upgrade by itself), search
# Windows Update for the feature update and install it; the restart finishes it.
$major = $PK95_TO.Substring(3, 2)
$ver = $PK95_TO.Substring(6).ToUpper()
$label = "Windows $major $ver"
$sysDrive = $env:SystemDrive
if (-not $sysDrive) { $sysDrive = 'C:' }
Pk-Facts

function Pk-UpgradeFacts {
	if ($PkTest) { return (Fixture 'upgradecheck.json') }
	$free = -1; $ram = -1; $tpm = 'none'; $sb = 'unsupported'; $compat = '-'; $reason = '-'
	try { $free = [int]((Get-CimInstance Win32_LogicalDisk -Filter "DeviceID='$sysDrive'").FreeSpace / 1MB) } catch { }
	try { $ram = [int]((Get-CimInstance Win32_ComputerSystem).TotalPhysicalMemory / 1MB) } catch { }
	try {
		$t = Get-CimInstance -Namespace 'root/cimv2/Security/MicrosoftTpm' -ClassName Win32_Tpm -ErrorAction Stop
		if ($t -and $t.SpecVersion) { $tpm = ([string]$t.SpecVersion).Split(',')[0].Trim() }
	} catch { }
	try { if (Confirm-SecureBootUEFI -ErrorAction Stop) { $sb = 'on' } else { $sb = 'off' } } catch { }
	# Windows' own verdict (compatibility appraiser): Green, Yellow, Red with the reasons
	$base = 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\AppCompatFlags\TargetVersionUpgradeExperienceIndicators'
	$keys = @(Get-ChildItem -LiteralPath $base -ErrorAction SilentlyContinue | Sort-Object PSChildName)
	$k = @($keys | Where-Object { $_.PSChildName -like "*$ver" })
	if ($k.Count -eq 0) { $k = @($keys | Select-Object -Last 1) }
	if ($k.Count -gt 0 -and $k[0]) {
		$p = Get-ItemProperty -LiteralPath $k[0].PSPath -ErrorAction SilentlyContinue
		if ($p.UpgEx) { $compat = [string]$p.UpgEx }
		if ($p.RedReason) { $reason = [string]$p.RedReason }
	}
	return [pscustomobject]@{ free = $free; ram = $ram; tpm = $tpm; secureboot = $sb; compat = $compat; reason = $reason }
}

# the feature update of the target in a Windows Update search. Callers wrap it in @(…): a single
# hit arrives as one object, and in PowerShell 5.1 that has no Count.
function Pk-FeatureOf($wu) {
	return @($wu | Where-Object { $_.type -eq 'feature' -and $_.title -match "Windows $major" -and $_.title -match $ver })
}

$f = Pk-UpgradeFacts
$wu = Pk-WUSearch
$offer = 'no'
if (@(Pk-FeatureOf $wu).Count -gt 0) { $offer = 'yes' }
$rc = 0
if ($PK95_KIND -eq 'upgrade') {
	# pin the target version (Windows Update for Business policy, also honoured by Pro)
	Log "Setze die Zielversion: $label (TargetReleaseVersion)"
	if ($PkTest) { Set-Content -Encoding UTF8 (Join-Path $PkTest 'target.log') "Windows $major $ver" }
	else {
		$pol = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate'
		if (-not (Test-Path $pol)) { New-Item -Path $pol -Force | Out-Null }
		Set-ItemProperty -Path $pol -Name 'ProductVersion' -Value "Windows $major" -Type String
		Set-ItemProperty -Path $pol -Name 'TargetReleaseVersion' -Value 1 -Type DWord
		Set-ItemProperty -Path $pol -Name 'TargetReleaseVersionInfo' -Value $ver -Type String
		$script:WUSession = $null
		Start-Sleep -Seconds 5
		$wu = Pk-WUSearch
	}
	$fu = @(Pk-FeatureOf $wu)
	if ($fu.Count -eq 0) {
		Sec 'error'
		Out-Line "Windows Update bietet $label für diesen PC (noch) nicht an – nichts installiert. Die Zielversion ist eingestellt; Windows bietet das Upgrade an, sobald es für den PC freigegeben ist."
		$rc = 4
	} elseif (-not (Pk-Hooks 'pre-upgrade' $fu[0].name '')) {
		Sec 'error'
		Out-Line "Abgebrochen: Vorher-Skript $PkHookFailed fehlgeschlagen – nichts installiert."
		$rc = 6
	} else {
		Log "Feature-Upgrade: $($fu[0].title) – Download und Installation dauern meist 30–90 Minuten."
		$results = Pk-InstallWU @($fu[0])
		foreach ($r in $results) {
			if ($r.ok) { Log "Installiert: $($r.name) – der Neustart schließt das Upgrade ab." } else { Log "Fehlgeschlagen: $($r.name) (Code $($r.code))"; $rc = 1 }
		}
		[void](Pk-Hooks 'post-upgrade' $fu[0].name ([string]$rc))
	}
	Sec 'status'
	Out-Line $rc
}
Sec 'release'
Out-Line "from=$PK95_FROM"
Out-Line "to=$PK95_TO"
Out-Line 'tool=windows-update'
Out-Line "offer=$offer"
Out-Line "free:$sysDrive=$($f.free)"
Out-Line "ram=$($f.ram)"
Out-Line "tpm=$(Clean $f.tpm)"
Out-Line "secureboot=$(Clean $f.secureboot)"
Out-Line "compat=$(Clean $f.compat)"
Out-Line "reason=$(Clean $f.reason)"
if ($PkTest -and $PK95_KIND -eq 'upgrade' -and (Test-Path (Join-Path $PkTest 'after'))) { $PkTest = Join-Path $PkTest 'after' }
Pk-Report (Pk-WUSearch) (Pk-WingetUpgrades)
Pk-HookList
Sec 'end'
exit $rc
