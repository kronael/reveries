import { useAppContext } from '../AppContext'
import { Icon, type IconName } from '../navbar/Icon'
import { plural } from '../utils/format'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import { isTrashQuery } from '../routes'

function sourceUrl(index: string, filename: string) {
  const path = filename.replaceAll('\\', '/').split('/').map(encodeURIComponent).join('/')
  return toAbsoluteUrl(`api/sources/${encodeURIComponent(index)}/${path}`)
}

export function Tools({onDetails}: {onDetails: () => void}) {
  const {route, editable, fullEntry, config, openPanel, go, toolLabels} = useAppContext()
  const comments = fullEntry?.comments ? plural(fullEntry.comments.length, 'comment') : ''
  const tool = (icon: IconName, label: string) => <><Icon name={icon} />
    <span className={toolLabels ? '' : 'sr-only'}>{label}</span></>
  const trashed = isTrashQuery(route.query) || !!fullEntry?.inTrash
  // The server serves no original of a photo in Trash.
  const files = !trashed && fullEntry?.files?.filter(file => config.sources?.some(source =>
    source.downloadable && source.indexName === file.index)) || []
  return <div className="toolbox" role="toolbar" aria-label="Tools">
    {!window.__homeGallery?.shareSession && !trashed && <button onClick={() => openPanel('share')}>{tool('share', 'Share')}</button>}
    <button aria-label={comments ? `Details, ${comments}` : 'Details'} onClick={onDetails}>
      {comments ? tool('comment', comments) : tool('details', 'Details')}</button>
    {editable && !trashed && <button onClick={() => openPanel('tag')}>{tool('tag', 'Edit tags')}</button>}
    {!trashed && <button aria-label="Similar"
      onClick={() => { openPanel(null); go(`/similar/${route.id}`) }}>{tool('similar', 'Similar')}</button>}
    {files.length === 1 && <a href={sourceUrl(files[0].index, files[0].filename)} download>
      {tool('download', 'Download')}</a>}
    {files.length > 1 && <details><summary>{tool('download', 'Download')}</summary>{files.map(file =>
      <a key={file.filename} href={sourceUrl(file.index, file.filename)} download>{file.filename}</a>)}</details>}
  </div>
}
