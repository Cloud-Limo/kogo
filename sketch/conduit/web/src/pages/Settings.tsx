// A person's own settings, and signing out. Each field is sent as it
// is: the server makes an empty bio or picture none, and keeps the
// password where the field is empty.
import { useEffect, useState, type FormEvent } from 'react'
import type { User } from '../api/conduit'
import { call } from '../api/call'
import { go } from '../route'
import { Refusal } from '../App'

export function Settings({ user, changed }: { user: User | null; changed: () => void }) {
  const [refusal, setRefusal] = useState<string>()
  useEffect(() => {
    if (user === null) go('/login')
  }, [user])
  if (user === null) return null
  async function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    const field = (name: string) => String(form.get(name) ?? '')
    const answer = await call('updateSettings', {
      username: field('username'), email: field('email'), password: field('password'), bio: field('bio'), image: field('image'),
    })
    if (!answer.ok) return setRefusal(answer.refusal)
    changed()
    go(`/profile/${answer.value.username}`)
  }
  async function signOut() {
    const answer = await call('signOut', {})
    if (!answer.ok) return setRefusal(answer.refusal)
    changed()
    go('/')
  }
  return (
    <div className="settings-page">
      <div className="container page">
        <div className="row">
          <div className="col-md-6 offset-md-3 col-xs-12">
            <h1 className="text-xs-center">Your Settings</h1>
            <Refusal words={refusal} />
            <form onSubmit={save}>
              <fieldset>
                <fieldset className="form-group">
                  <input className="form-control" type="text" name="image" placeholder="URL of profile picture" defaultValue={user.image ?? ''} />
                </fieldset>
                <fieldset className="form-group">
                  <input className="form-control form-control-lg" type="text" name="username" placeholder="Your Name" defaultValue={user.username} />
                </fieldset>
                <fieldset className="form-group">
                  <textarea className="form-control form-control-lg" rows={8} name="bio" placeholder="Short bio about you" defaultValue={user.bio ?? ''} />
                </fieldset>
                <fieldset className="form-group">
                  <input className="form-control form-control-lg" type="text" name="email" placeholder="Email" defaultValue={user.email} />
                </fieldset>
                <fieldset className="form-group">
                  <input className="form-control form-control-lg" type="password" name="password" placeholder="New Password" />
                </fieldset>
                <button className="btn btn-lg btn-primary pull-xs-right" type="submit">Update Settings</button>
              </fieldset>
            </form>
            <hr />
            <button className="btn btn-outline-danger" onClick={signOut}>Or click here to logout.</button>
          </div>
        </div>
      </div>
    </div>
  )
}
