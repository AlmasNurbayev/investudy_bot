import { Dialog, DialogTrigger, Heading, Popover } from 'react-aria-components'

import { Button } from '@/ui/Button'
import { Checkboxes } from '@/ui/Checkboxes'

import { COLUMNS, DEFAULT_COLUMNS } from './columns'

const options = COLUMNS.map((c) => ({ value: c.id, label: c.title }))

export function ColumnPicker({ value, onChange }: { value: string[]; onChange: (ids: string[]) => void }) {
  return (
    <DialogTrigger>
      <Button>Колонки</Button>
      <Popover className="ui-popover" placement="bottom end">
        <Dialog className="tx-columns">
          <Heading slot="title" className="tx-columns__title">
            Какие колонки показывать
          </Heading>
          <Checkboxes label="Колонки" value={value} onChange={onChange} options={options} />
          <div className="ui-actions">
            <Button size="sm" onPress={() => onChange([...DEFAULT_COLUMNS])}>
              Вернуть обычный набор
            </Button>
          </div>
        </Dialog>
      </Popover>
    </DialogTrigger>
  )
}
