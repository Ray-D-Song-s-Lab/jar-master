import Editor from '@monaco-editor/react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Button, Form, Modal, ProgressBar, Spinner, Stack } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { useRef, useState } from 'react'
import { post, upload } from '../../api/client.ts'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { DataTable } from '../shared/data-table.tsx'
import { DownloadButton } from '../shared/download-button.tsx'
import { useToast } from '../shared/use-toast.ts'
import { getZipProgress } from '../files/system-api.ts'

interface FileInfo { fileName: string; fileID: string; checkDir: boolean; createDate: string; lastModifyDate: string }

/** 站点文件与证书分别落在实例的 www 与 certs 目录，由后端按安装方式解析。 */
export type NginxFileRoot = 'www' | 'certs'

const list = (root: NginxFileRoot, prefix: string) => post<{ obj: FileInfo[] }>('api/nginx/file/list', { root, prefix }).then(data => data.obj)
const detail = (root: NginxFileRoot, prefix: string, fileName: string) => post<{ obj: string }>('api/nginx/file/detail', { root, prefix, fileName }).then(data => data.obj)
const save = (root: NginxFileRoot, prefix: string, fileName: string, fileContent: string) => post<void>('api/nginx/file/update', { root, prefix, fileName, fileContent })
const addFolder = (root: NginxFileRoot, prefix: string, fileName: string) => post<void>('api/nginx/file/add', { root, prefix, fileName, type: 'dir' })
const remove = (root: NginxFileRoot, prefix: string, fileName: string) => post<void>('api/nginx/file/delete', { root, prefix, fileName })
const rename = (root: NginxFileRoot, prefix: string, fileName: string, newName: string) => post<void>('api/nginx/file/rename', { root, prefix, fileName, newName })
const zip = (root: NginxFileRoot, prefix: string, fileName: string, zipGuid: string) => post<{ obj: string }>('api/nginx/file/zip', { root, prefix, fileName, zipGuid }).then(data => data.obj)
const unzip = (root: NginxFileRoot, prefix: string, fileName: string) => post<void>('api/nginx/file/unzip', { root, prefix, fileName })
const send = (root: NginxFileRoot, prefix: string, file: File, onProgress: (percent: number) => void) => {
  const form = new FormData()
  form.append('root', root)
  form.append('prefix', prefix)
  form.append('file', file)
  return upload<void>('api/nginx/file/upload', form, onProgress)
}

const language = (name: string) => name.endsWith('.html') ? 'html' : name.endsWith('.css') ? 'css' : name.endsWith('.js') ? 'javascript' : 'plaintext'

function FileEditor({ root, prefix, fileName, onClose }: { root: NginxFileRoot; prefix: string; fileName: string; onClose: () => void }) {
  const query = useQuery({ queryKey: ['nginx-file', root, prefix, fileName], queryFn: () => detail(root, prefix, fileName) })
  const [content, setContent] = useState<string>()
  const toast = useToast()
  const mutation = useMutation({
    mutationFn: () => save(root, prefix, fileName, content ?? query.data ?? ''),
    onSuccess: () => {
      toast.success('保存成功')
      onClose()
    },
    onError: error => toast.error(error.message),
  })

  return (
    <Modal show onHide={onClose} size="xl">
      <Modal.Header closeButton>
        <Modal.Title>{fileName}</Modal.Title>
      </Modal.Header>
      <Modal.Body>
        {query.isLoading ? <CenteredSpin variant="modal" /> : query.error ? (
          <Alert variant="danger">{query.error.message}</Alert>
        ) : (
          <Editor
            height="65vh"
            language={language(fileName)}
            theme="vs-dark"
            value={content ?? query.data}
            onChange={value => setContent(value ?? '')}
            options={{ minimap: { enabled: false }, wordWrap: 'on' }}
          />
        )}
      </Modal.Body>
      <Modal.Footer>
        <Button variant="secondary" onClick={onClose}>取消</Button>
        <Button variant="primary" disabled={mutation.isPending || query.isLoading || Boolean(query.error)} onClick={() => mutation.mutate()}>
          {mutation.isPending && <Spinner animation="border" size="sm" className="me-1" />}
          保存
        </Button>
      </Modal.Footer>
    </Modal>
  )
}

