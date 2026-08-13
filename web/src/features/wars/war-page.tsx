import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Badge, Button, Card, Col, Form, Modal, Row, Stack } from 'react-bootstrap'
import { Controller, useForm } from 'react-hook-form'
import { useEffect, useState, type ReactNode } from 'react'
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
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { MultiSelect, SingleSelect } from '../shared/multi-select.tsx'
import { useToast } from '../shared/use-toast.ts'

type WarForm = Omit<WarProject, 'projectID' | 'groupGuid' | 'dependService' | 'sortNum' | 'initMemorySize' | 'maxMemorySize'> & {
  groupGuid: string[]
  dependService: string[]
  sortNum: number
  initMemorySize: number
  maxMemorySize: number
}

const split = (value: string) => value ? value.split('|').filter(Boolean) : []

const defaults: WarForm = {
  projectName: '', serviceName: '', jarPackagePath: '', depolyPort: '', depolyBeforeParam: '', depolyAfterParam: '',
  createDate: '', lastDepolyDate: '', depolyRemark: '', depolyType: 'war', sortNum: 0, groupGuid: [], dependService: [],
  javaHome: '', javaRuntime: 'embedded-17', initMemorySize: 512, maxMemorySize: 1024, contextPath: '/', warPort: '', skipScan: '',
}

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

function WarModal({ project, onClose }: { project: WarProject | null; onClose: () => void }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const groupsQuery = useQuery({ queryKey: ['groups'], queryFn: listGroups })
  const servicesQuery = useQuery({ queryKey: ['services', 'all'], queryFn: () => listServices('', 1, 500).then(data => data.rows) })
  const { register, handleSubmit, control, reset, watch, formState: { errors } } = useForm<WarForm>()
  const javaRuntime = watch('javaRuntime')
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
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['wars'] })
      toast.success('保存成功')
      onClose()
    },
  })

  useEffect(() => {
    const initial: WarForm = project
      ? {
        ...project,
        javaRuntime: project.javaHome ? 'custom' : (project.javaRuntime || 'embedded-17'),
        groupGuid: split(project.groupGuid),
        dependService: split(project.dependService),
        sortNum: Number(project.sortNum),
        initMemorySize: Number(project.initMemorySize),
        maxMemorySize: Number(project.maxMemorySize),
      }
      : defaults
    reset(initial)
  }, [project, reset])

  return (
    <Modal show onHide={onClose} size="lg">
      <Modal.Header closeButton>
        <Modal.Title>{project ? '修改项目' : '新增项目'}</Modal.Title>
      </Modal.Header>
      {groupsQuery.isLoading || servicesQuery.isLoading ? (
        <Modal.Body><CenteredSpin variant="modal" /></Modal.Body>
      ) : (
        <Form id="war-form" onSubmit={handleSubmit(values => mutation.mutate(values))}>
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
                  <Form.Control inputMode="numeric" isInvalid={Boolean(errors.warPort)} {...register('warPort', { required: '请输入端口号', pattern: { value: /^\d+$/, message: '请输入端口号' } })} />
                  <Form.Control.Feedback type="invalid">{errors.warPort?.message}</Form.Control.Feedback>
                </Form.Group>
              </Col>
              <Col sm={6}>
                <Form.Group className="mb-3">
                  <Form.Label>排序</Form.Label>
                  <Form.Control type="number" isInvalid={Boolean(errors.sortNum)} {...register('sortNum', { required: true, valueAsNumber: true })} />
                </Form.Group>
              </Col>
              <Col sm={6}>
                <Form.Group className="mb-3">
                  <Form.Label>映射路由</Form.Label>
                  <Form.Control isInvalid={Boolean(errors.contextPath)} {...register('contextPath', { required: true })} />
                </Form.Group>
              </Col>
              <Col sm={6}>
                <Form.Group className="mb-3">
                  <Form.Label>初始内存（MB）</Form.Label>
                  <Form.Control type="number" min={1} isInvalid={Boolean(errors.initMemorySize)} {...register('initMemorySize', { required: true, valueAsNumber: true, min: 1 })} />
                </Form.Group>
              </Col>
              <Col sm={6}>
                <Form.Group className="mb-3">
                  <Form.Label>最大内存（MB）</Form.Label>
                  <Form.Control type="number" min={1} isInvalid={Boolean(errors.maxMemorySize)} {...register('maxMemorySize', { required: true, valueAsNumber: true, min: 1 })} />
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
              <Form.Label>跳过扫描</Form.Label>
              <Form.Control {...register('skipScan')} />
            </Form.Group>
            <Form.Group className="mb-3">
              <Form.Label>服务依赖</Form.Label>
              <Controller
                name="dependService"
                control={control}
                render={({ field }) => (
                  <MultiSelect
                    value={field.value}
                    onChange={field.onChange}
                    options={servicesQuery.data?.map(service => ({ value: service.serviceName, label: service.serviceName })) ?? []}
                  />
                )}
              />
            </Form.Group>
            <Form.Group className="mb-3">
              <Form.Label>部署备注</Form.Label>
              <Form.Control as="textarea" rows={3} {...register('depolyRemark')} />
            </Form.Group>
            {mutation.error && <Alert variant="danger">{mutation.error.message}</Alert>}
          </Modal.Body>
          <Modal.Footer>
            <Button variant="secondary" onClick={onClose}>取消</Button>
            <Button type="submit" form="war-form" variant="primary" disabled={mutation.isPending}>
              {mutation.isPending ? '保存中...' : '保存'}
            </Button>
          </Modal.Footer>
        </Form>
      )}
    </Modal>
  )
}

