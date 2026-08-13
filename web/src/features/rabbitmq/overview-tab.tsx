import { useQuery } from '@tanstack/react-query'
import { Alert, Badge, Card, Col, Row } from 'react-bootstrap'
import { CenteredSpin } from '../shared/centered-spin.tsx'
import { DataTable } from '../shared/data-table.tsx'
import { getRabbitmqOverview } from './api.ts'
import type { RabbitmqNode } from './api.ts'
import { formatBytes, formatRate, formatUptime } from './format.ts'

function StatCard({ title, value, hint }: { title: string; value: string | number; hint?: string }) {
  return (
    <Card className="h-100">
      <Card.Body>
        <div className="text-secondary small">{title}</div>
        <div className="fs-4 fw-semibold">{value}</div>
        {hint && <div className="text-secondary small">{hint}</div>}
      </Card.Body>
    </Card>
  )
}

function InfoRow({ label, value }: { label: string; value?: string }) {
  return (
    <div className="d-flex justify-content-between border-bottom py-2 small">
      <span className="text-secondary">{label}</span>
      <span className="text-truncate ms-3" title={value}>{value || '-'}</span>
    </div>
  )
}

export function OverviewTab() {
  const query = useQuery({
    queryKey: ['rabbitmq-overview'],
    queryFn: getRabbitmqOverview,
    refetchInterval: 15000,
  })

  if (query.isLoading) return <CenteredSpin variant="modal" />
  if (query.error) return <Alert variant="danger">{query.error.message}</Alert>

  const overview = query.data?.overview ?? {}
  const nodes = query.data?.nodes ?? []
  const queueTotals = overview.queue_totals ?? {}
  const objectTotals = overview.object_totals ?? {}
  const stats = overview.message_stats ?? {}

  return (
    <div className="d-flex flex-column gap-3">
      <Row className="g-3">
        <Col md={4}>
          <StatCard
            title="就绪消息"
            value={queueTotals.messages_ready ?? 0}
            hint={`发布速率 ${formatRate(stats.publish_details?.rate)}`}
          />
        </Col>
        <Col md={4}>
          <StatCard
            title="待确认消息"
            value={queueTotals.messages_unacknowledged ?? 0}
            hint={`确认速率 ${formatRate(stats.ack_details?.rate)}`}
          />
        </Col>
        <Col md={4}>
          <StatCard
            title="消息总数"
            value={queueTotals.messages ?? 0}
            hint={`投递速率 ${formatRate(stats.deliver_get_details?.rate)}`}
          />
        </Col>
      </Row>

      <Row className="g-3">
        <Col md={6}>
          <Card className="h-100">
            <Card.Header>服务信息</Card.Header>
            <Card.Body className="py-0">
              <InfoRow label="产品" value={overview.product_name ?? 'RabbitMQ'} />
              <InfoRow label="RabbitMQ 版本" value={overview.rabbitmq_version ?? overview.product_version} />
              <InfoRow label="Erlang 版本" value={overview.erlang_version} />
              <InfoRow label="管理插件版本" value={overview.management_version} />
              <InfoRow label="集群名称" value={overview.cluster_name} />
              <InfoRow label="当前节点" value={overview.node} />
            </Card.Body>
          </Card>
        </Col>
        <Col md={6}>
          <Card className="h-100">
            <Card.Header>对象统计</Card.Header>
            <Card.Body className="py-0">
              <InfoRow label="队列" value={String(objectTotals.queues ?? 0)} />
              <InfoRow label="交换机" value={String(objectTotals.exchanges ?? 0)} />
              <InfoRow label="连接" value={String(objectTotals.connections ?? 0)} />
              <InfoRow label="信道" value={String(objectTotals.channels ?? 0)} />
              <InfoRow label="消费者" value={String(objectTotals.consumers ?? 0)} />
            </Card.Body>
          </Card>
        </Col>
      </Row>

      <Card>
        <Card.Header>节点</Card.Header>
        <Card.Body className="p-0">
          <DataTable<RabbitmqNode>
            size="sm"
            dataSource={nodes}
            rowKey="name"
            locale={{ emptyText: '暂无节点信息' }}
            columns={[
              { title: '名称', dataIndex: 'name' },
              {
                title: '状态',
                width: 100,
                render: (_, node) => (
                  node.running === false
                    ? <Badge bg="danger">已停止</Badge>
                    : <Badge bg="success">运行中</Badge>
                ),
              },
              { title: '运行时长', width: 140, render: (_, node) => formatUptime(node.uptime) },
              {
                title: '内存',
                width: 160,
                render: (_, node) => `${formatBytes(node.mem_used)} / ${formatBytes(node.mem_limit)}`,
              },
              { title: '可用磁盘', width: 120, render: (_, node) => formatBytes(node.disk_free) },
              {
                title: '文件句柄',
                width: 140,
                render: (_, node) => `${node.fd_used ?? '-'} / ${node.fd_total ?? '-'}`,
              },
            ]}
          />
        </Card.Body>
      </Card>
    </div>
  )
}
