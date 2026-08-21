import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Badge, Button, Card, Col, Row, Stack } from 'react-bootstrap'
import { ApiError } from '../../api/error.ts'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { PasswordModal } from '../shared/password-modal.tsx'
import { useToast } from '../shared/use-toast.ts'
import { DB_META, changeDbPassword, controlDbService, getDbCredentials, getDbStatus, installDatabase } from './api.ts'
import type { DbCredentials, DbInstallOptions, DbKind, DbMeta, DbStatus } from './api.ts'
import { ConnectionForm } from './connection-form.tsx'
import { DbInstallModal } from './db-install-modal.tsx'
import { MySQLBackupPanel } from './mysql-backup-panel.tsx'
import { PostgresBackupPanel } from './postgres-backup-panel.tsx'

function InfoRow({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="d-flex justify-content-between gap-3 py-1 border-bottom">
      <span className="text-secondary flex-shrink-0">{label}</span>
      <span className="text-end text-break">{children}</span>
    </div>
  )
}

function StatusTags({ status }: { status: DbStatus }) {
  return (
    <Stack gap={2} className="mt-3 small">
      <div>
        <span className="text-secondary">连接状态：</span>
        {status.available ? <Badge bg="success">可用</Badge> : <Badge bg="warning">不可用</Badge>}
      </div>
      <div>
        <span className="text-secondary">组件安装：</span>
        {status.installed ? <Badge bg="primary">已安装</Badge> : <Badge bg="secondary">未安装</Badge>}
      </div>
      <div>
        <span className="text-secondary">系统服务：</span>
        {status.serviceActive ? <Badge bg="success">运行中</Badge> : <Badge bg="secondary">未运行</Badge>}
      </div>
      <div><span className="text-secondary">平台：</span>{status.target ?? status.platform ?? '-'}</div>
      <div><span className="text-secondary">安装路径：</span>{status.installPath || '-'}</div>
      <div><span className="text-secondary">数据目录：</span>{status.dataPath || '-'}</div>
    </Stack>
  )
}

