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

export function NotFound() {
  return (
    <Result
      status="404"
      title="页面不存在"
      extra={<Link to="/console"><Button type="primary">返回控制台</Button></Link>}
    />
  )
}
