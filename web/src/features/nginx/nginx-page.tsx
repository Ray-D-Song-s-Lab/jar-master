import Editor from '@monaco-editor/react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Button, Form, Modal, Spinner, Stack } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { useEffect, useState } from 'react'
import { post } from '../../api/client.ts'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { useToast } from '../shared/use-toast.ts'
import { NginxFiles } from './nginx-files.tsx'

const getHome = () => post<{ nginxHome: string; check: boolean }>('api/nginx/home/detail')
const saveHome = (nginxHome: string) => post<void>('api/nginx/home/save', { nginxHome })
const getConfig = () => post<{ obj: string }>('api/nginx/config/detail').then(data => data.obj)
const saveConfig = (fileContent: string, reloadService: boolean) => post<void>('api/nginx/config/update', { fileContent, reloadService: reloadService ? '1' : '' })

function ConfigModal({ onClose }: { onClose: () => void }) {
  const query = useQuery({ queryKey: ['nginx-config'], queryFn: getConfig })
  const [content, setContent] = useState<string>()
  const [reload, setReload] = useState(false)
  const toast = useToast()
  const mutation = useMutation({
    mutationFn: () => saveConfig(content ?? query.data ?? '', reload),
    onSuccess: () => {
      toast.success(reload ? '保存并重载成功' : '保存成功')
      onClose()
    },
    onError: error => toast.error(error.message),
  })

  return (
    <Modal show onHide={onClose} size="xl">
      <Modal.Header closeButton>
        <Modal.Title>编辑 nginx.conf</Modal.Title>
      </Modal.Header>
      <Modal.Body>
        {query.isLoading ? <CenteredSpin variant="modal" /> : query.error ? (
          <Alert variant="danger">{query.error.message}</Alert>
        ) : (
          <>
            <Form.Check
              type="switch"
              className="mb-3"
              label="保存后重载服务"
              checked={reload}
              onChange={event => setReload(event.target.checked)}
            />
            <Editor
              height="65vh"
              language="nginx"
              theme="vs-dark"
              value={content ?? query.data}
              onChange={value => setContent(value ?? '')}
              options={{ minimap: { enabled: false }, wordWrap: 'on' }}
            />
          </>
        )}
      </Modal.Body>
      <Modal.Footer>
        <Button variant="secondary" onClick={onClose}>取消</Button>
        <Button variant="primary" disabled={mutation.isPending || query.isLoading || Boolean(query.error)} onClick={() => mutation.mutate()}>
          {mutation.isPending && <Spinner animation="border" size="sm" className="me-1" />}
          保存
        </Button>
      </Modal.Footer>
    </Modal>
  )
}

export function NginxPage() {
  const { register, handleSubmit, reset, formState: { errors } } = useForm<{ nginxHome: string }>()
  const [editing, setEditing] = useState(false)
  const toast = useToast()
  const queryClient = useQueryClient()
  const homeQuery = useQuery({ queryKey: ['nginx-home'], queryFn: getHome })

  useEffect(() => {
    if (homeQuery.data) reset({ nginxHome: homeQuery.data.nginxHome })
  }, [homeQuery.data, reset])

  const mutation = useMutation({
    mutationFn: ({ nginxHome }: { nginxHome: string }) => saveHome(nginxHome),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['nginx-home'] })
      toast.success('保存成功')
    },
    onError: error => toast.error(error.message),
  })

  return (
    <Stack gap={3} className="w-100">
      <Form onSubmit={handleSubmit(values => mutation.mutate(values))}>
        <Stack direction="horizontal" gap={3} className="align-items-start flex-wrap">
          <Form.Group>
            <Form.Label>Nginx 安装目录</Form.Label>
            <Form.Control
              style={{ width: '24rem' }}
              isInvalid={Boolean(errors.nginxHome)}
              {...register('nginxHome', { required: '请输入安装目录' })}
            />
            <Form.Control.Feedback type="invalid">{errors.nginxHome?.message}</Form.Control.Feedback>
          </Form.Group>
          <Stack direction="horizontal" gap={2} className="pt-4">
            <Button type="submit" variant="primary" disabled={mutation.isPending}>
              {mutation.isPending && <Spinner animation="border" size="sm" className="me-1" />}
              保存
            </Button>
            <Button disabled={!homeQuery.data?.check} onClick={() => setEditing(true)}>编辑 nginx.conf</Button>
          </Stack>
        </Stack>
      </Form>
      {homeQuery.data && !homeQuery.data.check && (
        <Alert variant="warning">安装目录尚未验证，请保存正确目录后再编辑配置。</Alert>
      )}
      {homeQuery.data?.check && <NginxFiles />}
      {editing && <ConfigModal onClose={() => setEditing(false)} />}
    </Stack>
  )
}
