import { useMutation } from '@tanstack/react-query'

import { api, errorLine, unwrap } from '@/api'
import { saveFile } from '@/download'
import { Button } from '@/ui/Button'
import { toast } from '@/ui/toast'

import { shownColumns } from './columns'
import type { TransactionQuery } from './queries'

type Format = 'xlsx' | 'pdf'

/** Все строки под отборами, а не только показанные, с теми же колонками, что в таблице. */
export function ExportButtons({ query, columns, isDisabled }: { query: TransactionQuery; columns: readonly string[]; isDisabled: boolean }) {
  const { mutate, isPending, variables } = useMutation({
    mutationFn: (format: Format) => download(format, query, columns),
    onError: (err) => toast.error(errorLine(err)),
  })

  return (
    <>
      {(['xlsx', 'pdf'] as const).map((format) => (
        <Button key={format} onPress={() => mutate(format)} isDisabled={isDisabled || (isPending && variables !== format)} loading={isPending && variables === format}>
          {format === 'xlsx' ? 'Скачать Excel' : 'Скачать PDF'}
        </Button>
      ))}
    </>
  )
}

/** Запросом, а не ссылкой: ссылка вместо файла сохранила бы текст ошибки. */
async function download(format: Format, query: TransactionQuery, columns: readonly string[]) {
  const fields = shownColumns(columns, query.gaps).map((c) => c.id)
  const request = api.GET('/api/transactions/export', { params: { query: { ...query, format, fields } }, parseAs: 'blob' })
  const file = await unwrap(request)
  const { response } = await request
  const name = /filename="([^"]+)"/.exec(response.headers.get('Content-Disposition') ?? '')?.[1]
  saveFile(file, name ?? `provodki.${format}`)
}
