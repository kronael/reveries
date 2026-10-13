import { BrowserRouter } from 'react-router-dom'
import { AppContextProvider } from './AppContext'
import { AppRoutes } from './AppRoutes'

export const Main = () => {
  const base = new URL(document.baseURI).pathname
  return <BrowserRouter basename={base.replace(/\/$/, '') || '/'}>
    <AppContextProvider><AppRoutes /></AppContextProvider>
  </BrowserRouter>
}
