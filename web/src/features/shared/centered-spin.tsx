import { Spinner } from 'react-bootstrap'

const wrapperClass = {
  page: 'd-flex h-100 min-vh-50 align-items-center justify-content-center',
  section: 'd-flex w-100 min-vh-50 align-items-center justify-content-center',
  modal: 'd-flex align-items-center justify-content-center',
} as const

export function CenteredSpin({
  variant = 'page',
  size,
}: {
  variant?: keyof typeof wrapperClass
  size?: 'sm'
}) {
  return (
    <div className={wrapperClass[variant]} style={variant === 'modal' ? { minHeight: '40vh' } : undefined}>
      <Spinner animation="border" size={size} />
    </div>
  )
}
