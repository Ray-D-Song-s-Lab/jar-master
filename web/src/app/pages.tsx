import { Card, Stack } from 'react-bootstrap'
import { getActiveDevice } from '../api/device-target.ts'
import { ErrorPage } from '../features/shared/error-page.tsx'

export function ConsoleHome() {
  const device = getActiveDevice()
  return (
    <Card>
      <Card.Header>当前主机</Card.Header>
      <Card.Body>
        <Stack gap={2}>
          <span>{device.deviceName}</span>
          <span className="text-secondary">{device.deviceVisitAddress || '本机'}</span>
        </Stack>
      </Card.Body>
    </Card>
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
