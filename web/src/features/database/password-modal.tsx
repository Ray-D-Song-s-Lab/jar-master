import { useEffect } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Alert, Button, Form, Modal } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { useToast } from '../shared/use-toast.ts'
import { changeDbPassword } from './api.ts'
import type { DbMeta } from './api.ts'

interface PasswordValues {
  password: string
  confirm: string
}

export function PasswordModal({
  show,
  meta,
  user,
  onClose,
}: {
  show: boolean
  meta: DbMeta
  user: string
  onClose: () => void
}) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const blank: PasswordValues = { password: '', confirm: '' }
  const { register, handleSubmit, reset, getValues, formState: { errors } } = useForm<PasswordValues>({
    defaultValues: blank,
  })

  useEffect(() => {
    if (show) reset(blank)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [show])

  const changeMutation = useMutation({
    mutationFn: (values: PasswordValues) => changeDbPassword(meta.kind, values.password),
    onSuccess: async result => {
      await queryClient.invalidateQueries({ queryKey: ['db-status', meta.kind] })
      await queryClient.invalidateQueries({ queryKey: ['db-credentials', meta.kind] })
      if (result?.warning) {
        toast.error(`密码已修改，但凭据文件写入失败：${result.warning}`)
      } else {
        toast.success('密码已修改')
      }
      reset(blank)
      onClose()
    },
    onError: error => toast.error(error.message),
  })

  const close = () => {
    reset(blank)
    onClose()
  }

  return (
    <Modal show={show} onHide={close} centered>
      <Form onSubmit={handleSubmit(values => changeMutation.mutate(values))}>
        <Modal.Header closeButton>
          <Modal.Title as="h5">修改 {user} 密码</Modal.Title>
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
          <Alert variant="warning" className="mb-0 small">
            密码会同时更新到数据库、JarMaster 配置与凭据文件；已经使用旧密码的应用需要同步修改。
          </Alert>
        </Modal.Body>
        <Modal.Footer>
          <Button variant="outline-secondary" onClick={close}>取消</Button>
          <Button type="submit" variant="primary" disabled={changeMutation.isPending}>
            {changeMutation.isPending ? '修改中...' : '确认修改'}
          </Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}
