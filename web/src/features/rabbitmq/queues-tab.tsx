import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Alert, Badge, Button, Form, Modal, Stack } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { DataTable } from '../shared/data-table.tsx'
import { useToast } from '../shared/use-toast.ts'
import { createQueue, deleteQueue, listQueues, purgeQueue } from './api.ts'
import type { RabbitmqQueue } from './api.ts'
import { MessagesModal } from './messages-modal.tsx'
import { PublishModal } from './publish-modal.tsx'

interface QueueValues {
  name: string
  durable: boolean
  autoDelete: boolean
}

function CreateQueueModal({ vhost, onClose }: { vhost: string; onClose: () => void }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { register, handleSubmit, formState: { errors } } = useForm<QueueValues>({
    defaultValues: { name: '', durable: true, autoDelete: false },
  })

  const mutation = useMutation({
    mutationFn: (values: QueueValues) => createQueue({ vhost, ...values, name: values.name.trim() }),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['rabbitmq-queues', vhost] })
      queryClient.invalidateQueries({ queryKey: ['rabbitmq-overview'] })
      toast.success('队列已创建')
      onClose()
    },
    onError: error => toast.error(error.message),
  })

  return (
    <Modal show onHide={onClose}>
      <Modal.Header closeButton>
        <Modal.Title>新建队列</Modal.Title>
      </Modal.Header>
      <Form id="rabbitmq-queue-form" onSubmit={handleSubmit(values => mutation.mutate(values))}>
        <Modal.Body>
          <Form.Group className="mb-3">
            <Form.Label>队列名称</Form.Label>
            <Form.Control
              autoFocus
              isInvalid={Boolean(errors.name)}
              {...register('name', { required: '请输入队列名称' })}
            />
            <Form.Control.Feedback type="invalid">{errors.name?.message}</Form.Control.Feedback>
          </Form.Group>
          <Form.Check className="mb-2" id="queue-durable" label="持久化（durable）" {...register('durable')} />
          <Form.Check id="queue-auto-delete" label="最后一个消费者断开后自动删除" {...register('autoDelete')} />
        </Modal.Body>
        <Modal.Footer>
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button type="submit" form="rabbitmq-queue-form" variant="primary" disabled={mutation.isPending}>
            {mutation.isPending ? '创建中...' : '创建'}
          </Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}

export function QueuesTab({ vhost }: { vhost: string }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [creating, setCreating] = useState(false)
  const [viewing, setViewing] = useState<string>()
  const [publishTo, setPublishTo] = useState<string>()
  const [keyword, setKeyword] = useState('')

  const query = useQuery({
    queryKey: ['rabbitmq-queues', vhost],
    queryFn: () => listQueues(vhost),
    refetchInterval: 15000,
  })

  const invalidate = async () => {
    await queryClient.invalidateQueries({ queryKey: ['rabbitmq-queues', vhost] })
    queryClient.invalidateQueries({ queryKey: ['rabbitmq-overview'] })
  }

  const purgeMutation = useMutation({
    mutationFn: (name: string) => purgeQueue(vhost, name),
    onSuccess: async () => { await invalidate(); toast.success('队列已清空') },
    onError: error => toast.error(error.message),
  })

  const deleteMutation = useMutation({
    mutationFn: (name: string) => deleteQueue(vhost, name),
    onSuccess: async () => { await invalidate(); toast.success('队列已删除') },
    onError: error => toast.error(error.message),
  })

  const rows = (query.data?.rows ?? []).filter(queue => queue.name.includes(keyword.trim()))

  return (
    <div className="d-flex flex-column gap-3">
      <Stack direction="horizontal" gap={2} className="flex-wrap">
        <Form.Control
          value={keyword}
          placeholder="按名称筛选"
          style={{ maxWidth: 280 }}
          onChange={event => setKeyword(event.target.value)}
        />
        <Button variant="primary" onClick={() => setCreating(true)}>新建队列</Button>
      </Stack>
      {query.error ? (
        <Alert variant="danger">{query.error.message}</Alert>
      ) : (
        <DataTable<RabbitmqQueue>
          size="sm"
          loading={query.isLoading}
          dataSource={rows}
          rowKey="name"
          locale={{ emptyText: '当前虚拟主机下暂无队列' }}
          columns={[
            { title: '名称', dataIndex: 'name' },
            {
              title: '状态',
              width: 100,
              render: (_, queue) => (
                <Badge bg={queue.state === 'running' ? 'success' : 'secondary'}>{queue.state ?? '-'}</Badge>
              ),
            },
            { title: '就绪', width: 80, align: 'end', render: (_, queue) => queue.messages_ready ?? 0 },
            { title: '未确认', width: 80, align: 'end', render: (_, queue) => queue.messages_unacknowledged ?? 0 },
            { title: '总数', width: 80, align: 'end', render: (_, queue) => queue.messages ?? 0 },
            { title: '消费者', width: 80, align: 'end', render: (_, queue) => queue.consumers ?? 0 },
            {
              title: '属性',
              width: 120,
              render: (_, queue) => (
                <Stack direction="horizontal" gap={1}>
                  {queue.durable && <Badge bg="light" text="dark">持久化</Badge>}
                  {queue.auto_delete && <Badge bg="light" text="dark">自动删除</Badge>}
                </Stack>
              ),
            },
            { title: '节点', width: 160, render: (_, queue) => queue.node ?? '-' },
            {
              title: '操作',
              width: 300,
              render: (_, queue) => (
                <Stack direction="horizontal" gap={2}>
                  <Button size="sm" variant="outline-primary" onClick={() => setViewing(queue.name)}>查看消息</Button>
                  <Button size="sm" variant="outline-primary" onClick={() => setPublishTo(queue.name)}>发布</Button>
                  <ConfirmButton
                    title={`确认清空队列「${queue.name}」的全部消息？`}
                    okText="清空"
                    onConfirm={() => purgeMutation.mutate(queue.name)}
                  >
                    <Button size="sm" variant="outline-danger" disabled={purgeMutation.isPending}>清空</Button>
                  </ConfirmButton>
                  <ConfirmButton
                    title={`确认删除队列「${queue.name}」？队列内消息会一并丢弃。`}
                    okText="删除"
                    onConfirm={() => deleteMutation.mutate(queue.name)}
                  >
                    <Button size="sm" variant="danger" disabled={deleteMutation.isPending}>删除</Button>
                  </ConfirmButton>
                </Stack>
              ),
            },
          ]}
        />
      )}
      {creating && <CreateQueueModal vhost={vhost} onClose={() => setCreating(false)} />}
      {viewing && <MessagesModal vhost={vhost} queue={viewing} onClose={() => setViewing(undefined)} />}
      {publishTo && (
        <PublishModal
          vhost={vhost}
          exchange=""
          defaultRoutingKey={publishTo}
          onClose={() => setPublishTo(undefined)}
        />
      )}
    </div>
  )
}
