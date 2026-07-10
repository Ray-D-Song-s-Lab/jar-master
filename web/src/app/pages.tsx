import { Button, Card, Result, Space, Typography } from 'antd'
import { Link } from 'react-router'
import { getActiveDevice } from '../api/device-target.ts'

export function ConsoleHome() {
  const device = getActiveDevice()
  return (
    <Card title="当前主机">
      <Space orientation="vertical">
        <Typography.Text>{device.deviceName}</Typography.Text>
        <Typography.Text type="secondary">{device.deviceVisitAddress || '本机'}</Typography.Text>
      </Space>
    </Card>
  )
}

export function ErrorPage({ status, title }: { status: '404' | '500' | '403'; title: string }) {
  return (
    <Result
      status={status}
      title={title}
      extra={<Link to="/console"><Button type="primary">返回控制台</Button></Link>}
    />
  )
}

export function NotFound() {
  return <ErrorPage status="404" title="很抱歉，你访问的页面找不到了" />
}

export function ServerError() {
  return <ErrorPage status="500" title="系统发生错误，请联系管理员" />
}

export function RedisDisabledError() {
  return <ErrorPage status="403" title="redis管理未开启" />
}

export function RedisConfigError() {
  return <ErrorPage status="403" title="redis连接信息配置错误" />
}