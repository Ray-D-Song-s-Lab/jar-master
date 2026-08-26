import { useEffect } from 'react'
import { Alert, Button, Form, Modal } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { validateInstallPath } from '../shared/install-path.ts'
import type { DbInstallOptions, DbMeta, DbStatus } from './api.ts'

function validatePassword(value: string) {
  if (!value) return true
  if (value.length < 8 || value.length > 64) return '密码长度必须在 8 到 64 个字符之间'
  if (/["'`\\]/.test(value)) return '密码不能包含引号或反斜杠'
  if (/[^\x21-\x7E]/.test(value)) return '密码只能包含可打印的 ASCII 字符，且不能有空格'
  return true
}

export function DbInstallModal({
  show,
  meta,
  status,
  submitLabel,
  onCancel,
  onSubmit,
}: {
  show: boolean
  meta: DbMeta
  status: DbStatus
  submitLabel: string
  onCancel: () => void
  onSubmit: (options: DbInstallOptions) => void
}) {
  const blank: DbInstallOptions = {
    installPath: status.installPath ?? '',
    dataPath: status.dataPath ?? '',
    port: status.port ?? meta.defaultPort,
    listen: '',
    password: '',
  }
  const { register, handleSubmit, reset, formState: { errors } } = useForm<DbInstallOptions>({
    defaultValues: blank,
  })

  // 路径与端口可能在两次打开之间变化，密码不应在取消后残留。
  useEffect(() => {
    if (show) reset(blank)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [show, status.installPath, status.dataPath, status.port])

  const close = () => {
    reset(blank)
    onCancel()
  }

  return (
    <Modal show={show} onHide={close} centered>
      <Form
        onSubmit={handleSubmit(values => {
          onSubmit({
            installPath: values.installPath.trim(),
            dataPath: values.dataPath.trim(),
            port: values.port.trim(),
            listen: values.listen.trim(),
            password: values.password,
          })
          reset(blank)
        })}
      >
        <Modal.Header closeButton>
          <Modal.Title as="h5">{submitLabel}</Modal.Title>
        </Modal.Header>
        <Modal.Body>
          <Form.Group className="mb-3">
            <Form.Label>安装路径</Form.Label>
            <Form.Control
              placeholder={status.defaultInstallPath}
              isInvalid={Boolean(errors.installPath)}
              {...register('installPath', { validate: value => validateInstallPath(value) })}
            />
            <Form.Control.Feedback type="invalid">{errors.installPath?.message}</Form.Control.Feedback>
            <Form.Text className="text-secondary">
              存放 chroot 运行环境，约需 1 GB 空间。留空则使用默认位置。
            </Form.Text>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>数据目录</Form.Label>
            <Form.Control
              placeholder={status.defaultDataPath}
              isInvalid={Boolean(errors.dataPath)}
              {...register('dataPath', { validate: value => validateInstallPath(value, '数据目录') })}
            />
            <Form.Control.Feedback type="invalid">{errors.dataPath?.message}</Form.Control.Feedback>
            <Form.Text className="text-secondary">
              数据库文件的持久化位置，重装时会保留其中的数据。
            </Form.Text>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>端口</Form.Label>
            <Form.Control
              placeholder={meta.defaultPort}
              isInvalid={Boolean(errors.port)}
              {...register('port', {
                validate: value => {
                  if (!value.trim()) return true
                  const port = Number(value.trim())
                  return (Number.isInteger(port) && port > 0 && port <= 65535) || '端口必须是 1-65535 之间的数字'
                },
              })}
            />
            <Form.Control.Feedback type="invalid">{errors.port?.message}</Form.Control.Feedback>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>{meta.listenLabel}</Form.Label>
            <Form.Control placeholder={meta.listenPlaceholder} {...register('listen')} />
            <Form.Text className="text-secondary">{meta.listenHint}</Form.Text>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>{meta.defaultUser} 密码</Form.Label>
            <Form.Control
              type="password"
              autoComplete="new-password"
              placeholder="留空则使用当前发行包默认密码"
              isInvalid={Boolean(errors.password)}
              {...register('password', { validate: validatePassword })}
            />
            <Form.Control.Feedback type="invalid">{errors.password?.message}</Form.Control.Feedback>
            <Form.Text className="text-secondary">
              留空时使用当前发行包默认密码；未注入默认密码时，安装脚本会自动生成随机密码。随时可在页面上查看或修改。
            </Form.Text>
          </Form.Group>
          <Alert variant="warning" className="mb-0 small">
            换到新的数据目录等于全新实例，旧目录的数据不会自动迁移。对已安装的实例重新安装可用于修改端口与
            {meta.listenLabel}，安装前会先停止正在运行的服务。
          </Alert>
        </Modal.Body>
        <Modal.Footer>
          <Button variant="outline-secondary" onClick={close}>取消</Button>
          <Button type="submit" variant="primary">{submitLabel}</Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}
