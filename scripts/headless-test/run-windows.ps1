param(
  [string]$Binary = "$PSScriptRoot\..\..\build\jarmaster-windows-amd64.exe"
)

$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'lib\backup-tasks.ps1')
$Root = Resolve-Path (Join-Path $PSScriptRoot '..\..')
$TestId = if ($env:GITHUB_RUN_ID) { $env:GITHUB_RUN_ID } else { "local-$([guid]::NewGuid().ToString('N').Substring(0,8))" }
$InstallDir = "C:\jarmaster-headless-$TestId"
$JarService = "headless-hello-$TestId"
$JarDir = "C:\jarmaster-jar-$TestId"
$DbPassword = 'HeadlessPass1'
$RabbitMQPassword = $env:DEFAULT_PWD
if ([string]::IsNullOrWhiteSpace($RabbitMQPassword)) { throw 'DEFAULT_PWD is required for the bundled RabbitMQ default password' }
$RedisPort = Get-Random -Minimum 20000 -Maximum 40000
$RedisInstall = "C:\jarmaster-redis-headless-$TestId"
$NginxPort = Get-Random -Minimum 20000 -Maximum 40000
$NginxInstall = "C:\jarmaster-nginx-headless-$TestId"
$AdminPassword = 'abcd@1234'
$ApiBase = 'http://127.0.0.1:18555/api'
$MySQLPort = Get-Random -Minimum 20000 -Maximum 40000
$MySQLRoot = "C:\jarmaster-mysql-headless-$TestId"
$MySQLData = Join-Path $MySQLRoot 'data'
$MySQLBackupDir = "C:\jarmaster-mysql-backups-$TestId"
$MySQLZip = Join-Path $MySQLRoot 'mysql-8.4.11-winx64.zip'
$MySQLUrl = 'https://cdn.mysql.com/Downloads/MySQL-8.4/mysql-8.4.11-winx64.zip'
# Published on https://dev.mysql.com/downloads/mysql/8.4.html for this archive.
$MySQLMd5 = '2e833921898a9a030ea6bfe81bd811bc'
$MySQLSha256 = 'a492371d687d2bab088b0062581144a0044b8964baefdf4faa579292b423d25c'
$MySQLUser = 'jarmaster_ci'
$MySQLProcess = $null
$ApiSession = New-Object Microsoft.PowerShell.Commands.WebRequestSession
$PostgresScratchRoot = if ($env:RUNNER_TEMP) { $env:RUNNER_TEMP } else { 'C:\' }
$NativeTestRoot = Join-Path $PostgresScratchRoot "jarmaster-native-headless-$TestId"
$NativeState = Join-Path $NativeTestRoot 'state.json'
$PostgresTestRoot = Join-Path $PostgresScratchRoot "jarmaster-postgres-headless-$TestId"
$PostgresNewStartMarker = Join-Path $PostgresTestRoot 'fail-new-start.once'
$PostgresRollbackStartMarker = Join-Path $PostgresTestRoot 'fail-rollback-start.once'
$JarMasterService = 'jarmaster'
$JarMasterServiceRegistryPath = "HKLM:\SYSTEM\CurrentControlSet\Services\$JarMasterService"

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

function Set-JarMasterHeadlessServiceEnvironment {
  Write-Host '==> configure JarMaster Windows service test environment'
  if (-not (Test-Path -LiteralPath $JarMasterServiceRegistryPath)) {
    throw "JarMaster service registry key is missing: $JarMasterServiceRegistryPath"
  }
  $serviceEnvironment = [string[]]@(
    "JARMASTER_HEADLESS_FAIL_RESTORE_NEW_START_ONCE=$PostgresNewStartMarker",
    "JARMASTER_HEADLESS_FAIL_RESTORE_ROLLBACK_START_ONCE=$PostgresRollbackStartMarker"
  )
  New-ItemProperty `
    -LiteralPath $JarMasterServiceRegistryPath `
    -Name Environment `
    -PropertyType MultiString `
    -Value $serviceEnvironment `
    -Force | Out-Null

  $configuredEnvironment = Get-ItemPropertyValue `
    -LiteralPath $JarMasterServiceRegistryPath `
    -Name Environment `
    -ErrorAction Stop
  foreach ($entry in $serviceEnvironment) {
    if ($configuredEnvironment -notcontains $entry) {
      throw "JarMaster service environment was not persisted: $entry"
    }
  }

  $backupRegistry = 'HKLM:\SYSTEM\CurrentControlSet\Services\jarmaster-backup-postgres'
  New-ItemProperty -LiteralPath $backupRegistry -Name Environment -PropertyType MultiString -Value $serviceEnvironment -Force | Out-Null
  Restart-Service -Name 'jarmaster-backup-postgres' -Force -ErrorAction Stop
  Stop-Service -Name $JarMasterService -Force -ErrorAction Stop
  (Get-Service -Name $JarMasterService -ErrorAction Stop).WaitForStatus(
    [System.ServiceProcess.ServiceControllerStatus]::Stopped,
    [TimeSpan]::FromSeconds(30)
  )
  Start-Service -Name $JarMasterService -ErrorAction Stop
}

function Get-HttpBody([string]$Url, [int]$Attempts = 10) {
  $lastError = $null
  for ($i = 0; $i -lt $Attempts; $i++) {
    try {
      return (Invoke-WebRequest -Uri $Url -UseBasicParsing -TimeoutSec 10).Content.Trim()
    } catch {
      $lastError = $_
      Start-Sleep -Seconds 1
    }
  }
  throw "HTTP request failed: $Url ($($lastError.Exception.Message))"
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

function Show-MySQLLogs {
  if (-not (Test-Path $MySQLData)) { return }
  Get-ChildItem -Path $MySQLData -Filter '*.err' -ErrorAction SilentlyContinue | ForEach-Object {
    Write-Host "--- $($_.FullName) ---"
    Get-Content $_.FullName -Tail 300 -ErrorAction SilentlyContinue
  }
}

function Invoke-Api([string]$Path, [hashtable]$Body = @{}) {
  $response = Invoke-BackupSubmission $Path $Body
  $response = Wait-BackupTaskResult $Path $response
  if ($response.code -ne 0) { throw "API $Path failed: $($response.msg)" }
  return $response
}

function Assert-ApiError([string]$Path, [hashtable]$Body = @{}) {
  $response = Invoke-BackupSubmission $Path $Body
  if ($response.code -eq 0) { throw "API $Path unexpectedly succeeded" }
  return $response
}

function Login-Api {
  $response = Invoke-RestMethod -Method Post -Uri "$ApiBase/auth/login" -WebSession $ApiSession -ContentType 'application/json' -Body '{"username":"admin","password":"abcd@1234"}'
  if ($response.code -ne 0) { throw "API login failed: $($response.msg)" }
}

function Wait-MySQL {
  for ($i = 0; $i -lt 60; $i++) {
    if (Test-TcpPort '127.0.0.1' $MySQLPort) { return }
    if ($MySQLProcess -and $MySQLProcess.HasExited) { throw 'temporary MySQL process exited during startup' }
    Start-Sleep -Seconds 1
  }
  throw "temporary MySQL did not listen on $MySQLPort"
}

function Invoke-MySQL([string]$Sql) {
  $output = & $script:MySQLCli '--protocol=TCP' '-h127.0.0.1' "-P$MySQLPort" "-u$MySQLUser" "--password=$DbPassword" '-N' '-B' '-e' $Sql
  if ($LASTEXITCODE -ne 0) { throw "MySQL command failed: $Sql" }
  return ($output | Out-String).Trim()
}

function Start-TemporaryMySQL {
  New-Item -ItemType Directory -Force -Path $MySQLRoot | Out-Null
  Write-Host '==> download temporary MySQL Server for Windows backup test'
  Invoke-WebRequest -Uri $MySQLUrl -OutFile $MySQLZip
  $actualMd5 = (Get-FileHash -Path $MySQLZip -Algorithm MD5).Hash.ToLowerInvariant()
  if ($actualMd5 -ne $MySQLMd5) { throw "MySQL ZIP MD5 mismatch: $actualMd5" }
  $sha256 = (Get-FileHash -Path $MySQLZip -Algorithm SHA256).Hash.ToLowerInvariant()
  if ($sha256 -ne $MySQLSha256) { throw "MySQL ZIP SHA-256 mismatch: $sha256" }
  Expand-Archive -Path $MySQLZip -DestinationPath $MySQLRoot -Force
  $serverDir = Get-ChildItem -Path $MySQLRoot -Directory | Where-Object { $_.Name -like 'mysql-8.4.*-winx64' } | Select-Object -First 1
  if (-not $serverDir) { throw 'expanded MySQL Server directory was not found' }
  $script:MySQLD = Join-Path $serverDir.FullName 'bin\mysqld.exe'
  $script:MySQLCli = Join-Path $serverDir.FullName 'bin\mysql.exe'
  $ini = Join-Path $MySQLRoot 'my.ini'
  $serverPath = $serverDir.FullName -replace '\\', '/'
  $dataPath = $MySQLData -replace '\\', '/'
  @"
[mysqld]
basedir=$serverPath
datadir=$dataPath
port=$MySQLPort
bind-address=127.0.0.1
named_pipe=ON
server-id=1
log-bin=$dataPath/binlog
binlog_expire_logs_seconds=604800
"@ | Set-Content -Path $ini -NoNewline
  $initializeOutput = & $MySQLD "--defaults-file=$ini" --initialize-insecure --console 2>&1
  if ($LASTEXITCODE -ne 0) {
    $initializeOutput | ForEach-Object { Write-Host $_ }
    Show-MySQLLogs
    throw 'temporary MySQL initialization failed'
  }
  $script:MySQLProcess = Start-Process -FilePath $MySQLD -ArgumentList "--defaults-file=$ini" -PassThru -WindowStyle Hidden
  Wait-MySQL
  # The initialized account is root@localhost.  Bootstrap through the local
  # named pipe, then switch the test to the explicit TCP 127.0.0.1 account.
  & $MySQLCli '--protocol=PIPE' '-uroot' '-e' "CREATE USER '$MySQLUser'@'127.0.0.1' IDENTIFIED BY '$DbPassword'; GRANT ALL PRIVILEGES ON *.* TO '$MySQLUser'@'127.0.0.1' WITH GRANT OPTION; FLUSH PRIVILEGES;"
  if ($LASTEXITCODE -ne 0) { throw 'temporary MySQL user setup failed' }
}

function Cleanup {
  if ($Error.Count -gt 0) {
    Write-Host '==> headless failure diagnostics'
    Show-DeployLogs
    Show-MySQLLogs
  }
  if (Test-Path -LiteralPath $NativeState) {
    $state = Get-Content -LiteralPath $NativeState -Raw | ConvertFrom-Json
    foreach ($id in @($state.ID, $state.OtherID)) {
      if ($id -cmatch '^[a-f0-9]{20}$') {
        $nativeSvc = "jarmaster-native-$id"
        if ($Error.Count -gt 0) {
          Get-ChildItem -Path (Join-Path $InstallDir "run/native-services/$id/logs/*.log") -ErrorAction SilentlyContinue |
            ForEach-Object { Write-Host "=== $($_.Name) ==="; Get-Content -LiteralPath $_.FullName -Tail 80 }
        }
        Stop-Service -Name $nativeSvc -ErrorAction SilentlyContinue
        if (Get-Service -Name $nativeSvc -ErrorAction SilentlyContinue) { & sc.exe delete $nativeSvc | Out-Null }
      }
    }
  }
  Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $NativeTestRoot
  if ($MySQLProcess -and -not $MySQLProcess.HasExited) {
    Stop-Process -Id $MySQLProcess.Id -Force -ErrorAction SilentlyContinue
  }
  if (Test-Path -LiteralPath $JarMasterServiceRegistryPath) {
    Remove-ItemProperty -LiteralPath $JarMasterServiceRegistryPath -Name Environment -ErrorAction SilentlyContinue
  }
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
  Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $InstallDir, $JarDir, $RedisInstall, $NginxInstall, $MySQLRoot, $MySQLBackupDir
  Remove-Item Env:JARMASTER_HEADLESS_FAIL_RESTORE_NEW_START_ONCE -ErrorAction SilentlyContinue
  Remove-Item Env:JARMASTER_HEADLESS_FAIL_RESTORE_ROLLBACK_START_ONCE -ErrorAction SilentlyContinue
}

Require-Admin
Register-EngineEvent PowerShell.Exiting -Action { Cleanup } | Out-Null

# Publish stable marker paths before launching JarMaster. The same values are
# also written to the Windows service's Environment value after registration,
# because SCM services do not inherit this PowerShell process environment.
Remove-Item $PostgresNewStartMarker, $PostgresRollbackStartMarker -Force -ErrorAction SilentlyContinue
$env:JARMASTER_HEADLESS_FAIL_RESTORE_NEW_START_ONCE = $PostgresNewStartMarker
$env:JARMASTER_HEADLESS_FAIL_RESTORE_ROLLBACK_START_ONCE = $PostgresRollbackStartMarker

if (-not (Test-Path $Binary)) { throw "missing binary: $Binary" }

Write-Host "==> prepare jarmaster ($TestId)"
New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
Copy-Item $Binary (Join-Path $InstallDir 'jarmaster.exe') -Force
Copy-Item (Join-Path (Split-Path $Binary) 'backup-worker-windows-amd64.exe') (Join-Path $InstallDir 'backup-worker-windows-amd64.exe') -Force
Push-Location $InstallDir
& .\jarmaster.exe init
Pop-Location
Set-JarMasterHeadlessServiceEnvironment
Wait-Http 'http://127.0.0.1:18555/'
Login-Api

Write-Host '==> verify independent binary service deployment'
New-Item -ItemType Directory -Force -Path $NativeTestRoot | Out-Null
$nativeFirst = Join-Path $NativeTestRoot 'native-v1.exe'
$nativeSecond = Join-Path $NativeTestRoot 'native-v2.exe'
& go -C $Root build -o $nativeFirst ./scripts/headless-test/fixtures/native-service
if ($LASTEXITCODE -ne 0) { throw 'Could not build native service fixture v1' }
& go -C $Root build -ldflags '-X main.version=fixture-v2' -o $nativeSecond ./scripts/headless-test/fixtures/native-service
if ($LASTEXITCODE -ne 0) { throw 'Could not build native service fixture v2' }
& go -C $Root run ./scripts/headless-test/native-service -root $InstallDir -state $NativeState -first $nativeFirst -second $nativeSecond
if ($LASTEXITCODE -ne 0) { throw 'Native service deployment integration test failed' }
& go -C $Root run ./scripts/headless-test/native-service -phase war -root $InstallDir
if ($LASTEXITCODE -ne 0) { throw 'War deployment smoke test failed' }

Write-Host '==> disable database backup schedulers for deterministic headless setup'
Invoke-Api 'mysql/backup/config/save' @{ enabled = $false } | Out-Null
Invoke-Api 'postgres/backup/config/save' @{ enabled = $false; stopServiceOnRestore = $true } | Out-Null

Write-Host '==> verify PostgreSQL Windows full/incremental/PITR/rollback integration'
& (Join-Path $Root 'scripts/headless-test/run-windows-postgres.ps1') `
  -Root $Root `
  -TestId $TestId `
  -ApiBase $ApiBase `
  -AdminPassword $AdminPassword `
  -JarDir $JarDir `
  -InstallDir $InstallDir
if ($LASTEXITCODE -ne 0) { throw 'Windows PostgreSQL headless integration test failed' }

Start-TemporaryMySQL
Write-Host '==> verify MySQL backup API rejects disabled and unbased incremental runs'
Assert-ApiError 'mysql/backup/run' @{ type = 'full' } | Out-Null
Invoke-Api 'mysql/connection/save' @{ host = '127.0.0.1'; port = "$MySQLPort"; user = $MySQLUser; password = $DbPassword } | Out-Null
Invoke-Api 'mysql/backup/config/save' @{ enabled = $true; backupDir = $MySQLBackupDir; fullIntervalDays = 7; fullAtHour = 1; incrementalIntervalMinutes = 5; retainFullSets = 2; compress = $false; linuxThrottleMBps = 0; stopServiceOnRestore = $false } | Out-Null
Assert-ApiError 'mysql/backup/run' @{ type = 'incremental' } | Out-Null

Write-Host '==> verify MySQL full, binlog incremental, and restore through management API'
Invoke-MySQL 'CREATE DATABASE ci_backup; CREATE TABLE ci_backup.records (id INT PRIMARY KEY, value_text VARCHAR(64)); INSERT INTO ci_backup.records VALUES (1, "baseline");' | Out-Null
Invoke-Api 'mysql/backup/run' @{ type = 'full' } | Out-Null
$backupList = Invoke-Api 'mysql/backup/list'
$set = @($backupList.data.sets | Where-Object { $_.status -eq 'active' })[0]
if (-not $set) { throw 'active full backup set was not recorded' }
$setId = $set.setID
# The on-disk directory is named after a timestamp tag, not the set ID, so the
# recorded backupDir is the only reliable path to the set's artifacts.
$setRoot = $set.backupDir
if ([string]::IsNullOrWhiteSpace($setRoot)) { throw 'full backup set did not record a backup directory' }
$runs = @($backupList.data.runs.PSObject.Properties[$setId].Value)
$fullRun = @($runs | Where-Object { $_.type -eq 'full' -and $_.status -eq 'success' })[0]
if (-not $fullRun -or [string]::IsNullOrWhiteSpace($fullRun.binlogFile) -or $fullRun.sizeBytes -le 0) { throw 'full backup record is incomplete' }

Invoke-MySQL 'INSERT INTO ci_backup.records VALUES (2, "incremental");' | Out-Null
Invoke-Api 'mysql/backup/run' @{ type = 'incremental' } | Out-Null
$backupList = Invoke-Api 'mysql/backup/list'
$runs = @($backupList.data.runs.PSObject.Properties[$setId].Value)
$incrementalRun = @($runs | Where-Object { $_.type -eq 'incremental' -and $_.status -eq 'success' })[0]
if (-not $incrementalRun -or [string]::IsNullOrWhiteSpace($incrementalRun.checksum)) { throw 'incremental binlog archive was not recorded' }
$manifest = Join-Path $setRoot 'manifest.json'
if (-not (Test-Path $manifest) -or -not (Get-ChildItem (Join-Path $setRoot 'binlog') -File -ErrorAction SilentlyContinue)) { throw "Windows backup manifest or binlog archive is missing (set root: $setRoot)" }
$status = Invoke-Api 'mysql/backup/status'
if (-not $status.data.binlogHealthy) { throw "Windows binlog health check failed: $($status.data.binlogHealthMessage)" }

Invoke-MySQL 'INSERT INTO ci_backup.records VALUES (99, "not-backed-up");' | Out-Null
Assert-ApiError 'mysql/backup/restore' @{ setId = $setId; confirmPassword = 'wrong-password'; pointInTime = '' } | Out-Null
Invoke-Api 'mysql/backup/restore' @{ setId = $setId; confirmPassword = $AdminPassword; pointInTime = '' } | Out-Null
if ((Invoke-MySQL 'SELECT GROUP_CONCAT(CONCAT(id, ":", value_text) ORDER BY id SEPARATOR ",") FROM ci_backup.records;') -ne '1:baseline,2:incremental') { throw 'Windows restore did not reproduce the full and incremental state' }
Invoke-Api 'mysql/backup/delete' @{ setId = $setId } | Out-Null
if (Test-Path $setRoot) { throw 'Windows backup directory was not deleted' }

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
& .\jarmaster.exe install rabbitmq
Pop-Location
$rabbit = Get-NetTCPConnection -LocalPort 5672 -ErrorAction SilentlyContinue
if (-not $rabbit) { throw 'RabbitMQ did not listen on 5672' }
$rabbitCredentials = [Convert]::ToBase64String([Text.Encoding]::ASCII.GetBytes("admin:$RabbitMQPassword"))
Invoke-WebRequest -Uri 'http://127.0.0.1:15672/api/overview' -Headers @{ Authorization = "Basic $rabbitCredentials" } -UseBasicParsing -TimeoutSec 10 | Out-Null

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
if ((Get-HttpBody "http://127.0.0.1:$DeployPort/") -ne 'ok') { throw 'jar health check failed' }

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
if ((Get-HttpBody "http://127.0.0.1:$NginxPort/") -ne 'nginx-static-ok') { throw 'Nginx static page check failed' }
if ((Get-HttpBody "http://127.0.0.1:$NginxPort/jarmaster-health") -ne 'ok') { throw 'Nginx reverse proxy check failed' }

if ($env:GITHUB_STEP_SUMMARY) {
  Add-Content -Path $env:GITHUB_STEP_SUMMARY -Value "headless-test passed on windows ($TestId)"
}
Write-Host 'headless-test passed on windows'
Cleanup
