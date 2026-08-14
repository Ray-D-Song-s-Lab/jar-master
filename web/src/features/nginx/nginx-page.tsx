import Editor from '@monaco-editor/react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Badge, Button, Card, Form, Modal, Nav, Spinner, Stack } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { useEffect, useState } from 'react'
import { ApiError } from '../../api/error.ts'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { DataTable } from '../shared/data-table.tsx'
import { useToast } from '../shared/use-toast.ts'
import {
  controlNginxService,
  deleteNginxConf,
  getNginxConf,
  getNginxStatus,
  installNginx,
  installNginxChroot,
  listNginxConf,
  saveNginxConf,
  saveNginxHome,
  testNginxConf,
} from './api.ts'
import type { NginxConfFile, NginxInstallOptions, NginxServiceAction, NginxStatus } from './api.ts'
import { NginxInstallModal } from './nginx-install-modal.tsx'
import { NginxFiles } from './nginx-files.tsx'

const outputOf = (error: unknown) => {
  const output = (error as ApiError).data?.output
  return typeof output === 'string' ? output : ''
}

function StatusTags({ status }: { status: NginxStatus }) {
  return (
    <Stack gap={2} className="mt-3 small">
      <div>
        <span className="text-secondary">组件安装：</span>
        {status.installed ? <Badge bg="primary">已安装</Badge> : <Badge bg="secondary">未安装</Badge>}
      </div>
      {status.installed && (
        <div>
          <span className="text-secondary">服务 {status.serviceName}：</span>
          {status.serviceActive ? <Badge bg="success">运行中</Badge> : <Badge bg="secondary">未运行</Badge>}
        </div>
      )}
      <div><span className="text-secondary">平台：</span>{status.target || status.platform}</div>
      <div>
        <span className="text-secondary">安装方式：</span>
        {status.installer === 'chroot'
          ? 'chroot 发行包（systemd）'
          : status.installer === 'winsw'
            ? 'nginx.org 官方包（WinSW 服务）'
            : '当前平台不支持自动安装'}
      </div>
    </Stack>
  )
}

// Linux 解包 chroot rootfs 要一两分钟，用 SSE 推进度；Windows 官方包只有 2.7 MB，一次性 POST 即可。
function InstallPanel({ status }: { status: NginxStatus }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [installOutput, setInstallOutput] = useState('')
  const [lastProgress, setLastProgress] = useState('')
  const [optionsOpen, setOptionsOpen] = useState(false)
  const chroot = status.installer === 'chroot'
  const buttonLabel = status.installed ? '重新安装 Nginx' : '安装 Nginx'

  const refreshStatus = async () => {
    await queryClient.invalidateQueries({ queryKey: ['nginx-status'] })
    void queryClient.invalidateQueries({ queryKey: ['nginx-conf-list'] })
  }

  const chrootMutation = useMutation({
    mutationFn: (options: NginxInstallOptions) =>
      installNginxChroot(options, line => {
        setLastProgress(line)
        setInstallOutput(current => `${current}${line}\n`)
      }),
    onMutate: () => {
      setInstallOutput('')
      setLastProgress('')
    },
    onSuccess: async () => {
      await refreshStatus()
      toast.success('Nginx 安装成功')
    },
    onError: (error: ApiError | Error) => {
      setInstallOutput(outputOf(error))
      if (error.name === 'AbortError') {
        void refreshStatus()
        return
      }
      toast.error(error.message)
    },
  })

  const bundleMutation = useMutation({
    mutationFn: (options: NginxInstallOptions) =>
      installNginx({ installPath: options.installPath, port: options.port }),
    onSuccess: async data => {
      setInstallOutput(data.output ?? '')
      await refreshStatus()
      toast.success('Nginx 安装成功')
    },
    onError: (error: ApiError) => {
      setInstallOutput(outputOf(error))
      toast.error(error.message)
    },
  })

  const pending = chrootMutation.isPending || bundleMutation.isPending

  return (
    <>
      <Button
        className="w-100"
        title={status.canInstall ? undefined : `当前系统（${status.target || status.platform}）不支持自动安装`}
        disabled={!status.canInstall || pending}
        onClick={() => setOptionsOpen(true)}
      >
        {pending ? (chroot ? '安装中，解包与启动约 1–3 分钟…' : '安装中...') : buttonLabel}
      </Button>
      <NginxInstallModal
        show={optionsOpen}
        status={status}
        submitLabel={buttonLabel}
        onCancel={() => setOptionsOpen(false)}
        onSubmit={options => {
          setOptionsOpen(false)
          if (chroot) chrootMutation.mutate(options)
          else bundleMutation.mutate(options)
        }}
      />
      {chrootMutation.isPending && lastProgress && (
        <p className="text-secondary text-center small mt-2 mb-0">{lastProgress}</p>
      )}
      {installOutput && (
        <div className="mt-3">
          <div className="text-secondary small">安装日志</div>
          <pre className="mt-2 overflow-auto rounded bg-light p-3 small" style={{ maxHeight: 240 }}>{installOutput}</pre>
        </div>
      )}
    </>
  )
}

