import { post } from '../../api/client.ts'

export interface Group {
  groupID: string
  groupName: string
  sortNum: string
}

export const listGroups = () => post<{ obj: Group[] }>('api/group/list').then(data => data.obj)
export const saveGroup = (group: Group) => post<void>(group.groupID ? 'api/group/update' : 'api/group/insert', group)
export const deleteGroup = (groupID: string) => post<void>('api/group/delete', { groupID })
