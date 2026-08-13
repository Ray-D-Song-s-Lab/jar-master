import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Alert, Badge, Button, Card, Form, Modal, Stack } from 'react-bootstrap'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { getQueueMessages } from './api.ts'

const COUNT_OPTIONS = [5, 10, 20, 50]

export function MessagesModal({
  vhost,
  queue,
  onClose,
}: {
  vhost: string
  queue: string
  onClose: () => void
}) {
  const [count, setCount] = useState(10)
  const query = useQuery({
    queryKey: ['rabbitmq-messages', vhost, queue, count],
    queryFn: () => getQueueMessages(vhost, queue, count),
  })
  const messages = query.data?.rows ?? []

  return (
    <Modal show onHide={onClose} size="xl" scrollable>
      <Modal.Header closeButton>
        <Modal.Title>{`队列消息：${queue}`}</Modal.Title>
      </Modal.Header>
      <Modal.Body>
        <Alert variant="info" className="py-2 small">
          预览模式：读取后消息会立即重新入队，队列消息数不会减少，但消息顺序可能变化。
        </Alert>
        <Stack direction="horizontal" gap={2} className="mb-3">
          <Form.Label className="mb-0">读取条数</Form.Label>
          <Form.Select
            style={{ width: 100 }}
            value={count}
            onChange={event => setCount(Number(event.target.value))}
          >
            {COUNT_OPTIONS.map(option => <option key={option} value={option}>{option}</option>)}
          </Form.Select>
          <Button variant="outline-primary" onClick={() => query.refetch()} disabled={query.isFetching}>
            {query.isFetching ? '读取中...' : '重新读取'}
          </Button>
        </Stack>
        {query.isLoading ? (
          <CenteredSpin variant="modal" />
        ) : query.error ? (
          <Alert variant="danger">{query.error.message}</Alert>
        ) : messages.length === 0 ? (
          <p className="text-secondary text-center py-4 mb-0">队列中暂无消息</p>
        ) : (
          <Stack gap={3}>
            {messages.map((message, index) => (
              <Card key={`${message.routing_key ?? ''}-${index}`}>
                <Card.Header className="d-flex flex-wrap align-items-center gap-2 small">
                  <Badge bg="secondary">#{index + 1}</Badge>
                  <span className="text-secondary">交换机</span>
                  <span>{message.exchange || '(AMQP default)'}</span>
                  <span className="text-secondary">路由键</span>
                  <span>{message.routing_key || '-'}</span>
                  <span className="text-secondary">编码</span>
                  <span>{message.payload_encoding ?? '-'}</span>
                  {message.redelivered && <Badge bg="warning">重投递</Badge>}
                </Card.Header>
                <Card.Body className="p-0">
                  <pre className="mb-0 overflow-auto bg-light p-3 small" style={{ maxHeight: 200 }}>
                    {message.payload}
                  </pre>
                </Card.Body>
              </Card>
            ))}
          </Stack>
        )}
      </Modal.Body>
      <Modal.Footer>
        <Button variant="secondary" onClick={onClose}>关闭</Button>
      </Modal.Footer>
    </Modal>
  )
}
