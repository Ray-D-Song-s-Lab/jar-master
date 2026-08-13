import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Badge, Button, Card, Form, InputGroup, Modal, Nav, Spinner, Stack } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { useEffect, useState } from 'react'
import { ApiError } from '../../api/error.ts'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { DataTable } from '../shared/data-table.tsx'
import { InstallOptionsModal } from '../shared/install-options-modal.tsx'
import { SingleSelect } from '../shared/multi-select.tsx'
import { useToast } from '../shared/use-toast.ts'
import {
  addRedisKey,
  addRedisRow,
  deleteRedisKey,
  deleteRedisRow,
  flushRedisDb,
  getRedisStatus,
  getRedisValue,
  installRedis,
  listRedisDbs,
  listRedisKeys,
  saveRedisConnection,
  updateRedisExpire,
  updateRedisRow,
  updateRedisString,
} from './api.ts'
import type { RedisKey, RedisRow, RedisStatus } from './api.ts'

function WarningResult({ title, subTitle }: { title: string; subTitle?: string }) {
  return (
    <div className="d-flex flex-column align-items-center text-center px-0 pb-4">
      <div className="display-4 text-warning mb-3">!</div>
      <h5 className="mb-2">{title}</h5>
      {subTitle && <p className="text-secondary mb-0">{subTitle}</p>}
    </div>
  )
}

function StatusTags({ status }: { status: RedisStatus }) {
  return (
    <Stack gap={2} className="mt-3 small">
      <div><span className="text-secondary">连接状态：</span>{status.available ? <Badge bg="success">可用</Badge> : <Badge bg="warning">不可用</Badge>}</div>
      <div><span className="text-secondary">组件安装：</span>{status.installed ? <Badge bg="primary">已安装</Badge> : <Badge bg="secondary">未安装</Badge>}</div>
      <div><span className="text-secondary">平台：</span>{status.target ?? status.platform ?? '-'}</div>
      {status.installPath && <div><span className="text-secondary">安装路径：</span>{status.installPath}</div>}
    </Stack>
  )
}

function InstallPanel({ status }: { status: RedisStatus }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [installOutput, setInstallOutput] = useState('')
  const [optionsOpen, setOptionsOpen] = useState(false)
  const installMutation = useMutation({
    mutationFn: installRedis,
    onSuccess: async data => {
      setInstallOutput(data.output ?? '')
      await queryClient.invalidateQueries({ queryKey: ['redis-status'] })
      queryClient.invalidateQueries({ queryKey: ['redis-dbs'] })
      toast.success('Redis 安装成功')
    },
    onError: (error: ApiError) => {
      setInstallOutput(typeof error.data?.output === 'string' ? error.data.output : '')
      toast.error(error.message)
    },
  })

  return (
    <>
      <Button
        className="w-100"
        title={status.canInstall ? undefined : `当前系统（${status.target ?? status.platform}）不支持自动安装`}
        disabled={!status.canInstall || installMutation.isPending}
        onClick={() => setOptionsOpen(true)}
      >
        {installMutation.isPending ? '安装中...' : '安装 Redis'}
      </Button>
      <InstallOptionsModal
        show={optionsOpen}
        title="安装 Redis"
        currentPath={status.installPath}
        defaultPath={status.defaultInstallPath}
        submitLabel="开始安装"
        requirePasswordWithUser
        passwordHint="将写入 redis.conf 的 requirepass；填写用户名时还会额外创建同密码的 ACL 用户。"
        onCancel={() => setOptionsOpen(false)}
        onSubmit={options => {
          setOptionsOpen(false)
          installMutation.mutate(options)
        }}
      />
      {installOutput && (
        <div className="mt-3">
          <div className="text-secondary small">安装日志</div>
          <pre className="mt-2 overflow-auto rounded bg-light p-3 small" style={{ maxHeight: 240 }}>{installOutput}</pre>
        </div>
      )}
    </>
  )
}

