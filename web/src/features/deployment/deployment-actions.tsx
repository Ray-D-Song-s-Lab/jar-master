import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Button, Form, InputGroup, Modal, ProgressBar, Stack } from 'react-bootstrap'
import { useEffect, useRef, useState } from 'react'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { SingleSelect } from '../shared/multi-select.tsx'
import { useToast } from '../shared/use-toast.ts'
import { deployAction, getBackups, getDeploymentInfo, getRunningLog, recoverBackup, uploadDeployment, uploadPreDeployment } from './api.ts'

export interface DeploymentProject {
  projectID: string
  projectStatus: string
  lastDepolyDate: string
  depolyType: string
}

function UploadButton({
  accept,
  compact,
  onUpload,
  onUploaded,
}: {
  accept: string
  compact?: boolean
  onUpload: (file: File, onProgress: (percent: number) => void) => Promise<void>
  onUploaded: () => Promise<unknown>
}) {
  const inputRef = useRef<HTMLInputElement>(null)
  const [progress, setProgress] = useState<number>()
  const toast = useToast()
  const mutation = useMutation({
    mutationFn: (file: File) => onUpload(file, setProgress),
    onSuccess: async () => { await onUploaded(); toast.success('上传成功'); setProgress(undefined) },
    onError: error => { toast.error(error.message); setProgress(undefined) },
  })
  return (
    <>
      <input ref={inputRef} className="d-none" type="file" accept={accept} onChange={event => { const file = event.target.files?.[0]; if (file) mutation.mutate(file); event.target.value = '' }} />
      <Button
        size={compact ? 'sm' : undefined}
        variant={compact ? 'outline-primary' : 'primary'}
        disabled={mutation.isPending}
        onClick={() => inputRef.current?.click()}
      >
        上传
      </Button>
      {progress !== undefined && <ProgressBar now={progress} style={{ width: compact ? 72 : 112, height: compact ? 10 : undefined }} />}
    </>
  )
}

function LogModal({ projectID, onClose }: { projectID: string; onClose: () => void }) {
  const [refresh, setRefresh] = useState(true)
  const logRef = useRef<HTMLPreElement>(null)
  const logQuery = useQuery({ queryKey: ['deployment-log', projectID], queryFn: () => getRunningLog(projectID), refetchInterval: refresh ? 1_000 : false })

  useEffect(() => {
    if (logQuery.data !== undefined && logRef.current) {
      logRef.current.scrollTop = logRef.current.scrollHeight
    }
  }, [logQuery.data])

  return (
    <Modal show onHide={onClose} size="xl">
      <Modal.Header closeButton><Modal.Title>运行日志</Modal.Title></Modal.Header>
      <Modal.Body>
        <Stack direction="horizontal" gap={2} className="mb-3 align-items-center">
          <span>自动刷新</span>
          <Form.Check type="switch" checked={refresh} onChange={event => setRefresh(event.target.checked)} />
        </Stack>
        {logQuery.error ? <Alert variant="danger">{logQuery.error.message}</Alert> : <pre ref={logRef} className="log-output small text-white bg-dark p-3 mb-0">{logQuery.data}</pre>}
      </Modal.Body>
    </Modal>
  )
}

function PreUploadModal({ projectID, depolyType, onClose }: { projectID: string; depolyType: string; onClose: () => void }) {
  const infoQuery = useQuery({ queryKey: ['deployment-info', projectID], queryFn: () => getDeploymentInfo(projectID) })
  const toast = useToast()
  const queryClient = useQueryClient()
  const listQueryKey = depolyType === 'war' ? ['wars'] as const : ['projects'] as const
  const mutation = useMutation({
    mutationFn: () => deployAction('replaceStart', projectID),
    onSuccess: async () => { await queryClient.invalidateQueries({ queryKey: listQueryKey }); toast.success('替换并启动成功'); onClose() },
    onError: error => toast.error(error.message),
  })
  return (
    <Modal show onHide={onClose}>
      <Modal.Header closeButton><Modal.Title>先传后更</Modal.Title></Modal.Header>
      <Modal.Body>
        {infoQuery.isLoading ? <CenteredSpin variant="modal" /> : infoQuery.error ? <Alert variant="danger">{infoQuery.error.message}</Alert> : infoQuery.data && (
          <Stack gap={3}>
            <InputGroup><InputGroup.Text>预上传文件</InputGroup.Text><Form.Control readOnly value={infoQuery.data.preFilePath} /></InputGroup>
            <InputGroup><InputGroup.Text>部署状态</InputGroup.Text><Form.Control readOnly value={infoQuery.data.status} /></InputGroup>
            <UploadButton accept=".jar,.war" onUpload={(file, progress) => uploadPreDeployment(projectID, file, progress)} onUploaded={() => infoQuery.refetch()} />
            {infoQuery.data.status === '运行中' && <Button variant="danger" onClick={() => deployAction('stop', projectID).then(async () => { await infoQuery.refetch(); await queryClient.invalidateQueries({ queryKey: listQueryKey }) })}>停止服务</Button>}
            {infoQuery.data.status === '已停止' && infoQuery.data.preFilePath !== '未上传' && <Button variant="primary" disabled={mutation.isPending} onClick={() => mutation.mutate()}>替换启动</Button>}
          </Stack>
        )}
      </Modal.Body>
    </Modal>
  )
}

