import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Form, Input, InputNumber, Menu, Modal, Popconfirm, Select, Space, Spin, Table, Tag, Typography, theme } from 'antd'
import type { MenuProps } from 'antd'
import { useEffect, useState } from 'react'
import {
  addRedisKey,
  addRedisRow,
  deleteRedisKey,
  deleteRedisRow,
  flushRedisDb,
  getRedisValue,
  listRedisDbs,
  listRedisKeys,
  updateRedisExpire,
  updateRedisRow,
  updateRedisString,
} from './api.ts'
import type { RedisKey, RedisRow } from './api.ts'

function AddKeyModal({ dbIndex, onClose }: { dbIndex: number; onClose: () => void }) {
  const [form] = Form.useForm<{ key: string; keyType: string; keyExpire: number; value: string; hashKey?: string; score?: number }>()
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const type = Form.useWatch('keyType', form)
  const mutation = useMutation({
    mutationFn: (values: { key: string; keyType: string; keyExpire: number; value: string; hashKey?: string; score?: number }) => addRedisKey(dbIndex, values),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['redis-keys'] })
      queryClient.invalidateQueries({ queryKey: ['redis-dbs'] })
      message.success('添加成功')
      onClose()
    },
    onError: error => message.error(error.message),
  })
  return (
    <Modal destroyOnHidden open title="添加 Key" okText="保存" confirmLoading={mutation.isPending} onCancel={onClose} onOk={() => form.validateFields().then(values => mutation.mutate(values))}>
      <Form form={form} layout="vertical" initialValues={{ keyType: 'string', keyExpire: -1, value: '' }}>
        <Form.Item label="Key" name="key" rules={[{ required: true }]}><Input autoFocus /></Form.Item>
        <Form.Item label="类型" name="keyType"><Select options={['string', 'list', 'set', 'zset', 'hash'].map(value => ({ value }))} /></Form.Item>
        <Form.Item label="过期时间（秒，-1 为永久）" name="keyExpire"><InputNumber className="w-full" /></Form.Item>
        {type === 'hash' && <Form.Item label="Hash Key" name="hashKey" rules={[{ required: true }]}><Input /></Form.Item>}
        {type === 'zset' && <Form.Item label="Score" name="score" rules={[{ required: true }]}><InputNumber className="w-full" /></Form.Item>}
        <Form.Item label="值" name="value" rules={[{ required: true }]}><Input.TextArea rows={5} /></Form.Item>
      </Form>
    </Modal>
  )
}

function RowEditor({ dbIndex, redisKey, keyType, row, onClose }: { dbIndex: number; redisKey: string; keyType: string; row?: RedisRow; onClose: () => void }) {
  const [form] = Form.useForm<{ hashKey?: string; newHashKey?: string; value?: string; newValue?: string; score?: number; newScore?: number; index?: number }>()
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const isAdd = !row
  const mutation = useMutation({
    mutationFn: (values: { hashKey?: string; newHashKey?: string; value?: string; newValue?: string; score?: number; newScore?: number; index?: number }) => {
      if (isAdd) return addRedisRow(dbIndex, redisKey, { hashKey: values.hashKey, value: values.newValue ?? values.value ?? '', score: values.newScore ?? values.score })
      if (keyType === 'hash') return updateRedisRow(dbIndex, redisKey, keyType, { hashKey: row?.key, newHashKey: values.newHashKey, newValue: values.newValue })
      if (keyType === 'zset') return updateRedisRow(dbIndex, redisKey, keyType, { value: row?.value, newValue: values.newValue, newScore: values.newScore })
      if (keyType === 'list') return updateRedisRow(dbIndex, redisKey, keyType, { index: row?.index, value: values.newValue })
      return updateRedisRow(dbIndex, redisKey, keyType, { value: row?.value, newValue: values.newValue })
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['redis-value', dbIndex, redisKey] })
      queryClient.invalidateQueries({ queryKey: ['redis-keys'] })
      message.success(isAdd ? '添加成功' : '保存成功')
      onClose()
    },
    onError: error => message.error(error.message),
  })

  return (
    <Modal destroyOnHidden open title={isAdd ? '添加行' : '编辑行'} okText="保存" confirmLoading={mutation.isPending} onCancel={onClose} onOk={() => form.validateFields().then(values => mutation.mutate(values))}>
      <Form form={form} layout="vertical" initialValues={isAdd ? {} : { newHashKey: row?.key, newValue: row?.value, newScore: row?.score, index: row?.index }}>
        {keyType === 'hash' && <Form.Item label={isAdd ? 'Hash Key' : '新 Hash Key'} name={isAdd ? 'hashKey' : 'newHashKey'} rules={[{ required: true }]}><Input autoFocus /></Form.Item>}
        {keyType === 'zset' && !isAdd && <Form.Item label="原 Score"><Input value={row?.score} disabled /></Form.Item>}
        {keyType === 'zset' && <Form.Item label={isAdd ? 'Score' : '新 Score'} name={isAdd ? 'score' : 'newScore'} rules={[{ required: true }]}><InputNumber className="w-full" /></Form.Item>}
        {keyType === 'list' && !isAdd && <Form.Item label="索引"><Input value={row?.index} disabled /></Form.Item>}
        <Form.Item label={isAdd ? '值' : '新值'} name={isAdd ? 'value' : 'newValue'} rules={[{ required: true }]}><Input.TextArea rows={4} autoFocus={keyType !== 'hash'} /></Form.Item>
      </Form>
    </Modal>
  )
}

