param(
  [string]$Binary = "$PSScriptRoot\..\..\build\jarmaster-windows-amd64.exe"
)

$ErrorActionPreference = 'Stop'
$Root = Resolve-Path (Join-Path $PSScriptRoot '..\..')
$TestId = if ($env:GITHUB_RUN_ID) { $env:GITHUB_RUN_ID } else { "local-$([guid]::NewGuid().ToString('N').Substring(0,8))" }
$InstallDir = "C:\jarmaster-headless-$TestId"
$JarService = "headless-hello-$TestId"
$JarDir = "C:\jarmaster-jar-$TestId"
$DbPassword = 'HeadlessPass1'

function Require-Admin {
  $principal = New-Object Security.Principal.WindowsPrincipal([Security.Principal.WindowsIdentity]::GetCurrent())
  if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw 'headless test requires Administrator'
  }
}

function Wait-Http([string]$Url, [int]$Attempts = 120) {
  for ($i = 0; $i -lt $Attempts; $i++) {
    try {
      Invoke-WebRequest -Uri $Url -UseBasicParsing -TimeoutSec 3 | Out-Null
      return
    } catch {
      Start-Sleep -Seconds 1
    }
  }
  Show-DeployLogs
  throw "HTTP not ready: $Url"
}

function Show-DeployLogs {
  $logDir = Join-Path $JarDir 'deploylog'
  if (Test-Path $logDir) {
    Get-ChildItem $logDir -ErrorAction SilentlyContinue | ForEach-Object {
      Write-Host "--- $($_.FullName) ---"
      Get-Content $_.FullName -Tail 60 -ErrorAction SilentlyContinue
    }
  }
  $wrapperLog = Join-Path $JarDir "$JarService.wrapper.log"
  if (Test-Path $wrapperLog) {
    Write-Host "--- $wrapperLog ---"
    Get-Content $wrapperLog -Tail 60 -ErrorAction SilentlyContinue
  }
  $outLog = Join-Path $JarDir "deploylog\$JarService.out.log"
  if (Test-Path $outLog) {
    Write-Host "--- $outLog ---"
    Get-Content $outLog -Tail 60 -ErrorAction SilentlyContinue
  }
}

function Cleanup {
  if (Test-Path (Join-Path $InstallDir 'jarmaster.exe')) {
    Push-Location $InstallDir
    try { & .\jarmaster.exe stop 2>$null } catch {}
    try { & .\jarmaster.exe uninstall 2>$null } catch {}
    Pop-Location
  }
  foreach ($svc in @('jarmaster-rabbitmq', 'jarmaster-redis', $JarService, 'jarmaster')) {
    $existing = Get-Service -Name $svc -ErrorAction SilentlyContinue
    if ($existing) {
      try { Stop-Service -Name $svc -Force -ErrorAction SilentlyContinue } catch {}
    }
  }
  Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $InstallDir, $JarDir
}

Require-Admin
Register-EngineEvent PowerShell.Exiting -Action { Cleanup } | Out-Null

if (-not (Test-Path $Binary)) { throw "missing binary: $Binary" }

Write-Host "==> prepare jarmaster ($TestId)"
New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
Copy-Item $Binary (Join-Path $InstallDir 'jarmaster.exe') -Force
Push-Location $InstallDir
& .\jarmaster.exe init
Pop-Location
Wait-Http 'http://127.0.0.1:18555/'

$helloJar = Join-Path $Root 'scripts/headless-test/fixtures/hello.jar'
if (-not (Test-Path $helloJar)) { throw "missing hello.jar fixture: $helloJar" }

Write-Host '==> install redis'
Push-Location $InstallDir
& .\jarmaster.exe install redis --password $DbPassword
Pop-Location

Write-Host '==> install rabbitmq'
Push-Location $InstallDir
& .\jarmaster.exe install rabbitmq --user headless --password $DbPassword
Pop-Location
$rabbit = Get-NetTCPConnection -LocalPort 5672 -ErrorAction SilentlyContinue
if (-not $rabbit) { throw 'RabbitMQ did not listen on 5672' }

Write-Host '==> deploy jar'
$DeployPort = Get-Random -Minimum 30000 -Maximum 50000
New-Item -ItemType Directory -Force -Path $JarDir | Out-Null
Copy-Item $helloJar (Join-Path $JarDir "$JarService.jar") -Force
$ProjectId = & (Join-Path $Root 'build/headless-seed-project.exe') `
  -install-dir $InstallDir -jar-dir $JarDir -service $JarService -port $DeployPort
Push-Location $InstallDir
& .\jarmaster.exe start jar $ProjectId
Pop-Location
Start-Sleep -Seconds 5
Wait-Http "http://127.0.0.1:$DeployPort/"
$response = Invoke-WebRequest -Uri "http://127.0.0.1:$DeployPort/" -UseBasicParsing
if ($response.Content.Trim() -ne 'ok') { throw 'jar health check failed' }

if ($env:GITHUB_STEP_SUMMARY) {
  Add-Content -Path $env:GITHUB_STEP_SUMMARY -Value "headless-test passed on windows ($TestId)"
}
Write-Host 'headless-test passed on windows'
Cleanup
