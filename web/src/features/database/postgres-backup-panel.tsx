import { BackupWorkerStatus } from './backup-worker-status.tsx'
import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Button, Card, Col, Form, Modal, Row, Stack, Table } from 'react-bootstrap'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { useToast } from '../shared/use-toast.ts'
import { ApiError } from '../../api/error.ts'
import { BackupPagination } from './backup-pagination.tsx'
import { BACKUP_PAGE_SIZE, sortBackupRuns } from './backup-pagination-utils.ts'
import { backupJobLabel } from './backup-job-label.ts'
import { PitrTimePicker } from './pitr-time-picker.tsx'
import {
  deletePostgresBackupSet,
  getPostgresBackupStatus,
  listPostgresBackups,
  restorePostgresBackup,
  downloadPostgresBackupBundle,
  downloadPostgresBackupInstructions,
  runPostgresBackup,
  savePostgresBackupConfig,
} from './postgres-backup-api.ts'
import type { PostgresBackupConfigInput, PostgresBackupSet, PostgresBackupStatus } from './postgres-backup-api.ts'

function bytes(value: number) {
  if (!value) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let size = value
  let unit = 0
  while (size >= 1024 && unit < units.length - 1) { size /= 1024; unit++ }
  return `${size.toFixed(unit === 0 ? 0 : 1)} ${units[unit]}`
}

function ConfigForm({ status, onSaved }: { status: PostgresBackupStatus; onSaved: () => void }) {
  const toast = useToast()
  const windows = status.platform.toLowerCase() === 'windows'
  const [form, setForm] = useState<PostgresBackupConfigInput>({
    enabled: status.enabled,
    mode: status.mode,
    backupDir: status.backupDir,
    fullIntervalDays: status.fullIntervalDays,
    fullAtHour: status.fullAtHour,
    incrementalIntervalMinutes: status.incrementalIntervalMinutes,
    retainFullSets: status.retainFullSets,
    stopServiceOnRestore: status.stopServiceOnRestore,
  })
  const mutation = useMutation({
    mutationFn: () => savePostgresBackupConfig({ ...form, stopServiceOnRestore: windows ? true : form.stopServiceOnRestore }),
    onSuccess: () => { toast.success('PostgreSQL 备份配置已保存'); onSaved() },
    onError: (error: Error) => toast.error(error.message),
  })
  const update = <K extends keyof PostgresBackupConfigInput>(key: K, value: PostgresBackupConfigInput[K]) =>
    setForm(current => ({ ...current, [key]: value }))

  return (
    <Form onSubmit={event => { event.preventDefault(); mutation.mutate() }}>
      <Row className="g-2 small">
        <Col md={3}><Form.Label>模式</Form.Label><Form.Select value={form.mode} onChange={e => update('mode', e.target.value as 'auto' | 'physical')}><option value="auto">auto（物理流式）</option><option value="physical">physical（物理流式）</option></Form.Select></Col>
        <Col md={3}><Form.Label>备份目录</Form.Label><Form.Control value={form.backupDir} onChange={e => update('backupDir', e.target.value)} /></Col>
        <Col md={2}><Form.Label>全量周期（天）</Form.Label><Form.Control type="number" min={1} value={form.fullIntervalDays} onChange={e => update('fullIntervalDays', Number(e.target.value))} /></Col>
        <Col md={2}><Form.Label>全量时刻</Form.Label><Form.Control type="number" min={0} max={23} value={form.fullAtHour} onChange={e => update('fullAtHour', Number(e.target.value))} /></Col>
        <Col md={2}><Form.Label>增量间隔（分）</Form.Label><Form.Control type="number" min={5} max={60} value={form.incrementalIntervalMinutes} onChange={e => update('incrementalIntervalMinutes', Number(e.target.value))} /></Col>
        <Col md={3}><Form.Label>保留全量集</Form.Label><Form.Control type="number" min={1} value={form.retainFullSets} onChange={e => update('retainFullSets', Number(e.target.value))} /></Col>
        <Col md={5}><Form.Check className="mt-4" type="checkbox" label="启用自动备份" checked={form.enabled} onChange={e => update('enabled', e.target.checked)} /></Col>
        <Col md={4}><Form.Check className="mt-4" type="checkbox" label={windows ? '恢复前停止受控 Windows 服务（必需）' : status.manualRestoreOnly ? '远程目标不自动停服' : '恢复前停止 PostgreSQL 服务'} disabled={windows || status.manualRestoreOnly} checked={windows ? true : form.stopServiceOnRestore} onChange={e => update('stopServiceOnRestore', e.target.checked)} /></Col>
      </Row>
      <Button className="mt-3" size="sm" type="submit" disabled={mutation.isPending}>{mutation.isPending ? '保存中…' : '保存配置'}</Button>
    </Form>
  )
}

