import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Badge, Button, Card, Stack } from 'react-bootstrap'
import { useState } from 'react'
import { ApiError } from '../../api/error.ts'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { useToast } from '../shared/use-toast.ts'
import { getRabbitmqStatus, installRabbitmq } from './api.ts'
import type { RabbitmqStatus } from './api.ts'
import { RabbitmqInstallModal } from './rabbitmq-install-modal.tsx'
import type { RabbitmqInstallOptions } from './rabbitmq-install-modal.tsx'
import { InstallOptionsModal } from '../shared/install-options-modal.tsx'
import { ConnectionForm } from './connection-form.tsx'
import { ManagementConsole } from './management-console.tsx'

function StatusTags({ status }: { status: RabbitmqStatus }) {
  return (
    <Stack gap={2} className="mt-3 small">
      <div><span className="text-secondary">连接状态：</span>{status.available ? <Badge bg="success">可用</Badge> : <Badge bg="warning">不可用</Badge>}</div>
      <div><span className="text-secondary">管理接口：</span>{status.managementAvailable ? <Badge bg="success">可用</Badge> : <Badge bg="warning">不可用</Badge>}</div>
      <div><span className="text-secondary">组件安装：</span>{status.installed ? <Badge bg="primary">已安装</Badge> : <Badge bg="secondary">未安装</Badge>}</div>
      <div><span className="text-secondary">延时消息插件：</span>{status.delayedPluginEnabled ? <Badge bg="success">已启用</Badge> : <Badge bg="secondary">未启用</Badge>}</div>
      <div><span className="text-secondary">平台：</span>{status.target ?? status.platform ?? '-'}</div>
      <div><span className="text-secondary">安装路径：</span>{status.installPath ?? '-'}</div>
    </Stack>
  )
}

function InstallPanel({
  status,
  buttonLabel,
  pendingLabel,
  onSuccessMessage,
}: {
  status: RabbitmqStatus
  buttonLabel: string
  pendingLabel: string
  onSuccessMessage: string
}) {
  const [installOutput, setInstallOutput] = useState('')
  const [lastProgress, setLastProgress] = useState('')
  const [optionsOpen, setOptionsOpen] = useState(false)
  const toast = useToast()
  const queryClient = useQueryClient()

  const installMutation = useMutation({
    mutationFn: (options: RabbitmqInstallOptions) =>
      installRabbitmq(options, line => {
        setLastProgress(line)
        setInstallOutput(current => `${current}${line}\n`)
      }),
    onMutate: () => {
      setInstallOutput('')
      setLastProgress('')
    },
    onSuccess: async () => {
      void queryClient.invalidateQueries({ queryKey: ['rabbitmq-status'] })
      toast.success(onSuccessMessage)
    },
    onError: (error: ApiError | Error) => {
      setInstallOutput(typeof (error as ApiError).data?.output === 'string' ? (error as ApiError).data!.output as string : '')
      if (error.name === 'AbortError') {
        void queryClient.invalidateQueries({ queryKey: ['rabbitmq-status'] })
        return
      }
      toast.error(error.message)
    },
  })

  return (
    <>
      <Button
        className="w-100"
        title={status.canInstall ? undefined : `当前系统（${status.target}）不支持自动安装`}
        disabled={!status.canInstall || installMutation.isPending}
        onClick={() => setOptionsOpen(true)}
      >
        {installMutation.isPending ? pendingLabel : buttonLabel}
      </Button>
      {status.target === 'linux-amd64' ? <RabbitmqInstallModal
        show={optionsOpen}
        status={status}
        onCancel={() => setOptionsOpen(false)}
        onSubmit={options => {
          setOptionsOpen(false)
          installMutation.mutate(options)
        }}
      /> : <InstallOptionsModal show={optionsOpen} title={buttonLabel} currentPath={status.installPath} defaultPath={status.defaultInstallPath} submitLabel={buttonLabel} passwordHint="将写入 rabbitmq.conf 的 default_user / default_pass；留空则沿用 guest。" onCancel={() => setOptionsOpen(false)} onSubmit={options => { setOptionsOpen(false); installMutation.mutate(options) }} />}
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

function UnavailablePanel({ status }: { status: RabbitmqStatus }) {
  return (
    <div className="d-flex h-100 align-items-center justify-content-center p-4">
      <Card className="w-100" style={{ maxWidth: 620 }}>
        <Card.Header>RabbitMQ 状态</Card.Header>
        <Card.Body>
          <div className="text-center mb-4">
            <h5 className="text-warning">未侦测到可用 RabbitMQ 服务</h5>
            <p className="text-secondary mb-0">当前侦测地址：{status.host}:{status.port}</p>
          </div>
          <StatusTags status={status} />
          <div className="mt-4">
            <ConnectionForm status={status} />
          </div>
          <div className="text-center text-secondary my-3"><span className="px-2 bg-white">或</span><hr className="mt-n3" /></div>
          <p className="text-secondary text-center small">
            {status.installed
              ? `本地已安装组件（${status.target ?? status.platform}），可重新安装并启动`
              : `可尝试自动安装（${status.target ?? status.platform}，冷启动约 3–4 分钟）`}
          </p>
          <InstallPanel
            status={status}
            buttonLabel="安装 RabbitMQ（含延时插件）"
            pendingLabel="安装中，冷启动约 3–4 分钟…"
            onSuccessMessage="RabbitMQ 安装成功"
          />
        </Card.Body>
      </Card>
    </div>
  )
}

function ManagementUnavailablePanel({ status }: { status: RabbitmqStatus }) {
  return (
    <div className="d-flex h-100 align-items-center justify-content-center p-4">
      <Card className="w-100" style={{ maxWidth: 620 }}>
        <Card.Header>RabbitMQ 管理接口</Card.Header>
        <Card.Body>
          <div className="text-center mb-4">
            <h5 className="text-warning">Broker 已连通，但管理接口不可达</h5>
            <p className="text-secondary mb-0">
              管理地址：{status.host}:{status.managementPort}
            </p>
          </div>
          <Alert variant="warning" className="small mb-0">
            <div className="fw-semibold mb-1">可按以下顺序排查：</div>
            <ol className="mb-0 ps-3">
              <li>确认 rabbitmq_management 插件已启用（rabbitmq-plugins enable rabbitmq_management）</li>
              <li>确认管理端口（默认 15672）已监听且未被防火墙拦截</li>
              <li>确认用户名与密码正确；默认的 guest 账号只允许从本机访问</li>
              <li>插件启用后管理端口可能比 AMQP 端口晚就绪，可稍候重试</li>
            </ol>
          </Alert>
          <StatusTags status={status} />
          <div className="mt-4">
            <ConnectionForm status={status} />
          </div>
        </Card.Body>
      </Card>
    </div>
  )
}

export function RabbitmqPage() {
  const statusQuery = useQuery({ queryKey: ['rabbitmq-status'], queryFn: getRabbitmqStatus, refetchInterval: 30000 })

  if (statusQuery.isLoading) {
    return <CenteredSpin variant="page" />
  }

  if (statusQuery.isError || !statusQuery.data) {
    return <Alert variant="danger" className="m-4">无法获取 RabbitMQ 状态</Alert>
  }

  const status = statusQuery.data
  if (!status.open) {
    return <Alert variant="info" className="m-4">RabbitMQ 管理未开启</Alert>
  }

  if (!status.available) {
    return <UnavailablePanel status={status} />
  }

  if (!status.managementAvailable) {
    return <ManagementUnavailablePanel status={status} />
  }

  return <ManagementConsole status={status} />
}
