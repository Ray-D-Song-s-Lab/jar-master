import Editor from '@monaco-editor/react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Alert, Button, Modal } from 'react-bootstrap'
import { useState } from 'react'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { useToast } from '../shared/use-toast.ts'
import { getAppConfig, saveAppConfig } from './api.ts'

export function AppConfigModal({ type, onClose }: { type: 'base' | 'custom'; onClose: () => void }) {
  const toast = useToast()
  const readonly = type === 'base'
  const query = useQuery({ queryKey: ['app-config', type], queryFn: () => getAppConfig(type) })
  const [content, setContent] = useState<string>()
  const mutation = useMutation({
    mutationFn: () => saveAppConfig('custom', content ?? query.data ?? ''),
    onSuccess: () => { toast.success('保存成功'); onClose() },
    onError: error => toast.error(error.message),
  })

  return (
    <Modal show onHide={onClose} size="xl">
      <Modal.Header closeButton>
        <Modal.Title>{readonly ? '查看标准配置' : '编辑个性化配置'}</Modal.Title>
      </Modal.Header>
      <Modal.Body>
        {query.isLoading ? <CenteredSpin variant="modal" /> : query.error ? <Alert variant="danger">{query.error.message}</Alert> : (
          <Editor
            height="65vh"
            language="yaml"
            theme="vs-dark"
            value={content ?? query.data}
            onChange={value => setContent(value ?? '')}
            options={{ readOnly: readonly, minimap: { enabled: false }, wordWrap: 'on' }}
          />
        )}
      </Modal.Body>
      {!readonly && (
        <Modal.Footer>
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button variant="primary" disabled={mutation.isPending} onClick={() => mutation.mutate()}>保存</Button>
        </Modal.Footer>
      )}
    </Modal>
  )
}
