export interface Item {
  id: string
  type: string
  date: string
  width: number
  height: number
  previews: string[]
  color?: string
  tags?: string[]
  seconds?: number
  play: number
  burst?: boolean
  lat?: number
  lng?: number
  transition?: Transition
}

export interface Transition {
  from: string
  id: string
  ms: number
  seed: number
  amount: number
  direction: number
}

export interface Page {
  total: number
  offset: number
  limit: number
  months?: {month: string, offset: number}[]
  slideshow?: boolean
  items: Item[]
  title: string
  nameable: boolean
  face?: string
  name?: string
  notice?: string
  inTrash?: boolean
  inviteFilter?: string
  story?: {search: string, query: string}
  orderBy?: {start: number, key?: 'date' | 'filename' | 'mtime' | 'ctime', direction?: 'asc' | 'desc'}
}

export interface Suggestion {
  name?: string
  path?: string
  year?: number
  count: number
  cover?: string
  query: string
}

export interface Suggestions {
  tags: Suggestion[]
  directories: Suggestion[]
  years: Suggestion[]
  places: Suggestion[]
  videos: Suggestion
  recent: string[]
}

export interface Face {
  x?: number
  y?: number
  width?: number
  height?: number
  gender?: string
  age?: number
  descriptorModel?: string
}

export interface Entry extends Omit<Item, 'play'> {
  files?: {index: string, filename: string, size: number, type: string}[]
  duration?: number | string
  latitude?: number
  longitude?: number
  road?: string
  city?: string
  country?: string
  description?: string
  dayQuery?: string
  inTrash?: boolean
  deletedAfter?: string
  make?: string
  model?: string
  iso?: number
  aperture?: number
  ShutterSpeedRaw?: string
  focalLength?: number
  faces?: Face[]
  personFaces?: number[] // the faces that belong to a person
  objects?: (Face & {class: string, score: number})[]
  tagQueries?: {name: string, query?: string, error?: string}[]
  plugin?: {inferenceVision?: {text?: {data: string}}}
  comments?: {id: string, name?: string, date: string, text: string, own: boolean}[]
  share?: {name: string, url: string, expires?: string} // without expires it works for ever
}

export interface TagEvent {
  type: 'userAction'
  id: string
  targetIds: string[]
  actions: {action: 'addTag' | 'removeTag' | 'comment' | 'removeComment', value: string}[]
}

export interface BrowseRow {
  key: string
  title: string
  count: number
  query: string
  cover?: string
}

export interface BrowseGroup extends BrowseRow {
  kind: string
  covers: Pick<Item, 'id' | 'type' | 'width' | 'height' | 'previews'>[]
  face?: string
}

export interface BrowsePage {
  level: 'home' | 'sections' | 'groups'
  category: string
  scope: string
  count: number
  offset: number
  limit: number
  total: number
  categories?: BrowseRow[]
  sections?: BrowseRow[]
  groups?: BrowseGroup[]
  merges?: {id: string, title: string}[]
  note?: string
  notice?: string
  search?: string
}
