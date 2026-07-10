export class ApiError extends Error {
  readonly status: number | undefined
  readonly code: number | undefined

  constructor(
    message: string,
    status?: number,
    code?: number,
  ) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}
