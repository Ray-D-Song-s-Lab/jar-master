import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Button, Card, Col, Form, Modal, Row, Stack } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router'
import { LOCAL_DEVICE_ID, setActiveDevice } from '../../api/device-target.ts'
import { resetDeviceSession } from '../../app/device-session.ts'
import { loginRemote, verifyRemoteSession } from '../auth/api.ts'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { useToast } from '../shared/use-toast.ts'
import { deleteDevice, getDevice, listDevices, saveDevice } from './api.ts'
import type { Device } from './api.ts'

type DeviceFormValues = Omit<Device, 'deviceID'>

const localDevice: Device = {
  deviceID: LOCAL_DEVICE_ID,
  deviceName: '本机',
  deviceVisitAddress: '',
  deviceUserName: '',
  devicePassword: '',
}

function DeviceForm({ device, onClose }: { device: Device | null; onClose: () => void }) {
  const queryClient = useQueryClient()
  const toast = useToast()
  const { register, handleSubmit, reset, formState: { errors } } = useForm<DeviceFormValues>()
  const saveMutation = useMutation({
    mutationFn: (values: DeviceFormValues) => saveDevice({ ...values, deviceID: device?.deviceID ?? '' }),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['devices'] })
      toast.success('保存成功')
      onClose()
    },
  })

  useEffect(() => {
    reset(device ?? { deviceName: '', deviceVisitAddress: '', deviceUserName: '', devicePassword: '' })
  }, [device, reset])

  return (
    <Modal show onHide={onClose}>
      <Modal.Header closeButton><Modal.Title>{device ? '编辑主机' : '新增主机'}</Modal.Title></Modal.Header>
      <Form id="device-form" onSubmit={handleSubmit(values => saveMutation.mutate(values))}>
        <Modal.Body>
          <Form.Group className="mb-3">
            <Form.Label>主机名称</Form.Label>
            <Form.Control autoFocus isInvalid={Boolean(errors.deviceName)} {...register('deviceName', { required: '请输入主机名称' })} />
            <Form.Control.Feedback type="invalid">{errors.deviceName?.message}</Form.Control.Feedback>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>访问地址</Form.Label>
            <Form.Control placeholder="http://192.168.1.10:8080/" isInvalid={Boolean(errors.deviceVisitAddress)} {...register('deviceVisitAddress', { required: '请输入有效的访问地址', pattern: { value: /^https?:\/\/.+/, message: '请输入有效的访问地址' } })} />
            <Form.Control.Feedback type="invalid">{errors.deviceVisitAddress?.message}</Form.Control.Feedback>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>用户名</Form.Label>
            <Form.Control autoComplete="username" isInvalid={Boolean(errors.deviceUserName)} {...register('deviceUserName', { required: '请输入用户名' })} />
            <Form.Control.Feedback type="invalid">{errors.deviceUserName?.message}</Form.Control.Feedback>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>密码</Form.Label>
            <Form.Control type="password" autoComplete="current-password" isInvalid={Boolean(errors.devicePassword)} {...register('devicePassword', { required: '请输入密码' })} />
            <Form.Control.Feedback type="invalid">{errors.devicePassword?.message}</Form.Control.Feedback>
          </Form.Group>
          {saveMutation.error && <Alert variant="danger">{saveMutation.error.message}</Alert>}
        </Modal.Body>
        <Modal.Footer>
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button type="submit" form="device-form" variant="primary" disabled={saveMutation.isPending}>保存</Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}

export function DevicePage() {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const toast = useToast()
  const [editingDevice, setEditingDevice] = useState<Device | null | undefined>()
  const devicesQuery = useQuery({ queryKey: ['devices'], queryFn: listDevices })
  const deleteMutation = useMutation({
    mutationFn: deleteDevice,
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['devices'] })
      toast.success('删除成功')
    },
  })
  const connectMutation = useMutation({
    mutationFn: async (deviceID: string) => {
      if (deviceID === LOCAL_DEVICE_ID) return localDevice
      const device = await getDevice(deviceID)
      const controller = new AbortController()
      const timer = window.setTimeout(() => controller.abort(), 10_000)
      try {
        const loginResult = await loginRemote(device.deviceVisitAddress, device.deviceUserName, device.devicePassword)
        await verifyRemoteSession(device.deviceVisitAddress, loginResult.sessionId)
        return { ...device, deviceSessionToken: loginResult.sessionId }
      } finally {
        window.clearTimeout(timer)
      }
    },
    onSuccess: device => {
      resetDeviceSession()
      setActiveDevice(device.deviceID === LOCAL_DEVICE_ID ? null : device)
      navigate('/console')
    },
  })
  useEffect(() => {
    if (!devicesQuery.isSuccess || devicesQuery.data.length > 0) return
    resetDeviceSession()
    setActiveDevice(null)
    navigate('/console', { replace: true })
  }, [devicesQuery.data, devicesQuery.isSuccess, navigate])

  if (devicesQuery.isSuccess && devicesQuery.data.length === 0) {
    return <CenteredSpin variant="page" />
  }

  const devices = [localDevice, ...(devicesQuery.data ?? [])]

  return (
    <main className="container-xl py-4">
      <div className="mb-4">
        <h2 className="mb-1">主机管理</h2>
        <p className="text-secondary">选择要管理的 JarMaster 主机。</p>
        <Button variant="primary" className="mt-3" onClick={() => setEditingDevice(null)}>新增主机</Button>
      </div>
      {devicesQuery.isLoading ? <CenteredSpin variant="section" /> : devicesQuery.error ? <Alert variant="danger">{devicesQuery.error.message}</Alert> : (
        <Row className="g-3">
          {devices.map(device => (
            <Col key={device.deviceID} sm={6} lg={4}>
              <Card>
                <Card.Header>{device.deviceName}</Card.Header>
                <Card.Body>
                  <Stack gap={3}>
                    <span className="text-secondary">{device.deviceVisitAddress || '本机'}</span>
                    <Stack direction="horizontal" gap={2} className="flex-wrap">
                      <Button
                        variant="primary"
                        disabled={connectMutation.isPending && connectMutation.variables === device.deviceID}
                        onClick={() => connectMutation.mutate(device.deviceID)}
                      >
                        进入管理
                      </Button>
                      {device.deviceID !== LOCAL_DEVICE_ID && (
                        <>
                          <Button variant="outline-secondary" onClick={() => setEditingDevice(device)}>编辑</Button>
                          <ConfirmButton title="确认删除此主机？" okText="删除" onConfirm={() => deleteMutation.mutate(device.deviceID)}>
                            <Button variant="danger" disabled={deleteMutation.isPending && deleteMutation.variables === device.deviceID}>删除</Button>
                          </ConfirmButton>
                        </>
                      )}
                    </Stack>
                  </Stack>
                </Card.Body>
              </Card>
            </Col>
          ))}
        </Row>
      )}
      {connectMutation.error && (
        <Alert variant="danger" className="mt-3">
          {connectMutation.error.name === 'AbortError' ? '主机连接超时' : connectMutation.error.message}
        </Alert>
      )}
      {editingDevice !== undefined && <DeviceForm device={editingDevice} onClose={() => setEditingDevice(undefined)} />}
    </main>
  )
}
