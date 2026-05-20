# 認証・認可の現状整理

## 目的

この文書は、現在の HaoHao プロジェクトに実装されている認証・認可の構造を、コードを追うための入口として整理する。

対象は主に次の領域。

- Browser API の Cookie セッション認証
- Zitadel/OIDC ログイン
- External API / M2M / SCIM の Bearer token 認証
- tenant role による粗い認可
- OpenFGA による Drive / Dataset / Data Pipeline の細粒度認可
- Zitadel / AuthzService / OpenFGA の責務分担と request 評価順
- 関連する DB テーブル、設定値、運用上の注意点

## 全体像

HaoHao の認証・認可は、API surface ごとに入口が分かれている。

| Surface | 主な path | 認証方式 | 主な認可 |
| --- | --- | --- | --- |
| Browser | `/api/v1/*` | `SESSION_ID` Cookie + state-changing request の `X-CSRF-Token` | active tenant + API ごとの tenant role + 必要に応じて OpenFGA |
| OIDC login | `/api/v1/auth/login`, `/api/v1/auth/callback` | Zitadel OIDC code flow + PKCE | ローカル session 発行後に通常の Browser 認可へ移行 |
| External API | `/api/external/*` | Zitadel 発行 JWT Bearer token | audience / scope prefix / provider role / tenant access / route-level scope / OpenFGA |
| M2M | `/api/m2m/*` | Zitadel 発行 JWT Bearer token | human claim 排除 + registered machine client + allowed scope |
| SCIM | `/api/scim/v2/*` | Zitadel 発行 JWT Bearer token | audience + `SCIM_REQUIRED_SCOPE` |
| Docs | `/docs`, `/docs/*` | 設定により Cookie session 必須 | `docs_reader` role |

主要な組み立ては `backend/internal/app/app.go` で行われる。Gin middleware として request id、security headers、body limit、Browser CORS が登録され、設定により tracing / metrics が挿入される。その後、rate limit、request logger、recovery、docs auth、markdown docs、External CORS、external auth、M2M auth、SCIM auth が登録され、その上で Huma の route が登録される。

## 認証・認可レイヤーの分担

### 要約

HaoHao の認証・認可は **IdP（現状 Zitadel）+ アプリ内 tenant role（`AuthzService`）+ ReBAC エンジン（現状 OpenFGA）** の 3 層で構成される。役割はまったく異なり、**本番では Zitadel と OpenFGA の両方を有効にする**設計である。

製品名としての Zitadel / OpenFGA は、それぞれ他 IdP（Auth0、Keycloak 等）や他 ReBAC エンジン（SpiceDB、OPA 等）に置き換え可能だが、現行コードは Zitadel + OpenFGA 前提で実装されている。

### 一言で言うと

| | Zitadel | OpenFGA |
| --- | --- | --- |
| レイヤー | 認証 (Authentication) | 認可 (Authorization) |
| 問い | この人 / クライアントは誰か | この resource に対してこの操作をしてよいか |
| 例 | ログイン、JWT 発行、SCIM provisioning | file `can_download`、folder 継承、share link |

その間に **`AuthzService`** があり、local user / tenant / tenant role / active tenant を解決する。

```text
Zitadel          → 誰がログインしたか / token は正当か
AuthzService     → どの tenant に入れるか / tenant role は何か
OpenFGA          → この file / folder / dataset に具体的に何ができるか
```

さらに tenant 単位の機能 ON/OFF は **`EntitlementService`** が別軸で担当する。

| レイヤー | 主なコンポーネント | 問い | 典型例 |
| --- | --- | --- | --- |
| 認証 (AuthN) | Zitadel、Redis session | 誰が request を送っているか | OIDC login、JWT 署名検証、SCIM provisioning |
| 粗い認可 | `AuthzService`、PostgreSQL | どの tenant に入れるか、どの tenant role を持つか | `todo_user`、`tenant_admin`、active tenant 解決 |
| 細粒度認可 | OpenFGA | この resource に対してこの操作をしてよいか | file `can_download`、folder 継承、share link |
| 機能ゲート | `EntitlementService` | tenant 単位で機能自体が有効か | `support_access.enabled`、webhook 有効化 |

開発環境では `AUTH_MODE=local` や `OPENFGA_ENABLED=false` により片方だけ無効化できる。本番相当の確認には Zitadel + OpenFGA 両方を有効にする。

### Zitadel の役割

Zitadel は Identity Provider (IdP) として使われる。HaoHao アプリ内の resource permission グラフそのものは Zitadel では管理しない。

担当:

- Browser OIDC login (`/api/v1/auth/login`, `/api/v1/auth/callback`) — code flow + PKCE → ローカル session 発行
- External / M2M / SCIM 向け JWT の issuer
- JWT 署名検証（`BearerVerifier`）
- IdP 側 group / Zitadel project role claim の提供 — `external_api_user` や `tenant:acme:todo_user` など
- SCIM user provisioning
- 招待登録時の Zitadel Human User 作成と未初期化ユーザー復旧（設定時）

担当しない:

- 「Alice は file X を編集できるか」のような resource 単位判定
- folder 継承・share link・group 共有の関係グラフ評価
- Dataset / Work Table / Data Pipeline の permission relation

主要ファイル:

- `backend/internal/auth/oidc_client.go`
- `backend/internal/auth/bearer_verifier.go`
- `backend/internal/service/oidc_login_service.go`
- `backend/internal/service/identity_service.go`
- `backend/internal/service/provisioning_service.go`
- `backend/internal/middleware/external_auth.go`

Zitadel claim は粗い認可の入力になる。External API 入口の `EXTERNAL_REQUIRED_ROLE` は token 上の provider role を見る。tenant membership 同期は `tenant:<tenant_slug>:<role_code>` 形式の group claim を期待する。詳細は External API 認証節と Tenant role 認可節を参照。

### AuthzService の役割

Zitadel や local login で確定した principal を、HaoHao アプリ内の user / tenant / role に正規化する中間レイヤー。

担当:

- local `users` / `user_identities` への解決
- global role / tenant role の DB 同期と参照
- active tenant / tenant access の解決
- Browser / External 共通の `AuthContext` 組み立て
- platform admin (`tenant_admin` global role) の全 tenant アクセス

担当しない:

- resource 単位の owner / editor / viewer
- folder 継承や share link 条件

