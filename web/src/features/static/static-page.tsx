import Editor from '@monaco-editor/react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Button, Card, Col, Form, Modal, ProgressBar, Row, Spinner, Stack } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { useRef, useState } from 'react'
import { post, upload } from '../../api/client.ts'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { DataTable } from '../shared/data-table.tsx'
import { DownloadButton } from '../shared/download-button.tsx'
import { useToast } from '../shared/use-toast.ts'
import { useDeployViewMode } from '../shared/use-deploy-view-mode.ts'
import { ViewModeToggle } from '../shared/view-mode-toggle.tsx'
import { getZipProgress } from '../files/system-api.ts'

interface FileInfo { fileName: string; fileID: string; checkDir: boolean; createDate: string; lastModifyDate: string }

const list = (prefix: string) => post<{ obj: FileInfo[] }>('api/static/file/list', { prefix }).then(data => data.obj)
const remove = (prefix: string, fileName: string) => post<void>('api/static/file/delete', { prefix, fileName })
const getFile = (prefix: string, fileName: string) => post<{ obj: string }>('api/static/file/detail', { prefix, fileName }).then(data => data.obj)
const saveFile = (prefix: string, fileName: string, fileContent: string) => post<void>('api/static/file/update', { prefix, fileName, fileContent })
const addFolder = (prefix: string, fileName: string) => post<void>('api/static/file/add', { prefix, fileName, type: 'dir' })
const zipFile = (prefix: string, fileName: string, zipGuid: string) => post<{ obj: string }>('api/static/file/zip', { prefix, fileName, zipGuid }).then(data => data.obj)
const unzipFile = (prefix: string, fileName: string) => post<void>('api/static/file/unzip', { prefix, fileName })

