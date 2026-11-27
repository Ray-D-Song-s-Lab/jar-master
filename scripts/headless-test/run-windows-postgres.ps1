param(
  [Parameter(Mandatory = $true)]
  [string]$Root,
  [Parameter(Mandatory = $true)]
  [string]$TestId,
  [Parameter(Mandatory = $true)]
  [string]$ApiBase,
  [Parameter(Mandatory = $true)]
  [string]$AdminPassword,
  [string]$JarDir = '',
  [string]$InstallDir = ''
)

$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'lib\backup-tasks.ps1')

$PostgresScratchRoot = if ($env:RUNNER_TEMP) { $env:RUNNER_TEMP } else { 'C:\' }
$PostgresRoot = Join-Path $PostgresScratchRoot "jarmaster-postgres-headless-$TestId"
$PostgresClientRoot = Join-Path $PostgresRoot 'client'
$PostgresData = Join-Path $PostgresRoot 'data'
$PostgresTablespace = Join-Path $PostgresRoot 'tablespace'
$PostgresBackupDir = Join-Path $PostgresScratchRoot "jarmaster-postgres-backups-$TestId"
$PostgresService = "jarmaster-pg-headless-$TestId"
$PostgresPort = Get-Random -Minimum 20000 -Maximum 40000
$PostgresPassword = 'HeadlessPass1'
$PitrWalSegmentBytes = [int64](16 * 1024 * 1024)
$PostgresZip = Join-Path $Root 'resources\postgres-client\windows-amd64.zip'
$HostsPath = Join-Path $env:SystemRoot 'System32\drivers\etc\hosts'
$RemoteHost = "pg-headless-$TestId"
$ApiSession = New-Object Microsoft.PowerShell.Commands.WebRequestSession
$ServiceRegistered = $false
$Failure = $false
$HostsOriginal = $null
$PostgresBin = $null
$InitDb = $null
$PgCtl = $null
$Psql = $null
$PgIsReady = $null
$script:PgControlData = $null
$script:PgReceiveWal = $null
$script:PitrWalProcess = $null
$script:PitrWalSlot = $null
$script:PitrWalDir = $null
$script:PitrWalErrorLog = $null
$ConfigMarker = "# jarmaster-headless-config-marker-$TestId"
$HbaMarker = "# jarmaster-headless-hba-marker-$TestId"

function Assert-True([bool]$Condition, [string]$Message) {
  if (-not $Condition) { throw $Message }
}

function Assert-Contains([string]$Value, [string]$Needle, [string]$Message) {
  Assert-True ($Value -like "*$Needle*") "$Message (value: $Value)"
}

function Assert-NonEmpty([string]$Value, [string]$Message) {
  Assert-True (-not [string]::IsNullOrWhiteSpace($Value)) $Message
}

function Write-Utf8Json([string]$Path, $Value) {
  $encoding = New-Object System.Text.UTF8Encoding($false)
  [System.IO.File]::WriteAllText($Path, ($Value | ConvertTo-Json -Depth 20), $encoding)
}

function Require-Admin {
  $principal = New-Object Security.Principal.WindowsPrincipal([Security.Principal.WindowsIdentity]::GetCurrent())
  if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw 'Windows PostgreSQL headless test requires Administrator'
  }
}

function Invoke-Api([string]$Path, [hashtable]$Body = @{}) {
  $json = $Body | ConvertTo-Json -Compress -Depth 20
  $deadline = (Get-Date).AddMinutes(2)
  while ($true) {
    $response = Invoke-BackupSubmission $Path $Body
    $response = Wait-BackupTaskResult $Path $response
    if ($response.code -eq 0) { return $response }
    if ("$($response.msg)" -like '*正在运行*' -and (Get-Date) -lt $deadline) {
      Start-Sleep -Seconds 2
      continue
    }
    throw "API $Path failed: $($response.msg)"
  }
}

function Invoke-ApiError([string]$Path, [hashtable]$Body = @{}) {
  $json = $Body | ConvertTo-Json -Compress -Depth 20
  $response = Invoke-BackupSubmission $Path $Body
  $response = Wait-BackupTaskResult $Path $response
  if ($response.code -eq 0) { throw "API $Path unexpectedly succeeded" }
  return $response
}

function Assert-ApiError([string]$Path, [hashtable]$Body = @{}) {
  return Invoke-ApiError $Path $Body
}

function Login-Api {
  $response = Invoke-RestMethod -Method Post -Uri "$ApiBase/auth/login" -WebSession $ApiSession -ContentType 'application/json' -Body '{"username":"admin","password":"abcd@1234"}'
  if ($response.code -ne 0) { throw "API login failed: $($response.msg)" }
}

function Expand-PostgresClient {
  Assert-True (Test-Path $PostgresZip) "missing PostgreSQL Windows client bundle: $PostgresZip"
  New-Item -ItemType Directory -Force -Path $PostgresClientRoot | Out-Null
  Expand-Archive -Path $PostgresZip -DestinationPath $PostgresClientRoot -Force
  $init = Get-ChildItem -Path $PostgresClientRoot -Filter 'initdb.exe' -Recurse | Select-Object -First 1
  Assert-True ($null -ne $init) 'initdb.exe was not found in the PostgreSQL client bundle'
  $script:PostgresBin = $init.DirectoryName
  $script:InitDb = Join-Path $script:PostgresBin 'initdb.exe'
  $script:PgCtl = Join-Path $script:PostgresBin 'pg_ctl.exe'
  $script:Psql = Join-Path $script:PostgresBin 'psql.exe'
  $script:PgIsReady = Join-Path $script:PostgresBin 'pg_isready.exe'
  $script:PgControlData = Join-Path $script:PostgresBin 'pg_controldata.exe'
  $script:PgReceiveWal = Join-Path $script:PostgresBin 'pg_receivewal.exe'
  foreach ($tool in @($script:PgCtl, $script:Psql, $script:PgIsReady, $script:PgControlData, $script:PgReceiveWal, (Join-Path $script:PostgresBin 'postgres.exe'))) {
    Assert-True (Test-Path $tool) "PostgreSQL client bundle is missing $tool"
  }
}

function Invoke-Pg([string]$Sql, [switch]$Raw) {
  $previous = $env:PGPASSWORD
  $env:PGPASSWORD = $PostgresPassword
  try {
    $output = & $script:Psql -h 127.0.0.1 -p $PostgresPort -U postgres -d postgres -v ON_ERROR_STOP=1 -At -c $Sql 2>&1
    if ($LASTEXITCODE -ne 0) {
      throw "PostgreSQL command failed: $Sql`n$($output | Out-String)"
    }
    if ($Raw) { return $output }
    return ($output | Out-String).Trim()
  } finally {
    if ($null -eq $previous) {
      Remove-Item Env:PGPASSWORD -ErrorAction SilentlyContinue
    } else {
      $env:PGPASSWORD = $previous
    }
  }
}

function Get-PgQuery([string]$Sql) {
  return (Invoke-Pg $Sql).Trim()
}

function Wait-Postgres([int]$Attempts = 120) {
  for ($i = 0; $i -lt $Attempts; $i++) {
    try {
      $service = Get-Service -Name $PostgresService -ErrorAction Stop
      if ($service.Status -eq 'Running') {
        $previous = $env:PGPASSWORD
        $env:PGPASSWORD = $PostgresPassword
        try {
          & $script:PgIsReady -h 127.0.0.1 -p $PostgresPort -U postgres -d postgres *> $null
          if ($LASTEXITCODE -eq 0) {
            Invoke-Pg 'select 1' | Out-Null
            return
          }
        } finally {
          if ($null -eq $previous) {
            Remove-Item Env:PGPASSWORD -ErrorAction SilentlyContinue
          } else {
            $env:PGPASSWORD = $previous
          }
        }
      }
    } catch {
      # The service can be in StartPending while PostgreSQL is booting.
    }
    Start-Sleep -Seconds 1
  }
  throw "PostgreSQL service $PostgresService did not become ready on port $PostgresPort"
}

