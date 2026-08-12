import Editor from '@monaco-editor/react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Button, Modal, ProgressBar, Spinner, Stack } from 'react-bootstrap'
import { useRef, useState } from 'react'
import { post, upload } from '../../api/client.ts'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { DataTable } from '../shared/data-table.tsx'
import { DownloadButton } from '../shared/download-button.tsx'
import { useToast } from '../shared/use-toast.ts'
import { getZipProgress } from '../files/system-api.ts'

interface FileInfo { fileName: string; fileID: string; checkDir: boolean; createDate: string; lastModifyDate: string }

const list = (prefix: string) => post<{ obj: FileInfo[] }>('api/nginx/file/list', { prefix }).then(data => data.obj)
const detail = (prefix: string, fileName: string) => post<{ obj: string }>('api/nginx/file/detail', { prefix, fileName }).then(data => data.obj)
const save = (prefix: string, fileName: string, fileContent: string) => post<void>('api/nginx/file/update', { prefix, fileName, fileContent })
const remove = (prefix: string, fileName: string) => post<void>('api/nginx/file/delete', { prefix, fileName })
const zip = (prefix: string, fileName: string, zipGuid: string) => post<{ obj: string }>('api/nginx/file/zip', { prefix, fileName, zipGuid }).then(data => data.obj)
const unzip = (prefix: string, fileName: string) => post<void>('api/nginx/file/unzip', { prefix, fileName })
const send = (prefix: string, file: File, onProgress: (percent: number) => void) => {
  const form = new FormData()
  form.append('prefix', prefix)
  form.append('file', file)
  return upload<void>('api/nginx/file/upload', form, onProgress)
}

const language = (name: string) => name.endsWith('.html') ? 'html' : name.endsWith('.css') ? 'css' : name.endsWith('.js') ? 'javascript' : 'plaintext'

function FileEditor({ prefix, fileName, onClose }: { prefix: string; fileName: string; onClose: () => void }) {
  const query = useQuery({ queryKey: ['nginx-file', prefix, fileName], queryFn: () => detail(prefix, fileName) })
  const [content, setContent] = useState<string>()
  const toast = useToast()
  const mutation = useMutation({
    mutationFn: () => save(prefix, fileName, content ?? query.data ?? ''),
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

export function NginxFiles() {
  const input = useRef<HTMLInputElement>(null)
  const toast = useToast()
  const client = useQueryClient()
  const [prefix, setPrefix] = useState('')
  const [editing, setEditing] = useState<string>()
  const [progress, setProgress] = useState<number>()
  const query = useQuery({ queryKey: ['nginx-files', prefix], queryFn: () => list(prefix) })
  const refresh = () => client.invalidateQueries({ queryKey: ['nginx-files', prefix] })

  const uploadMutation = useMutation({
    mutationFn: (file: File) => send(prefix, file, setProgress),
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
        const guid = await zip(prefix, file.fileName, crypto.randomUUID())
        setProgress(0)
        let percent = 0
        while (percent < 100) {
          await new Promise(resolve => window.setTimeout(resolve, 500))
          percent = await getZipProgress(guid)
          setProgress(percent)
        }
        setProgress(undefined)
      } else await unzip(prefix, file.fileName)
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
        <Button variant="outline-secondary" onClick={() => setPrefix('')}>站点根目录</Button>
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
                      <DownloadButton path="api/nginx/file/download" params={{ prefix, fileName: file.fileName }} filename={file.fileName} />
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
      {editing && <FileEditor prefix={prefix} fileName={editing} onClose={() => setEditing(undefined)} />}
    </Stack>
  )
}
