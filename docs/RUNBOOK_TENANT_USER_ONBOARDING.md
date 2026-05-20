# Tenant User Onboarding Runbook

作成日: 2026-05-20

## 目的

この runbook は、HaoHao でテナントに新しいユーザーを追加する運用手順をまとめる。

HaoHao には大きく 4 つの経路がある。

| 経路 | 用途 | 主な source |
| --- | --- | --- |
| Tenant invitation | 未登録またはログイン前ユーザーを招待する推奨経路 | `local_override` |
| Tenant admin membership grant | 既に `users` に存在するユーザーへ role を直接付与する補助経路 | `local_override` |
| Tenant admin password reset | 同一 tenant の既存メンバーに reset URL を発行する復旧経路 | `local_override` / provider identity |
| IdP / SCIM 同期 | 外部 IdP / SCIM を source of truth にする経路 | `provider_claim` / `scim` |

通常運用では **Tenant invitation** を使う。既存ユーザーにすぐ role を追加したい場合だけ、membership grant を使う。

## 前提

- 操作者は browser session でログイン済みである。
- mutating API には `SESSION_ID` cookie と `X-CSRF-Token` header が必要。
- 操作者は platform global role `tenant_admin`、または対象 tenant の tenant role `tenant_admin` を持っている。
- 対象 tenant は active である。
- 付与できる tenant role は次の supported tenant roles に限る。
  - `customer_signal_user`
  - `data_pipeline_user`
  - `docs_reader`
  - `tenant_admin`
  - `todo_user`

## 開発用: ローカルDBとZitadelに一括作成する

ローカル開発環境で、HaoHao DB と Zitadel の両方に同じユーザーを作る場合は次を使う。

```bash
scripts/create-dev-zitadel-user.sh \
  --email acme-admin@example.com \
  --password Password1! \
  --tenant acme \
  --role tenant_admin \
  --display-name "Acme Admin"
```

この script は次をまとめて行う。

- Zitadel に Human User を作成する。既に存在する場合は既存の user ID を使う。
- `users` を upsert し、local password login 用の `password_hash` を更新する。
- `tenant_memberships` に `source = 'local_override'` で tenant role を upsert する。
- `user_identities` に `provider = 'zitadel'` と Zitadel subject を upsert する。

既定では `--password` をローカルDBとZitadelの両方に使う。分けたい場合は `--local-password` と `--zitadel-password` を指定する。

## 推奨手順: Tenant invitation で追加する

Tenant Admin UI では、対象 tenant detail の **Invitations** 画面から招待を作成する。

1. Tenant Admin で対象 tenant を開く。
2. **Invitations** へ移動する。
3. 招待先 email と role を入力する。
4. **Invite** を実行する。
5. ローカル SMTP / provider SMTP が有効な環境では、HaoHao accept URL 入りメールが招待先 email に送られる。
6. メール配送を使わない場合は、返された HaoHao accept URL を招待先ユーザーに手動で渡す。
7. 招待先ユーザーは accept URL から登録またはログインし、招待を承諾する。

通常の UX では、招待先ユーザーに渡す URL は **HaoHao の accept URL 1 つだけ**にする。Zitadel の初期化 URL、verification code、内部 API 用 token はユーザーに見せない。

API で作成する場合は次を使う。

```bash
curl -sS -c "$COOKIE_JAR" -b "$COOKIE_JAR" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $csrf" \
  -H "Idempotency-Key: $(uuidgen)" \
  -d '{"email":"new-user@example.com","roleCodes":["todo_user"]}' \
  "$BASE_URL/api/v1/admin/tenants/acme/invitations"
```

response には `token` と `acceptUrl` が含まれる。平文 token は作成 response でだけ返り、DB には `token_hash` が保存される。

backend は `tenant_invitation.created` outbox event に作成時の token を含め、outbox worker が pending / 未期限切れ / token hash 一致を確認してから plain text の招待メールを送る。token はメール本文の accept URL にだけ使い、log delivery では本文を出さない。

