import { post } from '../../api/client.ts'
import type { MetricPreview } from '../shared/metrics-api.ts'

export interface WarProject {
  projectID: string; projectName: string; serviceName: string; jarPackagePath: string; depolyPort: string; depolyBeforeParam: string; depolyAfterParam: string; createDate: string; lastDepolyDate: string; dependService: string; depolyRemark: string; depolyType: string; sortNum: string; groupGuid: string; javaHome: string; javaRuntime: string; initMemorySize: string; maxMemorySize: string; contextPath: string; warPort: string; skipScan: string
}
export interface WarSummary extends WarProject {
  projectStatus: string
  configFileCount: number
  commandCount: number
  groupName: string
  cpuPercent?: number
  memoryBytes?: number
  metricPreview?: MetricPreview[]
}
export const listWars = (params: Pick<WarSummary, 'projectName' | 'groupGuid' | 'projectStatus'>) => post<{ obj: WarSummary[] }>('api/war/list', params).then(data => data.obj)
export const getWar = (projectID: string) => post<{ obj: WarProject }>('api/war/detail', { projectID }).then(data => data.obj)
export const saveWar = (war: WarProject) => post<void>(war.projectID ? 'api/war/update' : 'api/war/insert', war)
export const deleteWar = (projectID: string) => post<void>('api/war/delete', { projectID })
