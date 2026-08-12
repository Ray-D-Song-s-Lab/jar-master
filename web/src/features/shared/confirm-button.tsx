import { cloneElement, isValidElement, useState, type ReactElement, type ReactNode } from 'react'
import { Button, Modal } from 'react-bootstrap'

interface ConfirmButtonProps {
  title: string
  okText?: string
  cancelText?: string
  onConfirm: () => void
  children: ReactNode
}

export function ConfirmButton({
  title,
  okText = '确认',
  cancelText = '取消',
  onConfirm,
  children,
}: ConfirmButtonProps) {
  const [show, setShow] = useState(false)

  const trigger = isValidElement(children)
    ? cloneElement(children as ReactElement<{ onClick?: (event: React.MouseEvent) => void }>, {
      onClick: (event: React.MouseEvent) => {
        event.preventDefault()
        event.stopPropagation()
        ;(children as ReactElement<{ onClick?: (event: React.MouseEvent) => void }>).props.onClick?.(event)
        setShow(true)
      },
    })
    : children

  return (
    <>
      {trigger}
      <Modal show={show} onHide={() => setShow(false)} centered size="sm">
        <Modal.Body>{title}</Modal.Body>
        <Modal.Footer>
          <Button variant="secondary" onClick={() => setShow(false)}>{cancelText}</Button>
          <Button
            variant="primary"
            onClick={() => {
              onConfirm()
              setShow(false)
            }}
          >
            {okText}
          </Button>
        </Modal.Footer>
      </Modal>
    </>
  )
}
