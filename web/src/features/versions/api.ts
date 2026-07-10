import { post } from '../../api/client.ts'

export interface DeploymentVersion { versionID: string; projectID: string; versionName: string; versionPath: string; forceKeep: string; versionRemark: string }

export const listVersions = (projectID: string) => post<{ obj: DeploymentVersion[] }>('api/depolyversion/list', { projectID }).then(data => data.obj)
export const getVersion = (versionID: string) => post<{ obj: DeploymentVersion }>('api/depolyversion/detail', { versionID }).then(data => data.obj)
export const saveVersion = (version: DeploymentVersion) => post<void>('api/depolyversion/update', version)
export const deleteVersion = (versionID: string) => post<void>('api/depolyversion/delete', { versionID })
export const recoverVersion = (versionID: string) => post<void>('api/depolyversion/recover', { versionID })
