import Editor from '@monaco-editor/react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Button, Modal, ProgressBar, Stack } from 'react-bootstrap'
import { useRef, useState } from 'react'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { DataTable } from '../shared/data-table.tsx'
import { DownloadButton } from '../shared/download-button.tsx'
import { useToast } from '../shared/use-toast.ts'
import { deleteConfigFile, getConfigFile, listConfigFiles, saveConfigFile, uploadConfigFile } from './api.ts'
import type { ConfigFile } from './api.ts'

const languageFor = (fileName: string) => fileName.endsWith('.yml') || fileName.endsWith('.yaml') ? 'yaml' : fileName.endsWith('.xml') ? 'xml' : fileName.endsWith('.properties') ? 'ini' : 'plaintext'

function ConfigEditor({ projectID, fileName, onClose }: { projectID: string; fileName: string; onClose: () => void }) {
  const fileQuery = useQuery({ queryKey: ['config', projectID, fileName], queryFn: () => getConfigFile(projectID, fileName) })
  const [content, setContent] = useState<string>()
  const toast = useToast()
  const queryClient = useQueryClient()
  const mutation = useMutation({
    mutationFn: () => saveConfigFile(projectID, fileName, content ?? fileQuery.data ?? ''),
    onSuccess: async () => { await queryClient.invalidateQueries({ queryKey: ['configs', projectID] }); toast.success('保存成功'); onClose() },
    onError: error => toast.error(error.message),
  })

  return (
    <Modal show onHide={onClose} size="xl">
      <Modal.Header closeButton><Modal.Title>{`编辑配置文件：${fileName}`}</Modal.Title></Modal.Header>
      <Modal.Body>
        {fileQuery.isLoading ? <CenteredSpin variant="modal" /> : fileQuery.error ? <Alert variant="danger">{fileQuery.error.message}</Alert> : (
          <Editor height="65vh" language={languageFor(fileName)} theme="vs-dark" value={content ?? fileQuery.data} onChange={value => setContent(value ?? '')} options={{ minimap: { enabled: false }, wordWrap: 'on', fontSize: 15 }} />
        )}
      </Modal.Body>
      <Modal.Footer>
        <Button variant="secondary" onClick={onClose}>取消</Button>
        <Button variant="primary" disabled={mutation.isPending} onClick={() => mutation.mutate()}>保存</Button>
      </Modal.Footer>
    </Modal>
  )
}

export function ConfigModal({ projectID, onClose }: { projectID: string; onClose: () => void }) {
  const inputRef = useRef<HTMLInputElement>(null)
  const toast = useToast()
  const queryClient = useQueryClient()
  const [editingFile, setEditingFile] = useState<string>()
  const [progress, setProgress] = useState<number>()
  const listQuery = useQuery({ queryKey: ['configs', projectID], queryFn: () => listConfigFiles(projectID) })
  const uploadMutation = useMutation({
    mutationFn: (file: File) => uploadConfigFile(projectID, file, setProgress),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['configs', projectID] })
      await queryClient.invalidateQueries({ queryKey: ['projects'] })
      await queryClient.invalidateQueries({ queryKey: ['wars'] })
      toast.success('上传成功')
      setProgress(undefined)
    },
    onError: error => { toast.error(error.message); setProgress(undefined) },
  })
  const deleteMutation = useMutation({
    mutationFn: (fileName: string) => deleteConfigFile(projectID, fileName),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['configs', projectID] })
      await queryClient.invalidateQueries({ queryKey: ['projects'] })
      await queryClient.invalidateQueries({ queryKey: ['wars'] })
      toast.success('删除成功')
    },
    onError: error => toast.error(error.message),
  })

  return (
    <>
      <Modal show onHide={onClose} size="xl">
        <Modal.Header closeButton><Modal.Title>配置文件管理</Modal.Title></Modal.Header>
        <Modal.Body>
          <Stack direction="horizontal" gap={2} className="mb-3 align-items-center">
            <input ref={inputRef} className="d-none" type="file" accept={listQuery.data?.fileExt} onChange={event => { const file = event.target.files?.[0]; if (file) uploadMutation.mutate(file); event.target.value = '' }} />
            <Button variant="primary" disabled={uploadMutation.isPending} onClick={() => inputRef.current?.click()}>上传配置文件</Button>
            {progress !== undefined && <ProgressBar now={progress} style={{ width: 112 }} />}
          </Stack>
          {listQuery.isLoading ? <CenteredSpin variant="section" /> : listQuery.error ? <Alert variant="danger">{listQuery.error.message}</Alert> : (
            <DataTable<ConfigFile>
              dataSource={listQuery.data?.obj}
              rowKey="fileID"
              pagination={false}
              columns={[
                { title: '文件名称', dataIndex: 'fileName' },
                { title: '创建时间', dataIndex: 'createDate', width: 180 },
                { title: '修改时间', dataIndex: 'lastModifyDate', width: 180 },
                {
                  title: '操作',
                  width: 220,
                  align: 'center',
                  render: (_, file) => (
                    <Stack direction="horizontal" gap={2} className="justify-content-center">
                      <DownloadButton path="api/config/download" params={{ projectID, fileName: file.fileName }} filename={file.fileName} />
                      <Button size="sm" variant="outline-primary" onClick={() => setEditingFile(file.fileName)}>编辑</Button>
                      <ConfirmButton title="确认删除此配置文件？" okText="删除" onConfirm={() => deleteMutation.mutate(file.fileName)}>
                        <Button variant="danger" size="sm" disabled={deleteMutation.isPending && deleteMutation.variables === file.fileName}>删除</Button>
                      </ConfirmButton>
                    </Stack>
                  ),
                },
              ]}
            />
          )}
        </Modal.Body>
      </Modal>
      {editingFile && <ConfigEditor projectID={projectID} fileName={editingFile} onClose={() => setEditingFile(undefined)} />}
    </>
  )
}
