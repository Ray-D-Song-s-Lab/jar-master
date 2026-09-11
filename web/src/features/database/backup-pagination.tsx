import { Form, Pagination } from 'react-bootstrap'

import { BACKUP_PAGE_SIZE_OPTIONS } from './backup-pagination-utils.ts'

interface BackupPaginationProps {
  current: number
  pageSize: number
  total: number
  onChange: (page: number) => void
  onPageSizeChange: (pageSize: number) => void
}

function getPageItems(current: number, totalPages: number) {
  if (totalPages <= 9) return Array.from({ length: totalPages }, (_, index) => index + 1)

  const pages = new Set([1, totalPages])
  const start = current <= 4 ? 2 : Math.max(2, current - 2)
  const end = current >= totalPages - 3 ? totalPages - 1 : Math.min(totalPages - 1, current + 2)
  for (let page = start; page <= end; page++) pages.add(page)
  if (current <= 4) for (let page = 2; page <= 5; page++) pages.add(page)
  if (current >= totalPages - 3) for (let page = totalPages - 4; page < totalPages; page++) pages.add(page)

  const items: Array<number | 'ellipsis'> = []
  let previous = 0
  for (const page of [...pages].sort((left, right) => left - right)) {
    if (page - previous > 1) items.push('ellipsis')
    items.push(page)
    previous = page
  }
  return items
}

export function BackupPagination({ current, pageSize, total, onChange, onPageSizeChange }: BackupPaginationProps) {
  const totalPages = Math.max(1, Math.ceil(total / pageSize))
  if (totalPages <= 1) return null
  const currentPage = Math.min(Math.max(1, current), totalPages)
  const pageItems = getPageItems(currentPage, totalPages)

  return (
    <div className="d-flex flex-wrap justify-content-between align-items-center gap-2 mt-2">
      <Form.Select
        size="sm"
        className="w-auto"
        value={pageSize}
        aria-label="每页条数"
        onChange={event => onPageSizeChange(Number(event.target.value))}
      >
        {BACKUP_PAGE_SIZE_OPTIONS.map(option => <option key={option} value={option}>{option}条/页</option>)}
      </Form.Select>
      <Pagination size="sm" className="mb-0">
        <Pagination.Prev disabled={currentPage <= 1} onClick={() => onChange(Math.max(1, currentPage - 1))} />
        {pageItems.map((item, index) => item === 'ellipsis'
          ? <Pagination.Ellipsis key={`ellipsis-${index}`} disabled />
          : <Pagination.Item key={item} active={item === currentPage} onClick={() => onChange(item)}>{item}</Pagination.Item>)}
        <Pagination.Next disabled={currentPage >= totalPages} onClick={() => onChange(Math.min(totalPages, currentPage + 1))} />
      </Pagination>
      <div className="d-flex align-items-center gap-1 small text-secondary">
        <span>跳至</span>
        <Form.Control
          size="sm"
          className="w-auto"
          style={{ width: '4rem' }}
          type="number"
          min={1}
          max={totalPages}
          placeholder=""
          aria-label="跳转页码"
          onKeyDown={event => {
            if (event.key !== 'Enter') return
            const page = Number(event.currentTarget.value)
            if (Number.isInteger(page) && page >= 1 && page <= totalPages) onChange(page)
            event.currentTarget.value = ''
          }}
        />
        <span>页</span>
      </div>
    </div>
  )
}
