import { Checkbox, CheckboxGroup } from 'react-aria-components'

/** Набор галочек. Без allowEmpty хотя бы одна отмечена всегда: последнюю снять нельзя. */
export function Checkboxes({ label, value, onChange, options, allowEmpty }: {
  label: string
  value: string[]
  onChange: (value: string[]) => void
  options: { value: string; label: string; disabled?: boolean }[]
  allowEmpty?: boolean
}) {
  return (
    <CheckboxGroup className="ui-checkboxes" aria-label={label} value={value} onChange={onChange}>
      {options.map((o) => (
        <Checkbox key={o.value} value={o.value} className="ui-checkbox" isDisabled={o.disabled || (!allowEmpty && value.length === 1 && value[0] === o.value)}>
          <span className="ui-checkbox__box" aria-hidden="true" />
          {o.label}
        </Checkbox>
      ))}
    </CheckboxGroup>
  )
}
