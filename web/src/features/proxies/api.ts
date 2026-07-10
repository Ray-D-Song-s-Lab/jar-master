import { post } from '../../api/client.ts'

export interface ProxyRule {
  proxyID: string
  proxyName: string
  proxyRoutePattern: string
  proxyTargetUrl: string
  proxyRemark: string
}

export interface ProxyPage { rows: ProxyRule[]; total: number }

export const listProxies = (proxyName: string, pageIndex: number, pageSize: number) => post<ProxyPage>('api/proxy/list', { proxyName, pageIndex, pageSize })
export const saveProxy = (proxy: ProxyRule) => post<void>(proxy.proxyID ? 'api/proxy/update' : 'api/proxy/insert', proxy)
export const deleteProxy = (proxyID: string) => post<void>('api/proxy/delete', { proxyID })
