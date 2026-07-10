import { post } from '../../api/client.ts'

export interface SystemConfig {
  menuList: string
  version: string
}

export const getSystemConfig = () => post<SystemConfig>('api/config/system')