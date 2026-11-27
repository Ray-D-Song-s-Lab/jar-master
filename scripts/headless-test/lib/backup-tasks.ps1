function Invoke-BackupSubmission([string]$Path, [hashtable]$Body) {
  if ($Path -match '/backup/(run|restore|delete)$' -and -not $Body.ContainsKey('requestID')) { $Body.requestID = [guid]::NewGuid().ToString() }
  $deadline = (Get-Date).AddMinutes(2)
  while ($true) {
    $response = Invoke-RestMethod -Method Post -Uri "$ApiBase/$Path" -WebSession $ApiSession -ContentType 'application/json' -Body ($Body | ConvertTo-Json -Depth 20 -Compress)
    if ($response.code -eq 0 -or "$($response.msg)" -notmatch '正在运行|已有备份|服务不可用' -or (Get-Date) -ge $deadline) { return $response }
    Start-Sleep -Seconds 1
  }
}

function Wait-BackupTaskResult([string]$Path, $Response) {
  if (-not $Response.data.taskID) { return $Response }
  $engine = $Path.Split('/')[0]
  $deadline = (Get-Date).AddMinutes(15)
  while ((Get-Date) -lt $deadline) {
    $result = Invoke-RestMethod -Method Post -Uri "$ApiBase/$engine/backup/task" -WebSession $ApiSession -ContentType 'application/json' -Body (@{ taskID = $Response.data.taskID } | ConvertTo-Json -Compress)
    if ($result.code -ne 0) { throw "Task query failed: $($result.msg)" }
    $task = $result.data.task
    if ($task.status -eq 'succeeded') { return $Response }
    if ($task.status -in @('failed', 'interrupted', 'recovery_required')) {
      return [pscustomobject]@{ code = -1; msg = $task.error; data = @{ taskID = $task.taskID; status = $task.status } }
    }
    Start-Sleep -Seconds 1
  }
  throw "Backup task timed out: $($Response.data.taskID)"
}
