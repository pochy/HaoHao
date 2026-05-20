# Account Settings Runbook

作成日: 2026-05-21

## 目的

この runbook は、HaoHao の一般ユーザー向けアカウント設定と、ログイン前のパスワード再発行導線を整理する。

対象範囲:

- ログイン前のパスワード再発行要求
- リセット URL からの新パスワード設定
- ログイン後の氏名変更
- ログイン後のメールアドレス変更開始と検証
- ログイン後のパスワード変更
- テナント管理者による同一テナントメンバーのパスワード再発行
- Zitadel と HaoHao local DB の責務分担

## 現在の UX

ログイン前:

1. `/login` を開く。
2. **Forgot password?** から `/forgot-password` へ移動する。
3. email を入力して **Send reset instructions** を実行する。
4. アカウント存在有無を漏らさないため、存在しない email でも同じ成功メッセージを表示する。
5. 送信された URL `/reset-password?token=...` を開き、新しい password を設定する。

ログイン後:

1. 右上のユーザー表示を開く、または `/account` へ移動する。
2. **Profile** で display name を変更する。
3. **Email address** で新しい email を入力し、verification code を受け取る。
4. **Password** で現在の password と新しい password を入力して変更する。
5. **Identity provider** で provider / managed by / auth mode を確認する。

## 認証モード別の責務

| 項目 | `AUTH_MODE=zitadel` | `AUTH_MODE=local` |
| --- | --- | --- |
| Forgot password | HaoHao reset URL を発行し、完了時に Zitadel password と local password hash を同じ値へ更新 | local password hash がある場合は HaoHao local reset URL を発行 |
| Display name | Zitadel Human profile と local `users.display_name` を更新 | local `users.display_name` を更新 |
| Email change | Zitadel email change / verify API に委譲し、検証後に local email / identity を更新 | 現時点では未対応 |
| Password change | Zitadel password API に委譲 | current password を `crypt()` で検証して local password hash を更新 |
| SCIM managed identity | アカウント画面からの変更不可 | 対象外 |

Zitadel mode では、HaoHao はブラウザに JWT を持たせない。Zitadel が本人確認と credential 管理を担当し、HaoHao は `SESSION_ID` / `XSRF-TOKEN` による BFF session を担当する。

## API

### 現在のアカウント情報

```text
GET /api/v1/account
```

ログイン中ユーザー、identity provider、auth mode、管理元を返す。CSRF は不要。

### パスワード再発行要求

```text
POST /api/v1/account/password-reset/request
```

body:

```json
{
  "email": "user@example.com"
}
```

この endpoint はログイン不要。アカウント存在有無を漏らさないため、処理結果に関わらず成功時は `202` を返す。

処理内容:

- `AUTH_MODE=zitadel` で `user_identities(provider = 'zitadel')` がある場合は HaoHao reset URL を発行する。完了時に Zitadel password と local `users.password_hash` を同じ新 password へ更新する。
- `AUTH_MODE=local` で `users.password_hash` がある場合は `password_reset_tokens` に hash 化した token を保存し、`/reset-password?token=...` の URL を email outbox に積む。
- local reset token は平文を DB に保存しない。DB には `token_hash`、`expires_at`、`used_at`、`source` を保存する。
- `PASSWORD_RESET_TTL` の既定は `24h`。

### パスワード再発行完了

```text
POST /api/v1/account/password-reset/complete
```

body:

```json
{
  "token": "<reset-token>",
  "newPassword": "Password2!"
}
```

この endpoint はログイン不要。valid な未使用 token の場合だけ password を更新し、token を使用済みにする。`AUTH_MODE=zitadel` で Zitadel identity があるユーザーは Zitadel password と local `users.password_hash` の両方を更新する。期限切れ、存在しない、使用済み token は `400 invalid or expired password reset token` になる。

Zitadel password policy に違反した場合は、Zitadel の応答本文から抽出した理由を `400 Bad Request` の detail として返す。frontend の `/reset-password` は API error detail を表示するため、`password` のような弱い password は `internal server error` ではなく provider 由来の理由として画面に出る。

### 氏名変更

```text
PATCH /api/v1/account/profile
```

必要:

- `SESSION_ID` cookie
- `X-CSRF-Token` header

body:

```json
{
  "displayName": "New Display Name"
}
```

### パスワード変更

```text
POST /api/v1/account/password/change
```

必要:

- `SESSION_ID` cookie
- `X-CSRF-Token` header

body:

```json
{
  "currentPassword": "Password1!",
  "newPassword": "Password2!"
}
```

### メールアドレス変更開始

```text
POST /api/v1/account/email/change
```

必要:

- `SESSION_ID` cookie
- `X-CSRF-Token` header

body:

```json
{
  "newEmail": "new-user@example.com"
}
```

Zitadel v2 API では、email 変更開始の payload は `email` と `sendCode` を同じ階層に置く。

```json
{
  "email": "new-user@example.com",
  "sendCode": {}
}
```

`sendCode.email` のようにネストすると Zitadel が拒否し、HaoHao 側では 500 になる。2026-05-21 の動作確認でこの問題を検出し、修正済み。

### メールアドレス変更検証

```text
POST /api/v1/account/email/verify
```

必要:

- `SESSION_ID` cookie
- `X-CSRF-Token` header

body:

```json
{
  "code": "123456"
}
```

