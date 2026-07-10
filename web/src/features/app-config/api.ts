import { post } from '../../api/client.ts'

export const getAppConfig = (type: 'base' | 'custom') => post<{ obj: string }>('api/app/config/detail', { type }).then(data => data.obj)
export const saveAppConfig = (type: 'custom', fileContent: string) => post<void>('api/app/config/update', { type, fileContent })