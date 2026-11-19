-- name: GetProfile :one
select id, role, nickname, o2_last_used_at, guidelines_agreed_at, suspended_at, created_at
from public.profiles
where id = $1;

-- name: EnsureProfile :one
-- 認証に成功した利用者の行がなければ作り、その行を返す。すでにあれば書き換えずに返す。
-- 1つの文の中では、別の部分（inserted）で作った行が profiles の select から見えないので、
-- 作ったときは inserted から、すでにあったときは profiles から1行だけ返る。
-- 同じ利用者の初めてのリクエストが同時に来て、相手が先に作ったときは、どちらからも返らない
-- （この文を始めた時点では、相手の行が見えないため）。呼び出し側で GetProfile を呼び直す。
with inserted as (
  insert into public.profiles (id)
  values ($1)
  on conflict (id) do nothing
  returning id, role, nickname, o2_last_used_at, guidelines_agreed_at, suspended_at, created_at
)
select id, role, nickname, o2_last_used_at, guidelines_agreed_at, suspended_at, created_at
from inserted
union all
select id, role, nickname, o2_last_used_at, guidelines_agreed_at, suspended_at, created_at
from public.profiles
where id = $1
limit 1;
