import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Alert, Button, Form, Stack } from 'react-bootstrap'
import { post } from '../../api/client.ts'
import { useToast } from '../shared/use-toast.ts'
import type { BackupTask } from './backup-task.ts'

export function BackupWorkerStatus({ engine, available, task }: { engine: string, available: boolean, task?: BackupTask }) {
  const [password, setPassword] = useState('')
  const client = useQueryClient()
  const toast = useToast()
  const recovery = useMutation({
    mutationFn: (action: 'retry' | 'acknowledge') => post(`api/${engine}/backup/recovery/${action}`, { taskID: task?.taskID, confirmPassword: password }),
    onSuccess: async () => {
      setPassword('')
      toast.success('恢复处理请求已接受')
      await client.invalidateQueries({ queryKey: [`${engine}-backup-status`] })
    },
    onError: error => toast.error(error.message),
  })
  return <>
    {!available && <Alert variant="warning">独立备份服务不可用，请检查 jarmaster-backup-{engine} 服务。已有任务状态将保留。</Alert>}
    {task && <Alert variant={task.status === 'recovery_required' ? 'danger' : 'info'}>
      <div>任务 {task.taskID} · {task.status} {task.message}</div>
      {task.error && <div>{task.error}</div>}
      {task.status === 'recovery_required' && <Stack gap={2}>
        <div>数据恢复已中断，请检查现场。重新恢复会再次写入数据目录；解除阻断仅确认现场已处理。</div>
        <Form.Control type="password" autoComplete="current-password" aria-label="管理员密码" placeholder="管理员密码" value={password} onChange={event => setPassword(event.target.value)} />
        <Stack direction="horizontal" gap={2}>
          <Button variant="danger" disabled={!available || !password || recovery.isPending} onClick={() => recovery.mutate('retry')}>重新执行恢复</Button>
          <Button variant="outline-danger" disabled={!available || !password || recovery.isPending} onClick={() => recovery.mutate('acknowledge')}>已检查现场，解除阻断</Button>
        </Stack>
      </Stack>}
    </Alert>}
  </>
}
