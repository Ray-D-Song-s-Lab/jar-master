import { downloadUrl, post, upload } from '../../api/client.ts'

export interface SystemFile { fileName: string; fileID: string; checkDir: boolean; createDate: string; lastModifyDate: string; fileSize: number }
export const listSystemFiles = (prefix: string) => post<{ obj: SystemFile[] }>('api/system/file/list', { prefix }).then(data => data.obj)
export const getSystemFile = (prefix: string, fileName: string) => post<{ obj: string }>('api/system/file/detail', { prefix, fileName }).then(data => data.obj)
export const saveSystemFile = (prefix: string, fileName: string, fileContent: string) => post<void>('api/system/file/update', { prefix, fileName, fileContent })
export const addSystemFile = (prefix: string, fileName: string, type: 'file' | 'dir') => post<void>('api/system/file/add', { prefix, fileName, type })
export const renameSystemFile = (prefix: string, fileName: string, newfileName: string) => post<void>('api/system/file/rename', { prefix, fileName, newfileName })
export const deleteSystemFile = (prefix: string, fileName: string) => post<void>('api/system/file/delete', { prefix, fileName })
export const zipSystemFile = (prefix: string, fileName: string, zipGuid: string) => post<{ obj: string }>('api/system/file/zip', { prefix, fileName, zipGuid }).then(data => data.obj)
export const unzipSystemFile = (prefix: string, fileName: string) => post<void>('api/system/file/unzip', { prefix, fileName })
export const getZipProgress = (pguid: string) => post<{ obj: number }>('api/nginx/file/progress', { pguid }).then(data => data.obj)
export const systemDownloadUrl = (prefix: string, fileName: string) => downloadUrl('api/system/file/download', { prefix, fileName })
export const uploadSystemFile = (prefix: string, file: File, autounzip: boolean, onProgress: (percent: number) => void) => { const form = new FormData(); form.append('prefix', prefix); form.append('file', file); if (autounzip) form.append('autounzip', '1'); return upload<void>('api/system/file/upload', form, onProgress) }
