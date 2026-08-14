import { useEffect } from 'react'
import { Alert, Button, Form, Modal } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { validateInstallPath } from '../shared/install-path.ts'
import type { NginxInstallOptions, NginxStatus } from './api.ts'

function validatePort(value: string) {
  if (!value.trim()) return true
  const port = Number(value.trim())
  return (Number.isInteger(port) && port > 0 && port <= 65535) || '端口必须是 1-65535 之间的数字'
}

/**
 * 安装选项弹窗。chroot 发行包的四个持久化目录都在宿主机上、可以各自指定；
 * Windows 官方包的目录都在安装目录之下，所以只问安装目录与端口。
 */
export function NginxInstallModal({
  show,
  status,
  submitLabel,
  onCancel,
  onSubmit,
}: {
  show: boolean
  status: NginxStatus
  submitLabel: string
  onCancel: () => void
  onSubmit: (options: NginxInstallOptions) => void
}) {
  const chroot = status.installer === 'chroot'
  const blank: NginxInstallOptions = {
    installPath: status.installPath || '',
    confDir: status.confDir || '',
    certsDir: status.certsDir || '',
    wwwDir: status.wwwDir || '',
    logDir: status.logDir || '',
    port: status.port || status.defaultPort,
  }
  const { register, handleSubmit, reset, formState: { errors } } = useForm<NginxInstallOptions>({
    defaultValues: blank,
  })

  // 路径与端口可能在两次打开之间变化（例如刚改过安装目录）。
  useEffect(() => {
    if (show) reset(blank)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [show, status.installPath, status.confDir, status.certsDir, status.wwwDir, status.logDir, status.port])

  const close = () => {
    reset(blank)
    onCancel()
  }

  return (
    <Modal show={show} onHide={close} centered>
      <Form
        onSubmit={handleSubmit(values => {
          onSubmit({
            installPath: values.installPath.trim(),
            confDir: values.confDir.trim(),
            certsDir: values.certsDir.trim(),
            wwwDir: values.wwwDir.trim(),
            logDir: values.logDir.trim(),
            port: values.port.trim(),
          })
          reset(blank)
        })}
      >
        <Modal.Header closeButton>
          <Modal.Title as="h5">{submitLabel}</Modal.Title>
        </Modal.Header>
        <Modal.Body>
          <Form.Group className="mb-3">
            <Form.Label>安装路径</Form.Label>
            <Form.Control
              placeholder={status.defaultInstallPath}
              isInvalid={Boolean(errors.installPath)}
              {...register('installPath', { validate: value => validateInstallPath(value) })}
            />
            <Form.Control.Feedback type="invalid">{errors.installPath?.message}</Form.Control.Feedback>
            <Form.Text className="text-secondary">
              {chroot
                ? '存放 chroot 运行环境，约需 180 MB 空间。留空则使用默认位置。'
                : '解压 nginx 官方 Windows 包的位置，配置、站点与日志都在其中。'}
            </Form.Text>
          </Form.Group>
          {chroot && (
            <>
              <Form.Group className="mb-3">
                <Form.Label>配置目录</Form.Label>
                <Form.Control
                  placeholder={status.defaultConfDir}
                  isInvalid={Boolean(errors.confDir)}
                  {...register('confDir', { validate: value => validateInstallPath(value, '配置目录') })}
                />
                <Form.Control.Feedback type="invalid">{errors.confDir?.message}</Form.Control.Feedback>
                <Form.Text className="text-secondary">
                  站点配置 *.conf 的位置，重装时保留，挂载到容器内的 /etc/nginx/conf.d。
                </Form.Text>
              </Form.Group>
              <Form.Group className="mb-3">
                <Form.Label>证书目录</Form.Label>
                <Form.Control
                  placeholder={status.defaultCertsDir}
                  isInvalid={Boolean(errors.certsDir)}
                  {...register('certsDir', { validate: value => validateInstallPath(value, '证书目录') })}
                />
                <Form.Control.Feedback type="invalid">{errors.certsDir?.message}</Form.Control.Feedback>
                <Form.Text className="text-secondary">
                  挂载到容器内的 /etc/nginx/certs，配置里按该路径引用证书。
                </Form.Text>
              </Form.Group>
              <Form.Group className="mb-3">
                <Form.Label>站点目录</Form.Label>
                <Form.Control
                  placeholder={status.defaultWwwDir}
                  isInvalid={Boolean(errors.wwwDir)}
                  {...register('wwwDir', { validate: value => validateInstallPath(value, '站点目录') })}
                />
                <Form.Control.Feedback type="invalid">{errors.wwwDir?.message}</Form.Control.Feedback>
                <Form.Text className="text-secondary">
                  静态文件的位置，挂载到容器内的 /var/www/html，重装时保留。
                </Form.Text>
              </Form.Group>
              <Form.Group className="mb-3">
                <Form.Label>日志目录</Form.Label>
                <Form.Control
                  placeholder={status.defaultLogDir}
                  isInvalid={Boolean(errors.logDir)}
                  {...register('logDir', { validate: value => validateInstallPath(value, '日志目录') })}
                />
                <Form.Control.Feedback type="invalid">{errors.logDir?.message}</Form.Control.Feedback>
              </Form.Group>
            </>
          )}
          <Form.Group className="mb-3">
            <Form.Label>默认站点端口</Form.Label>
            <Form.Control
              placeholder={status.defaultPort}
              isInvalid={Boolean(errors.port)}
              {...register('port', { validate: validatePort })}
            />
            <Form.Control.Feedback type="invalid">{errors.port?.message}</Form.Control.Feedback>
            <Form.Text className="text-secondary">
              只用于首次生成的 default.conf，之后监听端口由配置文件里的 listen 决定。
            </Form.Text>
          </Form.Group>
          <Alert variant="warning" className="mb-0 small">
            {chroot
              ? '安装需要 root 权限，会注册并启动 systemd 服务 chroot-nginx。主配置 nginx.conf 由安装包管理，每次安装都会重写，自定义配置请写进配置目录。'
              : '安装会注册 Windows 服务 jarmaster-nginx。主配置 conf\\nginx.conf 每次安装都会重写，自定义配置请写进 conf\\conf.d。'}
            {' '}若端口已被占用，服务会在启动阶段失败。
          </Alert>
        </Modal.Body>
        <Modal.Footer>
          <Button variant="outline-secondary" onClick={close}>取消</Button>
          <Button type="submit" variant="primary">{submitLabel}</Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}
