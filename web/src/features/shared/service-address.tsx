import { useQuery } from '@tanstack/react-query'
import { getMachineDetail } from '../machine/api.ts'

export function ServiceAddressLink({ port }: { port: string }) {
  const machineQuery = useQuery({ queryKey: ['machine', 'detail'], queryFn: getMachineDetail })
  if (!port) return <span>-</span>
  const ip = machineQuery.data?.base.machineIp
  if (!ip) return <span>{port}</span>
  const href = `http://${ip}:${port}`
  return <a href={href} target="_blank" rel="noreferrer">{ip}:{port}</a>
}
