import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Form, Input, InputNumber, Modal, Select } from 'antd'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { useEffect } from 'react'
import { listGroups } from '../groups/api.ts'
import { getWar, saveWar, type WarProject } from '../wars/api.ts'
import { getProject, saveProject, type Project } from './api.ts'

interface InfoFormValues {
  groupGuid: string[]
  projectName: string
  sortNum: number
  depolyRemark: string
}

const split = (value: string) => value ? value.split('|').filter(Boolean) : []

type ProjectDetail = Project | WarProject

export function ProjectInfoModal({ projectID, kind = 'jar', onClose }: { projectID: string; kind?: 'jar' | 'war'; onClose: () => void }) {
  const [form] = Form.useForm<InfoFormValues>()
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const groupsQuery = useQuery({ queryKey: ['groups'], queryFn: listGroups })
  const detailQuery = useQuery<ProjectDetail>({
    queryKey: [kind === 'jar' ? 'project' : 'war', projectID],
    queryFn: async () => kind === 'jar' ? getProject(projectID) : getWar(projectID),
  })
  const mutation = useMutation({
    mutationFn: (values: InfoFormValues) => {
      const project = detailQuery.data!
      const payload = {
        ...project,
        ...values,
        sortNum: String(values.sortNum),
        groupGuid: values.groupGuid.join('|'),
      }
      return kind === 'jar' ? saveProject(payload as Project) : saveWar(payload as WarProject)
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: [kind === 'jar' ? 'projects' : 'wars'] })
      message.success('保存成功')
      onClose()
    },
    onError: error => message.error(error.message),
  })

  useEffect(() => {
    if (!detailQuery.data) return
    form.setFieldsValue({
      groupGuid: split(detailQuery.data.groupGuid),
      projectName: detailQuery.data.projectName,
      sortNum: Number(detailQuery.data.sortNum),
      depolyRemark: detailQuery.data.depolyRemark,
    })
  }, [detailQuery.data, form])

  return (
    <Modal
      destroyOnHidden
      open
      title="修改项目信息"
      okText="保存"
      confirmLoading={mutation.isPending}
      onCancel={onClose}
      onOk={() => form.validateFields().then(values => mutation.mutate(values))}
    >
      {detailQuery.isLoading || groupsQuery.isLoading ? <CenteredSpin variant="modal" /> : detailQuery.error ? <Alert type="error" message={detailQuery.error.message} /> : (
        <Form form={form} layout="vertical">
          <Form.Item label="所属分类" name="groupGuid">
            <Select mode="multiple" allowClear options={groupsQuery.data?.map(group => ({ value: group.groupID, label: group.groupName }))} />
          </Form.Item>
          <Form.Item label="项目名称" name="projectName" rules={[{ required: true, message: '请输入项目名称' }]}>
            <Input autoFocus />
          </Form.Item>
          <Form.Item label="排序" name="sortNum" rules={[{ required: true }]}>
            <InputNumber className="w-full" precision={0} />
          </Form.Item>
          <Form.Item label="部署备注" name="depolyRemark">
            <Input.TextArea rows={3} />
          </Form.Item>
        </Form>
      )}
    </Modal>
  )
}