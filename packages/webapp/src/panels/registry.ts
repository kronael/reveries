import type { ComponentType } from 'react'
import { Details } from '../single/Details'
import { SearchPanel } from './SearchPanel'
import { TagPanel } from './TagPanel'

export const panels: {
  id: 'search' | 'tag' | 'info', label: string, icon: string, routes: string[], select: boolean,
  viewer: boolean, viewerOnly: boolean, flag: string, component: ComponentType,
}[] = [
  {id: 'search', label: 'Search', icon: '⌕', routes: ['search', 'years'], select: false,
    viewer: true, viewerOnly: false, flag: 'search', component: SearchPanel},
  {id: 'tag', label: 'Tag', icon: '◇', routes: ['tags'], select: true,
    viewer: true, viewerOnly: false, flag: 'tag', component: TagPanel},
  {id: 'info', label: 'Info', icon: 'ⓘ', routes: [], select: false,
    viewer: true, viewerOnly: true, flag: 'detail', component: Details},
]
