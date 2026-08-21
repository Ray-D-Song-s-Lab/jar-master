import { post } from '../../api/client.ts'

export interface PostgresBackupStatus {
  enabled: boolean
  platform: string
  backupDir: string
  busy: boolean
  currentJob: string
  jobMessage: string
  lastError: string
  lastFullAt: string
  lastIncrementalAt: string
  dirSizeBytes: number
  fullIntervalDays: number
  fullAtHour: number
  incrementalIntervalMinutes: number
  retainFullSets: number
  stopServiceOnRestore: boolean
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
  backupDir: string
  systemIdentifier: string
  lastLSN: string
  walHealthy: boolean
  errorMsg: string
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
}

export interface PostgresBackupConfigInput {
  enabled: boolean
  backupDir: string
  fullIntervalDays: number
  fullAtHour: number
  incrementalIntervalMinutes: number
  retainFullSets: number
  stopServiceOnRestore: boolean
}

export const getPostgresBackupStatus = () => post<PostgresBackupStatus>('api/postgres/backup/status')
export const savePostgresBackupConfig = (config: PostgresBackupConfigInput) => post('api/postgres/backup/config/save', config)
export const listPostgresBackups = () => post<PostgresBackupList>('api/postgres/backup/list')
export const runPostgresBackup = (type: 'full' | 'incremental') => post('api/postgres/backup/run', { type })
export const restorePostgresBackup = (setId: string, confirmPassword: string, pointInTime?: string) =>
  post('api/postgres/backup/restore', { setId, confirmPassword, pointInTime: pointInTime ?? '' })
export const deletePostgresBackupSet = (setId: string) => post('api/postgres/backup/delete', { setId })
