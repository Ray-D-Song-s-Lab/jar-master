import { useMutation, useQuery } from '@tanstack/react-query'
import { Alert, App, Button, Input, Progress, Radio, Space, Table } from 'antd'
import { useRef, useState } from 'react'
import { useSearchParams } from 'react-router'
import { downloadFile } from '../../api/client.ts'
import { isLocalDevice } from '../../api/device-target.ts'
import { listProjects } from '../projects/api.ts'
import { listWars } from '../wars/api.ts'
import { exportDownloadUrl, exportProjects, importProjects } from './api.ts'

type ManageType = 'jar' | 'war'
interface ManageProject { projectID: string; projectName: string; serviceName: string; depolyRemark: string }

export function ManagePage() {
  const [searchParams, setSearchParams] = useSearchParams()
  const inputRef = useRef<HTMLInputElement>(null)
  const { message } = App.useApp()
  const type: ManageType = searchParams.get('type') === 'war' ? 'war' : 'jar'
  const [projectName, setProjectName] = useState('')
  const [filters, setFilters] = useState({ projectName: '', groupGuid: '', projectStatus: '' })
  const [selected, setSelected] = useState<React.Key[]>([])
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
      message.success('导出成功')
    },
    onError: error => message.error(error.message),
  })
  const importMutation = useMutation({
    mutationFn: (file: File) => importProjects(file, type, setProgress),
    onSuccess: () => { projectsQuery.refetch(); message.success('导入成功'); setProgress(undefined) },
    onError: error => { message.error(error.message); setProgress(undefined) },
  })
  const changeType = (value: ManageType) => {
    setSearchParams({ type: value })
    setSelected([])
  }
  const search = () => setFilters({ projectName, groupGuid: '', projectStatus: '' })

  return (
    <Space orientation="vertical" size="large" className="w-full">
      <div className="flex items-center justify-end gap-4">
        <Radio.Group value={type} onChange={event => changeType(event.target.value)} options={[{ label: 'Jar 项目', value: 'jar' }, { label: 'War 项目', value: 'war' }]} />
      </div>
      <Space wrap>
        <Input className="w-60" value={projectName} placeholder="项目名称" onChange={event => setProjectName(event.target.value)} onPressEnter={search} />
        <Button type="primary" onClick={search}>搜索</Button>
        <Button disabled={!selected.length} loading={exportMutation.isPending} onClick={() => exportMutation.mutate()}>导出配置</Button>
        <input ref={inputRef} className="hidden" type="file" accept=".xml" onChange={event => { const file = event.target.files?.[0]; if (file) importMutation.mutate(file); event.target.value = '' }} />
        <Button type="primary" loading={importMutation.isPending} onClick={() => inputRef.current?.click()}>导入配置</Button>
        {progress !== undefined && <Progress className="w-28" percent={progress} size="small" />}
      </Space>
      {projectsQuery.error ? <Alert type="error" message={projectsQuery.error.message} /> : (
        <Table<ManageProject>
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
    </Space>
  )
}