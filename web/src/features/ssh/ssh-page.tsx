import '@xterm/xterm/css/xterm.css'
import { Terminal } from '@xterm/xterm'
import { Alert, Button, Card, Form, Stack } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { useEffect, useRef, useState } from 'react'
import { getLocalWebSocketUrl } from '../../api/device-target.ts'

interface ConnectionOptions { host: string; port: number; username: string; password: string; operate: 'connect' }

const storageKey = 'jarmaster-ssh-connect'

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
    <Stack gap={2} className="h-100">
      <div className="d-flex justify-content-end">
        <Button onClick={onClose}>关闭终端</Button>
      </div>
      {error && <Alert variant="danger">{error}</Alert>}
      <div ref={terminalRef} style={{ flex: 1, minHeight: 0, width: '100%', background: '#000', padding: 8 }} />
    </Stack>
  )
}

export function SshPage() {
  const saved = loadSavedConnection()
  const { register, handleSubmit, formState: { errors } } = useForm<ConnectionOptions>({
    defaultValues: { port: saved?.port ?? 22, username: saved?.username ?? 'root', host: saved?.host ?? '', password: saved?.password ?? '' },
  })
  const [options, setOptions] = useState<ConnectionOptions>()

  if (options) return <SshTerminal options={options} onClose={() => setOptions(undefined)} />

  return (
    <Card className="mx-auto" style={{ maxWidth: 520 }}>
      <Card.Header>SSH 终端</Card.Header>
      <Card.Body>
        <Form onSubmit={handleSubmit(values => {
          const connection = { ...values, operate: 'connect' as const }
          saveConnection(connection)
          setOptions(connection)
        })}>
          <Form.Group className="mb-3">
            <Form.Label>主机</Form.Label>
            <Form.Control autoFocus isInvalid={Boolean(errors.host)} {...register('host', { required: '请输入主机地址' })} />
            <Form.Control.Feedback type="invalid">{errors.host?.message}</Form.Control.Feedback>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>端口</Form.Label>
            <Form.Control type="number" isInvalid={Boolean(errors.port)} {...register('port', { required: '请输入端口', valueAsNumber: true, min: 1, max: 65535 })} />
            <Form.Control.Feedback type="invalid">{errors.port?.message}</Form.Control.Feedback>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>账号</Form.Label>
            <Form.Control autoComplete="username" isInvalid={Boolean(errors.username)} {...register('username', { required: '请输入账号' })} />
            <Form.Control.Feedback type="invalid">{errors.username?.message}</Form.Control.Feedback>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>密码</Form.Label>
            <Form.Control type="password" autoComplete="current-password" isInvalid={Boolean(errors.password)} {...register('password', { required: '请输入密码' })} />
            <Form.Control.Feedback type="invalid">{errors.password?.message}</Form.Control.Feedback>
          </Form.Group>
          <Button type="submit" variant="primary">连接</Button>
        </Form>
      </Card.Body>
    </Card>
  )
}
