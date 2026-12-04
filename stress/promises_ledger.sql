-- What must hold of the ledger (DEV-1566), written before the first
-- round. Each is a query over the ledger's tables and the clients' own
-- log of every call and its answer (client_call) that returns no row
-- while the promise holds. A block begins
-- "-- @<id> <where the promise is made> | <the promise>".

-- @L01 15.3 An answer commits it, a refusal rolls it back | The ledger's total is unchanged
select sum(balance_cents) as total, sum(opening_cents) as opened from account
having sum(balance_cents) <> sum(opening_cents);

-- @L02 15.3 one transaction; 10.7 rolls back on a failure or a panic | Each transfer is applied whole or not at all: every balance is its opening and its transfers
select a.id, a.balance_cents from account a
where a.balance_cents <> a.opening_cents
    + coalesce((select sum(cents) from transfer t where t.to_id = a.id), 0)
    - coalesce((select sum(cents) from transfer t where t.from_id = a.id), 0);

-- @L03 15.3 a rerun on a serialization failure or a deadlock; 10.7 SerializableTx reads with no lock | No account goes below its floor, which the operation refuses
select id, balance_cents from account where balance_cents < 0;

-- @L04 15.3 An answer commits it; 15.5 the operation answered, 200 | A transfer answered ok is made, as sent, and stays made
select c.n, c.id from client_call c
where c.outcome = 'ok'
  and not exists (select from transfer t where t.id = c.id and t.from_id = c.from_id and t.to_id = c.to_id and t.cents = c.cents);

-- @L05 15.3 A refusal rolls it back, so a refused request has changed nothing | A transfer is made only where some call of it was answered ok or left in doubt
select t.id from transfer t
where not exists (select from client_call c where c.id = t.id and c.outcome in ('ok', 'unknown'));

-- @L06 15.3 on a rerun the operation is called again from the start | A transfer answered ok is answered so once, and "already made" is said only of one that is
select c.id, count(*) from client_call c where c.outcome = 'ok' group by c.id having count(*) > 1
union all
select c.id, 0 from client_call c
where c.outcome = 'refused' and c.message = 'already made' and not exists (select from transfer t where t.id = c.id);

-- @L07 15.5 Nothing a caller can cause is a panic; a client that leaves, a database that is down are no panic | No call is answered 500, or anything but ok, refused, 503 or nothing
select c.n, c.outcome, c.message from client_call c where c.outcome not in ('ok', 'refused', 'unknown');

-- @L08 15.5 the operation refused: its words | A refusal is one of the operation's own, for what was sent
select c.n, c.message from client_call c
where c.outcome = 'refused' and not (
       c.message = 'too little' or c.message = 'already made'
    or c.message = 'A transfer moves something.' and c.cents <= 0
    or c.message = 'A transfer is between two accounts.' and c.from_id = c.to_id
    or c.message = 'There is no account 99.' and c.to_id = 99);

-- @L09 10.7 db.tx commits when the block finishes; 15.3 one it has committed stays | A try that an answered call noted in its own transaction stays, whatever the transfer came to
select c.n, c.outcome from client_call c
where c.op = 'transferNoted' and c.outcome in ('ok', 'refused')
  and not exists (select from attempt a where a.id = c.id);

-- @L10 10.7 the block is rerun on a deadlock and once on a unique violation, and on nothing else | A try is noted at most once for each call
select a.id, a.tries from attempt a
where a.tries > (select count(*) from client_call c where c.id = a.id and c.op = 'transferNoted');
