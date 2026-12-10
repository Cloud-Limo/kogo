// Where the page is, and moving without a reload: the history API,
// which is all four pages need of a router.
import { useEffect, useState, type AnchorHTMLAttributes, type MouseEvent } from 'react'

export function go(to: string) {
  history.pushState(null, '', to)
  dispatchEvent(new PopStateEvent('popstate'))
}

export function useLocation(): URL {
  const [, moved] = useState(0)
  useEffect(() => {
    const changed = () => moved(n => n + 1)
    addEventListener('popstate', changed)
    return () => removeEventListener('popstate', changed)
  }, [])
  return new URL(location.href)
}

export function Link({ href, ...rest }: AnchorHTMLAttributes<HTMLAnchorElement> & { href: string }) {
  const click = (e: MouseEvent) => {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
    e.preventDefault()
    go(href)
  }
  return <a href={href} onClick={click} {...rest} />
}
