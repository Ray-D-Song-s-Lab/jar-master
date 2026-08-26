import { useState } from 'react'
import { Form } from 'react-bootstrap'

function toRFC3339(localValue: string) {
  if (!localValue) return ''

  const match = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})(?::(\d{2}))?$/.exec(localValue)
  if (!match) return ''

  const [, year, month, day, hour, minute, second = '00'] = match
  const date = new Date(Number(year), Number(month) - 1, Number(day), Number(hour), Number(minute), Number(second))
  const offsetMinutes = -date.getTimezoneOffset()
  const sign = offsetMinutes >= 0 ? '+' : '-'
  const absoluteOffset = Math.abs(offsetMinutes)
  const offsetHours = String(Math.floor(absoluteOffset / 60)).padStart(2, '0')
  const offsetRemainder = String(absoluteOffset % 60).padStart(2, '0')

  return `${year}-${month}-${day}T${hour}:${minute}:${second}${sign}${offsetHours}:${offsetRemainder}`
}

export function PitrTimePicker({ onChange }: { onChange: (value: string) => void }) {
  const [localValue, setLocalValue] = useState('')

  return (
    <Form.Group>
      <Form.Label>PITR 时间点（可选）</Form.Label>
      <Form.Control
        type="datetime-local"
        step="1"
        value={localValue}
        onChange={event => {
          const value = event.target.value
          setLocalValue(value)
          onChange(toRFC3339(value))
        }}
      />
      <Form.Text>留空将恢复到备份集的最新可用状态。所选时间按当前浏览器本地时区提交。</Form.Text>
    </Form.Group>
  )
}
