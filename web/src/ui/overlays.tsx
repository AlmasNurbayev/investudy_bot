// Модальное окно и подтверждение действия на React Aria: фокус удерживается внутри,
// Esc закрывает, фокус возвращается на кнопку, открывшую окно.
import type { ReactNode } from 'react'
import { Dialog, DialogTrigger, Heading, Modal as AriaModal, ModalOverlay, Popover } from 'react-aria-components'

import { Button } from './Button'

export function Modal({ onClose, title, locked, wide, children }: {
  onClose: () => void
  title: string
  /** Закрыть можно только кнопкой внутри: ни Esc, ни щелчок мимо окна. */
  locked?: boolean
  /** Окно под таблицу, почти во всю ширину экрана. */
  wide?: boolean
  children: ReactNode
}) {
  return (
    <ModalOverlay
      className="ui-modal-overlay"
      isOpen
      onOpenChange={(open) => !open && onClose()}
      isDismissable={!locked}
      isKeyboardDismissDisabled={locked}
    >
      <AriaModal className={wide ? 'ui-modal ui-modal--wide' : 'ui-modal'}>
        <Dialog className="ui-dialog">
          <Heading slot="title" className="ui-dialog__title">
            {title}
          </Heading>
          <div className="ui-dialog__body">{children}</div>
        </Dialog>
      </AriaModal>
    </ModalOverlay>
  )
}

/** Опасное действие с подтверждением во всплывающем окне: «Вопрос? — Нет / Да». */
export function ConfirmButton({ question, onConfirm, children, loading }: {
  question: string
  onConfirm: () => void
  children: ReactNode
  loading?: boolean
}) {
  return (
    <DialogTrigger>
      <Button variant="danger" size="sm" loading={loading}>
        {children}
      </Button>
      <Popover className="ui-popover" placement="bottom end">
        <Dialog className="ui-confirm" role="alertdialog">
          {({ close }) => (
            <>
              <Heading slot="title" className="ui-confirm__question">
                {question}
              </Heading>
              <div className="ui-actions">
                <Button size="sm" onPress={close}>
                  Нет
                </Button>
                <Button
                  size="sm"
                  variant="danger"
                  onPress={() => {
                    close()
                    onConfirm()
                  }}
                >
                  Да
                </Button>
              </div>
            </>
          )}
        </Dialog>
      </Popover>
    </DialogTrigger>
  )
}
