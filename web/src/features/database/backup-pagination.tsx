import { Pagination } from 'react-bootstrap'

interface BackupPaginationProps {
  current: number
  pageSize: number
  total: number
  onChange: (page: number) => void
}

export function BackupPagination({ current, pageSize, total, onChange }: BackupPaginationProps) {
  const totalPages = Math.max(1, Math.ceil(total / pageSize))
  if (totalPages <= 1) return null

  return (
    <div className="d-flex justify-content-between align-items-center mt-2">
      <span className="small text-secondary">共 {total} 条</span>
      <Pagination size="sm" className="mb-0">
        <Pagination.First disabled={current <= 1} onClick={() => onChange(1)} />
        <Pagination.Prev disabled={current <= 1} onClick={() => onChange(Math.max(1, current - 1))} />
        {Array.from({ length: totalPages }, (_, index) => index + 1).map(page => (
          <Pagination.Item key={page} active={page === current} onClick={() => onChange(page)}>
            {page}
          </Pagination.Item>
        ))}
        <Pagination.Next disabled={current >= totalPages} onClick={() => onChange(Math.min(totalPages, current + 1))} />
        <Pagination.Last disabled={current >= totalPages} onClick={() => onChange(totalPages)} />
      </Pagination>
    </div>
  )
}
