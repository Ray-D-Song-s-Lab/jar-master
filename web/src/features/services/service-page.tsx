import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Input, Space, Table, Tag, Typography } from 'antd'
import { useState } from 'react'
import { listServices, startService, stopService } from './api.ts'
import type { Service } from './api.ts'

const pageSize = 15

export function ServicePage() {
  const { message } = App.useApp()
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
      message.success(variables.action === 'start' ? '启动成功' : '停止成功')
    },
    onError: error => message.error(error.message),
  })
  const search = () => {
    setPageIndex(1)
    setServiceName(searchInput)
  }

  return (
    <Space orientation="vertical" size="large" className="w-full">
      <Typography.Title level={2} className="!mb-0">服务管理</Typography.Title>
      <Space.Compact className="max-w-md">
        <Input value={searchInput} placeholder="服务名称" onChange={event => setSearchInput(event.target.value)} onPressEnter={search} />
        <Button type="primary" onClick={search}>搜索</Button>
      </Space.Compact>
      {servicesQuery.error ? <Alert type="error" message={servicesQuery.error.message} /> : (
        <Table<Service>
          dataSource={servicesQuery.data?.rows}
          loading={servicesQuery.isLoading}
          rowKey="serviceName"
          pagination={{
            current: pageIndex,
            pageSize,
            total: servicesQuery.data?.total,
            showSizeChanger: false,
            onChange: setPageIndex,
          }}
          columns={[
            { title: '服务名称', dataIndex: 'serviceName' },
            { title: '服务状态', dataIndex: 'serviceStatus', width: 140, render: value => <Tag color={value === 'RUNNING' ? 'success' : 'error'}>{value === 'RUNNING' ? '运行中' : '已停止'}</Tag> },
            {
              title: '操作', width: 130, align: 'center', render: (_, service) => service.serviceStatus === 'RUNNING'
                ? <Button danger size="small" loading={actionMutation.isPending && actionMutation.variables?.serviceName === service.serviceName} onClick={() => actionMutation.mutate({ serviceName: service.serviceName, action: 'stop' })}>停止服务</Button>
                : <Button size="small" type="primary" loading={actionMutation.isPending && actionMutation.variables?.serviceName === service.serviceName} onClick={() => actionMutation.mutate({ serviceName: service.serviceName, action: 'start' })}>开启服务</Button>,
            },
          ]}
        />
      )}
    </Space>
  )
}
