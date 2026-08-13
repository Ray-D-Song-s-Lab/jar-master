import { ApiError } from '../../api/error.ts'
import { getApiBaseUrl, getSessionAuthorization } from '../../api/device-target.ts'

export interface InstallStreamResult {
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

function resultFromComplete(complete: InstallEvent): InstallStreamResult {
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
export async function runInstallStream(options: {
  /** SSE 端点，例如 api/mysql/install/stream */
  path: string
  body: unknown
  onProgress: (line: string) => void
  /** 兜底轮询，返回可用状态即视为安装成功 */
  pollStatus: () => Promise<InstallStreamResult>
}): Promise<InstallStreamResult> {
  const controller = new AbortController()
  const timer = window.setTimeout(() => controller.abort(), 20 * 60 * 1000)

  try {
    const authorization = getSessionAuthorization()
    const url = new URL(options.path, getApiBaseUrl()).toString()
    const response = await fetch(url, {
      method: 'POST',
      credentials: 'include',
      headers: {
        'Content-Type': 'application/json;charset=utf-8',
        ...(authorization ? { Authorization: authorization } : {}),
      },
      body: JSON.stringify(options.body),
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
      if (event === 'progress' && data.message) options.onProgress(data.message)
      if (event === 'complete') complete = data
    }

    const readUntilComplete = async (): Promise<InstallStreamResult | undefined> => {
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

    const pollUntilAvailable = async (): Promise<InstallStreamResult | undefined> => {
      while (!settled) {
        await sleep(5000)
        if (settled) return undefined
        try {
          const status = await options.pollStatus()
          if (status.available) {
            settled = true
            controller.abort()
            void reader.cancel()
            return status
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

    const status = await options.pollStatus()
    if (status.available) return status
    throw new ApiError('安装连接意外中断')
  } finally {
    window.clearTimeout(timer)
  }
}
