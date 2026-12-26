-- The stress programs' tables (DEV-1566): a depot's queue and a ledger.
-- The harness adds its own, for the stand-in's log, in check.sql.

-- A parcel waits to be booked with a courier. form says which effect
-- books it: 'single' in one write, 'pair' in two.
create table parcel (
    id uuid primary key,
    form text not null check (form in ('single', 'pair')),
    address text not null,
    grams integer not null,
    delay_seconds integer not null default 0,
    status text not null default 'new'
);

-- One outside write, with no key.
create table single_dispatch (
    id uuid primary key,
    next_attempt_at timestamptz not null,
    parcel_id uuid not null references parcel,
    done_at timestamptz,
    attempts integer not null default 0,
    claimed_at timestamptz,
    last_error text,
    failed boolean not null default false,
    not_after timestamptz,
    due_at timestamptz not null,
    tracking text,
    failure text,
    failed_calls integer not null default 0
);
create index on single_dispatch (next_attempt_at) where done_at is null;

-- Two outside writes: a shipment made, then booked by its id.
create table pair_dispatch (
    id uuid primary key,
    next_attempt_at timestamptz not null,
    parcel_id uuid not null references parcel,
    done_at timestamptz,
    attempts integer not null default 0,
    claimed_at timestamptz,
    last_error text,
    failed boolean not null default false,
    not_after timestamptz,
    due_at timestamptz not null,
    shipment text,
    tracking text,
    failure text,
    failed_calls integer not null default 0
);
create index on pair_dispatch (next_attempt_at) where done_at is null;

-- The ledger: accounts, and each transfer made between two of them.
create table account (
    id integer primary key,
    opening_cents bigint not null,
    balance_cents bigint not null
);

create table transfer (
    id uuid primary key,
    from_id integer not null references account,
    to_id integer not null references account,
    cents bigint not null check (cents > 0)
);

-- Each try of a transfer that its operation notes in a transaction of
-- its own.
create table attempt (
    id uuid primary key,
    tries integer not null default 1
);

-- Where the alert of the depot's second build, one that takes a Tx,
-- writes (DEV-2226): a row in the transaction that fails the row.
create table desk_note (
    queue text not null,
    row_id text,
    row text not null,
    cause text not null
);
