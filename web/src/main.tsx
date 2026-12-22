import './ui/tokens.css'
import './ui/ui.css'
import './styles.css'

import { QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { I18nProvider } from 'react-aria-components'

import { App } from './App'
import { createQueryClient } from './session'
import { Toaster } from './ui/Toaster'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={createQueryClient()}>
      {/* Служебные подписи React Aria — по-русски, какой бы язык ни стоял в браузере. */}
      <I18nProvider locale="ru-RU">
        <App />
        <Toaster />
      </I18nProvider>
    </QueryClientProvider>
  </StrictMode>,
)
