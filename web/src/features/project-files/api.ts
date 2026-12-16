import { post, upload } from '../../api/client.ts'

export interface ProjectFile {
  fileName: string
  fileID: string
  checkDir: boolean
  createDate: string
  lastModifyDate: string
}

export type ProjectFileScope = 'project' | 'native-service'

const endpointBase = (scope: ProjectFileScope) => (scope === 'native-service' ? 'api/native-services/files' : 'api/pfmanage')
const idField = (scope: ProjectFileScope) => (scope === 'native-service' ? 'id' : 'projectID')

export const projectFileDownloadPath = (scope: ProjectFileScope = 'project') => `${endpointBase(scope)}/download`

export const projectFileDownloadParams = (targetID: string, prefix: string, fileName: string, scope: ProjectFileScope = 'project') => ({
  [idField(scope)]: targetID,
  prefix,
  fileName,
})

export const listProjectFiles = (targetID: string, prefix: string, scope: ProjectFileScope = 'project') =>
  post<{ obj: ProjectFile[] }>(`${endpointBase(scope)}/list`, { [idField(scope)]: targetID, prefix }).then(data => data.obj)

export const getProjectFile = (targetID: string, prefix: string, fileName: string, scope: ProjectFileScope = 'project') =>
  post<{ obj: string }>(`${endpointBase(scope)}/detail`, { [idField(scope)]: targetID, prefix, fileName }).then(data => data.obj)

export const deleteProjectFile = (targetID: string, prefix: string, fileName: string, scope: ProjectFileScope = 'project') =>
  post<void>(`${endpointBase(scope)}/delete`, { [idField(scope)]: targetID, prefix, fileName })

export const uploadProjectFile = (
  targetID: string,
  prefix: string,
  file: File,
  onProgress: (percent: number) => void,
  scope: ProjectFileScope = 'project',
) => {
  const form = new FormData()
  form.append(idField(scope), targetID)
  form.append('prefix', prefix)
  form.append('file', file)
  return upload<{ overwritten: boolean }>(`${endpointBase(scope)}/upload`, form, onProgress)
}
