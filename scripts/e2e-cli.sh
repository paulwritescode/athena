#!/bin/sh
# End-to-end run of every documented athena command (F7 slice 3):
# init, new, migrate, record-types, records, expressions, audit, security,
# user, role, access-log, files, workspace, notifications, ledger, post,
# jobs, events, secrets, rsvp, rules, doctor, completion, version, help, and the
# run and serve servers with health checks. A second flow works only from a
# throwaway repository root (init, new twice, list, use, status, bare migrate
# and migrate --all, config, run from the root and from bin, stop, backup),
# and two read-only checks (athena status and athena list) confirm that the
# user-level home is found when it exists. Nothing writes to the real home.
#
# Throwaway only: a temp HOME, a temp home directory, the test_athena_f7_e2e
# database (dropped afterwards) and loopback ports. Nothing here touches
# the dev database or the real home.
#
# Usage from the repository root, through the suite lock:
#   suite --label "F7 e2e" -- sh -c 'make build && ./scripts/e2e-cli.sh'
#
# The database server login comes from ATHENA_TEST_DATABASE_URL, falling back
# to the server login of $HOME/athena or the clone's workspaces folder (.env and
# athena-home.yaml, or a legacy ATHENA_SERVER_URL in .env.local). ADDR and
# ADDR2 override the loopback addresses and SLUG the workspace slug, so
# parallel runs can take distinct addresses and databases. KEEP=1 skips
# cleanup for inspection; the script prints the scratch paths in that case.
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
ATHENA="$ROOT/bin/athena"
ADDR="${ADDR:-127.0.0.1:3213}"
ADDR2="${ADDR2:-127.0.0.1:3214}"
ADDR3="${ADDR3:-127.0.0.1:3215}"
SLUG="${SLUG:-test_athena_f7_e2e}"
# The workspace name is the slug in title case, so `athena new` derives
# the slug back exactly for any SLUG override.
NAME="$(printf '%s' "$SLUG" | tr '_' ' ' | awk '{for (i=1;i<=NF;i++) $i = toupper(substr($i,1,1)) substr($i,2)} 1')"

pass=0
fail=0
check() { # check <description> <command...>
  desc="$1"; shift
  if "$@" >/dev/null 2>&1; then
    pass=$((pass + 1)); printf 'ok   %s\n' "$desc"
  else
    fail=$((fail + 1)); printf 'FAIL %s\n' "$desc"
  fi
}
expect_fail() { # expect_fail <description> <needle> <command...>
  desc="$1"; needle="$2"; shift 2
  out="$("$@" 2>&1)" && { fail=$((fail + 1)); printf 'FAIL %s (expected an error, got success)\n' "$desc"; return; }
  case "$out" in
    *"$needle"*) pass=$((pass + 1)); printf 'ok   %s\n' "$desc" ;;
    *) fail=$((fail + 1)); printf 'FAIL %s (wanted %s, got: %s)\n' "$desc" "$needle" "$out" ;;
  esac
}
expect_out() { # expect_out <description> <needle> <command...>
  desc="$1"; needle="$2"; shift 2
  out="$("$@" 2>&1)" || { fail=$((fail + 1)); printf 'FAIL %s (errored: %s)\n' "$desc" "$out"; return; }
  case "$out" in
    *"$needle"*) pass=$((pass + 1)); printf 'ok   %s\n' "$desc" ;;
    *) fail=$((fail + 1)); printf 'FAIL %s (wanted %s, got: %s)\n' "$desc" "$needle" "$out" ;;
  esac
}

[ -x "$ATHENA" ] || { echo "bin/athena is missing; run 'make build' first." >&2; exit 1; }
command -v python3 >/dev/null || { echo "python3 is required." >&2; exit 1; }
command -v curl >/dev/null || { echo "curl is required." >&2; exit 1; }
case "$SLUG" in test_athena_*) ;; *) echo "refusing: slug must start with test_athena_" >&2; exit 1;; esac
if ! printf '%s' "$SLUG" | grep -qE '^[a-z][a-z0-9_]{0,47}$'; then
  echo "refusing: slug $SLUG is not a valid workspace slug" >&2; exit 1
fi
case "$SLUG" in *_) echo "refusing: slug must not end with an underscore" >&2; exit 1;; esac

