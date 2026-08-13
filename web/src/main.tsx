import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { QueryClientProvider } from '@tanstack/react-query'
import { BrowserRouter } from 'react-router'
import 'bootstrap-icons/font/bootstrap-icons.css'
import './index.scss'
import App from './App.tsx'
import { queryClient } from './app/query-client.ts'
import { getRouterBasename } from './api/device-target.ts'
import { AuthGuard } from './app/auth-guard.tsx'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <BrowserRouter basename={getRouterBasename()}>
        <AuthGuard>
          <App />
        </AuthGuard>
      </BrowserRouter>
    </QueryClientProvider>
  </StrictMode>,
)
