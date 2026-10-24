import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import '@fontsource-variable/geist'
import '@fontsource-variable/geist-mono'
import './dashboard/theme/tokens.css'
import './dashboard/styles.css'
import './dashboard/overlays.css'
import { initializeTheme } from './dashboard/theme/preferences'
import App from './dashboard/App.jsx'

initializeTheme()

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
