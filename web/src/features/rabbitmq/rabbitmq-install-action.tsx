import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Button } from 'react-bootstrap'
import { useState } from 'react'
import { ApiError } from '../../api/error.ts'
import { InstallOptionsModal } from '../shared/install-options-modal.tsx'
import { useToast } from '../shared/use-toast.ts'
import { installRabbitmq } from './api.ts'
import type { RabbitmqStatus } from './api.ts'
import { RabbitmqInstallModal } from './rabbitmq-install-modal.tsx'
import type { RabbitmqInstallOptions } from './rabbitmq-install-modal.tsx'

interface RabbitmqInstallActionProps {
  status: RabbitmqStatus
  buttonLabel: string
  submitLabel: string
  pendingLabel: string
  successMessage: string
  buttonVariant?: string
  buttonSize?: 'sm' | 'lg'
  buttonClassName?: string
  className?: string
}

export function RabbitmqInstallAction({
  status,
  buttonLabel,
  submitLabel,
  pendingLabel,
  successMessage,
  buttonVariant = 'outline-secondary',
  buttonSize,
  buttonClassName,
  className,
}: RabbitmqInstallActionProps) {
  const [installOutput, setInstallOutput] = useState('')
  const [lastProgress, setLastProgress] = useState('')
  const [optionsOpen, setOptionsOpen] = useState(false)
  const toast = useToast()
  const queryClient = useQueryClient()

  const installMutation = useMutation({
    mutationFn: (options: RabbitmqInstallOptions) =>
      installRabbitmq(options, line => {
        setLastProgress(line)
        setInstallOutput(current => `${current}${line}\n`)
      }),
    onMutate: () => {
      setInstallOutput('')
      setLastProgress('')
    },
    onSuccess: async () => {
      void queryClient.invalidateQueries({ queryKey: ['rabbitmq-status'] })
      toast.success(successMessage)
    },
    onError: (error: ApiError | Error) => {
      const output = (error as ApiError).data?.output
      setInstallOutput(typeof output === 'string' ? output : '')
      if (error.name === 'AbortError') {
        void queryClient.invalidateQueries({ queryKey: ['rabbitmq-status'] })
        return
      }
      toast.error(error.message)
    },
  })

  const pending = installMutation.isPending
  const submit = (options: RabbitmqInstallOptions) => {
    setOptionsOpen(false)
    installMutation.mutate(options)
  }

  return (
    <div className={className}>
      <Button
        size={buttonSize}
        variant={buttonVariant}
        className={buttonClassName}
        title={status.canInstall ? undefined : `当前系统（${status.target}）不支持自动安装`}
        disabled={!status.canInstall || pending}
        onClick={() => setOptionsOpen(true)}
      >
        {pending ? pendingLabel : buttonLabel}
      </Button>
      {pending && lastProgress && (
        <p className="text-secondary text-center small mt-2 mb-0">{lastProgress}</p>
      )}
      {installOutput && (
        <div className="mt-3">
          <div className="text-secondary small">安装日志</div>
          <pre className="mt-2 overflow-auto rounded bg-light p-3 small" style={{ maxHeight: 240 }}>{installOutput}</pre>
        </div>
      )}
      {status.target === 'linux-amd64' ? (
        <RabbitmqInstallModal
          show={optionsOpen}
          status={status}
          submitLabel={submitLabel}
          onCancel={() => setOptionsOpen(false)}
          onSubmit={submit}
        />
      ) : (
        <InstallOptionsModal
          show={optionsOpen}
          title={submitLabel}
          currentPath={status.installPath}
          defaultPath={status.defaultInstallPath}
          submitLabel={submitLabel}
          showUser={false}
          passwordLabel="admin 初始密码"
          passwordHint="将写入 rabbitmq.conf 的 default_user / default_pass；留空则使用当前发行包默认密码。"
          onCancel={() => setOptionsOpen(false)}
          onSubmit={options => submit({ installPath: options.installPath, password: options.password, bindAddress: options.listen })}
        />
      )}
    </div>
  )
}
