import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Card, Descriptions, Form, Input, InputNumber, Modal, Popconfirm, Radio, Select, Space, Tag } from 'antd'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { useState } from 'react'
import { useNavigate } from 'react-router'
import { listGroups } from '../groups/api.ts'
import { listServices } from '../services/api.ts'
import { deleteProject, listProjects, saveProject } from './api.ts'
import type { Project, ProjectSummary } from './api.ts'
import { DeploymentActions } from '../deployment/deployment-actions.tsx'
import { CommandModal } from '../commands/command-modal.tsx'
import { ConfigModal } from '../configs/config-modal.tsx'
import { VersionModal } from '../versions/version-modal.tsx'
import { ProjectFileModal } from '../project-files/project-file-modal.tsx'
import { ProjectInfoModal } from './project-info-modal.tsx'
import { ServiceAddressLink } from '../shared/service-address.tsx'

interface ProjectFormValues extends Omit<Project, 'projectID' | 'groupGuid' | 'dependService' | 'sortNum'> {
  sortNum: number
  groupGuid: string[]
  dependService: string[]
}

const defaults: ProjectFormValues = {
  projectName: '', serviceName: '', jarPackagePath: '', depolyPort: '', depolyBeforeParam: '-Dfile.encoding=UTF-8', depolyAfterParam: '', createDate: '', lastDepolyDate: '', depolyRemark: '', depolyType: '', sortNum: 0, groupGuid: [], dependService: [], javaHome: '', needWatch: '1',
}

const split = (value: string) => value ? value.split('|').filter(Boolean) : []

function ProjectModal({ project, onClose }: { project: Project | null; onClose: () => void }) {
  const [form] = Form.useForm<ProjectFormValues>()
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const groupsQuery = useQuery({ queryKey: ['groups'], queryFn: listGroups })
  const servicesQuery = useQuery({ queryKey: ['services', 'all'], queryFn: () => listServices('', 1, 500).then(data => data.rows) })
  const mutation = useMutation({
    mutationFn: (values: ProjectFormValues) => saveProject({ ...values, projectID: project?.projectID ?? '', sortNum: String(values.sortNum), groupGuid: values.groupGuid.join('|'), dependService: values.dependService.join('|') }),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['projects'] })
      message.success('保存成功')
      onClose()
    },
  })
  const initialValues: ProjectFormValues = project ? { ...project, sortNum: Number(project.sortNum), groupGuid: split(project.groupGuid), dependService: split(project.dependService) } : defaults
  return <Modal destroyOnHidden width={820} open title={project ? '修改项目' : '新增项目'} okText="保存" confirmLoading={mutation.isPending} onCancel={onClose} onOk={() => form.validateFields().then(values => mutation.mutate(values))}>
    {groupsQuery.isLoading || servicesQuery.isLoading ? <CenteredSpin variant="modal" /> : <Form form={form} layout="vertical" initialValues={initialValues}>
      <div className="grid gap-x-4 sm:grid-cols-2">
        <Form.Item label="所属分类" name="groupGuid"><Select mode="multiple" allowClear options={groupsQuery.data?.map(group => ({ value: group.groupID, label: group.groupName }))} /></Form.Item>
        <Form.Item label="服务隔离" name="needWatch" rules={[{ required: true }]}><Radio.Group options={[{ label: '是', value: '1' }, { label: '否', value: '2' }]} /></Form.Item>
        <Form.Item label="项目名称" name="projectName" rules={[{ required: true, message: '请输入项目名称' }]}><Input autoFocus /></Form.Item>
        <Form.Item label="服务名称" name="serviceName" rules={[{ required: true, message: '请输入服务名称' }]}><Input disabled={Boolean(project)} /></Form.Item>
        <Form.Item label="端口号" name="depolyPort" rules={[{ pattern: /^\d*$/, message: '端口必须为数字' }]}><Input inputMode="numeric" /></Form.Item>
        <Form.Item label="排序" name="sortNum" rules={[{ required: true }]}><InputNumber className="w-full" precision={0} /></Form.Item>
      </div>
      <Form.Item label="JDK 路径" name="javaHome"><Input /></Form.Item>
      <Form.Item label="服务依赖" name="dependService"><Select mode="multiple" allowClear options={servicesQuery.data?.map(service => ({ value: service.serviceName, label: service.serviceName }))} /></Form.Item>
      <Form.Item label="前置参数" name="depolyBeforeParam"><Input.TextArea rows={2} /></Form.Item>
      <Form.Item label="后置参数" name="depolyAfterParam"><Input.TextArea rows={2} /></Form.Item>
      <Form.Item label="部署备注" name="depolyRemark"><Input.TextArea rows={2} /></Form.Item>
    </Form>}
    {mutation.error && <Alert className="mt-4" type="error" message={mutation.error.message} />}
  </Modal>
}

const statusColor: Record<string, string> = { 未上传: 'default', 未安装: 'warning', 已停止: 'error', 运行中: 'success', 启动中: 'processing', 停止中: 'processing' }

