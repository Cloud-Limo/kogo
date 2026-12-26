#!/usr/bin/env bash
# Builds the stress run's programs into a directory, with the depot's
# effects at the attempts given and its alert in one of two forms
# (DEV-2226): desk, an action fun that tells an outside service once
# the row's failing has committed, as DEV-1566 ran; or tx, a fun that
# takes a Tx and writes desk_note in the transaction that fails the row
# (spec 18.4, The alert; DEV-1583).
#
#   stress/build.sh <attempts> desk|tx <bin dir>
#
# It emits stress/kg again, changed for the build, against the database
# of DATABASE_URL, which holds stress/schema.sql; stress/gen is left as
# the last build made it.
set -euo pipefail
cd "$(dirname "$0")/.."
attempts=$1 alert=$2 bin=$3
kg=$(mktemp -d)
trap 'rm -rf "$kg"' EXIT
cp stress/kg/*.kg "$kg/"
sed -i "s/^    attempts  3$/    attempts  $attempts/" "$kg/depot.kg"
if [ "$alert" = tx ]; then
    sed -i 's/^work depot alertedBy tellTheDesk {$/work depot alertedBy noteForTheDesk {/' "$kg/depot.kg"
    cat >> "$kg/depot.kg" <<'KG'

// The alert as a row, written in the transaction that fails the row.
fun noteForTheDesk(tx: Tx, env: DepotEnv, alert: Alert): Either<String, Unit> = either {
    tx.execute(sql"insert into desk_note (queue, row_id, row, cause) values (${alert.queue}, ${alert.id}, ${alert.row}, ${alert.cause})")
    Unit
}
KG
fi
go build -o "$bin/kogo" ./cmd/kogo
rm -rf stress/gen
"$bin/kogo" emit "$kg" stress/gen
go build -race -o "$bin/" ./stress/courier ./stress/depotd
go build -o "$bin/harness" ./stress/harness
