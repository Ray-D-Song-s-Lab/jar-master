import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Card, Descriptions, Form, Input, InputNumber, Modal, Popconfirm, Select, Space, Tag } from 'antd'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { useState } from 'react'
import { useNavigate } from 'react-router'
import { CommandModal } from '../commands/command-modal.tsx'
import { ConfigModal } from '../configs/config-modal.tsx'
import { DeploymentActions } from '../deployment/deployment-actions.tsx'
import { listGroups } from '../groups/api.ts'
import { ProjectFileModal } from '../project-files/project-file-modal.tsx'
import { ProjectInfoModal } from '../projects/project-info-modal.tsx'
import { listServices } from '../services/api.ts'
import { ServiceAddressLink } from '../shared/service-address.tsx'
import { VersionModal } from '../versions/version-modal.tsx'
import { deleteWar, listWars, saveWar } from './api.ts'
import type { WarProject, WarSummary } from './api.ts'

type WarForm = Omit<WarProject, 'projectID' | 'groupGuid' | 'dependService' | 'sortNum' | 'initMemorySize' | 'maxMemorySize'> & { groupGuid: string[]; dependService: string[]; sortNum: number; initMemorySize: number; maxMemorySize: number }
const split = (value: string) => value ? value.split('|').filter(Boolean) : []
const defaults: WarForm = { projectName: '', serviceName: '', jarPackagePath: '', depolyPort: '', depolyBeforeParam: '', depolyAfterParam: '', createDate: '', lastDepolyDate: '', depolyRemark: '', depolyType: 'war', sortNum: 0, groupGuid: [], dependService: [], javaHome: '', initMemorySize: 512, maxMemorySize: 1024, contextPath: '/', warPort: '', skipScan: '' }

function WarModal({ project, onClose }: { project: WarProject | null; onClose: () => void }) {
  const [form] = Form.useForm<WarForm>()
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const groupsQuery = useQuery({ queryKey: ['groups'], queryFn: listGroups })
  const servicesQuery = useQuery({ queryKey: ['services', 'all'], queryFn: () => listServices('', 1, 500).then(data => data.rows) })
  const mutation = useMutation({
    mutationFn: (values: WarForm) => saveWar({
      ...values,
      projectID: project?.projectID ?? '',
      depolyType: 'war',
      sortNum: String(values.sortNum),
      initMemorySize: String(values.initMemorySize),
      maxMemorySize: String(values.maxMemorySize),
      groupGuid: values.groupGuid.join('|'),
      dependService: values.dependService.join('|'),
    }),
    onSuccess: async () => { await queryClient.invalidateQueries({ queryKey: ['wars'] }); message.success('保存成功'); onClose() },
  })
  const initial: WarForm = project ? { ...project, groupGuid: split(project.groupGuid), dependService: split(project.dependService), sortNum: Number(project.sortNum), initMemorySize: Number(project.initMemorySize), maxMemorySize: Number(project.maxMemorySize) } : defaults
  return (
    <Modal destroyOnHidden width={820} open title={project ? '修改项目' : '新增项目'} okText="保存" confirmLoading={mutation.isPending} onCancel={onClose} onOk={() => form.validateFields().then(values => mutation.mutate(values))}>
      {groupsQuery.isLoading || servicesQuery.isLoading ? <CenteredSpin variant="modal" /> : (
        <Form form={form} layout="vertical" initialValues={initial}>
          <div className="grid gap-x-4 sm:grid-cols-2">
            <Form.Item label="所属分类" name="groupGuid"><Select mode="multiple" options={groupsQuery.data?.map(group => ({ value: group.groupID, label: group.groupName }))} /></Form.Item>
            <Form.Item label="项目名称" name="projectName" rules={[{ required: true, message: '请输入项目名称' }]}><Input autoFocus /></Form.Item>
            <Form.Item label="服务名称" name="serviceName" rules={[{ required: true, message: '请输入服务名称' }]}><Input disabled={Boolean(project)} /></Form.Item>
            <Form.Item label="端口号" name="warPort" rules={[{ required: true, pattern: /^\d+$/, message: '请输入端口号' }]}><Input inputMode="numeric" /></Form.Item>
            <Form.Item label="排序" name="sortNum" rules={[{ required: true }]}><InputNumber className="w-full" precision={0} /></Form.Item>
            <Form.Item label="映射路由" name="contextPath" rules={[{ required: true }]}><Input /></Form.Item>
            <Form.Item label="初始内存（MB）" name="initMemorySize" rules={[{ required: true }]}><InputNumber className="w-full" min={1} /></Form.Item>
            <Form.Item label="最大内存（MB）" name="maxMemorySize" rules={[{ required: true }]}><InputNumber className="w-full" min={1} /></Form.Item>
          </div>
          <Form.Item label="JDK 路径" name="javaHome"><Input /></Form.Item>
          <Form.Item label="跳过扫描" name="skipScan"><Input /></Form.Item>
          <Form.Item label="服务依赖" name="dependService"><Select mode="multiple" options={servicesQuery.data?.map(service => ({ value: service.serviceName, label: service.serviceName }))} /></Form.Item>
          <Form.Item label="部署备注" name="depolyRemark"><Input.TextArea rows={3} /></Form.Item>
        </Form>
      )}
      {mutation.error && <Alert className="mt-4" type="error" message={mutation.error.message} />}
    </Modal>
  )
}

const statusColor: Record<string, string> = { 未上传: 'default', 未安装: 'warning', 已停止: 'error', 运行中: 'success', 启动中: 'processing', 停止中: 'processing' }

