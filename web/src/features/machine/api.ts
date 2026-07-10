import { post } from '../../api/client.ts'

export interface MachineDetail {
  base: {
    machineName: string
    machineIp: string
    osName: string
    osArch: string
  }
  cpuNum: number
  totalMemory: number
  disk: DiskInfo[]
}

export interface DiskInfo {
  dirName: string
  total: number
  free: number
  used: number
  useRatio: number
}

export interface MachineUsage {
  loadRatio: number
  useRatio: number
}

export const getMachineDetail = () => post<MachineDetail>('api/machine/detail')
export const getMachineUsage = () => post<MachineUsage>('api/machine/refresh')
