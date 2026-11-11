import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Alert, Badge, Button, Card, Form, Modal, ProgressBar, Stack, Table } from 'react-bootstrap'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { useToast } from '../shared/use-toast.ts'
import {
  binaryServiceLogs, controlBinaryService, detailBinaryService, listBinaryServices,
  servicePending, uploadBinaryVersion, type BinaryService, type Operation, type ServiceAction,
} from './api.ts'
import { BinaryServiceForm } from './service-form.tsx'

const key = ['native-services'] as const

const states: Record<BinaryService['status']['state'], { label: string, color: string }> = {
  uninstalled: { label: '未安装', color: 'secondary' },
  stopped: { label: '已停止', color: 'secondary' },
  starting: { label: '启动中', color: 'info' },
  running: { label: '进程运行中', color: 'success' },
  stopping: { label: '停止中', color: 'info' },
  failed: { label: '进程退出', color: 'danger' },
  unknown: { label: '状态未知', color: 'warning' },
}

function OperationResult({ op }: { op: Operation | null }) {
  if (!op) return null
  const color = op.phase === 'succeeded' ? 'success' : op.busy ? 'info' : 'danger'
  const health = op.phase === 'succeeded' && op.health
    ? (op.health === 'http' ? ' · HTTP 健康检查通过' : ' · 进程通过 5 秒启动检查')
    : ''
  return <div className={`text-${color}`} role="status">{op.message}{health}</div>
}

function DeploymentModal({ id, onClose, onAction }: {
  id: string
  onClose: () => void
  onAction: (id: string, action: ServiceAction, version?: string) => void
}) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [selected, setSelected] = useState('')
  const [file, setFile] = useState<File | null>(null)
  const [fileInput, setFileInput] = useState(0)
  const [percent, setPercent] = useState(0)
  const detail = useQuery({
    queryKey: [...key, id],
    queryFn: () => detailBinaryService(id),
    refetchInterval: query => query.state.data?.service.last?.busy ? 1000 : 5000,
  })
  const uploader = useMutation({
    mutationFn: (file: File) => uploadBinaryVersion(id, file, setPercent),
    onSuccess: async (version) => {
      setSelected(version.id)
      setFile(null)
      setFileInput(previous => previous + 1)
      await queryClient.invalidateQueries({ queryKey: key })
      toast.success('版本已上传')
    },
    onError: error => toast.error(error.message),
  })
  const versions = detail.data?.versions ?? []
  const service = detail.data?.service
  const version = versions.find(item => item.id === selected) ?? versions[0]
  const pending = servicePending(service?.last ?? null) || uploader.isPending

  return (
    <Modal show onHide={onClose} size="lg" backdrop={uploader.isPending ? 'static' : true}>
      <Modal.Header closeButton={!uploader.isPending}><Modal.Title>部署与版本{service ? ` · ${service.name}` : ''}</Modal.Title></Modal.Header>
      <Modal.Body>
        {detail.isLoading && <CenteredSpin variant="modal" />}
        {detail.error && <Alert variant="danger">{detail.error.message}</Alert>}
        {service && (
          <Stack gap={3}>
            <div>工作目录 <code className="text-break">{service.dataDir}</code></div>
            <OperationResult op={service.last} />
            <Form.Group controlId="native-binary-file">
              <Form.Label>上传二进制文件（最多 256 MiB）</Form.Label>
              <Stack direction="horizontal" gap={2}>
                <Form.Control key={fileInput} type="file" disabled={pending} onChange={event => setFile((event.target as HTMLInputElement).files?.[0] ?? null)} />
                <Button
                  variant="outline-primary" disabled={!file || pending}
                  onClick={() => {
                    if (!file) return
                    if (file.size > 256 * 1024 * 1024) { toast.error('二进制文件不能超过 256 MiB'); return }
                    setPercent(0)
                    uploader.mutate(file)
                  }}
                >上传</Button>
              </Stack>
            </Form.Group>
            {uploader.isPending && <ProgressBar now={percent} label={`${percent}%`} />}
            {versions.length > 0 && (
              <>
                <Form.Group controlId="native-service-version">
                  <Form.Label>部署版本</Form.Label>
                  <Form.Select value={version?.id} onChange={event => setSelected(event.target.value)} disabled={pending}>
                    {versions.map(item => <option key={item.id} value={item.id}>{item.name} · {new Date(item.created).toLocaleString()}</option>)}
                  </Form.Select>
                </Form.Group>
                <Stack direction="horizontal" gap={2} className="flex-wrap">
                  <Button disabled={pending || !version} onClick={() => version && onAction(id, 'deploy', version.id)}>部署并启动</Button>
                  <ConfirmButton title="使用当前已生效配置启动所选版本？数据目录保留。" onConfirm={() => version && onAction(id, 'rollback', version.id)}>
                    <Button variant="outline-secondary" disabled={pending || !service.active || !version || service.active.id === version.id}>回退到所选版本</Button>
                  </ConfirmButton>
                </Stack>
                <Table responsive size="sm">
                  <thead><tr><th>文件</th><th>上传时间</th><th>大小</th><th>SHA-256</th></tr></thead>
                  <tbody>
                    {versions.map(item => (
                      <tr key={item.id}>
                        <td className="text-break">{item.name} {service.active?.id === item.id && <Badge bg="primary">当前</Badge>} {service.previous === item.id && <Badge bg="secondary">上一成功版本</Badge>}</td>
                        <td className="text-nowrap">{new Date(item.created).toLocaleString()}</td>
                        <td className="text-nowrap">{(item.size / 1024 / 1024).toFixed(2)} MiB</td>
                        <td><code title={item.sha256}>{item.sha256.slice(0, 12)}</code></td>
                      </tr>
                    ))}
                  </tbody>
                </Table>
              </>
            )}
          </Stack>
        )}
      </Modal.Body>
    </Modal>
  )
}

