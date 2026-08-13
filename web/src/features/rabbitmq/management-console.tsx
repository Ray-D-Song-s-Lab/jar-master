import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Badge, Button, Stack, Tab, Tabs } from 'react-bootstrap'
import { SingleSelect } from '../shared/multi-select.tsx'
import { listVhosts } from './api.ts'
import type { RabbitmqStatus } from './api.ts'
import { BindingsTab } from './bindings-tab.tsx'
import { ExchangesTab } from './exchanges-tab.tsx'
import { OverviewTab } from './overview-tab.tsx'
import { QueuesTab } from './queues-tab.tsx'

export function ManagementConsole({ status }: { status: RabbitmqStatus }) {
  const queryClient = useQueryClient()
  const [vhost, setVhost] = useState(status.vhost || '/')
  const [tab, setTab] = useState('overview')

  const vhostsQuery = useQuery({ queryKey: ['rabbitmq-vhosts'], queryFn: listVhosts })
  const vhostOptions = (vhostsQuery.data?.rows ?? []).map(item => ({
    value: item.name,
    label: item.name === '/' ? '/ （默认）' : item.name,
  }))

  const refreshAll = () => {
    queryClient.invalidateQueries({ queryKey: ['rabbitmq-overview'] })
    queryClient.invalidateQueries({ queryKey: ['rabbitmq-vhosts'] })
    queryClient.invalidateQueries({ queryKey: ['rabbitmq-queues', vhost] })
    queryClient.invalidateQueries({ queryKey: ['rabbitmq-exchanges', vhost] })
    queryClient.invalidateQueries({ queryKey: ['rabbitmq-bindings', vhost] })
  }

  return (
    <div className="d-flex flex-column gap-3">
      <Stack direction="horizontal" gap={3} className="flex-wrap">
        <Stack direction="horizontal" gap={2}>
          <span className="text-secondary">虚拟主机</span>
          <SingleSelect
            style={{ width: 220 }}
            value={vhost}
            options={vhostOptions.length > 0 ? vhostOptions : [{ value: vhost, label: vhost }]}
            onChange={setVhost}
          />
        </Stack>
        <Button variant="outline-secondary" onClick={refreshAll}>刷新</Button>
        <Stack direction="horizontal" gap={2} className="ms-auto small text-secondary">
          <span>{status.host}:{status.port}</span>
          <span>管理端口 {status.managementPort}</span>
          <span>用户 {status.user}</span>
          <Badge bg="success">已连接</Badge>
          {status.delayedPluginEnabled
            ? <Badge bg="primary">延时插件已启用</Badge>
            : <Badge bg="secondary">延时插件未启用</Badge>}
        </Stack>
      </Stack>

      <Tabs activeKey={tab} onSelect={key => setTab(key ?? 'overview')} mountOnEnter unmountOnExit>
        <Tab eventKey="overview" title="概览" className="pt-3">
          <OverviewTab />
        </Tab>
        <Tab eventKey="queues" title="队列" className="pt-3">
          <QueuesTab vhost={vhost} />
        </Tab>
        <Tab eventKey="exchanges" title="交换机" className="pt-3">
          <ExchangesTab vhost={vhost} />
        </Tab>
        <Tab eventKey="bindings" title="绑定" className="pt-3">
          <BindingsTab vhost={vhost} />
        </Tab>
      </Tabs>
    </div>
  )
}
