import Editor from '@monaco-editor/react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Modal, Popconfirm, Progress, Space, Table } from 'antd'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { useRef, useState } from 'react'
import { deleteConfigFile, getConfigFile, listConfigFiles, saveConfigFile, uploadConfigFile } from './api.ts'
import { DownloadButton } from '../shared/download-button.tsx'
import type { ConfigFile } from './api.ts'

const languageFor = (fileName: string) => fileName.endsWith('.yml') || fileName.endsWith('.yaml') ? 'yaml' : fileName.endsWith('.xml') ? 'xml' : fileName.endsWith('.properties') ? 'ini' : 'plaintext'

function ConfigEditor({ projectID, fileName, onClose }: { projectID: string; fileName: string; onClose: () => void }) {
  const fileQuery = useQuery({ queryKey: ['config', projectID, fileName], queryFn: () => getConfigFile(projectID, fileName) })
  const [content, setContent] = useState<string>()
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const mutation = useMutation({ mutationFn: () => saveConfigFile(projectID, fileName, content ?? fileQuery.data ?? ''), onSuccess: async () => { await queryClient.invalidateQueries({ queryKey: ['configs', projectID] }); message.success('保存成功'); onClose() }, onError: error => message.error(error.message) })
  return <Modal destroyOnHidden open width={1100} title={`编辑配置文件：${fileName}`} okText="保存" confirmLoading={mutation.isPending} onCancel={onClose} onOk={() => mutation.mutate()}>{fileQuery.isLoading ? <CenteredSpin variant="modal" /> : fileQuery.error ? <Alert type="error" message={fileQuery.error.message} /> : <Editor height="65vh" language={languageFor(fileName)} theme="vs-dark" value={content ?? fileQuery.data} onChange={value => setContent(value ?? '')} options={{ minimap: { enabled: false }, wordWrap: 'on', fontSize: 15 }} />}</Modal>
}

export function ConfigModal({ projectID, onClose }: { projectID: string; onClose: () => void }) {
  const inputRef = useRef<HTMLInputElement>(null)
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const [editingFile, setEditingFile] = useState<string>()
  const [progress, setProgress] = useState<number>()
  const listQuery = useQuery({ queryKey: ['configs', projectID], queryFn: () => listConfigFiles(projectID) })
  const uploadMutation = useMutation({ mutationFn: (file: File) => uploadConfigFile(projectID, file, setProgress), onSuccess: async () => { await queryClient.invalidateQueries({ queryKey: ['configs', projectID] }); message.success('上传成功'); setProgress(undefined) }, onError: error => { message.error(error.message); setProgress(undefined) } })
  const deleteMutation = useMutation({ mutationFn: (fileName: string) => deleteConfigFile(projectID, fileName), onSuccess: async () => { await queryClient.invalidateQueries({ queryKey: ['configs', projectID] }); message.success('删除成功') }, onError: error => message.error(error.message) })
  return <><Modal destroyOnHidden open width={1000} title="配置文件管理" footer={null} onCancel={onClose}><Space className="mb-4"><input ref={inputRef} className="hidden" type="file" accept={listQuery.data?.fileExt} onChange={event => { const file = event.target.files?.[0]; if (file) uploadMutation.mutate(file); event.target.value = '' }} /><Button type="primary" loading={uploadMutation.isPending} onClick={() => inputRef.current?.click()}>上传配置文件</Button>{progress !== undefined && <Progress className="w-28" percent={progress} size="small" />}</Space>{listQuery.isLoading ? <CenteredSpin variant="section" /> : listQuery.error ? <Alert type="error" message={listQuery.error.message} /> : <Table<ConfigFile> dataSource={listQuery.data?.obj} rowKey="fileID" pagination={false} columns={[
    { title: '文件名称', dataIndex: 'fileName' }, { title: '创建时间', dataIndex: 'createDate', width: 180 }, { title: '修改时间', dataIndex: 'lastModifyDate', width: 180 },
    { title: '操作', width: 220, align: 'center', render: (_, file) => <Space><DownloadButton path="api/config/download" params={{ projectID, fileName: file.fileName }} filename={file.fileName} /><Button size="small" onClick={() => setEditingFile(file.fileName)}>编辑</Button><Popconfirm title="确认删除此配置文件？" okText="删除" cancelText="取消" onConfirm={() => deleteMutation.mutate(file.fileName)}><Button danger size="small" loading={deleteMutation.isPending && deleteMutation.variables === file.fileName}>删除</Button></Popconfirm></Space> },
  ]} />}</Modal>{editingFile && <ConfigEditor projectID={projectID} fileName={editingFile} onClose={() => setEditingFile(undefined)} />}</>
}
