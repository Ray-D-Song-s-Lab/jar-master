import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Alert, Badge, Button, Form, Modal, Stack } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { DataTable } from '../shared/data-table.tsx'
import { useToast } from '../shared/use-toast.ts'
import { createBinding, deleteBinding, listBindings, listExchanges, listQueues } from './api.ts'
import type { RabbitmqBinding } from './api.ts'
import { DESTINATION_TYPES, exchangeLabel } from './format.ts'

interface BindingValues {
  source: string
  destinationType: string
  destination: string
  routingKey: string
}

function CreateBindingModal({ vhost, onClose }: { vhost: string; onClose: () => void }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const exchangesQuery = useQuery({ queryKey: ['rabbitmq-exchanges', vhost], queryFn: () => listExchanges(vhost) })
  const queuesQuery = useQuery({ queryKey: ['rabbitmq-queues', vhost], queryFn: () => listQueues(vhost) })
  const { register, handleSubmit, watch, formState: { errors } } = useForm<BindingValues>({
    defaultValues: { source: '', destinationType: 'queue', destination: '', routingKey: '' },
  })
  const destinationType = watch('destinationType')

  // 默认交换机（名称为空）不能作为绑定来源，它的路由规则是内建的。
  const sourceOptions = (exchangesQuery.data?.rows ?? []).filter(exchange => exchange.name !== '')
  const destinationOptions = destinationType === 'queue'
    ? (queuesQuery.data?.rows ?? []).map(queue => queue.name)
    : sourceOptions.map(exchange => exchange.name)

  const mutation = useMutation({
    mutationFn: (values: BindingValues) => createBinding({ vhost, ...values }),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['rabbitmq-bindings', vhost] })
      toast.success('绑定已创建')
      onClose()
    },
    onError: error => toast.error(error.message),
  })

  return (
    <Modal show onHide={onClose}>
      <Modal.Header closeButton>
        <Modal.Title>新建绑定</Modal.Title>
      </Modal.Header>
      <Form id="rabbitmq-binding-form" onSubmit={handleSubmit(values => mutation.mutate(values))}>
        <Modal.Body>
          <Form.Group className="mb-3">
            <Form.Label>来源交换机</Form.Label>
            <Form.Select isInvalid={Boolean(errors.source)} {...register('source', { required: '请选择来源交换机' })}>
              <option value="">请选择</option>
              {sourceOptions.map(exchange => (
                <option key={exchange.name} value={exchange.name}>{`${exchange.name}（${exchange.type}）`}</option>
              ))}
            </Form.Select>
            <Form.Control.Feedback type="invalid">{errors.source?.message}</Form.Control.Feedback>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>目标类型</Form.Label>
            <Form.Select {...register('destinationType')}>
              {DESTINATION_TYPES.map(type => <option key={type.value} value={type.value}>{type.label}</option>)}
            </Form.Select>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>目标</Form.Label>
            <Form.Select isInvalid={Boolean(errors.destination)} {...register('destination', { required: '请选择目标' })}>
              <option value="">请选择</option>
              {destinationOptions.map(name => <option key={name} value={name}>{name}</option>)}
            </Form.Select>
            <Form.Control.Feedback type="invalid">{errors.destination?.message}</Form.Control.Feedback>
          </Form.Group>
          <Form.Group>
            <Form.Label>路由键</Form.Label>
            <Form.Control {...register('routingKey')} />
            <Form.Text className="text-secondary">fanout 类型交换机会忽略路由键。</Form.Text>
          </Form.Group>
        </Modal.Body>
        <Modal.Footer>
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button type="submit" form="rabbitmq-binding-form" variant="primary" disabled={mutation.isPending}>
            {mutation.isPending ? '创建中...' : '创建'}
          </Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}

export function BindingsTab({ vhost }: { vhost: string }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [creating, setCreating] = useState(false)

  const query = useQuery({
    queryKey: ['rabbitmq-bindings', vhost],
    queryFn: () => listBindings(vhost),
  })

  const deleteMutation = useMutation({
    mutationFn: (binding: RabbitmqBinding) => deleteBinding({
      vhost,
      source: binding.source,
      destination: binding.destination,
      destinationType: binding.destination_type,
      propertiesKey: binding.properties_key ?? '',
    }),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['rabbitmq-bindings', vhost] })
      toast.success('绑定已删除')
    },
    onError: error => toast.error(error.message),
  })

  return (
    <div className="d-flex flex-column gap-3">
      <Stack direction="horizontal" gap={2}>
        <Button variant="primary" onClick={() => setCreating(true)}>新建绑定</Button>
      </Stack>
      {query.error ? (
        <Alert variant="danger">{query.error.message}</Alert>
      ) : (
        <DataTable<RabbitmqBinding>
          size="sm"
          loading={query.isLoading}
          dataSource={query.data?.rows}
          rowKey={binding => `${binding.source}|${binding.destination_type}|${binding.destination}|${binding.properties_key ?? ''}`}
          locale={{ emptyText: '当前虚拟主机下暂无绑定' }}
          columns={[
            { title: '来源', render: (_, binding) => exchangeLabel(binding.source) },
            { title: '目标', dataIndex: 'destination' },
            {
              title: '目标类型',
              width: 120,
              render: (_, binding) => (
                <Badge bg="secondary">{binding.destination_type === 'exchange' ? '交换机' : '队列'}</Badge>
              ),
            },
            { title: '路由键', width: 220, render: (_, binding) => binding.routing_key || '-' },
            {
              title: '操作',
              width: 120,
              render: (_, binding) => (
                binding.source === '' ? (
                  <span className="text-secondary small">默认绑定</span>
                ) : (
                  <ConfirmButton
                    title={`确认删除「${binding.source} → ${binding.destination}」的绑定？`}
                    okText="删除"
                    onConfirm={() => deleteMutation.mutate(binding)}
                  >
                    <Button size="sm" variant="danger" disabled={deleteMutation.isPending}>删除</Button>
                  </ConfirmButton>
                )
              ),
            },
          ]}
        />
      )}
      {creating && <CreateBindingModal vhost={vhost} onClose={() => setCreating(false)} />}
    </div>
  )
}
