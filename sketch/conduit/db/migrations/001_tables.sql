-- Conduit's tables. Every time is written by the program, from the
-- clock it is handed: no column has a default.

-- crypt() and gen_salt() hash a password (HOLE: the password, in the
-- sketch's README: the choice is Greg's).
create extension if not exists pgcrypto;

-- A person who signed up. username and email are names a person goes
-- by, and can change, so nothing points at them.
create table person (
    id            uuid primary key,
    username      text not null unique check (btrim(username) <> ''),
    email         text not null unique check (email ~ '^[^@[:space:]]+@[^@[:space:]]+\.[^@[:space:]]+$'),
    password_hash text not null,
    bio           text,  -- null where the person wrote none, never ''
    image         text,  -- null where the person gave none, never ''
    created_at    timestamptz not null
);

-- A signed-in browser: the token is its cookie, found by =.
create table session (
    token      text primary key,
    person_id  uuid not null references person on delete cascade,
    expires_at timestamptz not null
);

create table article (
    id          uuid primary key,
    slug        text not null unique,
    title       text not null check (btrim(title) <> ''),
    description text not null check (btrim(description) <> ''),
    body        text not null check (btrim(body) <> ''),
    author_id   uuid not null references person,
    created_at  timestamptz not null,
    updated_at  timestamptz not null
);
create index article_author on article (author_id);
create index article_newest on article (created_at desc, id);

create table tag (
    id   uuid primary key,
    name text not null unique check (btrim(name) <> '')
);

-- An article's tags, in the order its author gave them.
create table article_tag (
    article_id uuid not null references article on delete cascade,
    tag_id     uuid not null references tag,
    position   integer not null,
    primary key (article_id, tag_id),
    unique (article_id, position)
);
create index article_tag_tag on article_tag (tag_id);

create table favorite (
    person_id  uuid not null references person,
    article_id uuid not null references article on delete cascade,
    primary key (person_id, article_id)
);
create index favorite_article on favorite (article_id);

create table follow (
    follower_id uuid not null references person,
    followee_id uuid not null references person,
    primary key (follower_id, followee_id),
    check (follower_id <> followee_id)
);

create table comment (
    id         uuid primary key,
    article_id uuid not null references article on delete cascade,
    author_id  uuid not null references person,
    body       text not null check (btrim(body) <> ''),
    created_at timestamptz not null
);
create index comment_article on comment (article_id, created_at);
