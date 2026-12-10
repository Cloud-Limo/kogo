// The list of articles: everyone's, one tag's, or the reader's feed,
// ten to a page, with the tags most used beside it.
import { useEffect, useState } from 'react'
import type { ArticlePreview, Articles, User } from '../api/conduit'
import { call, useAsk, type Answer } from '../api/call'
import { Link, go, useLocation } from '../route'
import { avatar } from '../App'

export function Home({ user, tag }: { user: User | null; tag: string | null }) {
  const url = useLocation()
  const page = parseInt(url.searchParams.get('page') ?? '1') || 1
  const feed = tag === null && url.searchParams.get('feed') === 'following'
  const [tags] = useAsk('tags', {})
  useEffect(() => {
    if (feed && user === null) go('/login')
  }, [feed, user])
  const here = (p: number) => (tag ? `/tag/${encodeURIComponent(tag)}` : '/') + (feed ? `?feed=following&page=${p}` : `?page=${p}`)
  return (
    <div className="home-page">
      <div className="banner">
        <div className="container">
          <h1 className="logo-font">conduit</h1>
          <p>A place to share your knowledge.</p>
        </div>
      </div>
      <div className="container page">
        <div className="row">
          <div className="col-md-9">
            <div className="feed-toggle">
              <ul className="nav nav-pills outline-active">
                {user && <Toggle href="/?feed=following" active={feed}>Your Feed</Toggle>}
                <Toggle href="/" active={!feed && tag === null}>Global Feed</Toggle>
                {tag && <Toggle href={`/tag/${encodeURIComponent(tag)}`} active={true}># {tag}</Toggle>}
              </ul>
            </div>
            {feed ? <Feed user={user} page={page} here={here} /> : <Everyone user={user} tag={tag} page={page} here={here} />}
          </div>
          <div className="col-md-3">
            <div className="sidebar">
              <p>Popular Tags</p>
              <div className="tag-list">
                {tags?.ok && tags.value.map(t => (
                  <Link key={t} href={`/tag/${encodeURIComponent(t)}`} className="tag-pill tag-default">{t}</Link>
                ))}
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}

function Toggle({ href, active, children }: { href: string; active: boolean; children: React.ReactNode }) {
  return (
    <li className="nav-item">
      <Link className={`nav-link${active ? ' active' : ''}`} href={href}>{children}</Link>
    </li>
  )
}

type ListProps = { user: User | null; page: number; here: (page: number) => string }

function Everyone({ tag, ...props }: ListProps & { tag: string | null }) {
  const [answer] = useAsk('articles', { tag, author: null, favoritedBy: null, page: props.page })
  return <List answer={answer} {...props} />
}

function Feed(props: ListProps) {
  const [answer] = useAsk('feed', { page: props.page })
  const empty = <>Your feed is empty: follow someone, or read the <Link href="/">Global Feed</Link>.</>
  return <List answer={answer} empty={empty} {...props} />
}

function List({ answer, user, page, here, empty }: ListProps & { answer: Answer<Articles> | undefined; empty?: React.ReactNode }) {
  if (answer === undefined) return <div className="article-preview">Loading articles...</div>
  if (!answer.ok) return <div className="article-preview">{answer.refusal}</div>
  const { articles, pages } = answer.value
  return (
    <>
      {articles.length === 0 && <div className="article-preview empty-feed-message">{empty ?? 'No articles are here... yet.'}</div>}
      {articles.map(a => <Preview key={a.slug} article={a} user={user} />)}
      {pages > 1 && (
        <ul className="pagination">
          {Array.from({ length: pages }, (_, i) => i + 1).map(p => (
            <li key={p} className={`page-item${p === page ? ' active' : ''}`}>
              <Link className="page-link" href={here(p)}>{p}</Link>
            </li>
          ))}
        </ul>
      )}
    </>
  )
}

// One article in a list. Favouriting answers the article as it now is.
function Preview({ article, user }: { article: ArticlePreview; user: User | null }) {
  const [shown, setShown] = useState(article)
  async function favourite() {
    if (user === null) return go('/login')
    const answer = await call(shown.favorited ? 'unfavorite' : 'favorite', { slug: shown.slug })
    if (answer.ok) setShown(answer.value)
  }
  const author = `/profile/${shown.author.username}`
  return (
    <div className="article-preview">
      <div className="article-meta">
        <Link href={author}><img src={avatar(shown.author.image)} /></Link>
        <div className="info">
          <Link href={author} className="author">{shown.author.username}</Link>
          <span className="date">{shown.createdAt}</span>
        </div>
        <button className={`btn btn-sm pull-xs-right ${shown.favorited ? 'btn-primary' : 'btn-outline-primary'}`} onClick={favourite}>
          <i className="ion-heart"></i> {shown.favoritesCount}
        </button>
      </div>
      <Link href={`/article/${shown.slug}`} className="preview-link">
        <h1>{shown.title}</h1>
        <p>{shown.description}</p>
        <span>Read more...</span>
        <ul className="tag-list">
          {shown.tagList.map(t => <li key={t} className="tag-default tag-pill tag-outline">{t}</li>)}
        </ul>
      </Link>
    </div>
  )
}
