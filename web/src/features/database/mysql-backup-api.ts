import type { BackupTask } from './backup-task.ts'
import { newRequestID } from './backup-task.ts'
import { post } from '../../api/client.ts'

export interface MySQLBackupStatus {
  workerAvailable: boolean
  currentTask?: BackupTask
  enabled: boolean
  mode: 'auto' | 'physical' | 'logical'
  effectiveMode: 'physical' | 'logical' | ''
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
  compress: boolean
  linuxThrottleMBps: number
  stopServiceOnRestore: boolean
  binlogHealthy: boolean
  binlogAutoPurge: boolean
  binlogRetentionSeconds: number
  binlogHealthMessage: string
}

export interface MySQLBackupSet {
  setID: string
  startedAt: string
  fullCompletedAt: string
  status: string
  platform: string
  backupDir: string
  lastLSN: string
  binlogFile: string
  binlogPosition: string
  format: 'physical' | 'logical' | string
  sourceKnown: boolean
}

export interface MySQLBackupRun {
  runID: string
  setID: string
  type: string
  status: string
  startedAt: string
  finishedAt: string
  path: string
  sizeBytes: number
  errorMsg: string
  toLSN: string
  binlogFile: string
  binlogPosition: string
}

export interface MySQLBackupList {
  sets: MySQLBackupSet[]
  runs: Record<string, MySQLBackupRun[]>
  setTotal: number
  runTotal: number
}

export interface MySQLBackupConfigInput {
  enabled: boolean
  mode: 'auto' | 'physical' | 'logical'
  backupDir: string
  fullIntervalDays: number
  fullAtHour: number
  incrementalIntervalMinutes: number
  retainFullSets: number
  compress: boolean
  linuxThrottleMBps: number
  stopServiceOnRestore: boolean
}

export const getMySQLBackupStatus = () => post<MySQLBackupStatus>('api/mysql/backup/status')

export const saveMySQLBackupConfig = (config: MySQLBackupConfigInput) =>
  post('api/mysql/backup/config/save', config)

export const listMySQLBackups = (setPageIndex: number, setPageSize: number, runPageIndex: number, runPageSize: number) =>
  post<MySQLBackupList>('api/mysql/backup/list', { setPageIndex, setPageSize, runPageIndex, runPageSize })

export const runMySQLBackup = (type: 'full' | 'incremental') =>
  post('api/mysql/backup/run', { type, requestID: newRequestID() })

export const restoreMySQLBackup = (setId: string, confirmPassword: string, pointInTime?: string, targetMismatchConfirmed = false) =>
  post('api/mysql/backup/restore', { setId, confirmPassword, pointInTime: pointInTime ?? '', targetMismatchConfirmed, requestID: newRequestID() })

export const deleteMySQLBackupSet = (setId: string) =>
  post('api/mysql/backup/delete', { setId, requestID: newRequestID() })
