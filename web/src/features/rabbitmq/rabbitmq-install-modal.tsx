import { useEffect } from 'react'
import { Alert, Button, Form, Modal } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { validateInstallPath } from '../shared/install-path.ts'
import type { RabbitmqStatus } from './api.ts'

export interface RabbitmqInstallOptions {
  installPath?: string
  dataPath?: string
  confPath?: string
  logPath?: string
  port?: string
  managementPort?: string
  bindAddress?: string
  user?: string
  password: string
}

type ChrootForm = Required<Omit<RabbitmqInstallOptions, 'user'>>

export function RabbitmqInstallModal({ show, status, submitLabel, onCancel, onSubmit }: { show: boolean, status: RabbitmqStatus, submitLabel: string, onCancel: () => void, onSubmit: (options: RabbitmqInstallOptions) => void }) {
  const blank = { installPath: status.installPath ?? '', dataPath: status.dataPath ?? '', confPath: status.confPath ?? '', logPath: status.logPath ?? '', port: status.port || '5672', managementPort: status.managementPort || '15672', bindAddress: status.bindAddress ?? '0.0.0.0', password: '' }
  const { register, handleSubmit, reset, formState: { errors } } = useForm<ChrootForm>({ defaultValues: blank })
  useEffect(() => {
    if (show) reset(blank)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [show, status.installPath, status.dataPath, status.confPath, status.logPath, status.port, status.managementPort, status.bindAddress])
  const close = () => { reset(blank); onCancel() }
  const path = (name: 'installPath' | 'dataPath' | 'confPath' | 'logPath', label: string, placeholder: string) => <Form.Group className="mb-3"><Form.Label>{label}</Form.Label><Form.Control placeholder={placeholder} {...register(name, { validate: value => validateInstallPath(value) })} isInvalid={Boolean(errors[name])} /><Form.Control.Feedback type="invalid">{errors[name]?.message}</Form.Control.Feedback></Form.Group>
  return <Modal show={show} onHide={close} centered><Form onSubmit={handleSubmit(values => { onSubmit({ ...values, installPath: values.installPath.trim(), dataPath: values.dataPath.trim(), confPath: values.confPath.trim(), logPath: values.logPath.trim(), port: values.port.trim(), managementPort: values.managementPort.trim(), bindAddress: values.bindAddress.trim() }); reset(blank) })}><Modal.Header closeButton><Modal.Title as="h5">{submitLabel}（chroot）</Modal.Title></Modal.Header><Modal.Body>
    {path('installPath', '安装路径', '/opt/chroot-rabbitmq')}{path('dataPath', '数据路径', '/var/lib/chroot-rabbitmq/data')}{path('confPath', '配置路径', '/etc/chroot-rabbitmq/conf')}{path('logPath', '日志路径', '/var/log/chroot-rabbitmq')}
    <div className="row g-2 mb-3"><div className="col"><Form.Label>AMQP 端口</Form.Label><Form.Control {...register('port', { required: '必填', pattern: { value: /^\d+$/, message: '必须是端口号' } })} isInvalid={Boolean(errors.port)} /><Form.Control.Feedback type="invalid">{errors.port?.message}</Form.Control.Feedback></div><div className="col"><Form.Label>管理端口</Form.Label><Form.Control {...register('managementPort', { required: '必填', pattern: { value: /^\d+$/, message: '必须是端口号' } })} isInvalid={Boolean(errors.managementPort)} /><Form.Control.Feedback type="invalid">{errors.managementPort?.message}</Form.Control.Feedback></div></div>
    <Form.Group className="mb-3"><Form.Label>绑定地址</Form.Label><Form.Control placeholder="0.0.0.0" {...register('bindAddress', { required: '必填', pattern: { value: /^[a-zA-Z0-9.:_-]+$/, message: '地址格式无效' } })} isInvalid={Boolean(errors.bindAddress)} /><Form.Control.Feedback type="invalid">{errors.bindAddress?.message}</Form.Control.Feedback><Form.Text className="text-secondary">默认监听所有网卡；如只需本机访问可填写 127.0.0.1，生产环境务必配合防火墙。</Form.Text></Form.Group>
    <Form.Group className="mb-3"><Form.Label>admin 初始密码</Form.Label><Form.Control type="password" autoComplete="new-password" placeholder={status.installed ? '已有实例将沿用现有凭据' : '留空使用当前发行包默认密码'} {...register('password')} /><Form.Text className="text-secondary">{status.installed ? '已有数据目录时密码取自现有凭据文件，填写此项不会覆盖已有实例密码。' : 'Linux chroot 固定创建 admin 用户；留空时使用当前发行包默认密码，未注入时自动生成随机密码，密码保存到 root-only 凭据文件。'}</Form.Text></Form.Group>
    <Alert variant="warning" className="mb-0 small">重新安装会替换 chroot 运行环境并重启 RabbitMQ，数据目录和配置目录会保留；已有实例会沿用现有凭据文件。执行前请先备份。</Alert>
  </Modal.Body><Modal.Footer><Button variant="outline-secondary" onClick={close}>取消</Button><Button type="submit">{submitLabel}</Button></Modal.Footer></Form></Modal>
}
