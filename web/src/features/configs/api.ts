import { downloadUrl, post, upload } from '../../api/client.ts'

export interface ConfigFile { fileName: string; fileID: string; createDate: string; lastModifyDate: string }

export interface ConfigList { obj: ConfigFile[]; fileExt: string }

export const listConfigFiles = (projectID: string) => post<ConfigList>('api/config/list', { projectID })
export const getConfigFile = (projectID: string, fileName: string) => post<{ obj: string }>('api/config/detail', { projectID, fileName }).then(data => data.obj)
export const saveConfigFile = (projectID: string, fileName: string, fileContent: string) => post<void>('api/config/update', { projectID, fileName, fileContent })
export const deleteConfigFile = (projectID: string, fileName: string) => post<void>('api/config/delete', { projectID, fileName })
export const uploadConfigFile = (projectID: string, file: File, onProgress: (percent: number) => void) => { const form = new FormData(); form.append('projectID', projectID); form.append('file', file); return upload<void>('api/config/upload', form, onProgress) }
export const configDownloadUrl = (projectID: string, fileName: string) => downloadUrl('api/config/download', { projectID, fileName })
