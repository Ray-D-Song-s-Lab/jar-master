// getRandomValues is available on the existing HTTP LAN console too.
export function newRequestID() {
  return Array.from(crypto.getRandomValues(new Uint32Array(4)), value => value.toString(16).padStart(8, '0')).join('')
}

export interface BackupTask {
  taskID: string
  action: string
  status: string
  message: string
  error: string
}
