import { useState } from 'react'
import { Button, Dropdown, Modal } from 'react-bootstrap'
import { CommandModal } from '../commands/command-modal.tsx'
import { ConfigModal } from '../configs/config-modal.tsx'
import { ProjectFileModal } from '../project-files/project-file-modal.tsx'
import { ProjectInfoModal } from '../projects/project-info-modal.tsx'
import { VersionModal } from '../versions/version-modal.tsx'

export interface ManageableDeployment {
  projectID: string
  projectName: string
  projectStatus: string
  commandCount: number
  configFileCount: number
}

export function DeploymentManageMenu({
  project,
  infoKind = 'jar',
  deleting,
  onEdit,
  onDelete,
}: {
  project: ManageableDeployment
  infoKind?: 'jar' | 'war'
  deleting: boolean
  onEdit: () => void
  onDelete: () => void
}) {
  const [commandsOpen, setCommandsOpen] = useState(false)
  const [configsOpen, setConfigsOpen] = useState(false)
  const [versionsOpen, setVersionsOpen] = useState(false)
  const [filesOpen, setFilesOpen] = useState(false)
  const [infoOpen, setInfoOpen] = useState(false)
  const [confirmDeleteOpen, setConfirmDeleteOpen] = useState(false)

  const transitional = project.projectStatus === '启动中' || project.projectStatus === '停止中'
  const canEditOrDelete = !transitional && (project.projectStatus === '未上传' || project.projectStatus === '未安装')
  const canModifyInfo = !transitional && !['未上传', '未安装'].includes(project.projectStatus)
  const canManageVersions = project.projectStatus === '未安装' || project.projectStatus === '已停止'

  return (
    <>
      <Dropdown align="end">
        <Dropdown.Toggle size="sm" variant="outline-secondary">
          管理
        </Dropdown.Toggle>
        <Dropdown.Menu popperConfig={{ strategy: 'fixed' }}>
          <Dropdown.Item onClick={() => setCommandsOpen(true)}>项目脚本（{project.commandCount}）</Dropdown.Item>
          <Dropdown.Item onClick={() => setConfigsOpen(true)}>配置文件（{project.configFileCount}）</Dropdown.Item>
          <Dropdown.Item onClick={() => setFilesOpen(true)}>项目文件</Dropdown.Item>
          {canManageVersions && (
            <Dropdown.Item onClick={() => setVersionsOpen(true)}>版本管理</Dropdown.Item>
          )}
          {(canEditOrDelete || canModifyInfo) && <Dropdown.Divider />}
          {canEditOrDelete && (
            <>
              <Dropdown.Item onClick={onEdit}>编辑配置</Dropdown.Item>
              <Dropdown.Item className="text-danger" disabled={deleting} onClick={() => setConfirmDeleteOpen(true)}>
                删除项目
              </Dropdown.Item>
            </>
          )}
          {canModifyInfo && (
            <Dropdown.Item onClick={() => setInfoOpen(true)}>修改信息</Dropdown.Item>
          )}
        </Dropdown.Menu>
      </Dropdown>
      {commandsOpen && <CommandModal projectID={project.projectID} onClose={() => setCommandsOpen(false)} />}
      {configsOpen && <ConfigModal projectID={project.projectID} onClose={() => setConfigsOpen(false)} />}
      {versionsOpen && <VersionModal projectID={project.projectID} onClose={() => setVersionsOpen(false)} />}
      {filesOpen && <ProjectFileModal projectID={project.projectID} onClose={() => setFilesOpen(false)} />}
      {infoOpen && <ProjectInfoModal kind={infoKind} projectID={project.projectID} onClose={() => setInfoOpen(false)} />}
      <Modal show={confirmDeleteOpen} onHide={() => setConfirmDeleteOpen(false)} centered size="sm">
        <Modal.Body>确认删除项目「{project.projectName}」？</Modal.Body>
        <Modal.Footer>
          <Button variant="secondary" size="sm" onClick={() => setConfirmDeleteOpen(false)}>取消</Button>
          <Button
            variant="danger"
            size="sm"
            disabled={deleting}
            onClick={() => {
              setConfirmDeleteOpen(false)
              onDelete()
            }}
          >
            删除
          </Button>
        </Modal.Footer>
      </Modal>
    </>
  )
}
