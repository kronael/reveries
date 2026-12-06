import { createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { Main } from './Main'
import './App.css'

window.__homeGallery = JSON.parse(document.getElementById('gallery')!.textContent!)
createRoot(document.getElementById('app')!).render(createElement(Main))