Browser API では多くの route が `requireActiveTenantAnyRole` を通る。API によって tenant role 要件は異なる。

- Drive Browser API: active tenant のみ（特定 tenant role 不要）
- Todo / Data Pipeline 等: `todo_user` / `data_pipeline_user` 等を要求
- tenant admin API: global または tenant 単位の `tenant_admin`

### OpenFGA の役割

OpenFGA は **リソース単位の細粒度認可 (ReBAC)** を担当する。Drive / Dataset / Data Pipeline 向けに、Google Drive 相当の共有・継承・share link を relation graph で表現する。`docs/OPENFGA_IMPLEMENTATION_PLAN.md` でも、Drive file / folder の Owner / Editor / Viewer 判定、folder 継承、user / group 共有、share link、operation ごとの `can_view` / `can_edit` / `can_delete` / `can_share` / `can_download` に限定して導入されている。

OpenFGA が得意な関係ベースの判定:

- owner → editor → viewer の階層
- folder から file / child folder への権限継承
- group member 経由の共有
- share link + 有効期限 (`not_expired` condition)

担当:

- Drive file / folder / workspace の owner / editor / viewer
- folder から child folder / file への権限継承
- user / group 共有
- share link relation と `not_expired` condition
- Dataset / Work Table / Data Pipeline / data scope の permission relation

担当しない:

- ユーザーのログイン、session 発行
- JWT の発行、issuer / audience 検証
- tenant への所属そのもの（それは `AuthzService` + DB）
- tenant 単位 feature の ON/OFF

主要ファイル:

- `backend/internal/service/openfga_client.go`
- `backend/internal/service/drive_authorization_service.go`
- `backend/internal/service/dataset_authorization_service.go`
- `backend/internal/service/drive_authz_ids.go`
- `openfga/drive.fga`

OpenFGA は `OPENFGA_ENABLED` で有効化する。本番では `OPENFGA_ENABLED=true` と `OPENFGA_FAIL_CLOSED=true` をセットで使うのが自然。詳細は OpenFGA 共通節を参照。

### なぜ Zitadel と OpenFGA の両方が必要か

Zitadel と OpenFGA は置き換え関係ではなく、**直列の別ステップ**である。

#### 問題領域が違う

- **Zitadel**: 組織全体の identity 管理（誰が存在するか、どうログインするか、粗い IdP role）
- **AuthzService**: tenant 所属と tenant role（アプリ内の粗い認可）
- **OpenFGA**: アプリ内 resource ごとの permission（この folder のこの file を誰が見れるか）

Google Drive 相当の共有を DB の tenant role だけで表現しようとすると、folder 継承・group 共有・share link を SQL で都度再実装することになり、OpenFGA が担っている部分と重複する。

#### Zitadel role だけでは足りない例

| 要件 | Zitadel / IdP role | AuthzService / tenant role | OpenFGA |
| --- | --- | --- | --- |
| ユーザー認証 | 担当 | 担当しない | 担当しない |
| M2M client 認証 | JWT 発行・検証 | machine client DB 登録 | 担当しない |
| tenant 所属 | claim 同期の入力 | 担当 | 担当しない |
| API 入口の粗い制限 | provider role / scope | tenant role | 担当しない |
| 「この file だけ viewer」 | 表現しにくい | 表現しにくい | 自然 |
| folder 配下への継承 | 不可 | 不可 | 得意 |
| share link + 期限 | 不可 | 不可 | condition で対応 |
| group 共有 | IdP group と混在しやすい | 表現しにくい | Drive group として独立管理 |
| 権限変更の audit / 一覧 | アプリ DB 側 | role 変更のみ | tuple + DB 連動 |

Zitadel は **組織レベルの role**、OpenFGA は **リソースレベルの relation** という分担である。

#### Zitadel で認可までやれないのか

Zitadel には project role / org role があり、HaoHao でも **粗い認可** に使っている。

- External API 入口: `external_api_user`
- tenant membership 同期: `tenant:<slug>:role`

ただし上表のとおり、resource 単位の共有・継承・share link は IdP role だけでは表現しにくい。Zitadel project role だけで Drive 共有を表現しようとすると、resource ごとの relation と継承を IdP 側に押し込む必要があり、HaoHao の Drive / Dataset モデルと合わない。

#### OpenFGA なしで DB + AuthzService だけでは

理論上は可能だが、HaoHao はすでに OpenFGA 前提で Drive / Dataset 認可が実装されている。

- `DriveAuthorizationService`
- `DatasetAuthorizationService`
- `openfga/drive.fga` の relation model
- resource 作成・共有・移動・share link 時の tuple 書き込み / 削除

OpenFGA を外すなら、同等の ReBAC を自前実装する大規模 refactor になる。現状の設計意図からは **OpenFGA は必要** である。逆に OpenFGA だけでは OIDC login、JWT 発行、SCIM provisioning は担えない。

### Request 評価順

surface によって入口は異なるが、業務 operation 実行前の典型順序は次のとおり。

```text
1. 認証
   Browser: SESSION_ID Cookie (+ CSRF)
   External/M2M/SCIM: Zitadel JWT Bearer token
2. principal 解決
   AuthzService / MachineClientService
3. surface 固有 guard
   External: provider role, route-level scope
   M2M: human claim 排除, allowed_scopes
   Browser: tenant role（API ごと）
4. tenant access guard
   active tenant, tenant mismatch
5. resource existence / state guard
   deleted, locked, retention
6. entitlement / feature gate
   tenant 単位機能 ON/OFF
7. OpenFGA check
   domain が要求する relation
8. business operation
9. audit
```

#### Browser で Drive file を download する例

```text
1. SESSION_ID Cookie で session 検証（Redis）
2. BuildBrowserContext で active tenant 解決（AuthzService）
3. requireDriveTenant（active tenant のみ要求）
4. DB で file tenant / deleted state を確認
5. OpenFGA で can_download を評価
6. file stream または signed URL を返す
```

#### External API で Drive file metadata を取得する例

```text
1. Zitadel JWT を BearerVerifier で検証
2. AuthContextFromBearerWithTenant で user / tenant 解決
3. EXTERNAL_REQUIRED_ROLE（provider role）を確認
4. route-level scope drive:read を確認
5. OpenFGA で can_view を評価
6. metadata を返す
```

OpenFGA 以前の guard を通過しても、OpenFGA が deny または fail-closed なら operation は実行されない。逆に OpenFGA が allow でも、session 無効・tenant role 不足・External scope 不足ならその前段で拒否される。

