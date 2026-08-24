import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Button, Col, Form, Row } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { useToast } from '../shared/use-toast.ts'
import { saveDbConnection } from './api.ts'
import type { DbMeta, DbStatus } from './api.ts'

interface ConnectionValues {
  host: string
  port: number
  user: string
  password: string
  tlsMode: string
  tlsCAFile: string
  serviceName: string
  dataPath: string
}

export function ConnectionForm({ meta, status }: { meta: DbMeta; status: DbStatus }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { register, handleSubmit, formState: { errors } } = useForm<ConnectionValues>({
    defaultValues: {
      host: status.host || 'localhost',
      port: Number(status.port) || Number(meta.defaultPort),
      user: status.user || meta.defaultUser,
      password: '',
      tlsMode: status.tlsMode || 'disabled',
      tlsCAFile: status.tlsCAFile || '',
      serviceName: status.serviceName || '',
      dataPath: status.dataPath || '',
    },
  })

  const saveMutation = useMutation({
    mutationFn: (values: ConnectionValues) =>
      saveDbConnection(meta.kind, {
        host: values.host.trim(),
        port: String(values.port),
        user: values.user.trim(),
        password: values.password,
        tlsMode: values.tlsMode,
        tlsCAFile: values.tlsCAFile.trim(),
        ...(meta.kind === 'postgres' && status.platform.toLowerCase().startsWith('windows')
          ? { serviceName: values.serviceName.trim(), dataPath: values.dataPath.trim() }
          : {}),
      }),
    onSuccess: async result => {
      await queryClient.invalidateQueries({ queryKey: ['db-status', meta.kind] })
      if (result.available) {
        toast.success('连接配置已保存')
      } else {
        toast.error(`配置已保存，但仍未连通 ${meta.label}`)
      }
    },
    onError: error => toast.error(error.message),
  })

  return (
    <Form onSubmit={handleSubmit(values => saveMutation.mutate(values))}>
      <Row>
        <Col xs={8}>
          <Form.Group className="mb-3">
            <Form.Label>地址</Form.Label>
            <Form.Control
              placeholder="例如 localhost"
              isInvalid={Boolean(errors.host)}
              {...register('host', { required: '请输入地址' })}
            />
            <Form.Control.Feedback type="invalid">{errors.host?.message}</Form.Control.Feedback>
          </Form.Group>
        </Col>
        <Col xs={4}>
          <Form.Group className="mb-3">
            <Form.Label>端口</Form.Label>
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
      </Row>
      {(meta.kind === 'mysql' || meta.kind === 'postgres') && (
        <Row>
          <Col xs={6}>
            <Form.Group className="mb-3">
              <Form.Label>TLS</Form.Label>
              <Form.Select {...register('tlsMode')}>
                <option value="disabled">禁用（兼容现有配置）</option>
                <option value="required">启用 TLS（不校验证书）</option>
                <option value="verify-ca">校验 CA</option>
                <option value="verify-identity">校验 CA 和主机名</option>
              </Form.Select>
            </Form.Group>
          </Col>
          <Col xs={6}>
            <Form.Group className="mb-3">
              <Form.Label>CA 文件路径</Form.Label>
              <Form.Control
                placeholder="verify-ca/verify-identity 必填"
                {...register('tlsCAFile')}
              />
            </Form.Group>
          </Col>
        </Row>
      )}
      {meta.kind === 'postgres' && status.platform.toLowerCase().startsWith('windows') && (
        <>
          <Row>
            <Col xs={6}>
              <Form.Group className="mb-3">
                <Form.Label>Windows 服务名</Form.Label>
                <Form.Control
                  placeholder="例如 postgresql-x64-17"
                  isInvalid={Boolean(errors.serviceName)}
                  {...register('serviceName', { validate: value => value.includes('\\') || value.includes('/') ? '服务名不能包含路径分隔符' : true })}
                />
                <Form.Control.Feedback type="invalid">{errors.serviceName?.message}</Form.Control.Feedback>
              </Form.Group>
            </Col>
            <Col xs={6}>
              <Form.Group className="mb-3">
                <Form.Label>PostgreSQL 数据目录</Form.Label>
                <Form.Control
                  placeholder="例如 C:\\Program Files\\PostgreSQL\\17\\data"
                  isInvalid={Boolean(errors.dataPath)}
                  {...register('dataPath', { validate: value => value.trim() === '' || /^[A-Za-z]:[\\/]/.test(value.trim()) ? true : '请输入 Windows 绝对路径' })}
                />
                <Form.Control.Feedback type="invalid">{errors.dataPath?.message}</Form.Control.Feedback>
              </Form.Group>
            </Col>
          </Row>
          <p className="text-secondary small mt-n2">仅当服务名、数据目录、连接端口和实例实际身份全部匹配时，JarMaster 才会自动恢复。</p>
        </>
      )}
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
      <Button type="submit" variant="primary" className="w-100" disabled={saveMutation.isPending}>
        {saveMutation.isPending ? '保存中...' : '保存并重连'}
      </Button>
    </Form>
  )
}