role を省略した場合、backend は `todo_user` を使う。

```json
{
  "email": "new-user@example.com"
}
```

### 招待 URL から新規登録する

招待先ユーザーは `acceptUrl` を開く。

```text
http://haohao.local/invitations/accept?token=<invitation-token>
```

未登録ユーザーの場合、画面には invitation の email が read-only で表示され、display name、password、password confirmation を入力して登録する。email は request body から受け取らず、invitation token から確定する。

frontend は次の API を呼ぶ。

```bash
curl -sS -c "$COOKIE_JAR" -b "$COOKIE_JAR" \
  -H 'Content-Type: application/json' \
  -H "Idempotency-Key: $(uuidgen)" \
  -d '{"token":"<invitation-token>","displayName":"New User","password":"Password1!"}' \
  "$BASE_URL/api/v1/invitations/register"
```

register 時の挙動:

- invitation が pending かつ未期限切れであることを検証する。
- Zitadel に同じ email の Human User が存在しない場合は作成し、指定 password を設定する。
- Zitadel に同じ email の未初期化 Human User が既に存在する場合は、backend が password reset code を取得して password を設定する。
- Zitadel に同じ email の初期化済み Human User が既に存在する場合は、password を上書きせず、通常ログインへ誘導する。
- local `users` と `user_identities(provider = 'zitadel')` を作成または更新する。
- invitation の `roleCodes` を `tenant_memberships` に `source = 'local_override'` で upsert する。
- invitation を accepted にし、audit event `tenant_invitation.accept` を記録する。
- ローカル `SESSION_ID` と `XSRF-TOKEN` を発行する。

この経路では、invitation 作成時点では Zitadel user を事前作成しない。Zitadel 連携は登録時に行う。

## 開発用: Mailpit で招待メールを確認する

ローカルでは Mailpit を使うと、Gmail や SendGrid / SES へ実配送せずに SMTP 送信とメール本文を確認できる。

`make up` で Mailpit container `haohao-mailpit` が起動する。

```text
SMTP:   127.0.0.1:1025
Web UI: http://127.0.0.1:8025
```

招待メールを Mailpit に送る場合は `.env` を次に切り替え、backend を再起動する。

```dotenv
EMAIL_DELIVERY_MODE=smtp
EMAIL_FROM=no-reply@haohao.local
SMTP_HOST=127.0.0.1
SMTP_PORT=1025
SMTP_USERNAME=
SMTP_PASSWORD=
SMTP_STARTTLS=false
```

確認手順:

1. `make up` で Mailpit を起動する。
2. backend を上記 SMTP 設定で起動する。
3. `http://haohao.local/tenant-admin/acme/invitations` で招待を作成する。
4. `http://127.0.0.1:8025` を開く。
5. 件名 `HaoHao tenant invitation` のメールが届き、本文に `http://haohao.local/invitations/accept?token=...` が含まれることを確認する。

API だけで確認する場合は Mailpit API も使える。

```bash
curl -sS 'http://127.0.0.1:8025/api/v1/messages'
```

2026-05-21 の実地確認では、一時 backend を `HTTP_PORT=18085`、`EMAIL_DELIVERY_MODE=smtp`、`SMTP_HOST=127.0.0.1`、`SMTP_PORT=1025` で起動し、`mailpit-1779306215-1005646@example.com` 宛の招待メールが Mailpit に届くことを確認した。Mailpit message ID は `0KczVHMR4e9Q4GOxsimLf2`。本文には `http://haohao.local/invitations/accept?token=...` が含まれていた。

### 既存ユーザーが招待を承諾する

既に HaoHao / Zitadel のアカウントが初期化済みのユーザーは、Sign in with Zitadel でログインした後に同じ accept URL を開く。ログイン中ユーザーの email が invitation の email と一致する場合、frontend は次の API で承諾する。