### 開発環境と本番環境の違い

| 設定 | 開発でよくある値 | 本番で固定したい値 | 影響 |
| --- | --- | --- | --- |
| `AUTH_MODE` | `local` | `zitadel` | local では Zitadel OIDC login を使わない |
| `ENABLE_LOCAL_PASSWORD_LOGIN` | `true` | `false` | local password login の可否 |
| `ZITADEL_ISSUER` | 空 or 設定 | 必須 | 空なら Bearer verifier 未構成 |
| `OPENFGA_ENABLED` | `false` | `true` | Drive / Dataset 細粒度認可の有無 |
| `OPENFGA_FAIL_CLOSED` | `true` | `true` | OpenFGA 障害時に拒否するか |

local dev では Zitadel なし、OpenFGA なしでも UI 開発は可能だが、Drive 共有・細粒度 permission・External/M2M 認証の挙動は本番と異なる。

### レイヤー全体像

```text
┌─────────────────────────────────────────────────┐
│  Zitadel                                         │
│  「誰か」を確定する（AuthN + 粗い IdP role）      │
└──────────────────────┬──────────────────────────┘
                       ▼
┌─────────────────────────────────────────────────┐
│  AuthzService + PostgreSQL                       │
│  local user / tenant / tenant role / session     │
└──────────────────────┬──────────────────────────┘
                       ▼
┌─────────────────────────────────────────────────┐
│  OpenFGA                                         │
│  file / folder / dataset ごとの細かい permission │
└─────────────────────────────────────────────────┘
```

- **2 つとも必要か**: 本番構成としては **はい**。機能カテゴリとしては **IdP + ReBAC エンジン** の両方が必要。
- **製品は置き換え可能か**: 可能だが、現行コードは Zitadel + OpenFGA に最適化されている。

### 関連するが別レイヤーのもの

次は Zitadel / OpenFGA とは独立した guard として存在する。

- **Entitlement**: tenant 単位の機能 ON/OFF。role や OpenFGA permission とは別軸。`EntitlementService.IsEnabled`。
- **Support access**: support agent が impersonated user として操作する短命 session。actor / subject user を分けて audit する。
- **Platform admin bypass**: global `tenant_admin` は Drive OpenFGA check を bypass する箇所がある。運用上は付与を強く制限する。

将来の IAM 風 policy レイヤー（`docs/IAM_LIKE_AUTHORIZATION_PLAN.md`）は、OpenFGA より前段で横断 action / resource / condition を評価する **追加レイヤー** として計画されている。Zitadel でも OpenFGA でも置き換えない。

## Browser 認証

Browser API は BFF 方式で、ブラウザに JWT を持たせない。ログイン後は Redis に保存された session record を `SESSION_ID` Cookie で参照する。

主要ファイル:

- `backend/internal/api/session.go`
- `backend/internal/service/session_service.go`
- `backend/internal/auth/session_store.go`
- `backend/internal/auth/cookies.go`

### ローカルパスワードログイン

`POST /api/v1/login` は `SessionService.Login` に委譲する。

`SessionService.Login` は次の条件では拒否する。

- `ENABLE_LOCAL_PASSWORD_LOGIN=false`
- `AUTH_MODE=zitadel`

つまり local password login は開発・検証用の逃げ道であり、Zitadel mode では `ENABLE_LOCAL_PASSWORD_LOGIN=true` でも無効になる。

ログイン成功時は次を発行する。

- `SESSION_ID`: session ID。`HttpOnly`
- `XSRF-TOKEN`: CSRF token。JavaScript から読むため `HttpOnly=false`

どちらも `Path=/`, `SameSite=Lax`, `MaxAge=SESSION_TTL` で発行される。`Secure` 属性は `COOKIE_SECURE` で制御される。

### Session store

Session record は Redis に JSON として保存される。

保存内容:

- `userId`
- `csrfToken`
- `providerIdTokenHint`
- `activeTenantId`
- `supportAccessId`

Redis key は `session:<sessionID>`。ユーザー単位で `session-user:<userID>` の index も持ち、ユーザー無効化や SCIM deactivation 時に全 session を削除できる。

### CSRF

state-changing request は `X-CSRF-Token` を必須にする route が多い。検証は `CurrentSessionWithCSRF` で行われ、Redis の session record に保存された `csrfToken` と request header を constant-time compare する。

CSRF token は次のタイミングで発行・更新される。

- ログイン
- `/api/v1/csrf`
- `/api/v1/session/refresh`

`GET` 系 route は session のみで通す実装が多く、CSRF は要求しない。

### Session refresh / logout

`POST /api/v1/session/refresh` は session ID と CSRF token をローテーションする。旧 session は削除される。

`POST /api/v1/logout` は CSRF 検証後に session を削除し、Cookie を expire する。Zitadel mode では可能なら post logout URL も返す。

## Account settings

一般ユーザー向けのアカウント設定は Browser API の `/api/v1/account*` に集約されている。画面は `/account`、ログイン前のパスワード再発行要求画面は `/forgot-password`、reset token を受け取る画面は `/reset-password`。

主要ファイル:

- `backend/internal/api/account.go`
- `backend/internal/service/account_service.go`
- `backend/internal/service/zitadel_user_provisioning_service.go`
- `frontend/src/views/AccountView.vue`
- `frontend/src/views/ForgotPasswordView.vue`
- `frontend/src/views/ResetPasswordView.vue`
- `frontend/src/api/account.ts`

### ログイン前: password reset request

`POST /api/v1/account/password-reset/request` はログイン不要の公開 endpoint である。email を受け取り、`AUTH_MODE=zitadel` で Zitadel identity があれば HaoHao local reset token を作成し、email outbox に `/reset-password?token=...` を積む。reset 完了時には Zitadel password と local password hash の両方を同じ値へ更新する。`AUTH_MODE=local` では local password hash があるユーザー向けに同じく HaoHao local reset token を作成する。

アカウント存在有無を漏らさないため、UI は存在する email / 存在しない email のどちらでも同じ成功メッセージを表示する。local reset token は `password_reset_tokens` に hash として保存され、`PASSWORD_RESET_TTL` の既定は `24h`。

`POST /api/v1/account/password-reset/complete` はログイン不要で、valid な未使用 local reset token の場合だけ password を更新し、token を使用済みにする。`AUTH_MODE=zitadel` で Zitadel identity がある場合は、Zitadel password reset code を backend が取得し、Zitadel password も更新する。

