-- name: GetProfile :one
select id, role, nickname, o2_last_used_at, guidelines_agreed_at, suspended_at, created_at
from public.profiles
where id = $1;