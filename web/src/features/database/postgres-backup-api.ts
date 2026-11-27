import type { BackupTask } from './backup-task.ts'
import { newRequestID } from './backup-task.ts'
import { downloadFile, post } from '../../api/client.ts'

export interface PostgresBackupStatus {
  workerAvailable: boolean
  currentTask?: BackupTask
  enabled: boolean
  mode: 'auto' | 'physical'
  effectiveMode: 'physical' | string
  remote: boolean
  platform: string
  backupDir: string
  busy: boolean
  currentJob: string
  jobMessage: string
  lastError: string
  lastFullAt: string
  lastIncrementalAt: string
  dirSizeBytes: number
  dirSizeReady: boolean
  dirSizeRefreshing: boolean
  dirSizeUpdatedAt: string
  fullIntervalDays: number
  fullAtHour: number
  incrementalIntervalMinutes: number
  retainFullSets: number
  stopServiceOnRestore: boolean
  manualRestoreOnly: boolean
  autoRestoreAvailable: boolean
  autoRestoreReason: string
  serviceName: string
  dataPath: string
  walHealthy: boolean
  walHealthMessage: string
  walSummaryAvailable: boolean
  walSummaryCount: number
  archiverFailedCount: number
  lastArchivedWAL: string
  lastArchivedAt: string
}

export interface PostgresBackupSet {
  setID: string
  startedAt: string
  fullCompletedAt: string
  status: string
  mode: string
  format: string
  backupDir: string
  systemIdentifier: string
  lastLSN: string
  walHealthy: boolean
  errorMsg: string
  sourceHost: string
  sourcePort: string
  sourceUser: string
  sourceTLSMode: string
  serverVersion: string
  replicationSlot: string
  manualRestore: boolean
}

export interface PostgresBackupRun {
  runID: string
  setID: string
  type: string
  status: string
  startedAt: string
  finishedAt: string
  path: string
  sizeBytes: number
  baseRunID: string
  manifestPath: string
  backupStartLSN: string
  backupEndLSN: string
  errorMsg: string
}

export interface PostgresBackupList {
  sets: PostgresBackupSet[]
  runs: Record<string, PostgresBackupRun[]>
  setTotal: number
  runTotal: number
}

export interface PostgresBackupConfigInput {
  enabled: boolean
  mode: 'auto' | 'physical'
  backupDir: string
  fullIntervalDays: number
  fullAtHour: number
  incrementalIntervalMinutes: number
  retainFullSets: number
  stopServiceOnRestore: boolean
}

export const getPostgresBackupStatus = () => post<PostgresBackupStatus>('api/postgres/backup/status')
export const savePostgresBackupConfig = (config: PostgresBackupConfigInput) => post('api/postgres/backup/config/save', config)
export const listPostgresBackups = (setPageIndex: number, setPageSize: number, runPageIndex: number, runPageSize: number) =>
  post<PostgresBackupList>('api/postgres/backup/list', { setPageIndex, setPageSize, runPageIndex, runPageSize })
export const runPostgresBackup = (type: 'full' | 'incremental') => post('api/postgres/backup/run', { type, requestID: newRequestID() })
export const restorePostgresBackup = (setId: string, confirmPassword: string, pointInTime = '', targetMismatchConfirmed = false) =>
  post('api/postgres/backup/restore', { setId, confirmPassword, pointInTime, targetMismatchConfirmed, requestID: newRequestID() })
export const deletePostgresBackupSet = (setId: string) => post('api/postgres/backup/delete', { setId, requestID: newRequestID() })
export const downloadPostgresBackupBundle = (setId: string) => downloadFile('api/postgres/backup/bundle', { setId }, `postgres-backup-${setId}.tar.gz`)
export const downloadPostgresBackupInstructions = (setId: string, name: 'restore-instructions.sh' | 'restore-instructions.ps1') => downloadFile('api/postgres/backup/download', { setId, path: name }, name)
