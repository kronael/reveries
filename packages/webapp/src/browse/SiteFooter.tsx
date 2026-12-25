import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'

export function SiteFooter() {
  return <footer className="site-footer" role="contentinfo">
    <a href={toAbsoluteUrl()}><img src={toAbsoluteUrl('favicon.svg')} alt="" />Reveries</a>
    <a href={toAbsoluteUrl('about')}>About</a>
    <a href={toAbsoluteUrl('privacy')}>Privacy</a>
    <a href={toAbsoluteUrl('terms')}>Terms</a>
    <a href="https://github.com/kronael">Author</a>
    <a href="https://github.com/kronael/reveries">GitHub</a>
  </footer>
}