```bash
curl -sS -c "$COOKIE_JAR" -b "$COOKIE_JAR" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $csrf" \
  -H "Idempotency-Key: $(uuidgen)" \
  -d '{"token":"<invitation-token>"}' \
  "$BASE_URL/api/v1/invitations/accept"
```

accept 時の挙動:

- ログイン中ユーザーの email が invitation の `invitee_email_normalized` と一致しない場合は 403。
- invitation が pending かつ未期限切れでない場合は accept できない。
- invitation の `roleCodes` が `tenant_memberships` に `source = 'local_override'` で upsert される。
- ユーザーに `default_tenant_id` がない場合は、招待 tenant が default tenant になる。
- audit event `tenant_invitation.accept` が記録される。

## 既存ユーザー向け: Membership grant で直接追加する

既に `users` に存在し、無効化されていないユーザーには、Tenant Admin の **Members** 画面から role を直接 grant できる。

1. Tenant Admin で対象 tenant を開く。
2. **Members** へ移動する。
3. ユーザー email と role を入力する。
4. **Grant** を実行する。
5. Members 一覧に `source = local_override` の role が表示されることを確認する。

API で実行する場合は次を使う。

```bash
curl -sS -c "$COOKIE_JAR" -b "$COOKIE_JAR" \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $csrf" \
  -d '{"userEmail":"existing-user@example.com","roleCode":"todo_user"}' \
  "$BASE_URL/api/v1/admin/tenants/acme/memberships"
```

この経路の制約:

- `users.email` に存在しない email は `tenant admin user not found` 系の error になる。
- `users.deactivated_at` が有効なユーザーには付与できない。
- 付与される membership source は常に `local_override`。
- audit event `tenant_role.grant` が記録される。

local role を revoke する場合は、Members 一覧の revoke 操作、または次の API を使う。

```bash
curl -sS -c "$COOKIE_JAR" -b "$COOKIE_JAR" \
  -X DELETE \
  -H "X-CSRF-Token: $csrf" \
  "$BASE_URL/api/v1/admin/tenants/acme/memberships/<user-public-id>/roles/todo_user"
```

revoke は `source = 'local_override'` の active role だけを無効化する。`provider_claim` や `scim` 由来の role は外部 source of truth に戻される可能性があるため、この API では削除しない。

## 既存メンバー向け: Tenant admin password reset

既に対象 tenant の active member になっているユーザーには、Tenant Admin の **Members** 画面から password reset を要求できる。これは tenant admin が password を直接設定する機能ではなく、対象ユーザーへ HaoHao reset URL を送る機能である。

1. Tenant Admin で対象 tenant を開く。
2. **Members** へ移動する。
3. 対象ユーザー行の password reset 操作を実行する。
4. confirmation dialog で対象 email を確認して実行する。
5. 返却された `channels` を確認する。

API で実行する場合は次を使う。

```bash
curl -sS -c "$COOKIE_JAR" -b "$COOKIE_JAR" \
  -X POST \
  -H "X-CSRF-Token: $csrf" \
  "$BASE_URL/api/v1/admin/tenants/acme/memberships/<user-public-id>/password-reset"
```

response:

```json
{
  "channels": ["zitadel", "local"]
}
```

`channels` の意味:

- `zitadel`: `user_identities(provider = 'zitadel')` があり、reset 完了時に Zitadel password も更新する。
- `local`: `users.password_hash` があり、HaoHao local reset token を作成して email outbox に積んだ。

`AUTH_MODE=zitadel` では login に使う credential は Zitadel 側にあるため、HaoHao reset URL の完了時に Zitadel password と local password hash の両方を更新する。`AUTH_MODE=local` のスモークでは `local` channel が返る。

Zitadel password policy に違反した password を reset 完了画面で入力した場合、backend は Zitadel の応答本文から `message` / `detail` / `reason` などを抽出し、`400 Bad Request` の problem detail として返す。frontend はその detail を画面のエラーメッセージに表示する。`password` のような弱い password は `internal server error` ではなく、Zitadel 由来の拒否理由として表示される。

制約:

