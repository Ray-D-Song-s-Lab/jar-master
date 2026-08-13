import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Alert, Badge, Button, Form, Modal, Stack } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { DataTable } from '../shared/data-table.tsx'
import { useToast } from '../shared/use-toast.ts'
import { createExchange, deleteExchange, listExchanges } from './api.ts'
import type { RabbitmqExchange } from './api.ts'
import { EXCHANGE_TYPES, exchangeLabel } from './format.ts'
import { PublishModal } from './publish-modal.tsx'

interface ExchangeValues {
  name: string
  type: string
  durable: boolean
  autoDelete: boolean
  internal: boolean
}

function CreateExchangeModal({ vhost, onClose }: { vhost: string; onClose: () => void }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { register, handleSubmit, formState: { errors } } = useForm<ExchangeValues>({
    defaultValues: { name: '', type: 'direct', durable: true, autoDelete: false, internal: false },
  })

  const mutation = useMutation({
    mutationFn: (values: ExchangeValues) => createExchange({ vhost, ...values, name: values.name.trim() }),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['rabbitmq-exchanges', vhost] })
      queryClient.invalidateQueries({ queryKey: ['rabbitmq-overview'] })
      toast.success('交换机已创建')
      onClose()
    },
    onError: error => toast.error(error.message),
  })

  return (
    <Modal show onHide={onClose}>
      <Modal.Header closeButton>
        <Modal.Title>新建交换机</Modal.Title>
      </Modal.Header>
      <Form id="rabbitmq-exchange-form" onSubmit={handleSubmit(values => mutation.mutate(values))}>
        <Modal.Body>
          <Form.Group className="mb-3">
            <Form.Label>交换机名称</Form.Label>
            <Form.Control
              autoFocus
              isInvalid={Boolean(errors.name)}
              {...register('name', { required: '请输入交换机名称' })}
            />
            <Form.Control.Feedback type="invalid">{errors.name?.message}</Form.Control.Feedback>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>类型</Form.Label>
            <Form.Select {...register('type')}>
              {EXCHANGE_TYPES.map(type => <option key={type} value={type}>{type}</option>)}
            </Form.Select>
            <Form.Text className="text-secondary">
              x-delayed-message 需要延时消息插件已启用。
            </Form.Text>
          </Form.Group>
          <Form.Check className="mb-2" id="exchange-durable" label="持久化（durable）" {...register('durable')} />
          <Form.Check className="mb-2" id="exchange-auto-delete" label="无绑定后自动删除" {...register('autoDelete')} />
          <Form.Check id="exchange-internal" label="内部交换机（internal）" {...register('internal')} />
        </Modal.Body>
        <Modal.Footer>
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button type="submit" form="rabbitmq-exchange-form" variant="primary" disabled={mutation.isPending}>
            {mutation.isPending ? '创建中...' : '创建'}
          </Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}

export function ExchangesTab({ vhost }: { vhost: string }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [creating, setCreating] = useState(false)
  const [publishTo, setPublishTo] = useState<string>()
  const [keyword, setKeyword] = useState('')

  const query = useQuery({
    queryKey: ['rabbitmq-exchanges', vhost],
    queryFn: () => listExchanges(vhost),
  })

  const deleteMutation = useMutation({
    mutationFn: (name: string) => deleteExchange(vhost, name),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['rabbitmq-exchanges', vhost] })
      queryClient.invalidateQueries({ queryKey: ['rabbitmq-bindings', vhost] })
      toast.success('交换机已删除')
    },
    onError: error => toast.error(error.message),
  })

  const rows = (query.data?.rows ?? []).filter(exchange => exchangeLabel(exchange.name).includes(keyword.trim()))

  return (
    <div className="d-flex flex-column gap-3">
      <Stack direction="horizontal" gap={2} className="flex-wrap">
        <Form.Control
          value={keyword}
          placeholder="按名称筛选"
          style={{ maxWidth: 280 }}
          onChange={event => setKeyword(event.target.value)}
        />
        <Button variant="primary" onClick={() => setCreating(true)}>新建交换机</Button>
      </Stack>
      {query.error ? (
        <Alert variant="danger">{query.error.message}</Alert>
      ) : (
        <DataTable<RabbitmqExchange>
          size="sm"
          loading={query.isLoading}
          dataSource={rows}
          rowKey={exchange => exchange.name || '__default__'}
          locale={{ emptyText: '当前虚拟主机下暂无交换机' }}
          columns={[
            { title: '名称', render: (_, exchange) => exchangeLabel(exchange.name) },
            {
              title: '类型',
              width: 180,
              render: (_, exchange) => <Badge bg="secondary">{exchange.type}</Badge>,
            },
            {
              title: '属性',
              width: 220,
              render: (_, exchange) => (
                <Stack direction="horizontal" gap={1}>
                  {exchange.durable && <Badge bg="light" text="dark">持久化</Badge>}
                  {exchange.auto_delete && <Badge bg="light" text="dark">自动删除</Badge>}
                  {exchange.internal && <Badge bg="light" text="dark">内部</Badge>}
                </Stack>
              ),
            },
            {
              title: '操作',
              width: 200,
              render: (_, exchange) => (
                <Stack direction="horizontal" gap={2}>
                  <Button size="sm" variant="outline-primary" onClick={() => setPublishTo(exchange.name)}>发布消息</Button>
                  {!exchange.name.startsWith('amq.') && exchange.name !== '' && (
                    <ConfirmButton
                      title={`确认删除交换机「${exchange.name}」？`}
                      okText="删除"
                      onConfirm={() => deleteMutation.mutate(exchange.name)}
                    >
                      <Button size="sm" variant="danger" disabled={deleteMutation.isPending}>删除</Button>
                    </ConfirmButton>
                  )}
                </Stack>
              ),
            },
          ]}
        />
      )}
      {creating && <CreateExchangeModal vhost={vhost} onClose={() => setCreating(false)} />}
      {publishTo !== undefined && (
        <PublishModal vhost={vhost} exchange={publishTo} onClose={() => setPublishTo(undefined)} />
      )}
    </div>
  )
}
