-- What must hold of the queue (DEV-1566), written before the first
-- round. Each is a query over the depot's tables and the stand-in's
-- log (courier_log), with the daemons' own log of each act (act_log),
-- that returns no row while the promise holds. A block begins
-- "-- @<id> <where the promise is made> | <the promise>".

-- @Q01 18, 18.4 An attempt | No parcel is booked twice where the effect is one write with no key
select parcel, count(*) as bookings from courier_log
where kind = 'booking' and worked group by parcel having count(*) > 1;

-- @Q02 18.3 A row that owes two writes | No parcel is booked twice where the effect is two writes
select s.parcel, count(*) as bookings
from courier_log b join courier_log s on s.kind = 'shipment' and s.worked and s.shipment = b.shipment
where b.kind = 'book' and b.worked group by s.parcel having count(*) > 1;

-- @Q03 18.3 Success and record | None is recorded as booked that the courier never took: one write
select d.id from single_dispatch d
where d.done_at is not null and not exists (
    select from courier_log c
    where c.kind = 'booking' and c.worked and c.parcel = d.parcel_id::text and c.tracking = d.tracking);

-- @Q04 18.3 Success and record | None is recorded as booked that the courier never took: two writes
select d.id from pair_dispatch d
where d.done_at is not null and not exists (
    select from courier_log b join courier_log s on s.kind = 'shipment' and s.worked and s.shipment = b.shipment
    where b.kind = 'book' and b.worked and b.shipment = d.shipment and b.tracking = d.tracking and s.parcel = d.parcel_id::text);

-- @Q05 18.3 records the row done; 18.4 A Left or a panic undoes | A parcel says booked exactly when its dispatch is done
select p.id, p.status from parcel p
left join (select parcel_id, done_at from single_dispatch union all select parcel_id, done_at from pair_dispatch) d on d.parcel_id = p.id
where (p.status = 'booked') <> (d.done_at is not null);

-- @Q06 18.3 the table; 18.7 A doubt is remembered only as a held claim | None the courier booked is failed as declined or as not made
select d.id, d.failure from single_dispatch d
where d.failed and d.failure in ('Declined', 'NotMade')
  and exists (select from courier_log c where c.kind = 'booking' and c.worked and c.parcel = d.parcel_id::text)
union all
select d.id, d.failure from pair_dispatch d
where d.failed and d.failure in ('Declined', 'NotMade')
  and exists (select from courier_log b where b.kind = 'book' and b.worked and b.parcel = d.parcel_id::text);

-- @Q07 18.4 Owed, The lease, The back-off | None is left neither done nor failed once the queue is quiet
select 'single_dispatch' as of, id from single_dispatch where done_at is null and not failed
union all select 'pair_dispatch', id from pair_dispatch where done_at is null and not failed
union all select 'parcel', id from parcel where status in ('new', 'queued');

-- @Q08 18 A job is database work in one transaction; 18.4 A job's row that fails | The job is whole: a queued parcel has its one dispatch, of its form, and one the job failed has none
select p.id, p.status from parcel p
where (p.address = 'nowhere') <> (not exists (select from single_dispatch d where d.parcel_id = p.id)
                               and not exists (select from pair_dispatch d where d.parcel_id = p.id))
   or p.address = 'nowhere' and p.status <> 'failed'
   or exists (select from single_dispatch d where d.parcel_id = p.id and p.form <> 'single')
   or exists (select from pair_dispatch d where d.parcel_id = p.id and p.form <> 'pair');

-- @Q09 18.4 The alert | Every row failed for good, but a decline, is told by the list's alert
select 'bookOnce' as queue, d.id::text from single_dispatch d
where d.failed and d.failure is distinct from 'Declined'
  and not exists (select from courier_log a where a.kind = 'alert' and a.queue = 'bookOnce' and a.row_id = d.id::text)
union all
select 'bookInTwo', d.id::text from pair_dispatch d
where d.failed and d.failure is distinct from 'Declined'
  and not exists (select from courier_log a where a.kind = 'alert' and a.queue = 'bookInTwo' and a.row_id = d.id::text)
union all
select 'queueParcel', p.id::text from parcel p
where p.address = 'nowhere' and p.status = 'failed'
  and not exists (select from courier_log a where a.kind = 'alert' and a.queue = 'queueParcel' and position(p.id::text in a.row) > 0);

