import Editor from '@monaco-editor/react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Button, Form, Modal, Stack } from 'react-bootstrap'
import { Controller, useForm } from 'react-hook-form'
import { useState } from 'react'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { DataTable } from '../shared/data-table.tsx'
import { useToast } from '../shared/use-toast.ts'
import { deleteCommand, executeCommand, listCommands, saveCommand } from './api.ts'
import type { Command } from './api.ts'

type CommandValues = Pick<Command, 'commandName' | 'commandContent'>

function CommandEditor({ command, projectID, onClose }: { command: Command | null; projectID: string; onClose: () => void }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { register, handleSubmit, control, formState: { errors } } = useForm<CommandValues>({
    defaultValues: command ?? { commandName: '', commandContent: '' },
  })
  const mutation = useMutation({
    mutationFn: (values: CommandValues) => saveCommand({ ...values, projectID, commandID: command?.commandID ?? '' }),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['commands', projectID] })
      if (!command) {
        await queryClient.invalidateQueries({ queryKey: ['projects'] })
        await queryClient.invalidateQueries({ queryKey: ['wars'] })
      }
      toast.success('保存成功')
      onClose()
    },
  })

  return (
    <Modal show onHide={onClose} size="xl">
      <Modal.Header closeButton><Modal.Title>{command ? '编辑脚本' : '创建脚本'}</Modal.Title></Modal.Header>
      <Form id="command-editor-form" onSubmit={handleSubmit(values => mutation.mutate(values))}>
        <Modal.Body>
          <Form.Group className="mb-3">
            <Form.Label>脚本名称</Form.Label>
            <Form.Control autoFocus isInvalid={Boolean(errors.commandName)} {...register('commandName', { required: '请输入脚本名称' })} />
            <Form.Control.Feedback type="invalid">{errors.commandName?.message}</Form.Control.Feedback>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>脚本内容</Form.Label>
            <Controller
              name="commandContent"
              control={control}
              rules={{ required: '请输入脚本内容' }}
              render={({ field }) => (
                <Editor
                  height="60vh"
                  defaultLanguage="shell"
                  theme="vs-dark"
                  value={field.value}
                  onChange={value => field.onChange(value ?? '')}
                  options={{ minimap: { enabled: false }, wordWrap: 'on', fontSize: 15 }}
                />
              )}
            />
            {errors.commandContent && <div className="text-danger small mt-1">{errors.commandContent.message}</div>}
          </Form.Group>
          {mutation.error && <Alert variant="danger">{mutation.error.message}</Alert>}
        </Modal.Body>
        <Modal.Footer>
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button type="submit" form="command-editor-form" variant="primary" disabled={mutation.isPending}>保存</Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}

export function CommandModal({ projectID, onClose }: { projectID: string; onClose: () => void }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [editingCommand, setEditingCommand] = useState<Command | null | undefined>()
  const [output, setOutput] = useState<string>()
  const commandsQuery = useQuery({ queryKey: ['commands', projectID], queryFn: () => listCommands(projectID) })
  const deleteMutation = useMutation({
    mutationFn: deleteCommand,
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['commands', projectID] })
      await queryClient.invalidateQueries({ queryKey: ['projects'] })
      await queryClient.invalidateQueries({ queryKey: ['wars'] })
      toast.success('删除成功')
    },
    onError: error => toast.error(error.message),
  })
  const executeMutation = useMutation({
    mutationFn: executeCommand,
    onSuccess: setOutput,
    onError: error => toast.error(error.message),
  })

  return (
    <>
      <Modal show onHide={onClose} size="xl">
        <Modal.Header closeButton><Modal.Title>项目脚本管理</Modal.Title></Modal.Header>
        <Modal.Body>
          <Button className="mb-3" variant="primary" onClick={() => setEditingCommand(null)}>创建脚本</Button>
          {commandsQuery.isLoading ? <CenteredSpin variant="section" /> : commandsQuery.error ? <Alert variant="danger">{commandsQuery.error.message}</Alert> : (
            <DataTable<Command>
              dataSource={commandsQuery.data}
              rowKey="commandID"
              pagination={false}
              columns={[
                { title: '脚本名称', dataIndex: 'commandName' },
                {
                  title: '操作',
                  width: 250,
                  align: 'center',
                  render: (_, command) => (
                    <Stack direction="horizontal" gap={2} className="justify-content-center">
                      <Button size="sm" disabled={executeMutation.isPending && executeMutation.variables === command.commandID} onClick={() => executeMutation.mutate(command.commandID)}>执行</Button>
                      <Button size="sm" variant="outline-primary" onClick={() => setEditingCommand(command)}>编辑</Button>
                      <ConfirmButton title="确认删除此脚本？" okText="删除" onConfirm={() => deleteMutation.mutate(command.commandID)}>
                        <Button variant="danger" size="sm" disabled={deleteMutation.isPending && deleteMutation.variables === command.commandID}>删除</Button>
                      </ConfirmButton>
                    </Stack>
                  ),
                },
              ]}
            />
          )}
        </Modal.Body>
      </Modal>
      {editingCommand !== undefined && <CommandEditor command={editingCommand} projectID={projectID} onClose={() => setEditingCommand(undefined)} />}
      {output !== undefined && (
        <Modal show onHide={() => setOutput(undefined)} size="lg">
          <Modal.Header closeButton><Modal.Title>执行结果</Modal.Title></Modal.Header>
          <Modal.Body><pre className="log-output whitespace-pre-wrap mb-0">{output}</pre></Modal.Body>
          <Modal.Footer><Button onClick={() => setOutput(undefined)}>关闭</Button></Modal.Footer>
        </Modal>
      )}
    </>
  )
}
