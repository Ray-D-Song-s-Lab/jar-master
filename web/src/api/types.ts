export interface ApiResponse<T = Record<string, never>> {
  code: number
  msg: string
  data: T
}

export interface PageData<T> {
  rows: T[]
  total: number
}

export interface PageRequest {
  pageIndex: number
  pageSize: number
}
