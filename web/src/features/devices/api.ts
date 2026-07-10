import { postLocal } from '../../api/client.ts'
import type { DeviceTarget } from '../../api/device-target.ts'

export type Device = DeviceTarget

export function listDevices() {
  return postLocal<{ obj: Device[] }>('api/device/list').then(data => data.obj)
}

export function saveDevice(device: Device) {
  return postLocal<void>(device.deviceID ? 'api/device/update' : 'api/device/insert', device)
}

export function deleteDevice(deviceID: string) {
  return postLocal<void>('api/device/delete', { deviceID })
}

export function getDevice(deviceID: string) {
  return postLocal<{ obj: Device }>('api/device/detail', { deviceID }).then(data => data.obj)
}
