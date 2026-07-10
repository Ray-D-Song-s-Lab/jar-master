import { post } from '../../api/client.ts'

export interface FirewallRule {
  ruleID: string
  ruleName: string
  ruleProtocol: 'TCP' | 'UDP'
  rulePort: string
  ruleAction: 'allow' | 'deny'
}

export interface FirewallPage { rows: FirewallRule[]; total: number }

export const listFirewallRules = (ruleName: string, pageIndex: number, pageSize: number) => post<FirewallPage>('api/firewall/list', { ruleName, pageIndex, pageSize })
export const addFirewallRule = (rule: Omit<FirewallRule, 'ruleID'>) => post<void>('api/firewall/insert', rule)
export const deleteFirewallRule = (ruleID: string) => post<void>('api/firewall/delete', { ruleID })
