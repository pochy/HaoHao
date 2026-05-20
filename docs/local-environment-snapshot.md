# HaoHao ローカル環境スナップショット

収集日時: 2026-05-20
最終更新: 2026-05-21

このドキュメントはローカル開発環境の状態を一度に把握するためのスナップショットです。秘密情報（パスワード・トークン・鍵）は含めていません。

---

## ホスト・ツールチェーン

| 項目 | 値 |
|------|-----|
| OS | Linux Mint (`pochy-LinuxMint`), kernel `5.15.0-177-generic` |
| ユーザー | `pochy` |
| ディスク | `/` 1.9T 中 707G 使用（約 40%） |
| Node.js | v24.15.0（README 推奨は 22） |
| Go | 1.26.0 |
| Docker | 29.5.1 / Compose v2.21.0 |
| Make | GNU Make 4.3 |
| jq | 1.8.1 |
| PATH 上の開発ツール | `fga` のみ（`air` / `migrate` / `sqlc` は PATH 外） |

---

## Git 状態

- **ブランチ**: `main`（`origin/main` より **4 commits ahead**）
- **最新コミット**: `9c668fe` — Unify tenant invitation registration flow
- **未 push の変更**: 21 files（招待フロー・Caddy/Zitadel スクリプトなど、+1837 / -150 行）

```text
## main...origin/main [ahead 4]
* main      9c668fe [origin/main: ahead 4] Unify tenant invitation registration flow
```

---

## アプリ稼働状況

| コンポーネント | 状態 | エンドポイント |
|----------------|------|----------------|
| Backend (`air`) | 稼働中 | `http://127.0.0.1:8080` — `/readyz` **200** |
| Frontend (`vite`) | 稼働中 | `http://127.0.0.1:5173/` **200** |
| Caddy 経由 | 稼働中 | `http://haohao.local/` **200** |
| OpenFGA | 稼働中 | `http://127.0.0.1:8088/healthz` **200** |

### Readiness レスポンス

`GET http://127.0.0.1:8080/readyz`

```json
{
  "status": "ok",
  "checks": {
    "clickhouse": { "status": "ok" },
    "openfga": { "status": "ok" },
    "postgres": { "status": "ok" },
    "redis": { "status": "ok" }
  }
}
```

### 稼働プロセス（抜粋）

- Frontend: `node .../frontend/node_modules/.bin/vite`（ポート 5173）
- Backend: `air -c .air.toml` → `.air/tmp/haohao-backend`（ポート 8080）

---

## `.env` の主要設定（秘密値は除く）

| 変数 | 値 |
|------|-----|
| `HTTP_PORT` | `8080` |
| `AUTH_MODE` | `zitadel`（README デフォルトの `local` ではない） |
| `APP_BASE_URL` | `http://haohao.local` |
| `FRONTEND_BASE_URL` | `http://haohao.local` |
| `POSTGRES_HOST_PORT` | `5433`（標準 5432 ではない） |
| `DATABASE_URL` | `postgres://haohao:***@127.0.0.1:5433/haohao?sslmode=disable` |
| `REDIS_ADDR` | `127.0.0.1:6379` |
| `FILE_STORAGE_DRIVER` | `seaweedfs_s3` |
| `OPENFGA_ENABLED` | `true` |
| `OPENFGA_STORE_ID` | `01KR52BJZQQ4AHJQHYZ83HX1GR` |

---

## Docker サービス

`compose.yaml` および `dev/zitadel/docker-compose.yml` 由来。収集時点ですべて **Up 3 hours** 前後。

| コンテナ | 状態 | ホスト側ポート |
|----------|------|----------------|
| `haohao-postgres` | healthy | `127.0.0.1:5433→5432` |
| `haohao-redis` | Up | `6379` |
| `haohao-clickhouse` | healthy | `8123`, `9000` |
| `haohao-openfga` | healthy | `127.0.0.1:8088→8080` |
| `haohao-openfga-postgres` | healthy | （内部） |
| `haohao-seaweedfs` | Up | `7333`, `8333`, `8888`, `9333`, `9340`, `23646` |
| `haohao-caddy` | Up | `80` |
| `zitadel-proxy-1` | Up | `8081→80` |
| `zitadel-zitadel-api-1` | healthy | （内部） |
| `zitadel-zitadel-login-1` | healthy | （内部） |
| `zitadel-postgres-1` | healthy | （内部） |

### 未起動プロファイル

- Open WebUI / Infinity（`open-webui` 系コンテナなし）

### リスニングポート（抜粋）

| ポート | 用途 |
|--------|------|
| 5173 | Vite（frontend） |
| 8080 | HaoHao backend |
| 8081 | Zitadel proxy |
| 8088 | OpenFGA |
| 6379 | Redis |
| 8333 | SeaweedFS S3 |
| 8888 | SeaweedFS Filer |
| 9333 | SeaweedFS Master |

---

## データベース（PostgreSQL）

- **接続**: database `haohao`, user `haohao` — OK
- **マイグレーション**: 最新 version **50**

### 行数（概算・`pg_stat_user_tables`）