// 自动安装的实例由 systemd 或 WinSW 托管，因此在配置与站点文件之上给出一行服务信息与操作入口。
function InstanceBar({ status }: { status: NginxStatus }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [installOpen, setInstallOpen] = useState(false)

  const serviceMutation = useMutation({
    mutationFn: (action: NginxServiceAction) => controlNginxService(action),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['nginx-status'] })
      toast.success('操作完成')
    },
    onError: error => toast.error(error.message),
  })

  return (
    <div className="d-flex flex-wrap align-items-center justify-content-between gap-2 rounded border p-2 small">
      <div className="d-flex flex-wrap align-items-center gap-3">
        <span>
          <span className="text-secondary">服务 {status.serviceName}：</span>
          {status.serviceActive ? <Badge bg="success">运行中</Badge> : <Badge bg="secondary">未运行</Badge>}
        </span>
        {status.engineVersion && <span className="text-secondary">Nginx {status.engineVersion}</span>}
        {status.bundleVersion && <span className="text-secondary">安装包 {status.bundleVersion}</span>}
        <span className="text-secondary">配置目录 {status.confDir}</span>
      </div>
      <div className="d-flex flex-wrap gap-2">
        {status.serviceActive ? (
          <>
            <Button
              size="sm"
              variant="outline-primary"
              disabled={serviceMutation.isPending}
              onClick={() => serviceMutation.mutate('reload')}
            >
              重载配置
            </Button>
            <ConfirmButton
              title="确认重启 Nginx 服务？期间站点会短暂不可访问。"
              onConfirm={() => serviceMutation.mutate('restart')}
            >
              <Button size="sm" variant="outline-primary" disabled={serviceMutation.isPending}>重启</Button>
            </ConfirmButton>
            <ConfirmButton
              title="确认停止 Nginx 服务？所有站点将无法访问。"
              onConfirm={() => serviceMutation.mutate('stop')}
            >
              <Button size="sm" variant="outline-danger" disabled={serviceMutation.isPending}>停止</Button>
            </ConfirmButton>
          </>
        ) : (
          <Button
            size="sm"
            variant="outline-success"
            disabled={serviceMutation.isPending}
            onClick={() => serviceMutation.mutate('start')}
          >
            启动
          </Button>
        )}
        <Button size="sm" variant="outline-secondary" onClick={() => setInstallOpen(current => !current)}>
          {installOpen ? '收起安装选项' : '重新安装'}
        </Button>
      </div>
      {installOpen && (
        <div className="w-100">
          <p className="text-secondary small mt-2 mb-2">
            重新安装会覆盖运行环境并重新注册服务，配置目录、站点目录与证书目录中的内容会保留。
          </p>
          <InstallPanel status={status} />
        </div>
      )}
    </div>
  )
}

function ExternalHomeForm({ status, compact }: { status: NginxStatus; compact?: boolean }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { register, handleSubmit, reset, formState: { errors } } = useForm<{ nginxHome: string }>({
    defaultValues: { nginxHome: status.nginxHome },
  })

  useEffect(() => {
    reset({ nginxHome: status.nginxHome })
  }, [status.nginxHome, reset])

  const mutation = useMutation({
    mutationFn: ({ nginxHome }: { nginxHome: string }) => saveNginxHome(nginxHome.trim()),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['nginx-status'] })
      void queryClient.invalidateQueries({ queryKey: ['nginx-conf-list'] })
      toast.success('保存成功')
    },
    onError: error => toast.error(error.message),
  })

  return (
    <Form onSubmit={handleSubmit(values => mutation.mutate(values))}>
      <Stack direction={compact ? 'horizontal' : 'vertical'} gap={2} className={compact ? 'align-items-start flex-wrap' : ''}>
        <Form.Group className="flex-fill">
          {!compact && <Form.Label>外部 Nginx 安装目录</Form.Label>}
          <Form.Control
            placeholder="例如 /usr/local/nginx"
            isInvalid={Boolean(errors.nginxHome)}
            {...register('nginxHome', { required: '请输入安装目录' })}
          />
          <Form.Control.Feedback type="invalid">{errors.nginxHome?.message}</Form.Control.Feedback>
          {!compact && (
            <Form.Text className="text-secondary">
              指向已有的 Nginx 目录，JarMaster 只编辑其中的 conf/nginx.conf 与 html，不接管服务的启停。
            </Form.Text>
          )}
        </Form.Group>
        <Button type="submit" variant={compact ? 'outline-primary' : 'outline-secondary'} disabled={mutation.isPending}>
          {mutation.isPending && <Spinner animation="border" size="sm" className="me-1" />}
          保存目录
        </Button>
      </Stack>
    </Form>
  )
}

