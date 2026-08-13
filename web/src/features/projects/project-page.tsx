import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Badge, Button, Card, Col, Form, Modal, Row, Stack } from 'react-bootstrap'
import { Controller, useForm } from 'react-hook-form'
import { useEffect, useState, type ReactNode } from 'react'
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
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { MultiSelect, SingleSelect } from '../shared/multi-select.tsx'
import { useToast } from '../shared/use-toast.ts'

interface ProjectFormValues extends Omit<Project, 'projectID' | 'groupGuid' | 'dependService' | 'sortNum'> {
  sortNum: number
  groupGuid: string[]
  dependService: string[]
}

const defaults: ProjectFormValues = {
  projectName: '', serviceName: '', jarPackagePath: '', depolyPort: '', depolyBeforeParam: '-Dfile.encoding=UTF-8', depolyAfterParam: '', createDate: '', lastDepolyDate: '', depolyRemark: '', depolyType: '', sortNum: 0, groupGuid: [], dependService: [], javaHome: '', javaRuntime: 'embedded-17', needWatch: '1',
}

const split = (value: string) => value ? value.split('|').filter(Boolean) : []

const statusBadge: Record<string, string> = {
  未上传: 'secondary',
  未安装: 'warning',
  已停止: 'danger',
  运行中: 'success',
  启动中: 'info',
  停止中: 'info',
}

const projectStatusOptions = ['未上传', '未安装', '已停止', '运行中', '启动中', '停止中'].map(value => ({ value, label: value }))

function InfoGrid({ items }: { items: { label: string; value: ReactNode; span?: number }[] }) {
  return (
    <Row className="g-2">
      {items.map(item => (
        <Col key={item.label} sm={item.span === 2 ? 12 : 6}>
          <span className="text-secondary">{item.label}：</span>
          {item.value}
        </Col>
      ))}
    </Row>
  )
}

