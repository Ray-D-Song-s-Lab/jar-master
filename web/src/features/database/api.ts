import { post } from '../../api/client.ts'
import { ApiError } from '../../api/error.ts'
import { getApiBaseUrl, getSessionAuthorization } from '../../api/device-target.ts'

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
}

export const getDbStatus = (kind: DbKind) => post<DbStatus>(`api/${kind}/status`)

export const getDbCredentials = (kind: DbKind) => post<DbCredentials>(`api/${kind}/credentials`)

export const changeDbPassword = (kind: DbKind, password: string) =>
  post<{ warning?: string }>(`api/${kind}/password`, { password })

export const saveDbConnection = (kind: DbKind, connection: DbConnection) =>
  post<{ available: boolean }>(`api/${kind}/connection/save`, connection)

export const controlDbService = (kind: DbKind, action: 'start' | 'stop' | 'restart') =>
  post<{ output: string; serviceActive: boolean }>(`api/${kind}/service`, { action })

export interface DbInstallResult {
  available: boolean
  host: string
  port: string
  user: string
}

interface InstallEvent {
  message?: string
  output?: string
  success?: boolean
  host?: string
  port?: string
  user?: string
  error?: string
}

function sleep(ms: number) {
  return new Promise<void>(resolve => window.setTimeout(resolve, ms))
}

function resultFromStatus(status: DbStatus): DbInstallResult {
  return { available: status.available, host: status.host, port: status.port, user: status.user }
}

function resultFromComplete(complete: InstallEvent): DbInstallResult {
  if (complete.error) {
    throw new ApiError(complete.error, undefined, undefined, { output: complete.output ?? '' })
  }
  return {
    available: complete.success ?? false,
    host: complete.host ?? '',
    port: complete.port ?? '',
    user: complete.user ?? '',
  }
}

// 解包 rootfs 与初始化数据目录耗时较长，安装走 SSE；同时轮询状态兜底，
// 避免反向代理断流后前端一直等待。
export async function installDatabase(
  kind: DbKind,
  options: DbInstallOptions,
  onProgress: (line: string) => void,
): Promise<DbInstallResult> {
  const controller = new AbortController()
  const timer = window.setTimeout(() => controller.abort(), 20 * 60 * 1000)

  try {
    const authorization = getSessionAuthorization()
    const url = new URL(`api/${kind}/install/stream`, getApiBaseUrl()).toString()
    const response = await fetch(url, {
      method: 'POST',
      credentials: 'include',
      headers: {
        'Content-Type': 'application/json;charset=utf-8',
        ...(authorization ? { Authorization: authorization } : {}),
      },
      body: JSON.stringify(options),
      signal: controller.signal,
    })
    if (!response.ok || !response.body) {
      throw new ApiError(`请求失败（${response.status}）`, response.status)
    }

    const reader = response.body.getReader()
    const decoder = new TextDecoder()
    let buffered = ''
    let complete: InstallEvent | undefined
    let settled = false

    const consumeEvent = (block: string) => {
      const event = block.match(/^event:\s*(.+)$/m)?.[1]?.trim()
      const dataLines = block
        .split('\n')
        .filter(line => line.startsWith('data:'))
        .map(line => line.slice(5).trimStart())
      if (!event || dataLines.length === 0) return
      const data = JSON.parse(dataLines.join('\n')) as InstallEvent
      if (event === 'progress' && data.message) onProgress(data.message)
      if (event === 'complete') complete = data
    }

    const readUntilComplete = async (): Promise<DbInstallResult | undefined> => {
      try {
        while (true) {
          const { done, value } = await reader.read()
          buffered += decoder.decode(value ?? new Uint8Array(), { stream: !done })
          const blocks = buffered.split('\n\n')
          buffered = blocks.pop() ?? ''
          blocks.forEach(consumeEvent)
          if (complete) return resultFromComplete(complete)
          if (done) break
        }
        if (buffered) {
          consumeEvent(buffered)
          if (complete) return resultFromComplete(complete)
        }
      } catch (error) {
        if (settled || (error instanceof DOMException && error.name === 'AbortError')) {
          return undefined
        }
        throw error
      }
      return undefined
    }

    const pollUntilAvailable = async (): Promise<DbInstallResult | undefined> => {
      while (!settled) {
        await sleep(5000)
        if (settled) return undefined
        try {
          const status = await getDbStatus(kind)
          if (status.available) {
            settled = true
            controller.abort()
            void reader.cancel()
            return resultFromStatus(status)
          }
        } catch {
          // 安装过程中状态接口可能短暂失败，忽略
        }
      }
      return undefined
    }

    const streamTask = readUntilComplete().then(result => {
      if (result) settled = true
      return result
    })
    const pollTask = pollUntilAvailable()

    const first = await Promise.race([streamTask, pollTask])
    if (first) return first

    const second = await Promise.race([
      streamTask.then(r => r ?? pollTask),
      pollTask.then(r => r ?? streamTask),
    ])
    if (second) return second

    const status = await getDbStatus(kind)
    if (status.available) return resultFromStatus(status)
    throw new ApiError('安装连接意外中断')
  } finally {
    window.clearTimeout(timer)
  }
}