Zitadel password 更新時に provider が policy violation などで拒否した場合、backend は provider response body から `message` / `detail` / `title` / `reason` / `error` / `description` を抽出し、4xx provider error は Browser API の `400 Bad Request` detail として返す。frontend はその detail を画面に表示する。provider 由来の password policy error を `internal server error` として隠さない。

### ログイン後: profile / email / password

`GET /api/v1/account` は現在の account 状態を返す。state-changing な account API は `SESSION_ID` と `X-CSRF-Token` を要求する。

| API | 用途 | Zitadel mode の挙動 | local mode の挙動 |
| --- | --- | --- | --- |
| `PATCH /api/v1/account/profile` | display name 更新 | Zitadel Human profile と local `users.display_name` を更新 | local `users.display_name` を更新 |
| `POST /api/v1/account/email/change` | email 変更開始 | Zitadel email change code を送信 | 未対応 |
| `POST /api/v1/account/email/verify` | email 変更検証 | Zitadel verify 後、local `users.email` / `user_identities` を更新 | 未対応 |
| `POST /api/v1/account/password/change` | password 更新 | Zitadel password API に委譲 | current password を `crypt()` で検証して DB hash 更新 |
| `POST /api/v1/account/password-reset/complete` | reset token で password 更新 | local reset token が有効なら Zitadel password と local DB hash を更新 | local reset token が有効なら local DB hash 更新 |

SCIM 管理 identity はアカウント設定画面から変更しない。SCIM が source of truth の場合は、IdP / SCIM 側で profile、email、password policy を管理する。

### Audit

account settings は次の audit action を記録する。

- `account.password_reset.request`
- `account.password_reset.complete`
- `account.profile.update`
- `account.password.change`
- `account.email.change.request`
- `account.email.change.verify`

詳細な運用手順と 2026-05-21 の browser smoke 結果は `docs/RUNBOOK_ACCOUNT_SETTINGS.md` を参照する。

## Zitadel / OIDC ログイン

Zitadel mode では、`/api/v1/auth/login` から OIDC login を開始し、`/api/v1/auth/callback` で code exchange を完了する。

主要ファイル:

- `backend/internal/api/oidc.go`
- `backend/internal/auth/oidc_client.go`
- `backend/internal/auth/login_state_store.go`
- `backend/internal/service/oidc_login_service.go`
- `backend/internal/service/identity_service.go`

### Flow

1. `StartLogin` が Redis に login state を作る。
2. state record には nonce、PKCE code verifier、returnTo が入る。
3. Zitadel authorize URL へ redirect する。
4. callback で state を consume し、authorization code を token に交換する。
5. ID token の nonce を検証する。
6. `IdentityService.ResolveOrCreateUser` でローカル `users` / identity を解決または作成する。
7. ローカル `SESSION_ID` と `XSRF-TOKEN` を発行する。

OIDC callback が失敗した場合は、詳細を返さず frontend の `/login?error=oidc_callback_failed` へ redirect する。

Tenant invitation の新規登録では、`POST /api/v1/invitations/register` が invitation token と password を受け取り、Zitadel Human User と local `users` / `user_identities` を作成または復旧してから HaoHao session を発行する。通常ログインの OIDC flow は引き続き上記の `/api/v1/auth/login` / callback を使う。

### Auth mode

`AUTH_MODE=zitadel` の場合、起動時に次が必須になる。

- `ZITADEL_ISSUER`
- `ZITADEL_CLIENT_ID`
- `ZITADEL_CLIENT_SECRET`

ただし Bearer token verifier は `AUTH_MODE` ではなく `ZITADEL_ISSUER` が空でない場合に作られる。したがって local mode でも `ZITADEL_ISSUER` が設定されていれば External / M2M / SCIM の JWT 検証は構成可能。

## External API 認証

External API は `/api/external/` prefix に対して `ExternalAuth` middleware が適用される。

主要ファイル:

- `backend/internal/middleware/external_auth.go`
- `backend/internal/auth/bearer_verifier.go`
- `backend/internal/service/authz_service.go`
- `backend/internal/api/external_me.go`
- `backend/internal/api/external_drive.go`

### Bearer token 検証

`Authorization: Bearer <token>` を必須にし、`BearerVerifier.Verify` で次を検証する。

- JWKS による署名検証
- issuer
- expiry / not before などの JWT 標準 claim
- `EXTERNAL_EXPECTED_AUDIENCE`
- `EXTERNAL_REQUIRED_SCOPE_PREFIX` が設定されている場合、scope prefix
- subject が空でないこと

`BearerVerifier` は Zitadel の role claim も抽出する。`scope` は role ではなく、middleware や route-level の scope 検証に使われる。

主な入力 claim:

- `groups`
- `scope`
- `urn:zitadel:iam:org:project:roles`
- `urn:zitadel:iam:org:project:*:roles`

このうち role 抽出対象は Zitadel の URN role claim であり、`scope` から role は作らない。

### AuthContext

External bearer の検証後、`AuthzService.AuthContextFromBearerWithTenant` が `AuthContext` を作る。

`AuthContext` には次が入る。

- 認証方式: `bearer`
- provider
- subject
- authorized party
- scopes
- groups / roles
- ローカル user
- tenants
- default tenant
- active tenant

provider + subject がローカル identity と一致すれば user を解決する。user が deactivated の場合は拒否する。

groups / role claims がある場合は、グローバル role と tenant membership を DB へ同期する。

tenant 指定は `X-Tenant-ID` header の tenant slug で行う。指定 tenant にアクセスできなければ `403 tenant access denied` になる。

### Provider role

External API 全体の入口では `EXTERNAL_REQUIRED_ROLE` が要求される。既定値は `external_api_user`。

ここで使う判定は `AuthContext.HasProviderRole` で、`AuthContext.Groups` のみを見る。Bearer 認証時の `AuthContext.Groups` は token 由来の `groups` claim と Zitadel role claim を merge した値で、DB に同期済みの local `AuthContext.Roles` は見ない。入口では token claim 上の provider role を要求する設計になっている。

### Route-level scope

External Drive API は middleware の検証に加え、route 側でも scope を要求する。

例:

- file metadata / folder children: `drive:read`
- file delete / folder create: `drive:write`
- file share create: `drive:share`