function ProjectModal({ project, onClose }: { project: Project | null; onClose: () => void }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const groupsQuery = useQuery({ queryKey: ['groups'], queryFn: listGroups })
  const servicesQuery = useQuery({ queryKey: ['services', 'all'], queryFn: () => listServices('', 1, 500).then(data => data.rows) })
  const { register, handleSubmit, control, reset, watch, formState: { errors } } = useForm<ProjectFormValues>()
  const javaRuntime = watch('javaRuntime')
  const mutation = useMutation({
    mutationFn: (values: ProjectFormValues) => saveProject({ ...values, projectID: project?.projectID ?? '', sortNum: String(values.sortNum), groupGuid: values.groupGuid.join('|'), dependService: values.dependService.join('|') }),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['projects'] })
      toast.success('保存成功')
      onClose()
    },
  })

  useEffect(() => {
    const initialValues: ProjectFormValues = project
      ? { ...project, javaRuntime: project.javaHome ? 'custom' : (project.javaRuntime || 'embedded-17'), sortNum: Number(project.sortNum), groupGuid: split(project.groupGuid), dependService: split(project.dependService) }
      : defaults
    reset(initialValues)
  }, [project, reset])

  return (
    <Modal show onHide={onClose} size="lg">
      <Modal.Header closeButton>
        <Modal.Title>{project ? '修改项目' : '新增项目'}</Modal.Title>
      </Modal.Header>
      {groupsQuery.isLoading || servicesQuery.isLoading ? (
        <Modal.Body><CenteredSpin variant="modal" /></Modal.Body>
      ) : (
        <Form id="project-form" onSubmit={handleSubmit(values => mutation.mutate(values))}>
          <Modal.Body>
            <Row className="g-3">
              <Col sm={6}>
                <Form.Group className="mb-3">
                  <Form.Label>所属分类</Form.Label>
                  <Controller
                    name="groupGuid"
                    control={control}
                    render={({ field }) => (
                      <MultiSelect
                        allowClear
                        value={field.value}
                        onChange={field.onChange}
                        options={groupsQuery.data?.map(group => ({ value: group.groupID, label: group.groupName })) ?? []}
                      />
                    )}
                  />
                </Form.Group>
              </Col>
              <Col sm={6}>
                <Form.Group className="mb-3">
                  <Form.Label>服务隔离</Form.Label>
                  <Controller
                    name="needWatch"
                    control={control}
                    rules={{ required: true }}
                    render={({ field }) => (
                      <Stack direction="horizontal" gap={3}>
                        <Form.Check
                          type="radio"
                          id="needWatch-yes"
                          label="是"
                          value="1"
                          checked={field.value === '1'}
                          onChange={() => field.onChange('1')}
                        />
                        <Form.Check
                          type="radio"
                          id="needWatch-no"
                          label="否"
                          value="2"
                          checked={field.value === '2'}
                          onChange={() => field.onChange('2')}
                        />
                      </Stack>
                    )}
                  />
                </Form.Group>
              </Col>
              <Col sm={6}>
                <Form.Group className="mb-3">
                  <Form.Label>项目名称</Form.Label>
                  <Form.Control autoFocus isInvalid={Boolean(errors.projectName)} {...register('projectName', { required: '请输入项目名称' })} />
                  <Form.Control.Feedback type="invalid">{errors.projectName?.message}</Form.Control.Feedback>
                </Form.Group>
              </Col>
              <Col sm={6}>
                <Form.Group className="mb-3">
                  <Form.Label>服务名称</Form.Label>
                  <Form.Control disabled={Boolean(project)} isInvalid={Boolean(errors.serviceName)} {...register('serviceName', { required: '请输入服务名称' })} />
                  <Form.Control.Feedback type="invalid">{errors.serviceName?.message}</Form.Control.Feedback>
                </Form.Group>
              </Col>
              <Col sm={6}>
                <Form.Group className="mb-3">
                  <Form.Label>端口号</Form.Label>
                  <Form.Control inputMode="numeric" isInvalid={Boolean(errors.depolyPort)} {...register('depolyPort', { pattern: { value: /^\d*$/, message: '端口必须为数字' } })} />
                  <Form.Control.Feedback type="invalid">{errors.depolyPort?.message}</Form.Control.Feedback>
                </Form.Group>
              </Col>
              <Col sm={6}>
                <Form.Group className="mb-3">
                  <Form.Label>排序</Form.Label>
                  <Form.Control type="number" isInvalid={Boolean(errors.sortNum)} {...register('sortNum', { required: true, valueAsNumber: true })} />
                </Form.Group>
              </Col>
            </Row>
            <Form.Group className="mb-3">
              <Form.Label>Java 运行时</Form.Label>
              <Form.Select {...register('javaRuntime')}>
                <option value="embedded-17">内置 JRE 17（默认）</option>
                <option value="embedded-8">内置 JRE 8</option>
                <option value="custom">自定义 Java 路径</option>
              </Form.Select>
            </Form.Group>
            {javaRuntime === 'custom' && <Form.Group className="mb-3">
              <Form.Label>自定义 Java 路径</Form.Label>
              <Form.Control placeholder="Java 安装目录或 java 可执行文件路径" {...register('javaHome')} />
            </Form.Group>}
            <Form.Group className="mb-3">
              <Form.Label>服务依赖</Form.Label>
              <Controller
                name="dependService"
                control={control}
                render={({ field }) => (
                  <MultiSelect
                    allowClear
                    value={field.value}
                    onChange={field.onChange}
                    options={servicesQuery.data?.map(service => ({ value: service.serviceName, label: service.serviceName })) ?? []}
                  />
                )}
              />
            </Form.Group>
            <Form.Group className="mb-3">
              <Form.Label>前置参数</Form.Label>
              <Form.Control as="textarea" rows={2} {...register('depolyBeforeParam')} />
            </Form.Group>
            <Form.Group className="mb-3">
              <Form.Label>后置参数</Form.Label>
              <Form.Control as="textarea" rows={2} {...register('depolyAfterParam')} />
            </Form.Group>
            <Form.Group className="mb-3">
              <Form.Label>部署备注</Form.Label>
              <Form.Control as="textarea" rows={2} {...register('depolyRemark')} />
            </Form.Group>
            {mutation.error && <Alert variant="danger">{mutation.error.message}</Alert>}
          </Modal.Body>
          <Modal.Footer>
            <Button variant="secondary" onClick={onClose}>取消</Button>
            <Button type="submit" form="project-form" variant="primary" disabled={mutation.isPending}>
              {mutation.isPending ? '保存中...' : '保存'}
            </Button>
          </Modal.Footer>
        </Form>
      )}
    </Modal>
  )
}

export function ProjectPage() {
  const navigate = useNavigate()
  const toast = useToast()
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
    onSuccess: async () => { await queryClient.invalidateQueries({ queryKey: ['projects'] }); toast.success('删除成功') },
    onError: error => toast.error(error.message),
  })
  const search = () => setFilters({ projectName, groupGuid: groupGuid.join('|'), projectStatus })
  const groupOptions = groupsQuery.data?.map(group => ({ value: group.groupID, label: group.groupName })) ?? []

  return (
    <Stack gap={3} className="w-100">
      <Stack direction="horizontal" gap={2} className="flex-wrap">
        <Form.Control
          style={{ width: 200 }}
          value={projectName}
          placeholder="项目名称"
          onChange={event => setProjectName(event.target.value)}
          onKeyDown={event => { if (event.key === 'Enter') search() }}
        />
        <MultiSelect allowClear style={{ width: 200 }} value={groupGuid} placeholder="所属分类" options={groupOptions} onChange={setGroupGuid} />
        <SingleSelect allowClear style={{ width: 120 }} value={projectStatus} placeholder="项目状态" options={projectStatusOptions} onChange={setProjectStatus} />
        <Button variant="primary" onClick={search}>搜索</Button>
      </Stack>
      <Stack direction="horizontal" gap={2} className="flex-wrap">
        <Button variant="primary" onClick={() => setEditingProject(null)}>新增项目</Button>
        <Button variant="outline-secondary" onClick={() => navigate('/console/groups')}>分类配置</Button>
        <Button variant="outline-secondary" onClick={() => navigate('/console/manage?type=jar')}>导入导出</Button>
      </Stack>
      {projectsQuery.isLoading ? <CenteredSpin variant="section" /> : projectsQuery.error ? <Alert variant="danger">{projectsQuery.error.message}</Alert> : (
        <Row className="g-3">
          {projectsQuery.data?.map(project => (
            <Col key={project.projectID} xl={6}>
              <ProjectCard
                project={project}
                deleting={deleteMutation.isPending && deleteMutation.variables === project.projectID}
                onEdit={() => setEditingProject(project)}
                onDelete={() => deleteMutation.mutate(project.projectID)}
              />
            </Col>
          ))}
        </Row>
      )}
      {editingProject !== undefined && <ProjectModal project={editingProject} onClose={() => setEditingProject(undefined)} />}
    </Stack>
  )
}

