# ビルド用。Go の版は go.mod の go ディレクティブに合わせる（片方だけ上げない）
FROM golang:1.27.3 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

# 実行用：シェルを持たない distroless を、root 以外の利用者で動かす
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /api
USER nonroot:nonroot
# Cloud Run は PORT 環境変数で待ち受けるポートを指定する（省略時は 8080）
EXPOSE 8080
ENTRYPOINT ["/api"]
