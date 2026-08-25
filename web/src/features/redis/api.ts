import { post } from '../../api/client.ts'
import { runInstallStream } from '../shared/install-stream.ts'
import type { InstallOptions } from '../shared/install-options-modal.tsx'

export interface RedisDb { dbIndex: number; dbName: string; keyCount: number }
export interface RedisKey { key: string; keyType: string; keyExpire: number }
export interface RedisRow { key?: string; value: string; index?: number; score?: number }

/** chroot 为 Linux 的离线发行包，zip 为 Windows 的 msys2 构建，none 表示不支持自动安装 */
export type RedisInstaller = 'chroot' | 'zip' | 'none'

export interface RedisStatus {
  open: boolean
  available: boolean
  host: string
  port: string
  bindAddress?: string
  user?: string
  installer: RedisInstaller
  canInstall: boolean
  installed: boolean
  serviceActive: boolean
  serviceName: string
  platform: string
  arch?: string
  target?: string
  installPath?: string
  dataPath?: string
  defaultInstallPath?: string
  defaultDataPath?: string
  credentialsPath?: string
  bundleVersion?: string
  engineVersion?: string
}

export interface RedisCredentials {
  user: string
  password: string
  port: string
  credentialsPath: string
}

export interface RedisInstallOptions {
  installPath: string
  dataPath: string
  port: string
  /** 绑定地址，留空使用 0.0.0.0 */
  listen: string
  /** 留空表示沿用安装脚本生成的随机密码 */
  password: string
}

export const getRedisStatus = () => post<RedisStatus>('api/redis/status')
export const saveRedisConnection = (connection: { host: string; port: string; user?: string; password?: string }) =>
  post<{ available: boolean; host: string; port: string }>('api/redis/connection/save', connection)
export const installRedis = (options: InstallOptions) => post<{ available: boolean; host: string; port: string; output: string }>('api/redis/install', options)
export const getRedisCredentials = () => post<RedisCredentials>('api/redis/credentials')
export const changeRedisPassword = (password: string) => post<{ warning?: string }>('api/redis/password', { password })
export const controlRedisService = (action: 'start' | 'stop' | 'restart') =>
  post<{ output: string; serviceActive: boolean }>('api/redis/service', { action })

export const installRedisChroot = (options: RedisInstallOptions, onProgress: (line: string) => void) =>
  runInstallStream({
    path: 'api/redis/install/stream',
    body: options,
    onProgress,
    pollStatus: async () => {
      const status = await getRedisStatus()
      return { available: status.available, host: status.host, port: status.port, user: status.user ?? '' }
    },
  })
export const listRedisDbs = () => post<{ obj: RedisDb[] }>('api/redis/getDataBaseInfo').then(data => data.obj)
export const listRedisKeys = (dbIndex: number, pattern: string, pageIndex: number, pageSize: number) => post<{ rows: RedisKey[]; total: number }>('api/redis/getDataBaseKeyList', { dbIndex, pattern, pageIndex, pageSize })
export const deleteRedisKey = (dbIndex: number, key: string) => post<void>('api/redis/deleteKey', { dbIndex, key })
export const flushRedisDb = (dbIndex: number) => post<void>('api/redis/flushDB', { dbIndex })
export const getRedisValue = (dbIndex: number, key: string) => post<{ key: string; keyExpire: number; keyType: string; value: RedisRow[] | string }>('api/redis/getValueDetail', { dbIndex, key })
export const updateRedisString = (dbIndex: number, key: string, keyExpire: number, value: string) => post<void>('api/redis/updateStringValue', { dbIndex, key, keyExpire, value })
export const updateRedisExpire = (dbIndex: number, key: string, keyExpire: number) => post<void>('api/redis/updateExpire', { dbIndex, key, keyExpire })
export const addRedisKey = (dbIndex: number, values: { key: string; keyType: string; keyExpire: number; value: string; hashKey?: string; score?: number }) => post<void>('api/redis/addKey', { dbIndex, ...values })
export const addRedisRow = (dbIndex: number, key: string, values: { hashKey?: string; value: string; score?: number }) => post<void>('api/redis/addRow', { dbIndex, key, ...values })
export const updateRedisRow = (dbIndex: number, key: string, keyType: string, payload: Record<string, string | number | undefined>) => post<void>('api/redis/updateRow', { dbIndex, key, keyType, ...payload })
export const deleteRedisRow = (dbIndex: number, key: string, payload: Record<string, string | number | undefined>) => post<void>('api/redis/deleteRow', { dbIndex, key, ...payload })
