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
import { PasswordModal } from '../shared/password-modal.tsx'
import { useToast } from '../shared/use-toast.ts'
import {
  addRedisKey,
  addRedisRow,
  changeRedisPassword,
  controlRedisService,
  deleteRedisKey,
  deleteRedisRow,
  flushRedisDb,
  getRedisCredentials,
  getRedisStatus,
  getRedisValue,
  installRedis,
  installRedisChroot,
  listRedisDbs,
  listRedisKeys,
  saveRedisConnection,
  updateRedisExpire,
  updateRedisRow,
  updateRedisString,
} from './api.ts'
import type { RedisInstallOptions, RedisKey, RedisRow, RedisStatus } from './api.ts'
import { RedisInstallModal } from './redis-install-modal.tsx'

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
      {status.installer === 'chroot' && (
        <div>
          <span className="text-secondary">系统服务：</span>
          {status.serviceActive ? <Badge bg="success">运行中</Badge> : <Badge bg="secondary">未运行</Badge>}
        </div>
      )}
      <div><span className="text-secondary">平台：</span>{status.target ?? status.platform ?? '-'}</div>
      {status.installPath && <div><span className="text-secondary">安装路径：</span>{status.installPath}</div>}
      {status.installer === 'chroot' && status.dataPath && (
        <div><span className="text-secondary">数据目录：</span>{status.dataPath}</div>
      )}
    </Stack>
  )
}

// Linux 走 chroot 发行包，安装耗时较长，用 SSE 推进度；Windows 仍是一次性 POST 的 zip 安装。
function InstallPanel({ status }: { status: RedisStatus }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [installOutput, setInstallOutput] = useState('')
  const [lastProgress, setLastProgress] = useState('')
  const [optionsOpen, setOptionsOpen] = useState(false)
  const chroot = status.installer === 'chroot'
  const buttonLabel = status.installed ? '重新安装 Redis' : '安装 Redis'

  const refreshStatus = async () => {
    await queryClient.invalidateQueries({ queryKey: ['redis-status'] })
    void queryClient.invalidateQueries({ queryKey: ['redis-dbs'] })
  }

  const chrootMutation = useMutation({
    mutationFn: (options: RedisInstallOptions) =>
      installRedisChroot(options, line => {
        setLastProgress(line)
        setInstallOutput(current => `${current}${line}\n`)
      }),
    onMutate: () => {
      setInstallOutput('')
      setLastProgress('')
    },
    onSuccess: async () => {
      await refreshStatus()
      toast.success('Redis 安装成功')
    },
    onError: (error: ApiError | Error) => {
      const output = (error as ApiError).data?.output
      setInstallOutput(typeof output === 'string' ? output : '')
      if (error.name === 'AbortError') {
        void refreshStatus()
        return
      }
      toast.error(error.message)
    },
  })

  const bundleMutation = useMutation({
    mutationFn: installRedis,
    onSuccess: async data => {
      setInstallOutput(data.output ?? '')
      await refreshStatus()
      toast.success('Redis 安装成功')
    },
    onError: (error: ApiError) => {
      setInstallOutput(typeof error.data?.output === 'string' ? error.data.output : '')
      toast.error(error.message)
    },
  })

  const pending = chrootMutation.isPending || bundleMutation.isPending

  return (
    <>
      <Button
        className="w-100"
        title={status.canInstall ? undefined : `当前系统（${status.target ?? status.platform}）不支持自动安装`}
        disabled={!status.canInstall || pending}
        onClick={() => setOptionsOpen(true)}
      >
        {pending ? (chroot ? '安装中，解包与启动约 1–3 分钟…' : '安装中...') : buttonLabel}
      </Button>
      {chroot ? (
        <RedisInstallModal
          show={optionsOpen}
          status={status}
          submitLabel={buttonLabel}
          onCancel={() => setOptionsOpen(false)}
          onSubmit={options => {
            setOptionsOpen(false)
            chrootMutation.mutate(options)
          }}
        />
      ) : (
        <InstallOptionsModal
          show={optionsOpen}
          title="安装 Redis"
          currentPath={status.installPath}
          defaultPath={status.defaultInstallPath}
          submitLabel="开始安装"
          requirePasswordWithUser
          passwordHint="将写入 redis.conf 的 requirepass；填写用户名时还会额外创建同密码的 ACL 用户。"
          showBindAddress
          bindAddress={status.bindAddress || '0.0.0.0'}
          bindAddressHint="默认监听所有网卡；如只需本机访问可填写 127.0.0.1，生产环境务必配合防火墙。"
          onCancel={() => setOptionsOpen(false)}
          onSubmit={options => {
            setOptionsOpen(false)
            bundleMutation.mutate(options)
          }}
        />
      )}
      {chrootMutation.isPending && lastProgress && (
        <p className="text-secondary text-center small mt-2 mb-0">{lastProgress}</p>
      )}
      {installOutput && (
        <div className="mt-3">
          <div className="text-secondary small">安装日志</div>
          <pre className="mt-2 overflow-auto rounded bg-light p-3 small" style={{ maxHeight: 240 }}>{installOutput}</pre>
        </div>
      )}
    </>
  )
}

