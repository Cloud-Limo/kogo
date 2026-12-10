// One article, as far as the editor's round needs it: what it says,
// and its author's Edit and Delete, shown where the server's answer
// says the reader may (canEdit). Comments and following are not
// sketched.
import { useState } from 'react'
import type { User } from '../api/conduit'
import { call, useAsk } from '../api/call'
import { Link, go } from '../route'
import { Refusal, avatar } from '../App'

export function ArticlePage({ user, slug }: { user: User | null; slug: string }) {
  const [answer, again] = useAsk('article', { slug })
  const [refusal, setRefusal] = useState<string>()
  if (answer === undefined) return null
  if (!answer.ok) return <div className="article-page container page"><Refusal words={answer.refusal} /></div>
  const article = answer.value
  async function remove() {
    const done = await call('deleteArticle', { slug })
    if (done.ok) go('/')
    else setRefusal(done.refusal)
  }
  async function favourite() {
    if (user === null) return go('/login')
    const done = await call(article.favorited ? 'unfavorite' : 'favorite', { slug })
    if (done.ok) again()
    else setRefusal(done.refusal)
  }
  const author = `/profile/${article.author.username}`
  return (
    <div className="article-page">
      <div className="banner">
        <div className="container">
          <h1>{article.title}</h1>
          <div className="article-meta">
            <Link href={author}><img src={avatar(article.author.image)} /></Link>
            <div className="info">
              <Link href={author} className="author">{article.author.username}</Link>
              <span className="date">{article.createdAt}</span>
            </div>
            {article.canEdit ? (
              <>
                <Link className="btn btn-sm btn-outline-secondary" href={`/editor/${slug}`}><i className="ion-edit"></i> Edit Article</Link>
                <button className="btn btn-sm btn-outline-danger" onClick={remove}><i className="ion-trash-a"></i> Delete Article</button>
              </>
            ) : (
              <button className={`btn btn-sm ${article.favorited ? 'btn-primary' : 'btn-outline-primary'}`} onClick={favourite}>
                <i className="ion-heart"></i>&nbsp; {article.favorited ? 'Unfavorite' : 'Favorite'} Article <span className="counter">({article.favoritesCount})</span>
              </button>
            )}
          </div>
        </div>
      </div>
      <div className="container page">
        <Refusal words={refusal} />
        <div className="row article-content">
          <div className="col-md-12">
            {article.body.split(/\n\s*\n/).map((p, i) => <p key={i}>{p}</p>)}
            <ul className="tag-list">
              {article.tagList.map(t => <li key={t} className="tag-default tag-pill tag-outline">{t}</li>)}
            </ul>
          </div>
        </div>
      </div>
    </div>
  )
}
