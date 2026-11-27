export interface ConsoleMenuItem {
  tag: string
  name: string
  path: string
  icon: string
}

export interface ConsoleMenuGroup {
  id: string
  label: string
  items: ConsoleMenuItem[]
}

export const CONSOLE_MENU_GROUPS: ConsoleMenuGroup[] = [
  {
    id: 'overview',
    label: '监控概览',
    items: [
      { tag: 'Machine', name: '服务器监控', path: '/console/machine', icon: 'bi-speedometer2' },
    ],
  },
  {
    id: 'deploy',
    label: '应用部署',
    items: [
      { tag: 'JarMaster', name: 'Jar包部署', path: '/console/projects', icon: 'bi-cup-hot' },
      { tag: 'WarManage', name: 'War包部署', path: '/console/wars', icon: 'bi-archive' },
      { tag: 'NativeService', name: '二进制部署', path: '/console/native-services', icon: 'bi-cpu' },
      { tag: 'StaticDepoly', name: '静态部署', path: '/console/static', icon: 'bi-folder2-open' },
    ],
  },
  {
    id: 'middleware',
    label: '中间件与数据',
    items: [
      { tag: 'Redis', name: 'Redis管理', path: '/console/redis', icon: 'bi-lightning-charge' },
      { tag: 'RabbitMQ', name: 'RabbitMQ', path: '/console/rabbitmq', icon: 'bi-diagram-3' },
      { tag: 'MySQL', name: 'MySQL', path: '/console/mysql', icon: 'bi-database' },
      { tag: 'PostgreSQL', name: 'PostgreSQL', path: '/console/postgres', icon: 'bi-database-fill' },
      { tag: 'Nginx', name: 'Nginx管理', path: '/console/nginx', icon: 'bi-hdd-network' },
    ],
  },
  {
    id: 'ops',
    label: '主机运维',
    items: [
      { tag: 'File', name: '文件管理', path: '/console/files', icon: 'bi-file-earmark-code' },
      { tag: 'DynamicProxy', name: '动态代理', path: '/console/proxies', icon: 'bi-shuffle' },
      { tag: 'FireWall', name: '防火墙管理', path: '/console/firewall', icon: 'bi-shield-check' },
      { tag: 'Service', name: '服务管理', path: '/console/services', icon: 'bi-gear' },
      { tag: 'WebSSH', name: 'SSH终端', path: '/console/ssh', icon: 'bi-terminal' },
    ],
  },
  {
    id: 'settings',
    label: '系统工具',
    items: [
      { tag: 'Groups', name: '分类管理', path: '/console/groups', icon: 'bi-tags' },
      { tag: 'Manage', name: '导入导出', path: '/console/manage', icon: 'bi-arrow-left-right' },
    ],
  },
]

export const CONSOLE_MENU_ITEMS: ConsoleMenuItem[] = CONSOLE_MENU_GROUPS
  .filter(group => group.id !== 'settings')
  .flatMap(group => group.items)

export const EXTRA_CONSOLE_MENU_ITEMS: ConsoleMenuItem[] = CONSOLE_MENU_GROUPS
  .filter(group => group.id === 'settings')
  .flatMap(group => group.items)

export function getConsoleMenuItems() {
  return CONSOLE_MENU_GROUPS.flatMap(group => group.items)
}

export function findMenuItemByPath(path: string, menuItems: ConsoleMenuItem[]) {
  return menuItems.find(item => item.path === path)
}
