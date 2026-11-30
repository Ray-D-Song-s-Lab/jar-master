import { useQuery } from '@tanstack/react-query'
import * as echarts from 'echarts/core'
import { LineChart } from 'echarts/charts'
import { DataZoomComponent, GridComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import { useEffect, useId, useMemo, useRef, useState } from 'react'
import { Alert, Button, ButtonGroup, Col, Modal, Row } from 'react-bootstrap'
import { CenteredSpin } from './centered-spin.tsx'
import { formatCpuPercent, formatMemoryBytes } from './format-metrics.ts'
import {
  getServiceMetricsHistory,
  type MetricPoint,
  type MetricPreview,
  type MetricRange,
  type ServiceMetricType,
} from './metrics-api.ts'

echarts.use([LineChart, GridComponent, TooltipComponent, DataZoomComponent, CanvasRenderer])

function MiniSparkline({
  values,
  color,
  width = 58,
  height = 18,
  running,
}: {
  values: number[]
  color: string
  width?: number | string
  height?: number
  running: boolean
}) {
  const gradId = useId().replace(/:/g, '')
  const viewW = 64
  const viewH = height

  if (!running || values.length < 2) {
    return (
      <svg
        width={width}
        height={viewH}
        viewBox={`0 0 ${viewW} ${viewH}`}
        preserveAspectRatio="none"
        aria-hidden="true"
        style={{ display: 'block', flexShrink: 0 }}
      >
        <line
          x1={0}
          y1={viewH - 3}
          x2={viewW}
          y2={viewH - 3}
          stroke="#cbd5e1"
          strokeWidth={1.2}
          strokeDasharray="2 2"
        />
      </svg>
    )
  }

  const maxVal = Math.max(...values, 1)
  const minVal = Math.min(...values, 0)
  const span = Math.max(maxVal - minVal, 1e-3)
  const padTop = 2
  const padBottom = 2
  const usableH = Math.max(4, viewH - padTop - padBottom)
  const points = values.map((v, idx) => {
    const x = (idx / (values.length - 1)) * viewW
    const y = padTop + usableH - ((v - minVal) / span) * usableH
    return [x, y] as const
  })
  const linePath = points.map(([x, y], idx) => `${idx === 0 ? 'M' : 'L'}${x.toFixed(1)},${y.toFixed(1)}`).join(' ')
  const areaPath = `${linePath} L${viewW},${viewH} L0,${viewH} Z`

  return (
    <svg
      width={width}
      height={viewH}
      viewBox={`0 0 ${viewW} ${viewH}`}
      preserveAspectRatio="none"
      aria-hidden="true"
      style={{ display: 'block', flexShrink: 0 }}
    >
      <defs>
        <linearGradient id={gradId} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor={color} stopOpacity="0.25" />
          <stop offset="100%" stopColor={color} stopOpacity="0.02" />
        </linearGradient>
      </defs>
      <path d={areaPath} fill={`url(#${gradId})`} />
      <path d={linePath} fill="none" stroke={color} strokeWidth={1.5} strokeLinejoin="round" strokeLinecap="round" />
    </svg>
  )
}

export function ServiceMetricCell({
  kind,
  running,
  value,
  previews,
  onClick,
}: {
  kind: 'cpu' | 'memory'
  running: boolean
  value?: number
  previews?: MetricPreview[]
  onClick: () => void
}) {
  const color = kind === 'cpu' ? '#2563eb' : '#059669'
  const text = running
    ? (kind === 'cpu' ? formatCpuPercent(value) : formatMemoryBytes(value))
    : '-'
  const series = (previews ?? []).map(p => (kind === 'cpu' ? p.cpuPercent : p.memBytes))

  return (
    <button
      type="button"
      className="jm-metric-trigger"
      title="点击查看近 3 天资源趋势"
      onClick={onClick}
    >
      <span className="jm-mono tabular-nums fw-medium text-nowrap" style={{ fontSize: '0.75rem' }}>
        {text}
      </span>
      <MiniSparkline values={series} color={color} width={48} height={18} running={running} />
    </button>
  )
}

export function CardTelemetryStrip({
  running,
  cpuPercent,
  memoryBytes,
  previews,
  extraMemLabel,
  onOpenChart,
}: {
  running: boolean
  cpuPercent?: number
  memoryBytes?: number
  previews?: MetricPreview[]
  extraMemLabel?: string
  onOpenChart: () => void
}) {
  const cpuSeries = (previews ?? []).map(p => p.cpuPercent)
  const memSeries = (previews ?? []).map(p => p.memBytes)

  return (
    <div className="jm-telemetry-strip">
      <button
        type="button"
        className="jm-telemetry-item"
        title="点击查看 CPU 与内存 3 天趋势"
        onClick={onOpenChart}
      >
        <div className="d-flex align-items-center justify-content-between gap-1 w-100">
          <span className="text-secondary" style={{ fontSize: '0.7rem' }}>CPU</span>
          <span className="jm-mono tabular-nums fw-semibold" style={{ fontSize: '0.75rem', color: running ? '#1d4ed8' : '#64748b' }}>
            {running ? formatCpuPercent(cpuPercent) : '-'}
          </span>
        </div>
        <MiniSparkline values={cpuSeries} color="#2563eb" width="100%" height={20} running={running} />
      </button>
      <button
        type="button"
        className="jm-telemetry-item"
        title="点击查看 CPU 与内存 3 天趋势"
        onClick={onOpenChart}
      >
        <div className="d-flex align-items-center justify-content-between gap-1 w-100">
          <span className="text-secondary" style={{ fontSize: '0.7rem' }}>
            内存{extraMemLabel ? ` (${extraMemLabel})` : ''}
          </span>
          <span className="jm-mono tabular-nums fw-semibold" style={{ fontSize: '0.75rem', color: running ? '#047857' : '#64748b' }}>
            {running ? formatMemoryBytes(memoryBytes) : '-'}
          </span>
        </div>
        <MiniSparkline values={memSeries} color="#059669" width="100%" height={20} running={running} />
      </button>
    </div>
  )
}

const rangeLabels: { value: MetricRange; label: string }[] = [
  { value: '1h', label: '最近 1 小时' },
  { value: '6h', label: '最近 6 小时' },
  { value: '24h', label: '最近 24 小时' },
  { value: '72h', label: '最近 3 天' },
]

function formatTimeAxis(tsSec: number, range: MetricRange) {
  const date = new Date(tsSec * 1000)
  const pad = (n: number) => String(n).padStart(2, '0')
  if (range === '1h' || range === '6h') {
    return `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
  }
  return `${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

function formatFullTime(tsSec: number) {
  const date = new Date(tsSec * 1000)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
}

function EChartPanel({
  title,
  points,
  range,
  mode,
}: {
  title: string
  points: MetricPoint[]
  range: MetricRange
  mode: 'cpu' | 'memory'
}) {
  const containerRef = useRef<HTMLDivElement>(null)
  const chartRef = useRef<echarts.ECharts | null>(null)
  const hasPoints = points.length > 0

  useEffect(() => {
    const el = containerRef.current
    if (!el) return
    const instance = echarts.init(el)
    chartRef.current = instance
    const observer = new ResizeObserver(() => {
      instance.resize()
    })
    observer.observe(el)
    return () => {
      observer.disconnect()
      instance.dispose()
      chartRef.current = null
    }
  }, [hasPoints])

  useEffect(() => {
    const instance = chartRef.current
    if (!instance) return
    const isCpu = mode === 'cpu'
    const primaryColor = isCpu ? '#2563eb' : '#059669'
    const peakColor = isCpu ? '#93c5fd' : '#6ee7b7'
    const xData = points.map(p => formatTimeAxis(p.ts, range))
    const avgData = points.map(p => (isCpu ? p.cpuAvg : Number((p.memAvg / (1024 * 1024)).toFixed(2))))
    const maxData = points.map(p => (isCpu ? p.cpuMax : Number((p.memMax / (1024 * 1024)).toFixed(2))))

    instance.setOption({
      animationDuration: 220,
      grid: { top: 28, right: 16, bottom: 24, left: 54 },
      tooltip: {
        trigger: 'axis',
        backgroundColor: 'rgba(15, 23, 42, 0.92)',
        borderWidth: 0,
        textStyle: { color: '#f8fafc', fontSize: 12 },
        formatter: (params: unknown) => {
          const items = Array.isArray(params) ? params as { dataIndex: number }[] : []
          const idx = items[0]?.dataIndex ?? 0
          const point = points[idx]
          if (!point) return ''
          if (isCpu) {
            return `<div style="font-family:var(--jm-font-mono)">${formatFullTime(point.ts)}</div>` +
              `<div>均值: <b>${point.cpuAvg.toFixed(2)}%</b></div>` +
              `<div>峰值: <b>${point.cpuMax.toFixed(2)}%</b></div>`
          }
          return `<div style="font-family:var(--jm-font-mono)">${formatFullTime(point.ts)}</div>` +
            `<div>均值: <b>${formatMemoryBytes(point.memAvg)}</b></div>` +
            `<div>峰值: <b>${formatMemoryBytes(point.memMax)}</b></div>`
        },
      },
      dataZoom: [{ type: 'inside', xAxisIndex: 0 }],
      xAxis: {
        type: 'category',
        boundaryGap: false,
        data: xData,
        axisLine: { lineStyle: { color: '#cbd5e1' } },
        axisLabel: { color: '#64748b', fontSize: 11 },
      },
      yAxis: {
        type: 'value',
        min: 0,
        splitLine: { lineStyle: { color: '#f1f5f9' } },
        axisLabel: {
          color: '#64748b',
          fontSize: 11,
          formatter: (val: number) => (isCpu ? `${val}%` : `${val >= 1024 ? (val / 1024).toFixed(1) + 'G' : val + 'M'}`),
        },
      },
      series: [
        {
          name: '均值',
          type: 'line',
          showSymbol: false,
          smooth: 0.2,
          data: avgData,
          lineStyle: { width: 2, color: primaryColor },
          areaStyle: {
            color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
              { offset: 0, color: isCpu ? 'rgba(37, 99, 235, 0.22)' : 'rgba(5, 150, 105, 0.22)' },
              { offset: 1, color: isCpu ? 'rgba(37, 99, 235, 0.02)' : 'rgba(5, 150, 105, 0.02)' },
            ]),
          },
        },
        {
          name: '峰值',
          type: 'line',
          showSymbol: false,
          smooth: 0.2,
          data: maxData,
          lineStyle: { width: 1.2, type: 'dashed', color: peakColor },
        },
      ],
    }, true)
  }, [mode, points, range])

  return (
    <div className="border rounded p-2 bg-white">
      <div className="d-flex align-items-center justify-content-between px-1 mb-1">
        <span className="fw-semibold" style={{ fontSize: '0.8rem' }}>{title}</span>
        <span className="text-secondary" style={{ fontSize: '0.72rem' }}>实线：均值 · 虚线：峰值（滚轮可缩放）</span>
      </div>
      {!hasPoints ? (
        <div className="d-flex align-items-center justify-content-center text-secondary" style={{ height: 190 }}>
          该时间段暂无采集记录
        </div>
      ) : (
        <div ref={containerRef} style={{ width: '100%', height: 190 }} />
      )}
    </div>
  )
}

export function ServiceMetricsModal({
  serviceType,
  serviceId,
  serviceName,
  onClose,
}: {
  serviceType: ServiceMetricType
  serviceId: string
  serviceName: string
  onClose: () => void
}) {
  const [range, setRange] = useState<MetricRange>('1h')
  const historyQuery = useQuery({
    queryKey: ['service-metrics-history', serviceType, serviceId, range],
    queryFn: () => getServiceMetricsHistory(serviceType, serviceId, range),
    refetchInterval: range === '1h' ? 10_000 : false,
  })

  const stats = useMemo(() => {
    const points = historyQuery.data?.points ?? []
    if (points.length === 0) {
      return { avgCpu: 0, peakCpu: 0, avgMem: 0, peakMem: 0 }
    }
    let cpuSum = 0
    let peakCpu = 0
    let memSum = 0
    let peakMem = 0
    for (const p of points) {
      cpuSum += p.cpuAvg
      if (p.cpuMax > peakCpu) peakCpu = p.cpuMax
      memSum += p.memAvg
      if (p.memMax > peakMem) peakMem = p.memMax
    }
    return {
      avgCpu: cpuSum / points.length,
      peakCpu,
      avgMem: memSum / points.length,
      peakMem,
    }
  }, [historyQuery.data?.points])

  const latest = historyQuery.data?.latest
  const points = historyQuery.data?.points ?? []

  return (
    <Modal show onHide={onClose} size="lg">
      <Modal.Header closeButton>
        <Modal.Title>资源监控趋势 · {serviceName}</Modal.Title>
      </Modal.Header>
      <Modal.Body className="d-flex flex-column gap-2">
        <div className="d-flex flex-wrap align-items-center justify-content-between gap-2">
          <ButtonGroup size="sm">
            {rangeLabels.map(item => (
              <Button
                key={item.value}
                variant={range === item.value ? 'primary' : 'outline-secondary'}
                onClick={() => setRange(item.value)}
              >
                {item.label}
              </Button>
            ))}
          </ButtonGroup>
          <span className="text-secondary" style={{ fontSize: '0.72rem' }}>
            每 10 秒采集一次 · 自动保留近 3 天
          </span>
        </div>

        <Row className="g-2">
          <Col xs={6} sm={3}>
            <div className="border rounded px-2 py-1 bg-light">
              <div className="text-secondary" style={{ fontSize: '0.7rem' }}>当前 CPU</div>
              <div className="jm-mono tabular-nums fw-semibold text-primary">
                {latest ? formatCpuPercent(latest.cpuPercent) : '-'}
              </div>
            </div>
          </Col>
          <Col xs={6} sm={3}>
            <div className="border rounded px-2 py-1 bg-light">
              <div className="text-secondary" style={{ fontSize: '0.7rem' }}>区间均值 / 峰值 CPU</div>
              <div className="jm-mono tabular-nums fw-semibold">
                {points.length > 0 ? `${stats.avgCpu.toFixed(1)}% / ${stats.peakCpu.toFixed(1)}%` : '-'}
              </div>
            </div>
          </Col>
          <Col xs={6} sm={3}>
            <div className="border rounded px-2 py-1 bg-light">
              <div className="text-secondary" style={{ fontSize: '0.7rem' }}>当前内存</div>
              <div className="jm-mono tabular-nums fw-semibold text-success">
                {latest ? formatMemoryBytes(latest.memBytes) : '-'}
              </div>
            </div>
          </Col>
          <Col xs={6} sm={3}>
            <div className="border rounded px-2 py-1 bg-light">
              <div className="text-secondary" style={{ fontSize: '0.7rem' }}>区间均值 / 峰值内存</div>
              <div className="jm-mono tabular-nums fw-semibold">
                {points.length > 0 ? `${formatMemoryBytes(stats.avgMem)} / ${formatMemoryBytes(stats.peakMem)}` : '-'}
              </div>
            </div>
          </Col>
        </Row>

        {historyQuery.isLoading ? (
          <CenteredSpin variant="modal" />
        ) : historyQuery.error ? (
          <Alert variant="danger" className="mb-0">{historyQuery.error.message}</Alert>
        ) : (
          <>
            <EChartPanel title="CPU 占用率 (%)" points={points} range={range} mode="cpu" />
            <EChartPanel title="物理内存占用 (RSS)" points={points} range={range} mode="memory" />
          </>
        )}
      </Modal.Body>
    </Modal>
  )
}
