import { post } from '../../api/client.ts'
import { ApiError } from '../../api/error.ts'
import { getApiBaseUrl, getSessionAuthorization } from '../../api/device-target.ts'
import type { RabbitmqInstallOptions } from './rabbitmq-install-modal.tsx'

export interface RabbitmqStatus {
  open: boolean
  available: boolean
  managementAvailable: boolean
  host: string
  port: string
  managementPort: string
  user: string
  vhost: string
  canInstall: boolean
  installed: boolean
  platform?: string
  arch?: string
  target?: string
  installPath?: string
  dataPath?: string
  confPath?: string
  logPath?: string
  credentialsPath?: string
  bindAddress?: string
  defaultInstallPath?: string
  delayedPluginEnabled: boolean
}

export interface RabbitmqConnection {
  host: string
  port: string
  managementPort: string
  user: string
  /** 留空表示沿用已保存的密码 */
  password: string
  vhost: string
}

export interface RabbitmqCredentials {
  user: string
  password: string
  port: string
  managementPort: string
  vhost: string
  credentialsPath: string
}

export const getRabbitmqStatus = () => post<RabbitmqStatus>('api/rabbitmq/status')
export const getRabbitmqCredentials = () => post<RabbitmqCredentials>('api/rabbitmq/credentials')

export const saveRabbitmqConnection = (connection: RabbitmqConnection) =>
  post<{
    available: boolean
    managementAvailable: boolean
    host: string
    port: string
    managementPort: string
    delayedPluginEnabled: boolean
  }>('api/rabbitmq/connection/save', connection)

// ========== 管理接口 ==========

export interface RabbitmqOverview {
  rabbitmq_version?: string
  erlang_version?: string
  product_name?: string
  product_version?: string
  cluster_name?: string
  node?: string
  management_version?: string
  object_totals?: {
    connections?: number
    channels?: number
    consumers?: number
    exchanges?: number
    queues?: number
  }
  queue_totals?: {
    messages?: number
    messages_ready?: number
    messages_unacknowledged?: number
  }
  message_stats?: {
    publish?: number
    publish_details?: { rate?: number }
    deliver_get?: number
    deliver_get_details?: { rate?: number }
    ack?: number
    ack_details?: { rate?: number }
  }
}

export interface RabbitmqNode {
  name: string
  type?: string
  running?: boolean
  uptime?: number
  mem_used?: number
  mem_limit?: number
  disk_free?: number
  fd_used?: number
  fd_total?: number
  proc_used?: number
  proc_total?: number
}

export interface RabbitmqVHost {
  name: string
  description?: string
  messages?: number
}

export interface RabbitmqQueue {
  name: string
  vhost: string
  state?: string
  durable?: boolean
  auto_delete?: boolean
  exclusive?: boolean
  messages?: number
  messages_ready?: number
  messages_unacknowledged?: number
  consumers?: number
  memory?: number
  node?: string
}

export interface RabbitmqExchange {
  name: string
  vhost: string
  type: string
  durable?: boolean
  auto_delete?: boolean
  internal?: boolean
}

export interface RabbitmqBinding {
  source: string
  vhost: string
  destination: string
  destination_type: string
  routing_key: string
  properties_key?: string
  arguments?: Record<string, unknown>
}

export interface RabbitmqMessage {
  payload: string
  payload_bytes?: number
  payload_encoding?: string
  routing_key?: string
  exchange?: string
  redelivered?: boolean
  message_count?: number
  properties?: Record<string, unknown>
}

export const getRabbitmqOverview = () =>
  post<{ overview: RabbitmqOverview; nodes: RabbitmqNode[] }>('api/rabbitmq/overview')

export const listVhosts = () =>
  post<{ rows: RabbitmqVHost[]; current: string }>('api/rabbitmq/vhosts')

export const createVhost = (input: { name: string; description: string }) =>
  post<unknown>('api/rabbitmq/vhosts/save', input)

export const deleteVhost = (name: string) =>
  post<unknown>('api/rabbitmq/vhosts/delete', { name })

export const listQueues = (vhost: string) =>
  post<{ rows: RabbitmqQueue[] }>('api/rabbitmq/queues/list', { vhost })