function CredentialsModal({ status, onClose }: { status: RedisStatus; onClose: () => void }) {
  const credentialsQuery = useQuery({ queryKey: ['redis-credentials'], queryFn: getRedisCredentials })

  return (
    <Modal show centered onHide={onClose}>
      <Modal.Header closeButton>
        <Modal.Title as="h5">连接凭据</Modal.Title>
      </Modal.Header>
      <Modal.Body className="small">
        {credentialsQuery.isLoading ? (
          <CenteredSpin />
        ) : credentialsQuery.error ? (
          <Alert variant="danger" className="mb-0">{credentialsQuery.error.message}</Alert>
        ) : (
          <Stack gap={2}>
            <div><span className="text-secondary">地址：</span>{status.host}:{credentialsQuery.data?.port || status.port}</div>
            <div><span className="text-secondary">密码：</span><code className="text-break">{credentialsQuery.data?.password}</code></div>
            <div><span className="text-secondary">凭据文件：</span>{credentialsQuery.data?.credentialsPath}</div>
            <div className="text-secondary">
              使用 requirepass 认证，客户端无需填写用户名。
            </div>
            {credentialsQuery.data?.password && (
              <Button
                size="sm"
                variant="outline-secondary"
                className="align-self-start"
                onClick={() => void navigator.clipboard?.writeText(credentialsQuery.data.password)}
              >
                复制密码
              </Button>
            )}
          </Stack>
        )}
      </Modal.Body>
      <Modal.Footer>
        <Button variant="outline-secondary" onClick={onClose}>关闭</Button>
      </Modal.Footer>
    </Modal>
  )
}

// chroot 安装的实例由 systemd 管理，凭据与密码也归 JarMaster 维护，因此在键值管理之上
// 给出一行实例信息与操作入口。
function InstanceBar({ status }: { status: RedisStatus }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [credentialsOpen, setCredentialsOpen] = useState(false)
  const [passwordOpen, setPasswordOpen] = useState(false)
  const [installOpen, setInstallOpen] = useState(false)

  const refreshStatus = async () => {
    await queryClient.invalidateQueries({ queryKey: ['redis-status'] })
    void queryClient.invalidateQueries({ queryKey: ['redis-dbs'] })
  }

  const serviceMutation = useMutation({
    mutationFn: (action: 'start' | 'stop' | 'restart') => controlRedisService(action),
    onSuccess: async () => {
      await refreshStatus()
      toast.success('操作完成')
    },
    onError: error => toast.error(error.message),
  })

  const passwordMutation = useMutation({
    mutationFn: (password: string) => changeRedisPassword(password),
    onSuccess: async result => {
      await refreshStatus()
      void queryClient.invalidateQueries({ queryKey: ['redis-credentials'] })
      if (result?.warning) {
        toast.error(`密码已修改，但持久化失败：${result.warning}`)
      } else {
        toast.success('密码已修改')
      }
      setPasswordOpen(false)
    },
    onError: error => toast.error(error.message),
  })

  return (
    <div className="d-flex flex-wrap align-items-center justify-content-between gap-2 rounded border p-2 small">
      <div className="d-flex flex-wrap align-items-center gap-3">
        <span>
          <span className="text-secondary">服务 {status.serviceName}：</span>
          {status.serviceActive ? <Badge bg="success">运行中</Badge> : <Badge bg="secondary">未运行</Badge>}
        </span>
        <span className="text-secondary">{status.host}:{status.port}</span>
        {status.engineVersion && <span className="text-secondary">Redis {status.engineVersion}</span>}
        {status.bundleVersion && <span className="text-secondary">安装包 {status.bundleVersion}</span>}
      </div>
      <div className="d-flex flex-wrap gap-2">
        <Button size="sm" variant="outline-secondary" onClick={() => setCredentialsOpen(true)}>查看凭据</Button>
        <Button size="sm" variant="outline-primary" onClick={() => setPasswordOpen(true)}>修改密码</Button>
        <ConfirmButton
          title="确认重启 Redis 服务？期间连接会短暂中断。"
          onConfirm={() => serviceMutation.mutate('restart')}
        >
          <Button size="sm" variant="outline-primary" disabled={serviceMutation.isPending}>重启</Button>
        </ConfirmButton>
        <ConfirmButton
          title="确认停止 Redis 服务？依赖它的应用将无法访问。"
          onConfirm={() => serviceMutation.mutate('stop')}
        >
          <Button size="sm" variant="outline-danger" disabled={serviceMutation.isPending}>停止</Button>
        </ConfirmButton>
        <Button size="sm" variant="outline-secondary" onClick={() => setInstallOpen(current => !current)}>
          {installOpen ? '收起安装选项' : '重新安装'}
        </Button>
      </div>
      {installOpen && (
        <div className="w-100">
          <p className="text-secondary small mt-2 mb-2">
            重新安装会覆盖 chroot 运行环境并重新注册服务，数据目录中的数据会保留；也可以用它修改端口与绑定地址。
          </p>
          <InstallPanel status={status} />
        </div>
      )}
      {credentialsOpen && <CredentialsModal status={status} onClose={() => setCredentialsOpen(false)} />}
      <PasswordModal
        show={passwordOpen}
        title="修改 Redis 密码"
        hint="密码会同时更新到运行中的实例、redis.conf、凭据文件与 JarMaster 配置；使用旧密码的应用需要同步修改。"
        pending={passwordMutation.isPending}
        onClose={() => setPasswordOpen(false)}
        onSubmit={password => passwordMutation.mutate(password)}
      />
    </div>
  )
}