function RedisUnavailablePanel({ status }: { status: RedisStatus }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { register, handleSubmit, reset, formState: { errors } } = useForm<{ host: string; port: number }>({
    defaultValues: { host: status.host || 'localhost', port: Number(status.port) || 6379 },
  })
  const reconnectMutation = useMutation({
    mutationFn: (values: { host: string; port: number }) => saveRedisConnection(values.host.trim(), String(values.port)),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['redis-status'] })
      queryClient.invalidateQueries({ queryKey: ['redis-dbs'] })
      toast.success('连接配置已保存，Redis 连接成功')
    },
    onError: error => toast.error(error.message),
  })

  useEffect(() => {
    reset({ host: status.host || 'localhost', port: Number(status.port) || 6379 })
  }, [status.host, status.port, reset])

  return (
    <div className="d-flex h-100 align-items-center justify-content-center p-4">
      <Card className="w-100" style={{ maxWidth: 520 }}>
        <Card.Header>Redis 状态</Card.Header>
        <Card.Body>
          <div className="text-center mb-4">
            <h5 className="text-warning">未侦测到可用 Redis 服务</h5>
            <p className="text-secondary mb-0">当前侦测地址：{status.host}:{status.port}</p>
          </div>
          <StatusTags status={status} />
          <Form className="mt-4" onSubmit={handleSubmit(values => reconnectMutation.mutate(values))}>
            <Form.Group className="mb-3">
              <Form.Label>Redis 地址</Form.Label>
              <Form.Control
                autoFocus
                placeholder="例如 localhost"
                isInvalid={Boolean(errors.host)}
                {...register('host', { required: '请输入地址' })}
              />
              <Form.Control.Feedback type="invalid">{errors.host?.message}</Form.Control.Feedback>
            </Form.Group>
            <Form.Group className="mb-3">
              <Form.Label>Redis 端口</Form.Label>
              <Form.Control
                type="number"
                min={1}
                max={65535}
                isInvalid={Boolean(errors.port)}
                {...register('port', {
                  required: '请输入端口',
                  valueAsNumber: true,
                  min: { value: 1, message: '端口必须为 1-65535 之间的数字' },
                  max: { value: 65535, message: '端口必须为 1-65535 之间的数字' },
                })}
              />
              <Form.Control.Feedback type="invalid">{errors.port?.message}</Form.Control.Feedback>
            </Form.Group>
            <Button type="submit" variant="primary" className="w-100" disabled={reconnectMutation.isPending}>
              {reconnectMutation.isPending ? '保存中...' : '保存并重连'}
            </Button>
          </Form>
          <div className="text-center text-secondary my-3"><span className="px-2 bg-white">或</span><hr className="mt-n3" /></div>
          <p className="text-secondary text-center small">
            {status.installed
              ? `本地已安装 Redis 组件（${status.target ?? status.platform}），可尝试重新安装并启动服务`
              : `未检测到 Redis 服务，可尝试自动安装（${status.target ?? status.platform}）`}
          </p>
          <InstallPanel status={status} />
        </Card.Body>
      </Card>
    </div>
  )
}

