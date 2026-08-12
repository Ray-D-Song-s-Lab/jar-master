import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Card, Descriptions, Divider, Form, Input, InputNumber, Result, Spin, Tag, Tooltip, Typography } from 'antd'
import { useState } from 'react'
import { ApiError } from '../../api/error.ts'
import { getRabbitmqStatus, installRabbitmq, saveRabbitmqConnection } from './api.ts'
import type { RabbitmqStatus } from './api.ts'

function StatusTags({ status }: { status: RabbitmqStatus }) {
  return (
    <Descriptions column={1} size="small" className="mt-4">
      <Descriptions.Item label="连接状态">
        {status.available ? <Tag color="success">可用</Tag> : <Tag color="warning">不可用</Tag>}
      </Descriptions.Item>
      <Descriptions.Item label="组件安装">
        {status.installed ? <Tag color="blue">已安装</Tag> : <Tag>未安装</Tag>}
      </Descriptions.Item>
      <Descriptions.Item label="延时消息插件">
        {status.delayedPluginEnabled ? <Tag color="success">已启用</Tag> : <Tag color="default">未启用</Tag>}
      </Descriptions.Item>
      <Descriptions.Item label="平台">{status.target ?? status.platform ?? '-'}</Descriptions.Item>
      <Descriptions.Item label="安装路径">{status.installPath ?? '-'}</Descriptions.Item>
    </Descriptions>
  )
}

function UnavailablePanel({ status }: { status: RabbitmqStatus }) {
  const [form] = Form.useForm<{ host: string; port: number }>()
  const [installOutput, setInstallOutput] = useState('')
  const { message } = App.useApp()
  const queryClient = useQueryClient()

  const reconnectMutation = useMutation({
    mutationFn: (values: { host: string; port: number }) =>
      saveRabbitmqConnection(values.host.trim(), String(values.port)),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['rabbitmq-status'] })
      message.success('连接配置已保存')
    },
    onError: error => message.error(error.message),
  })

  const installMutation = useMutation({
    mutationFn: () => installRabbitmq(line => setInstallOutput(current => `${current}${line}\n`)),
    onMutate: () => setInstallOutput(''),
    onSuccess: async data => {
      setInstallOutput(data.output ?? '')
      await queryClient.invalidateQueries({ queryKey: ['rabbitmq-status'] })
      message.success('RabbitMQ 安装成功')
    },
    onError: (error: ApiError | Error) => {
      setInstallOutput(typeof (error as ApiError).data?.output === 'string' ? (error as ApiError).data!.output as string : '')
      if (error.name === 'AbortError') {
        message.error('安装超时，请查看下方安装日志或刷新页面后重试')
        return
      }
      message.error(error.message)
    },
  })

  return (
    <div className="flex h-full items-center justify-center p-4">
      <Card className="w-full max-w-lg" title="RabbitMQ 状态">
        <Result
          className="!px-0 !pb-4"
          status="warning"
          title="未侦测到可用 RabbitMQ 服务"
          subTitle={`当前侦测地址：${status.host}:${status.port}`}
        />
        <StatusTags status={status} />
        <Form
          className="mt-4"
          form={form}
          layout="vertical"
          requiredMark={false}
          initialValues={{ host: status.host || 'localhost', port: Number(status.port) || 5672 }}
          onFinish={values => reconnectMutation.mutate(values)}
        >
          <Form.Item label="地址" name="host" rules={[{ required: true, message: '请输入地址' }]}>
            <Input placeholder="localhost" />
          </Form.Item>
          <Form.Item
            label="端口"
            name="port"
            rules={[
              { required: true, message: '请输入端口' },
              { type: 'number', min: 1, max: 65535 },
            ]}
          >
            <InputNumber className="!w-full" min={1} max={65535} />
          </Form.Item>
          <Button type="primary" htmlType="submit" loading={reconnectMutation.isPending} block>
            保存并重连
          </Button>
        </Form>

        <Divider plain>或</Divider>

        <Typography.Paragraph type="secondary" className="text-center">
          {status.installed
            ? `本地已安装组件（${status.target ?? status.platform}），可重新安装并启动`
            : `可尝试自动安装（${status.target ?? status.platform}）`}
        </Typography.Paragraph>
        <Tooltip title={status.canInstall ? undefined : `当前系统（${status.target}）不支持自动安装`}>
          <Button
            block
            loading={installMutation.isPending}
            disabled={!status.canInstall}
            onClick={() => installMutation.mutate()}
          >
            {installMutation.isPending ? '安装中，请勿关闭页面…' : '安装 RabbitMQ（含延时插件）'}
          </Button>
        </Tooltip>

        {installOutput && (
          <Typography.Paragraph className="!mt-4 !mb-0">
            <Typography.Text type="secondary">安装日志</Typography.Text>
            <pre className="mt-2 max-h-40 overflow-auto rounded bg-black/5 p-3 text-xs whitespace-pre-wrap">
              {installOutput}
            </pre>
          </Typography.Paragraph>
        )}
      </Card>
    </div>
  )
}

function AvailablePanel({ status }: { status: RabbitmqStatus }) {
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const [installOutput, setInstallOutput] = useState('')

  const reinstallMutation = useMutation({
    mutationFn: () => installRabbitmq(line => setInstallOutput(current => `${current}${line}\n`)),
    onMutate: () => setInstallOutput(''),
    onSuccess: async data => {
      setInstallOutput(data.output ?? '')
      await queryClient.invalidateQueries({ queryKey: ['rabbitmq-status'] })
      message.success('操作完成')
    },
    onError: (error: ApiError | Error) => {
      setInstallOutput(typeof (error as ApiError).data?.output === 'string' ? (error as ApiError).data!.output as string : '')
      if (error.name === 'AbortError') {
        message.error('安装超时，请查看下方安装日志或刷新页面后重试')
        return
      }
      message.error(error.message)
    },
  })

  return (
    <div className="flex h-full items-center justify-center p-4">
      <Card className="w-full max-w-lg" title="RabbitMQ 状态">
        <Result status="success" title="RabbitMQ 服务可用" subTitle={`${status.host}:${status.port}`} />
        <StatusTags status={status} />
        <Button
          className="mt-4"
          block
          loading={reinstallMutation.isPending}
          disabled={!status.canInstall}
          onClick={() => reinstallMutation.mutate()}
        >
          {reinstallMutation.isPending ? '安装中，请勿关闭页面…' : '重新安装'}
        </Button>
        {installOutput && (
          <pre className="mt-4 max-h-40 overflow-auto rounded bg-black/5 p-3 text-xs whitespace-pre-wrap">
            {installOutput}
          </pre>
        )}
      </Card>
    </div>
  )
}

export function RabbitmqPage() {
  const statusQuery = useQuery({ queryKey: ['rabbitmq-status'], queryFn: getRabbitmqStatus, refetchInterval: 10000 })

  if (statusQuery.isLoading) {
    return (
      <div className="flex h-full items-center justify-center">
        <Spin size="large" />
      </div>
    )
  }

  if (statusQuery.isError || !statusQuery.data) {
    return <Alert type="error" message="无法获取 RabbitMQ 状态" className="m-4" />
  }

  const status = statusQuery.data
  if (!status.open) {
    return <Alert type="info" message="RabbitMQ 管理未开启" className="m-4" />
  }

  if (status.available) {
    return <AvailablePanel status={status} />
  }

  return <UnavailablePanel status={status} />
}
