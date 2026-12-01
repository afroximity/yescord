$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
function Find-Adapter($guid) {
 Get-NetAdapter -IncludeHidden | Where-Object { $_.InterfaceGuid.ToString().Trim('{}') -eq $guid.Trim('{}') } | Select-Object -First 1
}
function Dns-Object($index,$family) {
 # Some hidden Up adapters have no IP/DNS interface (Hyper-V, tunnels).
 Get-DnsClientServerAddress -InterfaceIndex $index -ErrorAction SilentlyContinue | Where-Object { [int]$_.AddressFamily -eq $family }
}
# Windows PowerShell 5.1 emits a JSON array as one pipeline object.
# Explicitly enumerate records; also flatten journals nested by older refreshes.
function Expand-Journal($items) {
 foreach($item in $items){
  if($item -is [array]){Expand-Journal $item}else{$item}
 }
}
function Read-Journal {
 $decoded=Get-Content -LiteralPath $Journal -Raw | ConvertFrom-Json
 Expand-Journal $decoded
}
function Restore-Entry($e) {
 $a=Find-Adapter $e.Guid
 if(-not $a){throw "Adapter missing during restore: $($e.Guid)"}
 $obj=Dns-Object $a.ifIndex $e.Family
 if(-not $obj){throw "DNS interface missing during restore: $($e.Guid)/$($e.Family)"}
 if($e.Static){
  $servers=@($e.Servers)
  if(-not $servers.Count){throw 'Static DNS backup is empty'}
  $obj | Set-DnsClientServerAddress -ServerAddresses $servers
 }else{$obj | Set-DnsClientServerAddress -ResetServerAddresses}
}
if($Action -eq 'restore'){
 if(-not(Test-Path -LiteralPath $Journal)){return}
 $entries=@(Read-Journal)
 $failures=@()
 foreach($e in $entries){try{Restore-Entry $e}catch{$failures+=$_.Exception.Message}}
 Clear-DnsClientCache
 if($failures.Count){throw ($failures -join '; ')}
 Remove-Item -LiteralPath $Journal -Force
 return
}
if($Action -ne 'enable' -and $Action -ne 'refresh'){throw 'Unknown DNS action'}
$entries=@()
if(Test-Path -LiteralPath $Journal){
 if($Action -eq 'enable'){throw 'Unrestored DNS journal exists'}
 $entries=@(Read-Journal)
}
foreach($a in @(Get-NetAdapter -IncludeHidden | Where-Object Status -eq 'Up')){
 foreach($family in @(2,23)){
  $obj=Dns-Object $a.ifIndex $family
  if(-not $obj){continue}
  $protocol=if($family -eq 2){'Tcpip'}else{'Tcpip6'}
  $guid=([guid]$a.InterfaceGuid).ToString('B')
  if(@($entries | Where-Object {$_.Guid -eq $guid -and $_.Family -eq $family}).Count){continue}
  $key="HKLM:\SYSTEM\CurrentControlSet\Services\$protocol\Parameters\Interfaces\$guid"
  $raw=(Get-ItemProperty -LiteralPath $key -Name NameServer -ErrorAction SilentlyContinue).NameServer
  $servers=@();if($raw){$servers=@(([string]$raw -split '[,;\s]+' | Where-Object {$_}))}
  $entries += [pscustomobject]@{Guid=$guid;Family=$family;Static=[bool]$raw;Servers=$servers}
 }
}
if(-not $entries.Count){throw 'No active DNS adapters found'}
# Durable rollback journal before the first OS mutation.
$json=ConvertTo-Json -InputObject $entries -Depth 5
$tmp="$Journal.tmp"
[IO.File]::WriteAllText($tmp,$json,[Text.UTF8Encoding]::new($false))
$f=[IO.File]::Open($tmp,'Open','ReadWrite','None');try{$f.Flush($true)}finally{$f.Dispose()}
Move-Item -LiteralPath $tmp -Destination $Journal -Force
foreach($e in $entries){
 $a=Find-Adapter $e.Guid
 if(-not $a -or $a.Status -ne 'Up'){continue}
 $obj=Dns-Object $a.ifIndex $e.Family
 $server=if($e.Family -eq 2){'127.0.0.1'}else{'::1'}
 $obj | Set-DnsClientServerAddress -ServerAddresses @($server)
}
Clear-DnsClientCache
