import * as React from 'react'
import { createRoot } from 'react-dom/client'
import { CssBaseline, ThemeProvider } from '@mui/material'
import { ToastProvider } from './feedback/Toast'
import { App } from './App'
import { foldersTheme } from './theme'
import './styles.css'

const host = document.getElementById('app')
if (host) {
  createRoot(host).render(
    <React.StrictMode>
      <ThemeProvider theme={foldersTheme}>
        <CssBaseline />
        <ToastProvider><App /></ToastProvider>
      </ThemeProvider>
    </React.StrictMode>,
  )
}
