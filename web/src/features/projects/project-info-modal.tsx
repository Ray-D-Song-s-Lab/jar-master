import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Button, Form, Modal } from 'react-bootstrap'
import { Controller, useForm } from 'react-hook-form'
import { useEffect } from 'react'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { MultiSelect } from '../shared/multi-select.tsx'
import { useToast } from '../shared/use-toast.ts'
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
  const toast = useToast()
  const queryClient = useQueryClient()
  const groupsQuery = useQuery({ queryKey: ['groups'], queryFn: listGroups })
  const detailQuery = useQuery<ProjectDetail>({
    queryKey: [kind === 'jar' ? 'project' : 'war', projectID],
    queryFn: async () => kind === 'jar' ? getProject(projectID) : getWar(projectID),
  })
  const { register, handleSubmit, control, reset, formState: { errors } } = useForm<InfoFormValues>()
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
      toast.success('保存成功')
      onClose()
    },
    onError: error => toast.error(error.message),
  })

  useEffect(() => {
    if (!detailQuery.data) return
    reset({
      groupGuid: split(detailQuery.data.groupGuid),
      projectName: detailQuery.data.projectName,
      sortNum: Number(detailQuery.data.sortNum),
      depolyRemark: detailQuery.data.depolyRemark,
    })
  }, [detailQuery.data, reset])

  return (
    <Modal show onHide={onClose}>
      <Modal.Header closeButton><Modal.Title>修改项目信息</Modal.Title></Modal.Header>
      {detailQuery.isLoading || groupsQuery.isLoading ? <Modal.Body><CenteredSpin variant="modal" /></Modal.Body> : detailQuery.error ? <Modal.Body><Alert variant="danger">{detailQuery.error.message}</Alert></Modal.Body> : (
        <Form id="project-info-form" onSubmit={handleSubmit(values => mutation.mutate(values))}>
          <Modal.Body>
            <Form.Group className="mb-3">
              <Form.Label>所属分类</Form.Label>
              <Controller
                name="groupGuid"
                control={control}
                render={({ field }) => (
                  <MultiSelect
                    allowClear
                    value={field.value}
                    onChange={field.onChange}
                    options={groupsQuery.data?.map(group => ({ value: group.groupID, label: group.groupName })) ?? []}
                  />
                )}
              />
            </Form.Group>
            <Form.Group className="mb-3">
              <Form.Label>项目名称</Form.Label>
              <Form.Control autoFocus isInvalid={Boolean(errors.projectName)} {...register('projectName', { required: '请输入项目名称' })} />
              <Form.Control.Feedback type="invalid">{errors.projectName?.message}</Form.Control.Feedback>
            </Form.Group>
            <Form.Group className="mb-3">
              <Form.Label>排序</Form.Label>
              <Form.Control type="number" isInvalid={Boolean(errors.sortNum)} {...register('sortNum', { required: true, valueAsNumber: true })} />
            </Form.Group>
            <Form.Group className="mb-3">
              <Form.Label>部署备注</Form.Label>
              <Form.Control as="textarea" rows={3} {...register('depolyRemark')} />
            </Form.Group>
          </Modal.Body>
          <Modal.Footer>
            <Button variant="secondary" onClick={onClose}>取消</Button>
            <Button type="submit" form="project-info-form" variant="primary" disabled={mutation.isPending}>保存</Button>
          </Modal.Footer>
        </Form>
      )}
    </Modal>
  )
}