export const getQueue = (vhost: string, name: string) =>
  post<{ obj: RabbitmqQueue }>('api/rabbitmq/queues/detail', { vhost, name })

export const createQueue = (input: { vhost: string; name: string; durable: boolean; autoDelete: boolean }) =>
  post<unknown>('api/rabbitmq/queues/save', input)

export const deleteQueue = (vhost: string, name: string) =>
  post<unknown>('api/rabbitmq/queues/delete', { vhost, name })

export const purgeQueue = (vhost: string, name: string) =>
  post<unknown>('api/rabbitmq/queues/purge', { vhost, name })

export const getQueueMessages = (vhost: string, name: string, count: number) =>
  post<{ rows: RabbitmqMessage[] }>('api/rabbitmq/queues/messages', { vhost, name, count })

export const listExchanges = (vhost: string) =>
  post<{ rows: RabbitmqExchange[] }>('api/rabbitmq/exchanges/list', { vhost })

export const createExchange = (input: {
  vhost: string
  name: string
  type: string
  durable: boolean
  autoDelete: boolean
  internal: boolean
}) => post<unknown>('api/rabbitmq/exchanges/save', input)

export const deleteExchange = (vhost: string, name: string) =>
  post<unknown>('api/rabbitmq/exchanges/delete', { vhost, name })

export const publishMessage = (input: { vhost: string; exchange: string; routingKey: string; payload: string }) =>
  post<{ routed: boolean }>('api/rabbitmq/exchanges/publish', input)

export const listBindings = (vhost: string) =>
  post<{ rows: RabbitmqBinding[] }>('api/rabbitmq/bindings/list', { vhost })

export const createBinding = (input: {
  vhost: string
  source: string
  destination: string
  destinationType: string
  routingKey: string
}) => post<unknown>('api/rabbitmq/bindings/save', input)

export const deleteBinding = (input: {
  vhost: string
  source: string
  destination: string
  destinationType: string
  propertiesKey: string
}) => post<unknown>('api/rabbitmq/bindings/delete', input)
export interface RabbitmqInstallResult {
  available: boolean
  host: string
  port: string
  output: string
  delayedPluginEnabled: boolean
}

interface InstallEvent {
  message?: string
  output?: string
  success?: boolean
  host?: string
  port?: string
  error?: string
}

function sleep(ms: number) {
  return new Promise<void>(resolve => window.setTimeout(resolve, ms))
}

function resultFromStatus(status: RabbitmqStatus): RabbitmqInstallResult {
  return {
    available: status.available,
    delayedPluginEnabled: status.delayedPluginEnabled,
    host: status.host,
    port: status.port,
    output: '',
  }
}

function resultFromComplete(complete: InstallEvent): RabbitmqInstallResult {
  if (complete.error) throw new ApiError(complete.error, undefined, undefined, { output: complete.output ?? '' })
  return {
    available: complete.success ?? false,
    delayedPluginEnabled: complete.success ?? false,
    host: complete.host ?? '',
    port: complete.port ?? '',
    output: complete.output ?? '',
  }
}

export async function installRabbitmq(
  options: RabbitmqInstallOptions,
  onProgress: (line: string) => void,
): Promise<RabbitmqInstallResult> {
  const controller = new AbortController()
  const timer = window.setTimeout(() => controller.abort(), 15 * 60 * 1000)

  try {
    const authorization = getSessionAuthorization()
    const url = new URL('api/rabbitmq/install/stream', getApiBaseUrl()).toString()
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

    const readUntilComplete = async (): Promise<RabbitmqInstallResult | undefined> => {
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

    const pollUntilAvailable = async (): Promise<RabbitmqInstallResult | undefined> => {
      while (!settled) {
        await sleep(5000)
        if (settled) return undefined
        try {
          const status = await getRabbitmqStatus()
          if (status.available) {
            settled = true
            controller.abort()
            void reader.cancel()
            return resultFromStatus(status)
          }
        } catch {
          // ignore transient status errors during install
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

    const status = await getRabbitmqStatus()
    if (status.available) return resultFromStatus(status)
    throw new ApiError('安装连接意外中断')
  } finally {
    window.clearTimeout(timer)
  }
}
