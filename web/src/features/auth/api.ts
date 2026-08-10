import { ApiError } from '../../api/error'
import { postLocal } from '../../api/client.ts'
import type { ApiResponse } from '../../api/types'

export interface AuthUser {
  username: string
}

export interface LoginResult {
  sessionId: string
  username: string
}

export function login(username: string, password: string) {
  return postLocal<LoginResult>('api/auth/login', { username, password })
}

export function logout() {
  return postLocal<void>('api/auth/logout')
}

export function getCurrentUser() {
  return postLocal<AuthUser>('api/auth/me')
}

async function parseAuthResponse<T>(response: Response) {
  if (response.status === 401) {
    throw new ApiError('用户名或密码错误', 401)
  }
  if (!response.ok) {
    throw new ApiError(`请求失败（${response.status}）`, response.status)
  }
  const payload = await response.json() as ApiResponse<T>
  if (payload.code !== 0) {
    throw new ApiError(payload.msg || '请求失败', response.status, payload.code)
  }
  return payload.data
}

export async function loginRemote(baseUrl: string, username: string, password: string) {
  const url = new URL('api/auth/login', baseUrl.endsWith('/') ? baseUrl : `${baseUrl}/`).toString()
  const response = await fetch(url, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json;charset=utf-8' },
    body: JSON.stringify({ username, password }),
  })
  return parseAuthResponse<LoginResult>(response)
}

export async function verifyRemoteSession(baseUrl: string, sessionId: string) {
  const url = new URL('api/auth/me', baseUrl.endsWith('/') ? baseUrl : `${baseUrl}/`).toString()
  const response = await fetch(url, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json;charset=utf-8',
      Authorization: `Bearer ${sessionId}`,
    },
    body: JSON.stringify({}),
  })
  return parseAuthResponse<AuthUser>(response)
}