function Start-Postgres {
  Start-Service -Name $PostgresService
  Wait-Postgres
}

function Stop-Postgres {
  $service = Get-Service -Name $PostgresService -ErrorAction SilentlyContinue
  if ($service -and $service.Status -ne 'Stopped') {
    Stop-Service -Name $PostgresService -Force -ErrorAction SilentlyContinue
    for ($i = 0; $i -lt 60; $i++) {
      $service = Get-Service -Name $PostgresService -ErrorAction SilentlyContinue
      if (-not $service -or $service.Status -eq 'Stopped') { return }
      Start-Sleep -Milliseconds 500
    }
  }
}

function Initialize-Postgres {
  New-Item -ItemType Directory -Force -Path $PostgresRoot, $PostgresTablespace | Out-Null
  $currentUser = [System.Security.Principal.WindowsIdentity]::GetCurrent().Name
  & icacls.exe $PostgresRoot /grant "${currentUser}:(OI)(CI)F" /T /C /Q | Out-Null
  if ($LASTEXITCODE -gt 1) { throw 'failed to grant the runner user access to PostgreSQL test data' }
  $passwordFile = Join-Path $PostgresRoot 'postgres-password.txt'
  Set-Content -Path $passwordFile -Value $PostgresPassword -NoNewline
  & $script:InitDb -D $PostgresData -U postgres --pwfile=$passwordFile --auth-host=scram-sha-256 --auth-local=scram-sha-256 --no-locale --encoding=UTF8 2>&1 | ForEach-Object { Write-Host $_ }
  if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL initdb failed' }
  Remove-Item $passwordFile -Force -ErrorAction SilentlyContinue

  $configPath = Join-Path $PostgresData 'postgresql.conf'
  @"
listen_addresses = '127.0.0.1'
port = $PostgresPort
wal_level = replica
summarize_wal = on
max_wal_senders = 10
max_replication_slots = 10
logging_collector = on
log_directory = 'log'
log_filename = 'postgresql-%Y-%m-%d_%H%M%S.log'
log_connections = on
log_disconnections = on
log_replication_commands = on
log_line_prefix = '%m [%p] %u@%d app=%a client=%h '
"@ | Add-Content -Path $configPath
  Add-Content -Path $configPath -Value $ConfigMarker
  Set-Content -Path (Join-Path $PostgresData 'postgresql.auto.conf') -Value $ConfigMarker
  Add-Content -Path (Join-Path $PostgresData 'pg_hba.conf') -Value "`nhost all postgres 127.0.0.1/32 scram-sha-256`nhost replication postgres 127.0.0.1/32 scram-sha-256`n$HbaMarker`n"
  New-Item -ItemType Directory -Force -Path (Join-Path $PostgresData 'log') | Out-Null

  & icacls.exe $PostgresRoot /grant 'SYSTEM:(OI)(CI)F' /T /C | Out-Null
  if ($LASTEXITCODE -gt 1) { throw 'failed to grant the Windows service account access to PostgreSQL test data' }

  & $script:PgCtl register -N $PostgresService -D $PostgresData -S demand 2>&1 | ForEach-Object { Write-Host $_ }
  if ($LASTEXITCODE -ne 0) { throw "pg_ctl register failed for $PostgresService" }
  $script:ServiceRegistered = $true
  Start-Postgres
}

function Invoke-ServiceApi([string]$Action) {
  Invoke-Api 'postgres/service' @{ action = $Action } | Out-Null
  if ($Action -eq 'stop') {
    for ($i = 0; $i -lt 60; $i++) {
      $service = Get-Service -Name $PostgresService -ErrorAction SilentlyContinue
      if ($service -and $service.Status -eq 'Stopped') { return }
      Start-Sleep -Milliseconds 500
    }
    throw "PostgreSQL service did not stop after API action $Action"
  }
  Wait-Postgres
}

function Save-PostgresConnection([string]$TargetHost = '127.0.0.1', [string]$ServiceName = $PostgresService, [string]$DataPath = $PostgresData) {
  Invoke-Api 'postgres/connection/save' @{
    host = $TargetHost
    port = "$PostgresPort"
    user = 'postgres'
    password = $PostgresPassword
    tlsMode = 'disabled'
    serviceName = $ServiceName
    dataPath = $DataPath
  } | Out-Null
}

function Save-BackupConfig([bool]$Enabled = $true, [bool]$StopService = $true) {
  Invoke-Api 'postgres/backup/config/save' @{
    enabled = $Enabled
    mode = 'physical'
    backupDir = $PostgresBackupDir
    fullIntervalDays = 7
    fullAtHour = 1
    incrementalIntervalMinutes = 5
    retainFullSets = 4
    stopServiceOnRestore = $StopService
  } | Out-Null
}

function Get-BackupList {
  return (Invoke-Api 'postgres/backup/list').data
}

function Get-SetById($List, [string]$SetId) {
  return @($List.sets | Where-Object { $_.setID -eq $SetId })[0]
}

function Get-RunsBySet($List, [string]$SetId) {
  $property = $List.runs.PSObject.Properties[$SetId]
  if ($null -eq $property) { return @() }
  return @($property.Value)
}

function Get-NewSet($BeforeIds, $List) {
  return @($List.sets | Where-Object { $_.status -eq 'active' -and $BeforeIds -notcontains $_.setID } | Select-Object -First 1)[0]
}

function Get-SetRoot([string]$SetId, $List = $null) {
  if ($null -eq $List) { $List = Get-BackupList }
  $set = Get-SetById $List $SetId
  Assert-True ($null -ne $set) "backup set not found: $SetId"
  Assert-True (-not [string]::IsNullOrWhiteSpace($set.backupDir)) "backup set has no backup directory: $SetId"
  return $set.backupDir
}

function Wait-PostgresRecoveryComplete {
  for ($i = 0; $i -lt 120; $i++) {
    try {
      if ((Get-PgQuery 'select pg_is_in_recovery()') -eq 'f') { return }
    } catch {}
    Start-Sleep -Seconds 1
  }
  throw 'PostgreSQL did not leave recovery in time'
}

function Switch-WalAndWait([switch]$ReturnWalFile) {
  Invoke-Pg 'select pg_switch_wal()' | Out-Null
  Start-Sleep -Seconds 3
  if ($ReturnWalFile) {
    return Get-PgQuery "select pg_walfile_name(pg_current_wal_lsn() - 1)"
  }
}

