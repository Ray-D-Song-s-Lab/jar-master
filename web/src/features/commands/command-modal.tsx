import Editor from '@monaco-editor/react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Form, Input, Modal, Popconfirm, Space, Table } from 'antd'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { useState } from 'react'
import { deleteCommand, executeCommand, listCommands, saveCommand } from './api.ts'
import type { Command } from './api.ts'

type CommandValues = Pick<Command, 'commandName' | 'commandContent'>

function CommandEditor({ command, projectID, onClose }: { command: Command | null; projectID: string; onClose: () => void }) {
  const [form] = Form.useForm<CommandValues>()
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const mutation = useMutation({
    mutationFn: (values: CommandValues) => saveCommand({ ...values, projectID, commandID: command?.commandID ?? '' }),
    onSuccess: async () => { await queryClient.invalidateQueries({ queryKey: ['commands', projectID] }); message.success('保存成功'); onClose() },
  })
  return <Modal destroyOnHidden open width={1100} title={command ? '编辑脚本' : '创建脚本'} okText="保存" confirmLoading={mutation.isPending} onCancel={onClose} onOk={() => form.validateFields().then(values => mutation.mutate(values))}>
    <Form form={form} layout="vertical" initialValues={command ?? { commandName: '', commandContent: '' }}>
      <Form.Item label="脚本名称" name="commandName" rules={[{ required: true, message: '请输入脚本名称' }]}><Input autoFocus /></Form.Item>
      <Form.Item label="脚本内容" name="commandContent" rules={[{ required: true, message: '请输入脚本内容' }]}><Editor height="60vh" defaultLanguage="shell" theme="vs-dark" options={{ minimap: { enabled: false }, wordWrap: 'on', fontSize: 15 }} /></Form.Item>
    </Form>
    {mutation.error && <Alert className="mt-4" type="error" message={mutation.error.message} />}
  </Modal>
}

export function CommandModal({ projectID, onClose }: { projectID: string; onClose: () => void }) {
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const [editingCommand, setEditingCommand] = useState<Command | null | undefined>()
  const [output, setOutput] = useState<string>()
  const commandsQuery = useQuery({ queryKey: ['commands', projectID], queryFn: () => listCommands(projectID) })
  const deleteMutation = useMutation({ mutationFn: deleteCommand, onSuccess: async () => { await queryClient.invalidateQueries({ queryKey: ['commands', projectID] }); message.success('删除成功') }, onError: error => message.error(error.message) })
  const executeMutation = useMutation({ mutationFn: executeCommand, onSuccess: setOutput, onError: error => message.error(error.message) })
  return <><Modal destroyOnHidden open width={1000} title="项目脚本管理" footer={null} onCancel={onClose}><Button className="mb-4" type="primary" onClick={() => setEditingCommand(null)}>创建脚本</Button>{commandsQuery.isLoading ? <CenteredSpin variant="section" /> : commandsQuery.error ? <Alert type="error" message={commandsQuery.error.message} /> : <Table<Command> dataSource={commandsQuery.data} rowKey="commandID" pagination={false} columns={[
    { title: '脚本名称', dataIndex: 'commandName' },
    { title: '操作', width: 250, align: 'center', render: (_, command) => <Space><Button size="small" loading={executeMutation.isPending && executeMutation.variables === command.commandID} onClick={() => executeMutation.mutate(command.commandID)}>执行</Button><Button size="small" onClick={() => setEditingCommand(command)}>编辑</Button><Popconfirm title="确认删除此脚本？" okText="删除" cancelText="取消" onConfirm={() => deleteMutation.mutate(command.commandID)}><Button danger size="small" loading={deleteMutation.isPending && deleteMutation.variables === command.commandID}>删除</Button></Popconfirm></Space> },
  ]} />}</Modal>{editingCommand !== undefined && <CommandEditor command={editingCommand} projectID={projectID} onClose={() => setEditingCommand(undefined)} />}{output !== undefined && <Modal destroyOnHidden open width={800} title="执行结果" footer={<Button onClick={() => setOutput(undefined)}>关闭</Button>} onCancel={() => setOutput(undefined)}><pre className="max-h-[60vh] overflow-auto whitespace-pre-wrap">{output}</pre></Modal>}</>
}
