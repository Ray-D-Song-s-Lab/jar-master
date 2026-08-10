export class ApiError extends Error {
  readonly status: number | undefined
  readonly code: number | undefined
  readonly data: Record<string, unknown> | undefined

  constructor(
    message: string,
    status?: number,
    code?: number,
    data?: Record<string, unknown>,
  ) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.data = data
  }
}