function Start-PitrWalCapture([string]$SetId) {
  Assert-True ($null -eq $script:PitrWalProcess) 'PITR WAL capture is already running'
  $script:PitrWalDir = Join-Path $PostgresRoot 'pitr-wal'
  $script:PitrWalErrorLog = Join-Path $PostgresRoot 'pitr-wal-receive.log'
  New-Item -ItemType Directory -Force -Path $script:PitrWalDir | Out-Null
  Remove-Item $script:PitrWalErrorLog -Force -ErrorAction SilentlyContinue

  # PostgreSQL limits replication slot names to NAMEDATALEN - 1 (63) bytes.
  # The backup set UUID is too long, while the per-run test id is unique here.
  $script:PitrWalSlot = "jarmaster_pitr_$TestId"
  Invoke-Pg "select pg_create_physical_replication_slot('$($script:PitrWalSlot)')" | Out-Null

  $arguments = @(
    '-w',
    '-D', $script:PitrWalDir,
    '-h', '127.0.0.1',
    '-p', "$PostgresPort",
    '-U', 'postgres',
    "--slot=$($script:PitrWalSlot)",
    '--no-loop',
    '--synchronous'
  )
  $argumentLine = ($arguments | ForEach-Object { '"' + $_ + '"' }) -join ' '
  $previous = $env:PGPASSWORD
  $previousApplicationName = $env:PGAPPNAME
  $env:PGPASSWORD = $PostgresPassword
  $env:PGAPPNAME = "jarmaster-pitr-receive-$TestId"
  try {
    $script:PitrWalProcess = Start-Process -FilePath $script:PgReceiveWal -ArgumentList $argumentLine -WorkingDirectory $script:PostgresBin -RedirectStandardError $script:PitrWalErrorLog -WindowStyle Hidden -PassThru
  } finally {
    if ($null -eq $previous) {
      Remove-Item Env:PGPASSWORD -ErrorAction SilentlyContinue
    } else {
      $env:PGPASSWORD = $previous
    }
    if ($null -eq $previousApplicationName) {
      Remove-Item Env:PGAPPNAME -ErrorAction SilentlyContinue
    } else {
      $env:PGAPPNAME = $previousApplicationName
    }
  }
  Start-Sleep -Seconds 2
  if ($script:PitrWalProcess.HasExited) {
    $details = if (Test-Path $script:PitrWalErrorLog) { Get-Content -Raw $script:PitrWalErrorLog } else { 'no pg_receivewal output' }
    throw "pg_receivewal failed to start: $details"
  }
}

function Get-PitrWalReceiverProcesses {
  if (-not $script:PgReceiveWal) { return @() }
  $expectedPath = [System.IO.Path]::GetFullPath($script:PgReceiveWal)
  return @(Get-CimInstance Win32_Process -Filter "Name = 'pg_receivewal.exe'" -ErrorAction SilentlyContinue | Where-Object {
    $commandLine = [string]$_.CommandLine
    $imagePath = [string]$_.ExecutablePath
    $pathMatches = $false
    if ($imagePath) {
      try { $pathMatches = ([System.IO.Path]::GetFullPath($imagePath) -ieq $expectedPath) } catch {}
    }
    $slotMatches = $script:PitrWalSlot -and $commandLine.IndexOf($script:PitrWalSlot, [System.StringComparison]::OrdinalIgnoreCase) -ge 0
    $directoryMatches = $script:PitrWalDir -and $commandLine.IndexOf($script:PitrWalDir, [System.StringComparison]::OrdinalIgnoreCase) -ge 0
    $pathMatches -and ($slotMatches -or $directoryMatches)
  })
}

function Wait-PitrWalSegment([string]$WalFile) {
  $path = Join-Path $script:PitrWalDir $WalFile
  $lastSize = 0
  for ($i = 0; $i -lt 60; $i++) {
    if (Test-Path -LiteralPath $path) {
      $file = Get-Item -LiteralPath $path -Force -ErrorAction SilentlyContinue
      if ($null -ne $file) {
        $lastSize = [int64]$file.Length
        if ($lastSize -eq $PitrWalSegmentBytes) {
          return
        }
      }
    }
    if ($script:PitrWalProcess.HasExited) {
      $details = if (Test-Path $script:PitrWalErrorLog) { Get-Content -Raw $script:PitrWalErrorLog } else { 'no pg_receivewal output' }
      throw "pg_receivewal exited before receiving ${WalFile}: $details"
    }
    Start-Sleep -Seconds 1
  }
  throw "pg_receivewal did not receive a complete WAL segment $WalFile (last size: $lastSize, expected: $PitrWalSegmentBytes)"
}

function Stop-PitrWalCapture([string]$SetRoot, [bool]$SyncToBackup = $true) {
  $process = $script:PitrWalProcess
  if ($null -ne $process) {
    if (-not $process.HasExited) {
      & taskkill.exe /PID $process.Id /T /F 2>$null | Out-Null
      Stop-Process -Id $process.Id -Force -ErrorAction SilentlyContinue
      [void]$process.WaitForExit(30000)
    }
    $script:PitrWalProcess = $null
  }

  if ($script:PitrWalDir -or $script:PitrWalSlot) {
    # A Windows process may outlive the Process object returned by
    # Start-Process. Kill the exact receiver process tree and make sure no
    # receiver can reconnect to the replacement PostgreSQL cluster.
    for ($i = 0; $i -lt 60; $i++) {
      $remaining = @(Get-PitrWalReceiverProcesses)
      if ($remaining.Count -eq 0) { break }
      foreach ($receiver in $remaining) {
        & taskkill.exe /PID $receiver.ProcessId /T /F 2>$null | Out-Null
        Stop-Process -Id $receiver.ProcessId -Force -ErrorAction SilentlyContinue
      }
      Start-Sleep -Milliseconds 500
    }
    $remaining = @(Get-PitrWalReceiverProcesses)
    Assert-True ($remaining.Count -eq 0) 'PITR WAL receiver did not stop before PostgreSQL restore'
  }

  if ($script:PitrWalSlot) {
    $slotInactive = $false
    for ($i = 0; $i -lt 60; $i++) {
      try {
        $slotInactive = (Get-PgQuery "select coalesce((select not active from pg_replication_slots where slot_name = '$($script:PitrWalSlot)'), true)") -eq 't'
        if ($slotInactive) { break }
      } catch {}
      Start-Sleep -Milliseconds 500
    }
    Assert-True $slotInactive "PITR WAL replication slot remained active: $($script:PitrWalSlot)"
  }

  if ($SyncToBackup) {
    $walFiles = @(Get-ChildItem -LiteralPath $script:PitrWalDir -File -Force -ErrorAction SilentlyContinue | Where-Object { $_.Name -match '^[0-9A-Fa-f]{24}$' })
    $incompleteWalFiles = @($walFiles | Where-Object { [int64]$_.Length -ne $PitrWalSegmentBytes })
    Assert-True ($walFiles.Count -gt 0) 'PITR WAL capture did not produce any WAL segments'
    Assert-True ($incompleteWalFiles.Count -eq 0) (
      'PITR WAL capture contains incomplete segments: ' +
      (($incompleteWalFiles | ForEach-Object { "$($_.Name)=$($_.Length)" }) -join ', ') +
      "; expected each segment to be $PitrWalSegmentBytes bytes"
    )
    # The PITR source may already be on a new timeline after an earlier
    # restore. Keep the timeline history file together with the streamed WAL;
    # without it recovery cannot follow the source from the base backup
    # timeline to the timeline that contains the PITR rows.
    $historyFiles = @(
      @(
        Get-ChildItem -LiteralPath $script:PitrWalDir -File -Force -ErrorAction SilentlyContinue
        Get-ChildItem -LiteralPath (Join-Path $PostgresData 'pg_wal') -File -Force -ErrorAction SilentlyContinue
      ) | Where-Object { $_.Name -match '^[0-9A-Fa-f]{8}\.history$' } | Sort-Object Name -Unique
    )
    Assert-True ($historyFiles.Count -gt 0) 'PITR WAL capture did not produce a timeline history file'
    $backupWal = Join-Path $SetRoot 'wal'
    New-Item -ItemType Directory -Force -Path $backupWal | Out-Null
    foreach ($walFile in $walFiles) {
      Write-Host ("Copying complete PITR WAL: {0} ({1} bytes)" -f $walFile.Name, $walFile.Length)
      Copy-Item -LiteralPath $walFile.FullName -Destination (Join-Path $backupWal $walFile.Name) -Force
    }
    foreach ($historyFile in $historyFiles) {
      Write-Host ("Copying PITR timeline history: {0}" -f $historyFile.Name)
      Copy-Item -LiteralPath $historyFile.FullName -Destination (Join-Path $backupWal $historyFile.Name) -Force
    }
  }

  if ($script:PitrWalSlot) {
    try { Invoke-Pg "select pg_drop_replication_slot('$($script:PitrWalSlot)')" | Out-Null } catch {}
    $script:PitrWalSlot = $null
  }
}

