import { post, upload } from '../../api/client.ts'

export interface ProjectFile {
  fileName: string
  fileID: string
  checkDir: boolean
  createDate: string
  lastModifyDate: string
}

export const listProjectFiles = (projectID: string, prefix: string) => post<{ obj: ProjectFile[] }>('api/pfmanage/list', { projectID, prefix }).then(data => data.obj)
export const getProjectFile = (projectID: string, prefix: string, fileName: string) => post<{ obj: string }>('api/pfmanage/detail', { projectID, prefix, fileName }).then(data => data.obj)
export const deleteProjectFile = (projectID: string, prefix: string, fileName: string) => post<void>('api/pfmanage/delete', { projectID, prefix, fileName })
export const uploadProjectFile = (projectID: string, prefix: string, file: File, onProgress: (percent: number) => void) => {
  const form = new FormData()
  form.append('projectID', projectID)
  form.append('prefix', prefix)
  form.append('file', file)
  return upload<{ overwritten: boolean }>('api/pfmanage/upload', form, onProgress)
}
