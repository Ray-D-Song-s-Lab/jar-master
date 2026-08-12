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

export function DataTable<T extends object>({
  dataSource = [],
  columns,
  rowKey,
  loading = false,
  pagination = false,
  rowSelection,
  size,
  locale,
}: DataTableProps<T>) {
  const rows = dataSource ?? []
  const totalPages = pagination
    ? Math.max(1, Math.ceil(pagination.total / pagination.pageSize))
    : 1

  const paginationItems = useMemo(() => {
    if (!pagination) return null
    return Array.from({ length: totalPages }, (_, index) => {
      const pageNumber = index + 1
      return (
        <Pagination.Item
          key={pageNumber}
          active={pageNumber === pagination.current}
          onClick={() => pagination.onChange(pageNumber)}
        >
          {pageNumber}
        </Pagination.Item>
      )
    })
  }, [pagination, totalPages])

  const allKeys = rows.map(record => resolveRowKey(record, rowKey))
  const allSelected = rowSelection && allKeys.length > 0 && allKeys.every(key => rowSelection.selectedRowKeys.includes(key))

  return (
    <div className="position-relative">
      {loading && (
        <div
          className="position-absolute top-0 start-0 w-100 h-100 d-flex align-items-center justify-content-center bg-white bg-opacity-75"
          style={{ zIndex: 1 }}
        >
          <Spinner animation="border" />
        </div>
      )}
      <Table responsive striped hover size={size}>
        <thead>
          <tr>
            {rowSelection && (
              <th style={{ width: 40 }}>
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
              <td colSpan={columns.length + (rowSelection ? 1 : 0)} className="text-center text-muted py-4">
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
      {pagination && totalPages > 1 && (
        <Pagination className="justify-content-end">{paginationItems}</Pagination>
      )}
    </div>
  )
}