function Assert-LiveData([string]$Expected = 'baseline') {
  $rows = Get-PgQuery "select string_agg(note, ',' order by id) from ci_backup_records"
  Assert-True ($rows -eq $Expected) "unexpected live PostgreSQL rows: $rows; expected $Expected"
  $service = Get-Service -Name $PostgresService -ErrorAction Stop
  Assert-True ($service.Status -eq 'Running') "PostgreSQL service is not running: $($service.Status)"
}

function Find-RestoreState([string]$SetRoot, [string]$Phase) {
  $states = Get-ChildItem -Path (Join-Path $SetRoot '.restore') -Filter 'restore-state.json' -Recurse -ErrorAction SilentlyContinue
  foreach ($state in $states) {
    $value = Get-Content -Raw -Path $state.FullName | ConvertFrom-Json
    if ($value.phase -eq $Phase) { return @{ File = $state.FullName; Value = $value } }
  }
  return $null
}

function Invoke-Restore([string]$SetId, [string]$PointInTime = '') {
  return Invoke-Api 'postgres/backup/restore' @{ setId = $SetId; confirmPassword = $AdminPassword; pointInTime = $PointInTime }
}

function Assert-RestoreError([string]$SetId, [string]$ExpectedText = '') {
  $response = Invoke-ApiError 'postgres/backup/restore' @{ setId = $SetId; confirmPassword = $AdminPassword; pointInTime = '' }
  if ($ExpectedText) { Assert-Contains $response.msg $ExpectedText 'restore error did not contain expected text' }
  if ($response.data.status -eq 'recovery_required') { Invoke-Api 'postgres/backup/recovery/acknowledge' @{ taskID = $response.data.taskID; confirmPassword = $AdminPassword } | Out-Null }
  return $response
}

function Add-HostsAlias {
  $script:HostsOriginal = [System.IO.File]::ReadAllText($HostsPath)
  Add-Content -Path $HostsPath -Value "`n127.0.0.1 $RemoteHost`n"
}

function Write-PathListing([string]$Label, [string]$Path, [int]$Limit = 200) {
  Write-Host "--- $Label ($Path) ---"
  if (-not (Test-Path -LiteralPath $Path)) {
    Write-Host 'missing'
    return
  }
  $items = @(Get-ChildItem -LiteralPath $Path -Recurse -Force -ErrorAction SilentlyContinue | Select-Object -First $Limit)
  foreach ($item in $items) {
    Write-Host ("{0} {1}" -f $item.FullName, $item.Length)
  }
  if ($items.Count -ge $Limit) { Write-Host "listing truncated at $Limit entries" }
}

function Write-FileTail([string]$Label, [string]$Path, [int]$Lines = 200) {
  if (-not (Test-Path -LiteralPath $Path)) { return }
  Write-Host "--- $Label ($Path, last $Lines lines) ---"
  Get-Content -LiteralPath $Path -Tail $Lines -ErrorAction SilentlyContinue | ForEach-Object { Write-Host $_ }
}

function Write-PostgresReplicationDiagnostics {
  Write-Host '--- PostgreSQL replication slots ---'
  $slotSql = @'
SELECT format('slot=%s active=%s active_pid=%s restart_lsn=%s confirmed_flush_lsn=%s',
              slot_name,
              active,
              coalesce(active_pid::text, 'NULL'),
              coalesce(restart_lsn::text, 'NULL'),
              coalesce(confirmed_flush_lsn::text, 'NULL'))
FROM pg_replication_slots
ORDER BY slot_name
'@
  try {
    $slots = @(Invoke-Pg $slotSql -Raw)
    if ($slots.Count -eq 0) { Write-Host 'no replication slots' }
    foreach ($slot in $slots) { Write-Host $slot }
  } catch {
    Write-Host ("replication slot query failed: {0}" -f $_)
  }

  Write-Host '--- PostgreSQL replication activity ---'
  $activitySql = @'
SELECT format('pid=%s backend_type=%s app=%s user=%s client=%s state=%s backend_start=%s query_start=%s query=%s',
              pid,
              coalesce(backend_type, 'NULL'),
              coalesce(application_name, 'NULL'),
              coalesce(usename, 'NULL'),
              coalesce(client_addr::text, 'NULL'),
              coalesce(state, 'NULL'),
              coalesce(backend_start::text, 'NULL'),
              coalesce(query_start::text, 'NULL'),
              replace(coalesce(query, 'NULL'), E'\n', ' '))
FROM pg_stat_activity
WHERE backend_type = 'walsender'
   OR query ILIKE '%START_REPLICATION%'
   OR query ILIKE '%BASE_BACKUP%'
ORDER BY pid
'@
  try {
    $activities = @(Invoke-Pg $activitySql -Raw)
    if ($activities.Count -eq 0) { Write-Host 'no replication activity' }
    foreach ($activity in $activities) { Write-Host $activity }
  } catch {
    Write-Host ("replication activity query failed: {0}" -f $_)
  }
}

function Write-FailedClusterDiagnostics([string]$Path) {
  Write-Host "--- failed PostgreSQL cluster diagnostics ($Path) ---"
  foreach ($name in @('postgresql.auto.conf', 'jarmaster-restore-command.cmd', 'jarmaster-restore-command.log', 'postmaster.opts', 'recovery.signal', 'backup_label.old', 'current_logfiles')) {
    $file = Join-Path $Path $name
    if (Test-Path -LiteralPath $file) {
      Write-FileTail "failed cluster $name" $file 300
    } else {
      Write-Host "failed cluster file missing: $file"
    }
  }
  $logDir = Join-Path $Path 'log'
  foreach ($log in @(Get-ChildItem -LiteralPath $logDir -Filter '*.log' -File -Force -ErrorAction SilentlyContinue)) {
    Write-FileTail 'failed PostgreSQL log' $log.FullName 300
  }
  $postgres = Join-Path $script:PostgresBin 'postgres.exe'
  if (Test-Path -LiteralPath $postgres) {
    Write-Host '--- failed cluster effective recovery settings ---'
    foreach ($setting in @('recovery_target_action', 'recovery_target_time', 'restore_command', 'port')) {
      $value = & $postgres -D $Path -C $setting 2>&1
      Write-Host ("{0}: {1}" -f $setting, (($value | Out-String).Trim()))
    }
  }
  if (Test-Path -LiteralPath $script:PgCtl) {
    Write-Host '--- failed cluster pg_ctl status ---'
    & $script:PgCtl status -D $Path 2>&1 | ForEach-Object { Write-Host $_ }
  }
  if (Test-Path -LiteralPath $script:PgControlData) {
    Write-Host '--- failed cluster pg_controldata ---'
    & $script:PgControlData $Path 2>&1 | ForEach-Object { Write-Host $_ }
  }
  $slotDir = Join-Path $Path 'pg_replslot'
  if (Test-Path -LiteralPath $slotDir) {
    Write-Host '--- failed cluster replication slot files ---'
    Get-ChildItem -LiteralPath $slotDir -Recurse -Force -ErrorAction SilentlyContinue | ForEach-Object {
      Write-Host ("{0} {1}" -f $_.FullName, $_.Length)
    }
  }
}