function ConfEditorModal({ name, isNew, onClose }: { name: string; isNew: boolean; onClose: () => void }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [content, setContent] = useState<string>()
  const [fileName, setFileName] = useState(name)
  const [output, setOutput] = useState('')
  const query = useQuery({
    queryKey: ['nginx-conf', name],
    queryFn: () => getNginxConf(name),
    enabled: !isNew,
  })

  const mutation = useMutation({
    mutationFn: (reload: boolean) => saveNginxConf(fileName.trim(), content ?? query.data ?? '', reload),
    onSuccess: async (data, reload) => {
      setOutput(data.output ?? '')
      await queryClient.invalidateQueries({ queryKey: ['nginx-conf-list'] })
      void queryClient.invalidateQueries({ queryKey: ['nginx-conf', fileName.trim()] })
      toast.success(reload ? '已保存并重载' : '保存成功')
      if (!reload) onClose()
    },
    onError: (error: ApiError) => {
      setOutput(outputOf(error))
      toast.error(error.message)
    },
  })

  const loading = !isNew && query.isLoading

  return (
    <Modal show onHide={onClose} size="xl">
      <Modal.Header closeButton>
        <Modal.Title as="h5">{isNew ? '新建配置文件' : name}</Modal.Title>
      </Modal.Header>
      <Modal.Body>
        {loading ? <CenteredSpin variant="modal" /> : query.error ? (
          <Alert variant="danger">{query.error.message}</Alert>
        ) : (
          <>
            {isNew && (
              <Form.Group className="mb-3">
                <Form.Label>文件名</Form.Label>
                <Form.Control
                  autoFocus
                  placeholder="例如 example.conf"
                  value={fileName}
                  onChange={event => setFileName(event.target.value)}
                />
                <Form.Text className="text-secondary">
                  只能包含字母、数字、下划线、点和连字符，并以 .conf 结尾。
                </Form.Text>
              </Form.Group>
            )}
            <Editor
              height="60vh"
              language="nginx"
              theme="vs-dark"
              value={content ?? query.data ?? ''}
              onChange={value => setContent(value ?? '')}
              options={{ minimap: { enabled: false }, wordWrap: 'on' }}
            />
            {output && (
              <pre className="mt-3 mb-0 overflow-auto rounded bg-light p-3 small" style={{ maxHeight: 160 }}>{output}</pre>
            )}
          </>
        )}
      </Modal.Body>
      <Modal.Footer>
        <Button variant="secondary" onClick={onClose}>关闭</Button>
        <Button
          variant="outline-primary"
          disabled={mutation.isPending || loading}
          onClick={() => mutation.mutate(false)}
        >
          仅保存
        </Button>
        <Button
          variant="primary"
          disabled={mutation.isPending || loading}
          onClick={() => mutation.mutate(true)}
        >
          {mutation.isPending && <Spinner animation="border" size="sm" className="me-1" />}
          保存并重载
        </Button>
      </Modal.Footer>
    </Modal>
  )
}