function InstallPanel({ meta, status }: { meta: DbMeta; status: DbStatus }) {
  const [installOutput, setInstallOutput] = useState('')
  const [lastProgress, setLastProgress] = useState('')
  const [optionsOpen, setOptionsOpen] = useState(false)
  const toast = useToast()
  const queryClient = useQueryClient()
  const buttonLabel = status.installed ? `重新安装 ${meta.label}` : `安装 ${meta.label}`

  const installMutation = useMutation({
    mutationFn: (options: DbInstallOptions) =>
      installDatabase(meta.kind, options, line => {
        setLastProgress(line)
        setInstallOutput(current => `${current}${line}\n`)
      }),
    onMutate: () => {
      setInstallOutput('')
      setLastProgress('')
    },
    onSuccess: async () => {
      void queryClient.invalidateQueries({ queryKey: ['db-status', meta.kind] })
      toast.success(`${meta.label} 安装成功`)
    },
    onError: (error: ApiError | Error) => {
      const output = (error as ApiError).data?.output
      setInstallOutput(typeof output === 'string' ? output : '')
      if (error.name === 'AbortError') {
        void queryClient.invalidateQueries({ queryKey: ['db-status', meta.kind] })
        return
      }
      toast.error(error.message)
    },
  })

  return (
    <>
      <Button
        className="w-100"
        title={status.canInstall ? undefined : `当前系统（${status.target}）不支持自动安装，仅支持 linux-amd64`}
        disabled={!status.canInstall || installMutation.isPending}
        onClick={() => setOptionsOpen(true)}
      >
        {installMutation.isPending ? '安装中，解包与初始化约 2–5 分钟…' : buttonLabel}
      </Button>
      <DbInstallModal
        show={optionsOpen}
        meta={meta}
        status={status}
        submitLabel={buttonLabel}
        onCancel={() => setOptionsOpen(false)}
        onSubmit={options => {
          setOptionsOpen(false)
          installMutation.mutate(options)
        }}
      />
      {installMutation.isPending && lastProgress && (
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

function UnavailablePanel({ meta, status }: { meta: DbMeta; status: DbStatus }) {
  return (
    <div className="d-flex h-100 align-items-center justify-content-center p-4">
      <Card className="w-100" style={{ maxWidth: 620 }}>
        <Card.Header>{meta.label} 状态</Card.Header>
        <Card.Body>
          <div className="text-center mb-4">
            <h5 className="text-warning">未侦测到可用 {meta.label} 服务</h5>
            <p className="text-secondary mb-0">当前侦测地址：{status.host}:{status.port}</p>
          </div>
          <StatusTags status={status} />
          <div className="mt-4">
            <ConnectionForm meta={meta} status={status} />
          </div>
          <div className="text-center text-secondary my-3">
            <span className="px-2 bg-white">或</span>
            <hr className="mt-n3" />
          </div>
          <p className="text-secondary text-center small">
            {status.installed
              ? `本地已安装组件（${status.target ?? status.platform}），可重新安装并启动`
              : `可尝试自动安装（离线 chroot 包，仅支持 linux-amd64，需 root）`}
          </p>
          <InstallPanel meta={meta} status={status} />
        </Card.Body>
      </Card>
    </div>
  )
}

function CredentialsCard({ meta, status }: { meta: DbMeta; status: DbStatus }) {
  const [revealed, setRevealed] = useState(false)
  const [passwordOpen, setPasswordOpen] = useState(false)
  const toast = useToast()
  const queryClient = useQueryClient()
  const credentialsQuery = useQuery({
    queryKey: ['db-credentials', meta.kind],
    queryFn: () => getDbCredentials(meta.kind),
    enabled: revealed,
  })
  const passwordMutation = useMutation({
    mutationFn: (password: string) => changeDbPassword(meta.kind, password),
    onSuccess: async (result, password) => {
      queryClient.setQueryData<DbCredentials>(['db-credentials', meta.kind], credentials =>
        credentials ? { ...credentials, password } : credentials,
      )
      await queryClient.invalidateQueries({ queryKey: ['db-status', meta.kind] })
      await queryClient.invalidateQueries({ queryKey: ['db-credentials', meta.kind] })
      if (result?.warning) {
        toast.error(`密码已修改，但凭据文件写入失败：${result.warning}`)
      } else {
        toast.success('密码已修改')
      }
      setPasswordOpen(false)
    },
    onError: error => toast.error(error.message),
  })

  return (
    <Card className="h-100">
      <Card.Header className="d-flex justify-content-between align-items-center">
        <span>连接凭据</span>
        <Button size="sm" variant="outline-primary" onClick={() => setPasswordOpen(true)}>修改密码</Button>
      </Card.Header>
      <Card.Body className="small">
        <InfoRow label="用户名">{status.user}</InfoRow>
        <InfoRow label="密码">
          {revealed
            ? credentialsQuery.isLoading
              ? '读取中…'
              : credentialsQuery.isError
                ? <span className="text-danger">{credentialsQuery.error.message}</span>
                : <code>{credentialsQuery.data?.password}</code>
            : '••••••••'}
        </InfoRow>
        <InfoRow label="凭据文件">{status.credentialsPath}</InfoRow>
        <div className="mt-3 d-flex gap-2">
          <Button size="sm" variant="outline-secondary" onClick={() => setRevealed(current => !current)}>
            {revealed ? '隐藏密码' : '显示密码'}
          </Button>
          {revealed && credentialsQuery.data?.password && (
            <Button
              size="sm"
              variant="outline-secondary"
              onClick={() => void navigator.clipboard?.writeText(credentialsQuery.data.password)}
            >
              复制密码
            </Button>
          )}
        </div>
      </Card.Body>
      <PasswordModal
        show={passwordOpen}
        title={`修改 ${status.user} 密码`}
        hint="密码会同时更新到数据库、JarMaster 配置与凭据文件；已经使用旧密码的应用需要同步修改。"
        pending={passwordMutation.isPending}
        onClose={() => setPasswordOpen(false)}
        onSubmit={password => passwordMutation.mutate(password)}
      />
    </Card>
  )
}

function ServiceCard({ meta, status }: { meta: DbMeta; status: DbStatus }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const serviceMutation = useMutation({
    mutationFn: (action: 'start' | 'stop' | 'restart') => controlDbService(meta.kind, action),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['db-status', meta.kind] })
      toast.success('操作完成')
    },
    onError: error => toast.error(error.message),
  })

  return (
    <Card className="h-100">
      <Card.Header>系统服务</Card.Header>
      <Card.Body className="small">
        <InfoRow label="服务名">{status.serviceName}</InfoRow>
        <InfoRow label="运行状态">
          {status.serviceActive ? <Badge bg="success">运行中</Badge> : <Badge bg="secondary">未运行</Badge>}
        </InfoRow>
        <InfoRow label="安装包版本">{status.bundleVersion || '-'}</InfoRow>
        <div className="mt-3 d-flex gap-2">
          <Button
            size="sm"
            variant="outline-success"
            disabled={serviceMutation.isPending || status.serviceActive}
            onClick={() => serviceMutation.mutate('start')}
          >
            启动
          </Button>
          <ConfirmButton
            title={`确认重启 ${meta.label} 服务？期间连接会短暂中断。`}
            onConfirm={() => serviceMutation.mutate('restart')}
          >
            <Button size="sm" variant="outline-primary" disabled={serviceMutation.isPending}>重启</Button>
          </ConfirmButton>
          <ConfirmButton
            title={`确认停止 ${meta.label} 服务？依赖它的应用将无法访问数据库。`}
            onConfirm={() => serviceMutation.mutate('stop')}
          >
            <Button size="sm" variant="outline-danger" disabled={serviceMutation.isPending || !status.serviceActive}>
              停止
            </Button>
          </ConfirmButton>
        </div>
      </Card.Body>
    </Card>
  )
}

function Console({ meta, status }: { meta: DbMeta; status: DbStatus }) {
  const [reinstallOpen, setReinstallOpen] = useState(false)
  const queryClient = useQueryClient()

  return (
    <Stack gap={3}>
      <div className="d-flex justify-content-between align-items-center">
        <div>
          <h5 className="mb-1">{meta.label}</h5>
          <div className="text-secondary small">
            {status.engineVersion ? `${status.engineVersion} · ` : ''}
            {status.host}:{status.port}
          </div>
        </div>
        <div className="d-flex gap-2">
          <Button
            variant="outline-secondary"
            size="sm"
            onClick={() => void queryClient.invalidateQueries({ queryKey: ['db-status', meta.kind] })}
          >
            <i className="bi bi-arrow-clockwise me-1" />
            刷新
          </Button>
          <Button variant="outline-primary" size="sm" onClick={() => setReinstallOpen(current => !current)}>
            {reinstallOpen ? '收起安装选项' : '重新安装'}
          </Button>
        </div>
      </div>

      <Row className="g-3">
        <Col md={6}>
          <Card className="h-100">
            <Card.Header>连接信息</Card.Header>
            <Card.Body className="small">
              <InfoRow label="地址">{status.host}:{status.port}</InfoRow>
              <InfoRow label="安装路径">{status.installPath}</InfoRow>
              <InfoRow label="数据目录">{status.dataPath}</InfoRow>
              <InfoRow label="版本">{status.engineVersion || '-'}</InfoRow>
              <div className="mt-3">
                <ConnectionForm meta={meta} status={status} />
              </div>
            </Card.Body>
          </Card>
        </Col>
        <Col md={6}>
          <Stack gap={3}>
            <CredentialsCard meta={meta} status={status} />
            <ServiceCard meta={meta} status={status} />
          </Stack>
        </Col>
      </Row>

      {reinstallOpen && (
        <Card>
          <Card.Header>重新安装</Card.Header>
          <Card.Body>
            <p className="text-secondary small">
              重新安装会覆盖 chroot 运行环境并重新注册服务，数据目录中的数据会保留；也可以用它修改端口与
              {meta.listenLabel}。
            </p>
            <InstallPanel meta={meta} status={status} />
          </Card.Body>
        </Card>
      )}

      {meta.kind === 'mysql' && <MySQLBackupPanel />}
      {meta.kind === 'postgres' && <PostgresBackupPanel />}
    </Stack>
  )
}

export function DatabasePage({ kind }: { kind: DbKind }) {
  const meta = DB_META[kind]
  const statusQuery = useQuery({
    queryKey: ['db-status', kind],
    queryFn: () => getDbStatus(kind),
    refetchInterval: 30000,
  })

  if (statusQuery.isLoading) {
    return <CenteredSpin variant="page" />
  }

  if (statusQuery.isError || !statusQuery.data) {
    return <Alert variant="danger" className="m-4">无法获取 {meta.label} 状态</Alert>
  }

  const status = statusQuery.data
  if (!status.open) {
    return <Alert variant="info" className="m-4">{meta.label} 管理未开启</Alert>
  }

  if (!status.available) {
    return <UnavailablePanel meta={meta} status={status} />
  }

  return <Console meta={meta} status={status} />
}
