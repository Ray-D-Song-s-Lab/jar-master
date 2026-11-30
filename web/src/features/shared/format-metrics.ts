export function formatMemoryBytes(bytes?: number): string {
  if (!bytes || bytes <= 0) return '-'
  const mib = bytes / (1024 * 1024)
  if (mib >= 1024) return `${(mib / 1024).toFixed(2)} GiB`
  if (mib >= 10) return `${mib.toFixed(0)} MiB`
  return `${mib.toFixed(1)} MiB`
}

export function formatCpuPercent(value?: number): string {
  if (value === undefined || value === null || Number.isNaN(value)) return '-'
  return `${value.toFixed(1)}%`
}