function BackupModal({ projectID, onClose }: { projectID: string; onClose: () => void }) {
  const backupsQuery = useQuery({ queryKey: ['deployment-backups', projectID], queryFn: () => getBackups(projectID) })
  const [backup, setBackup] = useState<string>()
  const toast = useToast()
  const mutation = useMutation({
    mutationFn: () => recoverBackup(projectID, backup ?? ''),
    onSuccess: () => { toast.success('还原成功'); onClose() },
    onError: error => toast.error(error.message),
  })
  return (
    <Modal show onHide={onClose}>
      <Modal.Header closeButton><Modal.Title>还原备份</Modal.Title></Modal.Header>
      <Modal.Body>
        {backupsQuery.isLoading ? <CenteredSpin variant="modal" /> : backupsQuery.error ? <Alert variant="danger">{backupsQuery.error.message}</Alert> : (
          <Stack gap={3}>
            <p className="text-secondary mb-0">上传新部署包时自动备份旧部署包，只保留最新 {backupsQuery.data?.backupcount} 条记录。</p>
            <SingleSelect allowClear value={backup} placeholder="选择备份" options={backupsQuery.data?.obj.map(value => ({ value, label: value })) ?? []} onChange={setBackup} />
          </Stack>
        )}
      </Modal.Body>
      <Modal.Footer>
        <Button variant="secondary" onClick={onClose}>取消</Button>
        <Button variant="primary" disabled={!backup || mutation.isPending} onClick={() => mutation.mutate()}>还原</Button>
      </Modal.Footer>
    </Modal>
  )
}

export function DeploymentActions({ project, compact = false }: { project: DeploymentProject; compact?: boolean }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [logOpen, setLogOpen] = useState(false)
  const [preUploadOpen, setPreUploadOpen] = useState(false)
  const [backupOpen, setBackupOpen] = useState(false)
  const listQueryKey = project.depolyType === 'war' ? ['wars'] as const : ['projects'] as const
  const actionMutation = useMutation({
    mutationFn: (action: 'install' | 'start' | 'stop' | 'uninstall') => deployAction(action, project.projectID),
    onSuccess: async (_, action) => { await queryClient.invalidateQueries({ queryKey: listQueryKey }); toast.success({ install: '安装成功', start: '启动成功', stop: '停止成功', uninstall: '卸载成功' }[action]) },
    onError: error => toast.error(error.message),
  })
  const status = project.projectStatus
  if (status === '启动中' || status === '停止中') return null
  const btnSize = compact ? 'sm' : undefined
  return (
    <>
      <Stack direction="horizontal" gap={compact ? 1 : 2} className={compact ? 'flex-wrap' : 'mt-3 flex-wrap'}>
        {(status === '未上传' || status === '未安装' || status === '已停止') && (
          <UploadButton
            compact={compact}
            accept={project.depolyType === 'war' ? '.war' : '.jar'}
            onUpload={(file, progress) => uploadDeployment(project.projectID, file, progress)}
            onUploaded={() => queryClient.invalidateQueries({ queryKey: listQueryKey })}
          />
        )}
        {status === '未安装' && (
          <Button size={btnSize} variant="primary" disabled={actionMutation.isPending} onClick={() => actionMutation.mutate('install')}>
            安装
          </Button>
        )}
        {status === '已停止' && (
          <>
            <Button size={btnSize} variant="primary" disabled={actionMutation.isPending} onClick={() => actionMutation.mutate('start')}>
              启动
            </Button>
            <Button size={btnSize} variant={compact ? 'outline-secondary' : 'primary'} onClick={() => setBackupOpen(true)}>
              备份
            </Button>
            <Button size={btnSize} variant={compact ? 'outline-danger' : 'danger'} disabled={actionMutation.isPending} onClick={() => actionMutation.mutate('uninstall')}>
              卸载
            </Button>
          </>
        )}
        {status === '运行中' && (
          <>
            <Button size={btnSize} variant={compact ? 'outline-danger' : 'danger'} disabled={actionMutation.isPending} onClick={() => actionMutation.mutate('stop')}>
              停止
            </Button>
            <Button size={btnSize} variant={compact ? 'outline-primary' : 'primary'} onClick={() => setPreUploadOpen(true)}>
              先传后更
            </Button>
          </>
        )}
        {project.lastDepolyDate && (
          <Button size={btnSize} variant={compact ? 'outline-secondary' : 'primary'} onClick={() => setLogOpen(true)}>
            日志
          </Button>
        )}
      </Stack>
      {logOpen && <LogModal projectID={project.projectID} onClose={() => setLogOpen(false)} />}
      {preUploadOpen && <PreUploadModal projectID={project.projectID} depolyType={project.depolyType} onClose={() => setPreUploadOpen(false)} />}
      {backupOpen && <BackupModal projectID={project.projectID} onClose={() => setBackupOpen(false)} />}
    </>
  )
}
