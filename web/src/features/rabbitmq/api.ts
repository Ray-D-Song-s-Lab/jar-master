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

    const consumeEvent = (block: string) => {
      const event = block.match(/^event:\s*(.+)$/m)?.[1]
      const rawData = block.match(/^data:\s*(.+)$/m)?.[1]
      if (!event || !rawData) return
      const data = JSON.parse(rawData) as InstallEvent
      if (event === 'progress' && data.message) onProgress(data.message)
      if (event === 'complete') complete = data
    }

    while (true) {
      const { done, value } = await reader.read()
      buffered += decoder.decode(value ?? new Uint8Array(), { stream: !done })
      const blocks = buffered.split('\n\n')
      buffered = blocks.pop() ?? ''
      blocks.forEach(consumeEvent)
      if (done) break
    }
    if (buffered) consumeEvent(buffered)

    if (!complete) throw new ApiError('安装连接意外中断')
    if (complete.error) throw new ApiError(complete.error, undefined, undefined, { output: complete.output ?? '' })
    return {
      available: complete.success ?? false,
      delayedPluginEnabled: complete.success ?? false,
      host: complete.host ?? '',
      port: complete.port ?? '',
      output: complete.output ?? '',
    }
  } finally {
    window.clearTimeout(timer)
  }
}
