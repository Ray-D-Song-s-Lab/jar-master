import { useMemo, useState } from 'react'
import { Dropdown, Form } from 'react-bootstrap'

interface Option {
  value: string
  label: string
}

interface MultiSelectProps {
  value?: string[]
  onChange?: (value: string[]) => void
  options?: Option[]
  placeholder?: string
  allowClear?: boolean
  style?: React.CSSProperties
}

export function MultiSelect({
  value = [],
  onChange,
  options = [],
  placeholder = '请选择',
  allowClear = false,
  style,
}: MultiSelectProps) {
  const [show, setShow] = useState(false)

  const label = useMemo(() => {
    if (value.length === 0) return placeholder
    const selected = options.filter(option => value.includes(option.value)).map(option => option.label)
    return selected.length > 0 ? selected.join(', ') : placeholder
  }, [options, placeholder, value])

  const toggleValue = (optionValue: string) => {
    const next = value.includes(optionValue)
      ? value.filter(item => item !== optionValue)
      : [...value, optionValue]
    onChange?.(next)
  }

  return (
    <Dropdown show={show} onToggle={next => setShow(Boolean(next))}>
      <Dropdown.Toggle variant="outline-secondary" className="text-start text-truncate" style={style}>
        {label}
      </Dropdown.Toggle>
      <Dropdown.Menu popperConfig={{ strategy: 'fixed' }} style={{ minWidth: '100%' }}>
        {allowClear && value.length > 0 && (
          <Dropdown.Item
            onClick={() => {
              onChange?.([])
              setShow(false)
            }}
          >
            清空
          </Dropdown.Item>
        )}
        {options.map(option => (
          <Dropdown.Item key={option.value} as="div" onClick={event => event.stopPropagation()}>
            <Form.Check
              type="checkbox"
              id={`multi-${option.value}`}
              label={option.label}
              checked={value.includes(option.value)}
              onChange={() => toggleValue(option.value)}
            />
          </Dropdown.Item>
        ))}
      </Dropdown.Menu>
    </Dropdown>
  )
}

interface SingleSelectProps {
  value?: string
  onChange?: (value: string) => void
  options?: Option[]
  placeholder?: string
  allowClear?: boolean
  style?: React.CSSProperties
}

export function SingleSelect({
  value,
  onChange,
  options = [],
  placeholder,
  allowClear = false,
  style,
}: SingleSelectProps) {
  return (
    <Form.Select
      value={value ?? ''}
      style={style}
      onChange={event => onChange?.(event.target.value)}
    >
      {allowClear && <option value="">{placeholder ?? '请选择'}</option>}
      {!allowClear && placeholder && !value && <option value="" disabled>{placeholder}</option>}
      {options.map(option => (
        <option key={option.value} value={option.value}>{option.label}</option>
      ))}
    </Form.Select>
  )
}
