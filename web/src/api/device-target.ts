export const LOCAL_DEVICE_ID = 'localhost'

const storageKey = 'jarmanage-device'

export interface DeviceTarget {
  deviceID: string
  deviceName: string
  deviceVisitAddress: string
  deviceUserName: string
  devicePassword: string
  deviceSessionToken?: string
}

const localDevice: DeviceTarget = {
  deviceID: LOCAL_DEVICE_ID,
  deviceName: '本机',
  deviceVisitAddress: '',
  deviceUserName: '',
  devicePassword: '',
}

function getContextPath() {
  const cookie = document.cookie.split('; ').find(item => item.startsWith('jarmanage-contextPath='))
  return cookie ? decodeURIComponent(cookie.split('=').slice(1).join('=')) : '/'
}

export function getRouterBasename() {
  const contextPath = getContextPath()
  if (contextPath === '/') return undefined
  return contextPath.replace(/\/$/, '')
}

function withTrailingSlash(value: string) {
  return value.endsWith('/') ? value : `${value}/`
}

export function getLocalBaseUrl() {
  return new URL(getContextPath(), window.location.origin).toString()
}

export function getActiveDevice() {
  const value = sessionStorage.getItem(storageKey)
  return value ? JSON.parse(value) as DeviceTarget : localDevice
}

export function isLocalDevice() {
  return getActiveDevice().deviceID === LOCAL_DEVICE_ID
}

export function setActiveDevice(device: DeviceTarget | null) {
  if (device) {
    sessionStorage.setItem(storageKey, JSON.stringify(device))
  } else {
    sessionStorage.removeItem(storageKey)
  }
}

export function getApiBaseUrl() {
  const device = getActiveDevice()
  return device.deviceID === LOCAL_DEVICE_ID ? getLocalBaseUrl() : withTrailingSlash(device.deviceVisitAddress)
}

export function getSessionAuthorization() {
  const device = getActiveDevice()
  if (device.deviceID !== LOCAL_DEVICE_ID && device.deviceSessionToken) {
    return `Bearer ${device.deviceSessionToken}`
  }
  return undefined
}

export function getWebSocketUrl(path: string) {
  return toWebSocketUrl(path, getApiBaseUrl())
}

export function getLocalWebSocketUrl(path: string) {
  return toWebSocketUrl(path, getLocalBaseUrl())
}

function toWebSocketUrl(path: string, base: string) {
  const baseUrl = new URL(path, base)
  baseUrl.protocol = baseUrl.protocol === 'https:' ? 'wss:' : 'ws:'
  return baseUrl.toString()
}
