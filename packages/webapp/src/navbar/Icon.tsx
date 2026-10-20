const paths = {
  back: 'm15 18-6-6 6-6',
  next: 'm9 18 6-6-6-6',
  home: 'M4 11 12 4l8 7M6 9.5V20h12V9.5',
  play: 'M7 4v16l13-8z',
  pause: 'M8 5v14M16 5v14',
  search: 'M10 4a6 6 0 1 0 0 12 6 6 0 1 0 0-12m5 11 5 5',
  more: 'M11 5a1 1 0 1 0 2 0 1 1 0 1 0-2 0m0 7a1 1 0 1 0 2 0 1 1 0 1 0-2 0m0 7a1 1 0 1 0 2 0 1 1 0 1 0-2 0',
  settings: 'M19.3 9.8 21.9 10.4 21.9 13.6 19.3 14.2 18.7 15.6 20.1 17.9 17.9 20.1 15.6 18.7 14.2 19.3 ' +
    '13.6 21.9 10.4 21.9 9.8 19.3 8.4 18.7 6.1 20.1 3.9 17.9 5.3 15.6 4.7 14.2 2.1 13.6 2.1 10.4 4.7 9.8 ' +
    '5.3 8.4 3.9 6.1 6.1 3.9 8.4 5.3 9.8 4.7 10.4 2.1 13.6 2.1 14.2 4.7 15.6 5.3 17.9 3.9 20.1 6.1 18.7 8.4z' +
    'M12 9a3 3 0 1 0 0 6 3 3 0 1 0 0-6',
}

export function Icon({name}: {name: keyof typeof paths}) {
  return <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"
    strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d={paths[name]} /></svg>
}
