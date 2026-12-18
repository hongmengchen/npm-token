param([Parameter(Mandatory)][string]$Bin)
& (Join-Path $PSScriptRoot "install-npm.ps1") -Bin $Bin
