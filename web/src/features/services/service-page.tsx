import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Badge, Button, Form, InputGroup, Stack } from 'react-bootstrap'
import { useState } from 'react'
import { DataTable } from '../shared/data-table.tsx'
import { useToast } from '../shared/use-toast.ts'
import { listServices, startService, stopService } from './api.ts'
import type { Service } from './api.ts'

const pageSize = 15

export function ServicePage() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [searchInput, setSearchInput] = useState('')
  const [serviceName, setServiceName] = useState('')
  const [pageIndex, setPageIndex] = useState(1)
  const servicesQuery = useQuery({
    queryKey: ['services', serviceName, pageIndex],
    queryFn: () => listServices(serviceName, pageIndex, pageSize),
  })
  const actionMutation = useMutation({
    mutationFn: ({ serviceName: name, action }: { serviceName: string; action: 'start' | 'stop' }) => action === 'start' ? startService(name) : stopService(name),
    onSuccess: async (_, variables) => {
      await queryClient.invalidateQueries({ queryKey: ['services'] })
      toast.success(variables.action === 'start' ? '启动成功' : '停止成功')
    },
    onError: error => toast.error(error.message),
  })
  const search = () => {
    setPageIndex(1)
    setServiceName(searchInput)
  }

  return (
    <Stack gap={4} className="w-100">
      <InputGroup style={{ maxWidth: 480 }}>
        <Form.Control value={searchInput} placeholder="服务名称" onChange={event => setSearchInput(event.target.value)} onKeyDown={event => event.key === 'Enter' && search()} />
        <Button variant="primary" onClick={search}>搜索</Button>
      </InputGroup>
      {servicesQuery.error ? <Alert variant="danger">{servicesQuery.error.message}</Alert> : (
        <DataTable<Service>
          dataSource={servicesQuery.data?.rows}
          loading={servicesQuery.isLoading}
          rowKey="serviceName"
          pagination={{
            current: pageIndex,
            pageSize,
            total: servicesQuery.data?.total ?? 0,
            onChange: setPageIndex,
          }}
          columns={[
            { title: '服务名称', dataIndex: 'serviceName' },
            {
              title: '服务状态',
              dataIndex: 'serviceStatus',
              width: 140,
              render: value => (
                <Badge bg={value === 'RUNNING' ? 'success' : 'danger'}>
                  {value === 'RUNNING' ? '运行中' : '已停止'}
                </Badge>
              ),
            },
            {
              title: '操作',
              width: 130,
              align: 'center',
              render: (_, service) => service.serviceStatus === 'RUNNING'
                ? (
                  <Button
                    variant="danger"
                    size="sm"
                    disabled={actionMutation.isPending && actionMutation.variables?.serviceName === service.serviceName}
                    onClick={() => actionMutation.mutate({ serviceName: service.serviceName, action: 'stop' })}
                  >
                    停止服务
                  </Button>
                )
                : (
                  <Button
                    variant="primary"
                    size="sm"
                    disabled={actionMutation.isPending && actionMutation.variables?.serviceName === service.serviceName}
                    onClick={() => actionMutation.mutate({ serviceName: service.serviceName, action: 'start' })}
                  >
                    开启服务
                  </Button>
                ),
            },
          ]}
        />
      )}
    </Stack>
  )
}