さらに DriveService 内で通常の Drive OpenFGA 認可が走る。

## M2M 認証

M2M API は `/api/m2m/` prefix に対して `M2MAuth` middleware が適用される。

主要ファイル:

- `backend/internal/middleware/external_auth.go`
- `backend/internal/auth/m2m_verifier.go`
- `backend/internal/service/machine_client_service.go`
- `backend/internal/api/m2m.go`
- `backend/internal/api/machine_clients.go`

### JWT 検証

M2M も Zitadel 発行 JWT を使う。`M2MVerifier` は内部で `BearerVerifier` を使い、次を検証する。

- issuer
- `M2M_EXPECTED_AUDIENCE`
- `M2M_REQUIRED_SCOPE_PREFIX`
- subject

その後、human user token が M2M に使われないように human claim を拒否する。

human claim とみなす条件:

- email がある
- preferred_username がある
- groups がある
- roles がある

client ID は `client_id` を優先し、空なら `azp` を使う。

### Machine client DB 認可

JWT 検証後、`MachineClientService.AuthenticateM2M` が DB 上の machine client 登録を確認する。

確認内容:

- provider + provider client ID が登録済み
- active
- JWT の M2M scope が 1 つ以上ある
- JWT の M2M scope が machine client の `allowed_scopes` にすべて含まれる

成功すると `MachineClientContext` が request context に保存される。

Machine client の CRUD は Browser API 側の運用 API として実装され、`machine_client_admin` role が必要になる。

## SCIM 認証

SCIM API は `SCIM_BASE_PATH` 配下に `SCIMAuth` middleware が適用される。既定 path は `/api/scim/v2`。

主要ファイル:

- `backend/internal/middleware/external_auth.go`
- `backend/internal/api/scim.go`
- `backend/internal/service/provisioning_service.go`

SCIM token では次を検証する。

- Bearer token 形式
- issuer
- `SCIM_BEARER_AUDIENCE`
- `SCIM_REQUIRED_SCOPE`

SCIM の user upsert は `ProvisioningService.UpsertUser` に入り、ローカル user / identity を作成または更新する。SCIM groups が渡された場合は、`AuthzService.SyncTenantMemberships` で tenant membership を同期する。

user が inactive になった場合は、session 削除などの side effect が走る。

## Docs 認可

`DOCS_AUTH_REQUIRED=true` の場合、`/docs` と `/docs/*` は `DocsAuth` middleware で保護される。

必要条件:

- valid `SESSION_ID`
- `AuthzService.BuildBrowserContext` に成功
- `docs_reader` role

開発時の既定は `DOCS_AUTH_REQUIRED=false`。

## Tenant role 認可

Browser API の多くは、まず session を検証し、その後 `AuthzService.BuildBrowserContext` で tenant access を解決する。

主要ファイル:

- `backend/internal/api/common_services.go`
- `backend/internal/api/integrations.go`
- `backend/internal/service/authz_service.go`
- `backend/internal/api/todos.go`

### AuthContext

`AuthContext` は認証済み principal の権限情報をまとめる構造体。

主なフィールド:

- `AuthenticatedBy`
- `Provider`
- `Subject`
- `AuthorizedParty`
- `Scopes`
- `Groups`
- `Roles`
- `User`
- `DefaultTenant`
- `ActiveTenant`
- `Tenants`

Browser session では `BuildBrowserContext` が local DB の role と tenant access を使って組み立てる。

External bearer では `AuthContextFromBearerWithTenant` が token claim と local DB の両方を使って組み立てる。

### Global roles

グローバル role は `user_roles` に保存される。provider claim から同期される role は allowlist で制限される。

現状の supported global roles:

- `customer_signal_user`
- `data_pipeline_user`
- `clean_room_admin`
- `docs_reader`
- `drive_content_admin`
- `drive_ai_admin`
- `drive_gateway_admin`
- `drive_hsm_admin`
- `drive_legal_discovery_admin`
- `drive_marketplace_admin`
- `drive_office_admin`
- `drive_security_admin`
- `drive_sync_admin`
- `external_api_user`
- `legal_admin`
- `legal_exporter`
- `legal_reviewer`
- `machine_client_admin`
- `support_agent`
- `tenant_admin`
- `todo_user`

### Tenant roles

tenant role は `tenant_memberships` と `tenant_role_overrides` から構成される。

現状の supported tenant roles:

- `customer_signal_user`
- `data_pipeline_user`
- `docs_reader`
- `tenant_admin`
- `todo_user`

provider / SCIM group から tenant membership を同期する場合、claim は次の形式を期待する。

```text
tenant:<tenant_slug>:<role_code>
```

`tenant_admin` global role を持つユーザーは platform admin として扱われ、active な全 tenant に対して supported tenant roles を持つ扱いになる。

### Common guard

`requireActiveTenantAnyRole` は Browser API の共通 guard。

処理順:

1. session を取得する。
2. CSRF token が渡されていれば検証する。
3. `AuthzService.BuildBrowserContext` で role / tenant access を組み立てる。
4. active tenant がなければ `409 active tenant is required`。
5. active tenant に必要 role がなければ `403`。

tenant admin API では、global `tenant_admin` または対象 tenant の `tenant_admin` が必要。`POST /api/v1/admin/tenants/{tenantSlug}/memberships/{userPublicId}/password-reset` は、同じ tenant の active member に対して password reset を要求する。`AUTH_MODE=zitadel` では HaoHao reset URL を発行し、完了時に Zitadel password と local DB hash の両方を更新する。`AUTH_MODE=local` では local password hash に対する HaoHao local reset token を発行する。返却 `channels` は更新対象の `zitadel` / `local` を示す。対象が SCIM managed identity、deactivated user、同一 tenant 外の user、reset channel なしの場合は拒否する。

この endpoint 自体は password を受け取らない。password policy error は reset URL の完了 API (`/api/v1/account/password-reset/complete`) で発生し、provider detail として画面へ返される。

Drive Browser API は `requireDriveTenant` 経由でこの guard を使うが、要求 role には空文字を渡す。そのため Drive の通常 Browser API は特定 tenant role を要求せず、active tenant があることと Drive/OpenFGA 側の resource permission を主な認可条件にする。Todo や Data Pipeline などは、それぞれ `todo_user` / `data_pipeline_user` などの tenant role を要求する。

## OpenFGA 共通

