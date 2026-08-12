import { post } from '../../api/client.ts'

export interface SystemConfig {
  version: string
}

export const getSystemConfig = () => post<SystemConfig>('api/config/system')