# Server login: ATHENA_TEST_DATABASE_URL, else ATHENA_SERVER_URL read (never
# printed) from the user-level home or the clone's workspaces folder. HOME is
# replaced further down, so the real one is captured first.
REAL_HOME="$HOME"
REAL_XDG="${XDG_CONFIG_HOME:-}"
DSN="${ATHENA_TEST_DATABASE_URL:-}"
# home_dsn <home>: the server login of a home as user:pass@tcp(host:port)/,
# from the legacy ATHENA_SERVER_URL in .env.local or from the host, port and
# user in athena-home.yaml plus ATHENA_DB_PASSWORD in .env. Prints nothing
# when the home has neither.
home_dsn() {
  d="$1"
  if [ -f "$d/.env.local" ]; then
    u="$(ATHENA_SERVER_URL= ; . "$d/.env.local" >/dev/null 2>&1; printf '%s' "${ATHENA_SERVER_URL:-}")"
    [ -n "$u" ] && { printf '%s' "$u"; return; }
  fi
  if [ -f "$d/.env" ] && [ -f "$d/athena-home.yaml" ]; then
    p="$(ATHENA_DB_PASSWORD= ; . "$d/.env" >/dev/null 2>&1; printf '%s' "${ATHENA_DB_PASSWORD:-}")"
    h="$(sed -n 's/^  host: *//p' "$d/athena-home.yaml" | head -1 | tr -d "\"'")"
    t="$(sed -n 's/^  port: *//p' "$d/athena-home.yaml" | head -1 | tr -d "\"'")"
    n="$(sed -n 's/^  user: *//p' "$d/athena-home.yaml" | head -1 | tr -d "\"'")"
    [ -n "$p" ] && [ -n "$n" ] && printf '%s:%s@tcp(%s:%s)/' "$n" "$p" "${h:-127.0.0.1}" "${t:-3306}"
  fi
}
if [ -z "$DSN" ]; then
  for d in "$REAL_HOME/athena" "$ROOT/workspaces"; do
    DSN="$(home_dsn "$d")"
    [ -n "$DSN" ] && break
  done
