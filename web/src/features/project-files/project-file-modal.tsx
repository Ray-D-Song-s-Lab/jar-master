import Editor from '@monaco-editor/react'
import { useQuery } from '@tanstack/react-query'
import { Alert, Button, Modal, Stack } from 'react-bootstrap'
import { useState } from 'react'
import { post } from '../../api/client.ts'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { DataTable } from '../shared/data-table.tsx'
import { DownloadButton } from '../shared/download-button.tsx'

interface FileInfo { fileName: string; fileID: string; checkDir: boolean; createDate: string; lastModifyDate: string }
const list = (projectID: string, prefix: string) => post<{ obj: FileInfo[] }>('api/pfmanage/list', { projectID, prefix }).then(data => data.obj)
const detail = (projectID: string, prefix: string, fileName: string) => post<{ obj: string }>('api/pfmanage/detail', { projectID, prefix, fileName }).then(data => data.obj)
const language = (name: string) => name.endsWith('.js') ? 'javascript' : name.endsWith('.css') ? 'css' : name.endsWith('.html') ? 'html' : 'plaintext'

function Preview({ projectID, prefix, fileName, onClose }: { projectID: string; prefix: string; fileName: string; onClose: () => void }) {
  const query = useQuery({ queryKey: ['project-file', projectID, prefix, fileName], queryFn: () => detail(projectID, prefix, fileName) })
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

export function ProjectFileModal({ projectID, onClose }: { projectID: string; onClose: () => void }) {
  const [prefix, setPrefix] = useState('')
  const [preview, setPreview] = useState<string>()
  const query = useQuery({ queryKey: ['project-files', projectID, prefix], queryFn: () => list(projectID, prefix) })
  const parts = prefix.split('/').filter(Boolean)
  const up = (index: number) => setPrefix(index < 0 ? '' : parts.slice(0, index + 1).join('/'))

  return (
    <>
      <Modal show onHide={onClose} size="xl">
        <Modal.Header closeButton><Modal.Title>项目文件</Modal.Title></Modal.Header>
        <Modal.Body>
          <Stack direction="horizontal" gap={2} className="mb-3 flex-wrap">
            <Button variant="outline-secondary" onClick={() => up(-1)}>根目录</Button>
            {parts.map((part, index) => (
              <Button key={`${part}-${index}`} variant="link" className="p-0" onClick={() => up(index)}>{part}</Button>
            ))}
          </Stack>
          {query.error ? <Alert variant="danger">{query.error.message}</Alert> : (
            <DataTable<FileInfo>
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
                  width: 160,
                  render: (_, file) => !file.checkDir && (
                    <Stack direction="horizontal" gap={2}>
                      <Button size="sm" variant="outline-primary" onClick={() => setPreview(file.fileName)}>查看</Button>
                      <DownloadButton path="api/pfmanage/download" params={{ projectID, prefix, fileName: file.fileName }} filename={file.fileName} variant="danger" />
                    </Stack>
                  ),
                },
              ]}
            />
          )}
        </Modal.Body>
      </Modal>
      {preview && <Preview projectID={projectID} prefix={prefix} fileName={preview} onClose={() => setPreview(undefined)} />}
    </>
  )
}
