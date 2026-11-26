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
npm test
npm run build
```

## Cloudflare Workers

OpenNext の Workers ランタイムでローカル preview を起動します。

```sh
npm run preview
```

通常のデプロイは、main に入ったときに GitHub Actions（`.github/workflows/frontend-deploy.yaml`）が行います。手元からデプロイするときは、Cloudflare に認証済みの環境で次を実行します。

```sh
npm run deploy
```
