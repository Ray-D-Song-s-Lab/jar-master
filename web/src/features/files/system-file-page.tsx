import Editor from '@monaco-editor/react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Button, Form, Modal, ProgressBar, Spinner, Stack } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { useEffect, useRef, useState } from 'react'
import {
  addSystemFile,
  deleteSystemFile,
  getSystemFile,
  getZipProgress,
  listSystemFiles,
  renameSystemFile,
  saveSystemFile,
  unzipSystemFile,
  uploadSystemFile,
  zipSystemFile,
} from './system-api.ts'
import type { SystemFile } from './system-api.ts'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { DataTable } from '../shared/data-table.tsx'
import { DownloadButton } from '../shared/download-button.tsx'
import { useToast } from '../shared/use-toast.ts'

const language = (name: string) => name.endsWith('.js') ? 'javascript' : name.endsWith('.css') ? 'css' : name.endsWith('.html') ? 'html' : name.endsWith('.json') ? 'json' : 'plaintext'

function FileEditor({ prefix, fileName, onClose }: { prefix: string; fileName: string; onClose: () => void }) {
  const query = useQuery({ queryKey: ['system-file', prefix, fileName], queryFn: () => getSystemFile(prefix, fileName) })
  const [content, setContent] = useState<string>()
  const toast = useToast()
  const mutation = useMutation({
    mutationFn: () => saveSystemFile(prefix, fileName, content ?? query.data ?? ''),
    onSuccess: () => {
      toast.success('保存成功')
      onClose()
    },
    onError: error => toast.error(error.message),
  })

  return (
    <Modal show onHide={onClose} size="xl">
      <Modal.Header closeButton>
        <Modal.Title>编辑文件：{fileName}</Modal.Title>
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

function AddModal({ prefix, onClose, onSuccess }: { prefix: string; onClose: () => void; onSuccess: () => void }) {
  const toast = useToast()
  const { register, handleSubmit, formState: { errors } } = useForm<{ fileName: string; type: 'file' | 'dir' }>({
    defaultValues: { type: 'dir' },
  })
  const mutation = useMutation({
    mutationFn: (values: { fileName: string; type: 'file' | 'dir' }) => addSystemFile(prefix, values.fileName, values.type),
    onSuccess: () => {
      onSuccess()
      toast.success('创建成功')
      onClose()
    },
    onError: error => toast.error(error.message),
  })

  return (
    <Modal show onHide={onClose}>
      <Modal.Header closeButton>
        <Modal.Title>新建文件/文件夹</Modal.Title>
      </Modal.Header>
      <Form id="add-system-file-form" onSubmit={handleSubmit(values => mutation.mutate(values))}>
        <Modal.Body>
          <Form.Group className="mb-3">
            <Form.Label>名称</Form.Label>
            <Form.Control autoFocus isInvalid={Boolean(errors.fileName)} {...register('fileName', { required: true })} />
          </Form.Group>
          <Form.Group>
            <Form.Label>类型</Form.Label>
            <div>
              <Form.Check inline type="radio" label="文件夹" value="dir" {...register('type')} />
              <Form.Check inline type="radio" label="文件" value="file" {...register('type')} />
            </div>
          </Form.Group>
        </Modal.Body>
        <Modal.Footer>
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button type="submit" form="add-system-file-form" variant="primary" disabled={mutation.isPending}>
            {mutation.isPending && <Spinner animation="border" size="sm" className="me-1" />}
            创建
          </Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}

function RenameModal({ prefix, file, onClose, onSuccess }: { prefix: string; file: SystemFile; onClose: () => void; onSuccess: () => void }) {
  const toast = useToast()
  const { register, handleSubmit, reset, formState: { errors } } = useForm<{ name: string }>()

  useEffect(() => {
    reset({ name: file.fileName })
  }, [file.fileName, reset])

  const mutation = useMutation({
    mutationFn: ({ name }: { name: string }) => renameSystemFile(prefix, file.fileName, name),
    onSuccess: () => {
      onSuccess()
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
      <Form id="rename-system-file-form" onSubmit={handleSubmit(values => mutation.mutate(values))}>
        <Modal.Body>
          <Form.Group>
            <Form.Label>新名称</Form.Label>
            <Form.Control autoFocus isInvalid={Boolean(errors.name)} {...register('name', { required: true })} />
          </Form.Group>
        </Modal.Body>
        <Modal.Footer>
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button type="submit" form="rename-system-file-form" variant="primary" disabled={mutation.isPending}>
            {mutation.isPending && <Spinner animation="border" size="sm" className="me-1" />}
            保存
          </Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}

export function SystemFilePage() {
  const inputRef = useRef<HTMLInputElement>(null)
  const zipRef = useRef<HTMLInputElement>(null)
  const toast = useToast()
  const queryClient = useQueryClient()
  const [prefix, setPrefix] = useState('')
  const [editing, setEditing] = useState<string>()
  const [adding, setAdding] = useState(false)
  const [renaming, setRenaming] = useState<SystemFile>()
  const [progress, setProgress] = useState<number>()
  const filesQuery = useQuery({ queryKey: ['system-files', prefix], queryFn: () => listSystemFiles(prefix) })
  const refresh = () => queryClient.invalidateQueries({ queryKey: ['system-files', prefix] })

  const action = useMutation({
    mutationFn: async ({ kind, file }: { kind: 'delete' | 'zip' | 'unzip'; file: SystemFile }) => {
      if (kind === 'delete') await deleteSystemFile(prefix, file.fileName)
      else if (kind === 'zip') {
        const guid = await zipSystemFile(prefix, file.fileName, crypto.randomUUID())
        setProgress(0)
        let percent = 0
        while (percent < 100) {
          await new Promise(resolve => window.setTimeout(resolve, 500))
          percent = await getZipProgress(guid)
          setProgress(percent)
        }
        setProgress(undefined)
      } else await unzipSystemFile(prefix, file.fileName)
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

  const uploadMutation = useMutation({
    mutationFn: ({ file, autounzip }: { file: File; autounzip: boolean }) => uploadSystemFile(prefix, file, autounzip, setProgress),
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

  const parts = prefix.split('/').filter(Boolean)
  const navigate = (index: number) => setPrefix(index < 0 ? '' : `/${parts.slice(0, index + 1).join('/')}`)

  return (
    <Stack gap={3} className="w-100">
      <Stack direction="horizontal" gap={2} className="flex-wrap">
        <Button variant="outline-secondary" onClick={() => navigate(-1)}>根目录</Button>
        {parts.map((part, index) => (
          <Button key={`${part}-${index}`} variant="link" onClick={() => navigate(index)}>
            {part}
          </Button>
        ))}
      </Stack>
      <Stack direction="horizontal" gap={2} className="flex-wrap">
        <Button variant="primary" onClick={() => setAdding(true)}>新建文件/文件夹</Button>
        <input
          ref={inputRef}
          className="d-none"
          type="file"
          onChange={event => {
            const file = event.target.files?.[0]
            if (file) uploadMutation.mutate({ file, autounzip: false })
            event.target.value = ''
          }}
        />
        <Button disabled={uploadMutation.isPending} onClick={() => inputRef.current?.click()}>
          {uploadMutation.isPending && <Spinner animation="border" size="sm" className="me-1" />}
          上传文件
        </Button>
        <input
          ref={zipRef}
          className="d-none"
          type="file"
          accept=".zip"
          onChange={event => {
            const file = event.target.files?.[0]
            if (file) uploadMutation.mutate({ file, autounzip: true })
            event.target.value = ''
          }}
        />
        <Button disabled={uploadMutation.isPending} onClick={() => zipRef.current?.click()}>
          {uploadMutation.isPending && <Spinner animation="border" size="sm" className="me-1" />}
          上传压缩包（自动解压）
        </Button>
        {progress !== undefined && (
          <ProgressBar now={progress} label={`${progress}%`} style={{ width: '7rem', height: '1.5rem' }} />
        )}
      </Stack>
      {filesQuery.error ? (
        <Alert variant="danger">{filesQuery.error.message}</Alert>
      ) : (
        <DataTable<SystemFile>
          loading={filesQuery.isLoading}
          dataSource={filesQuery.data}
          rowKey="fileID"
          pagination={false}
          columns={[
            {
              title: '名称',
              dataIndex: 'fileName',
              render: (_, file) => file.checkDir ? (
                <Button variant="link" className="p-0" onClick={() => setPrefix(`${prefix}/${file.fileName}`.replaceAll('//', '/'))}>
                  {file.fileName}
                </Button>
              ) : file.fileName,
            },
            { title: '创建时间', dataIndex: 'createDate' },
            { title: '修改时间', dataIndex: 'lastModifyDate' },
            {
              title: '操作',
              width: 370,
              render: (_, file) => (
                <Stack direction="horizontal" gap={1} className="flex-wrap">
                  <Button size="sm" variant="outline-secondary" onClick={() => setRenaming(file)}>重命名</Button>
                  {!file.checkDir && (
                    <>
                      <DownloadButton path="api/system/file/download" params={{ prefix, fileName: file.fileName }} filename={file.fileName} />
                      <Button size="sm" variant="outline-secondary" onClick={() => setEditing(file.fileName)}>编辑</Button>
                    </>
                  )}
                  <Button size="sm" variant="outline-secondary" onClick={() => action.mutate({ kind: 'zip', file })}>压缩</Button>
                  {file.fileName.endsWith('.zip') && (
                    <Button size="sm" variant="outline-secondary" onClick={() => action.mutate({ kind: 'unzip', file })}>解压</Button>
                  )}
                  <ConfirmButton title="确认删除？" okText="删除" onConfirm={() => action.mutate({ kind: 'delete', file })}>
                    <Button size="sm" variant="outline-danger">删除</Button>
                  </ConfirmButton>
                </Stack>
              ),
            },
          ]}
        />
      )}
      {adding && <AddModal prefix={prefix} onClose={() => setAdding(false)} onSuccess={refresh} />}
      {renaming && <RenameModal prefix={prefix} file={renaming} onClose={() => setRenaming(undefined)} onSuccess={refresh} />}
      {editing && <FileEditor prefix={prefix} fileName={editing} onClose={() => setEditing(undefined)} />}
    </Stack>
  )
}