OpenFGA は `service.OpenFGAClient` interface で抽象化され、SDK adapter は `backend/internal/service/openfga_client.go` にある。

操作:

- `Check`
- `BatchCheck`
- `ListObjects`
- `WriteTuples`
- `DeleteTuples`

各 call には `OPENFGA_TIMEOUT` が適用される。`OPENFGA_API_TOKEN` が設定されている場合は API token credential を使う。

設定:

- `OPENFGA_ENABLED`
- `OPENFGA_API_URL`
- `OPENFGA_STORE_ID`
- `OPENFGA_AUTHORIZATION_MODEL_ID`
- `OPENFGA_API_TOKEN`
- `OPENFGA_TIMEOUT`
- `OPENFGA_FAIL_CLOSED`

`OPENFGA_ENABLED=true` の場合、API URL / store ID / authorization model ID / positive timeout が必須。

### Fail-open / fail-closed

Drive と Dataset の認可 service は、どちらも `OPENFGA_FAIL_CLOSED` に従う。

`OPENFGA_FAIL_CLOSED=true`:

- OpenFGA 未設定、無効、通信エラー、check エラーは拒否として扱う。
- service 層では Drive は `ErrDriveAuthzUnavailable`、Dataset/Data Pipeline は `ErrDataAuthzUnavailable` を返す。API 層ではどちらも主に `503 Service Unavailable` に変換される。

`OPENFGA_FAIL_CLOSED=false`:

- check エラーや未設定を許可寄りに扱う箇所がある。
- filter / batch check では空結果や false 配列になる箇所もあるため、操作種別によって見え方が異なる。

本番では `OPENFGA_ENABLED=true` と `OPENFGA_FAIL_CLOSED=true` をセットで固定するのが自然。

## Drive 認可

Drive の細粒度認可は `DriveAuthorizationService` が担当する。

主要ファイル:

- `backend/internal/service/drive_authorization_service.go`
- `backend/internal/service/drive_authz_ids.go`
- `backend/internal/service/drive_service.go`
- `backend/internal/service/drive_service_api.go`
- `backend/internal/api/drive_*.go`
- `openfga/drive.fga`

### Actor / resource validation

OpenFGA check の前に、service 側で最低限の検証を行う。

主な条件:

- actor user ID が正
- actor tenant ID が正
- actor public ID が空でない
- resource tenant ID が actor tenant ID と一致する
- resource public ID が空でない
- 通常操作では deleted resource でない

tenant mismatch は `ErrDriveNotFound` 寄りに扱われる。存在しても別 tenant の resource は見えない。

### Platform admin bypass

Drive actor が `PlatformAdmin` の場合、resource validation を通過した後の OpenFGA check を bypass する処理がある。

### 主な relation / permission

file:

- `can_view`
- `can_download`
- `can_edit`
- `can_delete`
- `can_share`

folder:

- `can_view`
- `can_edit`
- `can_delete`
- `can_share`

share link:

- active かつ expires_at が未来
- editor link の場合は `Role=editor`
- OpenFGA condition `not_expired` に `expires_at` を渡す

clean room:

- `can_view`
- `can_submit_dataset`
- `can_approve_export`

### Tuple 書き込み

Drive resource 作成時や共有時に OpenFGA tuple を書く。

代表例:

- owner tuple: subject `user:<userPublicID>` に relation `owner` を resource object (`file:<filePublicID>` / `folder:<folderPublicID>` など) 上で付与
- parent tuple: child resource に parent resource を付与
- workspace tuple: resource に workspace を付与
- share tuple: user または group member に viewer/editor/owner などを付与
- share link tuple: share link principal に viewer/editor を付与し、expiration condition を付ける

Object ID の形式は `drive_authz_ids.go` にまとまっている。

例:

- `user:<publicID>`
- `group:<publicID>`
- `workspace:<publicID>`
- `folder:<publicID>`
- `file:<publicID>`
- `share_link:<publicID>`
- `clean_room:<publicID>`

## Dataset / Data Pipeline 認可

Dataset / Work Table / Data Pipeline の細粒度認可は `DatasetAuthorizationService` が担当する。

主要ファイル:

- `backend/internal/service/dataset_authorization_service.go`
- `backend/internal/api/datasets.go`
- `backend/internal/api/data_pipelines.go`
- `db/migrations/0042_dataset_resource_permissions.up.sql`
- `db/queries/dataset_permissions.sql`
- `openfga/drive.fga`

### Resource types

- `dataset`
- `work_table`
- `data_pipeline`
- `data_scope`

### Actions

- `can_view`
- `can_update`
- `can_delete`
- `can_manage_permissions`
- `can_preview`
- `can_query`
- `can_export`
- `can_create_dataset`
- `can_create_work_table`
- `can_create_pipeline`
- `can_save_version`
- `can_publish_version`
- `can_run`
- `can_manage_schedule`

### Action to relation mapping

`relationsForDataAction` が API action を OpenFGA relation に変換する。

代表例:

- `can_view` -> `viewer`
- `can_update` -> `updater`
- `can_save_version` -> `updater`
- `can_delete` -> `deleter`
- `can_manage_permissions` -> `permission_manager`
- `can_preview` -> `viewer`
- `can_query` -> `query_runner`
- `can_export` -> `exporter`
- `can_create_dataset` -> `dataset_creator`
- `can_create_work_table` -> `work_table_creator`
- `can_create_pipeline` -> `pipeline_creator`
- `can_publish_version` -> `publisher`
- `can_run` -> `runner`
- `can_manage_schedule` -> `scheduler`

`data_scope` に対する `can_view` は、dataset / work table / pipeline の viewer relation 複数に展開される。

### Scope / managers group

tenant ごとに `tenant_data_access_scopes` を ensure し、system group `dataset_managers` を ensure する。

tenant admin は `AddTenantAdminsToDatasetManagersGroup` により dataset managers group へ追加される。manager group member には scope owner / creator 系 tuple が付与される。

### Resource owner tuple

Dataset / Work Table / Data Pipeline 作成時は `EnsureResourceOwnerTuples` により次を作る。

- resource が tenant data scope に属する tuple
- dataset managers group member を resource owner にする tuple
- 作成者 user を resource owner にする tuple

Data Pipeline の run などで生成される Work Table についても owner tuple を作る処理がある。

### Permission grants

permission grant は DB と OpenFGA の両方に保存される。

DB 側:

