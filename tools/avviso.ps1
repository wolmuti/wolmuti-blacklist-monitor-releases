# Dice quale avviso mostra un Windows vero aprendo un file scaricato da Internet: tools/avviso.ps1 FILE...
# Serve a confrontare lo stesso installer con e senza firma (regola: se l'avviso peggiora, si firma solo l'elenco delle impronte).
Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes
$A = [Windows.Automation.AutomationElement]; $tutto = [Windows.Automation.Condition]::TrueCondition
function Finestre { $A::RootElement.FindAll('Children', $tutto) }
"Windows: $((Get-CimInstance Win32_OperatingSystem).Caption); SmartScreen: $((Get-ItemProperty HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer -EA 0).SmartScreenEnabled); criterio: $((Get-ItemProperty HKLM:\SOFTWARE\Policies\Microsoft\Windows\System -EA 0).EnableSmartScreen)"
foreach ($f in $args) {
  $s = Get-AuthenticodeSignature $f
  "== $(Split-Path $f -Leaf): firma $($s.Status); $($s.StatusMessage.Trim()); $($s.SignerCertificate.Subject)"
  $d = Join-Path $env:USERPROFILE ('Downloads\' + (Split-Path $f -Leaf)); New-Item -ItemType Directory -Force (Split-Path $d) | Out-Null; Copy-Item $f $d -Force
  Set-Content -Path $d -Stream Zone.Identifier -Value "[ZoneTransfer]`r`nZoneId=3`r`nHostUrl=https://example.com/"
  $prima = @(Finestre | ForEach-Object { $_.Current.NativeWindowHandle })
  Start-Process explorer.exe "`"$d`""
  foreach ($i in 1..20) { Start-Sleep 2; if (Finestre | Where-Object { $prima -notcontains $_.Current.NativeWindowHandle }) { break } }
  Start-Sleep 5
  $n = 0
  foreach ($w in Finestre) {
    if ($prima -contains $w.Current.NativeWindowHandle) { continue }
    $n++; $p = (Get-Process -Id $w.Current.ProcessId -EA 0).ProcessName
    "-- finestra [$($w.Current.Name)] di $p"
    $w.FindAll('Descendants', $tutto) | Select-Object -First 40 | ForEach-Object { if ($_.Current.Name) { "   $($_.Current.Name -replace '\s+',' ')" } }
    if ($p -and $p -ne 'explorer') { Stop-Process -Id $w.Current.ProcessId -Force -EA 0 }
  }
  "   finestre nuove: $n; processi: $((Get-Process | Where-Object { $_.ProcessName -match 'smartscreen|Setup|consent' } | ForEach-Object ProcessName) -join ', ')"
  Get-Process | Where-Object { $_.Path -eq $d } | Stop-Process -Force -EA 0; Get-Process CHXSmartScreen, smartscreen -EA 0 | Stop-Process -Force -EA 0
  Start-Sleep 3; Remove-Item $d -Force -EA 0 # l'avviso si chiude, così non nasconde quello del file dopo
}
