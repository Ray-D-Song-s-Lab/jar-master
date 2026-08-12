import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Button, Form, Modal, Stack } from 'react-bootstrap'
import { useForm } from 'react-hook-form'
import { useEffect, useState } from 'react'
import { ConfirmButton } from '../shared/confirm-button.tsx'
import { DataTable } from '../shared/data-table.tsx'
import { useToast } from '../shared/use-toast.ts'
import { deleteVersion, getVersion, listVersions, recoverVersion, saveVersion } from './api.ts'
import type { DeploymentVersion } from './api.ts'

function VersionEditor({ versionID, onClose }: { versionID: string; onClose: () => void }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const detailQuery = useQuery({ queryKey: ['version', versionID], queryFn: () => getVersion(versionID) })
  const { register, handleSubmit, reset } = useForm<DeploymentVersion>()
  const mutation = useMutation({
    mutationFn: (values: DeploymentVersion) => saveVersion(values),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['versions', detailQuery.data?.projectID] })
      toast.success('保存成功')
      onClose()
    },
    onError: error => toast.error(error.message),
  })

  useEffect(() => {
    if (detailQuery.data) reset(detailQuery.data)
  }, [detailQuery.data, reset])

  return (
    <Modal show onHide={onClose}>
      <Modal.Header closeButton><Modal.Title>编辑版本信息</Modal.Title></Modal.Header>
      {detailQuery.isLoading ? <Modal.Body><Alert variant="info">加载中</Alert></Modal.Body> : detailQuery.error ? <Modal.Body><Alert variant="danger">{detailQuery.error.message}</Alert></Modal.Body> : (
        <Form id="version-form" onSubmit={handleSubmit(values => mutation.mutate(values))}>
          <Modal.Body>
            <Form.Group className="mb-3">
              <Form.Label>版本名称</Form.Label>
              <Form.Control disabled {...register('versionName')} />
            </Form.Group>
            <Form.Group className="mb-3">
              <Form.Label>版本路径</Form.Label>
              <Form.Control disabled {...register('versionPath')} />
            </Form.Group>
            <Form.Group className="mb-3">
              <Form.Label>强制保留</Form.Label>
              <div>
                <Form.Check inline type="radio" label="是" value="1" {...register('forceKeep', { required: true })} />
                <Form.Check inline type="radio" label="否" value="0" {...register('forceKeep', { required: true })} />
              </div>
            </Form.Group>
            <Form.Group className="mb-3">
              <Form.Label>备注</Form.Label>
              <Form.Control as="textarea" rows={3} {...register('versionRemark')} />
            </Form.Group>
            <input type="hidden" {...register('versionID')} />
            <input type="hidden" {...register('projectID')} />
          </Modal.Body>
          <Modal.Footer>
            <Button variant="secondary" onClick={onClose}>取消</Button>
            <Button type="submit" form="version-form" variant="primary" disabled={mutation.isPending}>保存</Button>
          </Modal.Footer>
        </Form>
      )}
    </Modal>
  )
}

export function VersionModal({ projectID, onClose }: { projectID: string; onClose: () => void }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [editingVersionID, setEditingVersionID] = useState<string>()
  const versionsQuery = useQuery({ queryKey: ['versions', projectID], queryFn: () => listVersions(projectID) })
  const deleteMutation = useMutation({
    mutationFn: deleteVersion,
    onSuccess: async () => { await queryClient.invalidateQueries({ queryKey: ['versions', projectID] }); toast.success('删除成功') },
    onError: error => toast.error(error.message),
  })
  const recoverMutation = useMutation({
    mutationFn: recoverVersion,
    onSuccess: () => toast.success('还原成功'),
    onError: error => toast.error(error.message),
  })

  return (
    <>
      <Modal show onHide={onClose} size="xl">
        <Modal.Header closeButton><Modal.Title>版本管理</Modal.Title></Modal.Header>
        <Modal.Body>
          {versionsQuery.error ? <Alert variant="danger">{versionsQuery.error.message}</Alert> : (
            <DataTable<DeploymentVersion>
              loading={versionsQuery.isLoading}
              dataSource={versionsQuery.data}
              rowKey="versionID"
              pagination={false}
              columns={[
                { title: '版本名称', dataIndex: 'versionName' },
                { title: '强制保留', dataIndex: 'forceKeep', width: 120, render: value => value === '1' ? '是' : '否' },
                { title: '备注', dataIndex: 'versionRemark' },
                {
                  title: '操作',
                  width: 250,
                  align: 'center',
                  render: (_, version) => (
                    <Stack direction="horizontal" gap={2} className="justify-content-center">
                      <ConfirmButton title="确认还原此版本？" okText="还原" onConfirm={() => recoverMutation.mutate(version.versionID)}>
                        <Button size="sm" disabled={recoverMutation.isPending && recoverMutation.variables === version.versionID}>还原</Button>
                      </ConfirmButton>
                      <Button size="sm" variant="outline-primary" onClick={() => setEditingVersionID(version.versionID)}>编辑</Button>
                      <ConfirmButton title="确认删除此版本？" okText="删除" onConfirm={() => deleteMutation.mutate(version.versionID)}>
                        <Button variant="danger" size="sm" disabled={deleteMutation.isPending && deleteMutation.variables === version.versionID}>删除</Button>
                      </ConfirmButton>
                    </Stack>
                  ),
                },
              ]}
            />
          )}
        </Modal.Body>
      </Modal>
      {editingVersionID && <VersionEditor versionID={editingVersionID} onClose={() => setEditingVersionID(undefined)} />}
    </>
  )
}
