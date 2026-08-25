import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Alert, Badge, Button, Form, Modal, Stack, Tab, Tabs } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { SingleSelect } from '../shared/multi-select.tsx'
import { useToast } from '../shared/use-toast.ts'
import { getRabbitmqCredentials, listVhosts } from './api.ts'
import { createVhost, deleteVhost } from './api.ts'
import type { RabbitmqStatus } from './api.ts'
import { BindingsTab } from './bindings-tab.tsx'
import { ExchangesTab } from './exchanges-tab.tsx'
import { OverviewTab } from './overview-tab.tsx'
import { QueuesTab } from './queues-tab.tsx'
import { RabbitmqInstallAction } from './rabbitmq-install-action.tsx'

interface VHostValues {
  name: string
  description: string
}

function CreateVHostModal({ onClose, onCreated }: { onClose: () => void; onCreated: (name: string) => void }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { register, handleSubmit, formState: { errors } } = useForm<VHostValues>({
    defaultValues: { name: '', description: '' },
  })

  const mutation = useMutation({
    mutationFn: (values: VHostValues) => createVhost({
      name: values.name.trim(),
      description: values.description.trim(),
    }),
    onSuccess: async (_, values) => {
      await queryClient.invalidateQueries({ queryKey: ['rabbitmq-vhosts'] })
      onCreated(values.name.trim())
      toast.success('虚拟主机已创建')
      onClose()
    },
    onError: error => toast.error(error.message),
  })

  return (
    <Modal show centered onHide={onClose}>
      <Modal.Header closeButton>
        <Modal.Title>新建虚拟主机</Modal.Title>
      </Modal.Header>
      <Form id="rabbitmq-vhost-form" onSubmit={handleSubmit(values => mutation.mutate(values))}>
        <Modal.Body>
          <Form.Group className="mb-3">
            <Form.Label>名称</Form.Label>
            <Form.Control
              autoFocus
              placeholder="例如 /dev"
              isInvalid={Boolean(errors.name)}
              {...register('name', {
                required: '请输入虚拟主机名称',
                validate: value => value.trim() !== '/' || '默认虚拟主机 / 已存在，请使用其他名称',
              })}
            />
            <Form.Control.Feedback type="invalid">{errors.name?.message}</Form.Control.Feedback>
            <Form.Text className="text-secondary">名称可以是 /dev、/test 等，创建后可在上方切换。</Form.Text>
          </Form.Group>
          <Form.Group>
            <Form.Label>描述（可选）</Form.Label>
            <Form.Control as="textarea" rows={2} {...register('description')} />
          </Form.Group>
        </Modal.Body>
        <Modal.Footer>
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button type="submit" form="rabbitmq-vhost-form" variant="primary" disabled={mutation.isPending}>
            {mutation.isPending ? '创建中...' : '创建'}
          </Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}

function CredentialsModal({ status, onClose }: { status: RabbitmqStatus; onClose: () => void }) {
  const credentialsQuery = useQuery({ queryKey: ['rabbitmq-credentials'], queryFn: getRabbitmqCredentials })

  return (
    <Modal show centered onHide={onClose}>
      <Modal.Header closeButton>
        <Modal.Title as="h5">连接凭据</Modal.Title>
      </Modal.Header>
      <Modal.Body className="small">
        {credentialsQuery.isLoading ? (
          <CenteredSpin />
        ) : credentialsQuery.error ? (
          <Alert variant="danger" className="mb-0">{credentialsQuery.error.message}</Alert>
        ) : (
          <Stack gap={2}>
            <div><span className="text-secondary">地址：</span>{status.host}:{credentialsQuery.data?.port || status.port}</div>
            <div><span className="text-secondary">管理地址：</span>{status.host}:{credentialsQuery.data?.managementPort || status.managementPort}</div>
            <div><span className="text-secondary">用户名：</span>{credentialsQuery.data?.user || status.user}</div>
            <div><span className="text-secondary">密码：</span><code className="text-break">{credentialsQuery.data?.password}</code></div>
            <div><span className="text-secondary">虚拟主机：</span>{credentialsQuery.data?.vhost || status.vhost}</div>
            {credentialsQuery.data?.credentialsPath && <div><span className="text-secondary">凭据文件：</span>{credentialsQuery.data.credentialsPath}</div>}
            {credentialsQuery.data?.password && (
              <Button
                size="sm"
                variant="outline-secondary"
                className="align-self-start"
                onClick={() => void navigator.clipboard?.writeText(credentialsQuery.data.password)}
              >
                复制密码
              </Button>
            )}
          </Stack>
        )}
      </Modal.Body>
      <Modal.Footer>
        <Button variant="outline-secondary" onClick={onClose}>关闭</Button>
      </Modal.Footer>
    </Modal>
  )
}

export function ManagementConsole({ status }: { status: RabbitmqStatus }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [vhost, setVhost] = useState(status.vhost || '/')
  const [tab, setTab] = useState('overview')
  const [credentialsOpen, setCredentialsOpen] = useState(false)
  const [createVhostOpen, setCreateVhostOpen] = useState(false)

  const vhostsQuery = useQuery({ queryKey: ['rabbitmq-vhosts'], queryFn: listVhosts })
  const vhostOptions = (vhostsQuery.data?.rows ?? []).map(item => ({
    value: item.name,
    label: item.name === '/' ? '/ （默认）' : item.name,
  }))

  const refreshAll = () => {
    queryClient.invalidateQueries({ queryKey: ['rabbitmq-overview'] })
    queryClient.invalidateQueries({ queryKey: ['rabbitmq-vhosts'] })
    queryClient.invalidateQueries({ queryKey: ['rabbitmq-queues', vhost] })
    queryClient.invalidateQueries({ queryKey: ['rabbitmq-exchanges', vhost] })
    queryClient.invalidateQueries({ queryKey: ['rabbitmq-bindings', vhost] })
  }

  const deleteMutation = useMutation({
    mutationFn: () => deleteVhost(vhost),
    onSuccess: async () => {
      setVhost('/')
      await queryClient.invalidateQueries({ queryKey: ['rabbitmq-vhosts'] })
      queryClient.invalidateQueries({ queryKey: ['rabbitmq-overview'] })
      toast.success('虚拟主机已删除')
    },
    onError: error => toast.error(error.message),
  })

  return (
    <div className="d-flex flex-column gap-3">
      <Stack direction="horizontal" gap={3} className="flex-wrap">
        <Stack direction="horizontal" gap={2}>
          <span className="text-secondary">虚拟主机</span>
          <SingleSelect
            style={{ width: 220 }}
            value={vhost}
            options={vhostOptions.length > 0 ? vhostOptions : [{ value: vhost, label: vhost }]}
            onChange={setVhost}
          />
          <Button variant="outline-primary" onClick={() => setCreateVhostOpen(true)}>新建</Button>
          <ConfirmButton
            title={`确认删除虚拟主机「${vhost}」？其中的队列、交换机和消息都会一并删除。`}
            okText="删除"
            onConfirm={() => deleteMutation.mutate()}
          >
            <Button
              variant="outline-danger"
              disabled={vhost === '/' || deleteMutation.isPending}
              title={vhost === '/' ? '默认虚拟主机 / 不允许删除' : undefined}
            >
              {deleteMutation.isPending ? '删除中...' : '删除'}
            </Button>
          </ConfirmButton>
        </Stack>
        <Button variant="outline-secondary" onClick={refreshAll}>刷新</Button>
        <Stack direction="horizontal" gap={2} className="ms-auto small text-secondary">
          <span>{status.host}:{status.port}</span>
          <span>管理端口 {status.managementPort}</span>
          <span>用户 {status.user}</span>
          <Badge bg="success">已连接</Badge>
          {status.delayedPluginEnabled
            ? <Badge bg="primary">延时插件已启用</Badge>
            : <Badge bg="secondary">延时插件未启用</Badge>}
          <Button size="sm" variant="outline-secondary" onClick={() => setCredentialsOpen(true)}>查看凭据</Button>
          {status.installed && status.canInstall && (
            <RabbitmqInstallAction
              status={status}
              buttonLabel="重新安装"
              submitLabel="重新安装 RabbitMQ"
              pendingLabel="重装中，冷启动约 3–4 分钟…"
              successMessage="RabbitMQ 重装成功"
              buttonSize="sm"
              className="d-flex flex-column align-items-end"
            />
          )}
        </Stack>
      </Stack>

      <Tabs activeKey={tab} onSelect={key => setTab(key ?? 'overview')} mountOnEnter unmountOnExit>
        <Tab eventKey="overview" title="概览" className="pt-3">
          <OverviewTab />
        </Tab>
        <Tab eventKey="queues" title="队列" className="pt-3">
          <QueuesTab vhost={vhost} />
        </Tab>
        <Tab eventKey="exchanges" title="交换机" className="pt-3">
          <ExchangesTab vhost={vhost} />
        </Tab>
        <Tab eventKey="bindings" title="绑定" className="pt-3">
          <BindingsTab vhost={vhost} />
        </Tab>
      </Tabs>
      {credentialsOpen && <CredentialsModal status={status} onClose={() => setCredentialsOpen(false)} />}
      {createVhostOpen && (
        <CreateVHostModal
          onClose={() => setCreateVhostOpen(false)}
          onCreated={setVhost}
        />
      )}
    </div>
  )
}
