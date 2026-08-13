export const EXCHANGE_TYPES = ['direct', 'fanout', 'topic', 'headers', 'x-delayed-message']

export const DESTINATION_TYPES = [
  { value: 'queue', label: '队列' },
  { value: 'exchange', label: '交换机' },
]

/** 默认交换机的名称为空字符串，界面上沿用管理插件的显示方式。 */
export function exchangeLabel(name: string) {
  return name === '' ? '(AMQP default)' : name
}

export function formatBytes(value?: number) {
  if (value === undefined || value === null) return '-'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let size = value
  let unit = 0
  while (size >= 1024 && unit < units.length - 1) {
    size /= 1024
    unit += 1
  }
  return `${size.toFixed(unit === 0 ? 0 : 1)} ${units[unit]}`
}

export function formatUptime(milliseconds?: number) {
  if (!milliseconds) return '-'
  const totalMinutes = Math.floor(milliseconds / 60000)
  const days = Math.floor(totalMinutes / 1440)
  const hours = Math.floor((totalMinutes % 1440) / 60)
  const minutes = totalMinutes % 60
  if (days > 0) return `${days} 天 ${hours} 小时`
  if (hours > 0) return `${hours} 小时 ${minutes} 分`
  return `${minutes} 分`
}

export function formatRate(rate?: number) {
  return `${(rate ?? 0).toFixed(1)}/s`
}
