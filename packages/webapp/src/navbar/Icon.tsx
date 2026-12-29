const paths = {
  back: 'm15 18-6-6 6-6',
  next: 'm9 18 6-6-6-6',
  browse: 'M4 4h7v7H4zm9 0h7v7h-7zM4 13h7v7H4zm9 0h7v7h-7z',
  photos: 'M4 5h16v14H4zm0 11 5-5 4 4 3-3 4 4',
  play: 'M7 4v16l13-8z',
  pause: 'M8 5v14M16 5v14',
  previous: 'M18 6v12l-9-6zM6 6v12', // a slideshow's, not the chevron of Back
  skip: 'M6 6v12l9-6zM18 6v12',
  tag: 'M3 3h8l10 10-8 8L3 11zm4.5 4.5h.01',
  details: 'M12 3a9 9 0 1 0 0 18 9 9 0 1 0 0-18m0 8v5m0-8v.01',
  similar: 'M8 8h12v12H8zM4 16V4h12',
  download: 'M12 4v12m-5-5 5 5 5-5M5 20h14',
  share: 'M12 15V3m-4 4 4-4 4 4M5 12v9h14v-9',
  comment: 'M4 4h16v12H10l-5 4v-4H4z',
  sort: 'M4 5h10M4 10h7M4 15h4M17 5v14m-4-4 4 4 4-4',
  search: 'M10 4a6 6 0 1 0 0 12 6 6 0 1 0 0-12m5 11 5 5',
  more: 'M11 5a1 1 0 1 0 2 0 1 1 0 1 0-2 0m0 7a1 1 0 1 0 2 0 1 1 0 1 0-2 0m0 7a1 1 0 1 0 2 0 1 1 0 1 0-2 0',
  settings: 'M19.3 9.8 21.9 10.4 21.9 13.6 19.3 14.2 18.7 15.6 20.1 17.9 17.9 20.1 15.6 18.7 14.2 19.3 ' +
    '13.6 21.9 10.4 21.9 9.8 19.3 8.4 18.7 6.1 20.1 3.9 17.9 5.3 15.6 4.7 14.2 2.1 13.6 2.1 10.4 4.7 9.8 ' +
    '5.3 8.4 3.9 6.1 6.1 3.9 8.4 5.3 9.8 4.7 10.4 2.1 13.6 2.1 14.2 4.7 15.6 5.3 17.9 3.9 20.1 6.1 18.7 8.4z' +
    'M12 9a3 3 0 1 0 0 6 3 3 0 1 0 0-6',
}

export type IconName = keyof typeof paths

export function Icon({name}: {name: IconName}) {
  return <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"
    strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d={paths[name]} /></svg>
}
