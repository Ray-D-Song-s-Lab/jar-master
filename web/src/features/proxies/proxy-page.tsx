import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Form, Input, Modal, Popconfirm, Space, Table, Typography } from 'antd'
import { useState } from 'react'
import { deleteProxy, listProxies, saveProxy } from './api.ts'
import type { ProxyRule } from './api.ts'

const pageSize = 15
type ProxyValues = Omit<ProxyRule, 'proxyID'>

function ProxyModal({ proxy, onClose }: { proxy: ProxyRule | null; onClose: () => void }) {
  const [form] = Form.useForm<ProxyValues>()
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const mutation = useMutation({
    mutationFn: (values: ProxyValues) => saveProxy({ ...values, proxyID: proxy?.proxyID ?? '' }),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['proxies'] })
      message.success('保存成功')
      onClose()
    },
  })
  return <Modal destroyOnHidden open title={proxy ? '修改代理' : '新增代理'} okText="保存" confirmLoading={mutation.isPending} onCancel={onClose} onOk={() => form.validateFields().then(values => mutation.mutate(values))}>
    <Form form={form} layout="vertical" initialValues={proxy ?? undefined}>
      <Form.Item label="代理名称" name="proxyName" rules={[{ required: true, message: '请输入代理名称' }]}><Input autoFocus /></Form.Item>
      <Form.Item label="访问路由" name="proxyRoutePattern" rules={[{ required: true, message: '请输入访问路由' }]}><Input placeholder="/api/*" /></Form.Item>
      <Form.Item label="代理路径" name="proxyTargetUrl" rules={[{ required: true, type: 'url', message: '请输入有效的代理路径' }]}><Input placeholder="https://example.com" /></Form.Item>
      <Form.Item label="备注" name="proxyRemark"><Input.TextArea rows={3} /></Form.Item>
    </Form>
    {mutation.error && <Alert className="mt-4" type="error" message={mutation.error.message} />}
  </Modal>
}

export function ProxyPage() {
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const [input, setInput] = useState('')
  const [proxyName, setProxyName] = useState('')
  const [pageIndex, setPageIndex] = useState(1)
  const [editingProxy, setEditingProxy] = useState<ProxyRule | null | undefined>()
  const proxiesQuery = useQuery({ queryKey: ['proxies', proxyName, pageIndex], queryFn: () => listProxies(proxyName, pageIndex, pageSize) })
  const deleteMutation = useMutation({
    mutationFn: deleteProxy,
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['proxies'] })
      message.success('删除成功')
    },
    onError: error => message.error(error.message),
  })
  const search = () => { setPageIndex(1); setProxyName(input) }
  return <Space orientation="vertical" size="large" className="w-full">
    <div className="flex items-center justify-between gap-4"><Typography.Title level={2} className="!mb-0">动态代理</Typography.Title><Button type="primary" onClick={() => setEditingProxy(null)}>新增代理</Button></div>
    <Space.Compact className="max-w-md"><Input value={input} placeholder="代理名称" onChange={event => setInput(event.target.value)} onPressEnter={search} /><Button type="primary" onClick={search}>搜索</Button></Space.Compact>
    {proxiesQuery.error ? <Alert type="error" message={proxiesQuery.error.message} /> : <Table<ProxyRule>
      loading={proxiesQuery.isLoading} dataSource={proxiesQuery.data?.rows} rowKey="proxyID"
      pagination={{ current: pageIndex, pageSize, total: proxiesQuery.data?.total, showSizeChanger: false, onChange: setPageIndex }}
      columns={[
        { title: '代理名称', dataIndex: 'proxyName' },
        { title: '访问路由', dataIndex: 'proxyRoutePattern' },
        { title: '代理路径', dataIndex: 'proxyTargetUrl' },
        { title: '备注', dataIndex: 'proxyRemark' },
        { title: '操作', width: 180, align: 'center', render: (_, proxy) => <Space><Button size="small" onClick={() => setEditingProxy(proxy)}>编辑</Button><Popconfirm title="确认删除此代理？" okText="删除" cancelText="取消" onConfirm={() => deleteMutation.mutate(proxy.proxyID)}><Button danger size="small" loading={deleteMutation.isPending && deleteMutation.variables === proxy.proxyID}>删除</Button></Popconfirm></Space> },
      ]}
    />}
    {editingProxy !== undefined && <ProxyModal proxy={editingProxy} onClose={() => setEditingProxy(undefined)} />}
  </Space>
}
