import { post } from '../../api/client.ts'

export interface Command {
  commandID: string
  projectID: string
  commandName: string
  commandContent: string
}

export const listCommands = (projectID: string) => post<{ obj: Command[] }>('api/command/list', { projectID }).then(data => data.obj)
export const saveCommand = (command: Command) => post<void>(command.commandID ? 'api/command/update' : 'api/command/insert', command)
export const deleteCommand = (commandID: string) => post<void>('api/command/delete', { commandID })
export const executeCommand = (commandID: string) => post<{ obj: string }>('api/command/execute', { commandID }).then(data => data.obj.replaceAll('</br>', '\n'))
