import { ApiError } from './error'
import { getApiBaseUrl, getSessionAuthorization, getLocalBaseUrl, isLocalDevice } from './device-target'
import type { ApiResponse } from './types'

type RequestBody = object | FormData | undefined

interface RequestOptions extends Omit<RequestInit, 'body' | 'method'> {
  signal?: AbortSignal
}

function getLoginPath() {
  const contextPath = getLocalBaseUrl().replace(window.location.origin, '').replace(/\/$/, '')
  return `${contextPath}/login`
}

function redirectToLogin() {
  if (window.location.pathname.endsWith('/login')) return
  window.location.assign(getLoginPath())
}

function getUrl(path: string, baseUrl = getApiBaseUrl()) {
  return new URL(path.replace(/^\//, ''), baseUrl).toString()
}

function headers(body: RequestBody) {
  const authorization = getSessionAuthorization()
  return {
    ...(body instanceof FormData ? {} : { 'Content-Type': 'application/json;charset=utf-8' }),
    ...(authorization ? { Authorization: authorization } : {}),
  }
}

function assertSuccess<T>(response: ApiResponse<T>) {
  if (response.code !== 0) {
    throw new ApiError(response.msg || '请求失败', undefined, response.code, response.data as Record<string, unknown>)
  }
  return response.data
}

async function request<T>(path: string, body: RequestBody, options: RequestOptions | undefined, baseUrl?: string) {
  const response = await fetch(getUrl(path, baseUrl), {
    ...options,
    method: 'POST',
    credentials: 'include',
    headers: { ...headers(body), ...options?.headers },
    body: body instanceof FormData ? body : JSON.stringify(body ?? {}),
  })
  if (response.status === 401) {
    if (isLocalDevice()) redirectToLogin()
    throw new ApiError('未登录或会话已过期', 401)
  }
  if (!response.ok) {
    throw new ApiError(`请求失败（${response.status}）`, response.status)
  }
  return assertSuccess(await response.json() as ApiResponse<T>)
}

export function post<T>(path: string, body?: RequestBody, options?: RequestOptions) {
  return request<T>(path, body, options)
}

export function postLocal<T>(path: string, body?: RequestBody, options?: RequestOptions) {
  return request<T>(path, body, options, getLocalBaseUrl())
}

export function downloadUrl(path: string, params: Record<string, string | number | undefined>) {
  const url = new URL(getUrl(path))
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined) url.searchParams.set(key, String(value))
  }
  return url.toString()
}

export async function downloadFile(path: string, params: Record<string, string | number | undefined>, filename: string) {
  const url = downloadUrl(path, params)
  const response = await fetch(url, {
    method: 'GET',
    cache: 'no-store',
    credentials: 'include',
    headers: headers(undefined),
  })
  if (response.status === 401) {
    if (isLocalDevice()) redirectToLogin()
    throw new ApiError('未登录或会话已过期', 401)
  }
  if (!response.ok) {
    throw new ApiError(`下载失败（${response.status}）`, response.status)
  }
  const blob = await response.blob()
  const objectUrl = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = objectUrl
  anchor.download = filename
  anchor.click()
  URL.revokeObjectURL(objectUrl)
}

export function upload<T>(path: string, formData: FormData, onProgress?: (percent: number) => void) {
  return new Promise<T>((resolve, reject) => {
    const request = new XMLHttpRequest()
    request.open('POST', getUrl(path))
    request.withCredentials = true
    const authorization = getSessionAuthorization()
    if (authorization) request.setRequestHeader('Authorization', authorization)
    request.upload.onprogress = event => {
      if (event.lengthComputable) onProgress?.(Math.round(event.loaded / event.total * 100))
    }
    request.onerror = () => reject(new ApiError('网络连接失败'))
    request.onload = () => {
      if (request.status === 401) {
        if (isLocalDevice()) redirectToLogin()
        reject(new ApiError('未登录或会话已过期', 401))
        return
      }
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
