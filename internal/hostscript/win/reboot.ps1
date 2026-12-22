# PK95 Patch – Windows reboot: restart after PK95_COUNTDOWN seconds; signed-in users see the
# message and the countdown.
if (-not (Pk-Hooks 'pre-reboot' '' '')) {
	Sec 'error'
	Out-Line "Neustart abgebrochen: Vorher-Skript $PkHookFailed fehlgeschlagen."
	Pk-HookList
	Sec 'end'
	exit 6
}
$secs = [int]$PK95_COUNTDOWN
if ($secs -lt 5) { $secs = 5 }
$min = [math]::Ceiling($secs / 60)
$msg = "PK95 Patch: Dieser Computer startet in $min Minute(n) neu, um Updates abzuschließen. Bitte offene Arbeit speichern."
$code = 0
if ($PkTest) {
	Set-Content -Encoding UTF8 (Join-Path $PkTest 'shutdown.log') "/r /t $secs /c $msg"
	$f = Join-Path $PkTest 'shutdown.exit'
	if (Test-Path $f) { $code = [int](Get-Content $f) }
} else {
	& { $ErrorActionPreference = 'Continue'; & shutdown.exe /r /t $secs /c $msg /d p:2:17 2>&1 } | ForEach-Object { Log ([string]$_) }
	$code = $LASTEXITCODE
}
# 1115: Windows is going down already
if ($code -ne 0 -and $code -ne 1115) {
	$why = 'Meldung im Protokoll des Auftrags'
	if ($code -eq 1190) { $why = 'auf dem Computer ist bereits ein Herunterfahren oder ein Neustart geplant' }
	Sec 'error'
	Out-Line "Windows hat den Neustart abgelehnt (Code $code): $why."
	Pk-HookList
	Sec 'end'
	exit 7
}
Sec 'reboot'
Out-Line 'scheduled'
Log "Neustart in $secs Sekunden (shutdown /r)."
Sec 'end'
