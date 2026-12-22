// Выбор одного значения из списка вне форм (в формах — SelectField) и общий для них список.
import { Button, Header, Label, ListBox, ListBoxItem, ListBoxSection, Popover, Select as AriaSelect, SelectValue } from 'react-aria-components'

export interface Option {
  value: string
  label: string
  disabled?: boolean
}

export interface OptionGroup {
  title: string
  options: Option[]
}

export function Select({ label, hideLabel, value, onChange, options = [], groups = [] }: {
  label: string
  /** Подпись видна только экранному диктору: например, выбор прямо в шапке таблицы. */
  hideLabel?: boolean
  value: string
  onChange: (value: string) => void
  options?: Option[]
  groups?: OptionGroup[]
}) {
  return (
    <AriaSelect
      className={hideLabel ? 'ui-select ui-select--plain' : 'ui-select'}
      aria-label={hideLabel ? label : undefined}
      value={value}
      onChange={(k) => k !== null && onChange(String(k))}
    >
      {!hideLabel && <Label className="ui-select__label">{label}</Label>}
      <Button className="ui-select__button">
        <SelectValue />
        <span className="ui-select__chevron" aria-hidden="true" />
      </Button>
      <OptionList options={options} groups={groups} />
    </AriaSelect>
  )
}

export function OptionList({ options, groups = [] }: { options: Option[]; groups?: OptionGroup[] }) {
  return (
    <Popover className="ui-popover">
      <ListBox className="ui-listbox">
        {options.map(item)}
        {groups.map((g) => (
          <ListBoxSection key={g.title} id={`group-${g.title}`}>
            <Header className="ui-listbox__header">{g.title}</Header>
            {g.options.map(item)}
          </ListBoxSection>
        ))}
      </ListBox>
    </Popover>
  )
}

function item(o: Option) {
  return (
    <ListBoxItem key={o.value} id={o.value} className="ui-listbox__item" isDisabled={o.disabled}>
      {o.label}
    </ListBoxItem>
  )
}
