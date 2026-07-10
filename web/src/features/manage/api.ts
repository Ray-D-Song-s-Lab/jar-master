import { downloadUrl, post, upload } from '../../api/client.ts'

export const exportProjects = (projectIDList: string, type: 'jar' | 'war') => post<{ fileid: string }>('api/manage/export', { projectIDList, type })
export const importProjects = (file: File, type: 'jar' | 'war', onProgress: (percent: number) => void) => { const form = new FormData(); form.append('file', file); form.append('type', type); return upload<void>('api/manage/import', form, onProgress) }
export const exportDownloadUrl = (fileid: string) => downloadUrl('api/manage/read', { fileid })
