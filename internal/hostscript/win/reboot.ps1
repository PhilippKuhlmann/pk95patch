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
if ($PkTest) { Set-Content -Encoding UTF8 (Join-Path $PkTest 'shutdown.log') "/r /t $secs /c $msg" }
else { & shutdown.exe /r /t $secs /c $msg /d p:2:17 | Out-Null }
Sec 'reboot'
Out-Line 'scheduled'
Log "Neustart in $secs Sekunden (shutdown /r)."
Sec 'end'
