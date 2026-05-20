# Tenant User Onboarding Runbook

作成日: 2026-05-20

## 目的

この runbook は、HaoHao でテナントに新しいユーザーを追加する運用手順をまとめる。

HaoHao には大きく 3 つの経路がある。

| 経路 | 用途 | 主な source |
| --- | --- | --- |
| Tenant invitation | 未登録またはログイン前ユーザーを招待する推奨経路 | `local_override` |
| Tenant admin membership grant | 既に `users` に存在するユーザーへ role を直接付与する補助経路 | `local_override` |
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
5. 返された accept URL、または配送された招待導線を招待先ユーザーに渡す。
6. 招待先ユーザーがログイン後、招待を accept する。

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

role を省略した場合、backend は `todo_user` を使う。

```json
{
  "email": "new-user@example.com"
}
```

招待先ユーザーが accept する API は次。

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

## トラブルシューティング

### 403 になる

操作者が対象 tenant の `tenant_admin` ではない、または CSRF token が不足している可能性が高い。`/api/v1/csrf` を取得し、`X-CSRF-Token` header を付け直す。

### 直接 grant で user not found になる

membership grant は既存 `users` にだけ使える。未登録ユーザーやまだログインしていないユーザーには invitation を使う。

### 招待 accept で email mismatch になる

accept 操作をしているログインユーザーの email と invitation の normalized email が一致していない。正しいユーザーでログインし直すか、誤った invitation を revoke して作り直す。

### 招待が期限切れになる

`INVITATION_TTL` の既定は `168h`。期限切れ invitation は accept できないため、新しい invitation を作成する。

### accept URL が期待した host にならない

`acceptUrl` は `FRONTEND_BASE_URL` から組み立てられる。embedded frontend では app base URL、dev server 分離時は frontend dev server URL になる。

## 関連ファイル

- `backend/internal/api/tenant_invitations.go`
- `backend/internal/service/tenant_invitation_service.go`
- `backend/internal/api/tenant_admin.go`
- `backend/internal/service/tenant_admin_service.go`
- `frontend/src/views/tenant-admin/TenantAdminTenantInvitationsView.vue`
- `frontend/src/views/tenant-admin/TenantAdminTenantMembersView.vue`
- `db/queries/tenant_invitations.sql`
- `db/queries/tenant_admin.sql`
- `docs/AUTH_AUTHZ_CURRENT_STATE.md`
- `docs/TUTORIAL_P5_TENANT_ADMIN_UI.md`
- `docs/TUTORIAL_P7_WEB_SERVICE_COMMON.md`