function Edit({ prefix, fileName, onClose }: { prefix: string; fileName: string; onClose: () => void }) {
  const query = useQuery({ queryKey: ['static-file', prefix, fileName], queryFn: () => getFile(prefix, fileName) })
  const [content, setContent] = useState<string>()
  const toast = useToast()
  const mutation = useMutation({
    mutationFn: () => saveFile(prefix, fileName, content ?? query.data ?? ''),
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
            language={fileName.endsWith('.html') ? 'html' : fileName.endsWith('.css') ? 'css' : 'plaintext'}
            theme="vs-dark"
            value={content ?? query.data}
            onChange={value => setContent(value ?? '')}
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

function NewFolderModal({ prefix, onClose, onSuccess }: { prefix: string; onClose: () => void; onSuccess: () => Promise<unknown> }) {
  const toast = useToast()
  const { register, handleSubmit, formState: { errors } } = useForm<{ fileName: string }>()
  const mutation = useMutation({
    mutationFn: ({ fileName }: { fileName: string }) => addFolder(prefix, fileName),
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
      <Form id="new-static-folder-form" onSubmit={handleSubmit(values => mutation.mutate(values))}>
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
          <Button type="submit" form="new-static-folder-form" variant="primary" disabled={mutation.isPending}>
            {mutation.isPending && <Spinner animation="border" size="sm" className="me-1" />}
            创建
          </Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}

export function StaticPage() {
  const input = useRef<HTMLInputElement>(null)
  const zipInput = useRef<HTMLInputElement>(null)
  const toast = useToast()
  const client = useQueryClient()
  const [prefix, setPrefix] = useState('')
  const [editing, setEditing] = useState<string>()
  const [newFolderOpen, setNewFolderOpen] = useState(false)
  const [progress, setProgress] = useState<number>()
  const [viewMode, setViewMode] = useDeployViewMode()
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
    <Stack gap={2} className="w-100">
      <div className="d-flex flex-wrap align-items-center justify-content-between gap-2 pb-2 border-bottom">
        <Stack direction="horizontal" gap={1} className="flex-wrap align-items-center">
          <Button size="sm" variant="outline-secondary" onClick={() => setPrefix('')}>根目录</Button>
          {parts.map((part, index) => (
            <span key={`${part}-${index}`} className="d-inline-flex align-items-center gap-1">
              <span className="text-secondary">/</span>
              <Button size="sm" variant="link" className="px-1 py-0 text-decoration-none" onClick={() => setPrefix(parts.slice(0, index + 1).join('/'))}>
                {part}
              </Button>
            </span>
          ))}
        </Stack>
        <Stack direction="horizontal" gap={2} className="flex-wrap align-items-center">
          <ViewModeToggle value={viewMode} onChange={setViewMode} />
          {progress !== undefined && (
            <ProgressBar now={progress} label={`${progress}%`} style={{ width: '7rem', height: '1.25rem' }} />
          )}
          <Button size="sm" variant="outline-secondary" onClick={() => setNewFolderOpen(true)}>
            <i className="bi bi-folder-plus me-1" />
            新建文件夹
          </Button>
          <input
            ref={input}
            className="d-none"
            type="file"
            onChange={event => {
              const file = event.target.files?.[0]
              if (file) uploadMutation.mutate({ file, autounzip: false })
              event.target.value = ''
            }}
          />
          <Button size="sm" variant="primary" disabled={uploadMutation.isPending} onClick={() => input.current?.click()}>
            {uploadMutation.isPending && <Spinner animation="border" size="sm" className="me-1" />}
            上传文件
          </Button>
          <input
            ref={zipInput}
            className="d-none"
            type="file"
            accept=".zip"
            onChange={event => {
              const file = event.target.files?.[0]
              if (file) uploadMutation.mutate({ file, autounzip: true })
              event.target.value = ''
            }}
          />
          <Button size="sm" variant="outline-primary" disabled={uploadMutation.isPending} onClick={() => zipInput.current?.click()}>
            {uploadMutation.isPending && <Spinner animation="border" size="sm" className="me-1" />}
            上传压缩包（自动解压）
          </Button>
        </Stack>
      </div>
      {query.error ? (
        <Alert variant="danger">{query.error.message}</Alert>
      ) : viewMode === 'card' ? (
        query.isLoading ? (
          <CenteredSpin variant="section" />
        ) : (query.data?.length ?? 0) === 0 ? (
          <div className="border rounded text-center text-secondary py-4">暂无文件</div>
        ) : (
          <Row className="g-2">
            {query.data?.map(file => (
              <Col key={file.fileID} sm={6} md={4} xl={3}>
                <Card className="h-100">
                  <Card.Header className="d-flex align-items-center justify-content-between gap-2">
                    {file.checkDir ? (
                      <Button
                        variant="link"
                        className="p-0 fw-semibold text-start text-truncate text-decoration-none d-inline-flex align-items-center gap-2"
                        onClick={() => setPrefix(`${prefix}/${file.fileName}`.replace(/^\//, ''))}
                      >
                        <i className="bi bi-folder-fill text-warning" />
                        <span className="text-truncate">{file.fileName}</span>
                      </Button>
                    ) : (
                      <span className="fw-semibold text-truncate d-inline-flex align-items-center gap-2">
                        <i className="bi bi-file-earmark-code text-primary" />
                        <span className="text-truncate">{file.fileName}</span>
                      </span>
                    )}
                  </Card.Header>
                  <Card.Body className="d-flex flex-column justify-content-between gap-2">
                    <div className="text-secondary jm-mono tabular-nums" style={{ fontSize: '0.72rem' }}>
                      <div>修改：{file.lastModifyDate}</div>
                      <div>创建：{file.createDate}</div>
                    </div>
                    <Stack direction="horizontal" gap={1} className="pt-2 border-top flex-wrap">
                      {!file.checkDir && (
                        <>
                          <Button size="sm" variant="outline-secondary" onClick={() => setEditing(file.fileName)}>编辑</Button>
                          <DownloadButton path="api/static/file/download" params={{ prefix, fileName: file.fileName }} filename={file.fileName} />
                        </>
                      )}
                      <Button size="sm" variant="outline-secondary" onClick={() => actionMutation.mutate({ kind: 'zip', file })}>压缩</Button>
                      {file.fileName.endsWith('.zip') && (
                        <Button size="sm" variant="outline-secondary" onClick={() => actionMutation.mutate({ kind: 'unzip', file })}>解压</Button>
                      )}
                      <ConfirmButton title="确认删除？" okText="删除" onConfirm={() => actionMutation.mutate({ kind: 'delete', file })}>
                        <Button size="sm" variant="outline-danger">删除</Button>
                      </ConfirmButton>
                    </Stack>
                  </Card.Body>
                </Card>
              </Col>
            ))}
          </Row>
        )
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
              width: 360,
              render: (_, file) => (
                <Stack direction="horizontal" gap={1} className="flex-wrap">
                  {!file.checkDir && (
                    <>
                      <Button size="sm" variant="outline-secondary" onClick={() => setEditing(file.fileName)}>编辑</Button>
                      <DownloadButton path="api/static/file/download" params={{ prefix, fileName: file.fileName }} filename={file.fileName} />
                    </>
                  )}
                  <Button size="sm" variant="outline-secondary" onClick={() => actionMutation.mutate({ kind: 'zip', file })}>压缩</Button>
                  {file.fileName.endsWith('.zip') && (
                    <Button size="sm" variant="outline-secondary" onClick={() => actionMutation.mutate({ kind: 'unzip', file })}>解压</Button>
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
      {editing && <Edit prefix={prefix} fileName={editing} onClose={() => setEditing(undefined)} />}
      {newFolderOpen && <NewFolderModal prefix={prefix} onClose={() => setNewFolderOpen(false)} onSuccess={refresh} />}
    </Stack>
  )
}