export function WarPage() {
  const navigate = useNavigate()
  const toast = useToast()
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
    onSuccess: async () => { await queryClient.invalidateQueries({ queryKey: ['wars'] }); toast.success('删除成功') },
    onError: error => toast.error(error.message),
  })
  const search = () => setFilters({ projectName: name, groupGuid: groups.join('|'), projectStatus: status })
  const groupOptions = groupsQuery.data?.map(group => ({ value: group.groupID, label: group.groupName })) ?? []

  return (
    <Stack gap={3} className="w-100">
      <Stack direction="horizontal" gap={2} className="flex-wrap">
        <Form.Control
          style={{ width: 200 }}
          value={name}
          placeholder="项目名称"
          onChange={event => setName(event.target.value)}
          onKeyDown={event => { if (event.key === 'Enter') search() }}
        />
        <MultiSelect style={{ width: 200 }} value={groups} placeholder="所属分类" options={groupOptions} onChange={setGroups} />
        <SingleSelect allowClear style={{ width: 120 }} value={status} placeholder="项目状态" options={projectStatusOptions} onChange={setStatus} />
        <Button variant="primary" onClick={search}>搜索</Button>
      </Stack>
      <Stack direction="horizontal" gap={2} className="flex-wrap">
        <Button variant="primary" onClick={() => setEditing(null)}>新增项目</Button>
        <Button variant="outline-secondary" onClick={() => navigate('/console/groups')}>分类配置</Button>
        <Button variant="outline-secondary" onClick={() => navigate('/console/manage?type=war')}>导入导出</Button>
      </Stack>
      {warsQuery.isLoading ? <CenteredSpin variant="section" /> : warsQuery.error ? <Alert variant="danger">{warsQuery.error.message}</Alert> : (
        <Row className="g-3">
          {warsQuery.data?.map(project => (
            <Col key={project.projectID} xl={6}>
              <WarCard
                project={project}
                deleting={deleteMutation.isPending && deleteMutation.variables === project.projectID}
                onEdit={() => setEditing(project)}
                onDelete={() => deleteMutation.mutate(project.projectID)}
              />
            </Col>
          ))}
        </Row>
      )}
      {editing !== undefined && <WarModal project={editing} onClose={() => setEditing(undefined)} />}
    </Stack>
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
    <Card className="h-100">
      <Card.Header className="d-flex justify-content-between align-items-center">
        {project.projectName}
        <Badge bg={statusBadge[project.projectStatus] ?? 'secondary'}>{project.projectStatus}</Badge>
      </Card.Header>
      <Card.Body>
        <InfoGrid items={[
          { label: '服务名称', value: project.serviceName },
          { label: '端口', value: project.warPort },
          { label: '服务地址', value: project.warPort ? <ServiceAddressLink port={project.warPort} /> : '-' },
          { label: 'Java 运行时', value: project.javaHome || (project.javaRuntime === 'embedded-8' ? '内置 JRE 8' : '内置 JRE 17') },
          { label: '映射路由', value: project.contextPath },
          { label: '内存', value: `${project.initMemorySize}/${project.maxMemorySize} MB` },
          { label: '分类', value: project.groupName || '-' },
          { label: '部署时间', value: project.lastDepolyDate || '-' },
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
          <Button variant="outline-secondary" onClick={() => setCommands(true)}>项目脚本（{project.commandCount}）</Button>
          <Button variant="outline-secondary" onClick={() => setConfigs(true)}>配置文件（{project.configFileCount}）</Button>
          <Button variant="outline-secondary" onClick={() => setFilesOpen(true)}>项目文件</Button>
          {(project.projectStatus === '未安装' || project.projectStatus === '已停止') && (
            <Button variant="outline-secondary" onClick={() => setVersions(true)}>版本管理</Button>
          )}
        </Stack>
        {commands && <CommandModal projectID={project.projectID} onClose={() => setCommands(false)} />}
        {configs && <ConfigModal projectID={project.projectID} onClose={() => setConfigs(false)} />}
        {versions && <VersionModal projectID={project.projectID} onClose={() => setVersions(false)} />}
        {filesOpen && <ProjectFileModal projectID={project.projectID} onClose={() => setFilesOpen(false)} />}
        {infoOpen && <ProjectInfoModal kind="war" projectID={project.projectID} onClose={() => setInfoOpen(false)} />}
      </Card.Body>
    </Card>
  )
}
