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
    <div className="d-flex flex-column align-items-center justify-content-center flex-fill py-5">
      <h1 className="display-1 text-muted mb-3">{statusText[status]}</h1>
      <p className="fs-5 text-secondary mb-4">{title}</p>
      <Link to="/console">
        <Button variant="primary">返回控制台</Button>
      </Link>
    </div>
  )
}
