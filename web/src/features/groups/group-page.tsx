import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Button, Form, Modal, Stack } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { useEffect, useState } from 'react'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { DataTable } from '../shared/data-table.tsx'
import { useToast } from '../shared/use-toast.ts'
import { deleteGroup, listGroups, saveGroup } from './api.ts'
import type { Group } from './api.ts'

type GroupValues = Omit<Group, 'groupID'>

function GroupModal({ group, onClose }: { group: Group | null; onClose: () => void }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { register, handleSubmit, reset, formState: { errors } } = useForm<GroupValues>()
  const mutation = useMutation({
    mutationFn: (values: GroupValues) => saveGroup({ ...values, sortNum: String(values.sortNum), groupID: group?.groupID ?? '' }),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['groups'] })
      toast.success('保存成功')
      onClose()
    },
  })

  useEffect(() => {
    reset(group ?? { sortNum: '0', groupName: '' })
  }, [group, reset])

  return (
    <Modal show onHide={onClose}>
      <Modal.Header closeButton>
        <Modal.Title>{group ? '编辑分类' : '新建分类'}</Modal.Title>
      </Modal.Header>
      <Form id="group-form" onSubmit={handleSubmit(values => mutation.mutate(values))}>
        <Modal.Body>
          <Form.Group className="mb-3">
            <Form.Label>分类名称</Form.Label>
            <Form.Control autoFocus isInvalid={Boolean(errors.groupName)} {...register('groupName', { required: '请输入分类名称' })} />
            <Form.Control.Feedback type="invalid">{errors.groupName?.message}</Form.Control.Feedback>
          </Form.Group>
          <Form.Group className="mb-3">
            <Form.Label>排序</Form.Label>
            <Form.Control type="number" isInvalid={Boolean(errors.sortNum)} {...register('sortNum', { required: '请输入排序值' })} />
            <Form.Control.Feedback type="invalid">{errors.sortNum?.message}</Form.Control.Feedback>
          </Form.Group>
          {mutation.error && <Alert variant="danger">{mutation.error.message}</Alert>}
        </Modal.Body>
        <Modal.Footer>
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button type="submit" form="group-form" variant="primary" disabled={mutation.isPending}>
            {mutation.isPending ? '保存中...' : '保存'}
          </Button>
        </Modal.Footer>
      </Form>
    </Modal>
  )
}

export function GroupPage() {
  const [editingGroup, setEditingGroup] = useState<Group | null | undefined>()
  const queryClient = useQueryClient()
  const toast = useToast()
  const groupsQuery = useQuery({ queryKey: ['groups'], queryFn: listGroups })
  const deleteMutation = useMutation({
    mutationFn: deleteGroup,
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['groups'] })
      toast.success('删除成功')
    },
    onError: error => toast.error(error.message),
  })

  return (
    <Stack gap={3} className="w-100">
      <Button variant="primary" className="align-self-start" onClick={() => setEditingGroup(null)}>新建分类</Button>
      {groupsQuery.error ? <Alert variant="danger">{groupsQuery.error.message}</Alert> : (
        <DataTable<Group>
          loading={groupsQuery.isLoading}
          dataSource={groupsQuery.data}
          rowKey="groupID"
          pagination={false}
          columns={[
            { title: '分类名称', dataIndex: 'groupName' },
            { title: '排序', dataIndex: 'sortNum', width: 100, align: 'center' },
            {
              title: '操作',
              width: 180,
              align: 'center',
              render: (_, group) => (
                <Stack direction="horizontal" gap={2} className="justify-content-center">
                  <Button size="sm" variant="outline-primary" onClick={() => setEditingGroup(group)}>编辑</Button>
                  <ConfirmButton title="确认删除此分类？" okText="删除" onConfirm={() => deleteMutation.mutate(group.groupID)}>
                    <Button size="sm" variant="danger" disabled={deleteMutation.isPending && deleteMutation.variables === group.groupID}>删除</Button>
                  </ConfirmButton>
                </Stack>
              ),
            },
          ]}
        />
      )}
      {editingGroup !== undefined && <GroupModal group={editingGroup} onClose={() => setEditingGroup(undefined)} />}
    </Stack>
  )
}
