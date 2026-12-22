import { Checkbox, CheckboxGroup } from 'react-aria-components'

/** Набор галочек, в котором хотя бы одна отмечена всегда: последнюю снять нельзя. */
export function Checkboxes({ label, value, onChange, options }: {
  label: string
  value: string[]
  onChange: (value: string[]) => void
  options: { value: string; label: string; disabled?: boolean }[]
}) {
  return (
    <CheckboxGroup className="ui-checkboxes" aria-label={label} value={value} onChange={onChange}>
      {options.map((o) => (
        <Checkbox key={o.value} value={o.value} className="ui-checkbox" isDisabled={o.disabled || (value.length === 1 && value[0] === o.value)}>
          <span className="ui-checkbox__box" aria-hidden="true" />
          {o.label}
        </Checkbox>
      ))}
    </CheckboxGroup>
  )
}
