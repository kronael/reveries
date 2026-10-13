export const panels = [
  {id: 'search', label: 'Search', icon: '⌕', routes: ['search', 'years'], select: false, viewer: true},
  {id: 'tag', label: 'Tag', icon: '◇', routes: ['tags'], select: true, viewer: true},
  {id: 'info', label: 'Info', icon: 'ⓘ', routes: [], select: false, viewer: true},
] as const
