import Editor from '@monaco-editor/react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Button, Modal, ProgressBar, Spinner, Stack } from 'react-bootstrap'
import { useRef, useState } from 'react'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { DataTable } from '../shared/data-table.tsx'
import { DownloadButton } from '../shared/download-button.tsx'
import { useToast } from '../shared/use-toast.ts'
import {
  deleteProjectFile,
  getProjectFile,
  listProjectFiles,
  projectFileDownloadParams,
  projectFileDownloadPath,
  uploadProjectFile,
} from './api.ts'
import type { ProjectFile, ProjectFileScope } from './api.ts'

const language = (name: string) => name.endsWith('.js') ? 'javascript' : name.endsWith('.css') ? 'css' : name.endsWith('.html') ? 'html' : 'plaintext'

function Preview({ projectID, prefix, fileName, scope, onClose }: { projectID: string; prefix: string; fileName: string; scope: ProjectFileScope; onClose: () => void }) {
  const query = useQuery({ queryKey: ['project-file', scope, projectID, prefix, fileName], queryFn: () => getProjectFile(projectID, prefix, fileName, scope) })
  return (
    <Modal show onHide={onClose} size="xl">
      <Modal.Header closeButton><Modal.Title>{fileName}</Modal.Title></Modal.Header>
      <Modal.Body>
        {query.isLoading ? <CenteredSpin variant="modal" /> : query.error ? <Alert variant="danger">{query.error.message}</Alert> : (
          <Editor height="65vh" language={language(fileName)} theme="vs-dark" value={query.data} options={{ readOnly: true, minimap: { enabled: false }, wordWrap: 'on' }} />
        )}
      </Modal.Body>
      <Modal.Footer><Button onClick={onClose}>关闭</Button></Modal.Footer>
    </Modal>
  )
}

export function ProjectFileModal({ projectID, scope = 'project', title = '项目文件', onClose }: { projectID: string; scope?: ProjectFileScope; title?: string; onClose: () => void }) {
  const inputRef = useRef<HTMLInputElement>(null)
  const toast = useToast()
  const queryClient = useQueryClient()
  const [prefix, setPrefix] = useState('')
  const [preview, setPreview] = useState<string>()
  const [progress, setProgress] = useState<number>()
  const query = useQuery({ queryKey: ['project-files', scope, projectID, prefix], queryFn: () => listProjectFiles(projectID, prefix, scope) })
  const uploadMutation = useMutation({
    mutationFn: (file: File) => uploadProjectFile(projectID, prefix, file, setProgress, scope),
    onSuccess: async result => {
      await queryClient.invalidateQueries({ queryKey: ['project-files', scope, projectID, prefix] })
      toast.success(result.overwritten ? '上传成功，已覆盖同名文件' : '上传成功')
      setProgress(undefined)
    },
    onError: error => {
      toast.error(error.message)
      setProgress(undefined)
    },
  })
  const deleteMutation = useMutation({
    mutationFn: ({ prefix: targetPrefix, fileName }: { prefix: string; fileName: string }) => deleteProjectFile(projectID, targetPrefix, fileName, scope),
    onSuccess: async (_, variables) => {
      await queryClient.invalidateQueries({ queryKey: ['project-files', scope, projectID, variables.prefix] })
      toast.success('删除成功')
    },
    onError: error => toast.error(error.message),
  })
  const parts = prefix.split('/').filter(Boolean)
  const up = (index: number) => setPrefix(index < 0 ? '' : parts.slice(0, index + 1).join('/'))

  return (
    <>
      <Modal show onHide={onClose} size="xl">
        <Modal.Header closeButton><Modal.Title>{title}</Modal.Title></Modal.Header>
        <Modal.Body>
          <Stack direction="horizontal" gap={2} className="mb-3 flex-wrap align-items-center">
            <Button variant="outline-secondary" onClick={() => up(-1)}>根目录</Button>
            {parts.map((part, index) => (
              <Button key={`${part}-${index}`} variant="link" className="p-0" onClick={() => up(index)}>{part}</Button>
            ))}
            <input
              ref={inputRef}
              className="d-none"
              type="file"
              onChange={event => {
                const file = event.target.files?.[0]
                if (file) uploadMutation.mutate(file)
                event.target.value = ''
              }}
            />
            <Button variant="primary" disabled={uploadMutation.isPending} onClick={() => inputRef.current?.click()}>
              {uploadMutation.isPending && <Spinner animation="border" size="sm" className="me-1" />}
              上传文件
            </Button>
            {progress !== undefined && <ProgressBar now={progress} label={`${progress}%`} style={{ width: '7rem' }} />}
          </Stack>
          {query.error ? <Alert variant="danger">{query.error.message}</Alert> : (
            <DataTable<ProjectFile>
              loading={query.isLoading}
              dataSource={query.data}
              rowKey="fileID"
              pagination={false}
              columns={[
                {
                  title: '名称',
                  dataIndex: 'fileName',
                  render: (_, file) => file.checkDir
                    ? <Button variant="link" className="p-0" onClick={() => setPrefix(`${prefix}/${file.fileName}`.replace(/^\//, ''))}>{file.fileName}</Button>
                    : file.fileName,
                },
                { title: '创建时间', dataIndex: 'createDate' },
                { title: '修改时间', dataIndex: 'lastModifyDate' },
                {
                  title: '操作',
                  width: 260,
                  render: (_, file) => (
                    <Stack direction="horizontal" gap={2}>
                      {!file.checkDir && (
                        <>
                          <Button size="sm" variant="outline-primary" onClick={() => setPreview(file.fileName)}>查看</Button>
                          <DownloadButton path={projectFileDownloadPath(scope)} params={projectFileDownloadParams(projectID, prefix, file.fileName, scope)} filename={file.fileName} variant="danger" />
                        </>
                      )}
                      <ConfirmButton
                        title={file.checkDir ? `确认删除目录“${file.fileName}”及其全部内容？` : `确认删除文件“${file.fileName}”？`}
                        okText="删除"
                        onConfirm={() => deleteMutation.mutate({ prefix, fileName: file.fileName })}
                      >
                        <Button size="sm" variant="outline-danger" disabled={deleteMutation.isPending && deleteMutation.variables?.fileName === file.fileName}>删除</Button>
                      </ConfirmButton>
                    </Stack>
                  ),
                },
              ]}
            />
          )}
        </Modal.Body>
      </Modal>
      {preview && <Preview projectID={projectID} prefix={prefix} fileName={preview} scope={scope} onClose={() => setPreview(undefined)} />}
    </>
  )
}