interface ConnectionValues {
  host: string
  port: number
  password: string
}

function RedisUnavailablePanel({ status }: { status: RedisStatus }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { register, handleSubmit, reset, formState: { errors } } = useForm<ConnectionValues>({
    defaultValues: { host: status.host || 'localhost', port: Number(status.port) || 6379, password: '' },
  })
  const reconnectMutation = useMutation({
    mutationFn: (values: ConnectionValues) =>
      saveRedisConnection({ host: values.host.trim(), port: String(values.port), password: values.password }),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['redis-status'] })
      queryClient.invalidateQueries({ queryKey: ['redis-dbs'] })
      toast.success('连接配置已保存，Redis 连接成功')
    },
    onError: error => toast.error(error.message),
  })
  const serviceMutation = useMutation({
    mutationFn: () => controlRedisService('start'),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['redis-status'] })
      queryClient.invalidateQueries({ queryKey: ['redis-dbs'] })
      toast.success('服务已启动')
    },
    onError: error => toast.error(error.message),
  })

  useEffect(() => {
    reset({ host: status.host || 'localhost', port: Number(status.port) || 6379, password: '' })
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
            <Form.Group className="mb-3">
              <Form.Label>访问密码</Form.Label>
              <Form.Control
                type="password"
                autoComplete="off"
                placeholder="留空表示沿用已保存的密码"
                {...register('password')}
              />
            </Form.Group>
            <Button type="submit" variant="primary" className="w-100" disabled={reconnectMutation.isPending}>
              {reconnectMutation.isPending ? '保存中...' : '保存并重连'}
            </Button>
          </Form>
          <div className="text-center text-secondary my-3"><span className="px-2 bg-white">或</span><hr className="mt-n3" /></div>
          {status.installer === 'chroot' && status.installed && !status.serviceActive && (
            <div className="mb-3">
              <p className="text-secondary text-center small">
                已安装 chroot-redis，但服务 {status.serviceName} 未运行
              </p>
              <Button
                variant="outline-success"
                className="w-100"
                disabled={serviceMutation.isPending}
                onClick={() => serviceMutation.mutate()}
              >
                {serviceMutation.isPending ? '启动中...' : '启动服务'}
              </Button>
            </div>
          )}
          <p className="text-secondary text-center small">
            {status.installed
              ? `本地已安装 Redis 组件（${status.target ?? status.platform}），可尝试重新安装并启动服务`
              : status.installer === 'chroot'
                ? `可尝试自动安装（离线 chroot 包，仅支持 linux-amd64，需 root）`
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
        {status.installer === 'chroot' && status.installed && <InstanceBar status={status} />}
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
