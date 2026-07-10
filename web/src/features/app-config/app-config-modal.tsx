import Editor from '@monaco-editor/react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Alert, App, Modal } from 'antd'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { useState } from 'react'
import { getAppConfig, saveAppConfig } from './api.ts'

export function AppConfigModal({ type, onClose }: { type: 'base' | 'custom'; onClose: () => void }) {
  const { message } = App.useApp()
  const readonly = type === 'base'
  const query = useQuery({ queryKey: ['app-config', type], queryFn: () => getAppConfig(type) })
  const [content, setContent] = useState<string>()
  const mutation = useMutation({
    mutationFn: () => saveAppConfig('custom', content ?? query.data ?? ''),
    onSuccess: () => { message.success('保存成功'); onClose() },
    onError: error => message.error(error.message),
  })

  return (
    <Modal
      destroyOnHidden
      open
      width={1100}
      title={readonly ? '查看标准配置' : '编辑个性化配置'}
      okText="保存"
      okButtonProps={{ style: readonly ? { display: 'none' } : undefined }}
      confirmLoading={mutation.isPending}
      onCancel={onClose}
      onOk={() => mutation.mutate()}
    >
      {query.isLoading ? <CenteredSpin variant="modal" /> : query.error ? <Alert type="error" message={query.error.message} /> : (
        <Editor
          height="65vh"
          language="yaml"
          theme="vs-dark"
          value={content ?? query.data}
          onChange={value => setContent(value ?? '')}
          options={{ readOnly: readonly, minimap: { enabled: false }, wordWrap: 'on' }}
        />
      )}
    </Modal>
  )
}