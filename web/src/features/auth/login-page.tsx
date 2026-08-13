import { useMutation } from '@tanstack/react-query'
import { Alert, Button, Card, Form } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { useLocation, useNavigate } from 'react-router'
import { queryClient } from '../../app/query-client.ts'
import { useToast } from '../shared/use-toast.ts'
import { login } from './api.ts'

interface LoginFormValues {
  username: string
  password: string
}

export function LoginPage() {
  const navigate = useNavigate()
  const location = useLocation()
  const toast = useToast()
  const { register, handleSubmit, formState: { errors } } = useForm<LoginFormValues>({
    defaultValues: { username: 'admin' },
  })
  const redirectTo = (location.state as { from?: string } | null)?.from ?? '/devices'

  const loginMutation = useMutation({
    mutationFn: (values: LoginFormValues) => login(values.username, values.password),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['auth-me'] })
      toast.success('登录成功')
      navigate(redirectTo, { replace: true })
    },
  })

  return (
    <main className="page page-center flex-fill p-4">
      <div className="container-tight">
        <Card className="card-md">
          <Card.Body>
            <h2 className="text-center mb-1">JarMaster</h2>
            <p className="text-secondary text-center mb-4">请输入账号密码登录</p>
            <Form onSubmit={handleSubmit(values => loginMutation.mutate(values))}>
              <Form.Group className="mb-3" controlId="username">
                <Form.Label>用户名</Form.Label>
                <div className="input-group">
                  <span className="input-group-text"><i className="bi bi-person" /></span>
                  <Form.Control
                    autoComplete="username"
                    autoFocus
                    isInvalid={Boolean(errors.username)}
                    {...register('username', { required: '请输入用户名' })}
                  />
                  <Form.Control.Feedback type="invalid">{errors.username?.message}</Form.Control.Feedback>
                </div>
              </Form.Group>
              <Form.Group className="mb-3" controlId="password">
                <Form.Label>密码</Form.Label>
                <div className="input-group">
                  <span className="input-group-text"><i className="bi bi-lock" /></span>
                  <Form.Control
                    type="password"
                    autoComplete="current-password"
                    isInvalid={Boolean(errors.password)}
                    {...register('password', { required: '请输入密码' })}
                  />
                  <Form.Control.Feedback type="invalid">{errors.password?.message}</Form.Control.Feedback>
                </div>
              </Form.Group>
              <Button type="submit" variant="primary" className="w-100" disabled={loginMutation.isPending}>
                {loginMutation.isPending ? '登录中...' : '登录'}
              </Button>
            </Form>
            {loginMutation.error && (
              <Alert variant="danger" className="mt-3 mb-0">{loginMutation.error.message}</Alert>
            )}
          </Card.Body>
        </Card>
      </div>
    </main>
  )
}
