$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
function Find-Adapter($guid) {
 $want=([string]$guid).Trim('{}')
 Get-NetAdapter -IncludeHidden | Where-Object { $_.InterfaceGuid.ToString().Trim('{}') -eq $want } | Select-Object -First 1
}
function Dns-Object($index,$family) {
 # Some hidden Up adapters have no IP/DNS interface (Hyper-V, tunnels).
 Get-DnsClientServerAddress -InterfaceIndex $index -ErrorAction SilentlyContinue | Where-Object { [int]$_.AddressFamily -eq $family }
}
function Is-Loopback($s) { $s -eq '127.0.0.1' -or $s -eq '::1' }
# Windows PowerShell 5.1 emits a JSON array as one pipeline object and writes
# a nested array as {"value":[...],"Count":n}. Flatten every such shape.
function Expand-Journal($items) {
 foreach($item in $items){
  if($null -eq $item){continue}
  if($item -is [array]){Expand-Journal $item}
  elseif($item.PSObject.Properties['value'] -and -not $item.PSObject.Properties['Guid']){Expand-Journal $item.value}
  else{$item}
 }
}
# Usable records only, first record per adapter/family wins: later duplicates
# were captured while our own resolver was already set and are not a backup.
# A journal is advice, never a gate: anything unreadable is skipped.
function Read-Journal {
 $seen=@{}
 try{$decoded=Get-Content -LiteralPath $Journal -Raw | ConvertFrom-Json}catch{return}
 foreach($e in @(Expand-Journal $decoded)){
  if(-not $e.PSObject.Properties['Guid'] -or $e.Guid -is [array]){continue}
  $guid=[guid]::Empty
  if(-not [guid]::TryParse(([string]$e.Guid).Trim('{}'),[ref]$guid)){continue}
  $family=0
  if(-not [int]::TryParse([string]$e.Family,[ref]$family) -or ($family -ne 2 -and $family -ne 23)){continue}
  $key="$guid/$family"
  if($seen[$key]){continue}
  $seen[$key]=$true
  $servers=@(@($e.Servers) | Where-Object {$_ -and -not (Is-Loopback $_)})
  [pscustomobject]@{Guid=$guid.ToString('B');Family=$family;Static=[bool]($e.Static -and $servers.Count);Servers=$servers}
 }
}
function Restore-Entry($e) {
 $a=Find-Adapter $e.Guid
 if(-not $a){return}
 $obj=Dns-Object $a.ifIndex $e.Family
 if(-not $obj){return}
 if($e.Static){$obj | Set-DnsClientServerAddress -ServerAddresses @($e.Servers)}
 else{$obj | Set-DnsClientServerAddress -ResetServerAddresses}
}
function Loopback-Only {
 foreach($o in @(Get-DnsClientServerAddress -ErrorAction SilentlyContinue)){
  $s=@($o.ServerAddresses)
  if($s.Count -and -not @($s | Where-Object {-not (Is-Loopback $_)}).Count){$o}
 }
}
# restore: only when a journal exists. purge (uninstall): always sweep.
if($Action -eq 'restore' -or $Action -eq 'purge'){
 $have=Test-Path -LiteralPath $Journal
 if(-not $have -and $Action -eq 'restore'){return}
 if($have){foreach($e in @(Read-Journal)){try{Restore-Entry $e}catch{}}}
 # Nothing may stay pointed at a resolver that is about to stop.
 foreach($o in @(Loopback-Only)){try{$o | Set-DnsClientServerAddress -ResetServerAddresses}catch{}}
 try{Clear-DnsClientCache}catch{}
 # The journal has done all it can; keep one copy for diagnosis only.
 if($have){Move-Item -LiteralPath $Journal -Destination "$Journal.last" -Force}
 $left=@(Loopback-Only)
 if($left.Count){throw "DNS still on the local resolver: $(@($left | ForEach-Object {$_.InterfaceAlias}) -join ', ')"}
 return
}
if($Action -ne 'enable' -and $Action -ne 'refresh'){throw 'Unknown DNS action'}
$entries=@()
if(Test-Path -LiteralPath $Journal){$entries=@(Read-Journal)}
foreach($a in @(Get-NetAdapter -IncludeHidden | Where-Object Status -eq 'Up')){
 foreach($family in @(2,23)){
  $obj=Dns-Object $a.ifIndex $family
  if(-not $obj){continue}
  $protocol=if($family -eq 2){'Tcpip'}else{'Tcpip6'}
  $guid=([guid]$a.InterfaceGuid).ToString('B')
  if(@($entries | Where-Object {$_.Guid -eq $guid -and $_.Family -eq $family}).Count){continue}
  $key="HKLM:\SYSTEM\CurrentControlSet\Services\$protocol\Parameters\Interfaces\$guid"
  $raw=(Get-ItemProperty -LiteralPath $key -Name NameServer -ErrorAction SilentlyContinue).NameServer
  $servers=@();if($raw){$servers=@(([string]$raw -split '[,;\s]+' | Where-Object {$_ -and -not (Is-Loopback $_)}))}
  $entries += [pscustomobject]@{Guid=$guid;Family=$family;Static=[bool]$servers.Count;Servers=$servers}
 }
}
if(-not $entries.Count){throw 'No active DNS adapters found'}
# Durable rollback journal before the first OS mutation. One record per line
# inside a hand-built array: PowerShell 5.1 cannot be trusted to nest arrays.
$json='['+(@($entries | ForEach-Object {ConvertTo-Json -InputObject $_ -Depth 5 -Compress}) -join ",`n")+']'
$tmp="$Journal.tmp"
[IO.File]::WriteAllText($tmp,$json,[Text.UTF8Encoding]::new($false))
$f=[IO.File]::Open($tmp,'Open','ReadWrite','None');try{$f.Flush($true)}finally{$f.Dispose()}
Move-Item -LiteralPath $tmp -Destination $Journal -Force
foreach($e in $entries){
 $a=Find-Adapter $e.Guid
 if(-not $a -or $a.Status -ne 'Up'){continue}
 $obj=Dns-Object $a.ifIndex $e.Family
 if(-not $obj){continue}
 $server=if($e.Family -eq 2){'127.0.0.1'}else{'::1'}
 $obj | Set-DnsClientServerAddress -ServerAddresses @($server)
}
Clear-DnsClientCache
