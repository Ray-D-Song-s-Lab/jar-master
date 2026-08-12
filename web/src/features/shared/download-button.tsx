import { Button, Spinner } from 'react-bootstrap'
import { useState } from 'react'
import { downloadFile, downloadUrl } from '../../api/client.ts'
import { isLocalDevice } from '../../api/device-target.ts'

interface DownloadButtonProps {
  path: string
  params: Record<string, string | number | undefined>
  filename: string
  loading?: boolean
  size?: 'sm'
  variant?: string
  className?: string
}

export function DownloadButton({
  path,
  params,
  filename,
  loading,
  size = 'sm',
  variant,
  className,
}: DownloadButtonProps) {
  const [downloading, setDownloading] = useState(false)

  if (isLocalDevice()) {
    return (
      <Button
        as="a"
        size={size}
        variant={variant ?? 'outline-primary'}
        className={className}
        href={downloadUrl(path, params)}
        target="_blank"
        disabled={loading}
      >
        下载
      </Button>
    )
  }

  return (
    <Button
      size={size}
      variant={variant ?? 'outline-primary'}
      className={className}
      disabled={loading || downloading}
      onClick={async () => {
        setDownloading(true)
        try {
          await downloadFile(path, params, filename)
        } finally {
          setDownloading(false)
        }
      }}
    >
      {(loading || downloading) && <Spinner animation="border" size="sm" className="me-1" />}
      下载
    </Button>
  )
}