fi
[ -n "$DSN" ] || { echo "set ATHENA_TEST_DATABASE_URL (user:pass@tcp(host:3306)/) or create a home with athena init" >&2; exit 1; }
case "$DSN" in *@tcp\(*\)/*) ;; *) echo "this check needs a MariaDB DSN of the form user:pass@tcp(host:port)/db" >&2; exit 1;; esac
USERINFO="${DSN%@*}"; TAIL="${DSN##*@}"
DBUSER="${USERINFO%%:*}"; DBPASS="${USERINFO#*:}"
HOSTPORT="${TAIL%%/*}"; HOSTPORT="${HOSTPORT#tcp(}"; HOSTPORT="${HOSTPORT%)}"
DBHOST="${HOSTPORT%%:*}"; DBPORT="${HOSTPORT##*:}"

if command -v mariadb >/dev/null; then DBCLI=mariadb; else DBCLI=mysql; fi
# The server login reaches the client through a 0600 option file in a 0700
# directory, never through argv, so it stays out of the process list. The
# password file feeds `grep -F -f` for leak checks.
CNFDIR="$(mktemp -d /tmp/athena-f7-cnf.XXXXXX)"
chmod 700 "$CNFDIR"
( umask 077
  PWESC="${DBPASS//\\/\\\\}"; PWESC="${PWESC//\"/\\\"}"
  printf '[client]\nuser="%s"\npassword="%s"\nhost="%s"\nport=%s\nprotocol=TCP\n' "$DBUSER" "$PWESC" "$DBHOST" "$DBPORT" >"$CNFDIR/client.cnf"
  printf '%s\n' "$DBPASS" >"$CNFDIR/pw.txt" )
db() { "$DBCLI" --defaults-extra-file="$CNFDIR/client.cnf" "$@"; }

FAKEHOME="$(mktemp -d /tmp/athena-f7-fakehome.XXXXXX)"
SCRATCH="$(mktemp -d /tmp/athena-f7-e2e.XXXXXX)"
HOMEDIR="$SCRATCH/home"
WS="$HOMEDIR/$SLUG"
SERVER_PID=""
cleanup() {
  if [ -n "$SERVER_PID" ] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill "$SERVER_PID" 2>/dev/null || true
    for _ in 1 2 3 4 5 6 7 8 9 10; do kill -0 "$SERVER_PID" 2>/dev/null || break; sleep 1; done
    kill -9 "$SERVER_PID" 2>/dev/null || true
  fi
  if [ "${KEEP:-0}" = "1" ]; then
    printf 'KEEP=1: fake HOME %s, scratch %s, database %s\n' "$FAKEHOME" "$SCRATCH" "$SLUG"
    rm -rf "$CNFDIR"
    return
  fi
  db -e "DROP DATABASE IF EXISTS \`$SLUG\`" 2>/dev/null || true
  db -e "DROP DATABASE IF EXISTS \`${SLUG}_a\`" 2>/dev/null || true
  db -e "DROP DATABASE IF EXISTS \`${SLUG}_b\`" 2>/dev/null || true
  db -e "DROP DATABASE IF EXISTS \`${SLUG}_k\`; DROP USER IF EXISTS 'a_${SLUG}_k'@'localhost'; DROP USER IF EXISTS 'a_${SLUG}_k'@'127.0.0.1'" 2>/dev/null || true
  rm -rf "$SCRATCH" "$FAKEHOME" "$CNFDIR"
}
trap cleanup EXIT INT TERM

export HOME="$FAKEHOME"
export XDG_CONFIG_HOME="$FAKEHOME/.config"

# From here on, failures are recorded by check/expect_fail/expect_out
# instead of aborting, so one run reports every step.
set +e

printf '\n== init ==\n'
ATHENA_SERVER_PASSWORD="$DBPASS" "$ATHENA" init "$HOMEDIR" --host "$DBHOST" --port "$DBPORT" --user "$DBUSER" >/dev/null
check "home files exist" test -f "$HOMEDIR/athena-home.yaml"

printf '\n== new ==\n'
cd "$HOMEDIR"
"$ATHENA" new "$NAME" --use-home-login >/dev/null
check "workspace directory exists" test -f "$WS/athena.yaml"

printf '\n== migrate ==\n'
expect_out "migrate up applies" "Applied" "$ATHENA" migrate up --workspace "$SLUG"
expect_out "migrate status lists" "applied" "$ATHENA" migrate status --workspace "$SLUG"
expect_out "migrate up is idempotent" "No pending migrations" "$ATHENA" migrate up --workspace "$SLUG"

printf '\n== record-types ==\n'
cat >"$SCRATCH/item.json" <<'EOF'
{"key":"item","label":"Item","kind":"master","fields":[
{"key":"code","label":"Code","type":"Text","required":true,"unique":true},
{"key":"qty","label":"Qty","type":"Quantity","uom":"kg","scale":2}]}
EOF
cat >"$SCRATCH/order.json" <<'EOF'
{"key":"order","label":"Order","kind":"document","class":"non_posting","submittable":true,"amendable":true,"fields":[
{"key":"title","label":"Title","type":"Text","required":true}]}
EOF
expect_out "record-types save --dry-run plans" "Create the table" "$ATHENA" record-types save --file "$SCRATCH/item.json" --dry-run --workspace "$SLUG"
expect_out "record-types save master" "Saved item at revision 1" "$ATHENA" record-types save --file "$SCRATCH/item.json" --workspace "$SLUG"
expect_out "record-types save document" "Saved order at revision 1" "$ATHENA" record-types save --file "$SCRATCH/order.json" --workspace "$SLUG"
expect_out "record-types list" "item" "$ATHENA" record-types list --workspace "$SLUG"
expect_out "record-types show" "Qty" "$ATHENA" record-types show item --workspace "$SLUG"

printf '\n== records ==\n'
ITEM_JSON="$("$ATHENA" records create item --values '{"code":"WIDGET","qty":"4"}' --workspace "$SLUG" --json)"
ITEM_ID="$(printf '%s' "$ITEM_JSON" | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')"
[ -n "$ITEM_ID" ] && { pass=$((pass + 1)); printf 'ok   records create master\n'; } || { fail=$((fail + 1)); printf 'FAIL records create master\n'; }
expect_out "records list" "revision 1" "$ATHENA" records list item --workspace "$SLUG"
expect_out "records lookup" "WIDGET" "$ATHENA" records lookup item widget --workspace "$SLUG"
ORDER_JSON="$("$ATHENA" records create order --values '{"title":"CLI"}' --workspace "$SLUG" --json)"
ORDER_ID="$(printf '%s' "$ORDER_JSON" | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')"
expect_out "records submit" "is now submitted (revision 2)" "$ATHENA" records submit order "$ORDER_ID" --revision 1 --workspace "$SLUG"
expect_out "records versions" "submitted" "$ATHENA" records versions order "$ORDER_ID" --workspace "$SLUG"
expect_out "records activity" "submitted" "$ATHENA" records activity order "$ORDER_ID" --workspace "$SLUG"
expect_out "records history" "WIDGET" "$ATHENA" records history item "$ITEM_ID" --workspace "$SLUG"
expect_out "records cancel" "is now cancelled" "$ATHENA" records cancel order "$ORDER_ID" --revision 2 --workspace "$SLUG"
AMEND_OUT="$("$ATHENA" records amend order "$ORDER_ID" --revision 3 --workspace "$SLUG" 2>&1)"
case "$AMEND_OUT" in *"is now draft"*) pass=$((pass + 1)); printf 'ok   records amend\n' ;; *) fail=$((fail + 1)); printf 'FAIL records amend (got: %s)\n' "$AMEND_OUT" ;; esac

printf '\n== expressions ==\n'
expect_out "expressions check" "bool" "$ATHENA" expressions check item 'doc.qty > dec("0")' --workspace "$SLUG"
expect_out "expressions eval" "true" "$ATHENA" expressions eval item 'doc.qty > dec("0")' --record "$ITEM_ID" --workspace "$SLUG"
check "expressions preview with no formulas" "$ATHENA" expressions preview item --values '{"qty":"3"}' --workspace "$SLUG"

printf '\n== audit ==\n'
expect_out "audit verify prints a head" ":" "$ATHENA" audit verify --workspace "$SLUG"
check "audit anchor prints seq:hash" sh -c "'$ATHENA' audit anchor --workspace '$SLUG' | grep -qE '^[0-9]+:[0-9a-f]+$'"

printf '\n== security ==\n'
expect_out "security show" "idle" "$ATHENA" security show --workspace "$SLUG"
check "security set" "$ATHENA" security set security.session.idle_minutes 45 --workspace "$SLUG"
expect_out "security set persists" "45" "$ATHENA" security show --workspace "$SLUG"

printf '\n== user ==\n'
"$ATHENA" user invite alice --display-name "Alice" --workspace "$SLUG" >"$SCRATCH/invite.out" 2>&1
check "user invite prints a one-time challenge" grep -q "shown once" "$SCRATCH/invite.out"
expect_out "user list" "alice" "$ATHENA" user list --workspace "$SLUG"
check "user set display name" "$ATHENA" user set alice --display-name "Alice A" --workspace "$SLUG"
"$ATHENA" user resend alice --workspace "$SLUG" >"$SCRATCH/resend.out" 2>&1
check "user resend prints a new challenge" grep -q "shown once" "$SCRATCH/resend.out"
expect_fail "user reset needs a password-having user" "has no password yet" "$ATHENA" user reset alice --workspace "$SLUG"
check "user suspend" "$ATHENA" user suspend alice --workspace "$SLUG"
check "user reactivate" "$ATHENA" user reactivate alice --workspace "$SLUG"
check "user sessions" "$ATHENA" user sessions alice --workspace "$SLUG"

printf '\n== role ==\n'
cat >"$SCRATCH/clerk.json" <<'EOF'
{"name":"Clerk","systemPermissions":["build"],"grants":[{"recordTypeKey":"item","actions":["read"],"permissionLevel":1}]}
EOF
expect_out "role save" "Saved Role Clerk" "$ATHENA" role save --file "$SCRATCH/clerk.json" --workspace "$SLUG"
expect_out "role list" "Clerk" "$ATHENA" role list --workspace "$SLUG"
expect_out "role show" "build" "$ATHENA" role show Clerk --workspace "$SLUG"
check "role assign" "$ATHENA" role assign alice Clerk --workspace "$SLUG"
expect_out "role explain" "may" "$ATHENA" role explain alice read item --workspace "$SLUG"
check "role revoke" "$ATHENA" role revoke alice Clerk --workspace "$SLUG"
expect_out "role delete" "Deleted Role Clerk" "$ATHENA" role delete Clerk --yes --workspace "$SLUG"

printf '\n== access-log ==\n'
expect_out "access-log lists" "alice" "$ATHENA" access-log --workspace "$SLUG"

printf '\n== files ==\n'
printf 'hello e2e\n' >"$SCRATCH/note.txt"
expect_out "files put" "note.txt" "$ATHENA" files put packs/e2e-note.txt --file "$SCRATCH/note.txt" --new --workspace "$SLUG"
expect_out "files list" "e2e-note" "$ATHENA" files list --workspace "$SLUG"
expect_out "files get" "hello e2e" "$ATHENA" files get packs/e2e-note.txt --workspace "$SLUG"
expect_out "files history" "created" "$ATHENA" files history packs/e2e-note.txt --workspace "$SLUG"
check "files mv" "$ATHENA" files mv packs/e2e-note.txt packs/e2e-moved.txt --workspace "$SLUG"
check "files rm" "$ATHENA" files rm packs/e2e-moved.txt --yes --workspace "$SLUG"

printf '\n== workspace ==\n'
expect_out "workspace identity show" "Test Athena" "$ATHENA" workspace identity show --workspace "$SLUG"
check "workspace identity set" "$ATHENA" workspace identity set --name "E2E Renamed" --workspace "$SLUG"
expect_out "workspace appearance show" "ink" "$ATHENA" workspace appearance show --workspace "$SLUG"
check "workspace appearance set" "$ATHENA" workspace appearance set --preset red --workspace "$SLUG"

printf '\n== notifications ==\n'
check "notifications list" "$ATHENA" notifications list --workspace "$SLUG"
check "notifications read-all" "$ATHENA" notifications read-all --workspace "$SLUG"

printf '\n== ledger ==\n'
expect_out "ledger company save" "revision 1" "$ATHENA" ledger company save --name acme --label "Acme" --workspace "$SLUG"
expect_out "ledger company list" "acme" "$ATHENA" ledger company list --workspace "$SLUG"
expect_out "ledger currency save" "revision 1" "$ATHENA" ledger currency save --code USD --label Dollar --workspace "$SLUG"
check "ledger currency save EUR" "$ATHENA" ledger currency save --code EUR --label Euro --workspace "$SLUG"
expect_out "ledger currency list" "USD" "$ATHENA" ledger currency list --workspace "$SLUG"
AT="2026-01-01T00:00:00Z"
expect_out "ledger currency rate-save" "USD->EUR" "$ATHENA" ledger currency rate-save --from USD --to EUR --type spot --source ecb --at "$AT" --rate 0.92 --workspace "$SLUG"
expect_out "ledger currency rate-get" "0.92" "$ATHENA" ledger currency rate-get --from USD --to EUR --type spot --at "$AT" --workspace "$SLUG"
check "ledger account type-save" "$ATHENA" ledger account type-save --name asset --label Asset --normal-balance debit --workspace "$SLUG"
expect_out "ledger account type-list" "asset" "$ATHENA" ledger account type-list --workspace "$SLUG"
check "ledger account save" "$ATHENA" ledger account save --name assets --label Assets --type asset --group --workspace "$SLUG"
check "ledger account save child" "$ATHENA" ledger account save --name cash --label Cash --type asset --parent assets --workspace "$SLUG"
expect_out "ledger account list" "cash" "$ATHENA" ledger account list --workspace "$SLUG"
expect_out "ledger tree show" "cash" "$ATHENA" ledger tree show --master account --workspace "$SLUG"
expect_out "ledger uom family-save" "revision 1" "$ATHENA" ledger uom family-save --name mass --label Mass --base-unit kg --workspace "$SLUG"
expect_out "ledger uom family-list" "mass" "$ATHENA" ledger uom family-list --workspace "$SLUG"
expect_out "ledger uom conversion-save" "revision 1" "$ATHENA" ledger uom conversion-save --family mass --unit g --factor 0.001 --workspace "$SLUG"
expect_out "ledger uom conversion-get" "0.001" "$ATHENA" ledger uom conversion-get --family mass --unit g --workspace "$SLUG"
expect_out "ledger uom conversion-list" "default" "$ATHENA" ledger uom conversion-list --family mass --workspace "$SLUG"
expect_out "ledger uom convert" "1500 g = 1.5" "$ATHENA" ledger uom convert --value 1500 --from g --to kg --workspace "$SLUG"
expect_out "ledger determination save" "revision 1" "$ATHENA" ledger determination save --label petty --account cash --match company=acme --start 2026-01-01 --workspace "$SLUG"
expect_out "ledger determination list" "petty" "$ATHENA" ledger determination list --workspace "$SLUG"
expect_out "ledger determination resolve" "cash" "$ATHENA" ledger determination resolve --context company=acme --as-of 2026-06-01 --workspace "$SLUG"
expect_out "ledger period save" "revision 1" "$ATHENA" ledger period save --company acme --name 2026-01 --label Jan --start 2026-01-01 --end 2026-01-31 --workspace "$SLUG"
expect_out "ledger period list" "2026-01" "$ATHENA" ledger period list --company acme --workspace "$SLUG"
expect_out "ledger period close" "soft_closed" "$ATHENA" ledger period close --company acme --name 2026-01 --expected-revision 1 --workspace "$SLUG"
expect_out "ledger period reopen" "open" "$ATHENA" ledger period reopen --company acme --name 2026-01 --expected-revision 2 --workspace "$SLUG"
expect_out "ledger setting save" "revision 1" "$ATHENA" ledger setting save --pack core --type grace_days --label Grace --kind scalar --workspace "$SLUG"
expect_out "ledger setting list" "grace_days" "$ATHENA" ledger setting list --workspace "$SLUG"
WHEN="2030-01-01T00:00:00Z"
LATER="2030-02-01T00:00:00Z"
expect_out "ledger setting save-value" "revision 1" "$ATHENA" ledger setting save-value --pack core --type grace_days --effective-from "$WHEN" --value-json '"5"' --workspace "$SLUG"
expect_out "ledger setting publish" "Published" "$ATHENA" ledger setting publish --pack core --type grace_days --effective-from "$WHEN" --expected-revision 1 --workspace "$SLUG"
expect_out "ledger setting resolve" "5" "$ATHENA" ledger setting resolve --pack core --type grace_days --at "$LATER" --workspace "$SLUG"
expect_out "ledger setting list-values" "published" "$ATHENA" ledger setting list-values --pack core --type grace_days --workspace "$SLUG"

printf '\n== post ==\n'
ORDER2_JSON="$("$ATHENA" records create order --values '{"title":"Post"}' --workspace "$SLUG" --json)"
ORDER2_ID="$(printf '%s' "$ORDER2_JSON" | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')"
expect_out "post preview without rules" "no posting Rules" "$ATHENA" post preview order "$ORDER2_ID" --workspace "$SLUG"
expect_out "post submit" "submitted" "$ATHENA" post submit order "$ORDER2_ID" --revision 1 --workspace "$SLUG"
expect_out "post status without postings" "no postings yet." "$ATHENA" post status order "$ORDER2_ID" --workspace "$SLUG"
check "post log without attempts" "$ATHENA" post log order "$ORDER2_ID" --workspace "$SLUG"
expect_out "post cancel" "cancelled" "$ATHENA" post cancel order "$ORDER2_ID" --revision 2 --workspace "$SLUG"

printf '\n== jobs ==\n'
check "jobs list" "$ATHENA" jobs list --workspace "$SLUG"
check "jobs occurrences" "$ATHENA" jobs occurrences --workspace "$SLUG"
expect_fail "jobs show missing fails" "no job with that id" "$ATHENA" jobs show 00000000-0000-0000-0000-000000000000 --workspace "$SLUG"
expect_fail "jobs retry missing fails" "no job with that id" "$ATHENA" jobs retry 00000000-0000-0000-0000-000000000000 --workspace "$SLUG"

printf '\n== events ==\n'
check "events list" "$ATHENA" events list --workspace "$SLUG"
check "events subscriptions (none declared)" "$ATHENA" events subscriptions --workspace "$SLUG"
check "events outbox" "$ATHENA" events outbox --workspace "$SLUG"
expect_fail "events show missing fails" "no event with that id" "$ATHENA" events show 00000000-0000-0000-0000-000000000000 --workspace "$SLUG"
expect_fail "events requeue missing fails" "no outbox row with that id" "$ATHENA" events requeue 00000000-0000-0000-0000-000000000000 --workspace "$SLUG"

printf '\n== lists ==\n'
expect_fail "lists export missing fails" "no such list" "$ATHENA" lists export 00000000-0000-0000-0000-000000000000 --pdf --workspace "$SLUG"
expect_fail "lists export needs --pdf" "needs --pdf" "$ATHENA" lists export 00000000-0000-0000-0000-000000000000 --workspace "$SLUG"

printf '\n== settle ==\n'
expect_out "settle open-items empty" "no open items." "$ATHENA" settle open-items --company acme --book main --party-type item --party-id ghost --workspace "$SLUG"
expect_fail "settle apply rejects bad lines" "needs --lines as JSON" "$ATHENA" settle apply --company acme --book main --party-type customer --party-id ghost --control-account cash --side debit --voucher-type order --voucher-id "$ORDER_ID" --revision 1 --date 2026-01-01 --currency USD --lines 'nope' --workspace "$SLUG"

printf '\n== secrets ==\n'
export ATHENA_SECRETS_DIR="$SCRATCH/keys"
mkdir -p "$SCRATCH/keys"
expect_out "secrets save" "backups" "$ATHENA" secrets save --key backups --ref s3/prod-key --workspace "$SLUG"
python3 -c "import os; open('$SCRATCH/new.key','wb').write(os.urandom(32))"
expect_out "secrets rotate" "version 1" "$ATHENA" secrets rotate --key backups --from "$SCRATCH/new.key" --workspace "$SLUG"
printf '\n== rsvp ==\n'
expect_out "rsvp help" "rsvp_links" "$ATHENA" rsvp --help
expect_fail "rsvp link without an RSVP refuses" "has no RSVP" "$ATHENA" rsvp link 00000000-0000-4000-8000-000000000000 --workspace "$SLUG"

printf '\n== rules ==\n'
printf 'def validate(doc, ctx):\n    require(doc.title != "", "Title must be set")\n' >"$SCRATCH/positive.star"
expect_out "rules save" "version 1" "$ATHENA" rules save positive --file "$SCRATCH/positive.star" --type validation --record-type order --event validate --workspace "$SLUG"
expect_out "rules list" "positive" "$ATHENA" rules list --workspace "$SLUG"
expect_out "rules show" "Title must be set" "$ATHENA" rules show positive --workspace "$SLUG"
expect_out "rules versions" "v1" "$ATHENA" rules versions positive --workspace "$SLUG"
expect_out "rules simulate" "Outcome: ok" "$ATHENA" rules simulate positive --record-id "$ORDER_ID" --workspace "$SLUG"
check "rules runs" "$ATHENA" rules runs --workspace "$SLUG"
check "rules rm" "$ATHENA" rules rm positive --yes --workspace "$SLUG"

printf '\n== doctor ==\n'
expect_out "doctor reports all checks" "status=" "$ATHENA" doctor --workspace "$SLUG" --addr "$ADDR"
check "doctor exits 0 on a healthy workspace" "$ATHENA" doctor --workspace "$SLUG" --addr "$ADDR"
expect_out "doctor --json parses" '"frontend"' "$ATHENA" doctor --workspace "$SLUG" --addr "$ADDR" --json

printf '\n== completion ==\n'
for shell in zsh bash fish; do
  expect_out "completion $shell names commands" "record-types" "$ATHENA" completion "$shell"
done

printf '\n== version ==\n'
check "version prints" "$ATHENA" version
check "--version prints" "$ATHENA" --version

printf '\n== help ==\n'
expect_out "help lists commands" "Usage:" "$ATHENA" help
expect_out "bare athena prints help when piped" "Usage:" sh -c "'$ATHENA' < /dev/null"
for cmd in user role ledger records doctor completion; do
  expect_out "$cmd --help" "Examples:" "$ATHENA" "$cmd" --help
done

printf '\n== deletes ==\n'
ITEM_REV="$(printf '%s' "$ITEM_JSON" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("revision", 1))')"
check "records delete" "$ATHENA" records delete item "$ITEM_ID" --revision "$ITEM_REV" --workspace "$SLUG"
check "record-types delete item" "$ATHENA" record-types delete item --yes --workspace "$SLUG"
check "record-types delete order" "$ATHENA" record-types delete order --yes --workspace "$SLUG"

printf '\n== run ==\n'
"$ATHENA" run --workspace "$SLUG" --addr "$ADDR" >"$SCRATCH/run.log" 2>&1 &
SERVER_PID=$!
i=0
until curl -fsS "http://$ADDR/healthz" 2>/dev/null | grep -q '"database":"Connected"'; do
  i=$((i + 1))
  if [ "$i" -ge 60 ]; then echo "run server did not come up; log:" >&2; cat "$SCRATCH/run.log" >&2; fail=$((fail + 1)); break; fi
  sleep 2
done
[ "$i" -lt 60 ] && { pass=$((pass + 1)); printf 'ok   run serves a healthy desk\n'; }
check "run serves the desk page" sh -c "curl -fsS 'http://$ADDR/' | grep -q '<div id=\"app\">'"
kill "$SERVER_PID" 2>/dev/null || true
for _ in 1 2 3 4 5 6 7 8 9 10; do kill -0 "$SERVER_PID" 2>/dev/null || break; sleep 1; done
SERVER_PID=""

printf '\n== serve ==\n'
SERVE_DSN="$DBUSER:$DBPASS@tcp($DBHOST:$DBPORT)/$SLUG?parseTime=true"
ATHENA_DATABASE_URL="$SERVE_DSN" "$ATHENA" serve --addr "$ADDR2" >"$SCRATCH/serve.log" 2>&1 &
SERVER_PID=$!
i=0
until curl -fsS "http://$ADDR2/healthz" 2>/dev/null | grep -q '"database":"Connected"'; do
  i=$((i + 1))
  if [ "$i" -ge 60 ]; then echo "serve server did not come up; log:" >&2; cat "$SCRATCH/serve.log" >&2; fail=$((fail + 1)); break; fi
  sleep 2
done
[ "$i" -lt 60 ] && { pass=$((pass + 1)); printf 'ok   serve serves a healthy desk\n'; }
kill "$SERVER_PID" 2>/dev/null || true
for _ in 1 2 3 4 5 6 7 8 9 10; do kill -0 "$SERVER_PID" 2>/dev/null || break; sleep 1; done
SERVER_PID=""

printf '\n== repository root flow ==\n'
# A throwaway stand-in for a clone: athena init with no directory makes
# ./workspaces here, and commands then work from the root, a subfolder and bin.
CLONE="$SCRATCH/clone"
RA="${SLUG}_a"; RB="${SLUG}_b"
mkdir -p "$CLONE/bin" "$CLONE/sub"
cd "$CLONE"
printf '%s\n' "$DBPASS" | "$ATHENA" init --host "$DBHOST" --port "$DBPORT" --user "$DBUSER" --password-stdin >/dev/null 2>&1
check "init with no directory creates ./workspaces" test -f "$CLONE/workspaces/athena-home.yaml"
check "init writes the password to a private .env" sh -c "[ \"\$(stat -f %Lp '$CLONE/workspaces/.env' 2>/dev/null || stat -c %a '$CLONE/workspaces/.env')\" = 600 ] && grep -q ATHENA_DB_PASSWORD '$CLONE/workspaces/.env'"
check "init keeps the password out of the YAML" sh -c "! grep -qF -f '$CNFDIR/pw.txt' '$CLONE/workspaces/athena-home.yaml'"
"$ATHENA" new "$NAME A" --use-home-login >/dev/null 2>&1
check "new makes the first Workspace" test -f "$CLONE/workspaces/$RA/athena.yaml"
check "new marks the first Workspace current" sh -c "[ \"\$(cat '$CLONE/workspaces/.current')\" = '$RA' ]"
"$ATHENA" new "$NAME B" --use-home-login >/dev/null 2>&1
check "new makes the second Workspace" test -f "$CLONE/workspaces/$RB/athena.yaml"
check "new leaves .current on the first Workspace" sh -c "[ \"\$(cat '$CLONE/workspaces/.current')\" = '$RA' ]"
expect_out "list shows the first Workspace" "$RA" "$ATHENA" list
expect_out "list shows the second Workspace" "$RB" "$ATHENA" list
cd "$CLONE/sub"
expect_out "status from a subfolder names the home rule" "found above" "$ATHENA" status --no-db
expect_out "status names the current Workspace" "$RA" "$ATHENA" status --no-db
cd "$CLONE"
check "use switches the current Workspace" "$ATHENA" use "$RB"
check ".current names the new choice" sh -c "[ \"\$(cat '$CLONE/workspaces/.current')\" = '$RB' ]"
expect_out "status follows use" "$RB" "$ATHENA" status --no-db
check "use switches back" "$ATHENA" use "$RA"
expect_out "bare migrate means up" "Applied" "$ATHENA" migrate
expect_out "migrate --all names the first Workspace" "$RA:" "$ATHENA" migrate --all
expect_out "migrate --all reaches the second Workspace" "$RB:" "$ATHENA" migrate --all
expect_fail "migrate --all with --workspace is refused" "--all" "$ATHENA" migrate --all --workspace "$RA"
expect_out "status checks migrations for the current Workspace" "$RA" "$ATHENA" status
check "config set server.addr" "$ATHENA" config set server.addr "$ADDR3"
expect_out "config get server.addr" "$ADDR3" "$ATHENA" config get server.addr
expect_out "config list --sources names a layer" "server.addr" "$ATHENA" config list --sources
root_run() { # root_run <label> <dir>: run with no flags from <dir>, check /healthz, then stop
  label="$1"; dir="$2"
  (cd "$dir" && exec "$ATHENA" run) >"$SCRATCH/root-run.log" 2>&1 &
  SERVER_PID=$!
  i=0
  until [ "$(curl -s -o /dev/null -w '%{http_code}' "http://$ADDR3/healthz" 2>/dev/null)" = 200 ]; do
    i=$((i + 1))
    if [ "$i" -ge 60 ]; then break; fi
    sleep 2
  done
  if [ "$i" -lt 60 ]; then pass=$((pass + 1)); printf 'ok   run from %s answers /healthz with 200\n' "$label"
  else fail=$((fail + 1)); printf 'FAIL run from %s did not answer /healthz\n' "$label"; sed -n '1,20p' "$SCRATCH/root-run.log" | grep -viE 'password|secret|token'; fi
  (cd "$dir" && "$ATHENA" stop) >"$SCRATCH/root-stop.log" 2>&1
  for _ in 1 2 3 4 5 6 7 8 9 10 11 12; do kill -0 "$SERVER_PID" 2>/dev/null || break; sleep 1; done
  if kill -0 "$SERVER_PID" 2>/dev/null; then fail=$((fail + 1)); printf 'FAIL stop from %s left the server running\n' "$label"
  else pass=$((pass + 1)); printf 'ok   stop from %s ends the server\n' "$label"; fi
  SERVER_PID=""
}
root_run "the repository root" "$CLONE"
root_run "the bin folder" "$CLONE/bin"
expect_out "stop with nothing running says so" "not running" "$ATHENA" stop
printf '%s\n' "$DBPASS" | "$ATHENA" config set database.password >/dev/null 2>&1
check "config set database.password reads standard input" test $? -eq 0
CONFIG_LIST="$("$ATHENA" config list 2>&1)"
case "$CONFIG_LIST" in *'********'*) pass=$((pass + 1)); printf 'ok   config list masks the password\n' ;; *) fail=$((fail + 1)); printf 'FAIL config list masks the password\n' ;; esac
case "$CONFIG_LIST" in *"$DBPASS"*) fail=$((fail + 1)); printf 'FAIL config list leaked the password\n' ;; *) pass=$((pass + 1)); printf 'ok   config list never shows the password\n' ;; esac
expect_fail "config set refuses a secret as an argument" "standard input" "$ATHENA" config set database.password "not-a-real-password"
if command -v mariadb-dump >/dev/null || command -v mysqldump >/dev/null; then
  expect_out "backup writes a dump" ".sql.gz" "$ATHENA" backup
  check "backup file exists and is private" sh -c "f=\$(ls '$CLONE'/workspaces/$RA/backups/*.sql.gz | head -1); [ \"\$(stat -f %Lp \"\$f\" 2>/dev/null || stat -c %a \"\$f\")\" = 600 ]"
else
  printf 'skip backup (no mariadb-dump or mysqldump)\n'
fi
printf '\n== bench flow ==\n'
# The wizard with answers on standard input, then the commands that read the
# bench layout. printf is a shell builtin, so no password is in any argv.
BK="${SLUG}_k"
BENCH="$SCRATCH/bench"
mkdir -p "$SCRATCH/benchhere" && cd "$SCRATCH/benchhere"
printf '%s\n%s\n' "$DBPASS" "bench-admin-$RANDOM$RANDOM$RANDOM" | "$ATHENA" init --name "$NAME K" --dir "$BENCH" \
  --db-host "$DBHOST" --db-port "$DBPORT" --db-admin-user "$DBUSER" \
  --db-admin-password-stdin --admin-password-stdin --sample none --yes >"$SCRATCH/bench-init.out" 2>&1
check "init wizard makes a bench" test -f "$BENCH/workspaces/$BK/athena.yaml"
check "the bench holds no server password" sh -c "! grep -rqF -f '$CNFDIR/pw.txt' '$BENCH'"
check "wizard output holds no server password" sh -c "! grep -qF -f '$CNFDIR/pw.txt' '$SCRATCH/bench-init.out'"
cd "$BENCH"
expect_out "list reads the bench layout" "$BK" "$ATHENA" list
expect_out "status names the Workspace login" "a_$BK" "$ATHENA" status --no-db
expect_fail "init in a bench is refused" "already a bench" "$ATHENA" init --name "Again" --dir "$BENCH" --yes
if command -v mariadb-dump >/dev/null || command -v mysqldump >/dev/null; then
  expect_out "bench backup goes to backups/<slug>" ".sql.gz" "$ATHENA" backup
  check "backup is in the bench backups folder" sh -c "ls '$BENCH'/backups/$BK/*.sql.gz"
fi
printf '\n== user-level home (read only) ==\n'
# Only athena status and athena list, with the real HOME and the repository
# root as the current folder. Nothing here writes to the real home.
if [ -f "$REAL_HOME/athena/athena-home.yaml" ]; then
  cd "$ROOT"
  live() { env -u ATHENA_HOME -u ATHENA_WORKSPACE HOME="$REAL_HOME" XDG_CONFIG_HOME="${REAL_XDG:-$REAL_HOME/.config}" "$ATHENA" "$@"; }
  expect_out "status finds the user-level home" "user-level home" live status --no-db
  expect_out "status names the live Workspace" "gravitus" live status --no-db
  expect_out "list shows the live Workspace" "gravitus" live list
else
  printf 'skip live-home checks (no %s)\n' "$REAL_HOME/athena/athena-home.yaml"
fi
printf '\n%d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
