import { Button } from 'react-bootstrap'
import { Link } from 'react-router'

interface ErrorPageProps {
  status: '404' | '500' | '403'
  title: string
}

const statusText: Record<ErrorPageProps['status'], string> = {
  '404': '404',
  '500': '500',
  '403': '403',
}

export function ErrorPage({ status, title }: ErrorPageProps) {
  return (
    <div className="empty flex-fill">
      <div className="empty-header">{statusText[status]}</div>
      <p className="empty-title">{title}</p>
      <div className="empty-action">
        <Link to="/console">
          <Button variant="primary">返回控制台</Button>
        </Link>
      </div>
    </div>
  )
}
