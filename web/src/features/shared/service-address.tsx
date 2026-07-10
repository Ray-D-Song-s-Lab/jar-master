import { useQuery } from '@tanstack/react-query'
import { Typography } from 'antd'
import { getMachineDetail } from '../machine/api.ts'

export function ServiceAddressLink({ port }: { port: string }) {
  const machineQuery = useQuery({ queryKey: ['machine', 'detail'], queryFn: getMachineDetail })
  if (!port) return <Typography.Text>-</Typography.Text>
  const ip = machineQuery.data?.base.machineIp
  if (!ip) return <Typography.Text>{port}</Typography.Text>
  const href = `http://${ip}:${port}`
  return <Typography.Link href={href} target="_blank">{ip}:{port}</Typography.Link>
}