function ValueModal({ dbIndex, redisKey, onClose }: { dbIndex: number; redisKey: RedisKey; onClose: () => void }) {
  const query = useQuery({ queryKey: ['redis-value', dbIndex, redisKey.key], queryFn: () => getRedisValue(dbIndex, redisKey.key) })
  const [form] = Form.useForm<{ keyExpire: number; value: string }>()
  const [rowEditor, setRowEditor] = useState<RedisRow | null | undefined>()
  const { message } = App.useApp()
  const keyType = query.data?.keyType ?? redisKey.keyType

  const saveString = useMutation({
    mutationFn: (values: { keyExpire: number; value: string }) => updateRedisString(dbIndex, redisKey.key, values.keyExpire, values.value),
    onSuccess: () => { message.success('保存成功'); onClose() },
    onError: error => message.error(error.message),
  })

  const updateExpire = useMutation({
    mutationFn: (keyExpire: number) => updateRedisExpire(dbIndex, redisKey.key, keyExpire),
    onSuccess: async () => { await query.refetch(); message.success('过期时间已更新') },
    onError: error => message.error(error.message),
  })

  const deleteRow = useMutation({
    mutationFn: (row: RedisRow) => {
      if (keyType === 'hash') return deleteRedisRow(dbIndex, redisKey.key, { hashKey: row.key })
      if (keyType === 'list') return deleteRedisRow(dbIndex, redisKey.key, { index: row.index })
      return deleteRedisRow(dbIndex, redisKey.key, { value: row.value })
    },
    onSuccess: async () => { await query.refetch(); message.success('删除成功') },
    onError: error => message.error(error.message),
  })

  useEffect(() => {
    if (!query.data || keyType !== 'string') return
    form.setFieldsValue({ keyExpire: query.data.keyExpire, value: String(query.data.value ?? '') })
  }, [form, keyType, query.data])

  const rows: RedisRow[] = Array.isArray(query.data?.value)
    ? query.data.value.map((row, index) => ({ ...row, index: row.index ?? index }))
    : []

  return (
    <>
      <Modal
        destroyOnHidden
        open
        width={900}
        title={`编辑 Key：${redisKey.key}`}
        footer={keyType === 'string'
          ? [<Button key="cancel" onClick={onClose}>关闭</Button>, <Button key="save" type="primary" loading={saveString.isPending} onClick={() => form.validateFields().then(values => saveString.mutate(values))}>保存</Button>]
          : [<Button key="close" onClick={onClose}>关闭</Button>]}
        onCancel={onClose}
      >
        {query.error ? <Alert type="error" message={query.error.message} /> : (
          <Space orientation="vertical" className="w-full" size="middle">
            <Space wrap>
              <Tag>{keyType}</Tag>
              <Form form={form} layout="inline" initialValues={{ keyExpire: query.data?.keyExpire ?? redisKey.keyExpire }}>
                <Form.Item label="过期时间（秒）" name="keyExpire"><InputNumber /></Form.Item>
                <Button loading={updateExpire.isPending} onClick={() => form.validateFields(['keyExpire']).then(values => updateExpire.mutate(values.keyExpire))}>更新过期时间</Button>
              </Form>
              {keyType !== 'string' && <Button type="primary" onClick={() => setRowEditor(null)}>添加行</Button>}
            </Space>
            {keyType === 'string' ? (
              <Form form={form} layout="vertical">
                <Form.Item label="值" name="value"><Input.TextArea rows={12} /></Form.Item>
              </Form>
            ) : (
              <Table<RedisRow>
                size="small"
                dataSource={rows}
                rowKey={(row, index) => `${row.key ?? row.value}-${index}`}
                pagination={false}
                columns={[
                  ...(keyType === 'hash' ? [{ title: 'Key', dataIndex: 'key' as const }] : []),
                  ...(keyType === 'zset' ? [{ title: 'Score', dataIndex: 'score' as const, width: 120 }] : []),
                  ...(keyType === 'list' ? [{ title: '索引', dataIndex: 'index' as const, width: 80 }] : []),
                  { title: '值', dataIndex: 'value' },
                  {
                    title: '操作',
                    width: 160,
                    render: (_, row) => (
                      <Space>
                        <Button size="small" onClick={() => setRowEditor(row)}>编辑</Button>
                        <Popconfirm title="确认删除此行？" okText="删除" cancelText="取消" onConfirm={() => deleteRow.mutate(row)}>
                          <Button danger size="small">删除</Button>
                        </Popconfirm>
                      </Space>
                    ),
                  },
                ]}
              />
            )}
          </Space>
        )}
      </Modal>
      {rowEditor !== undefined && <RowEditor dbIndex={dbIndex} redisKey={redisKey.key} keyType={keyType} row={rowEditor ?? undefined} onClose={() => setRowEditor(undefined)} />}
    </>
  )
}

