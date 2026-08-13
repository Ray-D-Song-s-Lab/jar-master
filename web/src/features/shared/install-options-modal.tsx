import { useEffect } from 'react'
import { Alert, Button, Form, Modal } from 'react-bootstrap'
import { useForm } from 'react-hook-form'

export interface InstallOptions {
  installPath: string
  user: string
  password: string
}

// Erlang and the MSYS build of Redis both mishandle non-ASCII characters and
// spaces in paths, so the same rules the backend enforces are mirrored here to
// give immediate feedback. The backend still validates on submit.
const CJK = /[\u2E80-\u9FFF\uF900-\uFAFF\uFE30-\uFE4F\uFF00-\uFFEF]/
// eslint-disable-next-line no-control-regex
const NON_ASCII = /[^\x00-\x7F]/
const WHITESPACE = /[ \t]/

function validateInstallPath(value: string) {
  const path = value.trim()
  if (!path) return true
  if (CJK.test(path)) return '安装路径不能包含中文'
  if (NON_ASCII.test(path)) return '安装路径只能包含 ASCII 字符'
  if (WHITESPACE.test(path)) return '安装路径不能包含空格'
  return true
}

export function InstallOptionsModal({
  show,
  title,
  currentPath,
  defaultPath,
  passwordHint,
  requirePasswordWithUser = false,
  submitLabel,
  onCancel,
  onSubmit,
}: {
  show: boolean
  title: string
  /** 当前生效的安装路径，作为输入框初始值 */
  currentPath?: string
  /** 组件的默认安装路径，作为清空后的 placeholder */
  defaultPath?: string
  passwordHint: string
  /** Redis 的 ACL 用户必须带密码，RabbitMQ 则可以只留默认 guest */
  requirePasswordWithUser?: boolean
  submitLabel: string
  onCancel: () => void
  onSubmit: (options: InstallOptions) => void
}) {
  const blank = { installPath: currentPath ?? '', user: '', password: '' }
  const { register, handleSubmit, reset, watch, formState: { errors } } = useForm<InstallOptions>({
    defaultValues: blank,
  })
  const user = watch('user').trim()

  // The install path can change between openings, and passwords should never
  // survive a cancelled dialog.
  useEffect(() => {
    if (show) reset(blank)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [show, currentPath])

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
            user: values.user.trim(),
            password: values.password,
          })
          reset(blank)
        })}
      >
        <Modal.Header closeButton>
          <Modal.Title as="h5">{title}</Modal.Title>
        </Modal.Header>
        <Modal.Body>
          <Form.Group className="mb-3">
            <Form.Label>安装路径</Form.Label>
            <Form.Control
              placeholder={defaultPath ?? '留空使用默认路径'}
              isInvalid={Boolean(errors.installPath)}
              {...register('installPath', { validate: validateInstallPath })}
            />
            <Form.Control.Feedback type="invalid">{errors.installPath?.message}</Form.Control.Feedback>
            <Form.Text className="text-secondary">
              留空则安装到默认位置。路径只能包含 ASCII 字符，且不能含空格。
            </Form.Text>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>用户名</Form.Label>
            <Form.Control autoComplete="off" placeholder="留空使用默认账号" {...register('user')} />
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>密码</Form.Label>
            <Form.Control
              type="password"
              autoComplete="new-password"
              placeholder="留空使用默认设置"
              isInvalid={Boolean(errors.password)}
              {...register('password', {
                validate: value =>
                  !requirePasswordWithUser || !user || Boolean(value) || '指定用户名时必须同时设置密码',
              })}
            />
            <Form.Control.Feedback type="invalid">{errors.password?.message}</Form.Control.Feedback>
            <Form.Text className="text-secondary">{passwordHint}</Form.Text>
          </Form.Group>
          <Alert variant="warning" className="mb-0 small">
            换到新路径等于全新实例，旧目录的数据不会自动迁移；重装前会先停止已注册的服务。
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