検証成功後、Zitadel 側の email を取得し、local `users.email` と `user_identities(provider='zitadel')` を更新する。

## Audit

アカウント設定では次の audit action を記録する。

- `account.password_reset.request`
- `account.password_reset.complete`
- `account.profile.update`
- `account.password.change`
- `account.email.change.request`
- `account.email.change.verify`

## 開発用 smoke

Caddy 開発環境では、次の host を前提に確認する。

```text
http://haohao.local
http://zitadel.haohao.local
```

検証ユーザーを作る。

```bash
scripts/create-dev-zitadel-user.sh \
  --email account-smoke@example.com \
  --password Password1! \
  --display-name "Account Smoke" \
  --tenant acme \
  --role tenant_admin
```

ブラウザ確認:

1. `/login` で **Forgot password?** が表示される。
2. `/forgot-password` で email を送信し、成功メッセージが出る。
3. `/login` から **Sign in with Zitadel** を実行し、検証ユーザーでログインできる。
4. `/account` が表示される。
5. display name を変更し、右上のユーザー表示も更新される。
6. email change を開始し、verification code 入力欄が表示される。
7. password を変更し、ログアウト後に新しい password で再ログインできる。

2026-05-21 の確認では、`account-smoke-20260521@example.com` を使い、上記のうち email verification code の入力以外を通した。verification code の最終入力は実メールまたは返却コードの取得が必要なため、手元の mail delivery 設定に依存する。

### local reset API smoke

Zitadel OIDC session を使わずに local reset 経路だけを確認する場合は、別ポートで local auth backend を起動する。

```bash
set -a && source .env && set +a && \
AUTH_MODE=local HTTP_PORT=18084 DB_MIGRATION_CHECK_MODE=warn \
GOCACHE=/tmp/haohao-go-build go run ./backend/cmd/main
```

2026-05-21 の確認では次を通した。

1. `reset-admin-smoke@example.com` を `acme` の `tenant_admin` として local login。
2. `reset-target-smoke@example.com` に対して tenant admin password reset API を実行し、`202 Accepted` と `channels:["local"]` を確認。
3. `outbox_events` の `aggregate_type = 'password_reset'` から reset URL を確認。
4. `POST /api/v1/account/password-reset/complete` が `204 No Content` になることを確認。
5. 対象ユーザーが新 password で local login できることを確認。
6. 同じ token の再利用が `400 invalid or expired password reset token` になることを確認。

## トラブルシューティング

### `/api/v1/account` が 401 になる

ログインしていない、または `SESSION_ID` が切れている。`/login` から再ログインする。

### state-changing request が 403 になる

`X-CSRF-Token` が不足または古い。ブラウザ UI では通常自動付与される。手動 curl の場合は `/api/v1/csrf` で `XSRF-TOKEN` cookie を発行し、同じ値を header に入れる。

### Forgot password が画面上で成功しない

`/api/v1/account/password-reset/request` の network status を確認する。Zitadel mode では `ZITADEL_MANAGEMENT_API_TOKEN` と Zitadel user API への疎通が必要。存在しない email でも UI には同じ成功メッセージを出すため、ログで実際の provider 応答を確認する。local reset URL が必要な場合は、対象 `users.password_hash` が `NULL` ではないことも確認する。

### Reset URL が見つからない

開発環境で email が実配送されない場合は outbox を確認する。

```sql
SELECT id, payload->>'body'
FROM outbox_events
WHERE aggregate_type = 'password_reset'
ORDER BY id DESC
LIMIT 5;
```

log email mode では email body もログに出る。

### Reset 完了が password policy で失敗する

入力 password が Zitadel の password policy に違反している。HaoHao は 8 文字未満のような最小入力不備は `invalid account input` として返し、Zitadel まで到達した policy 違反は provider detail を `400` で返す。画面には `toApiErrorMessage` 経由で detail が表示される。

確認ポイント:

- `/api/v1/account/password-reset/complete` の response status が `400` であること。
- response body の `detail` に Zitadel 由来の message / detail / reason が含まれること。
- `application_error` log に同じ request が `500` として出ていないこと。

### Email change が `internal server error` になる

Zitadel user API の payload 形状、`ZITADEL_MANAGEMENT_API_TOKEN`、対象 user ID を確認する。特に v2 email change は `{"email":"...","sendCode":{}}` が正しい。

### SCIM managed identity を変更できない

SCIM が source of truth の identity は、HaoHao の account settings から変更しない。IdP / SCIM 側で profile、email、password policy を管理する。

## 関連ファイル

- `backend/internal/api/account.go`
- `backend/internal/service/account_service.go`
- `backend/internal/service/zitadel_user_provisioning_service.go`
- `db/migrations/0051_password_reset_tokens.up.sql`
- `db/queries/password_reset_tokens.sql`
- `db/queries/users.sql`
- `db/queries/identities.sql`
- `frontend/src/views/AccountView.vue`
- `frontend/src/views/ForgotPasswordView.vue`
- `frontend/src/views/ResetPasswordView.vue`
- `frontend/src/api/account.ts`
- `docs/AUTH_AUTHZ_CURRENT_STATE.md`
- `docs/RUNBOOK_DEV_CADDY_REVERSE_PROXY.md`
- `docs/RUNBOOK_TENANT_USER_ONBOARDING.md`
