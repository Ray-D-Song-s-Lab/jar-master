import { post } from '../../api/client.ts'

export type ServiceMetricType = 'jar' | 'war' | 'native'
export type MetricRange = '1h' | '6h' | '24h' | '72h'

export interface MetricPreview {
  ts: number
  cpuPercent: number
  memBytes: number
}

export interface MetricPoint {
  ts: number
  cpuAvg: number
  cpuMax: number
  memAvg: number
  memMax: number
}

export interface MetricHistoryResponse {
  points: MetricPoint[]
  latest: MetricPreview | null
}

export function getServiceMetricsHistory(
  serviceType: ServiceMetricType,
  serviceId: string,
  range: MetricRange,
) {
  return post<MetricHistoryResponse>('api/metrics/history', { serviceType, serviceId, range })
}
