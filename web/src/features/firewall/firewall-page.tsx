import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Form, Input, Modal, Popconfirm, Radio, Space, Table, Tag, Typography } from 'antd'
import { useState } from 'react'
import { addFirewallRule, deleteFirewallRule, listFirewallRules } from './api.ts'
import type { FirewallRule } from './api.ts'

const pageSize = 15
type RuleValues = Omit<FirewallRule, 'ruleID'>

function AddFirewallRule({ onClose }: { onClose: () => void }) {
  const [form] = Form.useForm<RuleValues>()
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const mutation = useMutation({
    mutationFn: addFirewallRule,
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['firewall'] })
      message.success('添加成功')
      onClose()
    },
  })
  return <Modal destroyOnHidden open title="新增规则" okText="保存" confirmLoading={mutation.isPending} onCancel={onClose} onOk={() => form.validateFields().then(values => mutation.mutate({ ...values, rulePort: String(values.rulePort) }))}>
    <Form form={form} layout="vertical" initialValues={{ ruleProtocol: 'TCP', ruleAction: 'allow' }}>
      <Form.Item label="名称" name="ruleName" rules={[{ required: true, message: '请输入规则名称' }]}><Input autoFocus /></Form.Item>
      <Form.Item label="协议" name="ruleProtocol" rules={[{ required: true }]}><Radio.Group options={['TCP', 'UDP']} /></Form.Item>
      <Form.Item label="端口" name="rulePort" rules={[{ required: true, pattern: /^\d+$/, message: '端口必须为数字' }]}><Input inputMode="numeric" /></Form.Item>
      <Form.Item label="策略" name="ruleAction" rules={[{ required: true }]}><Radio.Group options={[{ label: '允许', value: 'allow' }, { label: '拒绝', value: 'deny' }]} /></Form.Item>
    </Form>
    {mutation.error && <Alert className="mt-4" type="error" message={mutation.error.message} />}
  </Modal>
}

export function FirewallPage() {
  const [input, setInput] = useState('')
  const [ruleName, setRuleName] = useState('')
  const [pageIndex, setPageIndex] = useState(1)
  const [adding, setAdding] = useState(false)
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const rulesQuery = useQuery({ queryKey: ['firewall', ruleName, pageIndex], queryFn: () => listFirewallRules(ruleName, pageIndex, pageSize) })
  const deleteMutation = useMutation({
    mutationFn: deleteFirewallRule,
    onSuccess: async () => { await queryClient.invalidateQueries({ queryKey: ['firewall'] }); message.success('删除成功') },
    onError: error => message.error(error.message),
  })
  const search = () => { setPageIndex(1); setRuleName(input) }
  return <Space orientation="vertical" size="large" className="w-full">
    <div className="flex items-center justify-between gap-4"><Typography.Title level={2} className="!mb-0">防火墙管理</Typography.Title><Button type="primary" onClick={() => setAdding(true)}>新增规则</Button></div>
    <Space.Compact className="max-w-md"><Input value={input} placeholder="规则名称" onChange={event => setInput(event.target.value)} onPressEnter={search} /><Button type="primary" onClick={search}>搜索</Button></Space.Compact>
    {rulesQuery.error ? <Alert type="error" message={rulesQuery.error.message} /> : <Table<FirewallRule>
      loading={rulesQuery.isLoading} dataSource={rulesQuery.data?.rows} rowKey="ruleID"
      pagination={{ current: pageIndex, pageSize, total: rulesQuery.data?.total, showSizeChanger: false, onChange: setPageIndex }}
      columns={[
        { title: '规则名称', dataIndex: 'ruleName' },
        { title: '协议', dataIndex: 'ruleProtocol', width: 100, align: 'center' },
        { title: '端口', dataIndex: 'rulePort', width: 100, align: 'center' },
        { title: '策略', dataIndex: 'ruleAction', width: 100, align: 'center', render: value => <Tag color={value === 'allow' ? 'success' : 'error'}>{value === 'allow' ? '允许' : '拒绝'}</Tag> },
        { title: '操作', width: 100, align: 'center', render: (_, rule) => <Popconfirm title="确认删除此规则？" okText="删除" cancelText="取消" onConfirm={() => deleteMutation.mutate(rule.ruleID)}><Button danger size="small" loading={deleteMutation.isPending && deleteMutation.variables === rule.ruleID}>删除</Button></Popconfirm> },
      ]}
    />}
    {adding && <AddFirewallRule onClose={() => setAdding(false)} />}
  </Space>
}
