import { ApiError } from './error'
import { getApiBaseUrl, getAuthorization, getLocalBaseUrl } from './device-target'
import type { ApiResponse } from './types'

type RequestBody = object | FormData | undefined

interface RequestOptions extends Omit<RequestInit, 'body' | 'method'> {
  signal?: AbortSignal
}

function getUrl(path: string, baseUrl = getApiBaseUrl()) {
  return new URL(path.replace(/^\//, ''), baseUrl).toString()
}

function headers(body: RequestBody, includeAuthorization = true) {
  const authorization = getAuthorization()
  return {
    ...(body instanceof FormData ? {} : { 'Content-Type': 'application/json;charset=utf-8' }),
    ...(includeAuthorization && authorization ? { Authorization: authorization } : {}),
  }
}

function assertSuccess<T>(response: ApiResponse<T>) {
  if (response.code !== 0) {
    throw new ApiError(response.msg || '请求失败', undefined, response.code, response.data as Record<string, unknown>)
  }
  return response.data
}

async function request<T>(path: string, body: RequestBody, options: RequestOptions | undefined, baseUrl?: string, local = false) {
  const response = await fetch(getUrl(path, baseUrl), {
    ...options,
    method: 'POST',
    headers: { ...headers(body, !local), ...options?.headers },
    body: body instanceof FormData ? body : JSON.stringify(body ?? {}),
  })
  if (!response.ok) {
    throw new ApiError(`请求失败（${response.status}）`, response.status)
  }
  return assertSuccess(await response.json() as ApiResponse<T>)
}

export function post<T>(path: string, body?: RequestBody, options?: RequestOptions) {
  return request<T>(path, body, options)
}

export function postLocal<T>(path: string, body?: RequestBody, options?: RequestOptions) {
  return request<T>(path, body, options, getLocalBaseUrl(), true)
}

export function downloadUrl(path: string, params: Record<string, string | number | undefined>) {
  const url = new URL(getUrl(path))
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined) url.searchParams.set(key, String(value))
  }
  return url.toString()
}

export function upload<T>(path: string, formData: FormData, onProgress?: (percent: number) => void) {
  return new Promise<T>((resolve, reject) => {
    const request = new XMLHttpRequest()
    request.open('POST', getUrl(path))
    const authorization = getAuthorization()
    if (authorization) request.setRequestHeader('Authorization', authorization)
    request.upload.onprogress = event => {
      if (event.lengthComputable) onProgress?.(Math.round(event.loaded / event.total * 100))
    }
    request.onerror = () => reject(new ApiError('网络连接失败'))
    request.onload = () => {
      if (request.status < 200 || request.status >= 300) {
        reject(new ApiError(`上传失败（${request.status}）`, request.status))
        return
      }
      try {
        resolve(assertSuccess(JSON.parse(request.responseText) as ApiResponse<T>))
      } catch (error) {
        reject(error)
      }
    }
    request.send(formData)
  })
}
