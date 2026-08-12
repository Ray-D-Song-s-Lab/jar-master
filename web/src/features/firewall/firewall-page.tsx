import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Badge, Button, Form, InputGroup, Modal, Stack } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { useState } from 'react'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { DataTable } from '../shared/data-table.tsx'
import { useToast } from '../shared/use-toast.ts'
import { addFirewallRule, deleteFirewallRule, listFirewallRules } from './api.ts'
import type { FirewallRule } from './api.ts'

const pageSize = 15
type RuleValues = Omit<FirewallRule, 'ruleID'>

function AddFirewallRule({ onClose }: { onClose: () => void }) {
  const queryClient = useQueryClient()
  const toast = useToast()
  const { register, handleSubmit, formState: { errors } } = useForm<RuleValues>({
    defaultValues: { ruleProtocol: 'TCP', ruleAction: 'allow' },
  })
  const mutation = useMutation({
    mutationFn: addFirewallRule,
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['firewall'] })
      toast.success('添加成功')
      onClose()
    },
  })

  return (
    <Modal show onHide={onClose}>
      <Modal.Header closeButton><Modal.Title>新增规则</Modal.Title></Modal.Header>
      <Form id="firewall-form" onSubmit={handleSubmit(values => mutation.mutate({ ...values, rulePort: String(values.rulePort) }))}>
        <Modal.Body>
          <Form.Group className="mb-3">
            <Form.Label>名称</Form.Label>
            <Form.Control autoFocus isInvalid={Boolean(errors.ruleName)} {...register('ruleName', { required: '请输入规则名称' })} />
            <Form.Control.Feedback type="invalid">{errors.ruleName?.message}</Form.Control.Feedback>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>协议</Form.Label>
            <div>
              {['TCP', 'UDP'].map(protocol => (
                <Form.Check inline key={protocol} type="radio" label={protocol} value={protocol} {...register('ruleProtocol', { required: true })} />
              ))}
            </div>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>端口</Form.Label>
            <Form.Control inputMode="numeric" isInvalid={Boolean(errors.rulePort)} {...register('rulePort', { required: '端口必须为数字', pattern: { value: /^\d+$/, message: '端口必须为数字' } })} />
            <Form.Control.Feedback type="invalid">{errors.rulePort?.message}</Form.Control.Feedback>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>策略</Form.Label>
            <div>
              <Form.Check inline type="radio" label="允许" value="allow" {...register('ruleAction', { required: true })} />
              <Form.Check inline type="radio" label="拒绝" value="deny" {...register('ruleAction', { required: true })} />
            </div>
          </Form.Group>
          {mutation.error && <Alert variant="danger">{mutation.error.message}</Alert>}
        </Modal.Body>
        <Modal.Footer>
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button type="submit" form="firewall-form" variant="primary" disabled={mutation.isPending}>保存</Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}

export function FirewallPage() {
  const [input, setInput] = useState('')
  const [ruleName, setRuleName] = useState('')
  const [pageIndex, setPageIndex] = useState(1)
  const [adding, setAdding] = useState(false)
  const queryClient = useQueryClient()
  const toast = useToast()
  const rulesQuery = useQuery({ queryKey: ['firewall', ruleName, pageIndex], queryFn: () => listFirewallRules(ruleName, pageIndex, pageSize) })
  const deleteMutation = useMutation({
    mutationFn: deleteFirewallRule,
    onSuccess: async () => { await queryClient.invalidateQueries({ queryKey: ['firewall'] }); toast.success('删除成功') },
    onError: error => toast.error(error.message),
  })
  const search = () => { setPageIndex(1); setRuleName(input) }

  return (
    <Stack gap={3} className="w-100">
      <InputGroup style={{ maxWidth: 480 }}>
        <Form.Control value={input} placeholder="规则名称" onChange={event => setInput(event.target.value)} onKeyDown={event => event.key === 'Enter' && search()} />
        <Button variant="primary" onClick={search}>搜索</Button>
      </InputGroup>
      <Button variant="primary" className="align-self-start" onClick={() => setAdding(true)}>新增规则</Button>
      {rulesQuery.error ? <Alert variant="danger">{rulesQuery.error.message}</Alert> : (
        <DataTable<FirewallRule>
          loading={rulesQuery.isLoading}
          dataSource={rulesQuery.data?.rows}
          rowKey="ruleID"
          pagination={{ current: pageIndex, pageSize, total: rulesQuery.data?.total ?? 0, onChange: setPageIndex }}
          columns={[
            { title: '规则名称', dataIndex: 'ruleName' },
            { title: '协议', dataIndex: 'ruleProtocol', width: 100, align: 'center' },
            { title: '端口', dataIndex: 'rulePort', width: 100, align: 'center' },
            {
              title: '策略',
              dataIndex: 'ruleAction',
              width: 100,
              align: 'center',
              render: value => <Badge bg={value === 'allow' ? 'success' : 'danger'}>{value === 'allow' ? '允许' : '拒绝'}</Badge>,
            },
            {
              title: '操作',
              width: 100,
              align: 'center',
              render: (_, rule) => (
                <ConfirmButton title="确认删除此规则？" okText="删除" onConfirm={() => deleteMutation.mutate(rule.ruleID)}>
                  <Button variant="danger" size="sm" disabled={deleteMutation.isPending && deleteMutation.variables === rule.ruleID}>删除</Button>
                </ConfirmButton>
              ),
            },
          ]}
        />
      )}
      {adding && <AddFirewallRule onClose={() => setAdding(false)} />}
    </Stack>
  )
}