- `dataset_permission_groups`
- `dataset_permission_group_members`
- `dataset_permission_grants`
- `tenant_data_access_scopes`

OpenFGA 側:

- user または dataset group member を subject にして relation tuple を書く。

`PutPermissionGrants` は対象 subject の既存 grant を削除し、DB grant と OpenFGA tuple を再作成する。

## DB モデル

認証・認可に関係する主な DB テーブル。

### Users / identities

- `users`
- `user_identities`

`users` は local user の本体。OIDC / SCIM などの外部 identity は `user_identities` 側に保存される。

`users.deactivated_at` が有効な場合、認証・認可上は無効ユーザーとして扱われる。

### Roles

- `roles`
- `user_roles`

`roles.code` はグローバル role や tenant role の code として使われる。`user_roles` は global role の割り当て。

### Tenants

- `tenants`
- `tenant_memberships`
- `tenant_role_overrides`

`tenant_memberships.source` は次を許可する。

- `provider_claim`
- `scim`
- `local_override`

`tenant_role_overrides.effect` は `allow` / `deny`。membership 由来の role に対する上書きとして使われる。

### Sessions

DB ではなく Redis。

関連 key:

- `session:<sessionID>`
- `session-user:<userID>`

### Machine clients

- `machine_clients`

M2M client の provider client ID、表示名、default tenant、allowed scopes、active 状態を持つ。

### Dataset permissions

- `tenant_data_access_scopes`
- `dataset_permission_groups`
- `dataset_permission_group_members`
- `dataset_permission_grants`

OpenFGA tuple の管理 UI / API 表示用の正規 DB 状態として使われる。

### Drive permissions

Drive では resource / share / share link / group / workspace などの DB 状態と OpenFGA tuple が連動する。共有の永続状態は DB、実際の細粒度 check は OpenFGA が担当する。

## 設定値

主要な認証・認可関連 env。

| Env | 既定値 | 用途 |
| --- | --- | --- |
| `AUTH_MODE` | `local` | local password / Zitadel mode 切り替え |
| `ENABLE_LOCAL_PASSWORD_LOGIN` | `true` | local password login 許可。ただし `AUTH_MODE=zitadel` では無効 |
| `SESSION_TTL` | `24h` | Redis session と Cookie TTL |
| `PASSWORD_RESET_TTL` | `24h` | HaoHao local password reset token TTL |
| `COOKIE_SECURE` | `false` | session / CSRF Cookie の Secure 属性 |
| `DOCS_AUTH_REQUIRED` | `false` | `/docs` 認証必須化 |
| `ZITADEL_ISSUER` | 空 | OIDC / Bearer verifier の issuer |
| `ZITADEL_CLIENT_ID` | 空 | Browser OIDC client |
| `ZITADEL_CLIENT_SECRET` | 空 | Browser OIDC client secret |
| `ZITADEL_REDIRECT_URI` | `http://127.0.0.1:8080/api/v1/auth/callback` | OIDC callback |
| `ZITADEL_SCOPES` | `openid profile email` | Browser OIDC scopes |
| `EXTERNAL_EXPECTED_AUDIENCE` | `haohao-external` | External JWT audience |
| `EXTERNAL_REQUIRED_SCOPE_PREFIX` | 空 | External JWT scope prefix |
| `EXTERNAL_REQUIRED_ROLE` | `external_api_user` | External provider role |
| `EXTERNAL_ALLOWED_ORIGINS` | 空 | External CORS allowlist |
| `M2M_EXPECTED_AUDIENCE` | `haohao-m2m` | M2M JWT audience |
| `M2M_REQUIRED_SCOPE_PREFIX` | `m2m:` | M2M scope prefix |
| `SCIM_BASE_PATH` | `/api/scim/v2` | SCIM API prefix |
| `SCIM_BEARER_AUDIENCE` | `scim-provisioning` | SCIM JWT audience |
| `SCIM_REQUIRED_SCOPE` | `scim:provision` | SCIM required scope |
| `OPENFGA_ENABLED` | `false` | OpenFGA 有効化 |
| `OPENFGA_API_URL` | `http://127.0.0.1:8088` | OpenFGA API |
| `OPENFGA_STORE_ID` | 空 | OpenFGA store |
| `OPENFGA_AUTHORIZATION_MODEL_ID` | 空 | OpenFGA model |
| `OPENFGA_API_TOKEN` | 空 | OpenFGA API token |
| `OPENFGA_TIMEOUT` | `2s` | OpenFGA call timeout |
| `OPENFGA_FAIL_CLOSED` | `true` | OpenFGA failure 時に拒否するか |

## HTTP ステータスの傾向

| 状況 | 主な status |
| --- | --- |
| session missing / expired | `401` |
| invalid CSRF | `403` 相当の業務エラー変換 |
| active tenant missing | `409` |
| tenant role 不足 | `403` |
| external bearer missing / invalid issuer / invalid audience | `401` |
| external bearer scope / role 不足 | `403` |
| external tenant access denied | `403` |
| M2M client 未登録 / inactive / scope denied | `403` |
| OpenFGA unavailable with fail-closed | `503` |
| resource tenant mismatch | 多くは `404` 寄り |

## 運用上の注意点

### 本番 profile

本番では少なくとも次を固定するべき。

```env
AUTH_MODE=zitadel
ENABLE_LOCAL_PASSWORD_LOGIN=false
COOKIE_SECURE=true
DOCS_AUTH_REQUIRED=true
OPENFGA_ENABLED=true
OPENFGA_FAIL_CLOSED=true
```

HTTPS 終端や reverse proxy 構成によっては、`TrustedProxyCIDRs` / forwarded header の扱いも合わせて確認する。

### External API の scope prefix

`EXTERNAL_REQUIRED_SCOPE_PREFIX` の既定は空。入口では audience と provider role が主な制約になる。

External Drive route は route-level で `drive:read` / `drive:write` / `drive:share` を要求するが、External API 全体で scope 命名を強制したい場合は `EXTERNAL_REQUIRED_SCOPE_PREFIX` を設定する。

### Provider role と local role

External API の `EXTERNAL_REQUIRED_ROLE` は provider claim の group/role を見る。local DB に `external_api_user` があるだけでは入口を通らない。

これは token 発行側の権限を信頼する設計としては妥当だが、運用時は Zitadel action / project role claim の設定漏れに注意が必要。

### Tenant role sync

