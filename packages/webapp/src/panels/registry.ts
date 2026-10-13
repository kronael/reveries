import type { ComponentType } from 'react'
import { Details } from '../single/Details'
import { SearchPanel } from './SearchPanel'
import { TagPanel } from './TagPanel'

export const panels: {
  id: 'search' | 'tag' | 'info', label: string,
  viewerOnly: boolean, flag: string, component: ComponentType,
}[] = [
  {id: 'search', label: 'Search', viewerOnly: false, flag: 'search', component: SearchPanel},
  {id: 'tag', label: 'Edit tags', viewerOnly: false, flag: 'tag', component: TagPanel},
  {id: 'info', label: 'Details', viewerOnly: true, flag: 'detail', component: Details},
]
