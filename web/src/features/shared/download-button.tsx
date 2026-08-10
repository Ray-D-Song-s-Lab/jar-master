import { Button } from 'antd'
import type { ButtonProps } from 'antd'
import { useState } from 'react'
import { downloadFile, downloadUrl } from '../../api/client.ts'
import { isLocalDevice } from '../../api/device-target.ts'

interface DownloadButtonProps extends Omit<ButtonProps, 'href' | 'onClick'> {
  path: string
  params: Record<string, string | number | undefined>
  filename: string
}

export function DownloadButton({ path, params, filename, loading, ...props }: DownloadButtonProps) {
  const [downloading, setDownloading] = useState(false)

  if (isLocalDevice()) {
    return (
      <Button
        size="small"
        href={downloadUrl(path, params)}
        target="_blank"
        loading={loading}
        {...props}
      >
        下载
      </Button>
    )
  }

  return (
    <Button
      size="small"
      loading={loading || downloading}
      onClick={async () => {
        setDownloading(true)
        try {
          await downloadFile(path, params, filename)
        } finally {
          setDownloading(false)
        }
      }}
      {...props}
    >
      下载
    </Button>
  )
}