function RestoreModal({ set, onClose, onDone }: { set: PostgresBackupSet | null; onClose: () => void; onDone: () => void }) {
  const toast = useToast()
  const [password, setPassword] = useState('')
  const [pointInTime, setPointInTime] = useState('')
  const [targetMismatchConfirmed, setTargetMismatchConfirmed] = useState(false)
  const [mismatch, setMismatch] = useState<Record<string, unknown> | null>(null)
  const [manual, setManual] = useState<Record<string, unknown> | null>(null)
  const mutation = useMutation({
    mutationFn: () => restorePostgresBackup(set!.setID, password, pointInTime.trim(), targetMismatchConfirmed),
    onSuccess: () => { toast.success('PostgreSQL 恢复已完成'); onDone(); onClose() },
    onError: (error: Error) => {
      if (error instanceof ApiError && error.data?.code === 'backup_target_mismatch') {
        setMismatch(error.data)
        setTargetMismatchConfirmed(true)
        return
      }
      if (error instanceof ApiError && error.data?.code === 'postgres_manual_restore_required') {
        setManual(error.data)
        return
      }
      toast.error(error.message)
    },
  })
  if (!set) return null
  return <Modal show centered onHide={onClose}>
    <Form onSubmit={event => { event.preventDefault(); mutation.mutate() }}>
      <Modal.Header closeButton><Modal.Title as="h5">恢复 PostgreSQL 备份集</Modal.Title></Modal.Header>
      <Modal.Body>
        {manual ? <Alert variant="info" className="small">此备份集需要手工恢复，不会操作当前 PostgreSQL 服务或清空 PGDATA。原因：{String(manual.manualRestoreReason ?? '当前目标不满足自动恢复条件')}。请下载恢复包并在目标机执行说明脚本。</Alert> : <Alert variant="danger" className="small">恢复会覆盖整个 PostgreSQL cluster。增量备份会先合并为 synthetic full，失败时自动回滚旧数据目录。</Alert>}
        {mismatch && <Alert variant="warning" className="small">备份来源与当前目标不一致：{String((mismatch.source as Record<string, unknown>)?.host ?? '')}:{String((mismatch.source as Record<string, unknown>)?.port ?? '')} → {String((mismatch.current as Record<string, unknown>)?.host ?? '')}:{String((mismatch.current as Record<string, unknown>)?.port ?? '')}。再次提交即确认继续。</Alert>}
        {manual && <Stack direction="horizontal" gap={2} className="mb-3"><Button size="sm" onClick={() => void downloadPostgresBackupBundle(set.setID)}>下载恢复包</Button><Button size="sm" variant="outline-secondary" onClick={() => void downloadPostgresBackupInstructions(set.setID, 'restore-instructions.sh')}>下载 Shell 命令</Button><Button size="sm" variant="outline-secondary" onClick={() => void downloadPostgresBackupInstructions(set.setID, 'restore-instructions.ps1')}>下载 PowerShell 命令</Button></Stack>}
        <Form.Group className="mb-3"><Form.Label>JarMaster 管理员密码</Form.Label><Form.Control type="password" required value={password} onChange={e => setPassword(e.target.value)} /></Form.Group>
        <PitrTimePicker onChange={setPointInTime} />
      </Modal.Body>
      <Modal.Footer><Button variant="outline-secondary" onClick={onClose}>关闭</Button>{!manual && <Button variant="danger" type="submit" disabled={mutation.isPending}>{mutation.isPending ? '恢复中…' : targetMismatchConfirmed ? '确认目标并恢复' : '确认恢复'}</Button>}</Modal.Footer>
    </Form>
  </Modal>
}