export function WarPage() {
  const navigate = useNavigate()
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const groupsQuery = useQuery({ queryKey: ['groups'], queryFn: listGroups })
  const [name, setName] = useState('')
  const [groups, setGroups] = useState<string[]>([])
  const [status, setStatus] = useState('')
  const [filters, setFilters] = useState({ projectName: '', groupGuid: '', projectStatus: '' })
  const [editing, setEditing] = useState<WarProject | null | undefined>()
  const warsQuery = useQuery({ queryKey: ['wars', filters], queryFn: () => listWars(filters) })
  const deleteMutation = useMutation({
    mutationFn: deleteWar,
    onSuccess: async () => { await queryClient.invalidateQueries({ queryKey: ['wars'] }); message.success('删除成功') },
    onError: error => message.error(error.message),
  })
  const search = () => setFilters({ projectName: name, groupGuid: groups.join('|'), projectStatus: status })
  return (
    <Space orientation="vertical" size="large" className="w-full">
      <div className="flex flex-wrap items-center justify-end gap-4">
        <Space wrap>
          <Button onClick={() => navigate('/console/groups')}>分类配置</Button>
          <Button onClick={() => navigate('/console/manage?type=war')}>导入导出</Button>
          <Button type="primary" onClick={() => setEditing(null)}>新增项目</Button>
        </Space>
      </div>
      <div className="flex flex-wrap gap-2">
        <Input className="w-52" value={name} placeholder="项目名称" onChange={event => setName(event.target.value)} onPressEnter={search} />
        <Select className="min-w-52" mode="multiple" value={groups} placeholder="所属分类" options={groupsQuery.data?.map(group => ({ value: group.groupID, label: group.groupName }))} onChange={setGroups} />
        <Select className="w-32" allowClear value={status || undefined} placeholder="项目状态" options={['未上传', '未安装', '已停止', '运行中', '启动中', '停止中'].map(value => ({ value }))} onChange={value => setStatus(value ?? '')} />
        <Button type="primary" onClick={search}>搜索</Button>
      </div>
      {warsQuery.isLoading ? <CenteredSpin variant="section" /> : warsQuery.error ? <Alert type="error" message={warsQuery.error.message} /> : (
        <div className="grid gap-4 xl:grid-cols-2">
          {warsQuery.data?.map(project => (
            <WarCard key={project.projectID} project={project} deleting={deleteMutation.isPending && deleteMutation.variables === project.projectID} onEdit={() => setEditing(project)} onDelete={() => deleteMutation.mutate(project.projectID)} />
          ))}
        </div>
      )}
      {editing !== undefined && <WarModal project={editing} onClose={() => setEditing(undefined)} />}
    </Space>
  )
}

function WarCard({ project, deleting, onEdit, onDelete }: { project: WarSummary; deleting: boolean; onEdit: () => void; onDelete: () => void }) {
  const [commands, setCommands] = useState(false)
  const [configs, setConfigs] = useState(false)
  const [versions, setVersions] = useState(false)
  const [filesOpen, setFilesOpen] = useState(false)
  const [infoOpen, setInfoOpen] = useState(false)
  const transitional = project.projectStatus === '启动中' || project.projectStatus === '停止中'
  return (
    <Card title={project.projectName} extra={<Tag color={statusColor[project.projectStatus]}>{project.projectStatus}</Tag>}>
      <Descriptions size="small" column={2} items={[
        { key: 'service', label: '服务名称', children: project.serviceName },
        { key: 'port', label: '端口', children: project.warPort },
        { key: 'address', label: '服务地址', children: project.warPort ? <ServiceAddressLink port={project.warPort} /> : '-' },
        { key: 'jdk', label: 'JDK 路径', children: project.javaHome || '-' },
        { key: 'route', label: '映射路由', children: project.contextPath },
        { key: 'memory', label: '内存', children: `${project.initMemorySize}/${project.maxMemorySize} MB` },
        { key: 'group', label: '分类', children: project.groupName || '-' },
        { key: 'date', label: '部署时间', children: project.lastDepolyDate || '-' },
        { key: 'remark', label: '部署备注', span: 2, children: project.depolyRemark || '-' },
      ]} />
      {!transitional && (project.projectStatus === '未上传' || project.projectStatus === '未安装') && (
        <Space className="mt-4">
          <Button onClick={onEdit}>编辑</Button>
          <Popconfirm title="确认删除此项目？" okText="删除" cancelText="取消" onConfirm={onDelete}><Button danger loading={deleting}>删除</Button></Popconfirm>
        </Space>
      )}
      {!transitional && !['未上传', '未安装'].includes(project.projectStatus) && (
        <Space className="mt-4"><Button onClick={() => setInfoOpen(true)}>修改信息</Button></Space>
      )}
      <DeploymentActions project={project} />
      <div>
        <Button className="mt-4" onClick={() => setCommands(true)}>项目脚本（{project.commandCount}）</Button>
        <Button className="ml-2 mt-4" onClick={() => setConfigs(true)}>配置文件（{project.configFileCount}）</Button>
        <Button className="ml-2 mt-4" onClick={() => setFilesOpen(true)}>项目文件</Button>
        {(project.projectStatus === '未安装' || project.projectStatus === '已停止') && <Button className="ml-2 mt-4" onClick={() => setVersions(true)}>版本管理</Button>}
      </div>
      {commands && <CommandModal projectID={project.projectID} onClose={() => setCommands(false)} />}
      {configs && <ConfigModal projectID={project.projectID} onClose={() => setConfigs(false)} />}
      {versions && <VersionModal projectID={project.projectID} onClose={() => setVersions(false)} />}
      {filesOpen && <ProjectFileModal projectID={project.projectID} onClose={() => setFilesOpen(false)} />}
      {infoOpen && <ProjectInfoModal kind="war" projectID={project.projectID} onClose={() => setInfoOpen(false)} />}
    </Card>
  )
}