function Write-FailureDiagnostics {
  Write-Host '==> Windows PostgreSQL failure diagnostics'
  Write-Host "service: $PostgresService"
  Write-Host "data: $PostgresData"
  Write-Host "backup: $PostgresBackupDir"
  Write-Host "scratch: $PostgresRoot"
  $service = Get-Service -Name $PostgresService -ErrorAction SilentlyContinue
  if ($service) { $service | Format-List * | Out-String | Write-Host }
  Write-Host '--- Windows service account and executable ---'
  $serviceConfig = Get-CimInstance Win32_Service -Filter "Name='$PostgresService'" -ErrorAction SilentlyContinue
  if ($serviceConfig) {
    $serviceConfig | Select-Object Name, State, StartName, ProcessId, PathName | Format-List | Out-String | Write-Host
  } else {
    Write-Host "Win32_Service entry not found: $PostgresService"
  }
  Write-Host '--- sc.exe queryex ---'
  & sc.exe queryex $PostgresService 2>&1 | ForEach-Object { Write-Host $_ }
  Write-Host '--- sc.exe qc ---'
  & sc.exe qc $PostgresService 2>&1 | ForEach-Object { Write-Host $_ }
  Write-PathListing 'PostgreSQL PGDATA' $PostgresData 250
  Write-PathListing 'PostgreSQL backup tree' $PostgresBackupDir 500
  Write-Host '--- PostgreSQL backup and WAL ACL diagnostics ---'
  foreach ($path in @($PostgresBackupDir, (Join-Path $PostgresBackupDir 'sets'))) {
    if (Test-Path -LiteralPath $path) {
      Write-Host "icacls $path"
      & icacls.exe $path 2>&1 | ForEach-Object { Write-Host $_ }
    } else {
      Write-Host "missing ACL path: $path"
    }
  }
  foreach ($walDir in @(Get-ChildItem -LiteralPath (Join-Path $PostgresBackupDir 'sets') -Directory -Filter 'wal' -Recurse -Force -ErrorAction SilentlyContinue)) {
    Write-Host "--- WAL directory $($walDir.FullName) ---"
    & icacls.exe $walDir.FullName 2>&1 | ForEach-Object { Write-Host $_ }
    foreach ($walFile in @(Get-ChildItem -LiteralPath $walDir.FullName -File -Force -ErrorAction SilentlyContinue)) {
      Write-Host ("WAL file {0} size={1}" -f $walFile.FullName, $walFile.Length)
      & icacls.exe $walFile.FullName 2>&1 | ForEach-Object { Write-Host $_ }
    }
  }
  foreach ($sibling in @(Get-ChildItem -LiteralPath $PostgresRoot -Directory -Filter 'data.jarmaster-*' -ErrorAction SilentlyContinue)) {
    Write-PathListing "PostgreSQL restore sibling $($sibling.Name)" $sibling.FullName 250
    if ($sibling.Name -like 'data.jarmaster-failed-*') {
      Write-FailedClusterDiagnostics $sibling.FullName
    }
  }
  foreach ($sibling in @(Get-ChildItem -LiteralPath $PostgresRoot -Directory -Filter 'tablespace.jarmaster-*' -ErrorAction SilentlyContinue)) {
    Write-PathListing "PostgreSQL tablespace sibling $($sibling.Name)" $sibling.FullName 250
  }
  $states = @(Get-ChildItem -LiteralPath $PostgresBackupDir -Filter 'restore-state.json' -Recurse -Force -ErrorAction SilentlyContinue)
  foreach ($state in $states) { Write-FileTail 'restore-state.json' $state.FullName 200 }
  Write-Host '--- pg_receivewal processes ---'
  Get-CimInstance Win32_Process -ErrorAction SilentlyContinue |
    Where-Object { $_.Name -in @('pg_basebackup.exe', 'pg_receivewal.exe') } |
    Select-Object ProcessId, ParentProcessId, ExecutablePath, CommandLine |
    Format-List | Out-String | Write-Host
  Write-PostgresReplicationDiagnostics
  foreach ($log in @(Get-ChildItem -LiteralPath $PostgresData -Filter '*.log' -Recurse -Force -ErrorAction SilentlyContinue)) {
    Write-FileTail 'PostgreSQL log' $log.FullName 200
  }
  if ($JarDir) {
    foreach ($log in @(Get-ChildItem -LiteralPath (Join-Path $JarDir 'deploylog') -File -Force -ErrorAction SilentlyContinue)) {
      Write-FileTail 'JAR deploy log' $log.FullName 200
    }
  }
  if ($InstallDir) {
    foreach ($log in @(Get-ChildItem -LiteralPath (Join-Path $InstallDir 'run\logs') -File -Force -ErrorAction SilentlyContinue)) {
      Write-FileTail 'JarMaster log' $log.FullName 200
    }
  }
  if ($script:PitrWalErrorLog) {
    Write-FileTail 'PITR WAL receiver log' $script:PitrWalErrorLog 200
  }
}

function Cleanup {
  if ($HostsOriginal -ne $null) {
    try { [System.IO.File]::WriteAllText($HostsPath, $HostsOriginal) } catch {}
  }
  try { Stop-PitrWalCapture (Join-Path $PostgresRoot 'unused') $false } catch {}
  try { Stop-Postgres } catch {}
  if ($ServiceRegistered) {
    try { & $script:PgCtl unregister -N $PostgresService 2>$null } catch {}
    $registeredService = Get-Service -Name $PostgresService -ErrorAction SilentlyContinue
    if ($registeredService) {
      try { & sc.exe delete $PostgresService 2>$null | Out-Null } catch {}
    }
  }
  Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $PostgresRoot, $PostgresBackupDir
  # Native commands used only for best-effort cleanup must not make the parent
  # script report a successful integration run as failed.
  $global:LASTEXITCODE = 0
}

