import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Badge, Button, Card, Form, Spinner, Stack } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { useState } from 'react'
import { ApiError } from '../../api/error.ts'
import { useToast } from '../shared/use-toast.ts'
import { getRabbitmqStatus, installRabbitmq, saveRabbitmqConnection } from './api.ts'
import type { RabbitmqStatus } from './api.ts'

function StatusTags({ status }: { status: RabbitmqStatus }) {
  return (
    <Stack gap={2} className="mt-3 small">
      <div><span className="text-secondary">连接状态：</span>{status.available ? <Badge bg="success">可用</Badge> : <Badge bg="warning">不可用</Badge>}</div>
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
  const toast = useToast()
  const queryClient = useQueryClient()

  const installMutation = useMutation({
    mutationFn: () =>
      installRabbitmq(line => {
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
        onClick={() => installMutation.mutate()}
      >
        {installMutation.isPending ? pendingLabel : buttonLabel}
      </Button>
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
  const toast = useToast()
  const queryClient = useQueryClient()
  const { register, handleSubmit, formState: { errors } } = useForm<{ host: string; port: number }>({
    defaultValues: { host: status.host || 'localhost', port: Number(status.port) || 5672 },
  })

  const reconnectMutation = useMutation({
    mutationFn: (values: { host: string; port: number }) =>
      saveRabbitmqConnection(values.host.trim(), String(values.port)),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['rabbitmq-status'] })
      toast.success('连接配置已保存')
    },
    onError: error => toast.error(error.message),
  })

  return (
    <div className="d-flex h-100 align-items-center justify-content-center p-4">
      <Card className="w-100" style={{ maxWidth: 520 }}>
        <Card.Header>RabbitMQ 状态</Card.Header>
        <Card.Body>
          <div className="text-center mb-4">
            <h5 className="text-warning">未侦测到可用 RabbitMQ 服务</h5>
            <p className="text-secondary mb-0">当前侦测地址：{status.host}:{status.port}</p>
          </div>
          <StatusTags status={status} />
          <Form className="mt-4" onSubmit={handleSubmit(values => reconnectMutation.mutate(values))}>
            <Form.Group className="mb-3">
              <Form.Label>地址</Form.Label>
              <Form.Control placeholder="localhost" isInvalid={Boolean(errors.host)} {...register('host', { required: '请输入地址' })} />
              <Form.Control.Feedback type="invalid">{errors.host?.message}</Form.Control.Feedback>
            </Form.Group>
            <Form.Group className="mb-3">
              <Form.Label>端口</Form.Label>
              <Form.Control type="number" isInvalid={Boolean(errors.port)} {...register('port', { required: true, valueAsNumber: true, min: 1, max: 65535 })} />
            </Form.Group>
            <Button type="submit" variant="primary" className="w-100" disabled={reconnectMutation.isPending}>保存并重连</Button>
          </Form>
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

function AvailablePanel({ status }: { status: RabbitmqStatus }) {
  return (
    <div className="d-flex h-100 align-items-center justify-content-center p-4">
      <Card className="w-100" style={{ maxWidth: 520 }}>
        <Card.Header>RabbitMQ 状态</Card.Header>
        <Card.Body>
          <div className="text-center mb-4">
            <h5 className="text-success">RabbitMQ 服务可用</h5>
            <p className="text-secondary mb-0">{status.host}:{status.port}</p>
          </div>
          <StatusTags status={status} />
          <div className="mt-4">
            <InstallPanel
              status={status}
              buttonLabel="重新安装"
              pendingLabel="安装中，冷启动约 3–4 分钟…"
              onSuccessMessage="操作完成"
            />
          </div>
        </Card.Body>
      </Card>
    </div>
  )
}

export function RabbitmqPage() {
  const statusQuery = useQuery({ queryKey: ['rabbitmq-status'], queryFn: getRabbitmqStatus, refetchInterval: 10000 })

  if (statusQuery.isLoading) {
    return (
      <div className="d-flex h-100 align-items-center justify-content-center">
        <Spinner animation="border" />
      </div>
    )
  }

  if (statusQuery.isError || !statusQuery.data) {
    return <Alert variant="danger" className="m-4">无法获取 RabbitMQ 状态</Alert>
  }

  const status = statusQuery.data
  if (!status.open) {
    return <Alert variant="info" className="m-4">RabbitMQ 管理未开启</Alert>
  }

  if (status.available) {
    return <AvailablePanel status={status} />
  }

  return <UnavailablePanel status={status} />
}
