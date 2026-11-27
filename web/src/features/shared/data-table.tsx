import { type ReactNode, useMemo } from 'react'
import { Form, Pagination, Spinner, Table } from 'react-bootstrap'

export interface Column<T> {
  title: string
  dataIndex?: keyof T & string
  width?: number | string
  align?: 'start' | 'center' | 'end'
  render?: (value: unknown, record: T, index: number) => ReactNode
}

interface DataTableProps<T extends object> {
  dataSource?: T[]
  columns: Column<T>[]
  rowKey: keyof T | ((record: T) => string)
  loading?: boolean
  pagination?: false | {
    current: number
    pageSize: number
    total: number
    onChange: (page: number) => void
  }
  rowSelection?: {
    selectedRowKeys: string[]
    onChange: (keys: string[]) => void
  }
  size?: 'sm'
  locale?: { emptyText?: string }
}

function resolveRowKey<T extends object>(record: T, rowKey: keyof T | ((record: T) => string)) {
  return typeof rowKey === 'function' ? rowKey(record) : String(record[rowKey])
}

function buildPageNumbers(current: number, totalPages: number): Array<number | 'ellipsis-left' | 'ellipsis-right'> {
  if (totalPages <= 7) {
    return Array.from({ length: totalPages }, (_, index) => index + 1)
  }
  const pages: Array<number | 'ellipsis-left' | 'ellipsis-right'> = [1]
  const start = Math.max(2, current - 1)
  const end = Math.min(totalPages - 1, current + 1)
  if (start > 2) pages.push('ellipsis-left')
  for (let page = start; page <= end; page++) pages.push(page)
  if (end < totalPages - 1) pages.push('ellipsis-right')
  pages.push(totalPages)
  return pages
}

export function DataTable<T extends object>({
  dataSource = [],
  columns,
  rowKey,
  loading = false,
  pagination = false,
  rowSelection,
  size = 'sm',
  locale,
}: DataTableProps<T>) {
  const rows = dataSource ?? []
  const totalPages = pagination
    ? Math.max(1, Math.ceil(pagination.total / pagination.pageSize))
    : 1

  const paginationItems = useMemo(() => {
    if (!pagination) return null
    const items = buildPageNumbers(pagination.current, totalPages)
    return (
      <>
        <Pagination.Prev
          disabled={pagination.current <= 1}
          onClick={() => pagination.onChange(pagination.current - 1)}
        />
        {items.map(item => (
          typeof item === 'number' ? (
            <Pagination.Item
              key={item}
              active={item === pagination.current}
              onClick={() => pagination.onChange(item)}
            >
              {item}
            </Pagination.Item>
          ) : (
            <Pagination.Ellipsis key={item} disabled />
          )
        ))}
        <Pagination.Next
          disabled={pagination.current >= totalPages}
          onClick={() => pagination.onChange(pagination.current + 1)}
        />
      </>
    )
  }, [pagination, totalPages])

  const allKeys = rows.map(record => resolveRowKey(record, rowKey))
  const allSelected = rowSelection && allKeys.length > 0 && allKeys.every(key => rowSelection.selectedRowKeys.includes(key))

  return (
    <div className="position-relative">
      {loading && (
        <div
          className="position-absolute top-0 start-0 w-100 h-100 d-flex align-items-center justify-content-center bg-body bg-opacity-75"
          style={{ zIndex: 1 }}
        >
          <Spinner animation="border" size="sm" />
        </div>
      )}
      <div className="border rounded jm-table-wrap">
        <Table responsive striped hover size={size}>
          <thead>
            <tr>
              {rowSelection && (
                <th style={{ width: 36 }}>
                  <Form.Check
                    type="checkbox"
                    checked={allSelected}
                    onChange={event => rowSelection.onChange(event.target.checked ? allKeys : [])}
                  />
                </th>
              )}
              {columns.map(column => (
                <th
                  key={column.title}
                  style={{ width: column.width, textAlign: column.align }}
                >
                  {column.title}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.length === 0 ? (
              <tr>
                <td colSpan={columns.length + (rowSelection ? 1 : 0)} className="text-center text-secondary py-4">
                  {locale?.emptyText ?? '暂无数据'}
                </td>
              </tr>
            ) : rows.map((record, index) => {
              const key = resolveRowKey(record, rowKey)
              return (
                <tr key={key}>
                  {rowSelection && (
                    <td>
                      <Form.Check
                        type="checkbox"
                        checked={rowSelection.selectedRowKeys.includes(key)}
                        onChange={event => {
                          const next = event.target.checked
                            ? [...rowSelection.selectedRowKeys, key]
                            : rowSelection.selectedRowKeys.filter(item => item !== key)
                          rowSelection.onChange(next)
                        }}
                      />
                    </td>
                  )}
                  {columns.map(column => {
                    const value = column.dataIndex ? record[column.dataIndex] : undefined
                    return (
                      <td key={column.title} style={{ textAlign: column.align }}>
                        {column.render ? column.render(value, record, index) : String(value ?? '')}
                      </td>
                    )
                  })}
                </tr>
              )
            })}
          </tbody>
        </Table>
      </div>
      {pagination && (pagination.total > 0 || totalPages > 1) && (
        <div className="d-flex align-items-center justify-content-between gap-2 pt-2 flex-wrap">
          <span className="text-secondary tabular-nums" style={{ fontSize: '0.75rem' }}>
            共 {pagination.total} 条 · 第 {pagination.current}/{totalPages} 页
          </span>
          {totalPages > 1 && <Pagination size="sm">{paginationItems}</Pagination>}
        </div>
      )}
    </div>
  )
}