function Test-CapabilityAndService {
  Write-Host '==> verify Windows PostgreSQL service control and capability gates'
  Save-PostgresConnection -ServiceName '' -DataPath ''
  $status = (Invoke-Api 'postgres/backup/status').data
  Assert-True (-not $status.autoRestoreAvailable) 'automatic restore unexpectedly available without service name/data path'
  Assert-NonEmpty $status.autoRestoreReason 'missing service name reason is not explicit'

  Assert-ApiError 'postgres/connection/save' @{ host = '127.0.0.1'; port = "$PostgresPort"; user = 'postgres'; password = $PostgresPassword; serviceName = 'bad/name'; dataPath = $PostgresData } | Out-Null
  Assert-ApiError 'postgres/connection/save' @{ host = '127.0.0.1'; port = "$PostgresPort"; user = 'postgres'; password = $PostgresPassword; serviceName = "bad`nname"; dataPath = $PostgresData } | Out-Null
  Assert-ApiError 'postgres/connection/save' @{ host = '127.0.0.1'; port = "$PostgresPort"; user = 'postgres'; password = $PostgresPassword; serviceName = $PostgresService; dataPath = 'relative\pgdata' } | Out-Null
  $missingVersionPath = Join-Path $PostgresRoot 'missing-version-data'
  New-Item -ItemType Directory -Force -Path $missingVersionPath | Out-Null
  Save-PostgresConnection -ServiceName $PostgresService -DataPath $missingVersionPath
  $status = (Invoke-Api 'postgres/backup/status').data
  Assert-True (-not $status.autoRestoreAvailable) 'automatic restore unexpectedly available without PG_VERSION'
  Assert-NonEmpty $status.autoRestoreReason 'missing PG_VERSION reason is not explicit'
  Save-PostgresConnection -ServiceName $PostgresService -DataPath $PostgresData
  Assert-ApiError 'postgres/backup/config/save' @{ enabled = $true; mode = 'physical'; backupDir = $PostgresBackupDir; fullIntervalDays = 7; fullAtHour = 1; incrementalIntervalMinutes = 5; retainFullSets = 4; stopServiceOnRestore = $false } | Out-Null

  Save-PostgresConnection -ServiceName "missing-$TestId" -DataPath $PostgresData
  $status = (Invoke-Api 'postgres/backup/status').data
  Assert-True (-not $status.autoRestoreAvailable) 'automatic restore unexpectedly available for a missing service'
  Assert-NonEmpty $status.autoRestoreReason 'missing service reason is not explicit'

  Save-PostgresConnection -ServiceName $PostgresService -DataPath (Join-Path $PostgresRoot 'missing-data')
  $status = (Invoke-Api 'postgres/backup/status').data
  Assert-True (-not $status.autoRestoreAvailable) 'automatic restore unexpectedly available for a missing data path'
  Assert-NonEmpty $status.autoRestoreReason 'missing data path reason is not explicit'

  $mismatchedDataPath = Join-Path $PostgresRoot 'mismatched-data'
  New-Item -ItemType Directory -Force -Path $mismatchedDataPath | Out-Null
  Copy-Item (Join-Path $PostgresData 'PG_VERSION') (Join-Path $mismatchedDataPath 'PG_VERSION') -Force
  Save-PostgresConnection -ServiceName $PostgresService -DataPath $mismatchedDataPath
  $status = (Invoke-Api 'postgres/backup/status').data
  Assert-True (-not $status.autoRestoreAvailable) 'automatic restore unexpectedly available for a mismatched data path'
  Assert-NonEmpty $status.autoRestoreReason 'mismatched data path reason is not explicit'

  $wrongPort = [int]$PostgresPort + 1
  Invoke-Api 'postgres/connection/save' @{ host = '127.0.0.1'; port = "$wrongPort"; user = 'postgres'; password = $PostgresPassword; serviceName = $PostgresService; dataPath = $PostgresData } | Out-Null
  $status = (Invoke-Api 'postgres/backup/status').data
  Assert-True (-not $status.autoRestoreAvailable) 'automatic restore unexpectedly available for a mismatched port'
  Assert-NonEmpty $status.autoRestoreReason 'mismatched port reason is not explicit'

  Save-PostgresConnection
  $status = (Invoke-Api 'postgres/status').data
  Assert-True ($status.serviceName -eq $PostgresService) "database status service name mismatch: $($status.serviceName)"
  Assert-True ($status.dataPath -eq $PostgresData) "database status data path mismatch: $($status.dataPath)"
  $status = (Invoke-Api 'postgres/backup/status').data
  Assert-True ([bool]$status.autoRestoreAvailable) "automatic restore unavailable: $($status.autoRestoreReason)"
  Assert-True (-not [bool]$status.manualRestoreOnly) 'local Windows PostgreSQL is still manual-only'
  Assert-True ([string]::IsNullOrWhiteSpace($status.autoRestoreReason)) "unexpected capability reason: $($status.autoRestoreReason)"
  Assert-True ($status.serviceName -eq $PostgresService) "backup status service name mismatch: $($status.serviceName)"
  Assert-True ($status.dataPath -eq $PostgresData) "backup status data path mismatch: $($status.dataPath)"

  Invoke-ServiceApi 'stop'
  Invoke-ServiceApi 'start'
  Invoke-ServiceApi 'restart'
}

