-- name: GetProfile :one
select id, role, nickname, o2_last_used_at, guidelines_agreed_at, suspended_at, created_at
from public.profiles
where id = $1;
-- name: EnsureProfile :exec
-- 認証に成功した利用者の行がなければ作る。すでにあれば何もしない。
insert into public.profiles (id)
values ($1)
on conflict (id) do nothing;