function ProjectCard({ project, deleting, onEdit, onDelete }: { project: ProjectSummary; deleting: boolean; onEdit: () => void; onDelete: () => void }) {
  const [commandsOpen, setCommandsOpen] = useState(false)
  const [configsOpen, setConfigsOpen] = useState(false)
  const [versionsOpen, setVersionsOpen] = useState(false)
  const [filesOpen, setFilesOpen] = useState(false)
  const [infoOpen, setInfoOpen] = useState(false)
  const transitional = project.projectStatus === '启动中' || project.projectStatus === '停止中'
  return (
    <Card className="h-100">
      <Card.Header className="d-flex justify-content-between align-items-center">
        {project.projectName}
        <Badge bg={statusBadge[project.projectStatus] ?? 'secondary'}>{project.projectStatus}</Badge>
      </Card.Header>
      <Card.Body>
        <InfoGrid items={[
          { label: '服务名称', value: project.serviceName },
          { label: '端口', value: project.depolyPort || '-' },
          { label: '服务地址', value: project.depolyPort ? <ServiceAddressLink port={project.depolyPort} /> : '-' },
          { label: 'Java 运行时', value: project.javaHome || (project.javaRuntime === 'embedded-8' ? '内置 JRE 8' : '内置 JRE 17') },
          { label: '分类', value: project.groupName || '-' },
          { label: '排序', value: project.sortNum },
          { label: '创建时间', value: project.createDate },
          { label: '部署时间', value: project.lastDepolyDate || '-' },
          { label: '服务依赖', value: project.dependService || '-', span: 2 },
          { label: '部署备注', value: project.depolyRemark || '-', span: 2 },
        ]} />
        {!transitional && (project.projectStatus === '未上传' || project.projectStatus === '未安装') && (
          <Stack direction="horizontal" gap={2} className="flex-wrap mt-3">
            <Button variant="outline-secondary" onClick={onEdit}>编辑</Button>
            <ConfirmButton title="确认删除此项目？" okText="删除" onConfirm={onDelete}>
              <Button variant="danger" disabled={deleting}>删除</Button>
            </ConfirmButton>
          </Stack>
        )}
        {!transitional && !['未上传', '未安装'].includes(project.projectStatus) && (
          <Stack direction="horizontal" gap={2} className="mt-3">
            <Button variant="outline-secondary" onClick={() => setInfoOpen(true)}>修改信息</Button>
          </Stack>
        )}
        <DeploymentActions project={project} />
        <Stack direction="horizontal" gap={2} className="flex-wrap mt-3">
          <Button variant="outline-secondary" onClick={() => setCommandsOpen(true)}>项目脚本（{project.commandCount}）</Button>
          <Button variant="outline-secondary" onClick={() => setConfigsOpen(true)}>配置文件（{project.configFileCount}）</Button>
          <Button variant="outline-secondary" onClick={() => setFilesOpen(true)}>项目文件</Button>
          {(project.projectStatus === '未安装' || project.projectStatus === '已停止') && (
            <Button variant="outline-secondary" onClick={() => setVersionsOpen(true)}>版本管理</Button>
          )}
        </Stack>
        {commandsOpen && <CommandModal projectID={project.projectID} onClose={() => setCommandsOpen(false)} />}
        {configsOpen && <ConfigModal projectID={project.projectID} onClose={() => setConfigsOpen(false)} />}
        {versionsOpen && <VersionModal projectID={project.projectID} onClose={() => setVersionsOpen(false)} />}
        {filesOpen && <ProjectFileModal projectID={project.projectID} onClose={() => setFilesOpen(false)} />}
        {infoOpen && <ProjectInfoModal projectID={project.projectID} onClose={() => setInfoOpen(false)} />}
      </Card.Body>
    </Card>
  )
}