export function PostgresBackupPanel() {
  const toast = useToast()
  const client = useQueryClient()
  const [restoreSet, setRestoreSet] = useState<PostgresBackupSet | null>(null)
  const [setPageIndex, setSetPageIndex] = useState(1)
  const [setPageSize, setSetPageSize] = useState(BACKUP_PAGE_SIZE)
  const [runPageIndex, setRunPageIndex] = useState(1)
  const [runPageSize, setRunPageSize] = useState(BACKUP_PAGE_SIZE)
  const statusQuery = useQuery({ queryKey: ['postgres-backup-status'], queryFn: getPostgresBackupStatus, refetchInterval: q => q.state.data?.busy ? 3000 : 15000 })
  const listQuery = useQuery({
    queryKey: ['postgres-backup-list', setPageIndex, setPageSize, runPageIndex, runPageSize],
    queryFn: () => listPostgresBackups(setPageIndex, setPageSize, runPageIndex, runPageSize),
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
    mutationFn: runPostgresBackup,
    onSuccess: async () => { toast.success('备份任务已提交'); await client.invalidateQueries({ queryKey: ['postgres-backup-status'] }); await client.invalidateQueries({ queryKey: ['postgres-backup-list'] }) },
    onError: (error: Error) => toast.error(error.message),
  })
  const deleteMutation = useMutation({
    mutationFn: deletePostgresBackupSet,
    onSuccess: async () => { toast.success('删除任务已提交'); await client.invalidateQueries({ queryKey: ['postgres-backup-list'] }); await client.invalidateQueries({ queryKey: ['postgres-backup-status'] }) },
    onError: (error: Error) => toast.error(error.message),
  })
  if (!statusQuery.data) return null
  const status = statusQuery.data
  const dirSizeText = status.dirSizeReady
    ? bytes(status.dirSizeBytes)
    : status.dirSizeRefreshing ? '扫描中…' : '待扫描'
  const runs = listData?.runs ?? {}
  const runRows = sortBackupRuns(Object.values(runs).flat())
  const sets = listData?.sets ?? []
  return <>
    <Card>
      <Card.Header>PostgreSQL 17 原生备份与恢复</Card.Header>
      <Card.Body>
        {status.busy && <Alert variant="info" className="small">{backupJobLabel(status.currentJob)}{status.jobMessage ? ` · ${status.jobMessage}` : ''}</Alert>}
        {status.lastError && <Alert variant="warning" className="small">上次错误：{status.lastError}</Alert>}
        <Stack gap={1} className="small mb-3">
          <div>模式：{status.mode} / {status.effectiveMode} · 目标：{status.remote ? '远程 TCP' : '本机'} · 目录占用：{dirSizeText} · 上次全量：{status.lastFullAt || '-'} · 上次增量：{status.lastIncrementalAt || '-'}</div>
          <Alert variant={status.walHealthy ? 'success' : 'danger'} className="mb-0 py-2">{status.walHealthy ? `WAL ${status.remote ? 'receiver' : 'archive'} 可用 · summary ${status.walSummaryCount} 项 · 最近归档 ${status.lastArchivedWAL || '-'}` : status.walHealthMessage || 'WAL 前置条件不满足'}</Alert>
          {status.platform.toLowerCase() === 'windows' && <Alert variant={status.autoRestoreAvailable ? 'success' : 'info'} className="mb-0 py-2">Windows 自动恢复：{status.autoRestoreAvailable ? '已启用，目标服务和数据目录已校验' : status.autoRestoreReason || '当前仅支持手工恢复'}<br />受控服务：<code>{status.serviceName || '-'}</code> · 数据目录：<code>{status.dataPath || '-'}</code></Alert>}
        </Stack>
        <BackupWorkerStatus engine="postgres" available={status.workerAvailable} task={status.currentTask} />
        <ConfigForm key={`${status.backupDir}-${status.enabled}-${status.fullIntervalDays}-${status.mode}`} status={status} onSaved={() => void client.invalidateQueries({ queryKey: ['postgres-backup-status'] })} />
        <hr />
        <div className="d-flex gap-2 mb-3"><Button size="sm" disabled={!status.workerAvailable || status.busy || runMutation.isPending} onClick={() => runMutation.mutate('full')}>立即全量</Button><Button size="sm" variant="outline-primary" disabled={!status.workerAvailable || status.busy || runMutation.isPending} onClick={() => runMutation.mutate('incremental')}>立即增量</Button></div>
        <Table size="sm" responsive bordered className="small mb-0"><thead><tr><th>备份集</th><th>状态</th><th>开始</th><th>全量完成</th><th>操作</th></tr></thead><tbody>
          {sets.length === 0 && <tr><td colSpan={5} className="text-center text-secondary">暂无备份</td></tr>}
          {sets.map(set => <tr key={set.setID}><td><code>{set.setID}</code><div className="text-secondary">{set.sourceHost || '来源未知'}:{set.sourcePort || '-'}</div></td><td>{set.status}{set.manualRestore && <div className="text-info">手工恢复</div>}</td><td>{set.startedAt}</td><td>{set.fullCompletedAt || '-'}</td><td className="d-flex gap-1"><Button size="sm" variant="outline-warning" disabled={!status.workerAvailable || status.busy} onClick={() => setRestoreSet(set)}>恢复</Button><Button size="sm" variant="outline-secondary" onClick={() => void downloadPostgresBackupBundle(set.setID)}>下载</Button><ConfirmButton title="确认删除该 PostgreSQL 备份集及磁盘文件？" onConfirm={() => deleteMutation.mutate(set.setID)}><Button size="sm" variant="outline-danger" disabled={!status.workerAvailable || status.busy || deleteMutation.isPending}>删除</Button></ConfirmButton></td></tr>)}
        </tbody></Table>
        <BackupPagination current={setPageIndex} pageSize={setPageSize} total={listData?.setTotal ?? 0} onChange={setSetPageIndex} onPageSizeChange={pageSize => { setSetPageSize(pageSize); setSetPageIndex(1) }} />
        <div className="mt-3">
          <div className="text-secondary small mb-2">备份任务明细</div>
          <Table size="sm" responsive bordered className="small"><thead><tr><th>集</th><th>类型</th><th>状态</th><th>大小</th><th>完成</th></tr></thead><tbody>
            {runRows.length === 0 && <tr><td colSpan={5} className="text-center text-secondary">暂无任务</td></tr>}
            {runRows.map(run => <tr key={run.runID}><td><code>{run.setID}</code></td><td>{run.type}</td><td>{run.status}</td><td>{bytes(run.sizeBytes)}</td><td>{run.finishedAt || run.startedAt}</td></tr>)}
          </tbody></Table>
          <BackupPagination current={runPageIndex} pageSize={runPageSize} total={listData?.runTotal ?? 0} onChange={setRunPageIndex} onPageSizeChange={pageSize => { setRunPageSize(pageSize); setRunPageIndex(1) }} />
        </div>
      </Card.Body>
    </Card>
    <RestoreModal key={restoreSet?.setID ?? 'none'} set={restoreSet} onClose={() => setRestoreSet(null)} onDone={() => { void client.invalidateQueries({ queryKey: ['postgres-backup-list'] }); void client.invalidateQueries({ queryKey: ['postgres-backup-status'] }) }} />
  </>
}
