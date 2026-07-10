import { useQuery } from '@tanstack/react-query'
import { Alert, Button, Card, Descriptions, Progress, Space, Spin, Switch, Table, Typography } from 'antd'
import { useState } from 'react'
import { AppConfigModal } from '../app-config/app-config-modal.tsx'
import { getMachineDetail, getMachineUsage } from './api.ts'
import type { MachineDetail } from './api.ts'

const formatGb = (value: number) => `${value} GB`

export function MachinePage() {
  const [refreshEnabled, setRefreshEnabled] = useState(false)
  const [configType, setConfigType] = useState<'base' | 'custom'>()
  const detailQuery = useQuery({ queryKey: ['machine', 'detail'], queryFn: getMachineDetail })
  const usageQuery = useQuery({
    queryKey: ['machine', 'usage'],
    queryFn: getMachineUsage,
    refetchInterval: refreshEnabled ? 2_000 : false,
  })
  if (detailQuery.isLoading || usageQuery.isLoading) {
    return (
      <div className="flex h-full min-h-48 items-center justify-center">
        <Spin size="large" />
      </div>
    )
  }
  if (detailQuery.error || usageQuery.error) return <Alert type="error" message={(detailQuery.error ?? usageQuery.error)?.message} />

  const detail = detailQuery.data
  const usage = usageQuery.data
  if (!detail || !usage) return null

  return (
    <Space orientation="vertical" size="large" className="w-full">
      <div className="flex items-center justify-end gap-4">
        <Space wrap>
          <Button onClick={() => setConfigType('base')}>查看标准配置</Button>
          <Button danger onClick={() => setConfigType('custom')}>编辑个性化配置</Button>
          <Typography.Text>自动刷新</Typography.Text>
          <Switch checked={refreshEnabled} onChange={setRefreshEnabled} />
        </Space>
      </div>
      <Card title="服务器信息">
        <Descriptions column={{ xs: 1, sm: 2 }} items={[
          { key: 'name', label: '服务器名称', children: detail.base.machineName },
          { key: 'ip', label: '服务器 IP', children: detail.base.machineIp },
          { key: 'os', label: '操作系统', children: detail.base.osName },
          { key: 'arch', label: '系统架构', children: detail.base.osArch },
        ]} />
      </Card>
      <div className="grid gap-4 lg:grid-cols-2">
        <Card title="CPU">
          <Descriptions column={1} items={[{ key: 'cores', label: '核心数', children: detail.cpuNum }]} />
          <Progress percent={usage.loadRatio} status="active" />
        </Card>
        <Card title="内存">
          <Descriptions column={1} items={[{ key: 'memory', label: '总内存', children: formatGb(detail.totalMemory) }]} />
          <Progress percent={usage.useRatio} status="active" />
        </Card>
      </div>
      <Card title="磁盘信息">
        <Table<MachineDetail['disk'][number]>
          dataSource={detail.disk}
          pagination={false}
          rowKey="dirName"
          columns={[
            { title: '盘符路径', dataIndex: 'dirName' },
            { title: '总大小', dataIndex: 'total', render: formatGb },
            { title: '可用大小', dataIndex: 'free', render: formatGb },
            { title: '已用大小', dataIndex: 'used', render: formatGb },
            { title: '已用百分比', dataIndex: 'useRatio', render: value => `${value}%` },
          ]}
        />
      </Card>
      {configType && <AppConfigModal type={configType} onClose={() => setConfigType(undefined)} />}
    </Space>
  )
}
