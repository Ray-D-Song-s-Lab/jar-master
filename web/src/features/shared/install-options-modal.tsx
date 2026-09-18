import { useEffect } from 'react'
import { Alert, Button, Form, Modal } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { validateInstallPath } from './install-path.ts'

export interface InstallOptions {
  installPath: string
  user: string
  password: string
  listen?: string
}

export function InstallOptionsModal({
  show,
  title,
  currentPath,
  defaultPath,
  passwordHint,
  showBindAddress = false,
  bindAddress,
  bindAddressHint,
  requirePasswordWithUser = false,
  showUser = true,
  passwordLabel = '密码',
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
  /** Show a service bind address field for installers that support it. */
  showBindAddress?: boolean
  /** Current or default bind address shown by the optional field. */
  bindAddress?: string
  /** Explanation shown below the optional bind address field. */
  bindAddressHint?: string
  /** Redis 的 ACL 用户必须带密码。 */
  requirePasswordWithUser?: boolean
  showUser?: boolean
  passwordLabel?: string
  submitLabel: string
  onCancel: () => void
  onSubmit: (options: InstallOptions) => void
}) {
  const blank = { installPath: currentPath ?? '', user: '', password: '', listen: bindAddress ?? '' }
  const { register, handleSubmit, reset, watch, formState: { errors } } = useForm<InstallOptions>({
    defaultValues: blank,
  })
  const user = watch('user').trim()

  // The install path can change between openings, and passwords should never
  // survive a cancelled dialog.
  useEffect(() => {
    if (show) reset(blank)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [show, currentPath, bindAddress])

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
            ...(showBindAddress ? { listen: values.listen?.trim() } : {}),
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
              {...register('installPath', { validate: value => validateInstallPath(value) })}
            />
            <Form.Control.Feedback type="invalid">{errors.installPath?.message}</Form.Control.Feedback>
            <Form.Text className="text-secondary">
              留空则安装到默认位置。路径只能包含 ASCII 字符，且不能含空格。
            </Form.Text>
          </Form.Group>
          {showBindAddress && (
            <Form.Group className="mb-3">
              <Form.Label>绑定地址</Form.Label>
              <Form.Control
                placeholder="0.0.0.0"
                isInvalid={Boolean(errors.listen)}
                {...register('listen', {
                  validate: value => !value?.trim() || /^[a-zA-Z0-9.:_ -]+$/.test(value.trim())
                    || '绑定地址只能包含字母、数字与 . : _ - 字符，多个地址用空格分隔',
                })}
              />
              <Form.Control.Feedback type="invalid">{errors.listen?.message}</Form.Control.Feedback>
              <Form.Text className="text-secondary">
                {bindAddressHint ?? '默认监听所有网卡；如只需本机访问可填写 127.0.0.1。'}
              </Form.Text>
            </Form.Group>
          )}
          {showUser && <Form.Group className="mb-3">
            <Form.Label>用户名</Form.Label>
            <Form.Control autoComplete="off" placeholder="留空使用默认账号" {...register('user')} />
          </Form.Group>}
          <Form.Group className="mb-3">
            <Form.Label>{passwordLabel}</Form.Label>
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