function NewFolderModal({ root, prefix, onClose, onSuccess }: { root: NginxFileRoot; prefix: string; onClose: () => void; onSuccess: () => Promise<unknown> }) {
  const toast = useToast()
  const { register, handleSubmit, formState: { errors } } = useForm<{ fileName: string }>()
  const mutation = useMutation({
    mutationFn: ({ fileName }: { fileName: string }) => addFolder(root, prefix, fileName),
    onSuccess: async () => {
      await onSuccess()
      toast.success('创建成功')
      onClose()
    },
    onError: error => toast.error(error.message),
  })

  return (
    <Modal show onHide={onClose}>
      <Modal.Header closeButton>
        <Modal.Title>新建文件夹</Modal.Title>
      </Modal.Header>
      <Form id="new-nginx-folder-form" onSubmit={handleSubmit(values => mutation.mutate(values))}>
        <Modal.Body>
          <Form.Group>
            <Form.Label>文件夹名称</Form.Label>
            <Form.Control
              autoFocus
              isInvalid={Boolean(errors.fileName)}
              {...register('fileName', { validate: value => value.trim() !== '' || '请输入文件夹名称' })}
            />
            <Form.Control.Feedback type="invalid">{errors.fileName?.message}</Form.Control.Feedback>
          </Form.Group>
        </Modal.Body>
        <Modal.Footer>
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button type="submit" form="new-nginx-folder-form" variant="primary" disabled={mutation.isPending}>
            {mutation.isPending && <Spinner animation="border" size="sm" className="me-1" />}
            创建
          </Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}

function RenameModal({ root, prefix, fileName, onClose, onSuccess }: { root: NginxFileRoot; prefix: string; fileName: string; onClose: () => void; onSuccess: () => Promise<unknown> }) {
  const toast = useToast()
  const { register, handleSubmit, formState: { errors } } = useForm<{ newName: string }>({ defaultValues: { newName: fileName } })
  const mutation = useMutation({
    mutationFn: ({ newName }: { newName: string }) => rename(root, prefix, fileName, newName.trim()),
    onSuccess: async () => {
      await onSuccess()
      toast.success('重命名成功')
      onClose()
    },
    onError: error => toast.error(error.message),
  })

  return (
    <Modal show onHide={onClose}>
      <Modal.Header closeButton>
        <Modal.Title>重命名</Modal.Title>
      </Modal.Header>
      <Form id="rename-nginx-file-form" onSubmit={handleSubmit(values => mutation.mutate(values))}>
        <Modal.Body>
          <Form.Group>
            <Form.Label>新名称</Form.Label>
            <Form.Control
              autoFocus
              isInvalid={Boolean(errors.newName)}
              {...register('newName', {
                validate: value => {
                  const name = value.trim()
                  if (name === '') return '请输入新名称'
                  if (name === '.' || name === '..' || /[\\/]/.test(name)) return '名称不能包含路径分隔符'
                  return true
                },
              })}
            />
            <Form.Control.Feedback type="invalid">{errors.newName?.message}</Form.Control.Feedback>
          </Form.Group>
        </Modal.Body>
        <Modal.Footer>
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button type="submit" form="rename-nginx-file-form" variant="primary" disabled={mutation.isPending}>
            {mutation.isPending && <Spinner animation="border" size="sm" className="me-1" />}
            确定
          </Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}

export function NginxFiles({
  root = 'www',
  rootLabel = '站点根目录',
  allowArchive = true,
}: {
  root?: NginxFileRoot
  rootLabel?: string
  /** 证书目录里压缩包没有意义，关掉压缩与解压入口。 */
  allowArchive?: boolean
} = {}) {
  const input = useRef<HTMLInputElement>(null)
  const toast = useToast()
  const client = useQueryClient()
  const [prefix, setPrefix] = useState('')
  const [editing, setEditing] = useState<string>()
  const [newFolderOpen, setNewFolderOpen] = useState(false)
  const [renaming, setRenaming] = useState<string>()
  const [progress, setProgress] = useState<number>()
  const query = useQuery({ queryKey: ['nginx-files', root, prefix], queryFn: () => list(root, prefix) })
  const refresh = () => client.invalidateQueries({ queryKey: ['nginx-files', root, prefix] })

  const uploadMutation = useMutation({
    mutationFn: (file: File) => send(root, prefix, file, setProgress),
    onSuccess: async () => {
      await refresh()
      toast.success('上传成功')
      setProgress(undefined)
    },
    onError: error => {
      toast.error(error.message)
      setProgress(undefined)
    },
  })

  const actionMutation = useMutation({
    mutationFn: async ({ kind, file }: { kind: 'delete' | 'zip' | 'unzip'; file: FileInfo }) => {
      if (kind === 'delete') await remove(root, prefix, file.fileName)
      else if (kind === 'zip') {
        const guid = await zip(root, prefix, file.fileName, crypto.randomUUID())
        setProgress(0)
        let percent = 0
        while (percent < 100) {
          await new Promise(resolve => window.setTimeout(resolve, 500))
          percent = await getZipProgress(guid)
          setProgress(percent)
        }
        setProgress(undefined)
      } else await unzip(root, prefix, file.fileName)
    },
    onSuccess: async () => {
      await refresh()
      toast.success('操作成功')
    },
    onError: error => {
      setProgress(undefined)
      toast.error(error.message)
    },
  })

  const parts = prefix.split('/').filter(Boolean)

  return (
    <Stack gap={3} className="w-100">
      <Stack direction="horizontal" gap={2} className="flex-wrap">
        <Button variant="outline-secondary" onClick={() => setPrefix('')}>{rootLabel}</Button>
        {parts.map((part, index) => (
          <Button key={`${part}-${index}`} variant="link" onClick={() => setPrefix(parts.slice(0, index + 1).join('/'))}>
            {part}
          </Button>
        ))}
        <input
          ref={input}
          className="d-none"
          type="file"
          onChange={event => {
            const file = event.target.files?.[0]
            if (file) uploadMutation.mutate(file)
            event.target.value = ''
          }}
        />
        {root === 'www' && <Button onClick={() => setNewFolderOpen(true)}>新建文件夹</Button>}
        <Button disabled={uploadMutation.isPending} onClick={() => input.current?.click()}>
          {uploadMutation.isPending && <Spinner animation="border" size="sm" className="me-1" />}
          上传文件
        </Button>
        {progress !== undefined && (
          <ProgressBar now={progress} label={`${progress}%`} style={{ width: '7rem', height: '1.5rem' }} />
        )}
      </Stack>
      {query.error ? (
        <Alert variant="danger">{query.error.message}</Alert>
      ) : (
        <DataTable<FileInfo>
          loading={query.isLoading}
          dataSource={query.data}
          rowKey="fileID"
          pagination={false}
          columns={[
            {
              title: '名称',
              dataIndex: 'fileName',
              render: (_, file) => file.checkDir ? (
                <Button variant="link" className="p-0" onClick={() => setPrefix(`${prefix}/${file.fileName}`.replace(/^\//, ''))}>
                  {file.fileName}
                </Button>
              ) : file.fileName,
            },
            { title: '创建时间', dataIndex: 'createDate' },
            { title: '修改时间', dataIndex: 'lastModifyDate' },
            {
              title: '操作',
              width: 320,
              render: (_, file) => (
                <Stack direction="horizontal" gap={1} className="flex-wrap">
                  {!file.checkDir && (
                    <>
                      <Button size="sm" variant="outline-secondary" onClick={() => setEditing(file.fileName)}>编辑</Button>
                      <DownloadButton path="api/nginx/file/download" params={{ root, prefix, fileName: file.fileName }} filename={file.fileName} />
                    </>
                  )}
                  <Button size="sm" variant="outline-secondary" onClick={() => setRenaming(file.fileName)}>重命名</Button>
                  {allowArchive && (
                    <>
                      <Button size="sm" variant="outline-secondary" onClick={() => actionMutation.mutate({ kind: 'zip', file })}>压缩</Button>
                      {file.fileName.endsWith('.zip') && (
                        <Button size="sm" variant="outline-secondary" onClick={() => actionMutation.mutate({ kind: 'unzip', file })}>解压</Button>
                      )}
                    </>
                  )}
                  <ConfirmButton title="确认删除？" okText="删除" onConfirm={() => actionMutation.mutate({ kind: 'delete', file })}>
                    <Button size="sm" variant="outline-danger">删除</Button>
                  </ConfirmButton>
                </Stack>
              ),
            },
          ]}
        />
      )}
      {editing && <FileEditor root={root} prefix={prefix} fileName={editing} onClose={() => setEditing(undefined)} />}
      {renaming && <RenameModal root={root} prefix={prefix} fileName={renaming} onClose={() => setRenaming(undefined)} onSuccess={refresh} />}
      {newFolderOpen && <NewFolderModal root={root} prefix={prefix} onClose={() => setNewFolderOpen(false)} onSuccess={refresh} />}
    </Stack>
  )
}
