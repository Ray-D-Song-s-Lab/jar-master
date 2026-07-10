import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Form, Input, InputNumber, Modal, Popconfirm, Space, Table, Typography } from 'antd'
import { useState } from 'react'
import { deleteGroup, listGroups, saveGroup } from './api.ts'
import type { Group } from './api.ts'

type GroupValues = Omit<Group, 'groupID'>

function GroupModal({ group, onClose }: { group: Group | null; onClose: () => void }) {
  const [form] = Form.useForm<GroupValues>()
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const mutation = useMutation({
    mutationFn: (values: GroupValues) => saveGroup({ ...values, sortNum: String(values.sortNum), groupID: group?.groupID ?? '' }),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['groups'] })
      message.success('保存成功')
      onClose()
    },
  })
  return (
    <Modal
      destroyOnHidden
      open
      title={group ? '编辑分类' : '新建分类'}
      okText="保存"
      confirmLoading={mutation.isPending}
      onCancel={onClose}
      onOk={() => form.validateFields().then(values => mutation.mutate(values))}
    >
      <Form form={form} layout="vertical" initialValues={group ?? { sortNum: '0' }}>
        <Form.Item label="分类名称" name="groupName" rules={[{ required: true, message: '请输入分类名称' }]}>
          <Input autoFocus />
        </Form.Item>
        <Form.Item label="排序" name="sortNum" rules={[{ required: true, message: '请输入排序值' }]}>
          <InputNumber className="w-full" precision={0} />
        </Form.Item>
      </Form>
      {mutation.error && <Alert className="mt-4" message={mutation.error.message} type="error" />}
    </Modal>
  )
}

export function GroupPage() {
  const [editingGroup, setEditingGroup] = useState<Group | null | undefined>()
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const groupsQuery = useQuery({ queryKey: ['groups'], queryFn: listGroups })
  const deleteMutation = useMutation({
    mutationFn: deleteGroup,
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['groups'] })
      message.success('删除成功')
    },
    onError: error => message.error(error.message),
  })
  return (
    <Space orientation="vertical" size="large" className="w-full">
      <div className="flex items-center justify-between gap-4">
        <Typography.Title level={2} className="!mb-0">分类管理</Typography.Title>
        <Button type="primary" onClick={() => setEditingGroup(null)}>新建分类</Button>
      </div>
      {groupsQuery.error ? <Alert type="error" message={groupsQuery.error.message} /> : (
        <Table<Group>
          loading={groupsQuery.isLoading}
          dataSource={groupsQuery.data}
          rowKey="groupID"
          pagination={false}
          columns={[
            { title: '分类名称', dataIndex: 'groupName' },
            { title: '排序', dataIndex: 'sortNum', width: 100, align: 'center' },
            {
              title: '操作', width: 180, align: 'center', render: (_, group) => <Space>
                <Button size="small" onClick={() => setEditingGroup(group)}>编辑</Button>
                <Popconfirm title="确认删除此分类？" okText="删除" cancelText="取消" onConfirm={() => deleteMutation.mutate(group.groupID)}>
                  <Button danger size="small" loading={deleteMutation.isPending && deleteMutation.variables === group.groupID}>删除</Button>
                </Popconfirm>
              </Space>,
            },
          ]}
        />
      )}
      {editingGroup !== undefined && <GroupModal group={editingGroup} onClose={() => setEditingGroup(undefined)} />}
    </Space>
  )
}