function AddKeyModal({ dbIndex, onClose }: { dbIndex: number; onClose: () => void }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { register, handleSubmit, watch, setValue, formState: { errors } } = useForm<{
    key: string
    keyType: string
    keyExpire: number
    value: string
    hashKey?: string
    score?: number
  }>({
    defaultValues: { keyType: 'string', keyExpire: -1, value: '' },
  })
  const type = watch('keyType')
  const mutation = useMutation({
    mutationFn: (values: { key: string; keyType: string; keyExpire: number; value: string; hashKey?: string; score?: number }) => addRedisKey(dbIndex, values),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['redis-keys'] })
      queryClient.invalidateQueries({ queryKey: ['redis-dbs'] })
      toast.success('添加成功')
      onClose()
    },
    onError: error => toast.error(error.message),
  })

  return (
    <Modal show onHide={onClose}>
      <Modal.Header closeButton>
        <Modal.Title>添加 Key</Modal.Title>
      </Modal.Header>
      <Form id="add-key-form" onSubmit={handleSubmit(values => mutation.mutate(values))}>
        <Modal.Body>
          <Form.Group className="mb-3">
            <Form.Label>Key</Form.Label>
            <Form.Control autoFocus isInvalid={Boolean(errors.key)} {...register('key', { required: true })} />
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>类型</Form.Label>
            <SingleSelect
              value={type}
              options={['string', 'list', 'set', 'zset', 'hash'].map(value => ({ value, label: value }))}
              onChange={value => setValue('keyType', value)}
            />
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>过期时间（秒，-1 为永久）</Form.Label>
            <Form.Control type="number" {...register('keyExpire', { valueAsNumber: true })} />
          </Form.Group>
          {type === 'hash' && (
            <Form.Group className="mb-3">
              <Form.Label>Hash Key</Form.Label>
              <Form.Control isInvalid={Boolean(errors.hashKey)} {...register('hashKey', { required: true })} />
            </Form.Group>
          )}
          {type === 'zset' && (
            <Form.Group className="mb-3">
              <Form.Label>Score</Form.Label>
              <Form.Control type="number" isInvalid={Boolean(errors.score)} {...register('score', { required: true, valueAsNumber: true })} />
            </Form.Group>
          )}
          <Form.Group className="mb-3">
            <Form.Label>值</Form.Label>
            <Form.Control as="textarea" rows={5} isInvalid={Boolean(errors.value)} {...register('value', { required: true })} />
          </Form.Group>
        </Modal.Body>
        <Modal.Footer>
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button type="submit" form="add-key-form" variant="primary" disabled={mutation.isPending}>保存</Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}

function RowEditor({ dbIndex, redisKey, keyType, row, onClose }: { dbIndex: number; redisKey: string; keyType: string; row?: RedisRow; onClose: () => void }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const isAdd = !row
  const { register, handleSubmit, formState: { errors } } = useForm<{
    hashKey?: string
    newHashKey?: string
    value?: string
    newValue?: string
    score?: number
    newScore?: number
    index?: number
  }>({
    defaultValues: isAdd ? {} : { newHashKey: row?.key, newValue: row?.value, newScore: row?.score, index: row?.index },
  })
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
      toast.success(isAdd ? '添加成功' : '保存成功')
      onClose()
    },
    onError: error => toast.error(error.message),
  })

  return (
    <Modal show onHide={onClose}>
      <Modal.Header closeButton>
        <Modal.Title>{isAdd ? '添加行' : '编辑行'}</Modal.Title>
      </Modal.Header>
      <Form id="row-editor-form" onSubmit={handleSubmit(values => mutation.mutate(values))}>
        <Modal.Body>
          {keyType === 'hash' && (
            <Form.Group className="mb-3">
              <Form.Label>{isAdd ? 'Hash Key' : '新 Hash Key'}</Form.Label>
              <Form.Control autoFocus isInvalid={Boolean(errors[isAdd ? 'hashKey' : 'newHashKey'])} {...register(isAdd ? 'hashKey' : 'newHashKey', { required: true })} />
            </Form.Group>
          )}
          {keyType === 'zset' && !isAdd && (
            <Form.Group className="mb-3">
              <Form.Label>原 Score</Form.Label>
              <Form.Control value={row?.score} disabled readOnly />
            </Form.Group>
          )}
          {keyType === 'zset' && (
            <Form.Group className="mb-3">
              <Form.Label>{isAdd ? 'Score' : '新 Score'}</Form.Label>
              <Form.Control type="number" isInvalid={Boolean(errors[isAdd ? 'score' : 'newScore'])} {...register(isAdd ? 'score' : 'newScore', { required: true, valueAsNumber: true })} />
            </Form.Group>
          )}
          {keyType === 'list' && !isAdd && (
            <Form.Group className="mb-3">
              <Form.Label>索引</Form.Label>
              <Form.Control value={row?.index} disabled readOnly />
            </Form.Group>
          )}
          <Form.Group className="mb-3">
            <Form.Label>{isAdd ? '值' : '新值'}</Form.Label>
            <Form.Control as="textarea" rows={4} autoFocus={keyType !== 'hash'} isInvalid={Boolean(errors[isAdd ? 'value' : 'newValue'])} {...register(isAdd ? 'value' : 'newValue', { required: true })} />
          </Form.Group>
        </Modal.Body>
        <Modal.Footer>
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button type="submit" form="row-editor-form" variant="primary" disabled={mutation.isPending}>保存</Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}

