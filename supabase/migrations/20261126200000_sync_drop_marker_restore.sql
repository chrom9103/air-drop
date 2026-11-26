-- DB-13: 非表示（hidden）から表示（active）に戻した Drop の光の粒を、drop_markers に作り直す
-- 管理者が、通報で自動で非表示になった Drop を「問題なし（dismiss）」にしたときに使う（API-09-2、docs/api/v1/admin.md）
-- それ以外は DB-05（20261116200300_create_drop_markers.sql）と同じ。関数だけを置き換え、トリガーはそのまま使う
-- 戻すかどうか（寿命が残っているか）は Go が決める。寿命が尽きた粒を入れても、RLS（markers_select）で見えず、
-- 定期の削除（expire-drops）で drops と一緒に消える
create or replace function public.sync_drop_marker() returns trigger
language plpgsql
security definer
set search_path = ''
as $$
begin
  if tg_op = 'INSERT' and new.status = 'active' then
    insert into public.drop_markers (drop_id, lat, lng, expires_at)
    values (new.id,
            extensions.st_y(new.display_location::extensions.geometry),
            extensions.st_x(new.display_location::extensions.geometry),
            new.expires_at);
  elsif tg_op = 'UPDATE' then
    if new.status <> 'active' then
      delete from public.drop_markers where drop_id = new.id;
    elsif old.status <> 'active' then
      -- 表示に戻った。非表示にしたときに粒は消しているので、作り直す
      -- 念のため、粒が残っていたら位置と寿命を今の値にそろえる
      insert into public.drop_markers (drop_id, lat, lng, expires_at)
      values (new.id,
              extensions.st_y(new.display_location::extensions.geometry),
              extensions.st_x(new.display_location::extensions.geometry),
              new.expires_at)
      on conflict (drop_id) do update
        set lat = excluded.lat, lng = excluded.lng, expires_at = excluded.expires_at;
    elsif new.expires_at <> old.expires_at then
      update public.drop_markers set expires_at = new.expires_at where drop_id = new.id;
    end if;
  end if;
  return new;
end
$$;