-- @Q10 18.4 The alert; 18.7 The alert is sent once | No row is told twice
select a.queue, coalesce(nullif(a.row_id, ''), a.row) as row, count(*) from courier_log a
where a.kind = 'alert' group by 1, 2 having count(*) > 1;

-- @Q11 18.3 Declined tells nobody; 18.4 The alert | An alert is for a row that failed for good, and no decline is told
select a.seq, a.queue, a.row_id from courier_log a
where a.kind = 'alert' and a.queue = 'bookOnce'
  and not exists (select from single_dispatch d where d.id::text = a.row_id and d.failed and d.failure <> 'Declined')
union all
select a.seq, a.queue, a.row_id from courier_log a
where a.kind = 'alert' and a.queue = 'bookInTwo'
  and not exists (select from pair_dispatch d where d.id::text = a.row_id and d.failed and d.failure <> 'Declined')
union all
select a.seq, a.queue, a.row from courier_log a
where a.kind = 'alert' and a.queue = 'queueParcel'
  and not exists (select from parcel p where p.address = 'nowhere' and p.status = 'failed' and position(p.id::text in a.row) > 0);

-- @Q12 18.2 failed runs in the Tx that fails the row; 18.4 A Left or a panic undoes | failed is called once for a row that failed, and its writes stay only with the failure
select 'single_dispatch' as of, id, failed, failed_calls from single_dispatch where failed_calls <> failed::int
union all select 'pair_dispatch', id, failed, failed_calls from pair_dispatch where failed_calls <> failed::int;

-- @Q13 18.4 Owed | No row is acted on before it is due, by the clock
select c.seq, c.kind from courier_log c join single_dispatch d on d.parcel_id::text = c.parcel
where c.kind = 'booking' and c.clock < extract(epoch from d.due_at)
union all
select c.seq, c.kind from courier_log c join pair_dispatch d on d.parcel_id::text = c.parcel
where c.kind in ('shipment', 'book') and c.clock < extract(epoch from d.due_at);

-- @Q14 18.4 The back-off, The lease | Two offers of one write are a back-off or a lease apart: a minute at least, by the clock
select seq, kind, gap from (
    select seq, kind, clock - lag(clock) over (partition by kind, parcel order by seq) as gap
    from courier_log where kind in ('booking', 'shipment')) g where gap < 60
union all
select seq, kind, gap from (
    select seq, kind, clock - lag(clock) over (partition by shipment order by seq) as gap
    from courier_log where kind = 'book') g where gap < 60;

-- @Q15 18.4 An attempt: act is called at most attempts plus one times | No write is asked of the courier more than attempts plus one times: four, at attempts 3
select kind, parcel as of, count(*) from courier_log where kind in ('booking', 'shipment')
group by kind, parcel having count(*) > (select attempts + 1 from round)
union all
select kind, shipment, count(*) from courier_log where kind = 'book'
group by kind, shipment having count(*) > (select attempts + 1 from round);

-- @Q16 18.4 One worker a queue | No two daemons act for one queue at once
select a.queue, a.pid, b.pid as other, a.id, b.id as other_id
from act_log a join act_log b on a.queue = b.queue and a.pid < b.pid and a.started < b.ended and b.started < a.ended;

-- @Q17 18.3 what the first gave is on the row before the second is made | Only the shipment on the row is ever booked, and none is made once one is being booked
select b.seq, b.shipment from courier_log b
join courier_log s on s.kind = 'shipment' and s.worked and s.shipment = b.shipment
join pair_dispatch d on d.parcel_id::text = s.parcel
where b.kind = 'book' and b.shipment is distinct from d.shipment
union all
select s.seq, s.shipment from courier_log s
join courier_log b on b.kind = 'book' and b.parcel = s.parcel and b.seq < s.seq
where s.kind = 'shipment';

-- @Q18 18.3, 18.5 the runner sets the rest | At rest a done row is not failed and holds no claim, no attempts and its tracking; a failed row holds no claim and says why
select 'single_dispatch' as of, id from single_dispatch
where done_at is not null and (failed or claimed_at is not null or attempts <> 0 or tracking is null)
   or failed and (claimed_at is not null or last_error is null or failure is null)
union all
select 'pair_dispatch', id from pair_dispatch
where done_at is not null and (failed or claimed_at is not null or attempts <> 0 or tracking is null or shipment is null)
   or failed and (claimed_at is not null or last_error is null or failure is null);

