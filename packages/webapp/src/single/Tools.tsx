import { useEffect, useState } from 'react'
import { useAppContext } from '../AppContext'
import { Icon, type IconName } from '../navbar/Icon'
import { sourceUrl } from './Details'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'

export function Tools({onDetails}: {onDetails: () => void}) {
  const {route, disabled, editable, fullEntry, config, openPanel, go, toolLabels} = useAppContext()
  const user = window.__homeGallery?.user
  const [message, setMessage] = useState('')
  const [error, setError] = useState('')
  const files = fullEntry?.files?.filter(file => config.sources?.some(source =>
    source.downloadable && source.indexName === file.index)) || []
  useEffect(() => { setMessage(''); setError('') }, [route.id])
  async function copy() {
    setError('')
    try {
      await navigator.clipboard.writeText(toAbsoluteUrl(`share/${route.id}`))
      setMessage('Link copied. The recipient needs gallery access.')
    } catch (reason) { setError((reason as Error).message) }
  }
  const tool = (icon: IconName, label: string) => <><Icon name={icon} />
    <span className={toolLabels ? '' : 'sr-only'}>{label}</span></>
  return <div className="toolbox" role="toolbar" aria-label="Tools">
    {editable && <button onClick={() => openPanel('tag')}>{tool('tag', 'Edit tags')}</button>}
    {!disabled('detail') && <button aria-label="Details" onClick={onDetails}>{tool('details', 'Details')}</button>}
    {!route.shared && !disabled('similar') && <button aria-label="Similar"
      onClick={() => { openPanel(null); go(`/similar/${route.id}`) }}>{tool('similar', 'Similar')}</button>}
    {files.length === 1 && <a href={sourceUrl(files[0].index, files[0].filename)} download>
      {tool('download', 'Download')}</a>}
    {files.length > 1 && <details><summary>{tool('download', 'Download')}</summary>{files.map(file =>
      <a key={file.filename} href={sourceUrl(file.index, file.filename)} download>{file.filename}</a>)}</details>}
    <button onClick={() => void copy()}>{tool('link', 'Copy link')}</button>
    {user && !route.shared && fullEntry?.type === 'image' &&
      fullEntry.previews.some(preview => preview.endsWith('image-preview-128.jpg')) &&
      <a href={toAbsoluteUrl(`auth/?${new URLSearchParams({picture: route.id})}`)}>
      {tool('user', 'Use as my picture')}</a>}
    {message && <p role="status">{message}</p>}
    {error && <p role="alert">{error}</p>}
  </div>
}
