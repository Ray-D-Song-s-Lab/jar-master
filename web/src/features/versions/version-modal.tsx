import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Form, Input, Modal, Popconfirm, Radio, Space, Table } from 'antd'
import { useEffect, useState } from 'react'
import { deleteVersion, getVersion, listVersions, recoverVersion, saveVersion } from './api.ts'
import type { DeploymentVersion } from './api.ts'

function VersionEditor({ versionID, onClose }: { versionID: string; onClose: () => void }) {
  const [form] = Form.useForm<DeploymentVersion>()
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const detailQuery = useQuery({ queryKey: ['version', versionID], queryFn: () => getVersion(versionID) })
  const mutation = useMutation({
    mutationFn: (values: DeploymentVersion) => saveVersion(values),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['versions', detailQuery.data?.projectID] })
      message.success('保存成功')
      onClose()
    },
    onError: error => message.error(error.message),
  })
  useEffect(() => {
    if (detailQuery.data) form.setFieldsValue(detailQuery.data)
  }, [detailQuery.data, form])

  return (
    <Modal destroyOnHidden open title="编辑版本信息" okText="保存" confirmLoading={mutation.isPending} onCancel={onClose} onOk={() => form.validateFields().then(values => mutation.mutate(values))}>
      {detailQuery.isLoading ? <Alert type="info" message="加载中" /> : detailQuery.error ? <Alert type="error" message={detailQuery.error.message} /> : (
        <Form form={form} layout="vertical">
          <Form.Item label="版本名称" name="versionName"><Input disabled /></Form.Item>
          <Form.Item label="版本路径" name="versionPath"><Input disabled /></Form.Item>
          <Form.Item label="强制保留" name="forceKeep" rules={[{ required: true }]}><Radio.Group options={[{ label: '是', value: '1' }, { label: '否', value: '0' }]} /></Form.Item>
          <Form.Item label="备注" name="versionRemark"><Input.TextArea rows={3} /></Form.Item>
          <Form.Item hidden name="versionID"><Input /></Form.Item>
          <Form.Item hidden name="projectID"><Input /></Form.Item>
        </Form>
      )}
    </Modal>
  )
}

export function VersionModal({ projectID, onClose }: { projectID: string; onClose: () => void }) {
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const [editingVersionID, setEditingVersionID] = useState<string>()
  const versionsQuery = useQuery({ queryKey: ['versions', projectID], queryFn: () => listVersions(projectID) })
  const deleteMutation = useMutation({ mutationFn: deleteVersion, onSuccess: async () => { await queryClient.invalidateQueries({ queryKey: ['versions', projectID] }); message.success('删除成功') }, onError: error => message.error(error.message) })
  const recoverMutation = useMutation({ mutationFn: recoverVersion, onSuccess: () => message.success('还原成功'), onError: error => message.error(error.message) })
  return <><Modal destroyOnHidden open width={1000} title="版本管理" footer={null} onCancel={onClose}>{versionsQuery.error ? <Alert type="error" message={versionsQuery.error.message} /> : <Table<DeploymentVersion> loading={versionsQuery.isLoading} dataSource={versionsQuery.data} rowKey="versionID" pagination={false} columns={[
    { title: '版本名称', dataIndex: 'versionName' }, { title: '强制保留', dataIndex: 'forceKeep', width: 120, render: value => value === '1' ? '是' : '否' }, { title: '备注', dataIndex: 'versionRemark' },
    { title: '操作', width: 250, align: 'center', render: (_, version) => <Space><Popconfirm title="确认还原此版本？" okText="还原" cancelText="取消" onConfirm={() => recoverMutation.mutate(version.versionID)}><Button size="small" loading={recoverMutation.isPending && recoverMutation.variables === version.versionID}>还原</Button></Popconfirm><Button size="small" onClick={() => setEditingVersionID(version.versionID)}>编辑</Button><Popconfirm title="确认删除此版本？" okText="删除" cancelText="取消" onConfirm={() => deleteMutation.mutate(version.versionID)}><Button danger size="small" loading={deleteMutation.isPending && deleteMutation.variables === version.versionID}>删除</Button></Popconfirm></Space> },
  ]} />}</Modal>{editingVersionID && <VersionEditor versionID={editingVersionID} onClose={() => setEditingVersionID(undefined)} />}</>
}
