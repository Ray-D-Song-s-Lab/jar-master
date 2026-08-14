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
$RedisPort = Get-Random -Minimum 20000 -Maximum 40000
$RedisInstall = "C:\jarmaster-redis-headless-$TestId"
$NginxPort = Get-Random -Minimum 20000 -Maximum 40000
$NginxInstall = "C:\jarmaster-nginx-headless-$TestId"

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

function Test-TcpPort([string]$Address, [int]$Port) {
  $client = New-Object System.Net.Sockets.TcpClient
  try {
    $task = $client.ConnectAsync($Address, $Port)
    return $task.Wait(1000) -and $client.Connected
  } catch {
    return $false
  } finally {
    $client.Dispose()
  }
}

function Read-RedisLine([System.IO.Stream]$Stream) {
  $builder = New-Object System.Text.StringBuilder
  while ($true) {
    $byte = $Stream.ReadByte()
    if ($byte -lt 0) { throw 'Redis closed the connection before completing its response' }
    if ($byte -eq 13) {
      if ($Stream.ReadByte() -ne 10) { throw 'Redis returned an invalid line ending' }
      return $builder.ToString()
    }
    [void]$builder.Append([char]$byte)
  }
}

function Send-RedisCommand([System.IO.Stream]$Stream, [string[]]$Arguments) {
  $payload = New-Object System.Text.StringBuilder
  [void]$payload.Append("*$($Arguments.Count)`r`n")
  foreach ($argument in $Arguments) {
    $bytes = [System.Text.Encoding]::UTF8.GetBytes($argument)
    [void]$payload.Append("`$$($bytes.Length)`r`n$argument`r`n")
  }
  $encoded = [System.Text.Encoding]::UTF8.GetBytes($payload.ToString())
  $Stream.Write($encoded, 0, $encoded.Length)
  $Stream.Flush()

  $kind = $Stream.ReadByte()
  $line = Read-RedisLine $Stream
  if ($kind -eq [int][char]'+') { return $line }
  if ($kind -eq [int][char]'-') { throw "Redis error: $line" }
  if ($kind -eq [int][char]'$') {
    $length = [int]$line
    if ($length -eq -1) { return $null }
    $buffer = New-Object byte[] $length
    $offset = 0
    while ($offset -lt $length) {
      $read = $Stream.Read($buffer, $offset, $length - $offset)
      if ($read -le 0) { throw 'Redis closed the connection before completing a bulk response' }
      $offset += $read
    }
    if ($Stream.ReadByte() -ne 13 -or $Stream.ReadByte() -ne 10) { throw 'Redis returned an invalid bulk line ending' }
    return [System.Text.Encoding]::UTF8.GetString($buffer)
  }
  throw "Unsupported Redis response type: $([char]$kind)"
}

function Invoke-RedisCommand([int]$Port, [string]$Password, [string[]]$Arguments) {
  $client = New-Object System.Net.Sockets.TcpClient
  try {
    $client.Connect('127.0.0.1', $Port)
    $stream = $client.GetStream()
    $stream.ReadTimeout = 5000
    $stream.WriteTimeout = 5000
    if ((Send-RedisCommand $stream @('AUTH', $Password)) -ne 'OK') { throw 'Redis authentication failed' }
    return Send-RedisCommand $stream $Arguments
  } finally {
    $client.Dispose()
  }
}

