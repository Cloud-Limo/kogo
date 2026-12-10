// Sign up and sign in: Conduit's two forms, one call each. Nothing is
// checked before the call; the server's refusal is shown.
import { useState, type FormEvent } from 'react'
import { call } from '../api/call'
import { Link } from '../route'
import { Refusal } from '../App'

export function Auth({ signUp, signedIn }: { signUp: boolean; signedIn: () => void }) {
  const [refusal, setRefusal] = useState<string>()
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    const field = (name: string) => String(form.get(name) ?? '')
    const answer = signUp
      ? await call('register', { username: field('username'), email: field('email'), password: field('password') })
      : await call('signIn', { email: field('email'), password: field('password') })
    if (answer.ok) signedIn()
    else setRefusal(answer.refusal)
  }
  return (
    <div className="auth-page">
      <div className="container page">
        <div className="row">
          <div className="col-md-6 offset-md-3 col-xs-12">
            <h1 className="text-xs-center">{signUp ? 'Sign up' : 'Sign in'}</h1>
            <p className="text-xs-center">
              {signUp ? <Link href="/login">Have an account?</Link> : <Link href="/register">Need an account?</Link>}
            </p>
            <Refusal words={refusal} />
            <form onSubmit={submit}>
              {signUp && (
                <fieldset className="form-group">
                  <input className="form-control form-control-lg" type="text" name="username" placeholder="Username" />
                </fieldset>
              )}
              <fieldset className="form-group">
                <input className="form-control form-control-lg" type="text" name="email" placeholder="Email" />
              </fieldset>
              <fieldset className="form-group">
                <input className="form-control form-control-lg" type="password" name="password" placeholder="Password" />
              </fieldset>
              <button className="btn btn-lg btn-primary pull-xs-right" type="submit">{signUp ? 'Sign up' : 'Sign in'}</button>
            </form>
          </div>
        </div>
      </div>
    </div>
  )
}
