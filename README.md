# Kogo

A small language in Kotlin®'s syntax that compiles to Go, for Postgres
backends that serve web front ends. SQL is written as SQL and checked
against the real schema at build time.

Kogo has no global state and no objects: just data classes and
functions, and a function can touch only what it is handed. It is
made to be written by an LLM and checked by a person.

```kotlin
package hello

import kogo.rpc.Request

// The list: what a browser may call, and who may call it.
api reception checkedBy fromOurPage {
    hello  gatedBy signedIn
}

data class Env(val origin: String)

data class Clerk(val name: String, val manager: Boolean)

data class Hello(val name: String?)

data class Greeting(val text: String, val clerk: String)

// The check runs before every operation of the list.
fun fromOurPage(tx: Tx, env: Env, request: Request): Either<String, Unit> = either {
    ensure(request.header("Origin") == env.origin) { "Open the desk's page first." }
}

// The gate finds out who is asking, or refuses. The query fills a
// Clerk by column name.
fun signedIn(tx: SerializableTx, env: Env, request: Request): Either<String, Clerk> = either {
    val token = Uuid.parseOrNull(request.cookie("desk") ?: "") ?: raise("Sign in first.")
    tx.queryOne<Clerk>(sql"""
        select c.name, c.manager
        from desk_session s join clerk c on c.name = s.clerk
        where s.token = $token
    """) ?: raise("Sign in first.")
}

// The work is handed what the gate found, and nothing else.
fun hello(env: Env, clerk: Clerk, input: Hello): Either<String, Greeting> = either {
    Greeting("Hello, ${input.name ?: "world"}!", clerk.name)
}
```

`kogo ts` writes the front end's TypeScript types from the same list,
so a call from the browser is typed end to end.

**Locality.** To follow a function you read it and the signatures of
what it calls. One with no `Clock` cannot read the time, and one with
no `Http` cannot call out. There is no inheritance, so the function
called is the one named. A SQL statement is a constant written where
it runs, never built somewhere else.

**Checkability.** `kogo check` finds a mistake before the program runs
and says where. A SQL query fills a data class by column name, and
Postgres checks each one against the schema, as in Rust's sqlx: a
wrong column name or type does not build, and each column is typed
null or not null. A `when` must cover every case. Each error is one
line of JSON with its file, line and column.

## One name, from the page to the function

The example's list has one row: `hello  gatedBy signedIn`. Both names
are functions. `signedIn` is the gate, which finds out who is asking;
`hello` is the work, called with what the gate answered. A row has no
separate field for which function to run: the name is used twice, as
the row of the list and as the function called once the gate is passed.

The same name then goes two places further:

- **On the wire** it is the operation's name. The browser posts to
  `hello`, under a path your server chooses, as `/rpc/hello`.
- **In TypeScript** it is the key in the types `kogo ts` writes:
  `hello: {input: Hello; value: Greeting}`. The client that calls
  `fetch` is yours, a few lines typed by that file.

So a search for the name finds the page, the list and the function.
Rename the function, and the list does not compile until its row
follows. Run `kogo ts` again, and the page does not compile until it
follows too.

The compiler also checks that a row's two functions fit: `signedIn`
answers a `Clerk`, and that is the very type `hello` takes second. Name
a gate that answers another type, and the row does not compile. Two
gates that both answer a `Clerk` do swap without an error: that change
shows in what `kogo table` prints. And the gate guards the browser's
way in alone: code of the program that has a `Clerk` may call `hello`.

If you know tRPC, the idea is the same. There the server is TypeScript
too, so nothing is generated and an editor jumps from the call to the
procedure. Here the types are a generated file, and each row must say
who may call it: one with neither a gate nor `ungated` does not compile.

## What else it gives

- **Kotlin's syntax and names.** Each means what it means in Kotlin,
  or Kogo refuses it.
- **A table a reviewer reads.** `kogo table` prints each operation
  with its gate and what it reads, writes and calls.
- **No outside write inside a transaction.** An `action fun` runs with
  none open; a worker's `job` and `effect` are forms of the language.
- **One Go binary, no JVM.** Tests are part of the language and run
  on real Postgres, each rolled back.

## Using it

```
mise exec -- go build -o bin/kogo ./cmd/kogo
bin/kogo check <dir>               # errors, one JSON object a line
bin/kogo emit  <dir> <out>         # Go, one package for each Kogo package
bin/kogo ts    <dir> <out>         # TypeScript types for each api list
bin/kogo table <dir> <file>        # the table a reviewer reads
bin/kogo test  <dir> <out> <main>  # the tests, each in its own transaction
```

It needs Postgres 18 or later: a program with a `sql"""` literal is
checked against the database `DATABASE_URL` names. `-ext <dir>` after
a command's name adds an application's binding files.
`doc/commands.md` has each command in full.

## Where to read

- `spec.md` and `spec/`: the whole language, v0. `spec.md` begins
  with a map.
- `prelude/*.kg`: the library, a file for each `kogo.` package.
- `examples/`: a program for each form.
- `doc/design.md`: principles and how it compiles.
- `decisions.md`: what was decided and why.
- `doc/roadmap.md`: what is built and what comes next.
- `kotlin/README.md`: the check against kotlinc.

Copyright 2026 Gregory Tod. Licensed under the Apache License,
Version 2.0, as Kotlin is: see `LICENSE`.

Kotlin® is a registered trademark of the Kotlin Foundation. Kogo is not
affiliated with or endorsed by JetBrains or the Kotlin Foundation.
