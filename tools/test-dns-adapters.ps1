# Runs the real adapter script with deterministic fake Windows cmdlets.
# ConvertFrom-Json is deliberately made non-enumerating, as in Windows PS 5.1.
$ErrorActionPreference='Stop'
$script:addresses=@{}
$script:guid='aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa'
function Get-NetAdapter { param([switch]$IncludeHidden)
 [pscustomobject]@{InterfaceGuid=$script:guid;ifIndex=7;Status='Up'}
}
function Get-DnsClientServerAddress { param($InterfaceIndex)
 foreach($f in @(2,23)){[pscustomobject]@{InterfaceIndex=7;AddressFamily=$f}}
}
function Get-ItemProperty { param($LiteralPath,$Name)
 [pscustomobject]@{NameServer=$(if($LiteralPath -match 'Tcpip6'){''}else{'8.8.8.8'})}
}
function Set-DnsClientServerAddress {
 param([Parameter(ValueFromPipeline=$true)]$InputObject,$ServerAddresses,[switch]$ResetServerAddresses)
 process { $script:addresses[[int]$InputObject.AddressFamily]=$(if($ResetServerAddresses){'automatic'}else{$ServerAddresses -join ','}) }
}
function Clear-DnsClientCache {}
function ConvertFrom-Json {
 param([Parameter(ValueFromPipeline=$true)]$InputObject)
 process { Write-Output -NoEnumerate (Microsoft.PowerShell.Utility\ConvertFrom-Json -InputObject $InputObject -NoEnumerate) }
}
$Journal=Join-Path ([IO.Path]::GetTempPath()) ('yescord-dns-test-'+[guid]::NewGuid()+'.json')
$adapterScript=Join-Path $PSScriptRoot '../internal/dnsproxy/adapters.ps1'
try {
 $Action='enable'; . $adapterScript
 if($script:addresses[2] -ne '127.0.0.1' -or $script:addresses[23] -ne '::1'){throw 'enable did not set IPv4 and IPv6 loopback'}
 $Action='refresh'; . $adapterScript
 $Action='restore'; . $adapterScript
 if($script:addresses[2] -ne '8.8.8.8' -or $script:addresses[23] -ne 'automatic'){throw 'restore did not preserve static IPv4 / automatic IPv6'}
 if(Test-Path $Journal){throw 'restore retained completed journal'}
 'PASS: enable, refresh, static IPv4 and automatic IPv6 restore with non-enumerating JSON'
} finally { Remove-Item $Journal -Force -ErrorAction SilentlyContinue; Remove-Item "$Journal.tmp" -Force -ErrorAction SilentlyContinue }
