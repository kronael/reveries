import type { ComponentType } from 'react'
import { HelpPanel } from './HelpPanel'
import { SearchPanel } from './SearchPanel'
import { TagPanel } from './TagPanel'

export const panels: {id: 'search' | 'tag' | 'help', label: string, flag?: string, component: ComponentType}[] = [
  {id: 'search', label: 'Search', flag: 'search', component: SearchPanel},
  {id: 'tag', label: 'Edit tags', flag: 'tag', component: TagPanel},
  {id: 'help', label: 'Shortcuts', component: HelpPanel},
]
