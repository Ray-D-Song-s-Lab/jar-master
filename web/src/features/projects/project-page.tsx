import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Badge, Button, Card, Col, Form, Modal, Row, Stack } from 'react-bootstrap'
import { Controller, useForm } from 'react-hook-form'
import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router'
import { listGroups } from '../groups/api.ts'
import { listServices } from '../services/api.ts'
import { deleteProject, listProjects, saveProject } from './api.ts'
import type { Project, ProjectSummary } from './api.ts'
import { DeploymentActions } from '../deployment/deployment-actions.tsx'
import { DeploymentManageMenu } from '../deployment/deployment-manage-menu.tsx'
import { ServiceAddressLink } from '../shared/service-address.tsx'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { DataTable } from '../shared/data-table.tsx'
import { CardTelemetryStrip, ServiceMetricCell, ServiceMetricsModal } from '../shared/metric-charts.tsx'
import { MultiSelect, SingleSelect } from '../shared/multi-select.tsx'
import { useToast } from '../shared/use-toast.ts'
import { useDeployViewMode } from '../shared/use-deploy-view-mode.ts'
import { ViewModeToggle } from '../shared/view-mode-toggle.tsx'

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
  const [metricsTarget, setMetricsTarget] = useState<{ id: string; name: string }>()
  const [viewMode, setViewMode] = useDeployViewMode()
  const projectsQuery = useQuery({
    queryKey: ['projects', filters],
    queryFn: () => listProjects(filters),
    refetchInterval: query => query.state.data?.some(item => item.projectStatus === '启动中' || item.projectStatus === '停止中') ? 2_000 : 10_000,
  })
  const deleteMutation = useMutation({
    mutationFn: deleteProject,
    onSuccess: async () => { await queryClient.invalidateQueries({ queryKey: ['projects'] }); toast.success('删除成功') },
    onError: error => toast.error(error.message),
  })
  const search = () => setFilters({ projectName, groupGuid: groupGuid.join('|'), projectStatus })
  const groupOptions = groupsQuery.data?.map(group => ({ value: group.groupID, label: group.groupName })) ?? []

  return (
    <Stack gap={2} className="w-100">
      <div className="d-flex flex-wrap align-items-center justify-content-between gap-2 pb-2 border-bottom">
        <Stack direction="horizontal" gap={2} className="flex-wrap align-items-center">
          <Form.Control
            style={{ width: 170 }}
            value={projectName}
            placeholder="项目名称"
            onChange={event => setProjectName(event.target.value)}
            onKeyDown={event => { if (event.key === 'Enter') search() }}
          />
          <MultiSelect allowClear style={{ width: 160 }} value={groupGuid} placeholder="所属分类" options={groupOptions} onChange={setGroupGuid} />
          <SingleSelect allowClear style={{ width: 120 }} value={projectStatus} placeholder="项目状态" options={projectStatusOptions} onChange={setProjectStatus} />
          <Button size="sm" variant="primary" onClick={search}>搜索</Button>
        </Stack>
        <Stack direction="horizontal" gap={2} className="flex-wrap align-items-center">
          <ViewModeToggle value={viewMode} onChange={setViewMode} />
          <Button size="sm" variant="primary" onClick={() => setEditingProject(null)}>
            <i className="bi bi-plus-lg me-1" />
            新增项目
          </Button>
          <Button size="sm" variant="outline-secondary" onClick={() => navigate('/console/groups')}>分类配置</Button>
          <Button size="sm" variant="outline-secondary" onClick={() => navigate('/console/manage?type=jar')}>导入导出</Button>
        </Stack>
      </div>
      {projectsQuery.error ? (
        <Alert variant="danger">{projectsQuery.error.message}</Alert>
      ) : viewMode === 'card' ? (
        projectsQuery.isLoading ? (
          <CenteredSpin variant="section" />
        ) : (projectsQuery.data?.length ?? 0) === 0 ? (
          <div className="border rounded text-center text-secondary py-4">暂无数据</div>
        ) : (
          <Row className="g-2">
            {projectsQuery.data?.map(project => (
              <Col key={project.projectID} md={6} xl={4}>
                <Card className="h-100">
                  <Card.Header className="d-flex align-items-center justify-content-between gap-2">
                    <div className="min-width-0">
                      <div className="fw-semibold text-truncate">{project.projectName}</div>
                      <div className="jm-mono text-secondary fw-normal text-truncate" style={{ fontSize: '0.7rem' }}>
                        {project.serviceName}
                      </div>
                    </div>
                    <Badge bg={statusBadge[project.projectStatus] ?? 'secondary'}>{project.projectStatus}</Badge>
                  </Card.Header>
                  <Card.Body className="d-flex flex-column justify-content-between gap-2">
                    <Row className="g-1" style={{ fontSize: '0.75rem' }}>
                      <Col xs={6}>
                        <span className="text-secondary">地址：</span>
                        {project.depolyPort ? <span className="jm-mono"><ServiceAddressLink port={project.depolyPort} /></span> : '-'}
                      </Col>
                      <Col xs={6}>
                        <span className="text-secondary">分类：</span>
                        {project.groupName || '未分类'}
                      </Col>
                      <Col xs={6}>
                        <span className="text-secondary">运行时：</span>
                        {project.javaHome || (project.javaRuntime === 'embedded-8' ? 'JRE 8' : 'JRE 17')}
                      </Col>
                      <Col xs={6}>
                        <span className="text-secondary">部署：</span>
                        <span className="jm-mono tabular-nums">{project.lastDepolyDate || '-'}</span>
                      </Col>
                      {project.dependService && (
                        <Col xs={12} className="text-truncate" title={project.dependService}>
                          <span className="text-secondary">依赖：</span>
                          <span className="jm-mono">{project.dependService}</span>
                        </Col>
                      )}
                      {project.depolyRemark && (
                        <Col xs={12} className="text-truncate" title={project.depolyRemark}>
                          <span className="text-secondary">备注：</span>
                          {project.depolyRemark}
                        </Col>
                      )}
                    </Row>
                    <CardTelemetryStrip
                      running={project.projectStatus === '运行中'}
                      cpuPercent={project.cpuPercent}
                      memoryBytes={project.memoryBytes}
                      previews={project.metricPreview}
                      onOpenChart={() => setMetricsTarget({ id: project.projectID, name: project.projectName })}
                    />
                    <div className="pt-2 border-top d-flex flex-wrap align-items-center justify-content-between gap-1">
                      <DeploymentActions project={project} compact />
                      <DeploymentManageMenu
                        project={project}
                        deleting={deleteMutation.isPending && deleteMutation.variables === project.projectID}
                        onEdit={() => setEditingProject(project)}
                        onDelete={() => deleteMutation.mutate(project.projectID)}
                      />
                    </div>
                  </Card.Body>
                </Card>
              </Col>
            ))}
          </Row>
        )
      ) : (
        <DataTable<ProjectSummary>
          loading={projectsQuery.isLoading}
          dataSource={projectsQuery.data}
          rowKey="projectID"
          pagination={false}
          columns={[
            {
              title: '项目 / 服务',
              dataIndex: 'projectName',
              render: (_, project) => (
                <div>
                  <div className="d-flex align-items-center gap-2 flex-wrap">
                    <span className="fw-semibold">{project.projectName}</span>
                    {project.depolyRemark && (
                      <span className="text-secondary text-truncate" style={{ fontSize: '0.72rem', maxWidth: 220 }} title={project.depolyRemark}>
                        {project.depolyRemark}
                      </span>
                    )}
                  </div>
                  <div className="jm-mono text-secondary" style={{ fontSize: '0.72rem' }}>
                    {project.serviceName}
                    {project.dependService && <span className="ms-2">· 依赖: {project.dependService}</span>}
                  </div>
                </div>
              ),
            },
            {
              title: '状态',
              dataIndex: 'projectStatus',
              width: 86,
              render: (_, project) => (
                <Badge bg={statusBadge[project.projectStatus] ?? 'secondary'}>{project.projectStatus}</Badge>
              ),
            },
            {
              title: '端口 / 地址',
              dataIndex: 'depolyPort',
              width: 155,
              render: (_, project) => project.depolyPort ? (
                <div className="jm-mono" style={{ fontSize: '0.75rem' }}>
                  <ServiceAddressLink port={project.depolyPort} />
                </div>
              ) : <span className="text-secondary">-</span>,
            },
            {
              title: 'CPU',
              width: 112,
              render: (_, project) => (
                <ServiceMetricCell
                  kind="cpu"
                  running={project.projectStatus === '运行中'}
                  value={project.cpuPercent}
                  previews={project.metricPreview}
                  onClick={() => setMetricsTarget({ id: project.projectID, name: project.projectName })}
                />
              ),
            },
            {
              title: '内存',
              width: 120,
              render: (_, project) => (
                <ServiceMetricCell
                  kind="memory"
                  running={project.projectStatus === '运行中'}
                  value={project.memoryBytes}
                  previews={project.metricPreview}
                  onClick={() => setMetricsTarget({ id: project.projectID, name: project.projectName })}
                />
              ),
            },
            {
              title: '运行时 / 分类',
              width: 145,
              render: (_, project) => (
                <div>
                  <div>{project.javaHome || (project.javaRuntime === 'embedded-8' ? '内置 JRE 8' : '内置 JRE 17')}</div>
                  <div className="text-secondary" style={{ fontSize: '0.72rem' }}>
                    {project.groupName || '未分类'} · 排序 {project.sortNum}
                  </div>
                </div>
              ),
            },
            {
              title: '最近部署',
              dataIndex: 'lastDepolyDate',
              width: 138,
              render: (_, project) => (
                <span className="jm-mono text-secondary tabular-nums" style={{ fontSize: '0.74rem' }} title={`创建于 ${project.createDate}`}>
                  {project.lastDepolyDate || '-'}
                </span>
              ),
            },
            {
              title: '操作',
              width: 280,
              render: (_, project) => (
                <Stack direction="horizontal" gap={1} className="flex-wrap align-items-center">
                  <DeploymentActions project={project} compact />
                  <DeploymentManageMenu
                    project={project}
                    deleting={deleteMutation.isPending && deleteMutation.variables === project.projectID}
                    onEdit={() => setEditingProject(project)}
                    onDelete={() => deleteMutation.mutate(project.projectID)}
                  />
                </Stack>
              ),
            },
          ]}
        />
      )}
      {editingProject !== undefined && <ProjectModal project={editingProject} onClose={() => setEditingProject(undefined)} />}
      {metricsTarget && (
        <ServiceMetricsModal
          serviceType="jar"
          serviceId={metricsTarget.id}
          serviceName={metricsTarget.name}
          onClose={() => setMetricsTarget(undefined)}
        />
      )}
    </Stack>
  )
}
