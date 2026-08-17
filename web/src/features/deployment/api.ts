import { post, upload } from '../../api/client.ts'

export interface DeploymentInfo { preFilePath: string; status: string }
export interface BackupList { obj: string[]; backupcount: string }

export const deployAction = (action: 'install' | 'start' | 'stop' | 'uninstall' | 'replaceStart' | 'checkLock', projectID: string) => post<void>(`api/depoly/${action}`, { projectID })
export const getDeploymentInfo = (projectID: string) => post<DeploymentInfo>('api/depoly/getProjectInfo', { projectID })
export const getRunningLog = (projectID: string) => post<{ obj: string }>('api/depoly/getRunningLog', { projectID }).then(data => data.obj.replaceAll('</br>', '\n'))
export const getBackups = (projectID: string) => post<BackupList>('api/depoly/getBackUpList', { projectID })
export const recoverBackup = (projectID: string, backUpFileName: string) => post<void>('api/depoly/recoverBackUp', { projectID, backUpFileName })

async function uploadChunks(path: string, projectID: string, file: File, onProgress: (percent: number) => void) {
  const chunkSize = 5 * 1024 * 1024
  const chunkCount = Math.ceil(file.size / chunkSize)
  for (let index = 0; index < chunkCount; index += 1) {
    const formData = new FormData()
    formData.append('file', file.slice(index * chunkSize, Math.min((index + 1) * chunkSize, file.size)), file.name)
    formData.append('projectID', projectID)
    formData.append('chunkCount', String(chunkCount))
    formData.append('chunkIndex', String(index))
    await upload<void>(path, formData, percent => onProgress(Math.round((index + percent / 100) / chunkCount * 100)))
  }
}

export async function uploadDeployment(projectID: string, file: File, onProgress: (percent: number) => void) {
  await deployAction('checkLock', projectID)
  return uploadChunks('api/depoly/upload', projectID, file, onProgress)
}

export const uploadPreDeployment = (projectID: string, file: File, onProgress: (percent: number) => void) => uploadChunks('api/depoly/uploadpre', projectID, file, onProgress)
