// The layout, the routes, and the one place a failure is told.
import { useEffect, useState } from 'react'
import type { User } from './api/conduit'
import { onFailure, useAsk } from './api/call'
import { Link, go, useLocation } from './route'
import { Auth } from './pages/Auth'
import { Home } from './pages/Home'
import { Editor } from './pages/Editor'
import { ArticlePage } from './pages/Article'
import { Settings } from './pages/Settings'

// A person's picture, or the default where they gave none.
export function avatar(image: string | null): string {
  return image ?? '/default-avatar.svg'
}

export function App() {
  const url = useLocation()
  const [me, again] = useAsk('me', {})
  const [failure, setFailure] = useState<string>()
  useEffect(() => onFailure(setFailure), [])
  if (me === undefined) return null
  const user = me.ok ? me.value : null
  const path = url.pathname
  const at = (prefix: string) => (path.startsWith(prefix) ? decodeURIComponent(path.slice(prefix.length)) : null)
  const signedIn = () => {
    again()
    go('/')
  }
  let page
  if (path === '/login') page = <Auth signUp={false} signedIn={signedIn} />
  else if (path === '/register') page = <Auth signUp={true} signedIn={signedIn} />
  else if (path === '/editor' || at('/editor/')) page = <Editor user={user} slug={at('/editor/')} />
  else if (at('/article/')) page = <ArticlePage user={user} slug={at('/article/')!} />
  else if (path === '/settings') page = <Settings user={user} changed={again} />
  else page = <Home user={user} tag={at('/tag/')} />
  return (
    <>
      <nav className="navbar navbar-light">
        <div className="container">
          <Link className="navbar-brand" href="/">conduit</Link>
          <ul className="nav navbar-nav pull-xs-right">
            <Tab href="/" path={path}>Home</Tab>
            {user === null ? (
              <>
                <Tab href="/login" path={path}>Sign in</Tab>
                <Tab href="/register" path={path}>Sign up</Tab>
              </>
            ) : (
              <>
                <Tab href="/editor" path={path}><i className="ion-compose"></i>&nbsp;New Article</Tab>
                <Tab href="/settings" path={path}><i className="ion-gear-a"></i>&nbsp;Settings</Tab>
                <Tab href={`/profile/${user.username}`} path={path}>
                  <img src={avatar(user.image)} className="user-pic" />
                  {user.username}
                </Tab>
              </>
            )}
          </ul>
        </div>
      </nav>
      {failure && (
        <div className="container">
          <ul className="error-messages">
            <li>Something went wrong, and it is not you: {failure}. Reload the page to try again.</li>
          </ul>
        </div>
      )}
      {page}
      <footer>
        <div className="container">
          <Link href="/" className="logo-font">conduit</Link>
          <span className="attribution">An interactive learning project. Code &amp; design licensed under MIT.</span>
        </div>
      </footer>
    </>
  )
}

function Tab({ href, path, children }: { href: string; path: string; children: React.ReactNode }) {
  return (
    <li className="nav-item">
      <Link className={`nav-link${path === href ? ' active' : ''}`} href={href}>{children}</Link>
    </li>
  )
}

// A refusal, as every page shows one.
export function Refusal({ words }: { words: string | undefined }) {
  return words ? <ul className="error-messages"><li>{words}</li></ul> : null
}
