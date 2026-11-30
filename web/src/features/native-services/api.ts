import { post, upload } from '../../api/client.ts'
import type { MetricPreview } from '../shared/metrics-api.ts'

const base = 'api/native-services'

export interface HealthCheck {
  port: number
  path: string
}

export interface BinaryVersion {
  id: string
  name: string
  sha256: string
  size: number
  created: string
}

export type ServiceAction = 'deploy' | 'rollback' | 'start' | 'stop' | 'restart' | 'uninstall' | 'recover'

export interface Operation {
  id: string
  action: Exclude<ServiceAction, 'recover'>
  phase: 'queued' | 'changing' | 'rollback' | 'committed' | 'succeeded' | 'failed'
  busy: boolean
  message: string
  health: '' | 'process' | 'http'
}

export interface BinaryService {
  id: string
  name: string
  dataDir: string
  status: {
    state: 'uninstalled' | 'stopped' | 'starting' | 'running' | 'stopping' | 'failed' | 'unknown'
    enabled: boolean
    installed: boolean
  }
  statusError?: string
  args: string[]
  envNames: string[]
  autostart: boolean
  health: HealthCheck | null
  active: BinaryVersion | null
  previous: string
  last: Operation | null
  deployment: Operation | null
  cpuPercent?: number
  memoryBytes?: number
  metricPreview?: MetricPreview[]
}

export interface ServiceEdit {
  id?: string
  name: string
  args: string[]
  env: Record<string, string | null>
  autostart: boolean
  health: HealthCheck | null
}

export const listBinaryServices = () => post<{ services: BinaryService[] }>(base + '/list').then(data => data.services)

export const detailBinaryService = (id: string) => post<{ service: BinaryService, versions: BinaryVersion[] }>(base + '/detail', { id })

export const saveBinaryService = (input: ServiceEdit) => post<{ id: string }>(base + '/save', input)

export const controlBinaryService = (id: string, action: ServiceAction, version?: string) =>
  post<{ operationID: string }>(base + '/action', { id, action, version })

export const binaryServiceLogs = (id: string) => post<{ log: string }>(base + '/logs', { id }).then(data => data.log)

export function uploadBinaryVersion(id: string, file: File, onProgress: (percent: number) => void) {
  const form = new FormData()
  form.append('file', file)
  return upload<{ version: BinaryVersion }>(base + '/upload/' + id, form, onProgress).then(data => data.version)
}

export function servicePending(operation: Operation | null) {
  return Boolean(operation && operation.phase !== 'succeeded' && operation.phase !== 'failed')
}