export function ProjectPage() {
  const navigate = useNavigate()
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const groupsQuery = useQuery({ queryKey: ['groups'], queryFn: listGroups })
  const [projectName, setProjectName] = useState('')
  const [groupGuid, setGroupGuid] = useState<string[]>([])
  const [projectStatus, setProjectStatus] = useState('')
  const [filters, setFilters] = useState({ projectName: '', groupGuid: '', projectStatus: '' })
  const [editingProject, setEditingProject] = useState<Project | null | undefined>()
  const projectsQuery = useQuery({ queryKey: ['projects', filters], queryFn: () => listProjects(filters) })
  const deleteMutation = useMutation({
    mutationFn: deleteProject,
    onSuccess: async () => { await queryClient.invalidateQueries({ queryKey: ['projects'] }); message.success('删除成功') },
    onError: error => message.error(error.message),
  })
  const search = () => setFilters({ projectName, groupGuid: groupGuid.join('|'), projectStatus })
  return <Space orientation="vertical" size="large" className="w-full">
    <div className="flex flex-wrap items-center justify-end gap-4">
      <Space wrap>
        <Button onClick={() => navigate('/console/groups')}>分类配置</Button>
        <Button onClick={() => navigate('/console/manage?type=jar')}>导入导出</Button>
        <Button type="primary" onClick={() => setEditingProject(null)}>新增项目</Button>
      </Space>
    </div>
    <div className="flex flex-wrap gap-2"><Input className="w-52" value={projectName} placeholder="项目名称" onChange={event => setProjectName(event.target.value)} onPressEnter={search} /><Select className="min-w-52" mode="multiple" allowClear value={groupGuid} placeholder="所属分类" options={groupsQuery.data?.map(group => ({ value: group.groupID, label: group.groupName }))} onChange={setGroupGuid} /><Select className="w-32" allowClear value={projectStatus || undefined} placeholder="项目状态" options={['未上传', '未安装', '已停止', '运行中', '启动中', '停止中'].map(value => ({ value }))} onChange={value => setProjectStatus(value ?? '')} /><Button type="primary" onClick={search}>搜索</Button></div>
    {projectsQuery.isLoading ? <CenteredSpin variant="section" /> : projectsQuery.error ? <Alert type="error" message={projectsQuery.error.message} /> : <div className="grid gap-4 xl:grid-cols-2">{projectsQuery.data?.map(project => <ProjectCard key={project.projectID} project={project} deleting={deleteMutation.isPending && deleteMutation.variables === project.projectID} onEdit={() => setEditingProject(project)} onDelete={() => deleteMutation.mutate(project.projectID)} />)}</div>}
    {editingProject !== undefined && <ProjectModal project={editingProject} onClose={() => setEditingProject(undefined)} />}
  </Space>
}

function ProjectCard({ project, deleting, onEdit, onDelete }: { project: ProjectSummary; deleting: boolean; onEdit: () => void; onDelete: () => void }) {
  const [commandsOpen, setCommandsOpen] = useState(false)
  const [configsOpen, setConfigsOpen] = useState(false)
  const [versionsOpen, setVersionsOpen] = useState(false)
  const [filesOpen, setFilesOpen] = useState(false)
  const [infoOpen, setInfoOpen] = useState(false)
  const transitional = project.projectStatus === '启动中' || project.projectStatus === '停止中'
  return <Card title={project.projectName} extra={<Tag color={statusColor[project.projectStatus]}>{project.projectStatus}</Tag>}>
    <Descriptions size="small" column={2} items={[
      { key: 'service', label: '服务名称', children: project.serviceName },
      { key: 'port', label: '端口', children: project.depolyPort || '-' },
      { key: 'address', label: '服务地址', children: project.depolyPort ? <ServiceAddressLink port={project.depolyPort} /> : '-' },
      { key: 'jdk', label: 'JDK 路径', children: project.javaHome || '-' },
      { key: 'group', label: '分类', children: project.groupName || '-' },
      { key: 'sort', label: '排序', children: project.sortNum },
      { key: 'created', label: '创建时间', children: project.createDate },
      { key: 'deployed', label: '部署时间', children: project.lastDepolyDate || '-' },
      { key: 'dependencies', label: '服务依赖', span: 2, children: project.dependService || '-' },
      { key: 'remark', label: '部署备注', span: 2, children: project.depolyRemark || '-' },
    ]} />
    {!transitional && (project.projectStatus === '未上传' || project.projectStatus === '未安装') && <Space className="mt-4"><Button onClick={onEdit}>编辑</Button><Popconfirm title="确认删除此项目？" okText="删除" cancelText="取消" onConfirm={onDelete}><Button danger loading={deleting}>删除</Button></Popconfirm></Space>}
    {!transitional && !['未上传', '未安装'].includes(project.projectStatus) && <Space className="mt-4"><Button onClick={() => setInfoOpen(true)}>修改信息</Button></Space>}
    <DeploymentActions project={project} />
    <Button className="mt-4" onClick={() => setCommandsOpen(true)}>项目脚本（{project.commandCount}）</Button>
    <Button className="ml-2 mt-4" onClick={() => setConfigsOpen(true)}>配置文件（{project.configFileCount}）</Button>
    <Button className="ml-2 mt-4" onClick={() => setFilesOpen(true)}>项目文件</Button>
    {(project.projectStatus === '未安装' || project.projectStatus === '已停止') && <Button className="ml-2 mt-4" onClick={() => setVersionsOpen(true)}>版本管理</Button>}
    {commandsOpen && <CommandModal projectID={project.projectID} onClose={() => setCommandsOpen(false)} />}
    {configsOpen && <ConfigModal projectID={project.projectID} onClose={() => setConfigsOpen(false)} />}
    {versionsOpen && <VersionModal projectID={project.projectID} onClose={() => setVersionsOpen(false)} />}
    {filesOpen && <ProjectFileModal projectID={project.projectID} onClose={() => setFilesOpen(false)} />}
    {infoOpen && <ProjectInfoModal projectID={project.projectID} onClose={() => setInfoOpen(false)} />}
  </Card>
}