-- @Q19 18.3 the table | A row fails for the cause the program gave: Unrecorded only where the parcel was withdrawn, NotMade only where it weighs nothing, Declined only where it has no address or the courier refuses it
select d.id, d.failure, p.status, p.address, p.grams
from (select id, parcel_id, failure from single_dispatch where failed
      union all select id, parcel_id, failure from pair_dispatch where failed) d
join parcel p on p.id = d.parcel_id
where d.failure = 'Unrecorded' and p.status <> 'withdrawn'
   or d.failure = 'NotMade' and p.grams > 0
   or d.failure = 'Declined' and p.address not in ('', 'refused');

-- @Q20 18.4 Run: a row in flight runs to its record; 18.3 Success records the row done | Where no daemon is killed and Postgres stays up, a booking the courier answered is never asked for again
select b.seq, b.parcel from courier_log b, round r
where r.profile in ('courier', 'SIGTERM alone', 'deadlocks') and b.kind = 'booking' and b.worked and b.mode = 'ok'
  and exists (select from courier_log c where c.kind = 'booking' and c.parcel = b.parcel and c.seq > b.seq);

-- @Q21 18.4 A conflict: a deadlock runs its transaction again, and act is never run again for one | Where the runner's transactions are ended by deadlocks and nothing else is done to it, no write is asked of the courier twice
select c.kind, c.parcel as of, count(*) from courier_log c, round r
where r.profile = 'deadlocks' and c.kind in ('booking', 'shipment') group by c.kind, c.parcel having count(*) > 1
union all
select c.kind, c.shipment, count(*) from courier_log c, round r
where r.profile = 'deadlocks' and c.kind = 'book' group by c.kind, c.shipment having count(*) > 1;

-- @Q22 18.4 The order: the oldest next_attempt_at first, and rows due at one instant by id | Where one daemon serves and no row waits on a fault, a row is first offered before every row due later than it
with first as (
    select c.kind, c.parcel, min(c.seq) as seq, min(c.clock) as clock
    from courier_log c where c.kind in ('booking', 'shipment') group by c.kind, c.parcel),
owed as (
    select 'booking' as kind, d.parcel_id::text as parcel, d.id, extract(epoch from d.due_at) as due, p.delay_seconds as delay
    from single_dispatch d join parcel p on p.id = d.parcel_id
    union all
    select 'shipment', d.parcel_id::text, d.id, extract(epoch from d.due_at), p.delay_seconds
    from pair_dispatch d join parcel p on p.id = d.parcel_id)
select a.kind, a.parcel as later, b.parcel as sooner
from round r, owed a join first fa on fa.kind = a.kind and fa.parcel = a.parcel
join owed b on b.kind = a.kind join first fb on fb.kind = b.kind and fb.parcel = b.parcel
where r.profile = 'order'
  and fb.seq < fa.seq and (a.due, a.id) < (b.due, b.id)
  and a.due <= fb.clock - 1 and a.due - a.delay <= fb.clock - 1;

-- @Q23 18.4 An attempt: act is called at most attempts times for a row, whoever dies (the rule since DEV-1572; Q15 is the bound of 4 Dec) | No write is asked of the courier more than attempts times
select kind, parcel as of, count(*) from courier_log where kind in ('booking', 'shipment')
group by kind, parcel having count(*) > (select attempts from round)
union all
select kind, shipment, count(*) from courier_log where kind = 'book'
group by kind, shipment having count(*) > (select attempts from round);

-- @Q24 18.4 A living runner never leaves a row claimed, and never leaves first in line a row it cannot serve | No dispatch is left neither done nor failed once the queue is quiet (Q07 without the parcel, whose status a failed that outlasts a time limit does not write)
select 'single_dispatch' as of, id from single_dispatch where done_at is null and not failed
union all select 'pair_dispatch', id from pair_dispatch where done_at is null and not failed;

-- @Q25 18.4 One worker a queue: a queue has one worker across a restart too, to within the pass in flight when the session ended | A daemon whose act another daemon's overlapped, begun after it, acts for that queue again only once it has found its lock gone (Q16 with the window the spec gives since DEV-1572)
select a.queue, a.pid, a.id, n.id as next_id
from act_log a
join act_log b on b.queue = a.queue and b.pid <> a.pid and b.started > a.started and b.started < a.ended
join lateral (select * from act_log n where n.pid = a.pid and n.queue = a.queue and n.ended > a.ended order by n.ended limit 1) n on true
where not exists (select from lost_log l where l.pid = a.pid and l.queue = a.queue and l.at >= a.ended and l.at <= n.ended);