| テーブル | n_live_tup（概算） |
|----------|-------------------|
| `drive_item_activities` | 6387 |
| `outbox_events` | 1552 |
| `audit_events` | 1391 |
| `local_search_index_jobs` | 1231 |
| `local_search_embeddings` | 620 |
| `medallion_pipeline_run_assets` | 517 |
| `medallion_assets` | 428 |
| `local_search_documents` | 404 |
| `medallion_pipeline_runs` | 288 |
| `drive_sync_events` | 257 |
| `file_objects` | 228 |
| `medallion_asset_edges` | 221 |
| `drive_index_jobs` | 221 |
| `drive_file_previews` | 221 |
| `drive_ocr_runs` | 214 |

### 集計（exact count）

| 対象 | 件数 |
|------|------|
| `users` | 8 |
| `tenants` | 2 |

---

## 開発用接続先（README より）

| サービス | URL |
|----------|-----|
| Frontend | `http://127.0.0.1:5173/` |
| Backend | `http://127.0.0.1:8080` |
| Readiness | `http://127.0.0.1:8080/readyz` |
| OpenFGA | `http://127.0.0.1:8088` |
| SeaweedFS Master UI | `http://127.0.0.1:9333` |
| SeaweedFS Filer UI | `http://127.0.0.1:8888` |
| SeaweedFS S3 | `http://127.0.0.1:8333` |
| Zitadel Console | `http://localhost:8081/ui/console?login_hint=zitadel-admin@zitadel.localhost` |
| Caddy（本環境） | `http://haohao.local` |

### 開発用ログイン（README）

```text
HaoHao local login
email:    demo@example.com
password: changeme123

Zitadel admin
login:    zitadel-admin@zitadel.localhost
password: Password1!
```

※ 本環境は `AUTH_MODE=zitadel` のため、実運用ログインは Zitadel 経由が主になる想定。

---

## プロジェクト資産

| パス | 備考 |
|------|------|
| `frontend/node_modules` | 約 333MB（インストール済み） |
| `bin/haohao` | 約 68MB（ビルド済みバイナリ） |
| `.env` | 存在（`.env.example` から派生） |
| `dev/zitadel/.env` | 存在 |

---

## クイックスタート参照

通常の初期構築:

```bash
scripts/setup-dev-env.sh
```

オプション:

```bash
scripts/setup-dev-env.sh --skip-app    # backend/frontend は起動しない
scripts/setup-dev-env.sh --no-install  # 依存ツールと npm install をスキップ
```

---

## 2026-05-21 セッション更新

- `AUTH_MODE=zitadel` の既存 backend は `http://127.0.0.1:8080/readyz` が OK。
- DB migration は version **51** まで適用済み。`0051_password_reset_tokens` により local password reset token を管理する。
- tenant admin password reset の API smoke は、別ポート `18084` で `AUTH_MODE=local` backend を起動して確認した。
- `reset-admin-smoke@example.com` は `acme` の `tenant_admin`、`reset-target-smoke@example.com` は同一 tenant の `todo_user` として作成済み。
- スモーク結果: 管理者 login `200`、password reset request `202`、reset complete `204`、新 password login `200`、使用済み token 再利用 `400`。
- 自動検証: `GOCACHE=/tmp/haohao-go-build go test ./backend/internal/service ./backend/internal/api` と `npm run build` は成功。
- その後の修正で、`AUTH_MODE=zitadel` の password reset complete は Zitadel password と local password hash の両方を更新する仕様になった。Zitadel password policy 違反は provider detail を `400` で返し、画面に表示する。

## 注意点・差分

1. **Node 24** — README は Node 22 推奨。CI/他メンバーとバージョンがずれる可能性あり。
2. **`air` / `migrate` / `sqlc` が PATH にない** — バックエンドは `air` で動作中。新ターミナルでは `make db-up` 等が失敗する可能性あり（`go install` 先を PATH に追加する必要がある場合あり）。
3. **ローカルは Caddy + Zitadel 構成** — 素の `127.0.0.1:5173` でも動くが、`.env` のベース URL は `haohao.local`。
4. **main が origin より 4 commit 先行** — push 前のローカル専用変更が含まれる。
5. **PostgreSQL ホストポート 5433** — README のデフォルト例（5432）と異なる。

---

## 再収集用コマンド（参考）

```bash
# Git
git status -sb && git log -1 --oneline

# ヘルスチェック
curl -sf http://127.0.0.1:8080/readyz | jq .
curl -sf -o /dev/null -w '%{http_code}\n' http://127.0.0.1:5173/
curl -sf -o /dev/null -w '%{http_code}\n' http://haohao.local/

# Docker
docker ps --format 'table {{.Names}}\t{{.Status}}\t{{.Ports}}'

# DB
make sql ARGS="-v ON_ERROR_STOP=1 -c 'select version from schema_migrations order by version desc limit 1;'"
make sql ARGS="-v ON_ERROR_STOP=1 -c \"select relname, n_live_tup from pg_stat_user_tables where schemaname='public' order by n_live_tup desc limit 15;\""
```