- 操作者は対象 tenant の `tenant_admin`、または global `tenant_admin` である必要がある。
- 対象ユーザーは同じ tenant の active member である必要がある。
- `users.deactivated_at` が有効なユーザーには実行できない。
- SCIM managed identity には実行しない。SCIM が source of truth の場合は IdP / SCIM 側で password policy を管理する。
- 対象ユーザーに Zitadel identity も local password もない場合は reset channel がないため失敗する。

local reset URL は `outbox_events` の `aggregate_type = 'password_reset'` に積まれる。開発環境で email が実配送されない場合は `docs/RUNBOOK_ACCOUNT_SETTINGS.md` の outbox 確認手順を使う。

## IdP / SCIM 管理のユーザー追加

IdP / SCIM で tenant membership を管理する場合、HaoHao は `tenant:<tenant_slug>:<role_code>` 形式の group / claim を tenant role として同期する。

例:

```text
tenant:acme:todo_user
tenant:acme:docs_reader
```

同期後の membership source は入口に応じて `provider_claim` または `scim` になる。Tenant Admin UI には表示されるが、通常の revoke ボタンでは削除しない。

外部管理 role を外したい場合は、IdP / SCIM 側の group assignment を変更する。アプリ側で一時的な local override を追加すると、外部 source と混在するため、運用上の source of truth を明確にしてから実行する。

## 確認方法

UI では、Tenant Admin の Members で対象ユーザーと role を確認する。

開発用の end-to-end 確認では、次の流れを見る。

1. Tenant Admin の Invitations で `login_only5@example.com` の invitation を作る。
2. 発行された `http://haohao.local/invitations/accept?token=...` だけを開く。
3. display name と password を入力し、`Invitation accepted for Acme.` が表示されることを確認する。
4. 別 session で `/login` から Sign in with Zitadel を実行し、同じ email / password でログインできることを確認する。
5. logout 後に HaoHao session が消え、再ログイン時に Zitadel が login name 入力へ戻ることを確認する。
6. 必要に応じて `/account` で display name、email change request、password change の導線を確認する。通常ユーザーのアカウント設定は `docs/RUNBOOK_ACCOUNT_SETTINGS.md` を参照する。

API では tenant detail を取得する。

```bash
curl -sS -c "$COOKIE_JAR" -b "$COOKIE_JAR" \
  "$BASE_URL/api/v1/admin/tenants/acme"
```

DB で確認する場合は read-only に留める。

```sql
SELECT
  u.email,
  t.slug AS tenant_slug,
  r.code AS role_code,
  tm.source,
  tm.active,
  tm.created_at,
  tm.updated_at
FROM tenant_memberships tm
JOIN users u ON u.id = tm.user_id
JOIN tenants t ON t.id = tm.tenant_id
JOIN roles r ON r.id = tm.role_id
WHERE t.slug = 'acme'
  AND u.email = 'new-user@example.com'
ORDER BY r.code, tm.source;
```

pending invitation は次で確認する。

```sql
SELECT
  i.public_id,
  t.slug AS tenant_slug,
  i.invitee_email_normalized,
  i.role_codes,
  i.status,
  i.expires_at,
  i.created_at,
  i.updated_at
FROM tenant_invitations i
JOIN tenants t ON t.id = i.tenant_id
WHERE t.slug = 'acme'
  AND i.invitee_email_normalized = 'new-user@example.com'
ORDER BY i.created_at DESC;
```

監査では次の action を確認する。

- `tenant_invitation.create`
- `tenant_invitation.accept`
- `tenant_invitation.revoke`
- `tenant_role.grant`
- `tenant_role.revoke`
- `tenant_member.password_reset.request`

## トラブルシューティング

### 403 になる

操作者が対象 tenant の `tenant_admin` ではない、または CSRF token が不足している可能性が高い。`/api/v1/csrf` を取得し、`X-CSRF-Token` header を付け直す。

### 直接 grant で user not found になる

membership grant は既存 `users` にだけ使える。未登録ユーザーやまだログインしていないユーザーには invitation を使う。

