export function backupJobLabel(job: string) {
  switch (job) {
    case 'full':
      return '正在备份：全量备份'
    case 'incremental':
      return '正在备份：增量备份'
    case 'restore':
      return '正在恢复'
    default:
      return job ? `正在执行：${job}` : '正在执行备份任务'
  }
}
