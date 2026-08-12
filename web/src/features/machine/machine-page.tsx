import { useQuery } from '@tanstack/react-query'
import { Alert, Button, Card, Col, Form, ProgressBar, Row, Stack } from 'react-bootstrap'
import { useState } from 'react'
import { AppConfigModal } from '../app-config/app-config-modal.tsx'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { DataTable } from '../shared/data-table.tsx'
import { getMachineDetail, getMachineUsage } from './api.ts'
import type { MachineDetail } from './api.ts'

const formatGb = (value: number) => `${value} GB`

function InfoGrid({ items }: { items: { label: string; value: React.ReactNode }[] }) {
  return (
    <Row className="g-2">
      {items.map(item => (
        <Col key={item.label} sm={6}>
          <span className="text-secondary">{item.label}：</span>
          {item.value}
        </Col>
      ))}
    </Row>
  )
}

export function MachinePage() {
  const [refreshEnabled, setRefreshEnabled] = useState(false)
  const [configType, setConfigType] = useState<'base' | 'custom'>()
  const detailQuery = useQuery({ queryKey: ['machine', 'detail'], queryFn: getMachineDetail })
  const usageQuery = useQuery({
    queryKey: ['machine', 'usage'],
    queryFn: getMachineUsage,
    refetchInterval: refreshEnabled ? 2_000 : false,
  })
  if (detailQuery.isLoading || usageQuery.isLoading) return <CenteredSpin />
  if (detailQuery.error || usageQuery.error) return <Alert variant="danger">{(detailQuery.error ?? usageQuery.error)?.message}</Alert>

  const detail = detailQuery.data
  const usage = usageQuery.data
  if (!detail || !usage) return null

  return (
    <Stack gap={4} className="w-100">
      <div className="d-flex justify-content-end">
        <Stack direction="horizontal" gap={3} className="align-items-center flex-wrap">
          <Button variant="outline-secondary" onClick={() => setConfigType('base')}>查看标准配置</Button>
          <Button variant="danger" onClick={() => setConfigType('custom')}>编辑个性化配置</Button>
          <span>自动刷新</span>
          <Form.Check type="switch" checked={refreshEnabled} onChange={event => setRefreshEnabled(event.target.checked)} />
        </Stack>
      </div>
      <Card>
        <Card.Header>服务器信息</Card.Header>
        <Card.Body>
          <InfoGrid items={[
            { label: '服务器名称', value: detail.base.machineName },
            { label: '服务器 IP', value: detail.base.machineIp },
            { label: '操作系统', value: detail.base.osName },
            { label: '系统架构', value: detail.base.osArch },
          ]} />
        </Card.Body>
      </Card>
      <Row className="g-3">
        <Col lg={6}>
          <Card className="h-100">
            <Card.Header>CPU</Card.Header>
            <Card.Body>
              <p className="mb-2">核心数：{detail.cpuNum}</p>
              <ProgressBar now={usage.loadRatio} animated striped />
            </Card.Body>
          </Card>
        </Col>
        <Col lg={6}>
          <Card className="h-100">
            <Card.Header>内存</Card.Header>
            <Card.Body>
              <p className="mb-2">总内存：{formatGb(detail.totalMemory)}</p>
              <ProgressBar now={usage.useRatio} animated striped />
            </Card.Body>
          </Card>
        </Col>
      </Row>
      <Card>
        <Card.Header>磁盘信息</Card.Header>
        <Card.Body>
          <DataTable<MachineDetail['disk'][number]>
            dataSource={detail.disk}
            pagination={false}
            rowKey="dirName"
            columns={[
              { title: '盘符路径', dataIndex: 'dirName' },
              { title: '总大小', dataIndex: 'total', render: value => formatGb(Number(value)) },
              { title: '可用大小', dataIndex: 'free', render: value => formatGb(Number(value)) },
              { title: '已用大小', dataIndex: 'used', render: value => formatGb(Number(value)) },
              { title: '已用百分比', dataIndex: 'useRatio', render: value => `${value}%` },
            ]}
          />
        </Card.Body>
      </Card>
      {configType && <AppConfigModal type={configType} onClose={() => setConfigType(undefined)} />}
    </Stack>
  )
}
