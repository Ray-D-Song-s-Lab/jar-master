import '@xterm/xterm/css/xterm.css'
import { Terminal } from '@xterm/xterm'
import { Alert, Button, Card, Form, Input, InputNumber, Space, Typography } from 'antd'
import { useEffect, useRef, useState } from 'react'
import { getLocalWebSocketUrl } from '../../api/device-target.ts'

interface ConnectionOptions { host: string; port: number; username: string; password: string; operate: 'connect' }

const storageKey = 'jarmanage-ssh-connect'

function loadSavedConnection(): Partial<ConnectionOptions> | undefined {
  const value = localStorage.getItem(storageKey)
  return value ? JSON.parse(value) as Partial<ConnectionOptions> : undefined
}

function saveConnection(values: ConnectionOptions) {
  localStorage.setItem(storageKey, JSON.stringify(values))
}

function SshTerminal({ options, onClose }: { options: ConnectionOptions; onClose: () => void }) {
  const terminalRef = useRef<HTMLDivElement>(null)
  const [error, setError] = useState<string>()
  useEffect(() => {
    const container = terminalRef.current
    if (!container) return
    const terminal = new Terminal({ cursorBlink: true, cursorStyle: 'block', scrollback: 10_000, tabStopWidth: 8, fontSize: 14 })
    const socket = new WebSocket(getLocalWebSocketUrl('websocket/ssh'))
    const resize = () => {
      const cols = Math.max(40, Math.floor((container.clientWidth - 10) / 8.5))
      const rows = Math.max(10, Math.floor((container.clientHeight - 10) / 17))
      terminal.resize(cols, rows)
      if (socket.readyState === WebSocket.OPEN) socket.send(JSON.stringify({ operate: 'resize', cols, rows }))
      return { cols, rows }
    }
    terminal.open(container)
    terminal.write('Connecting...\r\n')
    const onData = terminal.onData(data => socket.readyState === WebSocket.OPEN && socket.send(JSON.stringify({ operate: 'command', command: data })))
    socket.onopen = () => { const { cols, rows } = resize(); socket.send(JSON.stringify({ ...options, cols, rows })) }
    socket.onmessage = event => { const data = String(event.data); terminal.write(data); if (data.includes('\r\nlogout')) onClose() }
    socket.onerror = () => setError('SSH WebSocket 连接失败')
    socket.onclose = () => terminal.write('\r\nConnection closed')
    const observer = new ResizeObserver(resize)
    observer.observe(container)
    return () => { observer.disconnect(); onData.dispose(); socket.close(); terminal.dispose() }
  }, [options, onClose])
  return (
    <Space orientation="vertical" style={{ width: '100%', height: '100%', display: 'flex' }}>
      <div className="flex items-center justify-between">
        <Typography.Title level={2} className="!mb-0">SSH 终端</Typography.Title>
        <Button onClick={onClose}>关闭终端</Button>
      </div>
      {error && <Alert type="error" message={error} />}
      <div ref={terminalRef} style={{ flex: 1, minHeight: 0, width: '100%', background: '#000', padding: 8 }} />
    </Space>
  )
}

export function SshPage() {
  const [form] = Form.useForm<ConnectionOptions>()
  const [options, setOptions] = useState<ConnectionOptions>()
  const saved = loadSavedConnection()

  if (options) return <SshTerminal options={options} onClose={() => setOptions(undefined)} />

  return (
    <Card className="mx-auto max-w-xl" title="SSH 终端">
      <Form
        form={form}
        layout="vertical"
        initialValues={{ port: saved?.port ?? 22, username: saved?.username ?? 'root', host: saved?.host ?? '', password: saved?.password ?? '' }}
        onFinish={values => {
          const connection = { ...values, operate: 'connect' as const }
          saveConnection(connection)
          setOptions(connection)
        }}
      >
        <Form.Item label="主机" name="host" rules={[{ required: true, message: '请输入主机地址' }]}><Input autoFocus /></Form.Item>
        <Form.Item label="端口" name="port" rules={[{ required: true, message: '请输入端口' }]}><InputNumber className="w-full" min={1} max={65535} /></Form.Item>
        <Form.Item label="账号" name="username" rules={[{ required: true, message: '请输入账号' }]}><Input autoComplete="username" /></Form.Item>
        <Form.Item label="密码" name="password" rules={[{ required: true, message: '请输入密码' }]}><Input.Password autoComplete="current-password" /></Form.Item>
        <Button htmlType="submit" type="primary">连接</Button>
      </Form>
    </Card>
  )
}