import { useMutation, useQuery } from '@tanstack/react-query'
import { Alert, Button, Form, ProgressBar, Stack } from 'react-bootstrap'
import { useRef, useState } from 'react'
import { useSearchParams } from 'react-router'
import { downloadFile } from '../../api/client.ts'
import { isLocalDevice } from '../../api/device-target.ts'
import { DataTable } from '../shared/data-table.tsx'
import { useToast } from '../shared/use-toast.ts'
import { listProjects } from '../projects/api.ts'
import { listWars } from '../wars/api.ts'
import { exportDownloadUrl, exportProjects, importProjects } from './api.ts'

type ManageType = 'jar' | 'war'
interface ManageProject { projectID: string; projectName: string; serviceName: string; depolyRemark: string }

export function ManagePage() {
  const [searchParams, setSearchParams] = useSearchParams()
  const inputRef = useRef<HTMLInputElement>(null)
  const toast = useToast()
  const type: ManageType = searchParams.get('type') === 'war' ? 'war' : 'jar'
  const [projectName, setProjectName] = useState('')
  const [filters, setFilters] = useState({ projectName: '', groupGuid: '', projectStatus: '' })
  const [selected, setSelected] = useState<string[]>([])
  const [progress, setProgress] = useState<number>()
  const projectsQuery = useQuery<ManageProject[]>({
    queryKey: ['manage-projects', type, filters],
    queryFn: async () => (type === 'jar' ? await listProjects(filters) : await listWars(filters)).map(project => ({
      projectID: project.projectID,
      projectName: project.projectName,
      serviceName: project.serviceName,
      depolyRemark: project.depolyRemark,
    })),
  })
  const exportMutation = useMutation({
    mutationFn: () => exportProjects(selected.join(';'), type),
    onSuccess: async data => {
      if (isLocalDevice()) {
        window.open(exportDownloadUrl(data.fileid), '_blank', 'noopener')
      } else {
        await downloadFile('api/manage/read', { fileid: data.fileid }, `export-${data.fileid}.zip`)
      }
      toast.success('导出成功')
    },
    onError: error => toast.error(error.message),
  })
  const importMutation = useMutation({
    mutationFn: (file: File) => importProjects(file, type, setProgress),
    onSuccess: () => { projectsQuery.refetch(); toast.success('导入成功'); setProgress(undefined) },
    onError: error => { toast.error(error.message); setProgress(undefined) },
  })
  const changeType = (value: ManageType) => {
    setSearchParams({ type: value })
    setSelected([])
  }
  const search = () => setFilters({ projectName, groupGuid: '', projectStatus: '' })

  return (
    <Stack gap={4} className="w-100">
      <div className="d-flex justify-content-end">
        <Stack direction="horizontal" gap={3}>
          <Form.Check inline type="radio" label="Jar 项目" name="manage-type" checked={type === 'jar'} onChange={() => changeType('jar')} />
          <Form.Check inline type="radio" label="War 项目" name="manage-type" checked={type === 'war'} onChange={() => changeType('war')} />
        </Stack>
      </div>
      <Stack direction="horizontal" gap={2} className="flex-wrap align-items-center">
        <Form.Control style={{ width: 240 }} value={projectName} placeholder="项目名称" onChange={event => setProjectName(event.target.value)} onKeyDown={event => event.key === 'Enter' && search()} />
        <Button variant="primary" onClick={search}>搜索</Button>
        <Button disabled={!selected.length || exportMutation.isPending} onClick={() => exportMutation.mutate()}>导出配置</Button>
        <input ref={inputRef} className="d-none" type="file" accept=".xml" onChange={event => { const file = event.target.files?.[0]; if (file) importMutation.mutate(file); event.target.value = '' }} />
        <Button variant="primary" disabled={importMutation.isPending} onClick={() => inputRef.current?.click()}>导入配置</Button>
        {progress !== undefined && <ProgressBar now={progress} style={{ width: 112 }} />}
      </Stack>
      {projectsQuery.error ? <Alert variant="danger">{projectsQuery.error.message}</Alert> : (
        <DataTable<ManageProject>
          loading={projectsQuery.isLoading}
          dataSource={projectsQuery.data}
          rowKey="projectID"
          rowSelection={{ selectedRowKeys: selected, onChange: setSelected }}
          pagination={false}
          columns={[
            { title: '项目名称', dataIndex: 'projectName' },
            { title: '服务名称', dataIndex: 'serviceName' },
            { title: '备注', dataIndex: 'depolyRemark' },
          ]}
        />
      )}
    </Stack>
  )
}
