-- DB-10: 画像・音声を置く非公開バケット
-- パス: <user_id>/<uuid>.<拡張子>（drops.image_path / audio_path にはバケット内のパスを入れる）
-- storage.objects にはポリシーを作らない。読み書きは Go が発行する署名付きURLだけで行う
-- サイズ上限と許可する形式は未決のため、バケットには設定せず Go で確認する
insert into storage.buckets (id, name, public)
values ('drops', 'drops', false)
on conflict (id) do nothing;
