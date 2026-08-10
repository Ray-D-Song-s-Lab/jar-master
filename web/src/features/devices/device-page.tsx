import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Card, Form, Input, Modal, Popconfirm, Space, Typography } from 'antd'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { useState } from 'react'
import { useNavigate } from 'react-router'
import { LOCAL_DEVICE_ID, setActiveDevice } from '../../api/device-target.ts'
import { resetDeviceSession } from '../../app/device-session.ts'
import { loginRemote, verifyRemoteSession } from '../auth/api.ts'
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
  const [form] = Form.useForm<DeviceFormValues>()
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const saveMutation = useMutation({
    mutationFn: (values: DeviceFormValues) => saveDevice({ ...values, deviceID: device?.deviceID ?? '' }),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['devices'] })
      message.success('保存成功')
      onClose()
    },
  })

  return (
    <Modal
      destroyOnHidden
      open
      title={device ? '编辑主机' : '新增主机'}
      okText="保存"
      confirmLoading={saveMutation.isPending}
      onCancel={onClose}
      onOk={() => form.validateFields().then(values => saveMutation.mutate(values))}
    >
      <Form form={form} layout="vertical" initialValues={device ?? undefined}>
        <Form.Item label="主机名称" name="deviceName" rules={[{ required: true, message: '请输入主机名称' }]}>
          <Input autoFocus />
        </Form.Item>
        <Form.Item label="访问地址" name="deviceVisitAddress" rules={[{ required: true, type: 'url', message: '请输入有效的访问地址' }]}>
          <Input placeholder="http://192.168.1.10:8080/" />
        </Form.Item>
        <Form.Item label="用户名" name="deviceUserName" rules={[{ required: true, message: '请输入用户名' }]}>
          <Input autoComplete="username" />
        </Form.Item>
        <Form.Item label="密码" name="devicePassword" rules={[{ required: true, message: '请输入密码' }]}>
          <Input.Password autoComplete="current-password" />
        </Form.Item>
      </Form>
      {saveMutation.error && <Alert className="mt-4" type="error" message={saveMutation.error.message} />}
    </Modal>
  )
}

export function DevicePage() {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const [editingDevice, setEditingDevice] = useState<Device | null | undefined>()
  const devicesQuery = useQuery({ queryKey: ['devices'], queryFn: listDevices })
  const deleteMutation = useMutation({
    mutationFn: deleteDevice,
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['devices'] })
      message.success('删除成功')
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
  const devices = [localDevice, ...(devicesQuery.data ?? [])]

  return (
    <main className="mx-auto max-w-6xl p-6">
      <div className="mb-6">
        <Typography.Title level={2} className="!mb-1">主机管理</Typography.Title>
        <Typography.Text type="secondary">选择要管理的 JarManage 主机。</Typography.Text>
        <div className="mt-4">
          <Button type="primary" onClick={() => setEditingDevice(null)}>新增主机</Button>
        </div>
      </div>
      {devicesQuery.isLoading ? <CenteredSpin variant="section" /> : devicesQuery.error ? <Alert type="error" message={devicesQuery.error.message} /> : (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {devices.map(device => (
            <Card key={device.deviceID} title={device.deviceName}>
              <Space orientation="vertical" className="w-full" size="middle">
                <Typography.Text type="secondary">{device.deviceVisitAddress || '本机'}</Typography.Text>
                <Space wrap>
                  <Button loading={connectMutation.isPending && connectMutation.variables === device.deviceID} type="primary" onClick={() => connectMutation.mutate(device.deviceID)}>进入管理</Button>
                  {device.deviceID !== LOCAL_DEVICE_ID && <>
                    <Button onClick={() => setEditingDevice(device)}>编辑</Button>
                    <Popconfirm title="确认删除此主机？" okText="删除" cancelText="取消" onConfirm={() => deleteMutation.mutate(device.deviceID)}>
                      <Button danger loading={deleteMutation.isPending && deleteMutation.variables === device.deviceID}>删除</Button>
                    </Popconfirm>
                  </>}
                </Space>
              </Space>
            </Card>
          ))}
        </div>
      )}
      {connectMutation.error && <Alert className="mt-4" type="error" message={connectMutation.error.name === 'AbortError' ? '主机连接超时' : connectMutation.error.message} />}
      {editingDevice !== undefined && <DeviceForm device={editingDevice} onClose={() => setEditingDevice(undefined)} />}
    </main>
  )
}
