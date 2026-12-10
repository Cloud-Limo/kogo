// The one calling layer: every call to the server goes through it
// (doc/way.md, Front end). A call is a POST of JSON to the operation's
// name under /api, typed by conduit.ts, which kogo ts writes from the
// list. It ends one of three ways: an answer; a refusal, whose words
// the page shows; or a failure that is not the page's, which goes to
// the one place main.tsx wires and leaves the page as it was.
import { useEffect, useState } from 'react'
import type { Conduit, Outcome } from './conduit'

export type Name = keyof Conduit
export type Input<N extends Name> = Conduit[N]['input']
export type Value<N extends Name> = Conduit[N]['value']

// What a call answered: its value, or the server's refusal in words.
export type Answer<T> = { ok: true; value: T } | { ok: false; refusal: string }

let tell = (failure: string) => console.error(failure)

// Where a failure goes: wired once, by main.tsx.
export function onFailure(told: (failure: string) => void) {
  tell = told
}

// A failure is told, and its promise never settles: the page that
// made the call catches nothing, and stays as it was.
function failed<T>(failure: string): Promise<T> {
  tell(failure)
  return new Promise<T>(() => {})
}

// Makes the call once.
export async function call<N extends Name>(name: N, input: Input<N>): Promise<Answer<Value<N>>> {
  let response: Response
  try {
    response = await fetch(`/api/${name}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(input),
    })
  } catch {
    return failed(`${name}: the server could not be reached`)
  }
  if (response.status !== 200) return failed(`${name}: ${response.status} ${await response.text()}`)
  const outcome = (await response.json()) as Outcome<Value<N>>
  return outcome.type === 'ok' ? { ok: true, value: outcome.value } : { ok: false, refusal: outcome.message }
}

// Asks again whenever its input changes, and when again() is called
// after a write: only for what is harmless to repeat. The answer is
// undefined until the server gives one for this input.
export function useAsk<N extends Name>(name: N, input: Input<N>): [Answer<Value<N>> | undefined, () => void] {
  const key = JSON.stringify(input)
  const [round, setRound] = useState(0)
  const [got, setGot] = useState<{ key: string; answer: Answer<Value<N>> }>()
  useEffect(() => {
    let wanted = true
    call(name, JSON.parse(key)).then(answer => wanted && setGot({ key, answer }))
    return () => {
      wanted = false
    }
  }, [name, key, round])
  return [got?.key === key ? got.answer : undefined, () => setRound(n => n + 1)]
}
