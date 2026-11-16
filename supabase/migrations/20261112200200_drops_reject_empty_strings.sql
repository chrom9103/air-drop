-- body_text・image_path・audio_path は、NULLでない場合に空文字を許さない
alter table public.drops
  add constraint drops_body_text_not_empty
    check (body_text is null or btrim(body_text) <> ''),
  add constraint drops_image_path_not_empty
    check (image_path is null or image_path <> ''),
  add constraint drops_audio_path_not_empty
    check (audio_path is null or audio_path <> '');