function ValueModal({ dbIndex, redisKey, onClose }: { dbIndex: number; redisKey: RedisKey; onClose: () => void }) {
  const query = useQuery({ queryKey: ['redis-value', dbIndex, redisKey.key], queryFn: () => getRedisValue(dbIndex, redisKey.key) })
  const { register, handleSubmit, reset, getValues, trigger, formState: { errors } } = useForm<{ keyExpire: number; value: string }>()
  const [rowEditor, setRowEditor] = useState<RedisRow | null | undefined>()
  const toast = useToast()
  const keyType = query.data?.keyType ?? redisKey.keyType

  const saveString = useMutation({
    mutationFn: (values: { keyExpire: number; value: string }) => updateRedisString(dbIndex, redisKey.key, values.keyExpire, values.value),
    onSuccess: () => { toast.success('保存成功'); onClose() },
    onError: error => toast.error(error.message),
  })

  const updateExpire = useMutation({
    mutationFn: (keyExpire: number) => updateRedisExpire(dbIndex, redisKey.key, keyExpire),
    onSuccess: async () => { await query.refetch(); toast.success('过期时间已更新') },
    onError: error => toast.error(error.message),
  })

  const deleteRow = useMutation({
    mutationFn: (row: RedisRow) => {
      if (keyType === 'hash') return deleteRedisRow(dbIndex, redisKey.key, { hashKey: row.key })
      if (keyType === 'list') return deleteRedisRow(dbIndex, redisKey.key, { index: row.index })
      return deleteRedisRow(dbIndex, redisKey.key, { value: row.value })
    },
    onSuccess: async () => { await query.refetch(); toast.success('删除成功') },
    onError: error => toast.error(error.message),
  })

  useEffect(() => {
    if (!query.data || keyType !== 'string') return
    reset({ keyExpire: query.data.keyExpire, value: String(query.data.value ?? '') })
  }, [keyType, query.data, reset])

  useEffect(() => {
    if (query.data && keyType !== 'string') {
      reset({ keyExpire: query.data.keyExpire ?? redisKey.keyExpire })
    }
  }, [keyType, query.data, redisKey.keyExpire, reset])

  const rows: RedisRow[] = Array.isArray(query.data?.value)
    ? query.data.value.map((row, index) => ({ ...row, index: row.index ?? index }))
    : []

  return (
    <>
      <Modal show onHide={onClose} size="xl">
        <Modal.Header closeButton>
          <Modal.Title>{`编辑 Key：${redisKey.key}`}</Modal.Title>
        </Modal.Header>
        <Modal.Body>
          {query.error ? (
            <Alert variant="danger">{query.error.message}</Alert>
          ) : query.isLoading ? (
            <CenteredSpin variant="modal" />
          ) : (
            <Stack gap={3}>
              <Stack direction="horizontal" gap={2} className="flex-wrap">
                <Badge bg="secondary">{keyType}</Badge>
                <Form.Group className="d-flex align-items-center gap-2 mb-0">
                  <Form.Label className="mb-0">过期时间（秒）</Form.Label>
                  <Form.Control
                    type="number"
                    style={{ width: 120 }}
                    isInvalid={Boolean(errors.keyExpire)}
                    {...register('keyExpire', { valueAsNumber: true })}
                  />
                </Form.Group>
                <Button
                  disabled={updateExpire.isPending}
                  onClick={async () => {
                    const valid = await trigger('keyExpire')
                    if (valid) updateExpire.mutate(getValues('keyExpire'))
                  }}
                >
                  {updateExpire.isPending ? '更新中...' : '更新过期时间'}
                </Button>
                {keyType !== 'string' && (
                  <Button variant="primary" onClick={() => setRowEditor(null)}>添加行</Button>
                )}
              </Stack>
              {keyType === 'string' ? (
                <Form.Group>
                  <Form.Label>值</Form.Label>
                  <Form.Control as="textarea" rows={12} {...register('value')} />
                </Form.Group>
              ) : (
                <DataTable<RedisRow>
                  size="sm"
                  dataSource={rows}
                  rowKey={row => `${row.key ?? row.value}-${row.index ?? ''}`}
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
                        <Stack direction="horizontal" gap={2}>
                          <Button size="sm" variant="outline-primary" onClick={() => setRowEditor(row)}>编辑</Button>
                          <ConfirmButton title="确认删除此行？" okText="删除" onConfirm={() => deleteRow.mutate(row)}>
                            <Button variant="danger" size="sm" disabled={deleteRow.isPending}>删除</Button>
                          </ConfirmButton>
                        </Stack>
                      ),
                    },
                  ]}
                />
              )}
            </Stack>
          )}
        </Modal.Body>
        <Modal.Footer>
          {keyType === 'string' ? (
            <>
              <Button variant="secondary" onClick={onClose}>关闭</Button>
              <Button
                variant="primary"
                disabled={saveString.isPending}
                onClick={handleSubmit(values => saveString.mutate(values))}
              >
                {saveString.isPending ? '保存中...' : '保存'}
              </Button>
            </>
          ) : (
            <Button variant="secondary" onClick={onClose}>关闭</Button>
          )}
        </Modal.Footer>
      </Modal>
      {rowEditor !== undefined && <RowEditor dbIndex={dbIndex} redisKey={redisKey.key} keyType={keyType} row={rowEditor ?? undefined} onClose={() => setRowEditor(undefined)} />}
    </>
  )
}

