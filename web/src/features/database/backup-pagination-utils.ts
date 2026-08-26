export const BACKUP_PAGE_SIZE = 10

export function sortBackupRuns<T extends { startedAt: string; runID: string }>(runs: T[]) {
  return [...runs].sort((left, right) => right.startedAt.localeCompare(left.startedAt) || right.runID.localeCompare(left.runID))
}