function Wait-Redis([int]$Port) {
  for ($i = 0; $i -lt 60; $i++) {
    if (Test-TcpPort '127.0.0.1' $Port) { return }
    Start-Sleep -Seconds 1
  }
  throw "Redis did not listen on $Port"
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
  foreach ($svc in @('jarmaster-rabbitmq', 'jarmaster-redis', 'jarmaster-nginx', $JarService, 'jarmaster')) {
    $existing = Get-Service -Name $svc -ErrorAction SilentlyContinue
    if ($existing) {
      try { Stop-Service -Name $svc -Force -ErrorAction SilentlyContinue } catch {}
    }
  }
  foreach ($wrapper in @(
    (Join-Path $RedisInstall 'jarmaster-redis.exe'),
    (Join-Path $NginxInstall 'jarmaster-nginx.exe')
  )) {
    if (Test-Path $wrapper) {
      try { & $wrapper uninstall 2>$null } catch {}
    }
  }
  Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $InstallDir, $JarDir, $RedisInstall, $NginxInstall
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
& .\jarmaster.exe install redis --install-path $RedisInstall --port $RedisPort --password $DbPassword
Pop-Location
Wait-Redis $RedisPort
if ((Invoke-RedisCommand $RedisPort $DbPassword @('PING')) -ne 'PONG') { throw 'Redis PING failed' }
if ((Invoke-RedisCommand $RedisPort $DbPassword @('SET', 'headless-redis', 'persisted')) -ne 'OK') { throw 'Redis SET failed' }
if ((Invoke-RedisCommand $RedisPort $DbPassword @('GET', 'headless-redis')) -ne 'persisted') { throw 'Redis GET failed' }
if ((Get-Service -Name 'jarmaster-redis').Status -ne 'Running') { throw 'Redis service is not running' }
Write-Host '==> verify redis restart persistence'
& (Join-Path $RedisInstall 'jarmaster-redis.exe') restart
if ($LASTEXITCODE -ne 0) { throw 'Redis service restart failed' }
Wait-Redis $RedisPort
if ((Invoke-RedisCommand $RedisPort $DbPassword @('PING')) -ne 'PONG') { throw 'Redis authentication failed after restart' }
if ((Invoke-RedisCommand $RedisPort $DbPassword @('GET', 'headless-redis')) -ne 'persisted') { throw 'Redis data was not retained after restart' }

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

Write-Host '==> install nginx'
Push-Location $InstallDir
& .\jarmaster.exe install nginx --install-path $NginxInstall --port $NginxPort
Pop-Location
if ((Get-Service -Name 'jarmaster-nginx').Status -ne 'Running') { throw 'Nginx service is not running' }
Set-Content -Path (Join-Path $NginxInstall 'html\index.html') -Value 'nginx-static-ok' -NoNewline
$nginxConfig = @"
server {
    listen       $NginxPort;
    server_name  _;
    root  html;
    index index.html;

    location = /jarmaster-health {
        proxy_pass http://127.0.0.1:$DeployPort/;
    }
}
"@
Set-Content -Path (Join-Path $NginxInstall 'conf\conf.d\default.conf') -Value $nginxConfig -NoNewline
$nginxBinary = Join-Path $NginxInstall 'nginx.exe'
& $nginxBinary -p $NginxInstall -t
if ($LASTEXITCODE -ne 0) { throw 'Nginx configuration check failed' }
# The service owns nginx's Global reload event, so a process launched by the
# runner account cannot signal it. Restart through its WinSW wrapper instead.
& (Join-Path $NginxInstall 'jarmaster-nginx.exe') restart
if ($LASTEXITCODE -ne 0) { throw 'Nginx service restart failed' }
Wait-Http "http://127.0.0.1:$NginxPort/"
$static = Invoke-WebRequest -Uri "http://127.0.0.1:$NginxPort/" -UseBasicParsing
if ($static.Content.Trim() -ne 'nginx-static-ok') { throw 'Nginx static page check failed' }
$proxied = Invoke-WebRequest -Uri "http://127.0.0.1:$NginxPort/jarmaster-health" -UseBasicParsing
if ($proxied.Content.Trim() -ne 'ok') { throw 'Nginx reverse proxy check failed' }

if ($env:GITHUB_STEP_SUMMARY) {
  Add-Content -Path $env:GITHUB_STEP_SUMMARY -Value "headless-test passed on windows ($TestId)"
}
Write-Host 'headless-test passed on windows'
Cleanup
