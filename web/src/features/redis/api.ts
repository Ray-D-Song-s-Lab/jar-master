import { post } from '../../api/client.ts'
import type { InstallOptions } from '../shared/install-options-modal.tsx'

export interface RedisDb { dbIndex: number; dbName: string; keyCount: number }
export interface RedisKey { key: string; keyType: string; keyExpire: number }
export interface RedisRow { key?: string; value: string; index?: number; score?: number }
export interface RedisStatus {
  open: boolean
  available: boolean
  host: string
  port: string
  user?: string
  canInstall: boolean
  installed: boolean
  platform: string
  arch?: string
  target?: string
  installPath?: string
  defaultInstallPath?: string
}

export const getRedisStatus = () => post<RedisStatus>('api/redis/status')
export const saveRedisConnection = (host: string, port: string) => post<{ available: boolean; host: string; port: string }>('api/redis/connection/save', { host, port })
export const installRedis = (options: InstallOptions) => post<{ available: boolean; host: string; port: string; output: string }>('api/redis/install', options)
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