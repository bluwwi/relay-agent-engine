import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './dashboard/styles.css'
import App from './dashboard/App.jsx'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
