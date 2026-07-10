import { Spin } from 'antd'
import type { SpinProps } from 'antd'

const wrapperClass = {
  page: 'flex h-full min-h-48 items-center justify-center',
  section: 'flex w-full min-h-64 items-center justify-center',
  modal: 'flex min-h-[40vh] items-center justify-center',
} as const

export function CenteredSpin({
  variant = 'page',
  size = 'large',
}: {
  variant?: keyof typeof wrapperClass
  size?: SpinProps['size']
}) {
  return (
    <div className={wrapperClass[variant]}>
      <Spin size={size} />
    </div>
  )
}