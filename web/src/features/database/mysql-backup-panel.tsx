import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Badge, Button, Card, Col, Form, Modal, Row, Stack, Table } from 'react-bootstrap'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { useToast } from '../shared/use-toast.ts'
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
    backupDir: status.backupDir,
    fullIntervalDays: status.fullIntervalDays,
    fullAtHour: status.fullAtHour,
    incrementalIntervalMinutes: status.incrementalIntervalMinutes,
    retainFullSets: status.retainFullSets,
    compress: status.compress,
    linuxThrottleMBps: status.linuxThrottleMBps,
    stopServiceOnRestore: status.stopServiceOnRestore,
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
            onChange={e => setForm(f => ({ ...f, stopServiceOnRestore: e.target.checked }))}
          />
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

  const restoreMutation = useMutation({
    mutationFn: () =>
      restoreMySQLBackup(set!.setID, password, pointInTime.trim() || undefined),
    onSuccess: () => {
      toast.success('恢复已完成')
      onDone()
      onClose()
    },
    onError: (e: Error) => toast.error(e.message),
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
          <Alert variant="danger" className="small">
            将覆盖当前 MySQL 数据，请确认已停止依赖该库的应用。
          </Alert>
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
          <Form.Group>
            <Form.Label>PITR 时间点（可选，RFC3339）</Form.Label>
            <Form.Control
              value={pointInTime}
              onChange={e => setPointInTime(e.target.value)}
              placeholder="2026-08-18T02:00:00+08:00"
            />
          </Form.Group>
        </Modal.Body>
        <Modal.Footer>
          <Button variant="outline-secondary" onClick={onClose}>取消</Button>
          <Button type="submit" variant="danger" disabled={restoreMutation.isPending}>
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

  const statusQuery = useQuery({
    queryKey: ['mysql-backup-status'],
    queryFn: getMySQLBackupStatus,
    refetchInterval: q => (q.state.data?.busy ? 3000 : 15000),
  })

  const listQuery = useQuery({
    queryKey: ['mysql-backup-list'],
    queryFn: listMySQLBackups,
    refetchInterval: statusQuery.data?.busy ? 3000 : 30000,
  })

  const runMutation = useMutation({
    mutationFn: runMySQLBackup,
    onSuccess: async () => {
      toast.success('备份任务已完成')
      await queryClient.invalidateQueries({ queryKey: ['mysql-backup-status'] })
      await queryClient.invalidateQueries({ queryKey: ['mysql-backup-list'] })
    },
    onError: (e: Error) => toast.error(e.message),
  })

  const deleteMutation = useMutation({
    mutationFn: deleteMySQLBackupSet,
    onSuccess: async () => {
      toast.success('备份集已删除')
      await queryClient.invalidateQueries({ queryKey: ['mysql-backup-list'] })
      await queryClient.invalidateQueries({ queryKey: ['mysql-backup-status'] })
    },
    onError: (e: Error) => toast.error(e.message),
  })

  if (statusQuery.isLoading || !statusQuery.data) {
    return null
  }

  const status = statusQuery.data
  const runs = listQuery.data?.runs ?? {}
  const sets = listQuery.data?.sets ?? []

  return (
    <Card>
      <Card.Header className="d-flex justify-content-between align-items-center">
        <span>备份与恢复</span>
        <span className="small text-secondary">{status.platform}</span>
      </Card.Header>
      <Card.Body>
        {status.busy && (
          <Alert variant="info" className="small">
            正在执行 {status.currentJob}… {status.jobMessage}
          </Alert>
        )}
        {status.lastError && (
          <Alert variant="warning" className="small">上次错误：{status.lastError}</Alert>
        )}
        <Stack gap={2} className="small mb-3">
          <div>
            目录占用：{formatBytes(status.dirSizeBytes)} · 上次全量：{status.lastFullAt || '-'} · 上次增量：{status.lastIncrementalAt || '-'}
          </div>
		  {status.platform === 'windows' && (
			<Alert variant={status.binlogHealthy ? 'success' : 'danger'} className="mb-0 py-2">
			  {status.binlogHealthy
			    ? `远程 binlog 归档可用 · ${status.binlogAutoPurge ? `服务端保留 ${Math.floor(status.binlogRetentionSeconds / 86400)} 天` : '服务端已关闭自动清理'}`
			    : status.binlogHealthMessage || '无法确认 MySQL binlog 保留策略'}
			</Alert>
		  )}
        </Stack>

        <BackupConfigForm
          formKey={`${status.backupDir}-${status.enabled}-${status.incrementalIntervalMinutes}`}
          initial={configFromStatus(status)}
          platform={status.platform}
          onSaved={() => void queryClient.invalidateQueries({ queryKey: ['mysql-backup-status'] })}
        />

        <hr />

        <div className="d-flex gap-2 mb-3">
          <Button
            size="sm"
            disabled={status.busy || runMutation.isPending}
            onClick={() => runMutation.mutate('full')}
          >
            立即全量
          </Button>
          <Button
            size="sm"
            variant="outline-primary"
            disabled={status.busy || runMutation.isPending}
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
                  <Button size="sm" variant="outline-warning" onClick={() => setRestoreSet(set)} disabled={status.busy}>
                    恢复
                  </Button>
                  <ConfirmButton
                    title="确认删除该备份集及磁盘文件？"
                    onConfirm={() => deleteMutation.mutate(set.setID)}
                  >
                    <Button size="sm" variant="outline-danger" disabled={deleteMutation.isPending}>删除</Button>
                  </ConfirmButton>
                </td>
              </tr>
            ))}
          </tbody>
        </Table>

        {sets.length > 0 && (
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
                {sets.flatMap(set =>
                  (runs[set.setID] ?? []).map(run => (
                    <tr key={run.runID}>
                      <td><code>{set.setID}</code></td>
                      <td>{run.type}</td>
                      <td><StatusBadge status={run.status} /></td>
                      <td>{formatBytes(run.sizeBytes)}</td>
                      <td>{run.finishedAt || run.startedAt}</td>
                    </tr>
                  )),
                )}
              </tbody>
            </Table>
          </div>
        )}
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