### 招待登録で `Zitadel identity provisioning is not configured` になる

backend が `ZITADEL_MANAGEMENT_API_TOKEN` なしで起動している。Zitadel 起動後に dev bootstrap PAT を `.env` へ反映し、backend を再起動する。

```bash
scripts/configure-dev-caddy-env.sh
make backend-dev
```

このエラーは invitation 作成ではなく、招待 URL から新規登録して Zitadel user を作成または復旧する時に発生する。

### 招待 accept で email mismatch になる

accept 操作をしているログインユーザーの email と invitation の normalized email が一致していない。正しいユーザーでログインし直すか、誤った invitation を revoke して作り直す。

### 招待登録後に通常ログインへ誘導される

同じ email の Zitadel Human User が既に初期化済みで存在する。HaoHao は既存ユーザーの password を上書きしないため、Sign in with Zitadel でログインしてから招待を承諾する。

### テナント管理者の password reset が 403 になる

操作者が対象 tenant の `tenant_admin` ではない、対象ユーザーが同じ tenant の member ではない、または CSRF token が不足している可能性がある。`account-smoke-20260521@example.com` は 2026-05-21 時点の local DB では `acme` の `tenant_admin` として確認済み。

### テナント管理者の password reset が channel なしで失敗する

対象ユーザーに `user_identities(provider = 'zitadel')` も `users.password_hash` もない状態。Zitadel identity を紐づけるか、local password を持つユーザーとして作成してから再実行する。

### Reset 完了で password policy error が表示される

Zitadel の password policy に違反している。表示された provider detail に従って、より強い password を入力する。HaoHao は provider detail を隠さず画面へ返すため、`internal server error` になっている場合は backend の provider error mapping を確認する。

### 旧フローで作られた未初期化ユーザーが登録できない

現在の register 経路は、Zitadel 上に `passwordChanged` がない未初期化 Human User を検出し、password reset code を使って復旧する。失敗する場合は `ZITADEL_MANAGEMENT_API_TOKEN`、Zitadel Management / User API の応答、対象 email の Zitadel user 状態を確認する。

### 招待が期限切れになる

`INVITATION_TTL` の既定は `168h`。期限切れ invitation は accept できないため、新しい invitation を作成する。

### accept URL が期待した host にならない

`acceptUrl` は `FRONTEND_BASE_URL` から組み立てられる。embedded frontend では app base URL、dev server 分離時は frontend dev server URL になる。

### Mailpit に招待メールが届かない

まず `docker compose ps mailpit` で `haohao-mailpit` が起動していることを確認する。次に backend が `EMAIL_DELIVERY_MODE=smtp`、`SMTP_HOST=127.0.0.1`、`SMTP_PORT=1025` で再起動済みか確認する。outbox worker が無効な場合は `tenant_invitation.created` が処理されないため、`OUTBOX_WORKER_ENABLED=true` にする。Mailpit UI は `http://127.0.0.1:8025`。

## 関連ファイル

- `backend/internal/api/tenant_invitations.go`
- `backend/internal/service/tenant_invitation_service.go`
- `backend/internal/service/email_service.go`
- `backend/internal/service/zitadel_user_provisioning_service.go`
- `backend/internal/api/tenant_admin.go`
- `backend/internal/service/tenant_admin_service.go`
- `frontend/src/views/InvitationAcceptView.vue`
- `frontend/src/views/tenant-admin/TenantAdminTenantInvitationsView.vue`
- `frontend/src/views/tenant-admin/TenantAdminTenantMembersView.vue`
- `db/queries/tenant_invitations.sql`
- `db/queries/tenant_admin.sql`
- `docs/AUTH_AUTHZ_CURRENT_STATE.md`
- `docs/RUNBOOK_ACCOUNT_SETTINGS.md`
- `docs/TUTORIAL_P5_TENANT_ADMIN_UI.md`
- `docs/TUTORIAL_P7_WEB_SERVICE_COMMON.md`
