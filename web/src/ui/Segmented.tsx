import { ToggleButton, ToggleButtonGroup } from 'react-aria-components'

/** Выбор одного из двух-трёх вариантов, когда все видны сразу. */
export function Segmented<T extends string>({ label, value, onChange, options }: {
  label: string
  value: T
  onChange: (value: T) => void
  options: { value: T; label: string }[]
}) {
  return (
    <ToggleButtonGroup
      className="ui-segmented"
      aria-label={label}
      selectionMode="single"
      disallowEmptySelection
      selectedKeys={[value]}
      onSelectionChange={(keys) => {
        const next = options.find((o) => keys.has(o.value))
        if (next && next.value !== value) onChange(next.value)
      }}
    >
      {options.map((o) => (
        <ToggleButton key={o.value} id={o.value} className="ui-segmented__item">
          {o.label}
        </ToggleButton>
      ))}
    </ToggleButtonGroup>
  )
}
