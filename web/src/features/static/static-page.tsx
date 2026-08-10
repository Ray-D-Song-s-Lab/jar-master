import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Modal, Popconfirm, Progress, Space, Table } from 'antd'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { useRef, useState } from 'react'
import { post, upload } from '../../api/client.ts'
import { DownloadButton } from '../shared/download-button.tsx'
import Editor from '@monaco-editor/react'
import { getZipProgress } from '../files/system-api.ts'

interface FileInfo { fileName: string; fileID: string; checkDir: boolean; createDate: string; lastModifyDate: string }
const list = (prefix: string) => post<{ obj: FileInfo[] }>('api/static/file/list', { prefix }).then(data => data.obj)
const remove = (prefix: string, fileName: string) => post<void>('api/static/file/delete', { prefix, fileName })
const getFile = (prefix: string, fileName: string) => post<{ obj: string }>('api/static/file/detail', { prefix, fileName }).then(data => data.obj)
const saveFile = (prefix: string, fileName: string, fileContent: string) => post<void>('api/static/file/update', { prefix, fileName, fileContent })
const zipFile = (prefix: string, fileName: string, zipGuid: string) => post<{ obj: string }>('api/static/file/zip', { prefix, fileName, zipGuid }).then(data => data.obj)
const unzipFile = (prefix: string, fileName: string) => post<void>('api/static/file/unzip', { prefix, fileName })

function Edit({ prefix, fileName, onClose }: { prefix: string; fileName: string; onClose: () => void }) {
  const query = useQuery({ queryKey: ['static-file', prefix, fileName], queryFn: () => getFile(prefix, fileName) })
  const [content, setContent] = useState<string>()
  const { message } = App.useApp()
  const mutation = useMutation({
    mutationFn: () => saveFile(prefix, fileName, content ?? query.data ?? ''),
    onSuccess: () => { message.success('保存成功'); onClose() },
    onError: error => message.error(error.message),
  })
  return (
    <Modal destroyOnHidden open width={1100} title={fileName} okText="保存" confirmLoading={mutation.isPending} onCancel={onClose} onOk={() => mutation.mutate()}>
      {query.isLoading ? <CenteredSpin variant="modal" /> : query.error ? <Alert type="error" message={query.error.message} /> : (
        <Editor height="65vh" language={fileName.endsWith('.html') ? 'html' : fileName.endsWith('.css') ? 'css' : 'plaintext'} theme="vs-dark" value={content ?? query.data} onChange={value => setContent(value ?? '')} />
      )}
    </Modal>
  )
}

export function StaticPage() {
  const input = useRef<HTMLInputElement>(null)
  const zipInput = useRef<HTMLInputElement>(null)
  const { message } = App.useApp()
  const client = useQueryClient()
  const [prefix, setPrefix] = useState('')
  const [editing, setEditing] = useState<string>()
  const [progress, setProgress] = useState<number>()
  const query = useQuery({ queryKey: ['static-files', prefix], queryFn: () => list(prefix) })
  const refresh = () => client.invalidateQueries({ queryKey: ['static-files', prefix] })
  const uploadMutation = useMutation({
    mutationFn: ({ file, autounzip }: { file: File; autounzip: boolean }) => {
      const form = new FormData()
      form.append('prefix', prefix)
      form.append('file', file)
      if (autounzip) form.append('autounzip', '1')
      return upload<void>('api/static/file/upload', form, setProgress)
    },
    onSuccess: async () => { await refresh(); message.success('上传成功'); setProgress(undefined) },
    onError: error => { message.error(error.message); setProgress(undefined) },
  })
  const actionMutation = useMutation({
    mutationFn: async ({ kind, file }: { kind: 'delete' | 'zip' | 'unzip'; file: FileInfo }) => {
      if (kind === 'delete') await remove(prefix, file.fileName)
      else if (kind === 'zip') {
        const guid = await zipFile(prefix, file.fileName, crypto.randomUUID())
        setProgress(0)
        let percent = 0
        while (percent < 100) {
          await new Promise(resolve => window.setTimeout(resolve, 500))
          percent = await getZipProgress(guid)
          setProgress(percent)
        }
        setProgress(undefined)
      } else await unzipFile(prefix, file.fileName)
    },
    onSuccess: async () => { await refresh(); message.success('操作成功') },
    onError: error => { setProgress(undefined); message.error(error.message) },
  })
  const parts = prefix.split('/').filter(Boolean)
  return (
    <Space orientation="vertical" size="large" className="w-full">
      <Space wrap>
        <Button onClick={() => setPrefix('')}>根目录</Button>
        {parts.map((part, index) => <Button key={`${part}-${index}`} type="link" onClick={() => setPrefix(parts.slice(0, index + 1).join('/'))}>{part}</Button>)}
        <input ref={input} className="hidden" type="file" onChange={event => { const file = event.target.files?.[0]; if (file) uploadMutation.mutate({ file, autounzip: false }); event.target.value = '' }} />
        <Button type="primary" loading={uploadMutation.isPending} onClick={() => input.current?.click()}>上传文件</Button>
        <input ref={zipInput} className="hidden" type="file" accept=".zip" onChange={event => { const file = event.target.files?.[0]; if (file) uploadMutation.mutate({ file, autounzip: true }); event.target.value = '' }} />
        <Button loading={uploadMutation.isPending} onClick={() => zipInput.current?.click()}>上传压缩包（自动解压）</Button>
        {progress !== undefined && <Progress className="w-28" percent={progress} size="small" />}
      </Space>
      {query.error ? <Alert type="error" message={query.error.message} /> : (
        <Table<FileInfo>
          loading={query.isLoading}
          dataSource={query.data}
          rowKey="fileID"
          pagination={false}
          columns={[
            { title: '名称', dataIndex: 'fileName', render: (_, file) => file.checkDir ? <Button type="link" onClick={() => setPrefix(`${prefix}/${file.fileName}`.replace(/^\//, ''))}>{file.fileName}</Button> : file.fileName },
            { title: '创建时间', dataIndex: 'createDate' },
            { title: '修改时间', dataIndex: 'lastModifyDate' },
            {
              title: '操作',
              width: 360,
              render: (_, file) => (
                <Space wrap>
                  {!file.checkDir && (
                    <>
                      <Button size="small" onClick={() => setEditing(file.fileName)}>编辑</Button>
                      <DownloadButton path="api/static/file/download" params={{ prefix, fileName: file.fileName }} filename={file.fileName} />
                    </>
                  )}
                  <Button size="small" onClick={() => actionMutation.mutate({ kind: 'zip', file })}>压缩</Button>
                  {file.fileName.endsWith('.zip') && <Button size="small" onClick={() => actionMutation.mutate({ kind: 'unzip', file })}>解压</Button>}
                  <Popconfirm title="确认删除？" okText="删除" cancelText="取消" onConfirm={() => actionMutation.mutate({ kind: 'delete', file })}>
                    <Button danger size="small">删除</Button>
                  </Popconfirm>
                </Space>
              ),
            },
          ]}
        />
      )}
      {editing && <Edit prefix={prefix} fileName={editing} onClose={() => setEditing(undefined)} />}
    </Space>
  )
}