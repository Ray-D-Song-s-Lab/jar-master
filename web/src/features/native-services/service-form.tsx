import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { Alert, Button, Col, Form, InputGroup, Modal, Row, Stack } from 'react-bootstrap'
import { saveBinaryService, type BinaryService } from './api.ts'

interface ArgRow {
  id: number
  value: string
}

interface EnvRow {
  id: number
  name: string
  value: string
  saved: boolean
}

export function BinaryServiceForm({ service, onClose, onSaved }: {
  service?: BinaryService
  onClose: () => void
  onSaved: (id: string) => void
}) {
  const queryClient = useQueryClient()
  const [name, setName] = useState(service?.name ?? '')
  const [args, setArgs] = useState<ArgRow[]>(service?.args.map((value, id) => ({ id, value })) ?? [])
  const [env, setEnv] = useState<EnvRow[]>(service?.envNames.map((name, id) => ({ id, name, value: '', saved: true })) ?? [])
  const [autostart, setAutostart] = useState(service?.autostart ?? false)
  const [healthEnabled, setHealthEnabled] = useState(Boolean(service?.health))
  const [port, setPort] = useState(service?.health?.port.toString() ?? '')
  const [path, setPath] = useState(service?.health?.path ?? '/health')
  const [validation, setValidation] = useState('')
  const mutation = useMutation({
    mutationFn: saveBinaryService,
    onSuccess: async ({ id }) => {
      await queryClient.invalidateQueries({ queryKey: ['native-services'] })
      onSaved(id)
    },
  })

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const envPatch = Object.create(null) as Record<string, string | null>
    const keys = new Set<string>()
    for (const row of env) {
      if (keys.has(row.name)) {
        setValidation('环境变量名不能重复')
        return
      }
      keys.add(row.name)
      if (!row.saved || row.value !== '') envPatch[row.name] = row.value
    }
    for (const key of service?.envNames ?? []) {
      if (!keys.has(key)) envPatch[key] = null
    }
    setValidation('')
    mutation.mutate({
      id: service?.id, name, args: args.map(row => row.value), env: envPatch, autostart,
      health: healthEnabled ? { port: Number(port), path } : null,
    })
  }

  return (
    <Modal show onHide={onClose} size="lg" backdrop={mutation.isPending ? 'static' : true}>
      <Form onSubmit={submit}>
        <Modal.Header closeButton={!mutation.isPending}>
          <Modal.Title>{service ? '编辑服务' : '新建服务'}</Modal.Title>
        </Modal.Header>
        <Modal.Body>
          <Stack gap={3}>
            <Form.Group controlId="native-service-name">
              <Form.Label>服务名称</Form.Label>
              <Form.Control autoFocus required maxLength={160} value={name} onChange={event => setName(event.target.value)} />
            </Form.Group>
            <fieldset>
              <legend className="fs-6">启动参数</legend>
              <Stack gap={2}>
                {args.map((row, index) => (
                  <InputGroup key={row.id}>
                    <Form.Control aria-label={`参数 ${index + 1}`} value={row.value} onChange={event => setArgs(previous => previous.map(item => item.id === row.id ? { ...item, value: event.target.value } : item))} />
                    <Button variant="outline-secondary" aria-label={`删除参数 ${index + 1}`} onClick={() => setArgs(previous => previous.filter(item => item.id !== row.id))}>删除</Button>
                  </InputGroup>
                ))}
                <div><Button variant="outline-primary" size="sm" onClick={() => setArgs(previous => [...previous, { id: (previous.at(-1)?.id ?? -1) + 1, value: '' }])}>添加参数</Button></div>
              </Stack>
            </fieldset>
            <fieldset>
              <legend className="fs-6">环境变量</legend>
              <Stack gap={2}>
                {env.map((row, index) => (
                  <InputGroup key={row.id}>
                    <Form.Control aria-label={`变量名 ${index + 1}`} placeholder="变量名" required pattern="[A-Za-z_][A-Za-z0-9_]*" readOnly={row.saved} value={row.name} onChange={event => setEnv(previous => previous.map(item => item.id === row.id ? { ...item, name: event.target.value } : item))} />
                    <Form.Control aria-label={`变量值 ${index + 1}`} type="password" autoComplete="new-password" placeholder={row.saved ? '留空保留现有值' : '变量值'} value={row.value} onChange={event => setEnv(previous => previous.map(item => item.id === row.id ? { ...item, value: event.target.value } : item))} />
                    <Button variant="outline-secondary" aria-label={`删除环境变量 ${index + 1}`} onClick={() => setEnv(previous => previous.filter(item => item.id !== row.id))}>删除</Button>
                  </InputGroup>
                ))}
                <div><Button variant="outline-primary" size="sm" onClick={() => setEnv(previous => [...previous, { id: (previous.at(-1)?.id ?? -1) + 1, name: '', value: '', saved: false }])}>添加环境变量</Button></div>
              </Stack>
            </fieldset>
            <Form.Check id="native-service-autostart" label="开机启动" checked={autostart} onChange={event => setAutostart(event.target.checked)} />
            <Form.Check id="native-service-health" label="启用本机 HTTP 健康检查" checked={healthEnabled} onChange={event => setHealthEnabled(event.target.checked)} />
            {healthEnabled && (
              <Row className="g-2">
                <Col sm={4}>
                  <Form.Group controlId="native-service-port">
                    <Form.Label>端口</Form.Label>
                    <Form.Control type="number" required min={1} max={65535} value={port} onChange={event => setPort(event.target.value)} />
                  </Form.Group>
                </Col>
                <Col sm={8}>
                  <Form.Group controlId="native-service-health-path">
                    <Form.Label>检查路径</Form.Label>
                    <Form.Control required value={path} onChange={event => setPath(event.target.value)} />
                  </Form.Group>
                </Col>
              </Row>
            )}
            {(validation || mutation.error) && <Alert variant="danger" className="mb-0">{validation || mutation.error?.message}</Alert>}
          </Stack>
        </Modal.Body>
        <Modal.Footer>
          <span className="text-body-secondary me-auto">配置在下次部署时生效。</span>
          <Button variant="secondary" onClick={onClose} disabled={mutation.isPending}>取消</Button>
          <Button type="submit" disabled={mutation.isPending}>保存</Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}
