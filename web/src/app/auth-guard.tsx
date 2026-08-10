import { useQuery } from '@tanstack/react-query'
import { CenteredSpin } from '../features/shared/centered-spin.tsx'
import { Navigate, useLocation } from 'react-router'
import { getCurrentUser } from '../features/auth/api.ts'

function isLoginPath(pathname: string) {
  return pathname === '/login' || pathname.endsWith('/login')
}

export function AuthGuard({ children }: { children: React.ReactNode }) {
  const location = useLocation()
  const onLoginPage = isLoginPath(location.pathname)

  const authQuery = useQuery({
    queryKey: ['auth-me'],
    queryFn: getCurrentUser,
    retry: false,
    staleTime: 60_000,
    enabled: !onLoginPage,
  })

  if (onLoginPage) {
    return children
  }

  if (authQuery.isLoading) {
    return <CenteredSpin variant="page" />
  }

  if (authQuery.isError) {
    return <Navigate to="/login" replace state={{ from: location.pathname }} />
  }

  return children
}
