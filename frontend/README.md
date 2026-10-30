# AirDrop フロントエンド

## 開発

```sh
npm ci
npm run dev
```

## 検証

```sh
npm run typecheck
npm run lint
npm run format:check
npm run build
```

## Cloudflare Workers

OpenNext の Workers ランタイムでローカル preview を起動します。

```sh
npm run preview
```

Cloudflare に認証済みの環境でデプロイします。

```sh
npm run deploy
```
