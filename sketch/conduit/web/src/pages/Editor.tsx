// The editor: makes an article, or changes its author's own. Nothing
// is checked before the call; the server's refusal is shown.
import { useEffect, useState, type KeyboardEvent } from 'react'
import type { Draft, User } from '../api/conduit'
import { call, useAsk } from '../api/call'
import { go } from '../route'
import { Refusal } from '../App'

export function Editor({ user, slug }: { user: User | null; slug: string | null }) {
  useEffect(() => {
    if (user === null) go('/login')
  }, [user])
  if (user === null) return null
  return slug === null ? <Form slug={null} start={{ title: '', description: '', body: '', tagList: [] }} /> : <Existing slug={slug} />
}

function Existing({ slug }: { slug: string }) {
  const [article] = useAsk('article', { slug })
  if (article === undefined) return null
  if (!article.ok) return <div className="editor-page container page"><Refusal words={article.refusal} /></div>
  const { title, description, body, tagList } = article.value
  return <Form slug={slug} start={{ title, description, body, tagList }} />
}

function Form({ slug, start }: { slug: string | null; start: Draft }) {
  const [draft, setDraft] = useState(start)
  const [tag, setTag] = useState('')
  const [refusal, setRefusal] = useState<string>()
  const set = (key: 'title' | 'description' | 'body') => (e: { target: { value: string } }) => setDraft({ ...draft, [key]: e.target.value })
  function addTag(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key !== 'Enter') return
    e.preventDefault()
    setDraft({ ...draft, tagList: [...draft.tagList, tag] })
    setTag('')
  }
  const removeTag = (i: number) => setDraft({ ...draft, tagList: draft.tagList.filter((_, j) => j !== i) })
  async function publish() {
    const answer = slug === null ? await call('createArticle', draft) : await call('updateArticle', { slug, draft })
    if (answer.ok) go(`/article/${answer.value.slug}`)
    else setRefusal(answer.refusal)
  }
  return (
    <div className="editor-page">
      <div className="container page">
        <div className="row">
          <div className="col-md-10 offset-md-1 col-xs-12">
            <Refusal words={refusal} />
            <form onSubmit={e => e.preventDefault()}>
              <fieldset>
                <fieldset className="form-group">
                  <input type="text" name="title" className="form-control form-control-lg" placeholder="Article Title" value={draft.title} onChange={set('title')} />
                </fieldset>
                <fieldset className="form-group">
                  <input type="text" name="description" className="form-control" placeholder="What's this article about?" value={draft.description} onChange={set('description')} />
                </fieldset>
                <fieldset className="form-group">
                  <textarea name="body" className="form-control" rows={8} placeholder="Write your article" value={draft.body} onChange={set('body')} />
                </fieldset>
                <fieldset className="form-group">
                  <input type="text" className="form-control" placeholder="Enter tags" value={tag} onChange={e => setTag(e.target.value)} onKeyDown={addTag} />
                  <div className="tag-list">
                    {draft.tagList.map((t, i) => (
                      <span key={i} className="tag-default tag-pill">
                        <i className="ion-close-round" onClick={() => removeTag(i)}>×</i> {t}
                      </span>
                    ))}
                  </div>
                </fieldset>
                <button className="btn btn-lg pull-xs-right btn-primary" type="button" onClick={publish}>
                  Publish Article
                </button>
              </fieldset>
            </form>
          </div>
        </div>
      </div>
    </div>
  )
}
