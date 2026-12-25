import type { ComponentType } from 'react'
import { HelpPanel } from './HelpPanel'
import { MovePanel } from './MovePanel'
import { SearchPanel } from './SearchPanel'
import { SharePanel } from './SharePanel'
import { TagPanel } from './TagPanel'
import { ZipPanel } from './ZipPanel'

export const panels: {id: 'search' | 'tag' | 'move' | 'zip' | 'share' | 'help', label: string, component: ComponentType}[] = [
  {id: 'search', label: 'Search', component: SearchPanel},
  {id: 'tag', label: 'Edit tags', component: TagPanel},
  {id: 'move', label: 'Move', component: MovePanel},
  {id: 'zip', label: 'Download', component: ZipPanel},
  {id: 'share', label: 'Share', component: SharePanel},
  {id: 'help', label: 'Shortcuts', component: HelpPanel},
]