function Test-BackupsAndRestore {
  Write-Host '==> create PostgreSQL tablespace and backup fixture'
  $tablespaceSqlPath = $PostgresTablespace.Replace("'", "''")
  Invoke-Pg "CREATE TABLESPACE ci_tablespace LOCATION '$tablespaceSqlPath'" | Out-Null
  Invoke-Pg "CREATE TABLE ci_backup_records (id integer primary key, note text not null) TABLESPACE ci_tablespace" | Out-Null
  Invoke-Pg "INSERT INTO ci_backup_records VALUES (1, 'baseline')" | Out-Null
  Save-BackupConfig
  $status = (Invoke-Api 'postgres/backup/status').data
  Assert-True ([bool]$status.walHealthy) ('PostgreSQL WAL health is false: ' + $status.walHealthMessage)
  Assert-True ([bool]$status.walSummaryAvailable) 'PostgreSQL WAL summaries are unavailable'

  $beforeIds = @((Get-BackupList).sets | ForEach-Object { $_.setID })
  Invoke-Api 'postgres/backup/run' @{ type = 'full' } | Out-Null
  $list = Get-BackupList
  $setA = Get-NewSet $beforeIds $list
  Assert-True ($null -ne $setA) 'full backup did not create a new active set'
  $setAId = $setA.setID
  $setARoot = Get-SetRoot $setAId $list
  $runs = Get-RunsBySet $list $setAId
  $fullA = @($runs | Where-Object { $_.type -eq 'full' -and $_.status -eq 'success' })[0]
  Assert-True ($null -ne $fullA) 'full backup run was not successful'
  Assert-True (Test-Path (Join-Path $setARoot 'full\backup_manifest')) 'full backup manifest is missing'
  Assert-True (Test-Path (Join-Path $setARoot 'wal')) 'Windows full backup WAL is not set-scoped'
  $manifestA = Get-Content -Raw (Join-Path $setARoot 'manifest.json') | ConvertFrom-Json
  Assert-True ($manifestA.platform -eq 'windows') 'manifest platform is not windows'
  Assert-True (-not [bool]$manifestA.recovery.manual) 'local Windows backup was incorrectly marked manual'
  Assert-True (-not [string]::IsNullOrWhiteSpace($manifestA.systemIdentifier)) 'manifest system identifier is empty'
  Assert-True ($manifestA.source.host -eq '127.0.0.1') 'manifest source host mismatch'
  $portText = [string]$PostgresPort
  Assert-True ($manifestA.source.port -eq $portText) 'manifest source port mismatch'

  Invoke-Pg "INSERT INTO ci_backup_records VALUES (2, 'incremental')" | Out-Null
  Switch-WalAndWait
  Invoke-Api 'postgres/backup/run' @{ type = 'incremental' } | Out-Null
  $list = Get-BackupList
  $runs = Get-RunsBySet $list $setAId
  $incA = @($runs | Where-Object { $_.type -eq 'incremental' -and $_.status -eq 'success' })[-1]
  Assert-True ($null -ne $incA) 'incremental backup run was not successful'
  Assert-True ($incA.baseRunID -eq $fullA.runID) 'incremental backup does not point to full base run'
  Assert-True (Test-Path (Join-Path $incA.path 'backup_manifest')) 'incremental backup manifest is missing'

  $beforeIds = @($list.sets | ForEach-Object { $_.setID })
  Invoke-Api 'postgres/backup/run' @{ type = 'full' } | Out-Null
  $list = Get-BackupList
  $setB = Get-NewSet $beforeIds $list
  Assert-True ($null -ne $setB) 'full-only backup set was not created'
  $setBId = $setB.setID
  $setBRoot = Get-SetRoot $setBId $list
  $setBRuns = Get-RunsBySet $list $setBId
  Assert-True (@($setBRuns | Where-Object { $_.type -eq 'incremental' -and $_.status -eq 'success' }).Count -eq 0) 'full-only set unexpectedly contains incremental runs'

  Write-Host '==> verify full-only PostgreSQL restore'
  Invoke-Pg "INSERT INTO ci_backup_records VALUES (99, 'not-backed-up')" | Out-Null
  Assert-ApiError 'postgres/backup/restore' @{ setId = $setBId; confirmPassword = 'wrong-password'; pointInTime = '' } | Out-Null
  Invoke-Restore $setBId | Out-Null
  Wait-PostgresRecoveryComplete
  Assert-LiveData 'baseline,incremental'
  Assert-True ((Get-PgQuery "select count(*) from ci_backup_records where id=99") -eq '0') 'full-only restore retained post-backup data'
  Assert-TablespaceRestored $setBRoot
  Assert-RestoreCompleted $setBRoot

  Write-Host '==> verify full plus incremental PostgreSQL restore'
  Invoke-Pg "INSERT INTO ci_backup_records VALUES (99, 'not-backed-up')" | Out-Null
  Invoke-Restore $setAId | Out-Null
  Wait-PostgresRecoveryComplete
  Assert-LiveData 'baseline,incremental'
  Assert-True ((Get-PgQuery "select count(*) from ci_backup_records where id=99") -eq '0') 'incremental restore retained post-backup data'
  Assert-TablespaceRestored $setARoot
  Assert-RestoreCompleted $setARoot

  Test-LegacyLocalManifest $setAId $setARoot

  Write-Host '==> verify PostgreSQL PITR'
  $pitrWalCaptureStarted = $false
  try {
    Start-PitrWalCapture $setAId
    $pitrWalCaptureStarted = $true
    Invoke-Pg "INSERT INTO ci_backup_records VALUES (3, 'pitr-before')" | Out-Null
    $pitrTarget = Get-PgQuery 'select to_char(clock_timestamp() at time zone ''UTC'', ''YYYY-MM-DD"T"HH24:MI:SS.MS"Z"'')'
    Start-Sleep -Seconds 2
    Invoke-Pg "INSERT INTO ci_backup_records VALUES (4, 'pitr-after')" | Out-Null
    $pitrWalFile = Switch-WalAndWait -ReturnWalFile
    Wait-PitrWalSegment $pitrWalFile
  } finally {
    if ($null -ne $script:PitrWalProcess -or $null -ne $script:PitrWalSlot) {
      Stop-PitrWalCapture $setARoot $pitrWalCaptureStarted
    }
  }
  Assert-True (Test-Path (Join-Path $setARoot "wal\$pitrWalFile")) "PITR WAL segment was not copied into the backup set: $pitrWalFile"
  $pitrWalPath = Join-Path $setARoot "wal\$pitrWalFile"
  $pitrWalInfo = Get-Item -LiteralPath $pitrWalPath -Force -ErrorAction SilentlyContinue
  Assert-True ($null -ne $pitrWalInfo -and [int64]$pitrWalInfo.Length -eq $PitrWalSegmentBytes) (
    "PITR WAL segment is incomplete in the backup set: $pitrWalFile (size: $($pitrWalInfo.Length), expected: $PitrWalSegmentBytes)"
  )
  Invoke-Restore $setAId $pitrTarget | Out-Null
  Wait-PostgresRecoveryComplete
  Assert-LiveData 'baseline,incremental,pitr-before'
  Assert-True ((Get-PgQuery "select count(*) from ci_backup_records where id=4") -eq '0') 'PITR retained post-target data'
  Assert-TablespaceRestored $setARoot
  Assert-RestoreCompleted $setARoot

  Test-PreflightFailures $setAId $setARoot $incA.path
  Test-ManualFallback $setAId $setARoot
  Test-Rollback $setAId $setARoot
}

function Assert-TablespaceRestored([string]$SetRoot) {
  $tablespace = Get-PgQuery "select spcname from pg_tablespace where oid=(select reltablespace from pg_class where relname='ci_backup_records')"
  Assert-True ($tablespace -eq 'ci_tablespace') "tablespace metadata was not restored: $tablespace"
  $link = Join-Path $PostgresData 'pg_tblspc'
  $oid = Get-PgQuery "select oid::text from pg_tablespace where spcname='ci_tablespace'"
  $junction = Get-Item (Join-Path $link $oid) -ErrorAction Stop
  Assert-True ($junction.Attributes -band [IO.FileAttributes]::ReparsePoint) 'tablespace path is not a Windows junction'
  Assert-True (-not (Test-Path (Join-Path $PostgresData 'recovery.signal'))) 'recovery.signal remained after restore'
}

function Assert-RestoreCompleted([string]$SetRoot) {
  $state = Find-RestoreState $SetRoot 'completed'
  Assert-True ($null -ne $state) "completed restore journal was not found under $SetRoot"
  Assert-True ((Get-ChildItem -Path $PostgresRoot -Directory -Filter 'data.jarmaster-old-*' -ErrorAction SilentlyContinue).Count -gt 0) 'old PostgreSQL data directory was not retained'
  Assert-Contains (Get-Content -Raw (Join-Path $PostgresData 'postgresql.conf')) $ConfigMarker 'postgresql.conf marker was not preserved'
  Assert-Contains (Get-Content -Raw (Join-Path $PostgresData 'postgresql.auto.conf')) $ConfigMarker 'postgresql.auto.conf marker was not restored'
  Assert-Contains (Get-Content -Raw (Join-Path $PostgresData 'pg_hba.conf')) $HbaMarker 'pg_hba.conf marker was not preserved'
}

function Test-LegacyLocalManifest([string]$SetId, [string]$SetRoot) {
  Write-Host '==> verify legacy Windows local manifest remains eligible for automatic restore'
  $manifestPath = Join-Path $SetRoot 'manifest.json'
  $manifest = Get-Content -Raw $manifestPath | ConvertFrom-Json
  $originalVersion = $manifest.version
  $originalManual = $manifest.recovery.manual
  $manifest.version = 1
  $manifest.recovery.manual = $true
  Write-Utf8Json $manifestPath $manifest
  try {
    $status = (Invoke-Api 'postgres/backup/status').data
    Assert-True ([bool]$status.autoRestoreAvailable) "legacy local manifest made automatic restore unavailable: $($status.autoRestoreReason)"
    Invoke-Restore $SetId | Out-Null
    Wait-PostgresRecoveryComplete
    Assert-LiveData 'baseline,incremental'
  } finally {
    $manifest.version = $originalVersion
    $manifest.recovery.manual = $originalManual
    Write-Utf8Json $manifestPath $manifest
  }
}

