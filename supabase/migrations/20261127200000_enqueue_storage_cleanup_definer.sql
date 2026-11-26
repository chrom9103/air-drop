-- DB-14: drops の削除のトリガー関数を security definer にし、Supabase Auth からの連鎖削除でも storage_cleanup に書けるようにする
-- アカウント削除（DELETE /v1/me、API-10-1）では、Auth が自分のロール（supabase_auth_admin）で auth.users を消す。
-- その連鎖で drops が消えると、この関数が呼んだロールの権限で動き、storage_cleanup への書き込みを断られていた
-- （permission denied for table storage_cleanup。削除全体が取り消され、退会できなかった）
-- 期限切れの削除（pg_cron）と Go からの削除は持ち主のロールで動くので、今までは通っていた
-- security definer: storage_cleanup には書き込みのポリシーがないため、関数の所有者の権限で書き込む（sync_drop_marker と同じ）
-- search_path は DB-09 で空にしてあり、名前はすべてスキーマ付きで書いてある（security definer の関数を安全にするため）
alter function public.enqueue_storage_cleanup() security definer;
