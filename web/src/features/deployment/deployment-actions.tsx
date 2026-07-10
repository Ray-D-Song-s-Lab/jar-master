import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Input, Modal, Progress, Select, Space, Switch, Typography } from 'antd'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { useRef, useState } from 'react'
import { deployAction, getBackups, getDeploymentInfo, getRunningLog, recoverBackup, uploadDeployment, uploadPreDeployment } from './api.ts'

export interface DeploymentProject {
  projectID: string
  projectStatus: string
  lastDepolyDate: string
  depolyType: string
}

function UploadButton({ accept, onUpload }: { accept: string; onUpload: (file: File, onProgress: (percent: number) => void) => Promise<void> }) {
  const inputRef = useRef<HTMLInputElement>(null)
  const [progress, setProgress] = useState<number>()
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const mutation = useMutation({
    mutationFn: (file: File) => onUpload(file, setProgress),
    onSuccess: async () => { await queryClient.invalidateQueries({ queryKey: ['projects'] }); message.success('上传成功'); setProgress(undefined) },
    onError: error => { message.error(error.message); setProgress(undefined) },
  })
  return <><input ref={inputRef} className="hidden" type="file" accept={accept} onChange={event => { const file = event.target.files?.[0]; if (file) mutation.mutate(file); event.target.value = '' }} /><Button loading={mutation.isPending} onClick={() => inputRef.current?.click()}>上传</Button>{progress !== undefined && <Progress className="w-28" percent={progress} size="small" />}</>
}

function LogModal({ projectID, onClose }: { projectID: string; onClose: () => void }) {
  const [refresh, setRefresh] = useState(true)
  const logQuery = useQuery({ queryKey: ['deployment-log', projectID], queryFn: () => getRunningLog(projectID), refetchInterval: refresh ? 1_000 : false })
  return <Modal destroyOnHidden open width={1000} footer={null} title="运行日志" onCancel={onClose}><Space className="mb-3"><Typography.Text>自动刷新</Typography.Text><Switch checked={refresh} onChange={setRefresh} /></Space>{logQuery.error ? <Alert type="error" message={logQuery.error.message} /> : <pre className="max-h-[65vh] overflow-auto bg-black p-4 text-xs text-white">{logQuery.data}</pre>}</Modal>
}

function PreUploadModal({ projectID, onClose }: { projectID: string; onClose: () => void }) {
  const infoQuery = useQuery({ queryKey: ['deployment-info', projectID], queryFn: () => getDeploymentInfo(projectID) })
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const mutation = useMutation({
    mutationFn: () => deployAction('replaceStart', projectID),
    onSuccess: async () => { await queryClient.invalidateQueries({ queryKey: ['projects'] }); message.success('替换并启动成功'); onClose() },
    onError: error => message.error(error.message),
  })
  return <Modal destroyOnHidden open title="先传后更" onCancel={onClose} footer={null}>{infoQuery.isLoading ? <CenteredSpin variant="modal" /> : infoQuery.error ? <Alert type="error" message={infoQuery.error.message} /> : infoQuery.data && <Space orientation="vertical" className="w-full"><Input readOnly value={infoQuery.data.preFilePath} addonBefore="预上传文件" /><Input readOnly value={infoQuery.data.status} addonBefore="部署状态" /><UploadButton accept=".jar,.war" onUpload={(file, progress) => uploadPreDeployment(projectID, file, progress)} />{infoQuery.data.status === '运行中' && <Button danger onClick={() => deployAction('stop', projectID).then(() => infoQuery.refetch())}>停止服务</Button>}{infoQuery.data.status === '已停止' && infoQuery.data.preFilePath !== '未上传' && <Button type="primary" loading={mutation.isPending} onClick={() => mutation.mutate()}>替换启动</Button>}</Space>}</Modal>
}

function BackupModal({ projectID, onClose }: { projectID: string; onClose: () => void }) {
  const backupsQuery = useQuery({ queryKey: ['deployment-backups', projectID], queryFn: () => getBackups(projectID) })
  const [backup, setBackup] = useState<string>()
  const { message } = App.useApp()
  const mutation = useMutation({ mutationFn: () => recoverBackup(projectID, backup ?? ''), onSuccess: () => { message.success('还原成功'); onClose() }, onError: error => message.error(error.message) })
  return <Modal destroyOnHidden open title="还原备份" okText="还原" okButtonProps={{ disabled: !backup, loading: mutation.isPending }} onCancel={onClose} onOk={() => mutation.mutate()}>{backupsQuery.isLoading ? <CenteredSpin variant="modal" /> : backupsQuery.error ? <Alert type="error" message={backupsQuery.error.message} /> : <Space orientation="vertical" className="w-full"><Typography.Text type="secondary">上传新部署包时自动备份旧部署包，只保留最新 {backupsQuery.data?.backupcount} 条记录。</Typography.Text><Select value={backup} placeholder="选择备份" options={backupsQuery.data?.obj.map(value => ({ value }))} onChange={setBackup} /></Space>}</Modal>
}

export function DeploymentActions({ project }: { project: DeploymentProject }) {
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const [logOpen, setLogOpen] = useState(false)
  const [preUploadOpen, setPreUploadOpen] = useState(false)
  const [backupOpen, setBackupOpen] = useState(false)
  const actionMutation = useMutation({
    mutationFn: (action: 'install' | 'start' | 'stop' | 'uninstall') => deployAction(action, project.projectID),
    onSuccess: async (_, action) => { await queryClient.invalidateQueries({ queryKey: ['projects'] }); message.success({ install: '安装成功', start: '启动成功', stop: '停止成功', uninstall: '卸载成功' }[action]) },
    onError: error => message.error(error.message),
  })
  const status = project.projectStatus
  if (status === '启动中' || status === '停止中') return null
  return <><Space className="mt-4" wrap>{(status === '未上传' || status === '未安装' || status === '已停止') && <UploadButton accept={project.depolyType === 'war' ? '.war' : '.jar'} onUpload={(file, progress) => uploadDeployment(project.projectID, file, progress)} />}{status === '未安装' && <Button loading={actionMutation.isPending} onClick={() => actionMutation.mutate('install')}>安装</Button>}{status === '已停止' && <><Button loading={actionMutation.isPending} onClick={() => actionMutation.mutate('start')}>启动</Button><Button danger loading={actionMutation.isPending} onClick={() => actionMutation.mutate('uninstall')}>卸载</Button><Button onClick={() => setBackupOpen(true)}>还原备份</Button></>}{status === '运行中' && <><Button danger loading={actionMutation.isPending} onClick={() => actionMutation.mutate('stop')}>停止</Button><Button onClick={() => setPreUploadOpen(true)}>先传后更</Button></>}{project.lastDepolyDate && <Button onClick={() => setLogOpen(true)}>日志</Button>}</Space>{logOpen && <LogModal projectID={project.projectID} onClose={() => setLogOpen(false)} />}{preUploadOpen && <PreUploadModal projectID={project.projectID} onClose={() => setPreUploadOpen(false)} />}{backupOpen && <BackupModal projectID={project.projectID} onClose={() => setBackupOpen(false)} />}</>
}
