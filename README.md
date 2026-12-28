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
import kogo.text.sha256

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
    val token = request.cookie("desk") ?: raise("Sign in first.")
    tx.queryOne<Clerk>(sql"""
        select c.name, c.manager
        from desk_session s join clerk c on c.name = s.clerk
        where s.token_hash = ${sha256(token)}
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

## No exceptions

An exception is a return value that refuses to obey the rules of return
values. A global variable is sneaky extra information into any function,
which makes one function at a time much harder to reason about. An
exception is a sneaky way of returning from one. Kogo has neither. Take
this Kotlin:

```kotlin
fun orderId(text: String): Uuid = Uuid.parse(text)

data class Order(val id: Uuid, val note: String)

fun order(text: String, note: String): Order = Order(orderId(text), note)
```

The signature of `orderId` says `String -> Uuid`. Really it is
`String -> Uuid`, or an `IllegalArgumentException` handed to whoever up
the stack happens to catch it when the text does not parse. Nothing in
`order` shows that it can fail, and the compiler does not know either.
In Kogo it is:

```kotlin
fun orderId(text: String): Either<String, Uuid> = either {
    Uuid.parseOrNull(text) ?: raise("'$text' is not an order id.")
}

data class Order(val id: Uuid, val note: String)

fun order(text: String, note: String): Either<String, Order> = either {
    val id = orderId(text).bind()
    Order(id, note)
}
```

An `Either<String, Uuid>` is an error `String` or a `Uuid`, and `raise`
returns the error. Now it is clear that `orderId` might choke on its
text. And `order` is not allowed to fudge that: it cannot touch the
`Uuid` until it says what happens when there isn't one. The `.bind()` is
how it says so: "if `orderId` gave me an error string, stop here and
hand it up the chain."

This would be just more annoying housekeeping, but for four facts:

- **Agents write it very happily.** People struggle to annotate every
  function and to keep their Lefts (here the error `String`) from their
  Rights (the `Uuid`), but agents love a type system.
- **The compiler catches the leak.** You want it to catch as many errors
  as it can, and Kotlin's cannot tell you of this one. Leave off the
  `.bind()` in `order`, and Kogo's says:
  `this is an Either<String, Uuid> where a Uuid is wanted`.
- **An agent hears of it without running your program.** It can run it,
  it can churn out Python and add lots of tests. But compile-time errors
  are gold: they catch oversights like "nobody cares what happens if we
  are sent an order id that is not a UUID". You are forced to write what
  happens *locally*, right where you use the `Uuid`, not in some
  far-away exception handler.
- **You need not look inside `orderId` to see that it can fail.** The
  `.bind()` says "if this fails, return the error string we got". It is
  right in front of you (really, the agent) all the time.

What no signature shows is a bug. `error("why")`, a failed `check`, an
index out of range or a SQL statement Postgres refuses is a panic, and a
function with no `Either` can still have one. No code can catch it: the
server rolls the transaction back, logs the panic and answers 500.

`Either`, `either`, `raise` and `bind` are the names of Arrow, a Kotlin
library. There they are a choice: any call may still throw, and an
`Either` you drop compiles. Kogo has no `throw` and no `try`, and an
`Either` you drop is an error.

## No locks

Your server gets two requests at the same moment. In most languages
that's your problem: they share memory, and you keep them apart with a
lock, if you remembered. Forget one and you have a race, which passes
all your tests and then bites on a busy Friday.

Kogo has no locks, threads or channels, because there is nothing to
lock. Nothing in a Kogo program changes and there are no globals, so
two requests can't tread on each other. They only meet in Postgres, and
sorting that out is Postgres's day job.

Say two clerks grab the last room at once:

```kotlin
data class CheckIn(val room: Int, val guest: String)

fun checkIn(tx: SerializableTx, input: CheckIn): Either<String, Unit> = either {
    val taken = tx.exists(sql"select 1 from stay where room = ${input.room} and left_at is null")
    ensure(!taken) { "Room ${input.room} is taken." }
    tx.execute(sql"insert into stay (room, guest) values (${input.room}, ${input.guest})")
}
```

Look, then book. Normally that's a race and both clerks get the room.
Not here: the `SerializableTx` has Postgres spot that the two crossed
and throw one out. The server runs the loser again from the top, this
time the room shows as taken, and that clerk is told "Room 7 is taken."
You wrote no lock and no retry loop.

Two things keep this honest. A function that looks without locking
says so by taking a `SerializableTx`; hand it a plain `Tx` and it won't
compile. And since anything might run twice, you can't send mail or
charge a card inside a transaction: the compiler stops you.

The price is that a busy row gets rerun now and then. That costs time,
never a wrong answer.

## From Rust or Go

Do you love Rust but are sick of slow compile times? Is the type
checking slightly too close to puritanical? Do you like a compiled
binary but don't want to be juggling pointers and doing manual error
handling? Maybe you'd like Kogo.

- **The build is Go's.** cusoon2, the first application ported to
  Kogo, is about 30,000 lines of it. `kogo check`, `kogo emit` and
  `go build` make its binary in 13 s from an empty build cache, and in
  3.5 s after a one-line edit, on 8 cores (`decisions.md`, DEV-1874).
- **What the checker holds you to.** An `Either` is handled, a
  `when` covers every case, `null` goes only where a type says `T?`,
  and SQL fits the schema (Checkability and No exceptions, above). It
  has no lifetimes, ownership or borrow checker: Kogo is
  garbage-collected, as Go is.
- **No pointers.** A data class is a value: its properties are all
  `val`, `copy` makes a changed one, and `==` compares what it holds.
  Lists, sets and maps are immutable (`spec.md`, section 3).
- **No locks, no channels.** Requests run at once and meet only in
  Postgres (No locks, above). There is no `go`, no `Mutex`, and no
  `Send` or `Sync` to satisfy.
- **No `if err != nil`.** A function that can fail answers an
  `Either`, and `.bind()` hands its error up (No exceptions, above).

## What else it gives

- **Kotlin's syntax and names.** Each means what it means in Kotlin,
  or Kogo refuses it, but for one known gap, between two declarations
  of one name (`decisions.md`, DEV-2354).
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
bin/kogo migrate <dir>             # the migrations in dir, to the database
bin/kogo schema <app> <file>       # schema.kg: a data class for each table
```

It needs Postgres 18 or later and a UTF8 database: a program with a
`sql"""` literal is checked against the one `DATABASE_URL` names.
`-ext <dir>` after a command's name adds an application's binding files.
`doc/commands.md` has each command in full, and the flip script,
`flips/flips.py`, which lists the comparisons no test stands on.

## Where to read

- `spec.md` and `spec/`: the whole language, v0. `spec.md` begins
  with a map.
- `prelude/*.kg`: the library, a file for each `kogo.` package.
- `examples/`: a program for each form.
- `doc/design.md`: principles and how it compiles.
- `decisions.md`, up to 28 Dec 2026, and `decisions/` since: what was
  decided and why.
- `kotlin/README.md`: the check against kotlinc.
- [`SECURITY.md`](SECURITY.md): how to report a hole, in private.

Copyright 2026 Gregory Tod. Licensed under the Apache License,
Version 2.0, as Kotlin is: see `LICENSE`.

Kotlin® is a registered trademark of the Kotlin Foundation. Kogo is not
affiliated with or endorsed by JetBrains or the Kotlin Foundation.
