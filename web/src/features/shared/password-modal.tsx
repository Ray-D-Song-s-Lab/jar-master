import { useEffect } from 'react'
import { Alert, Button, Form, Modal } from 'react-bootstrap'
import { useForm } from 'react-hook-form'

interface PasswordValues {
  password: string
  confirm: string
}

/**
 * 组件密码修改弹窗。校验规则与后端一致：8-64 位可打印 ASCII，不含引号与反斜杠，
 * 因为密码要原样写进配置文件与凭据文件。提交由调用方负责，弹窗只做输入与校验。
 */
export function PasswordModal({
  show,
  title,
  hint,
  pending,
  onClose,
  onSubmit,
}: {
  show: boolean
  title: string
  hint: string
  pending?: boolean
  onClose: () => void
  onSubmit: (password: string) => void
}) {
  const blank: PasswordValues = { password: '', confirm: '' }
  const { register, handleSubmit, reset, getValues, formState: { errors } } = useForm<PasswordValues>({
    defaultValues: blank,
  })

  useEffect(() => {
    if (show) reset(blank)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [show])

  const close = () => {
    reset(blank)
    onClose()
  }

  return (
    <Modal show={show} onHide={close} centered>
      <Form onSubmit={handleSubmit(values => onSubmit(values.password))}>
        <Modal.Header closeButton>
          <Modal.Title as="h5">{title}</Modal.Title>
        </Modal.Header>
        <Modal.Body>
          <Form.Group className="mb-3">
            <Form.Label>新密码</Form.Label>
            <Form.Control
              type="password"
              autoComplete="new-password"
              isInvalid={Boolean(errors.password)}
              {...register('password', {
                required: '请输入新密码',
                minLength: { value: 8, message: '密码长度必须在 8 到 64 个字符之间' },
                maxLength: { value: 64, message: '密码长度必须在 8 到 64 个字符之间' },
                validate: value => {
                  if (/["'`\\]/.test(value)) return '密码不能包含引号或反斜杠'
                  if (/[^\x21-\x7E]/.test(value)) return '密码只能包含可打印的 ASCII 字符，且不能有空格'
                  return true
                },
              })}
            />
            <Form.Control.Feedback type="invalid">{errors.password?.message}</Form.Control.Feedback>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>确认新密码</Form.Label>
            <Form.Control
              type="password"
              autoComplete="new-password"
              isInvalid={Boolean(errors.confirm)}
              {...register('confirm', {
                validate: value => value === getValues('password') || '两次输入的密码不一致',
              })}
            />
            <Form.Control.Feedback type="invalid">{errors.confirm?.message}</Form.Control.Feedback>
          </Form.Group>
          <Alert variant="warning" className="mb-0 small">{hint}</Alert>
        </Modal.Body>
        <Modal.Footer>
          <Button variant="outline-secondary" onClick={close}>取消</Button>
          <Button type="submit" variant="primary" disabled={pending}>
            {pending ? '修改中...' : '确认修改'}
          </Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}
