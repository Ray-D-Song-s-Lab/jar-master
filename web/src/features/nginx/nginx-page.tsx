import Editor from '@monaco-editor/react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Form, Input, Modal, Space, Switch, Typography } from 'antd'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { useEffect, useState } from 'react'
import { post } from '../../api/client.ts'
import { NginxFiles } from './nginx-files.tsx'

const getHome = () => post<{ nginxHome: string; check: boolean }>('api/nginx/home/detail')
const saveHome = (nginxHome: string) => post<void>('api/nginx/home/save', { nginxHome })
const getConfig = () => post<{ obj: string }>('api/nginx/config/detail').then(data => data.obj)
const saveConfig = (fileContent: string, reloadService: boolean) => post<void>('api/nginx/config/update', { fileContent, reloadService: reloadService ? '1' : '' })

function ConfigModal({ onClose }: { onClose: () => void }) {
  const query = useQuery({ queryKey: ['nginx-config'], queryFn: getConfig })
  const [content, setContent] = useState<string>()
  const [reload, setReload] = useState(false)
  const { message } = App.useApp()
  const mutation = useMutation({
    mutationFn: () => saveConfig(content ?? query.data ?? '', reload),
    onSuccess: () => {
      message.success(reload ? '保存并重载成功' : '保存成功')
      onClose()
    },
    onError: error => message.error(error.message),
  })
  return (
    <Modal destroyOnHidden open width={1100} title="编辑 nginx.conf" okText="保存" confirmLoading={mutation.isPending} onCancel={onClose} onOk={() => mutation.mutate()}>
      {query.isLoading ? <CenteredSpin variant="modal" /> : query.error ? <Alert type="error" message={query.error.message} /> : (
        <>
          <Space className="mb-3">
            <Typography.Text>保存后重载服务</Typography.Text>
            <Switch checked={reload} onChange={setReload} />
          </Space>
          <Editor height="65vh" language="nginx" theme="vs-dark" value={content ?? query.data} onChange={value => setContent(value ?? '')} options={{ minimap: { enabled: false }, wordWrap: 'on' }} />
        </>
      )}
    </Modal>
  )
}

export function NginxPage() {
  const [form] = Form.useForm<{ nginxHome: string }>()
  const [editing, setEditing] = useState(false)
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const homeQuery = useQuery({ queryKey: ['nginx-home'], queryFn: getHome })
  useEffect(() => {
    if (homeQuery.data) form.setFieldsValue({ nginxHome: homeQuery.data.nginxHome })
  }, [form, homeQuery.data])
  const mutation = useMutation({
    mutationFn: ({ nginxHome }: { nginxHome: string }) => saveHome(nginxHome),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['nginx-home'] })
      message.success('保存成功')
    },
    onError: error => message.error(error.message),
  })

  return (
    <Space orientation="vertical" size="middle" className="w-full">
      <Form form={form} layout="inline" onFinish={values => mutation.mutate(values)}>
        <Form.Item label="Nginx 安装目录" name="nginxHome" rules={[{ required: true, message: '请输入安装目录' }]}>
          <Input className="w-96" />
        </Form.Item>
        <Form.Item>
          <Space>
            <Button htmlType="submit" type="primary" loading={mutation.isPending}>保存</Button>
            <Button disabled={!homeQuery.data?.check} onClick={() => setEditing(true)}>编辑 nginx.conf</Button>
          </Space>
        </Form.Item>
      </Form>
      {homeQuery.data && !homeQuery.data.check && (
        <Alert type="warning" message="安装目录尚未验证，请保存正确目录后再编辑配置。" />
      )}
      {homeQuery.data?.check && <NginxFiles />}
      {editing && <ConfigModal onClose={() => setEditing(false)} />}
    </Space>
  )
}