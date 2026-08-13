import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Alert, Button, Form, Modal } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { useToast } from '../shared/use-toast.ts'
import { publishMessage } from './api.ts'

interface PublishValues {
  routingKey: string
  payload: string
}

export function PublishModal({
  vhost,
  exchange,
  defaultRoutingKey = '',
  onClose,
}: {
  vhost: string
  exchange: string
  defaultRoutingKey?: string
  onClose: () => void
}) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { register, handleSubmit, formState: { errors } } = useForm<PublishValues>({
    defaultValues: { routingKey: defaultRoutingKey, payload: '' },
  })

  const mutation = useMutation({
    mutationFn: (values: PublishValues) =>
      publishMessage({ vhost, exchange, routingKey: values.routingKey, payload: values.payload }),
    onSuccess: result => {
      queryClient.invalidateQueries({ queryKey: ['rabbitmq-queues', vhost] })
      queryClient.invalidateQueries({ queryKey: ['rabbitmq-overview'] })
      if (result.routed) {
        toast.success('消息已发布并进入队列')
      } else {
        toast.error('消息已发布，但没有匹配到任何队列，请检查路由键与绑定')
      }
      onClose()
    },
    onError: error => toast.error(error.message),
  })

  return (
    <Modal show onHide={onClose} size="lg">
      <Modal.Header closeButton>
        <Modal.Title>发布消息</Modal.Title>
      </Modal.Header>
      <Form id="rabbitmq-publish-form" onSubmit={handleSubmit(values => mutation.mutate(values))}>
        <Modal.Body>
          <Form.Group className="mb-3">
            <Form.Label>交换机</Form.Label>
            <Form.Control value={exchange || '(AMQP default)'} disabled readOnly />
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>路由键</Form.Label>
            <Form.Control
              autoFocus
              isInvalid={Boolean(errors.routingKey)}
              {...register('routingKey')}
            />
            {!exchange && (
              <Form.Text className="text-secondary">
                默认交换机按队列名路由，路由键需填写目标队列名称。
              </Form.Text>
            )}
          </Form.Group>
          <Form.Group>
            <Form.Label>消息内容</Form.Label>
            <Form.Control
              as="textarea"
              rows={8}
              isInvalid={Boolean(errors.payload)}
              {...register('payload', { required: '请输入消息内容' })}
            />
            <Form.Control.Feedback type="invalid">{errors.payload?.message}</Form.Control.Feedback>
          </Form.Group>
          <Alert variant="light" className="border mt-3 mb-0 py-2 small text-secondary">
            消息以纯文本（payload_encoding=string）发布。
          </Alert>
        </Modal.Body>
        <Modal.Footer>
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button type="submit" form="rabbitmq-publish-form" variant="primary" disabled={mutation.isPending}>
            {mutation.isPending ? '发布中...' : '发布'}
          </Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}
