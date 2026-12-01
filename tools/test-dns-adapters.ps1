# Runs the real adapter script with deterministic fake Windows cmdlets.
# ConvertFrom-Json is deliberately made non-enumerating, as in Windows PS 5.1.
$ErrorActionPreference='Stop'
$script:guid='aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa'
$script:state=@{2=@();23=@()}          # current DNS servers per family
$script:registry=@{2='8.8.8.8';23=''}  # NameServer registry value per family
function Get-NetAdapter { param([switch]$IncludeHidden)
 [pscustomobject]@{InterfaceGuid=$script:guid;ifIndex=7;Status='Up'}
}
function Get-DnsClientServerAddress { param($InterfaceIndex,$ErrorAction)
 foreach($f in @(2,23)){[pscustomobject]@{InterfaceIndex=7;InterfaceAlias='Ethernet';AddressFamily=$f;ServerAddresses=@($script:state[$f])}}
}
function Get-ItemProperty { param($LiteralPath,$Name,$ErrorAction)
 [pscustomobject]@{NameServer=$script:registry[$(if($LiteralPath -match 'Tcpip6'){23}else{2})]}
}
function Set-DnsClientServerAddress {
 param([Parameter(ValueFromPipeline=$true)]$InputObject,$ServerAddresses,[switch]$ResetServerAddresses)
 process {
  $f=[int]$InputObject.AddressFamily
  if($ResetServerAddresses){$script:state[$f]=@();$script:registry[$f]=''}
  else{$script:state[$f]=@($ServerAddresses);$script:registry[$f]=($ServerAddresses -join ',')}
 }
}
function Clear-DnsClientCache {}
function ConvertFrom-Json {
 param([Parameter(ValueFromPipeline=$true)]$InputObject)
 process { Write-Output -NoEnumerate (Microsoft.PowerShell.Utility\ConvertFrom-Json -InputObject $InputObject -NoEnumerate) }
}
function Assert($cond,$msg){if(-not $cond){throw $msg}}
function Servers($f){$script:state[$f] -join ','}
$Journal=Join-Path ([IO.Path]::GetTempPath()) ('yescord-dns-test-'+[guid]::NewGuid()+'.json')
$adapterScript=Join-Path $PSScriptRoot '../internal/dnsproxy/adapters.ps1'
try {
 # 1. Normal cycle: static IPv4, automatic IPv6.
 $script:state[2]=@('8.8.8.8')
 $Action='enable'; . $adapterScript
 Assert ((Servers 2) -eq '127.0.0.1' -and (Servers 23) -eq '::1') 'enable did not set loopback'
 $Action='refresh'; . $adapterScript
 $Action='refresh'; . $adapterScript
 $Action='restore'; . $adapterScript
 Assert ((Servers 2) -eq '8.8.8.8' -and (Servers 23) -eq '') 'restore lost static IPv4 / automatic IPv6'
 Assert (-not (Test-Path $Journal)) 'restore kept the journal'

 # 2. Journal as older builds left it: nested PS 5.1 shape, a vanished
 #    adapter, and later duplicates captured while loopback was already set.
 $script:state[2]=@('127.0.0.1');$script:state[23]=@('::1')
 $g='{'+$script:guid+'}'
 @"
[{"value":[{"Guid":"$g","Family":2,"Static":true,"Servers":["8.8.8.8"]},
           {"Guid":"$g","Family":23,"Static":false,"Servers":[]},
           {"Guid":"{bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb}","Family":2,"Static":false,"Servers":[]}],"Count":3},
 {"Guid":"$g","Family":2,"Static":true,"Servers":["127.0.0.1"]},
 {"Guid":"$g","Family":23,"Static":true,"Servers":["::1"]},
 {"Guid":["x","y"],"Family":2,"Static":false,"Servers":[]}]
"@ | Set-Content -LiteralPath $Journal
 $Action='restore'; . $adapterScript
 Assert ((Servers 2) -eq '8.8.8.8' -and (Servers 23) -eq '') "damaged journal not recovered: $(Servers 2) / $(Servers 23)"
 Assert (-not (Test-Path $Journal)) 'damaged journal still blocks'

 # 3. Unreadable journal: nothing may stay on the stopped resolver.
 $script:state[2]=@('127.0.0.1');$script:state[23]=@('::1')
 '{broken' | Set-Content -LiteralPath $Journal
 $Action='restore'; . $adapterScript
 Assert ((Servers 2) -eq '' -and (Servers 23) -eq '') 'unreadable journal left loopback DNS'
 Assert (-not (Test-Path $Journal)) 'unreadable journal still blocks'

 # 4. A leftover journal never blocks turning DNS on again.
 $script:state[2]=@('8.8.8.8');$script:registry[2]='8.8.8.8'
 '{broken' | Set-Content -LiteralPath $Journal
 $Action='enable'; . $adapterScript
 Assert ((Servers 2) -eq '127.0.0.1') 'leftover journal blocked enable'
 $Action='restore'; . $adapterScript
 Assert ((Servers 2) -eq '8.8.8.8') 'restore after leftover journal lost static DNS'

 # 5. Uninstall with no journal at all still clears loopback DNS.
 $script:state[2]=@('127.0.0.1')
 $Action='purge'; . $adapterScript
 Assert ((Servers 2) -eq '') 'purge left loopback DNS'

 # 6. A resolver someone else configured is left alone on plain restore.
 $script:state[2]=@('127.0.0.1')
 $Action='restore'; . $adapterScript
 Assert ((Servers 2) -eq '127.0.0.1') 'restore without a journal touched DNS'
 'PASS: cycle, damaged journal, unreadable journal, leftover journal, purge, no-journal restore'
} finally { Remove-Item $Journal,"$Journal.tmp","$Journal.last" -Force -ErrorAction SilentlyContinue }
