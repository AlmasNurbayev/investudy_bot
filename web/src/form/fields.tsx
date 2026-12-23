// Поля форм: React Hook Form + Zod поверх полей React Aria. Состояние и правила — в RHF и Zod,
// компоненты только рисуют, поэтому validationBehavior="aria": браузер сам поля не проверяет.
import { useState, type ReactNode } from 'react'
import {
  Button as AriaButton,
  Checkbox,
  FieldError,
  Group,
  Input,
  Label,
  Select,
  SelectValue,
  Text,
  TextField as AriaTextField,
} from 'react-aria-components'
import { useController, type Control, type FieldPath, type FieldValues } from 'react-hook-form'

import { OptionList, SearchList, type Option } from '@/ui/Select'

interface FieldProps<T extends FieldValues> {
  control: Control<T>
  name: FieldPath<T>
  label: string
  hint?: ReactNode
  required?: boolean
}

function Caption({ label, required }: { label: string; required?: boolean }) {
  return (
    <Label className="ui-field__label">
      {label}
      {required && (
        <span className="ui-field__required" aria-hidden="true">
          {' '}*
        </span>
      )}
    </Label>
  )
}

function Help({ hint, error }: { hint?: ReactNode; error?: string }) {
  return (
    <>
      {hint && !error && (
        <Text slot="description" className="ui-field__hint">
          {hint}
        </Text>
      )}
      <FieldError className="ui-field__error">{error}</FieldError>
    </>
  )
}

export function TextField<T extends FieldValues>({ control, name, label, hint, required, autoComplete, type = 'text', min, inputMode }: FieldProps<T> & {
  autoComplete?: string
  type?: 'text' | 'date' | 'password'
  /** Нижняя граница для type="date". */
  min?: string
  /** Клавиатура на телефоне. */
  inputMode?: 'numeric'
}) {
  const { field, fieldState } = useController({ control, name })
  const [visible, setVisible] = useState(false)
  const input = <Input ref={field.ref} className="ui-input" min={min} />

  return (
    <AriaTextField
      className="ui-field"
      name={field.name}
      value={field.value ?? ''}
      onChange={field.onChange}
      onBlur={field.onBlur}
      isInvalid={!!fieldState.error}
      isRequired={required}
      validationBehavior="aria"
      autoComplete={autoComplete}
      inputMode={inputMode}
      type={type === 'password' && visible ? 'text' : type}
    >
      <Caption label={label} required={required} />
      {type === 'password' ? (
        <Group className="ui-input-group">
          {input}
          <AriaButton
            className="ui-input-group__button"
            aria-label={visible ? 'Скрыть пароль' : 'Показать пароль'}
            onPress={() => setVisible((v) => !v)}
          >
            {visible ? 'Скрыть' : 'Показать'}
          </AriaButton>
        </Group>
      ) : (
        input
      )}
      <Help hint={hint} error={fieldState.error?.message} />
    </AriaTextField>
  )
}

/** Выбор одного значения; пустая строка в форме — «не выбрано». */
export function SelectField<T extends FieldValues>({ control, name, label, hint, required, options, placeholder }: FieldProps<T> & {
  options: Option[]
  placeholder: string
}) {
  const { field, fieldState } = useController({ control, name })
  return (
    <Select
      className="ui-field"
      name={field.name}
      value={field.value || null}
      onChange={(k) => field.onChange(k === null ? '' : String(k))}
      onBlur={field.onBlur}
      isInvalid={!!fieldState.error}
      isRequired={required}
      validationBehavior="aria"
      placeholder={placeholder}
    >
      <Caption label={label} required={required} />
      <AriaButton ref={field.ref} className="ui-select__button">
        <SelectValue />
        <span className="ui-select__chevron" aria-hidden="true" />
      </AriaButton>
      <Help hint={hint} error={fieldState.error?.message} />
      <OptionList options={options} />
    </Select>
  )
}

/** Выбор нескольких значений; в форме — массив. */
export function MultiSelectField<T extends FieldValues>({ control, name, label, hint, required, options, placeholder }: FieldProps<T> & {
  options: Option[]
  placeholder: string
}) {
  const { field, fieldState } = useController({ control, name })
  const value: string[] = field.value
  const chosen = options.filter((o) => value.includes(o.value)).map((o) => o.label)
  return (
    <Select
      className="ui-field"
      name={field.name}
      selectionMode="multiple"
      value={value}
      onChange={(keys) => field.onChange(keys.map(String))}
      onBlur={field.onBlur}
      isInvalid={!!fieldState.error}
      isRequired={required}
      validationBehavior="aria"
    >
      <Caption label={label} required={required} />
      <AriaButton ref={field.ref} className="ui-select__button">
        <SelectValue className="ui-select__value ui-select__value--wrap">{chosen.join(', ') || placeholder}</SelectValue>
        <span className="ui-select__chevron" aria-hidden="true" />
      </AriaButton>
      <Help hint={hint} error={fieldState.error?.message} />
      <SearchList label={label} options={options} />
    </Select>
  )
}

export function CheckboxField<T extends FieldValues>({ control, name, label, hint, disabled }: Omit<FieldProps<T>, 'required'> & {
  disabled?: boolean
}) {
  const { field } = useController({ control, name })
  return (
    <div className="ui-field">
      <Checkbox className="ui-checkbox" name={field.name} isSelected={!!field.value} onChange={field.onChange} onBlur={field.onBlur} isDisabled={disabled}>
        <span className="ui-checkbox__box" aria-hidden="true" />
        {label}
      </Checkbox>
      {hint && <div className="ui-field__hint">{hint}</div>}
    </div>
  )
}
