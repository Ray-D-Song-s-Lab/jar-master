import { post } from '../../api/client.ts'
import type { MetricPreview } from '../shared/metrics-api.ts'

export interface Project {
  projectID: string
  projectName: string
  serviceName: string
  jarPackagePath: string
  depolyPort: string
  depolyBeforeParam: string
  depolyAfterParam: string
  createDate: string
  lastDepolyDate: string
  dependService: string
  depolyRemark: string
  depolyType: string
  sortNum: string
  groupGuid: string
  javaHome: string
  javaRuntime: string
  needWatch: string
}

export interface ProjectSummary extends Project {
  projectStatus: string
  configFileCount: number
  commandCount: number
  groupName: string
  cpuPercent?: number
  memoryBytes?: number
  metricPreview?: MetricPreview[]
}

export const listProjects = (params: Pick<ProjectSummary, 'projectName' | 'groupGuid' | 'projectStatus'>) => post<{ obj: ProjectSummary[] }>('api/project/list', params).then(data => data.obj)
export const getProject = (projectID: string) => post<{ obj: Project }>('api/project/detail', { projectID }).then(data => data.obj)
export const saveProject = (project: Project) => post<void>(project.projectID ? 'api/project/update' : 'api/project/insert', project)
export const deleteProject = (projectID: string) => post<void>('api/project/delete', { projectID })
