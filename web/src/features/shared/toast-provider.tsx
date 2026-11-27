import { useCallback, useMemo, useState, type ReactNode } from 'react'
import { Toast, ToastContainer } from 'react-bootstrap'
import { ToastContext, type ToastContextValue } from './use-toast.ts'

type ToastVariant = 'success' | 'danger'

interface ToastItem {
  id: number
  message: string
  variant: ToastVariant
}

export function ToastProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<ToastItem[]>([])

  const push = useCallback((message: string, variant: ToastVariant) => {
    setToasts(previous => [...previous, { id: Date.now() + Math.random(), message, variant }])
  }, [])

  const remove = useCallback((id: number) => {
    setToasts(previous => previous.filter(toast => toast.id !== id))
  }, [])

  const value = useMemo<ToastContextValue>(() => ({
    success: message => push(message, 'success'),
    error: message => push(message, 'danger'),
  }), [push])

  return (
    <ToastContext.Provider value={value}>
      {children}
      <ToastContainer position="top-end" className="p-2" style={{ zIndex: 2000 }}>
        {toasts.map(toast => (
          <Toast
            key={toast.id}
            bg={toast.variant}
            autohide
            delay={3000}
            onClose={() => remove(toast.id)}
            show
            className="border-0 shadow-sm"
          >
            <Toast.Body className="text-white d-flex align-items-center gap-2 py-2 px-3">
              <i className={`bi ${toast.variant === 'success' ? 'bi-check-circle-fill' : 'bi-exclamation-triangle-fill'}`} />
              <span>{toast.message}</span>
            </Toast.Body>
          </Toast>
        ))}
      </ToastContainer>
    </ToastContext.Provider>
  )
}
