import { BackupWorkerStatus } from './backup-worker-status.tsx'
import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Badge, Button, Card, Col, Form, Modal, Row, Stack, Table } from 'react-bootstrap'
import { ApiError } from '../../api/error.ts'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { useToast } from '../shared/use-toast.ts'
import { BackupPagination } from './backup-pagination.tsx'
import { BACKUP_PAGE_SIZE, sortBackupRuns } from './backup-pagination-utils.ts'
import { backupJobLabel } from './backup-job-label.ts'
import { PitrTimePicker } from './pitr-time-picker.tsx'
import {
  deleteMySQLBackupSet,
  getMySQLBackupStatus,
  listMySQLBackups,
  restoreMySQLBackup,
  runMySQLBackup,
  saveMySQLBackupConfig,
  type MySQLBackupConfigInput,
  type MySQLBackupSet,
} from './mysql-backup-api.ts'

function formatBytes(n: number) {
  if (!n) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  let v = n
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${v.toFixed(1)} ${units[i]}`
}

function StatusBadge({ status }: { status: string }) {
  const map: Record<string, string> = {
    active: 'primary',
    completed: 'success',
    restoring: 'warning',
    failed: 'danger',
    running: 'info',
    success: 'success',
  }
  return <Badge bg={map[status] ?? 'secondary'}>{status}</Badge>
}

function configFromStatus(status: Awaited<ReturnType<typeof getMySQLBackupStatus>>): MySQLBackupConfigInput {
  return {
    enabled: status.enabled,
    mode: status.mode,
    backupDir: status.backupDir,
    fullIntervalDays: status.fullIntervalDays,
    fullAtHour: status.fullAtHour,
    incrementalIntervalMinutes: status.incrementalIntervalMinutes,
    retainFullSets: status.retainFullSets,
    compress: status.compress,
    linuxThrottleMBps: status.linuxThrottleMBps,
    stopServiceOnRestore: status.effectiveMode === 'logical' ? false : status.stopServiceOnRestore,
  }
}

function BackupConfigForm({
  formKey,
  initial,
  platform,
  onSaved,
}: {
  formKey: string
  initial: MySQLBackupConfigInput
  platform: string
  onSaved: () => void
}) {
  const toast = useToast()
  const [form, setForm] = useState(initial)

  const saveMutation = useMutation({
    mutationFn: (cfg: MySQLBackupConfigInput) => saveMySQLBackupConfig(cfg),
    onSuccess: () => {
      toast.success('备份配置已保存')
      onSaved()
    },
    onError: (e: Error) => toast.error(e.message),
  })

  return (
    <Form
      key={formKey}
      onSubmit={e => {
        e.preventDefault()
        saveMutation.mutate(form)
      }}
    >
      <Row className="g-3">
        <Col md={6}>
          <Form.Check
            type="switch"
            label="启用自动备份"
            checked={form.enabled}
            onChange={e => setForm(f => ({ ...f, enabled: e.target.checked }))}
          />
        </Col>
        {platform === 'linux' && (
          <Col md={6}>
            <Form.Group>
              <Form.Label>Linux 备份模式</Form.Label>
              <Form.Select
                value={form.mode}
                onChange={e => setForm(f => ({ ...f, mode: e.target.value as MySQLBackupConfigInput['mode'] }))}
              >
                <option value="auto">自动：本机 PXB，远程 logical</option>
                <option value="physical">仅本机 PXB 物理备份</option>
                <option value="logical">logical：mysqldump + binlog</option>
              </Form.Select>
              <Form.Text>远程目标必须使用 logical 模式；切换模式后请重新执行全量备份。</Form.Text>
            </Form.Group>
          </Col>
        )}
        <Col md={6}>
          <Form.Group>
            <Form.Label>备份目录</Form.Label>
            <Form.Control
              value={form.backupDir}
              onChange={e => setForm(f => ({ ...f, backupDir: e.target.value }))}
              placeholder="run/backups/mysql"
            />
            <Form.Text>建议配置到独立数据盘。</Form.Text>
          </Form.Group>
        </Col>
        <Col md={4}>
          <Form.Group>
            <Form.Label>全量周期（天）</Form.Label>
            <Form.Control
              type="number"
              min={1}
              value={form.fullIntervalDays}
              onChange={e => setForm(f => ({ ...f, fullIntervalDays: Number(e.target.value) }))}
            />
          </Form.Group>
        </Col>
        <Col md={4}>
          <Form.Group>
            <Form.Label>全量时刻（小时 0–23）</Form.Label>
            <Form.Control
              type="number"
              min={0}
              max={23}
              value={form.fullAtHour}
              onChange={e => setForm(f => ({ ...f, fullAtHour: Number(e.target.value) }))}
            />
          </Form.Group>
        </Col>
        <Col md={4}>
          <Form.Group>
            <Form.Label>增量间隔（分钟 5–60）</Form.Label>
            <Form.Control
              type="number"
              min={5}
              max={60}
              value={form.incrementalIntervalMinutes}
              onChange={e => setForm(f => ({ ...f, incrementalIntervalMinutes: Number(e.target.value) }))}
            />
          </Form.Group>
        </Col>
        <Col md={4}>
          <Form.Group>
            <Form.Label>保留全量套数</Form.Label>
            <Form.Control
              type="number"
              min={1}
              value={form.retainFullSets}
              onChange={e => setForm(f => ({ ...f, retainFullSets: Number(e.target.value) }))}
            />
          </Form.Group>
        </Col>
        <Col md={4}>
          <Form.Check
            className="mt-4"
            type="checkbox"
            label="压缩备份"
            checked={form.compress}
            onChange={e => setForm(f => ({ ...f, compress: e.target.checked }))}
          />
          <Form.Text>Linux 恢复压缩备份时需要额外磁盘空间用于解压。</Form.Text>
        </Col>
        {platform === 'linux' && (
          <Col md={4}>
            <Form.Group>
              <Form.Label>备份 I/O 限速（MB/s）</Form.Label>
              <Form.Control
                type="number"
                min={0}
                max={10000}
                step={10}
                value={form.linuxThrottleMBps}
                onChange={e => setForm(f => ({ ...f, linuxThrottleMBps: Number(e.target.value) }))}
              />
              <Form.Text>0 为不限速；非零值必须是 10 的倍数。</Form.Text>
            </Form.Group>
          </Col>
        )}
        <Col md={4}>
          <Form.Check
            className="mt-4"
            type="checkbox"
            label="恢复前停止 MySQL 服务"
            checked={form.stopServiceOnRestore}
            disabled={platform === 'linux' && form.mode === 'logical'}
            onChange={e => setForm(f => ({ ...f, stopServiceOnRestore: e.target.checked }))}
          />
          {platform === 'linux' && form.mode === 'logical' && <Form.Text>logical 恢复直接连接目标，不操作本机服务。</Form.Text>}
        </Col>
      </Row>
      <div className="mt-3">
        <Button type="submit" disabled={saveMutation.isPending}>保存配置</Button>
      </div>
    </Form>
  )
}

function RestoreModal({
  set,
  show,
  onClose,
  onDone,
}: {
  set: MySQLBackupSet | null
  show: boolean
  onClose: () => void
  onDone: () => void
}) {
  const toast = useToast()
  if (!set) return null

  return show ? (
    <RestoreModalBody set={set} onClose={onClose} onDone={onDone} toast={toast} />
  ) : null
}

function RestoreModalBody({
  set,
  onClose,
  onDone,
  toast,
}: {
  set: MySQLBackupSet
  onClose: () => void
  onDone: () => void
  toast: ReturnType<typeof useToast>
}) {
  const [password, setPassword] = useState('')
  const [pointInTime, setPointInTime] = useState('')
  const [targetMismatch, setTargetMismatch] = useState<Record<string, unknown> | null>(null)
  const [targetMismatchConfirmed, setTargetMismatchConfirmed] = useState(false)

  const restoreMutation = useMutation({
    mutationFn: () =>
      restoreMySQLBackup(set!.setID, password, pointInTime.trim() || undefined, targetMismatchConfirmed),
    onSuccess: () => {
      toast.success('恢复已完成')
      onDone()
      onClose()
    },
    onError: (e: Error) => {
      if (e instanceof ApiError && e.data?.code === 'backup_target_mismatch') {
        setTargetMismatch(e.data)
        setTargetMismatchConfirmed(false)
        return
      }
      toast.error(e.message)
    },
  })

  if (!set) return null

  return (
    <Modal show onHide={onClose} centered>
      <Form
        onSubmit={e => {
          e.preventDefault()
          restoreMutation.mutate()
        }}
      >
        <Modal.Header closeButton>
          <Modal.Title as="h5">恢复备份集 {set.setID}</Modal.Title>
        </Modal.Header>
        <Modal.Body>
          {set.format === 'logical' ? (
            <Alert variant="info" className="small">
              logical 备份将通过当前目标连接导入，不会清空本机数据目录或操作本机 MySQL 服务。
              {!set.sourceKnown && <div className="mt-1">旧 logical 清单没有来源信息，无法自动校验目标，请确认当前连接。</div>}
            </Alert>
          ) : (
            <Alert variant="danger" className="small">
              将覆盖当前 MySQL 数据，请确认已停止依赖该库的应用。
            </Alert>
          )}
          {targetMismatch && (
            <Alert variant="warning" className="small">
              <div>备份来源与当前目标不一致：</div>
              <div>来源：{String((targetMismatch.source as Record<string, unknown>)?.host)}:{String((targetMismatch.source as Record<string, unknown>)?.port)}</div>
              <div>当前：{String((targetMismatch.current as Record<string, unknown>)?.host)}:{String((targetMismatch.current as Record<string, unknown>)?.port)}</div>
              <Form.Check
                className="mt-2"
                type="checkbox"
                label="我确认仍要恢复到当前目标"
                checked={targetMismatchConfirmed}
                onChange={e => setTargetMismatchConfirmed(e.target.checked)}
              />
            </Alert>
          )}
          <Form.Group className="mb-3">
            <Form.Label>管理员密码</Form.Label>
            <Form.Control
              type="password"
              value={password}
              onChange={e => setPassword(e.target.value)}
              autoComplete="current-password"
              required
            />
          </Form.Group>
          <PitrTimePicker onChange={setPointInTime} />
        </Modal.Body>
        <Modal.Footer>
          <Button variant="outline-secondary" onClick={onClose}>取消</Button>
          <Button type="submit" variant="danger" disabled={restoreMutation.isPending || (targetMismatch !== null && !targetMismatchConfirmed)}>
            {restoreMutation.isPending ? '恢复中…' : '确认恢复'}
          </Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}

export function MySQLBackupPanel() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [restoreSet, setRestoreSet] = useState<MySQLBackupSet | null>(null)
  const [setPageIndex, setSetPageIndex] = useState(1)
  const [setPageSize, setSetPageSize] = useState(BACKUP_PAGE_SIZE)
  const [runPageIndex, setRunPageIndex] = useState(1)
  const [runPageSize, setRunPageSize] = useState(BACKUP_PAGE_SIZE)

  const statusQuery = useQuery({
    queryKey: ['mysql-backup-status'],
    queryFn: getMySQLBackupStatus,
    refetchInterval: q => (q.state.data?.busy ? 3000 : 15000),
  })

  const listQuery = useQuery({
    queryKey: ['mysql-backup-list', setPageIndex, setPageSize, runPageIndex, runPageSize],
    queryFn: () => listMySQLBackups(setPageIndex, setPageSize, runPageIndex, runPageSize),
    refetchInterval: statusQuery.data?.busy ? 3000 : 30000,
  })

  const listData = listQuery.data
  useEffect(() => {
    if (!listData) return
    const lastPage = Math.max(1, Math.ceil(listData.setTotal / setPageSize))
    // A deletion can make the current server-backed page invalid.
    // eslint-disable-next-line react-hooks/set-state-in-effect
    if (setPageIndex > lastPage) setSetPageIndex(lastPage)
  }, [listData, setPageIndex, setPageSize])
  useEffect(() => {
    if (!listData) return
    const lastPage = Math.max(1, Math.ceil(listData.runTotal / runPageSize))
    // A refresh can make the current server-backed page invalid.
    // eslint-disable-next-line react-hooks/set-state-in-effect
    if (runPageIndex > lastPage) setRunPageIndex(lastPage)
  }, [listData, runPageIndex, runPageSize])

  const runMutation = useMutation({
    mutationFn: runMySQLBackup,
    onSuccess: async () => {
      toast.success('备份任务已提交')
      await queryClient.invalidateQueries({ queryKey: ['mysql-backup-status'] })
      await queryClient.invalidateQueries({ queryKey: ['mysql-backup-list'] })
    },
    onError: (e: Error) => toast.error(e.message),
  })

  const deleteMutation = useMutation({
    mutationFn: deleteMySQLBackupSet,
    onSuccess: async () => {
      toast.success('删除任务已提交')
      await queryClient.invalidateQueries({ queryKey: ['mysql-backup-list'] })
      await queryClient.invalidateQueries({ queryKey: ['mysql-backup-status'] })
    },
    onError: (e: Error) => toast.error(e.message),
  })

  if (statusQuery.isLoading || !statusQuery.data) {
    return null
  }

  const status = statusQuery.data
  const dirSizeText = status.dirSizeReady
    ? formatBytes(status.dirSizeBytes)
    : status.dirSizeRefreshing ? '扫描中…' : '待扫描'
  const runs = listData?.runs ?? {}
  const runRows = sortBackupRuns(Object.values(runs).flat())
  const sets = listData?.sets ?? []

  return (
    <Card>
      <Card.Header className="d-flex justify-content-between align-items-center">
        <span>备份与恢复</span>
        <span className="small text-secondary">{status.platform}</span>
      </Card.Header>
      <Card.Body>
        {status.busy && (
          <Alert variant="info" className="small">
            {backupJobLabel(status.currentJob)}{status.jobMessage ? ` · ${status.jobMessage}` : ''}
          </Alert>
        )}
        {status.lastError && (
          <Alert variant="warning" className="small">上次错误：{status.lastError}</Alert>
        )}
        <Stack gap={2} className="small mb-3">
          <div>
            目录占用：{dirSizeText} · 上次全量：{status.lastFullAt || '-'} · 上次增量：{status.lastIncrementalAt || '-'}
          </div>
          <Alert variant="info" className="mb-0 py-2">
            备份模式：{status.mode} · 当前生效：{status.effectiveMode || '不可判定'}
          </Alert>
          {status.effectiveMode === 'logical' && (
            <Alert variant={status.binlogHealthy ? 'success' : 'danger'} className="mb-0 py-2">
              {status.binlogHealthy
                ? `binlog 归档可用 · ${status.binlogAutoPurge ? `服务端保留 ${Math.floor(status.binlogRetentionSeconds / 86400)} 天` : '服务端已关闭自动清理'}`
                : status.binlogHealthMessage || '无法确认 MySQL binlog 保留策略'}
            </Alert>
          )}
        </Stack>

        <BackupWorkerStatus engine="mysql" available={status.workerAvailable} task={status.currentTask} />
        <BackupConfigForm
          formKey={`${status.backupDir}-${status.enabled}-${status.mode}-${status.effectiveMode}-${status.incrementalIntervalMinutes}`}
          initial={configFromStatus(status)}
          platform={status.platform}
          onSaved={() => void queryClient.invalidateQueries({ queryKey: ['mysql-backup-status'] })}
        />

        <hr />

        <div className="d-flex gap-2 mb-3">
          <Button
            size="sm"
            disabled={!status.workerAvailable || status.busy || runMutation.isPending}
            onClick={() => runMutation.mutate('full')}
          >
            立即全量
          </Button>
          <Button
            size="sm"
            variant="outline-primary"
            disabled={!status.workerAvailable || status.busy || runMutation.isPending}
            onClick={() => runMutation.mutate('incremental')}
          >
            立即增量
          </Button>
        </div>

        <Table size="sm" responsive bordered className="small mb-0">
          <thead>
            <tr>
              <th>备份集</th>
              <th>状态</th>
              <th>开始</th>
              <th>全量完成</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            {sets.length === 0 && (
              <tr><td colSpan={5} className="text-center text-secondary">暂无备份</td></tr>
            )}
            {sets.map(set => (
              <tr key={set.setID}>
                <td><code className="small">{set.setID}</code></td>
                <td><StatusBadge status={set.status} /></td>
                <td>{set.startedAt}</td>
                <td>{set.fullCompletedAt || '-'}</td>
                <td className="d-flex gap-1">
                  <Button size="sm" variant="outline-warning" onClick={() => setRestoreSet(set)} disabled={!status.workerAvailable || status.busy}>
                    恢复
                  </Button>
                  <ConfirmButton
                    title="确认删除该备份集及磁盘文件？"
                    onConfirm={() => deleteMutation.mutate(set.setID)}
                  >
                    <Button size="sm" variant="outline-danger" disabled={!status.workerAvailable || status.busy || deleteMutation.isPending}>删除</Button>
                  </ConfirmButton>
                </td>
              </tr>
            ))}
          </tbody>
          </Table>
          <BackupPagination
            current={setPageIndex}
            pageSize={setPageSize}
            total={listData?.setTotal ?? 0}
            onChange={setSetPageIndex}
            onPageSizeChange={pageSize => { setSetPageSize(pageSize); setSetPageIndex(1) }}
          />

        <div className="mt-3">
            <div className="text-secondary small mb-2">备份任务明细</div>
            <Table size="sm" responsive bordered className="small">
              <thead>
                <tr>
                  <th>集</th>
                  <th>类型</th>
                  <th>状态</th>
                  <th>大小</th>
                  <th>完成</th>
                </tr>
              </thead>
              <tbody>
                {runRows.length === 0 && (
                  <tr><td colSpan={5} className="text-center text-secondary">暂无任务</td></tr>
                )}
                {runRows.map(run => (
                  <tr key={run.runID}>
                    <td><code>{run.setID}</code></td>
                    <td>{run.type}</td>
                    <td><StatusBadge status={run.status} /></td>
                    <td>{formatBytes(run.sizeBytes)}</td>
                    <td>{run.finishedAt || run.startedAt}</td>
                  </tr>
                ))}
              </tbody>
            </Table>
            <BackupPagination
              current={runPageIndex}
              pageSize={runPageSize}
              total={listData?.runTotal ?? 0}
              onChange={setRunPageIndex}
              onPageSizeChange={pageSize => { setRunPageSize(pageSize); setRunPageIndex(1) }}
            />
          </div>
      </Card.Body>

      <RestoreModal
        set={restoreSet}
        show={restoreSet !== null}
        onClose={() => setRestoreSet(null)}
        onDone={() => void queryClient.invalidateQueries({ queryKey: ['mysql-backup-list'] })}
      />
    </Card>
  )
}
