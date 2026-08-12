import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Button, Form, InputGroup, Modal, Stack } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { useEffect, useState } from 'react'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { DataTable } from '../shared/data-table.tsx'
import { useToast } from '../shared/use-toast.ts'
import { deleteProxy, listProxies, saveProxy } from './api.ts'
import type { ProxyRule } from './api.ts'

const pageSize = 15
type ProxyValues = Omit<ProxyRule, 'proxyID'>

function ProxyModal({ proxy, onClose }: { proxy: ProxyRule | null; onClose: () => void }) {
  const queryClient = useQueryClient()
  const toast = useToast()
  const { register, handleSubmit, reset, formState: { errors } } = useForm<ProxyValues>()
  const mutation = useMutation({
    mutationFn: (values: ProxyValues) => saveProxy({ ...values, proxyID: proxy?.proxyID ?? '' }),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['proxies'] })
      toast.success('保存成功')
      onClose()
    },
  })

  useEffect(() => {
    reset(proxy ?? { proxyName: '', proxyRoutePattern: '', proxyTargetUrl: '', proxyRemark: '' })
  }, [proxy, reset])

  return (
    <Modal show onHide={onClose}>
      <Modal.Header closeButton><Modal.Title>{proxy ? '修改代理' : '新增代理'}</Modal.Title></Modal.Header>
      <Form id="proxy-form" onSubmit={handleSubmit(values => mutation.mutate(values))}>
        <Modal.Body>
          <Form.Group className="mb-3">
            <Form.Label>代理名称</Form.Label>
            <Form.Control autoFocus isInvalid={Boolean(errors.proxyName)} {...register('proxyName', { required: '请输入代理名称' })} />
            <Form.Control.Feedback type="invalid">{errors.proxyName?.message}</Form.Control.Feedback>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>访问路由</Form.Label>
            <Form.Control placeholder="/api/*" isInvalid={Boolean(errors.proxyRoutePattern)} {...register('proxyRoutePattern', { required: '请输入访问路由' })} />
            <Form.Control.Feedback type="invalid">{errors.proxyRoutePattern?.message}</Form.Control.Feedback>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>代理路径</Form.Label>
            <Form.Control placeholder="https://example.com" isInvalid={Boolean(errors.proxyTargetUrl)} {...register('proxyTargetUrl', { required: '请输入有效的代理路径', pattern: { value: /^https?:\/\/.+/, message: '请输入有效的代理路径' } })} />
            <Form.Control.Feedback type="invalid">{errors.proxyTargetUrl?.message}</Form.Control.Feedback>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>备注</Form.Label>
            <Form.Control as="textarea" rows={3} {...register('proxyRemark')} />
          </Form.Group>
          {mutation.error && <Alert variant="danger">{mutation.error.message}</Alert>}
        </Modal.Body>
        <Modal.Footer>
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button type="submit" form="proxy-form" variant="primary" disabled={mutation.isPending}>保存</Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}

export function ProxyPage() {
  const toast = useToast()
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
      toast.success('删除成功')
    },
    onError: error => toast.error(error.message),
  })
  const search = () => { setPageIndex(1); setProxyName(input) }

  return (
    <Stack gap={3} className="w-100">
      <InputGroup style={{ maxWidth: 480 }}>
        <Form.Control value={input} placeholder="代理名称" onChange={event => setInput(event.target.value)} onKeyDown={event => event.key === 'Enter' && search()} />
        <Button variant="primary" onClick={search}>搜索</Button>
      </InputGroup>
      <Button variant="primary" className="align-self-start" onClick={() => setEditingProxy(null)}>新增代理</Button>
      {proxiesQuery.error ? <Alert variant="danger">{proxiesQuery.error.message}</Alert> : (
        <DataTable<ProxyRule>
          loading={proxiesQuery.isLoading}
          dataSource={proxiesQuery.data?.rows}
          rowKey="proxyID"
          pagination={{ current: pageIndex, pageSize, total: proxiesQuery.data?.total ?? 0, onChange: setPageIndex }}
          columns={[
            { title: '代理名称', dataIndex: 'proxyName' },
            { title: '访问路由', dataIndex: 'proxyRoutePattern' },
            { title: '代理路径', dataIndex: 'proxyTargetUrl' },
            { title: '备注', dataIndex: 'proxyRemark' },
            {
              title: '操作',
              width: 180,
              align: 'center',
              render: (_, proxy) => (
                <Stack direction="horizontal" gap={2} className="justify-content-center">
                  <Button size="sm" variant="outline-primary" onClick={() => setEditingProxy(proxy)}>编辑</Button>
                  <ConfirmButton title="确认删除此代理？" okText="删除" onConfirm={() => deleteMutation.mutate(proxy.proxyID)}>
                    <Button variant="danger" size="sm" disabled={deleteMutation.isPending && deleteMutation.variables === proxy.proxyID}>删除</Button>
                  </ConfirmButton>
                </Stack>
              ),
            },
          ]}
        />
      )}
      {editingProxy !== undefined && <ProxyModal proxy={editingProxy} onClose={() => setEditingProxy(undefined)} />}
    </Stack>
  )
}