function Test-PreflightFailures([string]$SetId, [string]$SetRoot, [string]$IncrementalPath) {
  Write-Host '==> verify PostgreSQL restore preflight failures do not touch the live instance'
  $oldDataCount = @(Get-ChildItem -Path $PostgresRoot -Directory -Filter 'data.jarmaster-old-*' -ErrorAction SilentlyContinue).Count
  $manifest = Join-Path $SetRoot 'full\backup_manifest'
  $manifestBackup = "$manifest.ci-backup"
  Copy-Item $manifest $manifestBackup -Force
  try {
    Set-Content -Path $manifest -Value '{}'
    Assert-RestoreError $SetId | Out-Null
    Assert-LiveData 'baseline,incremental,pitr-before'
    Assert-True (Test-Path $PostgresData) 'PGDATA disappeared after manifest validation failure'
    Assert-True (@(Get-ChildItem -Path $PostgresRoot -Directory -Filter 'data.jarmaster-old-*' -ErrorAction SilentlyContinue).Count -eq $oldDataCount) 'manifest validation moved the live PGDATA'
  } finally {
    Move-Item $manifestBackup $manifest -Force
  }

  $missingIncremental = "${IncrementalPath}.ci-missing"
  Move-Item $IncrementalPath $missingIncremental -Force
  try {
    Assert-RestoreError $SetId | Out-Null
    Assert-LiveData 'baseline,incremental,pitr-before'
    Assert-True (@(Get-ChildItem -Path $PostgresRoot -Directory -Filter 'data.jarmaster-old-*' -ErrorAction SilentlyContinue).Count -eq $oldDataCount) 'missing incremental input moved the live PGDATA'
  } finally {
    Move-Item $missingIncremental $IncrementalPath -Force
  }

  $wal = Join-Path $SetRoot 'wal'
  $missingWal = "${wal}.ci-missing"
  Move-Item $wal $missingWal -Force
  New-Item -ItemType Directory -Force -Path $wal | Out-Null
  try {
    Assert-RestoreError $SetId | Out-Null
    Assert-LiveData 'baseline,incremental,pitr-before'
    Assert-True (@(Get-ChildItem -Path $PostgresRoot -Directory -Filter 'data.jarmaster-old-*' -ErrorAction SilentlyContinue).Count -eq $oldDataCount) 'missing WAL input moved the live PGDATA'
  } finally {
    Remove-Item $wal -Recurse -Force
    Move-Item $missingWal $wal -Force
  }

  $manifestJson = Get-Content -Raw (Join-Path $SetRoot 'manifest.json') | ConvertFrom-Json
  $originalIdentifier = $manifestJson.systemIdentifier
  $manifestJson.systemIdentifier = '0'
  Write-Utf8Json (Join-Path $SetRoot 'manifest.json') $manifestJson
  try {
    Assert-RestoreError $SetId | Out-Null
    Assert-LiveData 'baseline,incremental,pitr-before'
    Assert-True (@(Get-ChildItem -Path $PostgresRoot -Directory -Filter 'data.jarmaster-old-*' -ErrorAction SilentlyContinue).Count -eq $oldDataCount) 'system identifier validation moved the live PGDATA'
  } finally {
    $manifestJson.systemIdentifier = $originalIdentifier
    Write-Utf8Json (Join-Path $SetRoot 'manifest.json') $manifestJson
  }
}

function Test-ManualFallback([string]$SetId, [string]$SetRoot) {
  Write-Host '==> verify Windows PostgreSQL remote/manual fallback'
  Add-HostsAlias
  Save-PostgresConnection -TargetHost $RemoteHost -ServiceName $PostgresService -DataPath $PostgresData
  $status = (Invoke-Api 'postgres/backup/status').data
  Assert-True (-not [bool]$status.autoRestoreAvailable) 'remote Windows PostgreSQL unexpectedly allows auto restore'
  Assert-NonEmpty $status.autoRestoreReason 'remote capability reason is not explicit'
  $mismatch = Invoke-ApiError 'postgres/backup/restore' @{ setId = $SetId; confirmPassword = $AdminPassword; pointInTime = '' }
  Assert-True ($mismatch.data.code -eq 'backup_target_mismatch') 'remote restore did not require target mismatch confirmation'
  $manual = Invoke-ApiError 'postgres/backup/restore' @{ setId = $SetId; confirmPassword = $AdminPassword; pointInTime = ''; targetMismatchConfirmed = $true }
  Assert-True ($manual.data.code -eq 'postgres_manual_restore_required') 'remote restore did not fall back to manual restore'
  Assert-NonEmpty $manual.data.manualRestoreReason 'manual fallback reason is not explicit'
  $instruction = Join-Path $PostgresRoot 'restore-instructions.ps1'
  $downloadUri = '{0}/postgres/backup/download?setId={1}&path=restore-instructions.ps1' -f $ApiBase, $SetId
  Invoke-WebRequest -Uri $downloadUri -WebSession $ApiSession -OutFile $instruction
  $instructionText = Get-Content -Raw $instruction
  Assert-Contains $instructionText 'PG_SERVICE_NAME' 'Windows manual restore script has no explicit service variable'
  Assert-Contains $instructionText '$SetRoot' 'Windows manual restore script does not use set-scoped WAL root'
  Assert-Contains $instructionText 'wal' 'Windows manual restore script does not use set-scoped WAL directory'
  Assert-LiveData 'baseline,incremental,pitr-before'
  Save-PostgresConnection
}

function Test-Rollback([string]$SetId, [string]$SetRoot) {
  Write-Host '==> verify PostgreSQL Windows automatic rollback after new-instance start failure'
  $newMarker = Join-Path $PostgresRoot 'fail-new-start.once'
  New-Item -ItemType File -Force -Path $newMarker | Out-Null
  try {
    $response = Assert-RestoreError $SetId
    Assert-NonEmpty $response.msg 'automatic rollback error was not reported'
  } finally {
    Remove-Item $newMarker -Force -ErrorAction SilentlyContinue
  }
  Wait-Postgres
  Assert-LiveData 'baseline,incremental,pitr-before'
  $rolledBack = Find-RestoreState $SetRoot 'rolled-back'
  Assert-True ($null -ne $rolledBack) 'rolled-back restore journal was not found'
  Assert-True ((Get-ChildItem -Path $PostgresRoot -Directory -Filter 'data.jarmaster-failed-*' -ErrorAction SilentlyContinue).Count -gt 0) 'failed new data directory was not retained'

  Write-Host '==> verify PostgreSQL Windows rollback-failed evidence and manual recovery'
  $newMarker = Join-Path $PostgresRoot 'fail-new-start.once'
  $rollbackMarker = Join-Path $PostgresRoot 'fail-rollback-start.once'
  New-Item -ItemType File -Force -Path $newMarker, $rollbackMarker | Out-Null
  try {
    $response = Assert-RestoreError $SetId
    Assert-NonEmpty $response.msg 'rollback-failed error was not reported'
  } finally {
    Remove-Item $newMarker, $rollbackMarker -Force -ErrorAction SilentlyContinue
  }
  $failed = Find-RestoreState $SetRoot 'rollback-failed'
  Assert-True ($null -ne $failed) 'rollback-failed restore journal was not found'
  Assert-True (Test-Path $PostgresData) 'original PGDATA was not retained after rollback failure'
  Assert-True ((Get-ChildItem -Path $PostgresRoot -Directory -Filter 'data.jarmaster-failed-*' -ErrorAction SilentlyContinue).Count -gt 0) 'failed restore directory was not retained after rollback failure'
  $service = Get-Service -Name $PostgresService -ErrorAction Stop
  Assert-True ($service.Status -eq 'Stopped') "service was not left stopped after rollback failure: $($service.Status)"
  Write-FailureDiagnostics
  Start-Postgres
  Assert-LiveData 'baseline,incremental,pitr-before'
}

try {
  Require-Admin
  Login-Api
  Expand-PostgresClient
  Initialize-Postgres
  Test-CapabilityAndService
  Test-BackupsAndRestore
  Write-Host ('Windows PostgreSQL headless integration test passed (' + $TestId + ')')
} catch {
  $script:Failure = $true
  Write-Host '==> Windows PostgreSQL failure diagnostics'
  Write-Host $_
  try { Write-FailureDiagnostics } catch { Write-Host ('failed to print diagnostics: ' + $_) }
  throw
} finally {
  Cleanup
}
