import { post } from '../../api/client.ts'
import { runInstallStream } from '../shared/install-stream.ts'

/** 当前平台支持的自动安装方式。 */
export type NginxInstaller = 'chroot' | 'winsw' | 'none'

/** 页面实际在管理的实例：自动安装的，或运维手工指定目录的外部实例。 */
export type NginxMode = 'chroot' | 'winsw' | 'external' | 'none'

export interface NginxStatus {
  installer: NginxInstaller
  mode: NginxMode
  canInstall: boolean
  installed: boolean
  serviceActive: boolean
  serviceName: string
  target: string
  platform: string
  installPath: string
  confDir: string
  certsDir: string
  wwwDir: string
  logDir: string
  port: string
  /** dir 表示有 conf.d 多文件；single 表示只有外部实例的 nginx.conf。 */
  confMode: 'dir' | 'single'
  editable: boolean
  bundleVersion: string
  engineVersion: string
  nginxHome: string
  check: boolean
  defaultInstallPath: string
  defaultConfDir: string
  defaultCertsDir: string
  defaultWwwDir: string
  defaultLogDir: string
  defaultPort: string
}

export interface NginxConfFile {
  name: string
  size: number
  modified: string
}

export interface NginxInstallOptions {
  installPath: string
  confDir: string
  certsDir: string
  wwwDir: string
  logDir: string
  port: string
}

export interface NginxBundleOptions {
  installPath: string
  port: string
}

export type NginxServiceAction = 'start' | 'stop' | 'restart' | 'reload'

export const getNginxStatus = () => post<NginxStatus>('api/nginx/status')

export const saveNginxHome = (nginxHome: string) => post<void>('api/nginx/home/save', { nginxHome })

export const listNginxConf = () =>
  post<{ obj: NginxConfFile[]; confDir: string; confMode: 'dir' | 'single'; editable: boolean }>('api/nginx/conf/list')

export const getNginxConf = (name: string) =>
  post<{ obj: string }>('api/nginx/conf/detail', { name }).then(data => data.obj)

export const saveNginxConf = (name: string, fileContent: string, reload: boolean) =>
  post<{ output?: string }>('api/nginx/conf/save', { name, fileContent, reload: reload ? '1' : '' })

export const deleteNginxConf = (name: string) => post<void>('api/nginx/conf/delete', { name })

export const testNginxConf = () => post<{ output: string }>('api/nginx/conf/test')

export const controlNginxService = (action: NginxServiceAction) =>
  post<{ output: string }>('api/nginx/service', { action })

/** Windows 用官方 zip，几秒即可完成，走普通请求。 */
export const installNginx = (options: NginxBundleOptions) => post<{ output: string }>('api/nginx/install', options)

/** Linux 解包 chroot rootfs 需要一两分钟，走 SSE 推进度。 */
export const installNginxChroot = (options: NginxInstallOptions, onProgress: (line: string) => void) =>
  runInstallStream({
    path: 'api/nginx/install/stream',
    body: options,
    onProgress,
    pollStatus: async () => {
      const status = await getNginxStatus()
      return { available: status.installed, host: '', port: status.port, user: '' }
    },
  })
