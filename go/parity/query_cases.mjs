/**
 * The queries and the entries the query parity tests share: the fixture
 * gallery's database with a few fields added so tags, places and update times
 * differ between entries.
 */
import { readFileSync } from 'node:fs'
import { gunzipSync } from 'node:zlib'

const database = new URL('../../tests/fixtures/gallery/database.db', import.meta.url)

const entryNamed = (entries, filename) => {
  const entry = entries.find(candidate => candidate.files[0].filename === filename)
  if (!entry) throw new Error(`fixture entry ${filename} is missing`)
  return entry
}

export function fixtureEntries() {
  const entries = JSON.parse(gunzipSync(readFileSync(database))).data

  entryNamed(entries, 'beach-sunset.jpg').tags = ['Holiday', 'beach']
  entryNamed(entries, 'harbour-boats.jpg').tags = ['holiday', 'boats']
  entryNamed(entries, 'cat-window.jpg').tags = ['Pets']
  entryNamed(entries, 'golden-retriever.jpg').tags = ['pets', 'Dog']
  Object.assign(entryNamed(entries, 'city-night.jpg'), {
    latitude: 46.81, longitude: -71.2, city: 'Quebec', country: 'Canada',
  })
  Object.assign(entryNamed(entries, 'mountain-lake.jpg'), {
    latitude: 41.3, longitude: -122.3, state: 'California',
  })
  entryNamed(entries, 'snow-field.jpg').updated = '2026-09-01T00:00:00.000Z'
  entryNamed(entries, 'sunflower-field.jpg').updated = '2026-07-01T00:00:00.000Z'
  entryNamed(entries, 'butterfly-flower.jpg').updated = '2026-10-01T00:00:00.000Z'
  return entries
}

// The inference service the query rows run against: a closed port, so only
// the semantic terms that ask nothing run.
export const closedPort = 'http://127.0.0.1:1'

export function queryRows(entries) {
  const retriever = entryNamed(entries, 'golden-retriever.jpg')
  return [
    '', 'dog', 'Dog', 'boat', 'boat clock', 'boat boat', 'boat and boat',
    'boat or cat', 'not boat', 'not not boat', '(boat)', 'not (boat or cat)',
    '(boat or cat) and not clock',
    'object:dog', 'object=boat', 'object!=boat', 'object~ot',
    'tag:holiday', 'tag:Holiday', 'tags in (pets, beach)',
    'tags all in (holiday, beach)', 'tags all in (pets, Pets)', 'exists(tags)',
    'not exists(objects)', 'count(objects) > 2', 'count(tags) = 0',
    'year:2010', 'year >= 2026', 'year in [2010:2020]', 'y:2010', 'month:11',
    'date >= 2026-08-05', 'date in [2010-01-01:2011-01-01]',
    'width > 1800', 'width:1600 height:1067', 'height < 1200',
    'ratio:landscape', 'ratio:portrait', 'ratio:square', 'ratio:panorama',
    'ratio > 1.4', 'ratio:4/3',
    'type:image', 'type:video', 'filename:cat-window.jpg', 'file~retriever',
    'ext:JPG', `id:${retriever.id.slice(0, 8)}`, 'id:abc',
    'city:quebec', 'location:quebec', 'location:california', 'exists(latitude)',
    'lat > 40', 'geo:46.81', 'filesize > 500k',
    'order by date', 'order by date asc', 'order by updated',
    'order by updated asc', 'order by width', 'order by width asc',
    'order by height desc', 'order by filesize', 'order by filesize asc',
    'order by duration', 'order by count(objects)', 'order by count(tags) asc',
    'order by count(files)', 'order by COUNT(tags)', 'order by count(bogus)',
    'boat order by width', 'not boat order by date asc',
    'tag:holiday order by updated', 'order by bogus',
    'exists(bogus)', 'bogus in (a)', 'bogus in [1:2]', 'count(bogus) > 1',
    '(', 'width >', 'tag in (', '"dog"', '"golden retriever"',
    'semantic:""', 'order by semantic',
  ]
}

// The comparison the Go server refuses instead of matching every entry.
export const unknownKeyRows = [
  'bogus:dog', 'bogus=dog', 'year:abc', 'type:foo', 'date:2010-11-21',
  'semantic=dog',
]