provider / SCIM group から tenant membership を同期する場合、claim 形式は `tenant:<slug>:<role>`。

supported tenant roles にない role は無視される。新しい tenant role を導入するときは、DB migration で role を追加するだけでなく `supportedTenantRoles` の更新も必要。

### OpenFGA tuple と DB 状態の二重管理

Drive / Dataset ともに、DB 状態と OpenFGA tuple がずれると「DB にはあるが見えない」「共有 UI にはあるが check が通らない」状態になり得る。

Dataset 側には repair / ensure 系の処理がある。Drive 側も resource 作成、移動、共有、share link、group membership の tuple 書き込み・削除経路を変更するときは DB と OpenFGA の整合性を必ず確認する。

### Platform admin bypass

`tenant_admin` global role は広い権限を持つ。Drive では `PlatformAdmin` actor が OpenFGA check を bypass する箇所がある。

運用上は `tenant_admin` の付与を強く制限し、監査ログで追跡できるようにする。

### Zitadel と OpenFGA の役割混同

Zitadel project role や tenant role を増やしても、Drive file 単位の共有権限は自動では付与されない。file / folder 権限は OpenFGA tuple と Drive DB 状態の両方を確認する。

逆に OpenFGA で Allow されていても、session 無効、tenant role 不足、External scope 不足、entitlement OFF なら operation は拒否される。permission 不具合調査では、どのレイヤーで拒否されたかを順に切り分ける。

### Support access / delegation

Session record には `supportAccessId` が保存できる。`SessionService.currentSessionFromRecord` は support access session が active で期限内の場合、support user を `ActorUser` に残しつつ、`CurrentSession.User` を impersonated user に差し替える。

この文書では Browser session の基本構造を中心にしているため、support access の承認フロー、監査、権限境界は概要に留めている。詳細を確認する場合は `backend/internal/api/support_access.go` と `backend/internal/service/support_access_service.go` を見る。

Delegated OAuth は downstream resource への OAuth grant 管理であり、HaoHao API 自体の入口認証とは別系統。関連実装は `backend/internal/api/integrations.go`、`backend/internal/service/delegation_service.go`、`backend/internal/auth/delegated_oauth_client.go`。

### Raw Drive routes

Drive file upload / download には、Huma route とは別に Gin raw route がある。代表実装は `RegisterRawDriveRoutes`。

Browser raw Drive route は `rawDriveActiveTenant` から `requireDriveTenant` を通るため、active tenant + CSRF 要否 + Drive/OpenFGA permission の組み合わせで認可される。

同じ `RegisterRawDriveRoutes` には、Browser 以外の raw route も含まれる。

- public share link route は session を使わず、share link token、password verification、link state、Drive/OpenFGA permission で制御する。
- admin content route は `requireAdminTenantID` と DriveService 側の admin content guard を使う。
- External raw Drive route は `rawExternalDriveUser` で bearer `AuthContext` と route-level scope を確認する。

### Feature gates

一部機能は role だけでなく entitlement / tenant settings の feature map でも制御される。Drive policy、Customer Signal、OCR、local search、RAG、M2M Drive API などは `TenantSettingsService` や `EntitlementService` の設定も見る。

この文書の role / OpenFGA 説明は「認証・認可の入口と resource permission」が中心であり、機能別 feature gate は別途確認が必要。

### Rate limiting

Rate limit は Redis ベースの middleware として API 全体にかかる。login、browser API、external API で別の既定値を持ち、tenant settings による runtime policy も考慮される。

認証・認可そのものではないが、surface ごとのアクセス制御の一部として運用時に確認する。

## 主要コード参照

### レイヤー分担

- `docs/OPENFGA_IMPLEMENTATION_PLAN.md`
- `docs/IAM_LIKE_AUTHORIZATION_PLAN.md`
- `backend/cmd/main/main.go`

### App wiring

- `backend/internal/app/app.go`
- `backend/cmd/main/main.go`
- `backend/internal/api/register.go`

### Browser auth

- `backend/internal/api/session.go`
- `backend/internal/api/oidc.go`
- `backend/internal/service/session_service.go`
- `backend/internal/service/oidc_login_service.go`
- `backend/internal/auth/session_store.go`
- `backend/internal/auth/cookies.go`
- `backend/internal/auth/oidc_client.go`
- `backend/internal/auth/login_state_store.go`

### Bearer / external / M2M / SCIM

- `backend/internal/middleware/external_auth.go`
- `backend/internal/auth/bearer_verifier.go`
- `backend/internal/auth/m2m_verifier.go`
- `backend/internal/service/machine_client_service.go`
- `backend/internal/service/provisioning_service.go`
- `backend/internal/api/external_me.go`
- `backend/internal/api/external_drive.go`
- `backend/internal/api/m2m.go`
- `backend/internal/api/machine_clients.go`
- `backend/internal/api/scim.go`
- `backend/internal/api/files.go`

### Tenant authz

- `backend/internal/service/authz_service.go`
- `backend/internal/api/common_services.go`
- `backend/internal/api/todos.go`
- `backend/internal/api/tenant_admin.go`
- `backend/internal/api/support_access.go`
- `backend/internal/service/support_access_service.go`

### OpenFGA

- `backend/internal/service/openfga_client.go`
- `backend/internal/service/drive_authorization_service.go`
- `backend/internal/service/drive_authz_ids.go`
- `backend/internal/service/dataset_authorization_service.go`
- `openfga/drive.fga`

### DB

- `db/migrations/0001_init.up.sql`
- `db/migrations/0003_roles.up.sql`
- `db/migrations/0006_org_tenants.up.sql`
- `db/migrations/0007_machine_clients.up.sql`
- `db/migrations/0042_dataset_resource_permissions.up.sql`
- `db/queries/roles.sql`
- `db/queries/tenants.sql`
- `db/queries/dataset_permissions.sql`

## 追加調査候補

次に深掘りするなら、優先度は次の順。

1. `openfga/drive.fga` の relation graph と実際の service check の対応表を作る。
2. Browser API route ごとに必要 tenant role / OpenFGA action を一覧化する。
3. External API の scope 設計を整理し、`EXTERNAL_REQUIRED_SCOPE_PREFIX` の本番設定方針を決める。
4. OpenFGA tuple repair / backfill の運用手順を Drive と Dataset で分けて runbook 化する。
5. production env profile の security checklist を `RUNBOOK_DEPLOYMENT.md` と接続する。
