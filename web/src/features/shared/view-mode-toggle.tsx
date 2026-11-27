import { Button, ButtonGroup } from 'react-bootstrap'
import type { ViewMode } from './use-deploy-view-mode.ts'

export function ViewModeToggle({ value, onChange }: { value: ViewMode; onChange: (mode: ViewMode) => void }) {
  return (
    <ButtonGroup size="sm" aria-label="布局切换">
      <Button
        variant={value === 'table' ? 'primary' : 'outline-secondary'}
        title="列表视图"
        onClick={() => onChange('table')}
      >
        <i className="bi bi-list-ul me-1" />
        列表
      </Button>
      <Button
        variant={value === 'card' ? 'primary' : 'outline-secondary'}
        title="卡片视图"
        onClick={() => onChange('card')}
      >
        <i className="bi bi-grid me-1" />
        卡片
      </Button>
    </ButtonGroup>
  )
}