export function RedisPage() {
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const { token: { colorBorderSecondary } } = theme.useToken()
  const [dbIndex, setDbIndex] = useState(0)
  const [pattern, setPattern] = useState('')
  const [search, setSearch] = useState('')
  const [pageIndex, setPageIndex] = useState(1)
  const [editing, setEditing] = useState<RedisKey>()
  const [adding, setAdding] = useState(false)
  const pageSize = 15
  const dbsQuery = useQuery({ queryKey: ['redis-dbs'], queryFn: listRedisDbs })
  const keysQuery = useQuery({ queryKey: ['redis-keys', dbIndex, search, pageIndex], queryFn: () => listRedisKeys(dbIndex, search, pageIndex, pageSize) })
  const deleteMutation = useMutation({
    mutationFn: (key: string) => deleteRedisKey(dbIndex, key),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['redis-keys'] })
      queryClient.invalidateQueries({ queryKey: ['redis-dbs'] })
      message.success('删除成功')
    },
    onError: error => message.error(error.message),
  })
  const flushMutation = useMutation({
    mutationFn: () => flushRedisDb(dbIndex),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['redis-keys'] })
      queryClient.invalidateQueries({ queryKey: ['redis-dbs'] })
      message.success('清库成功')
    },
    onError: error => message.error(error.message),
  })

  const dbMenuItems: MenuProps['items'] = dbsQuery.data?.map(db => ({
    key: String(db.dbIndex),
    label: `${db.dbName} [${db.keyCount}]`,
  }))

  const handleDbSelect: MenuProps['onClick'] = ({ key }) => {
    setDbIndex(Number(key))
    setPageIndex(1)
  }

  const handleSearch = () => {
    setSearch(pattern)
    setPageIndex(1)
  }

  return (
    <div
      className="flex h-full min-h-0"
      style={{ margin: '-12px -16px -16px', height: 'calc(100% + 28px)' }}
    >
      <aside
        className="flex w-44 shrink-0 flex-col"
        style={{ borderRight: `1px solid ${colorBorderSecondary}` }}
      >
        <div className="px-4 py-3">
          <Typography.Text type="secondary">数据库</Typography.Text>
        </div>
        {dbsQuery.isLoading ? (
          <div className="flex flex-1 items-center justify-center py-8">
            <Spin />
          </div>
        ) : dbsQuery.error ? (
          <div className="px-3">
            <Alert type="error" message={dbsQuery.error.message} />
          </div>
        ) : (
          <Menu
            mode="inline"
            selectedKeys={[String(dbIndex)]}
            items={dbMenuItems}
            style={{ flex: 1, borderInlineEnd: 0, overflow: 'auto' }}
            onClick={handleDbSelect}
          />
        )}
      </aside>
      <div className="flex min-w-0 flex-1 flex-col gap-3 p-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <Space.Compact>
            <Input
              className="w-80"
              value={pattern}
              placeholder="Key 模式，例如 user:*"
              onChange={event => setPattern(event.target.value)}
              onPressEnter={handleSearch}
            />
            <Button type="primary" onClick={handleSearch}>搜索</Button>
          </Space.Compact>
          <Space>
            <Button type="primary" onClick={() => setAdding(true)}>添加 Key</Button>
            <Popconfirm title="确认清空当前数据库？" okText="清空" cancelText="取消" onConfirm={() => flushMutation.mutate()}>
              <Button danger loading={flushMutation.isPending}>清除 DB</Button>
            </Popconfirm>
          </Space>
        </div>
        {keysQuery.error ? (
          <Alert type="error" message={keysQuery.error.message} />
        ) : (
          <Table<RedisKey>
            loading={keysQuery.isLoading}
            dataSource={keysQuery.data?.rows}
            rowKey="key"
            locale={{ emptyText: '暂无数据' }}
            pagination={{
              current: pageIndex,
              pageSize,
              total: keysQuery.data?.total ?? 0,
              showSizeChanger: false,
              onChange: setPageIndex,
            }}
            columns={[
              { title: 'Key', dataIndex: 'key', ellipsis: true },
              {
                title: '类型',
                dataIndex: 'keyType',
                width: 100,
                render: value => <Tag>{value}</Tag>,
              },
              {
                title: '过期时间',
                dataIndex: 'keyExpire',
                width: 120,
                render: value => value === -1 ? '永久' : value,
              },
              {
                title: '操作',
                width: 180,
                render: (_, key) => (
                  <Space>
                    <Button size="small" onClick={() => setEditing(key)}>查看/编辑</Button>
                    <Popconfirm title="确认删除此 Key？" okText="删除" cancelText="取消" onConfirm={() => deleteMutation.mutate(key.key)}>
                      <Button danger size="small">删除</Button>
                    </Popconfirm>
                  </Space>
                ),
              },
            ]}
          />
        )}
      </div>
      {editing && <ValueModal dbIndex={dbIndex} redisKey={editing} onClose={() => setEditing(undefined)} />}
      {adding && <AddKeyModal dbIndex={dbIndex} onClose={() => setAdding(false)} />}
    </div>
  )
}