function ConfPanel({ status }: { status: NginxStatus }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [editing, setEditing] = useState<{ name: string; isNew: boolean }>()
  const [testOutput, setTestOutput] = useState('')
  const query = useQuery({ queryKey: ['nginx-conf-list'], queryFn: listNginxConf })

  const testMutation = useMutation({
    mutationFn: testNginxConf,
    onSuccess: data => {
      setTestOutput(data.output || '配置检查通过')
      toast.success('配置检查通过')
    },
    onError: (error: ApiError) => {
      setTestOutput(outputOf(error) || error.message)
      toast.error(error.message)
    },
  })

  const deleteMutation = useMutation({
    mutationFn: (name: string) => deleteNginxConf(name),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['nginx-conf-list'] })
      toast.success('删除成功')
    },
    onError: error => toast.error(error.message),
  })

  return (
    <Stack gap={3} className="w-100">
      <Stack direction="horizontal" gap={2} className="flex-wrap">
        <span className="text-secondary small">{status.confDir}</span>
        <div className="ms-auto d-flex gap-2">
          <Button
            size="sm"
            variant="outline-secondary"
            disabled={testMutation.isPending}
            onClick={() => testMutation.mutate()}
          >
            {testMutation.isPending && <Spinner animation="border" size="sm" className="me-1" />}
            语法检查
          </Button>
          {status.editable && (
            <Button size="sm" variant="primary" onClick={() => setEditing({ name: '', isNew: true })}>
              新建配置
            </Button>
          )}
        </div>
      </Stack>
      {status.confMode === 'single' && (
        <Alert variant="secondary" className="mb-0 small">
          外部 Nginx 只暴露 conf/nginx.conf。通过 JarMaster 安装后会切换到 conf.d 多文件管理。
        </Alert>
      )}
      {testOutput && (
        <pre className="mb-0 overflow-auto rounded bg-light p-3 small" style={{ maxHeight: 160 }}>{testOutput}</pre>
      )}
      {query.error ? (
        <Alert variant="danger">{query.error.message}</Alert>
      ) : (
        <DataTable<NginxConfFile>
          loading={query.isLoading}
          dataSource={query.data?.obj}
          rowKey="name"
          pagination={false}
          locale={{ emptyText: '配置目录为空，点击「新建配置」添加站点' }}
          columns={[
            { title: '文件名', dataIndex: 'name' },
            { title: '大小', dataIndex: 'size', width: 120, render: value => `${Number(value ?? 0)} B` },
            { title: '修改时间', dataIndex: 'modified', width: 200 },
            {
              title: '操作',
              width: 180,
              render: (_, file) => (
                <Stack direction="horizontal" gap={2}>
                  <Button
                    size="sm"
                    variant="outline-primary"
                    onClick={() => setEditing({ name: file.name, isNew: false })}
                  >
                    编辑
                  </Button>
                  {status.editable && (
                    <ConfirmButton
                      title={`确认删除 ${file.name}？删除后需要重载才会生效。`}
                      okText="删除"
                      onConfirm={() => deleteMutation.mutate(file.name)}
                    >
                      <Button size="sm" variant="outline-danger" disabled={deleteMutation.isPending}>删除</Button>
                    </ConfirmButton>
                  )}
                </Stack>
              ),
            },
          ]}
        />
      )}
      {editing && (
        <ConfEditorModal name={editing.name} isNew={editing.isNew} onClose={() => setEditing(undefined)} />
      )}
    </Stack>
  )
}

// 既没有装过、也没填外部目录时的引导页。
function SetupPanel({ status }: { status: NginxStatus }) {
  return (
    <div className="d-flex h-100 align-items-center justify-content-center p-4">
      <Card className="w-100" style={{ maxWidth: 560 }}>
        <Card.Header>Nginx 状态</Card.Header>
        <Card.Body>
          <div className="text-center mb-3">
            <h5 className="text-warning mb-1">尚未管理任何 Nginx</h5>
            <p className="text-secondary mb-0">可以让 JarMaster 装一个，或指向已有的 Nginx 目录</p>
          </div>
          <StatusTags status={status} />
          <div className="mt-4">
            <InstallPanel status={status} />
            {!status.canInstall && (
              <p className="text-secondary small mt-2 mb-0">
                自动安装只支持 linux-amd64（chroot 发行包）与 windows-amd64（nginx.org 官方包）。
              </p>
            )}
          </div>
          <div className="text-center text-secondary my-3"><span className="px-2 bg-white">或</span><hr className="mt-n3" /></div>
          <ExternalHomeForm status={status} />
        </Card.Body>
      </Card>
    </div>
  )
}

export function NginxPage() {
  const [tab, setTab] = useState('conf')
  const statusQuery = useQuery({ queryKey: ['nginx-status'], queryFn: getNginxStatus })

  if (statusQuery.isLoading) {
    return <CenteredSpin variant="page" />
  }
  if (statusQuery.error) {
    return <Alert variant="danger">{statusQuery.error.message}</Alert>
  }
  const status = statusQuery.data
  if (!status) {
    return <Alert variant="danger">无法获取 Nginx 状态</Alert>
  }
  if (status.mode === 'none') {
    return <SetupPanel status={status} />
  }

  const showCerts = status.mode !== 'external'

  return (
    <Stack gap={3} className="w-100">
      {status.installed ? (
        <InstanceBar status={status} />
      ) : (
        <div className="rounded border p-2">
          <div className="text-secondary small mb-2">
            正在管理外部 Nginx {status.installPath}，其启停由操作系统负责。
          </div>
          <ExternalHomeForm status={status} compact />
        </div>
      )}
      <Nav variant="tabs" activeKey={tab} onSelect={key => setTab(key ?? 'conf')}>
        <Nav.Item><Nav.Link eventKey="conf">配置文件</Nav.Link></Nav.Item>
        <Nav.Item><Nav.Link eventKey="www">站点文件</Nav.Link></Nav.Item>
        {showCerts && <Nav.Item><Nav.Link eventKey="certs">证书</Nav.Link></Nav.Item>}
      </Nav>
      {tab === 'conf' && <ConfPanel status={status} />}
      {tab === 'www' && <NginxFiles root="www" rootLabel="站点根目录" />}
      {tab === 'certs' && showCerts && <NginxFiles root="certs" rootLabel="证书目录" allowArchive={false} />}
    </Stack>
  )
}
