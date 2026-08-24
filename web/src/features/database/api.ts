import { post } from '../../api/client.ts'
import { runInstallStream } from '../shared/install-stream.ts'
import type { InstallStreamResult } from '../shared/install-stream.ts'

export type DbKind = 'mysql' | 'postgres'

export interface DbMeta {
  kind: DbKind
  label: string
  /** 侧边栏与页签使用的 tag */
  tag: string
  defaultPort: string
  defaultUser: string
  /** 安装脚本对应的监听参数说明 */
  listenLabel: string
  listenPlaceholder: string
  listenHint: string
}

export const DB_META: Record<DbKind, DbMeta> = {
  mysql: {
    kind: 'mysql',
    label: 'MySQL',
    tag: 'MySQL',
    defaultPort: '3306',
    defaultUser: 'root',
    listenLabel: '绑定地址',
    listenPlaceholder: '0.0.0.0',
    listenHint: '写入 bind-address，默认 0.0.0.0 表示监听所有网卡。',
  },
  postgres: {
    kind: 'postgres',
    label: 'PostgreSQL',
    tag: 'PostgreSQL',
    defaultPort: '5432',
    defaultUser: 'postgres',
    listenLabel: '监听地址',
    listenPlaceholder: '*',
    listenHint: '写入 listen_addresses，默认 * 表示监听所有网卡。',
  },
}

export interface DbStatus {
  open: boolean
  available: boolean
  host: string
  port: string
  user: string
  tlsMode?: string
  tlsCAFile?: string
  canInstall: boolean
  installed: boolean
  serviceActive: boolean
  serviceName: string
  platform: string
  arch?: string
  target?: string
  installPath: string
  dataPath: string
  defaultInstallPath: string
  defaultDataPath: string
  credentialsPath: string
  bundleVersion?: string
  engineVersion?: string
}

export interface DbCredentials {
  user: string
  password: string
  port: string
  credentialsPath: string
}

export interface DbInstallOptions {
  installPath: string
  dataPath: string
  port: string
  listen: string
  /** 留空表示沿用安装脚本生成的随机密码 */
  password: string
}

export interface DbConnection {
  host: string
  port: string
  user: string
  /** 留空表示沿用已保存的密码 */
  password: string
  tlsMode?: string
  tlsCAFile?: string
  serviceName?: string
  dataPath?: string
}

export const getDbStatus = (kind: DbKind) => post<DbStatus>(`api/${kind}/status`)

export const getDbCredentials = (kind: DbKind) => post<DbCredentials>(`api/${kind}/credentials`)

export const changeDbPassword = (kind: DbKind, password: string) =>
  post<{ warning?: string }>(`api/${kind}/password`, { password })

export const saveDbConnection = (kind: DbKind, connection: DbConnection) =>
  post<{ available: boolean }>(`api/${kind}/connection/save`, connection)

export const controlDbService = (kind: DbKind, action: 'start' | 'stop' | 'restart') =>
  post<{ output: string; serviceActive: boolean }>(`api/${kind}/service`, { action })

export type DbInstallResult = InstallStreamResult

export const installDatabase = (
  kind: DbKind,
  options: DbInstallOptions,
  onProgress: (line: string) => void,
) =>
  runInstallStream({
    path: `api/${kind}/install/stream`,
    body: options,
    onProgress,
    pollStatus: async () => {
      const status = await getDbStatus(kind)
      return { available: status.available, host: status.host, port: status.port, user: status.user }
    },
  })
