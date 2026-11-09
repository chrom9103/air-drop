-- DB-01: 拡張機能を有効にする
create extension if not exists postgis with schema extensions;
create extension if not exists pg_cron with schema pg_catalog;

grant usage on schema cron to postgres;
grant all privileges on all tables in schema cron to postgres;