export const unknownKeyMessage = query => {
  const message = {
    'bogus:dog': 'Unknown cmp mapping. key=bogus, op=:',
    'bogus=dog': 'Unknown cmp mapping. key=bogus, op==',
    'year:abc': 'Unknown cmp mapping. key=year, op==',
    'type:foo': 'Unknown cmp mapping. key=type, op==',
    'date:2010-11-21': 'Unknown cmp mapping. key=date, op=:',
    'semantic=dog': 'Unknown cmp mapping. key=semantic, op==',
  }[query]
  if (!message) throw new Error(`no refusal is expected for ${query}`)
  return message
}

// The server.auth section the user filter rows run under: one user with a
// filter and a public filter for everyone else.
export const userAuth = {
  users: [{ username: 'agent', password: 'x', filter: 'not object:boat' }],
  publicFilter: 'year:2010',
}

// A configured user named anonymous keeps the name, and the public filter is
// dropped.
export const anonymousAuth = {
  users: [{ username: 'anonymous', password: 'x', filter: 'type:image' }],
  publicFilter: 'year:2010',
}

export const userRows = [
  { text: 'clock', user: 'agent' },
  { text: 'boat', user: 'agent' },
  { text: 'object:boat', user: 'agent' },
  { text: 'object:dog', user: 'agent' },
  { text: 'order by width', user: 'agent' },
  { text: 'not boat order by date asc', user: 'agent' },
  { text: '', user: 'agent' },
  { text: '', user: 'owner' },
  { text: 'object:boat', user: 'owner' },
  { text: '', user: undefined },
  { text: 'dog', user: undefined },
  { text: 'year:2026', user: undefined },
  { text: '(', user: 'agent' },
]

// Repeated q parameters reach the oracle as an array.
export const repeatedRows = [{ values: ['a', 'b'] }, { values: ['x', 'y', 'z'] }]

// Entries the oracle's stringifyEntry reads in surprising ways or throws on.
export const malformedEntries = [
  { id: 'abcdefghijklmnop', type: 'image', files: [] },
  { id: 'abcdefghijklmnop', type: 'image', files: [null] },
  { id: 'abcdefghijklmnop', type: 'image', files: 'abc' },
  { id: 'abcdefghijklmnop', type: 'image', files: [{ filename: 'a.jpg' }], objects: 'x' },
  { id: 'abcdefghijklmnop', type: 'image', files: [{ filename: 'a.jpg' }], objects: [null] },
  { id: 'abcdefghijklmnop', type: 'image', files: [{ filename: 'a.jpg' }], objects: [{}, { class: 'Dog' }, { class: 'dog' }, { class: 'Dog' }] },
  { id: 'abcdefghijklmnop', type: 'image', files: [{ filename: 'a.jpg' }], faces: [{ age: '35' }, {}, { age: -5 }] },
  { id: 'abcdefghijklmnop', type: 'image', files: [{ filename: 'a.jpg' }], faces: [{ age: 0.5, expressions: ['Happy', 'sad'] }, { age: 3, expressions: ['happy'] }] },
  { id: 'abcdefghijklmnop', type: 'image', files: [{ filename: 'a.jpg' }], faces: 'x' },
  { id: 'abcdefghijklmnop', type: 'image', files: [{ filename: 'a.jpg' }], faces: [null] },
  { id: 'abcdefghijklmnop', type: 'image', files: [{ filename: 'a.jpg' }], tags: 'Single' },
  { id: 'abcdefghijklmnop', type: 'image', files: [{ filename: 'a.jpg' }], tags: ['A', ['b', null, 'C'], null, 3, true, { x: 1 }] },
  { id: 'abcdefghijklmnop', type: 'image', files: [{ filename: 'a.jpg' }], tags: 0 },
  { type: 'image', files: [{ filename: 'a.jpg' }] },
  { id: 12345, type: 'image', files: [{ filename: 'a.jpg' }] },
  { id: 'abcdefghijklmnop', files: [{ filename: 'a.jpg' }], date: 5 },
  { id: 'abcdefghijklmnop', type: 7, make: false, model: null, date: '2026-01-02T03:04:05.000Z', files: [{}], description: ['a', 'B'], country: { x: 1 } },
  { id: 'abcdefghijklmnop', type: 'image' },
  { id: 'abcdefghijklmnop', type: 'image', files: [{ filename: 'A.JPG' }], city: 'Zürich', road: 'Main Street' },
]
