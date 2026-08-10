import { LockOutlined, UserOutlined } from '@ant-design/icons'
import { useMutation } from '@tanstack/react-query'
import { Alert, App, Button, Card, Form, Input, Typography } from 'antd'
import { useLocation, useNavigate } from 'react-router'
import { queryClient } from '../../app/query-client.ts'
import { login } from './api.ts'

interface LoginFormValues {
  username: string
  password: string
}

export function LoginPage() {
  const navigate = useNavigate()
  const location = useLocation()
  const { message } = App.useApp()
  const [form] = Form.useForm<LoginFormValues>()
  const redirectTo = (location.state as { from?: string } | null)?.from ?? '/devices'

  const loginMutation = useMutation({
    mutationFn: (values: LoginFormValues) => login(values.username, values.password),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['auth-me'] })
      message.success('登录成功')
      navigate(redirectTo, { replace: true })
    },
  })

  return (
    <main className="flex min-h-screen items-center justify-center bg-[#f5f5f5] p-6">
      <Card className="w-full max-w-md shadow-sm">
        <Typography.Title level={3} className="!mb-1 text-center">JarManage</Typography.Title>
        <Typography.Paragraph type="secondary" className="!mb-6 text-center">
          请输入账号密码登录
        </Typography.Paragraph>
        <Form
          form={form}
          layout="vertical"
          initialValues={{ username: 'admin' }}
          onFinish={values => loginMutation.mutate(values)}
        >
          <Form.Item
            label="用户名"
            name="username"
            rules={[{ required: true, message: '请输入用户名' }]}
          >
            <Input prefix={<UserOutlined />} autoComplete="username" autoFocus />
          </Form.Item>
          <Form.Item
            label="密码"
            name="password"
            rules={[{ required: true, message: '请输入密码' }]}
          >
            <Input.Password prefix={<LockOutlined />} autoComplete="current-password" />
          </Form.Item>
          <Button type="primary" htmlType="submit" block loading={loginMutation.isPending}>
            登录
          </Button>
        </Form>
        {loginMutation.error && (
          <Alert className="mt-4" type="error" message={loginMutation.error.message} />
        )}
      </Card>
    </main>
  )
}