function LogsModal({ service, onClose }: { service: BinaryService, onClose: () => void }) {
  const logs = useQuery({ queryKey: [...key, service.id, 'logs'], queryFn: () => binaryServiceLogs(service.id), refetchInterval: 5000 })
  return (
    <Modal show onHide={onClose} size="xl">
      <Modal.Header closeButton><Modal.Title>运行日志 · {service.name}</Modal.Title></Modal.Header>
      <Modal.Body>
        {logs.isLoading ? <CenteredSpin variant="modal" /> : logs.error
          ? <Alert variant="danger">{logs.error.message}</Alert>
          : <pre className="mb-0 p-3 bg-body-tertiary" style={{ maxHeight: '60vh' }}>{logs.data?.trimEnd() || '暂无日志'}</pre>}
      </Modal.Body>
      <Modal.Footer><Button variant="outline-primary" onClick={() => void logs.refetch()}>刷新</Button></Modal.Footer>
    </Modal>
  )
}

export function NativeServicePage() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [editor, setEditor] = useState<BinaryService | 'new' | null>(null)
  const [deploy, setDeploy] = useState<string | null>(null)
  const [logs, setLogs] = useState<BinaryService | null>(null)
  const services = useQuery({
    queryKey: key,
    queryFn: listBinaryServices,
    refetchInterval: query => query.state.data?.some(service => service.last?.busy) ? 1000 : 5000,
  })
  const action = useMutation({
    mutationFn: ({ id, action, version }: { id: string, action: ServiceAction, version?: string }) => controlBinaryService(id, action, version),
    onSuccess: async () => { await queryClient.invalidateQueries({ queryKey: key }) },
    onError: error => toast.error(error.message),
  })
  const run = (id: string, name: ServiceAction, version?: string) => action.mutate({ id, action: name, version })

  return (
    <Stack gap={3}>
      <div><Button onClick={() => setEditor('new')}>新建服务</Button></div>
      {services.error && <Alert variant="danger">{services.error.message}</Alert>}
      {services.isLoading && <CenteredSpin />}
      {services.data?.length === 0 && <p className="text-body-secondary">暂无服务</p>}
      {services.data?.map(service => {
        const state = states[service.status.state]
        const submitting = action.isPending && action.variables.id === service.id
        const pending = servicePending(service.last) || submitting
        const canControl = service.status.installed && !pending && !service.statusError
        return (
          <Card key={service.id}>
            <Card.Body>
              <Stack gap={2}>
                <div className="d-flex flex-wrap align-items-center gap-2">
                  <Card.Title className="mb-0">{service.name}</Card.Title>
                  <Badge bg={state.color}>{state.label}</Badge>
                  {service.status.enabled && <Badge bg="secondary">开机启动</Badge>}
                </div>
                <div>当前版本 {service.active?.name ?? '无'}</div>
                <div>工作目录 <code className="text-break">{service.dataDir}</code></div>
                {service.statusError && <div className="text-danger">{service.statusError}</div>}
                {service.deployment && service.last?.id !== service.deployment.id && <OperationResult op={service.deployment} />}
                <OperationResult op={service.last} />
                <Stack direction="horizontal" gap={2} className="flex-wrap">
                  <Button size="sm" variant="primary" onClick={() => setDeploy(service.id)}>部署与版本</Button>
                  <Button size="sm" variant="outline-secondary" disabled={pending} onClick={() => setEditor(service)}>编辑配置</Button>
                  <Button size="sm" variant="outline-secondary" disabled={!canControl || service.status.state === 'running'} onClick={() => run(service.id, 'start')}>启动</Button>
                  <Button size="sm" variant="outline-secondary" disabled={!canControl || service.status.state !== 'running'} onClick={() => run(service.id, 'stop')}>停止</Button>
                  <Button size="sm" variant="outline-secondary" disabled={!canControl} onClick={() => run(service.id, 'restart')}>重启</Button>
                  <Button size="sm" variant="outline-secondary" onClick={() => setLogs(service)}>日志</Button>
                  <ConfirmButton title="卸载系统服务？配置、版本和数据将保留。" onConfirm={() => run(service.id, 'uninstall')}>
                    <Button size="sm" variant="outline-danger" disabled={!canControl}>卸载</Button>
                  </ConfirmButton>
                  {servicePending(service.last) && !service.last?.busy && <Button size="sm" variant="outline-warning" disabled={submitting} onClick={() => run(service.id, 'recover')}>恢复中断操作</Button>}
                </Stack>
              </Stack>
            </Card.Body>
          </Card>
        )
      })}
      {editor && <BinaryServiceForm service={editor === 'new' ? undefined : editor} onClose={() => setEditor(null)} onSaved={id => {
        if (editor === 'new') setDeploy(id)
        setEditor(null)
        toast.success('配置已保存')
      }} />}
      {deploy && <DeploymentModal id={deploy} onClose={() => setDeploy(null)} onAction={run} />}
      {logs && <LogsModal service={logs} onClose={() => setLogs(null)} />}
    </Stack>
  )
}