export function RedisPage() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [dbIndex, setDbIndex] = useState(0)
  const [pattern, setPattern] = useState('')
  const [search, setSearch] = useState('')
  const [pageIndex, setPageIndex] = useState(1)
  const [editing, setEditing] = useState<RedisKey>()
  const [adding, setAdding] = useState(false)
  const pageSize = 15
  const statusQuery = useQuery({ queryKey: ['redis-status'], queryFn: getRedisStatus })
  const redisAvailable = statusQuery.data?.available === true
  const dbsQuery = useQuery({ queryKey: ['redis-dbs'], queryFn: listRedisDbs, enabled: redisAvailable })
  const keysQuery = useQuery({
    queryKey: ['redis-keys', dbIndex, search, pageIndex],
    queryFn: () => listRedisKeys(dbIndex, search, pageIndex, pageSize),
    enabled: redisAvailable,
  })
  const deleteMutation = useMutation({
    mutationFn: (key: string) => deleteRedisKey(dbIndex, key),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['redis-keys'] })
      queryClient.invalidateQueries({ queryKey: ['redis-dbs'] })
      toast.success('删除成功')
    },
    onError: error => toast.error(error.message),
  })
  const flushMutation = useMutation({
    mutationFn: () => flushRedisDb(dbIndex),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['redis-keys'] })
      queryClient.invalidateQueries({ queryKey: ['redis-dbs'] })
      toast.success('清库成功')
    },
    onError: error => toast.error(error.message),
  })

  const handleDbSelect = (index: number) => {
    setDbIndex(index)
    setPageIndex(1)
  }

  const handleSearch = () => {
    setSearch(pattern)
    setPageIndex(1)
  }

  if (statusQuery.isLoading) {
    return <CenteredSpin variant="page" />
  }

  if (statusQuery.error) {
    return <Alert variant="danger">{statusQuery.error.message}</Alert>
  }

  const status = statusQuery.data
  if (!status) {
    return <Alert variant="danger">无法获取 Redis 状态</Alert>
  }

  if (!status.open) {
    return (
      <div className="d-flex h-100 align-items-center justify-content-center">
        <WarningResult title="redis管理未开启" />
      </div>
    )
  }

  if (!status.available) {
    return <RedisUnavailablePanel status={status} />
  }

  return (
    <div
      className="d-flex h-100 min-h-0"
      style={{ margin: '-12px -16px -16px', height: 'calc(100% + 28px)' }}
    >
      <aside className="d-flex flex-shrink-0 flex-column border-end border-secondary" style={{ width: 176 }}>
        <div className="px-4 py-3">
          <span className="text-secondary">数据库</span>
        </div>
        {dbsQuery.isLoading ? (
          <div className="d-flex flex-fill align-items-center justify-content-center py-4">
            <Spinner animation="border" size="sm" />
          </div>
        ) : dbsQuery.error ? (
          <div className="px-3">
            <Alert variant="danger">{dbsQuery.error.message}</Alert>
          </div>
        ) : (
          <Nav variant="pills" className="flex-column flex-fill overflow-auto px-2 pb-2">
            {dbsQuery.data?.map(db => (
              <Nav.Link
                key={db.dbIndex}
                active={db.dbIndex === dbIndex}
                onClick={() => handleDbSelect(db.dbIndex)}
              >
                {`${db.dbName} [${db.keyCount}]`}
              </Nav.Link>
            ))}
          </Nav>
        )}
      </aside>
      <div className="d-flex flex-column flex-fill min-w-0 gap-3 p-4">
        <div className="d-flex flex-wrap align-items-center justify-content-between gap-3">
          <InputGroup style={{ maxWidth: 480 }}>
            <Form.Control
              value={pattern}
              placeholder="Key 模式，例如 user:*"
              onChange={event => setPattern(event.target.value)}
              onKeyDown={event => event.key === 'Enter' && handleSearch()}
            />
            <Button variant="primary" onClick={handleSearch}>搜索</Button>
          </InputGroup>
          <ConfirmButton title="确认清空当前数据库？" okText="清空" onConfirm={() => flushMutation.mutate()}>
            <Button variant="danger" disabled={flushMutation.isPending}>
              {flushMutation.isPending ? '清空中...' : '清除 DB'}
            </Button>
          </ConfirmButton>
        </div>
        <Button variant="primary" className="align-self-start" onClick={() => setAdding(true)}>添加 Key</Button>
        {keysQuery.error ? (
          <Alert variant="danger">{keysQuery.error.message}</Alert>
        ) : (
          <DataTable<RedisKey>
            loading={keysQuery.isLoading}
            dataSource={keysQuery.data?.rows}
            rowKey="key"
            locale={{ emptyText: '暂无数据' }}
            pagination={{
              current: pageIndex,
              pageSize,
              total: keysQuery.data?.total ?? 0,
              onChange: setPageIndex,
            }}
            columns={[
              {
                title: 'Key',
                dataIndex: 'key',
                render: value => <span className="text-truncate d-inline-block" style={{ maxWidth: 400 }}>{String(value ?? '')}</span>,
              },
              {
                title: '类型',
                dataIndex: 'keyType',
                width: 100,
                render: value => <Badge bg="secondary">{String(value ?? '')}</Badge>,
              },
              {
                title: '过期时间',
                dataIndex: 'keyExpire',
                width: 120,
                render: value => (value === -1 ? '永久' : String(value ?? '')),
              },
              {
                title: '操作',
                width: 180,
                render: (_, key) => (
                  <Stack direction="horizontal" gap={2}>
                    <Button size="sm" variant="outline-primary" onClick={() => setEditing(key)}>查看/编辑</Button>
                    <ConfirmButton title="确认删除此 Key？" okText="删除" onConfirm={() => deleteMutation.mutate(key.key)}>
                      <Button variant="danger" size="sm" disabled={deleteMutation.isPending}>删除</Button>
                    </ConfirmButton>
                  </Stack>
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
