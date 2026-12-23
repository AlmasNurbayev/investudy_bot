// Выбор одного значения из списка вне форм (в формах — SelectField) и общий для них список.
import {
  Autocomplete, Button, Header, Input, Label, ListBox, ListBoxItem, ListBoxSection, Popover, SearchField, Select as AriaSelect, SelectValue, useFilter,
} from 'react-aria-components'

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

/** Отбор по нескольким значениям с поиском по списку. Ничего не выбрано — отбора нет. */
export function MultiSelect({ label, value, onChange, options }: {
  label: string
  value: string[]
  onChange: (value: string[]) => void
  options: Option[]
}) {
  const only = value.length === 1 && options.find((o) => o.value === value[0])
  const text = value.length === 0 ? 'Все' : only ? only.label : `Выбрано: ${value.length}`

  return (
    <AriaSelect className="ui-select" selectionMode="multiple" value={value} onChange={(keys) => onChange(keys.map(String))}>
      <Label className="ui-select__label">{label}</Label>
      <Button className="ui-select__button">
        <SelectValue className="ui-select__value">{text}</SelectValue>
        <span className="ui-select__chevron" aria-hidden="true" />
      </Button>
      <SearchList label={label} options={options} />
    </AriaSelect>
  )
}

/** Список с поиском и галочками — для выбора нескольких. */
export function SearchList({ label, options }: { label: string; options: Option[] }) {
  const { contains } = useFilter({ sensitivity: 'base' })
  return (
    <Popover className="ui-popover">
      <Autocomplete filter={contains}>
        {/* Список открыли, чтобы искать: стрелки и Enter работают прямо из поля поиска. */}
        {/* oxlint-disable-next-line jsx-a11y/no-autofocus */}
        <SearchField className="ui-search" aria-label={`Найти: ${label}`} autoFocus>
          <Input className="ui-input" placeholder="Найти" />
        </SearchField>
        <ListBox className="ui-listbox" renderEmptyState={() => <p className="ui-table__empty">Ничего не найдено</p>}>
          {options.map((o) => (
            <ListBoxItem key={o.value} id={o.value} textValue={o.label} className="ui-listbox__item ui-listbox__item--check">
              <span className="ui-listbox__check" aria-hidden="true" />
              {o.label}
            </ListBoxItem>
          ))}
        </ListBox>
      </Autocomplete>
    </Popover>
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
