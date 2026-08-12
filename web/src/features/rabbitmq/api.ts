import { post } from '../../api/client.ts'
import { ApiError } from '../../api/error.ts'
import { getApiBaseUrl, getSessionAuthorization } from '../../api/device-target.ts'

export interface RabbitmqStatus {
  open: boolean
  available: boolean
  host: string
  port: string
  canInstall: boolean
  installed: boolean
  platform?: string
  arch?: string
  target?: string
  installPath?: string
  delayedPluginEnabled: boolean
}

export const getRabbitmqStatus = () => post<RabbitmqStatus>('api/rabbitmq/status')
export const saveRabbitmqConnection = (host: string, port: string) =>
  post<{ available: boolean; host: string; port: string; delayedPluginEnabled: boolean }>(
    'api/rabbitmq/connection/save',
    { host, port },
  )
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

export async function installRabbitmq(onProgress: (line: string) => void): Promise<RabbitmqInstallResult> {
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
      body: '{}',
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
