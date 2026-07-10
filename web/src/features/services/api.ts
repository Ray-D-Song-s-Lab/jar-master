import { post } from '../../api/client.ts'

export interface Service {
  serviceName: string
  serviceStatus: 'RUNNING' | 'STOPPED'
}

export interface ServicePage {
  rows: Service[]
  total: number
}

export const listServices = (serviceName: string, pageIndex: number, pageSize: number) =>
  post<ServicePage>('api/service/list', { serviceName, pageIndex, pageSize })

export const startService = (serviceName: string) => post<void>('api/service/start', { serviceName })
export const stopService = (serviceName: string) => post<void>('api/service/stop', { serviceName })
