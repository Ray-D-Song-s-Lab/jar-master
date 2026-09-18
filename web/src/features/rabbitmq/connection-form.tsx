import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Button, Col, Form, Row } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { useToast } from '../shared/use-toast.ts'
import { saveRabbitmqConnection } from './api.ts'
import type { RabbitmqStatus } from './api.ts'

interface ConnectionValues {
  host: string
  port: number
  managementPort: number
  user: string
  password: string
  vhost: string
}

export function ConnectionForm({ status }: { status: RabbitmqStatus }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { register, handleSubmit, formState: { errors } } = useForm<ConnectionValues>({
    defaultValues: {
      host: status.host || 'localhost',
      port: Number(status.port) || 5672,
      managementPort: Number(status.managementPort) || 15672,
      user: status.user || 'admin',
      password: '',
      vhost: status.vhost || '/',
    },
  })

  const saveMutation = useMutation({
    mutationFn: (values: ConnectionValues) =>
      saveRabbitmqConnection({
        host: values.host.trim(),
        port: String(values.port),
        managementPort: String(values.managementPort),
        user: values.user.trim(),
        password: values.password,
        vhost: values.vhost.trim() || '/',
      }),
    onSuccess: async result => {
      await queryClient.invalidateQueries({ queryKey: ['rabbitmq-status'] })
      if (result.managementAvailable) {
        toast.success('连接配置已保存，管理接口可用')
      } else if (result.available) {
        toast.error('Broker 已连通，但管理接口仍不可达，请检查管理端口与账号密码')
      } else {
        toast.error('配置已保存，但仍未连通 RabbitMQ')
      }
    },
    onError: error => toast.error(error.message),
  })

  return (
    <Form onSubmit={handleSubmit(values => saveMutation.mutate(values))}>
      <Form.Group className="mb-3">
        <Form.Label>地址</Form.Label>
        <Form.Control
          placeholder="例如 localhost"
          isInvalid={Boolean(errors.host)}
          {...register('host', { required: '请输入地址' })}
        />
        <Form.Control.Feedback type="invalid">{errors.host?.message}</Form.Control.Feedback>
      </Form.Group>
      <Row>
        <Col xs={6}>
          <Form.Group className="mb-3">
            <Form.Label>AMQP 端口</Form.Label>
            <Form.Control
              type="number"
              min={1}
              max={65535}
              isInvalid={Boolean(errors.port)}
              {...register('port', {
                required: '请输入端口',
                valueAsNumber: true,
                min: { value: 1, message: '端口必须为 1-65535 之间的数字' },
                max: { value: 65535, message: '端口必须为 1-65535 之间的数字' },
              })}
            />
            <Form.Control.Feedback type="invalid">{errors.port?.message}</Form.Control.Feedback>
          </Form.Group>
        </Col>
        <Col xs={6}>
          <Form.Group className="mb-3">
            <Form.Label>管理端口</Form.Label>
            <Form.Control
              type="number"
              min={1}
              max={65535}
              isInvalid={Boolean(errors.managementPort)}
              {...register('managementPort', {
                required: '请输入管理端口',
                valueAsNumber: true,
                min: { value: 1, message: '端口必须为 1-65535 之间的数字' },
                max: { value: 65535, message: '端口必须为 1-65535 之间的数字' },
              })}
            />
            <Form.Control.Feedback type="invalid">{errors.managementPort?.message}</Form.Control.Feedback>
          </Form.Group>
        </Col>
      </Row>
      <Row>
        <Col xs={6}>
          <Form.Group className="mb-3">
            <Form.Label>用户名</Form.Label>
            <Form.Control
              isInvalid={Boolean(errors.user)}
              {...register('user', { required: '请输入用户名' })}
            />
            <Form.Control.Feedback type="invalid">{errors.user?.message}</Form.Control.Feedback>
          </Form.Group>
        </Col>
        <Col xs={6}>
          <Form.Group className="mb-3">
            <Form.Label>密码</Form.Label>
            <Form.Control type="password" placeholder="留空表示不修改" {...register('password')} />
          </Form.Group>
        </Col>
      </Row>
      <Form.Group className="mb-3">
        <Form.Label>虚拟主机</Form.Label>
        <Form.Control placeholder="/" {...register('vhost')} />
        <Form.Text className="text-secondary">
          内置 RabbitMQ 默认账号为 admin；管理外部 broker 时可填写其自建账号。
        </Form.Text>
      </Form.Group>
      <Button type="submit" variant="primary" className="w-100" disabled={saveMutation.isPending}>
        {saveMutation.isPending ? '保存中...' : '保存并重连'}
      </Button>
    </Form>
  )
}
