# Account / IAM Group Implementation Plan

## 目的

`ACCOUNT_AUTHORIZATION_MODEL_PROPOSAL.md` と `IAM_GROUP_AUTHORIZATION_PROPOSAL.md` を、実装順に落とした計画である。

この計画の対象は、HaoHao の account / role / group / permission 管理を次の形へ段階的に移行することである。

- Platform role と tenant role を分離する。
- `global tenant_admin` を platform admin 扱いする現状を、互換期間を置いて縮小する。
- Platform group / tenant group を共通 registry として追加する。
- Group binding によって tenant role と resource permission を継承できるようにする。
- Resource-level authorization は OpenFGA と既存 domain permission に接続する。
- 最終的に「この user がなぜ許可 / 拒否されたか」を説明できる effective permission を持つ。

この文書は実装計画であり、設計判断の背景は次を参照する。

- `./ACCOUNT_AUTHORIZATION_MODEL_PROPOSAL.md`
- `./IAM_GROUP_AUTHORIZATION_PROPOSAL.md`
- `./AUTH_AUTHZ_CURRENT_STATE.md`

## 結論

フェーズ分けは必要である。

理由:

- Role taxonomy、guard、group registry、OpenFGA sync、SCIM は依存方向が異なる。
- 一度に切り替えると、`tenant_admin` の意味変更で既存 tenant admin UI / API を壊しやすい。
- Group を作れることと、group が runtime authorization に効くことは分けて検証した方がよい。
- OpenFGA は HaoHao DB から派生する authorization index なので、DB 側の source of truth を先に固める必要がある。

最初に手をつけるべきなのは、group CRUD ではなく **role taxonomy と guard 境界の準備** である。

最初の Phase では、既存挙動を壊さずに次を入れる。

```text
platform_system_superadmin
platform_system_admin
platform_user
platform_viewer
platform_contractor

tenant_user
tenant_viewer
tenant_contractor
```

その後、group registry、group binding、OpenFGA sync の順に進める。

## 前提

### 現状ある部品

| 領域 | 現状 |
| --- | --- |
| Global role | `user_roles` と `supportedGlobalRoles` がある |
| Tenant role | `tenant_memberships` / `tenant_role_overrides` と `supportedTenantRoles` がある |
| Platform admin 的な role | global `tenant_admin` が使われている |
| Drive group | `drive_groups` / `drive_group_members` がある |
| Dataset group | `dataset_permission_groups` / `dataset_permission_group_members` がある |
| Resource authz | `openfga/drive.fga` に `group#member` / `dataset_group#member` がある |
| SCIM | `/Users` input の `groups` を tenant membership sync に利用できる |

### 実装上の方針

- `users` は共通 principal として維持する。
- HaoHao user / tenant user / contractor などを別テーブルの別人として分けない。
- Platform admin と data access は分離する。
- Tenant admin と resource read / export は分離する。
- OpenFGA は source of truth ではなく、HaoHao DB から派生する authorization index として扱う。
- Zitadel role / group claim は入力であり、runtime authorization の正本は HaoHao DB / service / OpenFGA に置く。

## 全体フェーズ

```text
Phase 0  現状棚卸しと互換性 contract 固定
Phase 1  Role taxonomy 追加
Phase 2  Guard 境界の分離
Phase 3  IAM group registry
Phase 4  Group binding for tenant role
Phase 5  Resource binding / OpenFGA sync
Phase 6  Effective permission preview
Phase 7  SCIM Groups
Phase 8  Governance / review / expiry
```

Phase 0-2 は、group の前に必要な土台である。

Phase 3-5 が group-based authorization の最小実装である。

Phase 6 以降は運用性と enterprise sync を強くする段階である。

## Phase 0: 現状棚卸しと互換性 contract 固定

### 目的

既存の `tenant_admin` 依存箇所を洗い出し、移行中も壊してはいけない API / UI / smoke を固定する。

### 実装内容

- `global tenant_admin` を platform admin として見ている箇所を一覧化する。
- `tenant tenant_admin` を tenant-local admin として見ている箇所を一覧化する。
- `tenant_admin` が OpenFGA denial を bypass している resource surface を一覧化する。
- 既存 smoke / unit test で、移行期間に守る挙動を明示する。
- `tenant_admin` の新旧意味を migration note に残す。

### 主な確認対象

- `backend/internal/service/authz_service.go`
- `backend/internal/api/tenant_admin.go`
- `backend/internal/api/common_services.go`
- `backend/internal/api/system_jobs.go`
- `backend/internal/api/data_pipelines.go`
- `backend/internal/db/tenant_admin.sql.go`
- `backend/internal/db/dataset_permissions.sql.go`
- `docs/AUTH_AUTHZ_CURRENT_STATE.md`

### 完了条件

- `tenant_admin` の global / tenant scope の使い分けが実装前に文書化されている。
- 互換期間中に守る API 挙動がテストまたは smoke の対象になっている。
- Phase 1 以降で guard を差し替える優先順が決まっている。

### 動作確認

```shell
GOCACHE=/tmp/haohao-go-build go test ./backend/internal/service ./backend/internal/api
make smoke-tenant-admin
```

## Phase 1: Role taxonomy 追加

### 目的

Platform scope と tenant scope の role 名を追加し、既存 role と並行運用できる状態にする。

### 実装内容

- `roles` table seed / migration に platform roles を追加する。
- `roles` table seed / migration に tenant roles を追加する。
- `supportedGlobalRoles` に platform roles を追加する。
- `supportedTenantRoles` に tenant roles を追加する。
- `global tenant_admin` は deprecated 扱いとして残す。
- 新規 UI / API では `global tenant_admin` を新規付与しない方針にする。
- 既存 `global tenant_admin` user には `platform_system_admin` を backfill し、platform 管理権限の移行先を明示する。

追加する global roles:

```text
platform_system_superadmin
platform_system_admin
platform_user
platform_viewer
platform_contractor
```

追加する tenant roles:

```text
tenant_user
tenant_viewer
tenant_contractor
```

既存維持:

```text
tenant_admin
data_pipeline_user
docs_reader
todo_user
customer_signal_user
...
```

### 変更候補

- `db/migrations/*_account_iam_roles.up.sql`
- `db/migrations/*_account_iam_roles.down.sql`
- `backend/internal/service/authz_service.go`
- role seed が別途ある場合は該当 seed

### 完了条件

- DB migration 後に新 role が `roles` に存在する。
- Provider / bearer claim から新 global role を同期できる。
- Provider / SCIM claim から新 tenant role を同期できる。
- 既存 role は削除されていない。
- `global tenant_admin` だけでは platform admin fallback として扱われない。

### 動作確認

```shell
make sql
GOCACHE=/tmp/haohao-go-build go test ./backend/internal/service
GOCACHE=/tmp/haohao-go-build go test ./backend/internal/api
```

手動確認:

```sql
SELECT code
FROM roles
WHERE code IN (
  'platform_system_superadmin',
  'platform_system_admin',
  'platform_user',
  'platform_viewer',
  'platform_contractor',
  'tenant_admin',
  'tenant_user',
  'tenant_viewer',
  'tenant_contractor'
)
ORDER BY code;
```

## Phase 2: Guard 境界の分離

### 目的

Platform-wide operation と tenant-local operation の guard を分ける。

### 実装内容

- Platform guard helper を追加する。
- Tenant guard helper を追加する。
- 既存の `global tenant_admin OR tenant tenant_admin` guard を段階的に置き換える。
- System-wide API は `platform_system_admin` 以上へ寄せる。
- High-risk system API は `platform_system_superadmin` へ寄せる。
- 今回の初期実装では fallback 削除を開始し、tenant lifecycle 操作を `platform_system_admin` 以上に切り替え、Drive / Dataset / Pipeline の data access bypass から `global tenant_admin` を外す。

推奨 helper:

```text
requirePlatformRole(platform_system_admin)
requirePlatformRole(platform_system_superadmin)
requireTenantRole(tenant_admin)
requireTenantRole(tenant_user)
requireResourcePermission(action, resource)
```

### 変更候補

- `backend/internal/service/authz_service.go`
- `backend/internal/api/common_services.go`
- `backend/internal/api/tenant_admin.go`
- `backend/internal/api/system_jobs.go`
- `backend/internal/api/data_pipelines.go`
- tenant admin API / operation API の guard tests

### 完了条件

- Tenant 作成 / tenant admin 招待は `platform_system_admin` 以上で許可される。
- Tenant 内 member 管理は対象 tenant の `tenant_admin` で許可される。
- `platform_system_admin` だけでは tenant private resource の閲覧は許可されない。
- `global tenant_admin` だけでは platform admin fallback として許可されないことがテストで明示されている。

### 動作確認

Unit:

```shell
GOCACHE=/tmp/haohao-go-build go test ./backend/internal/service ./backend/internal/api
```

Smoke:

```shell
make smoke-tenant-admin
make smoke-common-services
```

手動確認:

- `platform_system_admin` user が tenant を作成できる。
- `platform_system_admin` user が明示的な resource permission なしで tenant private dataset を読めない。
- 対象 tenant の `tenant_admin` user が tenant member を追加 / 削除できる。
- 別 tenant の `tenant_admin` user が対象 tenant member を変更できない。

## Phase 3: IAM group registry

### 目的

Drive group / Dataset permission group とは別に、account / IAM 用の共通 group registry を作る。

この Phase では、group は作成・更新・削除・member 管理できるが、runtime authorization にはまだ効かせない。

### 実装内容

DB:

```text
iam_groups
iam_group_members
iam_group_owners
```

`iam_groups` の主な列:

```text
id
public_id
tenant_id nullable
scope_type platform | tenant
group_type org | access | collaboration | enforcement | system
name
display_name
description
source local | scim | provider_claim | system
external_id nullable
status active | archived
created_by_user_id
deleted_at
created_at
updated_at
```

API:

```text
GET    /api/v1/admin/iam/groups
POST   /api/v1/admin/iam/groups
GET    /api/v1/admin/iam/groups/{groupPublicId}
PATCH  /api/v1/admin/iam/groups/{groupPublicId}
DELETE /api/v1/admin/iam/groups/{groupPublicId}

GET    /api/v1/admin/iam/groups/{groupPublicId}/members
POST   /api/v1/admin/iam/groups/{groupPublicId}/members
DELETE /api/v1/admin/iam/groups/{groupPublicId}/members/{userPublicId}

GET    /api/v1/admin/iam/groups/{groupPublicId}/owners
POST   /api/v1/admin/iam/groups/{groupPublicId}/owners
DELETE /api/v1/admin/iam/groups/{groupPublicId}/owners/{userPublicId}

GET    /api/v1/iam/tenants/{tenantSlug}/groups
POST   /api/v1/iam/tenants/{tenantSlug}/groups
GET    /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}
PATCH  /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}
DELETE /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}

GET    /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/members
POST   /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/members
DELETE /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/members/{userPublicId}

GET    /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/owners
POST   /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/owners
DELETE /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/owners/{userPublicId}
```

Guard:

- Platform group は `platform_system_admin` 以上が管理できる。
- Tenant group は対象 tenant の `tenant_admin` が管理できる。
- Group owner は owner 権限の範囲で member 管理できる。
- `system` source / `system` group は通常 UI から削除不可にする。

実装済み:

- `0053_iam_groups` で `iam_groups` / `iam_group_members` / `iam_group_owners` を追加した。
- `scope_type` と `tenant_id` の整合性は DB check constraint で強制する。
- group 作成者は自動的に owner になる。
- platform group は `platform_system_admin` 以上が metadata / owner / archive を管理する。
- tenant group は `platform_system_admin` 以上または対象 tenant の `tenant_admin` が metadata / owner / archive を管理する。
- group owner は member add / remove のみ可能にした。
- tenant group の member / owner は対象 tenant の active member に限定した。
- `source=system` または `group_type=system` の group は通常 API / service から作成・更新・archive できない。
- Phase 3 では group binding、OpenFGA tuple sync、effective permission への反映はまだ行わない。

### 変更候補

- `db/migrations/*_iam_groups.up.sql`
- `db/migrations/*_iam_groups.down.sql`
- `db/queries/iam_groups.sql`
- `backend/internal/service/iam_group_service.go`
- `backend/internal/api/iam_groups.go`
- `backend/internal/api/router` / dependency wiring
- `frontend` admin UI はこの Phase では最小でよい

### 完了条件

- Platform group を作成・更新・archive できる。
- Tenant group を作成・更新・archive できる。
- Member を追加・削除できる。
- Owner を追加・削除できる。
- Group 作成時に owner 不在にならない。
- Tenant admin は自 tenant の group だけを管理できる。
- Group 操作が audit event に残る。

### 動作確認

Generation / unit:

```shell
PATH=/tmp/haohao-tools:$PATH make sqlc
GOCACHE=/tmp/haohao-go-build PATH=/tmp/haohao-tools:$PATH make gen
GOCACHE=/tmp/haohao-go-build go test ./backend/internal/service ./backend/internal/api
```

今回の検証:

```shell
PATH=/tmp/haohao-tools:$PATH make sqlc
GOCACHE=/tmp/haohao-go-build PATH=/tmp/haohao-tools:$PATH make gen
GOCACHE=/tmp/haohao-go-build go test ./backend/internal/service ./backend/internal/api ./backend/internal/app ./backend/cmd/main
```

Smoke:

```shell
make smoke-tenant-admin
```

追加 smoke の候補:

```text
scripts/smoke-iam-groups.sh
```

確認する scenario:

- `platform_system_admin` が platform group を作成できる。
- tenant A の `tenant_admin` が tenant A group を作成できる。
- tenant A の `tenant_admin` が tenant B group を変更できない。
- group owner が member を追加できる。
- member 削除後、group membership list から消える。
- archived group は新規 binding 対象にできない。

## Phase 4: Group binding for tenant role

Status: implemented.

### 目的

Group membership から tenant role を継承できるようにする。

この Phase では resource permission と OpenFGA sync はまだ最小化し、まず tenant role inheritance を確実にする。

実装済みの範囲は tenant role binding に限定している。Drive / Dataset / Pipeline など resource permission binding と OpenFGA tuple sync は Phase 5 に残す。

### 実装内容

DB:

```text
iam_group_bindings
```

主な列:

```text
id
public_id
group_id
scope_type tenant
scope_tenant_id
role_code
status active | revoked
expires_at nullable
created_by_user_id
revoked_by_user_id nullable
revoked_at nullable
created_at
updated_at
```

Service:

- user の active group memberships を解決する。
- active binding を tenant role として合成する。
- direct tenant role と group inherited tenant role を区別して返す。
- expired / revoked / archived group の binding は無効にする。

API:

```text
GET    /api/v1/admin/iam/groups/{groupPublicId}/bindings
PUT    /api/v1/admin/iam/groups/{groupPublicId}/bindings
DELETE /api/v1/admin/iam/groups/{groupPublicId}/bindings/{bindingPublicId}

GET    /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/bindings
PUT    /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/bindings
DELETE /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/bindings/{bindingPublicId}
```

Guard:

- Platform group binding は `platform_system_admin` 以上のみ変更できる。
- Tenant group binding は target tenant の `tenant_admin` または `platform_system_admin` 以上のみ変更できる。
- Group owner は member / owner 管理には使えるが、binding 変更権限にはしない。

### 変更候補

- `db/migrations/*_iam_group_bindings.up.sql`
- `db/queries/iam_group_bindings.sql`
- `backend/internal/service/iam_group_service.go`
- `backend/internal/service/authz_service.go`
- `backend/internal/api/iam_groups.go`
- AuthContext / TenantAccess の role source 表現

### 完了条件

- Group binding で `tenant_admin` / `tenant_user` / `tenant_viewer` / `tenant_contractor` を付与できる。
- Group member user は tenant role を継承できる。
- Group member removal 後、tenant role が消える。
- Direct role と group inherited role が audit / debug output で区別できる。
- 既存 direct tenant role は引き続き動く。
- `/api/v1/tenants` の `roleSources` で direct role と `iam_group` 継承元を確認できる。

### 動作確認

Unit:

```shell
GOCACHE=/tmp/haohao-go-build go test ./backend/internal/service ./backend/internal/api
```

Smoke:

```shell
make smoke-tenant-admin
```

追加 smoke の候補:

```text
scripts/smoke-iam-group-bindings.sh
```

確認する scenario:

- user に直接 `tenant_admin` を付けず、group binding だけで tenant member 管理 API が使える。
- group から user を外すと tenant member 管理 API が 403 になる。
- binding を revoke すると member は残っていても権限が消える。
- expires_at を過ぎた binding は効かない。

## Phase 5: Resource binding / OpenFGA sync

Status: Drive resource binding と Data Access resource binding の最小実装は完了。Drift repair の拡張と Effective permission explanation は後続。

### 目的

Group binding を Drive / Dataset / Data Pipeline など resource-level authorization に接続する。

OpenFGA は DB の正本ではなく、group membership と binding から派生する tuple index として扱う。

### 実装内容

- Resource binding を作成できるようにする。
- Binding から OpenFGA tuple を作成する。
- Member 追加 / 削除時に group member tuple を同期する。
- Binding revoke / expiry / group archive 時に tuple を削除または無効化する。
- OpenFGA write 失敗時は `pending_sync` 相当の状態を持ち、fail-closed にする。
- Drift check / repair を追加する。

対象 resource の初期範囲:

```text
Drive workspace: owner / editor / viewer
Drive folder: owner / editor / viewer
Drive file: owner / editor / viewer
Dataset: can_view / can_query / can_export
Data Pipeline: can_view / can_run / can_manage
```

今回実装済みの範囲:

Phase 5A Drive:

- `iam_group_bindings` に Drive resource binding 用の `scope_resource_id`、`sync_error`、`synced_at` を追加した。
- `scope_type` は `drive_workspace`、`drive_folder`、`drive_file` を受け付ける。
- Drive relation は `owner`、`editor`、`viewer` に限定する。
- Platform admin API と tenant admin API から Drive binding を作成、一覧、revoke できる。
- Binding 作成時に OpenFGA resource tuple を書き込む。
- Member 追加 / 削除時に OpenFGA `group#member` tuple を同期する。
- OpenFGA write に失敗した binding は `pending_sync` と `sync_error` を残し、active allow として扱わない。
- 既存 Drive external access sync の dry-run / repair で IAM group Drive tuple の欠損を検出、修復できる。
- 既存の `drive_groups` / `drive_group_members` と既存 Drive share API は維持する。

Phase 5B Data Access:

- `iam_group_bindings` に `dataset_permission_group_id` を追加し、IAM group ごとの派生 Data Access group を参照できるようにした。
- `scope_type` は `data_scope`、`dataset`、`work_table`、`data_pipeline` を受け付ける。
- Dataset / Work table は `can_view`、`can_query`、`can_export` を受け付ける。
- Data Pipeline は `can_view`、`can_run`、`can_manage` を受け付ける。保存時は既存 action の `can_manage_permissions` に正規化する。
- Data scope は `can_view`、`can_create_dataset`、`can_create_work_table`、`can_create_pipeline` を受け付ける。
- Platform admin API と tenant admin API から Data Access binding を作成、一覧、revoke できる。
- Binding 作成時に `dataset_permission_groups.system_key = iam_group:<group_public_id>` の派生 group を作成または更新する。
- IAM group membership を派生 `dataset_permission_group_members` と OpenFGA `dataset_group#member` tuple に同期する。
- Data Access grant は既存の `dataset_permission_grants` と OpenFGA `dataset_group#member` relation に同期する。
- OpenFGA / Data Access sync に失敗した binding は `pending_sync` と `sync_error` を残し、active allow として扱わない。
- 既存の Data Access group API と `dataset_permission_groups` は維持する。

今回追加済みの範囲:

- IAM group と既存 Drive group / Dataset permission group の統合 migration
  - `drive_groups.iam_group_id`
  - `dataset_permission_groups.iam_group_id`
  - `iam_groups.source = drive_group | dataset_permission_group`
  - 既存 group / member / owner の backfill
  - 新規 Drive group / Dataset permission group 作成、更新、member 追加削除時の IAM group 同期
- Data Access binding / grant / group member / tenant data scope の OpenFGA drift check / repair API
- 既存 Drive group / Dataset permission group 由来の IAM group は source system 側管理にし、通常 IAM group API からの直接変更は禁止する

追加 API:

```text
GET    /api/v1/admin/iam/groups/{groupPublicId}/drive-bindings
POST   /api/v1/admin/iam/groups/{groupPublicId}/drive-bindings
DELETE /api/v1/admin/iam/groups/{groupPublicId}/drive-bindings/{bindingPublicId}

GET    /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/drive-bindings
POST   /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/drive-bindings
DELETE /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/drive-bindings/{bindingPublicId}

GET    /api/v1/admin/iam/groups/{groupPublicId}/data-access-bindings
POST   /api/v1/admin/iam/groups/{groupPublicId}/data-access-bindings
DELETE /api/v1/admin/iam/groups/{groupPublicId}/data-access-bindings/{bindingPublicId}

GET    /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/data-access-bindings
POST   /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/data-access-bindings
DELETE /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/data-access-bindings/{bindingPublicId}

GET    /api/v1/admin/tenants/{tenantSlug}/data-access/openfga-sync/drift
POST   /api/v1/admin/tenants/{tenantSlug}/data-access/openfga-sync/repair
```

OpenFGA tuple:

```text
user:<user_public_id> member group:<iam_group_public_id>
group:<iam_group_public_id>#member viewer drive_file:<file_public_id>
group:<iam_group_public_id>#member editor drive_folder:<folder_public_id>
group:<iam_group_public_id>#member owner drive_workspace:<workspace_public_id>

user:<user_public_id> member dataset_group:<derived_dataset_permission_group_public_id>
dataset_group:<derived_dataset_permission_group_public_id>#member viewer dataset:<dataset_public_id>
dataset_group:<derived_dataset_permission_group_public_id>#member query_runner dataset:<dataset_public_id>
dataset_group:<derived_dataset_permission_group_public_id>#member runner data_pipeline:<pipeline_public_id>
```

### 変更候補

- `openfga/drive.fga`
- `openfga/drive.fga.yaml`
- `backend/internal/service/drive_*`
- `backend/internal/service/dataset_*`
- `backend/internal/service/iam_group_service.go`
- `backend/internal/api/tenant_admin_drive.go`
- Drift / repair API

### 完了条件

- Group binding により Drive file / folder の viewer / editor が効く。
- Group binding により Dataset `can_view` / `can_query` が効く。
- Group member removal 後に OpenFGA check が拒否になる。
- OpenFGA tuple write 失敗時に DB は active allow として扱わない。
- Drive の drift check が DB と OpenFGA のずれを検出できる。
- Data Access の drift check / repair が DB と OpenFGA のずれを検出、修復できる。

### 動作確認

OpenFGA model:

```shell
make test-openfga-model
```

Unit:

```shell
GOCACHE=/tmp/haohao-go-build go test ./backend/internal/service ./backend/internal/api
```

Smoke:

```shell
make smoke-openfga
```

追加 smoke の候補:

```text
scripts/smoke-iam-group-drive-bindings.sh
scripts/smoke-iam-group-data-access-bindings.sh
```

確認する scenario:

- user に直接 Drive share せず、group binding だけで file を閲覧できる。
- group から user を外すと file 閲覧が拒否される。
- folder editor を group に付けると child file editor が継承される。
- user に直接 Dataset permission を付けず、group binding だけで Dataset を閲覧できる。
- group から user を外すと Dataset 閲覧が拒否される。
- binding を revoke すると Dataset 閲覧が拒否される。
- Drift repair 後、OpenFGA check と DB effective permission が一致する。

## Phase 6: Effective permission preview

Status: API の最小実装は完了。UI と既存 Drive group / Dataset permission group 経由の説明は後続。

### 目的

管理者が「この user はなぜ許可 / 拒否されたか」を説明できるようにする。

### 実装内容

API:

```text
GET /api/v1/admin/users/{userPublicId}/effective-permissions
GET /api/v1/admin/tenants/{tenantSlug}/users/{userPublicId}/effective-permissions
```

任意 check query:

```text
checkTenantSlug
checkResourceType
checkResourcePublicId
checkAction
```

`checkTenantSlug` は platform endpoint で resource check を行う場合に使う。tenant endpoint では path の `tenantSlug` を使う。

返す情報:

- direct global roles
- direct tenant roles
- group inherited tenant roles
- group inherited resource permissions
- OpenFGA check result
- expired / revoked / denied / pending_sync
- permission source
- audit-friendly explanation

実装済みの範囲:

- `EffectivePermissionService` を追加した。
- Platform admin 用 endpoint と tenant admin 用 endpoint を追加した。
- direct platform role、direct tenant role、tenant role override を説明に含める。
- IAM group tenant role binding を説明に含める。
- IAM group Drive / Data Access resource binding を説明に含める。
- direct Drive share と direct Data Access grant を説明に含める。
- OpenFGA check は API 全体を失敗させず、`allowed` / `denied` / `unavailable` として返す。
- `pending_sync`、`revoked`、`expired`、`sync_error`、`member_removed`、`group_inactive` を effective=false の理由として返す。

今回追加済みの範囲:

- 既存 Drive group 経由の share explanation
- 既存 Dataset permission group 経由の grant explanation
- OpenFGA inheritance path の説明
  - Drive file / folder は parent folder / workspace 経由の継承 path を返す
  - Data resource は tenant data scope 経由の path を返す
  - check response は `explanationPaths`、resource source は `inheritancePath` を返す

後続に残す範囲:

- 管理画面 UI

### 完了条件

- Direct grant と group grant が区別できる。
- Role / binding / group / resource の由来が追える。
- 期限切れ、revoke、pending sync が explanation に出る。
- UI または API で tenant admin / platform admin が確認できる。

### 動作確認

```shell
GOCACHE=/tmp/haohao-go-build go test ./backend/internal/service -run 'TestDriveRoleAllowsAction|TestMatchingSourcesIncludesEffectiveExactResource|TestValidDataCheckAction'
GOCACHE=/tmp/haohao-go-build go test ./backend/internal/service ./backend/internal/api
npm --prefix frontend run build
scripts/smoke-effective-permissions.sh
```

手動確認:

- tenant admin API で user の effective permission を確認する。
- group 経由の許可を外すと explanation から消える。
- OpenFGA denial の場合、resource permission 不足として説明される。

## Phase 7: SCIM Groups

Status: Phase 7A の最小 API は実装済み。SCIM `/Groups` と discovery endpoints を追加し、SCIM group を platform IAM group として同期する。SCIM source group は通常 IAM group API からの group metadata / member / owner 変更を禁止し、tenant role / resource binding だけ既存 IAM group binding API で付与できる。SCIM user deactivation 時は active IAM group membership も soft delete する。SCIM group archive 時は active / pending binding を revoke し、Drive / Data Access の runtime tuple も削除する。SCIM group は明示許可された tenant にだけ binding できる。Domain group 統合は後続。

### 目的

外部 IdP の group lifecycle を HaoHao IAM group に同期する。

### 実装内容

- SCIM `/Groups` create / update / delete
- SCIM discovery endpoints
- external group ID mapping
- group membership diff
- user deactivation 時の membership removal
- IdP group rename handling
- SCIM source group の local manual edit 制限

実装済みの範囲:

- `GET /api/scim/v2/ServiceProviderConfig`
- `GET /api/scim/v2/ResourceTypes`
- `GET /api/scim/v2/Schemas`
- `POST /api/scim/v2/Groups`
- `GET /api/scim/v2/Groups`
- `GET /api/scim/v2/Groups/{id}`
- `PUT /api/scim/v2/Groups/{id}`
- `PATCH /api/scim/v2/Groups/{id}`
- `DELETE /api/scim/v2/Groups/{id}`
- SCIM group は `iam_groups.scope_type = platform`、`source = scim`、`group_type = org` として保存する。
- `externalId` は `iam_groups.external_id` に保存し、IdP rename では stable key として維持する。
- `members[].value` は SCIM User の `id`、つまり HaoHao `users.public_id` として扱う。
- PATCH / PUT の `members` は replace semantics とし、差分は `iam_group_members` に反映する。
- SCIM source group は external IdP が source of truth なので、browser/admin IAM group API からの update / archive / member add/remove / owner add/remove は拒否する。
- SCIM source group への tenant role binding / Drive binding / data access binding は許可する。これは IdP group を HaoHao resource permission に割り当てるための運用操作として扱う。
- SCIM User `active=false` または `DELETE /Users/{id}` では、対象 user の active IAM group membership を soft delete する。
- SCIM Group `DELETE /Groups/{id}` では、group archive 前に tenant role binding、Drive binding、Data Access binding を revoke する。active Drive / Data Access binding は OpenFGA / dataset permission の runtime tuple も削除する。
- SCIM Group は HaoHao platform admin が明示許可した tenant にだけ tenant role / Drive / Data Access binding できる。既存 SCIM group binding は migration で allowlist に backfill する。

後続に残す範囲:

- IdP group と tenant role binding の self-service mapping UI

### 完了条件

- SCIM group 作成で `iam_groups.source = scim` の group が作られる。
- SCIM group membership update で member diff が反映される。
- SCIM group delete / deactivate で group が archive され、runtime permission が消える。
- IdP rename で external ID を維持したまま display name が更新される。

### 動作確認

```shell
GOCACHE=/tmp/haohao-go-build go test ./backend/internal/service ./backend/internal/api
GOCACHE=/tmp/haohao-go-build PATH=/tmp/haohao-tools:$PATH make gen
```

追加 smoke の候補:

```text
scripts/smoke-scim-groups.sh
```

確認する scenario:

- SCIM `/Groups` create / patch / delete が成功する。
- SCIM group から user を削除すると group inherited tenant role が消える。
- SCIM group archive 後、OpenFGA tuple が消えるか pending repair 対象になる。

## Phase 8: Governance / review / expiry

Status: Phase 8A の expiry enforcement は実装済み。IAM group membership、tenant role binding、Drive binding、Data Access binding は `expires_at` を持ち、期限切れは runtime authorization と effective permission で無効扱いにする。OpenFGA tuple は `not_expired` condition を使い、Drive / Data Access の resource permission も期限に従う。Phase 8B では Direct grant detection report API を追加し、tenant 内の user 直接付与を tenant admin / platform system admin が棚卸しできるようにした。Phase 8C では Sensitive permission report API を追加し、tenant role / Drive / Data Access の高リスク権限を user / group principal 単位で棚卸しできるようにした。Phase 8D では Unused group detection report API を追加し、tenant IAM group の member / owner / binding / sync error / stale 状態を棚卸しできるようにした。Phase 8E では Access review report API を追加し、Sensitive permission と Unused group findings を tenant admin が定期レビューしやすい queue として横断表示できるようにした。Phase 8F では Tenant IAM group join request / approval workflow API を追加し、tenant member の本人申請、requester cancel、group owner / tenant admin による approve / reject を監査できるようにした。Phase 8G では Access review decision / attestation API を追加し、review item の fingerprint、decision status、attestation summary を永続化できるようにした。Phase 8H では Tenant admin の Access review UI を追加し、tenant admin が review queue の確認、decision 保存、attestation submit、履歴確認をブラウザー上で実行できるようにした。

### 目的

Enterprise 運用に必要な棚卸し、期限、申請、レビューを追加する。

### 実装内容

- Join request
- Approval workflow
- Membership expiry
- Binding expiry
- Periodic access review
- Direct grant detection
- Unused group detection
- Sensitive permission report

実装済みの範囲:

- `iam_group_members.expires_at`
- `dataset_permission_group_members.expires_at`
- member add / member expiry update API
- Drive / Data Access binding create API の `expiresAt`
- tenant role inheritance と effective permission preview の membership expiry 判定
- OpenFGA `group#member` / `dataset_group#member` / group binding tuple の `not_expired` condition
- Dataset authorization check / batch check の `current_time` context
- `GET /api/v1/iam/tenants/{tenantSlug}/governance/direct-grants`
- Direct tenant role、tenant role override、Drive user share、Data Access user grant の検出
- `kind` / `includeInactive` / `limit` による Direct grant report filter
- `GET /api/v1/iam/tenants/{tenantSlug}/governance/sensitive-permissions`
- Sensitive permission preset:
  - tenant role: `tenant_admin`
  - Drive: `owner`, `editor`
  - Data Access: `can_export`, `can_manage_permissions`
  - Data Pipeline: `can_run`, `can_manage_permissions`
- `kind=all|tenant_role|drive_permission|data_access_permission`
- `principalType=all|user|group`
- `includeInactive` / `limit` による Sensitive permission report filter
- Group principal は group-level grant / binding として検出し、member 展開はしない
- `GET /api/v1/iam/tenants/{tenantSlug}/governance/unused-groups`
- Tenant IAM group の unused reason:
  - `no_active_members`
  - `no_owners`
  - `no_bindings`
  - `no_effective_bindings`
  - `sync_error`
  - `stale`
- `reason` / `source` / `includeSystem` / `staleDays` / `limit` による Unused group report filter
- `GET /api/v1/iam/tenants/{tenantSlug}/governance/access-review`
- Sensitive permission と Unused group findings を `reviewKind` / `priority` / `recommendation` 付きの review item に正規化
- `focus=all|sensitive_permissions|unused_groups`
- `includeSystem` / `staleDays` / `limit` による Access review report filter
- `iam_group_join_requests`
- `POST /api/v1/tenants/{tenantSlug}/iam/groups/{groupPublicId}/join-requests`
- `GET /api/v1/tenants/{tenantSlug}/iam/join-requests`
- `POST /api/v1/tenants/{tenantSlug}/iam/groups/{groupPublicId}/join-requests/{requestPublicId}/cancel`
- `GET /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/join-requests`
- `POST /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/join-requests/{requestPublicId}/approve`
- `POST /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/join-requests/{requestPublicId}/reject`
- Join request の `pending|approved|rejected|cancelled` status と audit event
- `iam_access_review_decisions`
- `iam_access_review_attestations`
- Access review item の `fingerprint`
- Access review item の `decisionStatus` / `decisionNote` / `nextReviewAt` / `decidedAt`
- `PUT /api/v1/iam/tenants/{tenantSlug}/governance/access-review/decisions/{fingerprint}`
- `POST /api/v1/iam/tenants/{tenantSlug}/governance/access-review/attestations`
- `GET /api/v1/iam/tenants/{tenantSlug}/governance/access-review/attestations`
- Access review decision / attestation の audit event
- Tenant admin UI `/tenant-admin/{tenantSlug}/access-review`
- Access review filter:
  - `focus`
  - `includeSystem`
  - `staleDays`
  - `limit`
- Access review summary / finding table / selected item detail
- Access review decision form:
  - `decisionStatus`
  - `decisionNote`
  - `nextReviewAt`
- Access review attestation submit form
- Recent attestation history

後続に残す範囲:

- UI での reminder 設定変更画面

### 完了条件

- Expired membership は runtime authorization に効かない。
- Group owner / tenant admin が membership review できる。
- Direct grant が検出される。
- Sensitive permission を持つ user / group を API で一覧化できる。
- 未使用または要確認の tenant IAM group を API で一覧化できる。
- 定期レビュー対象を priority / recommendation 付きで API から一覧化できる。
- Tenant member が自分自身の IAM group join request を作成・取消できる。
- Group owner / tenant admin が join request を承認・却下でき、承認時に member / OpenFGA / Data Access sync が既存 member add と同じ経路で反映される。
- Access review finding に安定 fingerprint が付与される。
- Tenant admin が access review decision と attestation を保存し、report 再取得時に decision が反映される。
- Tenant admin が Access review UI から review item を確認し、decision / attestation を操作できる。
- Effective permission report が direct grant、IAM group binding、Drive group share、Dataset permission group grant の由来を説明できる。
- Access review reminder job が high priority pending、follow-up due、attestation due を tenant admin に in-app notification で通知できる。
- Reminder は tenant / recipient / reminder key 単位で日次 dedupe される。

### Phase 8I: access review reminder / existing group explanation

Status: 実装済み。

追加した範囲:

- `GET /api/v1/account/effective-permissions` の resource permission source に既存 group 由来を追加
  - Drive group share: `permissionKind=drive_group_share`, `source=drive_group`
  - Dataset permission group grant: `permissionKind=data_access_group_grant`, `source=data_access_group`
  - `groupPublicId` / `groupName` / `reason` / OpenFGA tuple explanation を返す
- `iam_access_review_reminders`
  - tenant / recipient / reminder key の unique constraint で日次重複通知を抑止
  - notification id と sent / failed status を保持
- `AccessReviewReminderService`
  - active tenant を対象に access review report を生成
  - active `tenant_admin` を通知 recipient にする
  - reminder candidate:
    - high priority かつ未判断
    - `remediation_required` で `nextReviewAt` 未設定または期限到来
    - `approved` で `nextReviewAt` 期限到来
    - latest attestation が未提出または `IAM_ACCESS_REVIEW_ATTESTATION_INTERVAL` 超過
- `AccessReviewReminderJob`
  - `IAM_ACCESS_REVIEW_REMINDER_ENABLED`
  - `IAM_ACCESS_REVIEW_REMINDER_INTERVAL`
  - `IAM_ACCESS_REVIEW_REMINDER_TIMEOUT`
  - `IAM_ACCESS_REVIEW_REMINDER_RUN_ON_STARTUP`
  - `IAM_ACCESS_REVIEW_STALE_DAYS`
  - `IAM_ACCESS_REVIEW_ITEM_LIMIT`
  - `IAM_ACCESS_REVIEW_ATTESTATION_INTERVAL`
- 通知は既存 `notifications` の `in_app` channel を使う

実装判断:

- UI は後回しにし、まず DB / service / background job / notification までに限定する。
- reminder の source of truth は access review report と decision / attestation table に置く。
- Zitadel / OpenFGA には reminder 状態を持たせない。

### 動作確認

```shell
GOCACHE=/tmp/haohao-go-build go test ./backend/internal/service ./backend/internal/api
npm --prefix frontend run build
```

今回追加範囲の最小確認:

```shell
PATH=/home/pochy/.cache/go-build/76/76fca0b6650631623835e88d2b6fb2502b6aaadae84d7f1eef70be4bae3fab1a-d:$PATH make sqlc
GOCACHE=/tmp/haohao-go-build go test ./backend/internal/service ./backend/internal/jobs ./backend/internal/config ./backend/cmd/main
```

API / DB smoke:

```shell
curl -fsS \
  'http://127.0.0.1:18084/api/v1/admin/tenants/acme/iam/governance/sensitive-permissions?includeInactive=false&limit=1000' \
  -H 'Cookie: SESSION_ID=...'

curl -fsS \
  'http://127.0.0.1:18084/api/v1/admin/tenants/acme/iam/governance/unused-groups?reason=all&staleDays=90&limit=1000' \
  -H 'Cookie: SESSION_ID=...'

curl -fsS \
  'http://127.0.0.1:18084/api/v1/admin/tenants/acme/iam/governance/access-review?focus=all&staleDays=90&limit=1000' \
  -H 'Cookie: SESSION_ID=...'

curl -fsS \
  -X POST 'http://127.0.0.1:18084/api/v1/tenants/acme/iam/groups/{groupPublicId}/join-requests' \
  -H 'Cookie: SESSION_ID=...' \
  -H 'X-CSRF-Token: ...' \
  -H 'Content-Type: application/json' \
  -d '{"reason":"Need access for onboarding"}'

curl -fsS \
  'http://127.0.0.1:18084/api/v1/admin/tenants/acme/iam/groups/{groupPublicId}/join-requests?status=pending' \
  -H 'Cookie: SESSION_ID=...'

curl -fsS \
  -X POST 'http://127.0.0.1:18084/api/v1/admin/tenants/acme/iam/groups/{groupPublicId}/join-requests/{requestPublicId}/approve' \
  -H 'Cookie: SESSION_ID=...' \
  -H 'X-CSRF-Token: ...' \
  -H 'Content-Type: application/json' \
  -d '{"decisionNote":"Approved"}'

curl -fsS \
  -X PUT 'http://127.0.0.1:18084/api/v1/admin/tenants/acme/iam/governance/access-review/decisions/{fingerprint}' \
  -H 'Cookie: SESSION_ID=...' \
  -H 'X-CSRF-Token: ...' \
  -H 'Content-Type: application/json' \
  -d '{"decisionStatus":"remediation_required","decisionNote":"Move direct grant to group"}'

curl -fsS \
  -X POST 'http://127.0.0.1:18084/api/v1/admin/tenants/acme/iam/governance/access-review/attestations' \
  -H 'Cookie: SESSION_ID=...' \
  -H 'X-CSRF-Token: ...' \
  -H 'Content-Type: application/json' \
  -d '{"focus":"all","staleDays":90,"limit":200,"note":"Monthly review complete"}'
```

Reminder job の DB 確認:

```sql
SELECT id, tenant_id, recipient_user_id, reminder_kind, reminder_key, status, notification_id, sent_at
FROM iam_access_review_reminders
ORDER BY created_at DESC
LIMIT 20;

SELECT id, tenant_id, recipient_user_id, template, subject, status, created_at
FROM notifications
WHERE template = 'iam_access_review_reminder'
ORDER BY created_at DESC
LIMIT 20;
```

Phase 12 で旧 Drive group / Data Access group の互換 smoke は削除する。以後は IAM group binding smoke と tenant admin / common services smoke で確認する。

## Phase 9: External identity mapping foundation

Status: Implemented。UI 以外の残タスクを Phase 9-11 で完了させる前提の第 1 段階。

### 目的

Zitadel で管理できる identity / organization / group / coarse role を HaoHao 側で再発明しない。

Zitadel は identity と粗い所属の正本、HaoHao DB は mapping / binding / sync 状態 / audit の正本、OpenFGA は resource authorization index として分離する。

### 実装内容

- Zitadel organization と HaoHao tenant の mapping を永続化する。
  - `tenant_identity_mappings`
  - `provider = zitadel`
  - `tenant_id`
  - `external_org_id`
  - `external_org_domain`
  - `status`
  - `last_synced_at`
  - `sync_error`
- `iam_groups.source` に `zitadel` を追加する。
- `source = zitadel` group は `external_id = Zitadel group id` を必須にする。
- `source = zitadel | scim | provider_claim | drive_group | dataset_permission_group` は external / system managed group として扱う。
- external / system managed group は通常 IAM group API から以下を禁止する。
  - metadata update
  - archive
  - member add / remove
  - owner add / remove
- external / system managed group でも、HaoHao 側 binding は許可する。
  - tenant role binding
  - Drive binding
  - Data Access binding
- superadmin bootstrap を追加する。
  - `ZITADEL_BOOTSTRAP_SUPERADMIN_USER_IDS`
  - `ZITADEL_BOOTSTRAP_SUPERADMIN_GROUP_IDS`
  - Phase 9 では user id / external id 直指定から `platform_system_superadmin` を HaoHao DB に反映する。
  - group id 指定は `source = zitadel` platform group の登録まで行い、group member 由来の role 反映は Phase 10 の group sync で扱う。
- mapping / bootstrap / managed group guard の audit event を追加する。

### 実装判断

- Zitadel Group API を Zitadel group の正規同期元とする。
- Zitadel SCIM は User provisioning 用の入口として扱い、Zitadel group 同期の正規ルートにはしない。
- `provider_claim` は OIDC / bearer claim からの軽量 role / membership sync の source として残す。
- `source = zitadel` は Zitadel API で確認できる group lifecycle の source として明示する。
- HaoHao 側は Zitadel group の member を直接変更しない。権限割当だけを HaoHao 側で管理する。

### 完了条件

- Zitadel org id と HaoHao tenant id の対応を DB で一意に説明できる。
- 同じ Zitadel org id を複数 tenant に active mapping できない。
- `source = zitadel` group は external id なしで作成できない。
- `source = zitadel` group は HaoHao IAM group API から member 変更できない。
- `source = zitadel` group に tenant role / Drive / Data Access binding を付与できる。
- `platform_system_superadmin` を Zitadel user 直指定から bootstrap できる。
- `ZITADEL_BOOTSTRAP_SUPERADMIN_GROUP_IDS` で指定した group は `source = zitadel` group として登録できる。
- bootstrap 対象が存在しない、または誰も superadmin でない状態を検出できる。
- mapping / bootstrap / blocked local mutation が audit に残る。
- docs 上で `local`、`zitadel`、`scim`、`provider_claim`、`drive_group`、`dataset_permission_group`、`system` の責務が説明されている。

### 動作確認

```shell
PATH=/home/pochy/.asdf/installs/golang/1.26.0/packages/bin:$PATH make sqlc
PATH=/home/pochy/.asdf/installs/golang/1.26.0/packages/bin:$PATH GOCACHE=/tmp/haohao-go-build make gen
GOCACHE=/tmp/haohao-go-build go test ./backend/internal/service ./backend/internal/api ./backend/internal/config ./backend/internal/app ./backend/cmd/main
npm --prefix frontend run build
```

追加 smoke:

```text
scripts/smoke-zitadel-identity-mapping.sh
```

確認する scenario:

- Zitadel org id を tenant に mapping できる。
- duplicate active mapping が拒否される。
- `source = zitadel` group の local member mutation が 403 になる。
- `source = zitadel` group への binding は成功する。
- bootstrap 後に `platform_system_superadmin` user が DB に存在する。

## Phase 10: External group / role sync + drift / repair

Status: Implemented。Zitadel を source of truth として、HaoHao DB を同期・修復する。

### 目的

Zitadel group / role assignment を HaoHao DB に同期し、HaoHao DB と Zitadel の差分を検出・修復できるようにする。

修復は Zitadel を変更しない。Zitadel を正本として HaoHao DB 側を合わせる。

### 実装内容

- Zitadel client を追加または拡張する。
  - organization lookup
  - group list
  - group members
  - project role lookup
  - role assignment lookup
- Zitadel sync service を追加する。
  - Zitadel org -> `tenant_identity_mappings`
  - Zitadel group -> `iam_groups.source = zitadel`
  - Zitadel group members -> `iam_group_members`
  - Zitadel project role assignment -> `user_roles` / `tenant_memberships`
- role mapping table を追加する。
  - external provider
  - external role key
  - target scope: `platform | tenant`
  - target role code
  - status
  - last synced / sync error
- role mapping の対象:
  - external role -> `platform_system_superadmin`
  - external role -> `platform_system_admin`
  - external role -> tenant role: `tenant_admin`、`tenant_user`、`tenant_viewer`、`tenant_contractor`
- login 時 claim sync は軽量同期に限定する。
  - token role claims は即時反映する。
  - group membership の完全同期は scheduled sync / repair に寄せる。
- drift API を追加する。
  - `GET /api/v1/admin/external-identity/zitadel/drift`
  - `POST /api/v1/admin/external-identity/zitadel/sync`
  - `POST /api/v1/admin/external-identity/zitadel/repair`
- drift item は少なくとも以下を返す。
  - `missing_tenant_mapping`
  - `missing_group`
  - `stale_group`
  - `missing_member`
  - `stale_member`
  - `missing_role_assignment`
  - `stale_role_assignment`
  - `missing_bootstrap_superadmin`
  - `local_mutation_blocked`
- repair API は HaoHao DB だけを修復する。
- repair 後に必要な OpenFGA tuple は既存 IAM group sync 経路で反映する。
- sync job を追加する。
  - `ZITADEL_SYNC_ENABLED`
  - `ZITADEL_SYNC_INTERVAL`
  - `ZITADEL_SYNC_TIMEOUT`
  - `ZITADEL_SYNC_RUN_ON_STARTUP`
  - `ZITADEL_SYNC_PROJECT_ID`

### 実装判断

- HaoHao DB に存在し、Zitadel に存在しない `source = zitadel` member は stale として soft delete する。
- HaoHao DB に存在し、Zitadel に存在しない `source = zitadel` group は archive する。
- `source = zitadel` group archive 時は、既存 SCIM group archive と同様に active / pending binding を revoke し、OpenFGA / Data Access runtime permission を消す。
- role mapping が存在しない external role は無視し、audit / drift に unknown role として残す。
- sync は fail closed にしない。同期失敗時は既存 runtime permission を即時削除せず、`sync_error` と drift で可視化する。

### 完了条件

- Zitadel group 作成 / rename / member change が HaoHao `iam_groups` / `iam_group_members` に反映される。
- Zitadel role assignment が HaoHao platform role / tenant role に反映される。
- HaoHao 側に stale member を手動で作ると drift API で検出できる。
- repair API 後、Zitadel と HaoHao DB の差分が解消される。
- synced IAM group member に紐づく Drive / Data Access binding が OpenFGA check で有効になる。
- repair は Zitadel 側を変更しない。
- sync source、external id、差分、修復結果が audit に残る。
- `pending_sync` / `sync_error` が残った binding は active allow として扱われない。
- scheduled sync と manual repair のどちらでも同じ差分処理を使う。

### 動作確認

```shell
GOCACHE=/tmp/haohao-go-build go test ./backend/internal/service ./backend/internal/api ./backend/internal/config ./backend/cmd/main
npm --prefix frontend run build
```

追加 smoke:

```text
scripts/smoke-zitadel-identity-sync.sh
```

確認する scenario:

- Zitadel group を HaoHao IAM group に同期する。
- Zitadel group member 追加 / 削除を HaoHao DB に反映する。
- Zitadel role assignment を platform / tenant role に反映する。
- stale HaoHao member を drift で検出し、repair で削除する。
- synced group binding による Drive / Data Access permission が OpenFGA check で通る。
- Zitadel に存在しない group が archive され、runtime permission が消える。

## Phase 11: Zitadel step-up / MFA enforcement

Status: Implemented。高リスク操作を Zitadel の認証強度で守る。

Implementation commit: `cdc032e Implement Zitadel step-up enforcement`

### 目的

HaoHao 独自 MFA を作らず、Zitadel の MFA / step-up / recent authentication を使って sensitive operation を保護する。

### 実装内容

- session に Zitadel auth strength 情報を保持する。
  - `acr`
  - `amr`
  - `auth_time`
  - `sid`
  - `step_up_at`
- step-up guard を追加する。
  - MFA 済みであること
  - recent authentication であること
  - local dev / test bypass は explicit token がある local auth mode のみ許可すること
- `step_up_required` error response を追加する。
  - required level
  - current level
  - reason
  - optional Zitadel authorization URL hint
- step-up 対象操作を固定する。
  - tenant create / update / deactivate
  - external identity mapping update
  - external role mapping update
  - Zitadel sync / repair
  - OpenFGA repair
  - Data export create / download
  - `can_export` grant
  - high-risk Drive legal / security export
  - eDiscovery export request / approve
  - access review attestation submit
- step-up 成功後は既存 session に fresh auth state を反映する。
- step-up required / passed を audit に残す。

実装済み endpoint / guard:

- `GET /api/v1/auth/login?stepUp=true&returnTo=...`
  - 既存 session と同一 HaoHao user に bind して Zitadel fresh login を開始する。
  - Zitadel authorize URL に `prompt=login` / `max_age=0` / optional `acr_values` を付ける。
- `POST /api/v1/auth/local-step-up`
  - `AUTH_MODE=local` かつ `STEP_UP_LOCAL_BYPASS_TOKEN` 設定時のみ有効。
  - dev / smoke 用に現在 session の auth strength を `local_bypass` として更新する。
- step-up guard 対象:
  - `createTenantAdminTenant`
  - `updateTenantAdminTenant`
  - `deactivateTenantAdminTenant`
  - `createZitadelTenantIdentityMapping`
  - `revokeZitadelTenantIdentityMapping`
  - `importZitadelIAMGroup`
  - `createZitadelRoleMapping`
  - `revokeZitadelRoleMapping`
  - `syncZitadelIdentity`
  - `repairZitadelIdentityDrift`
  - `repairTenantAdminDataAccessOpenFGASync`
  - `repairTenantAdminDriveOpenFGASync`
  - `repairTenantAdminDriveOperations`
  - `createTenantDataExport`
  - `downloadTenantDataExport`
  - `putTenantAdminDataAccessResourcePermissions` の `can_export`
  - `putTenantAdminDataAccessScopePermissions` の `can_export`
  - `createTenantIAMGroupDataAccessBinding` の `can_export`
  - `createDriveLegalExport`
  - `requestDriveCleanRoomExport` の `rawDatasetExport=true`
  - `requestDriveEDiscoveryExport`
  - `approveDriveEDiscoveryExport`
  - `submitTenantAccessReviewAttestation`

### 実装判断

- HaoHao DB に MFA secret は保存しない。
- Zitadel token / session claim に MFA / auth_time がない場合は sensitive operation を拒否する。
- local auth mode では test / dev 用に explicit override を許可するが、本番設定では無効にする。
- `platform_system_admin` と `platform_system_superadmin` は分ける。system admin では通せない操作を明確に残す。
- `STEP_UP_MAX_AGE` の default は `10m`。
- `STEP_UP_REQUIRED_AMR` の default は `mfa,otp,totp,u2f,webauthn,passkey,fido2`。
- `STEP_UP_REQUIRED_ACR` は任意。設定時は `acr` でも step-up 成功を判定できる。
- `STEP_UP_ACR_VALUES` は Zitadel authorize URL に渡す。
- `AUTH_MODE=zitadel` で `STEP_UP_LOCAL_BYPASS_TOKEN` が設定されている場合は config load を失敗させる。
- 既存 session に auth strength がない場合、通常 API は維持し、high-risk API だけ `step_up_required` で拒否する。

### 完了条件

- [x] MFA / step-up なし session では high-risk API が `step_up_required` で拒否される。
- [x] Zitadel で MFA / step-up 済み session では同じ API が許可される。
- [x] `platform_system_admin` では足りず、`platform_system_superadmin` が必要な操作を拒否できる。
- [x] data export / tenant lifecycle / sync repair の対象 API に guard が入っている。
- [x] audit で「誰が、どの認証強度で、どの sensitive 操作をしたか」を追跡できる。
- [x] HaoHao 側に MFA 秘密情報が保存されていない。
- [x] local auth mode の dev override が本番設定で有効にならない。

### 動作確認

```shell
GOCACHE=/tmp/haohao-go-build go test ./backend/...
bash -n scripts/smoke-zitadel-step-up.sh
git diff --check
```

追加 smoke:

```text
scripts/smoke-zitadel-step-up.sh
```

確認する scenario:

- MFA 不足 session で tenant archive が拒否される。
- MFA 済み session で tenant archive が許可される。
- `platform_system_admin` だけでは external identity mapping repair が拒否される。
- `platform_system_superadmin` + step-up 済みなら repair が許可される。
- Data export grant 作成時に step-up が要求される。

実装時に確認済み:

- `GOCACHE=/tmp/haohao-go-build go test ./backend/...`
- `bash -n scripts/smoke-zitadel-step-up.sh`
- `git diff --check`

未実行:

- `scripts/smoke-zitadel-step-up.sh` の実 API / DB smoke。
  - 実行には local backend を `AUTH_MODE=local` かつ `STEP_UP_LOCAL_BYPASS_TOKEN` 付きで起動する必要がある。

## Phase 12: 互換削除 / Clean IAM Baseline

Status: Implemented。公開前でユーザーもいない前提で、後方互換を捨てて IAM / account / group 周りを新モデルに寄せ切る。

### 前提

- 既存 dev / local DB は reset 前提にする。既存 row を保持する migration、backfill、旧 role alias は作らない。
- SCIM と Zitadel は互換レイヤーではなく正式な external identity 入力として残す。
- `tenant_memberships`、`iam_groups`、`iam_group_members`、`iam_group_bindings` を正本にする。
- Phase 12 本体では UI を対象外にした。ただし Phase 12 後の確認で IAM 管理 UI の初期実装を追加し、OpenAPI / generated API から旧 endpoint が消えることと、新 UI が新 IAM group binding API だけを使うことを確認する。
- 新規開発環境は `scripts/setup-dev-env.sh` 完了時点で `AUTH_MODE=zitadel` の HaoHao にログインできる状態にする。Phase 12 の stale schema 検査を setup script に入れるのではなく、初期設定の不足を解消する。
- 開発用 Zitadel 初期化は、fresh volume で作成される admin PAT を使って Project / OIDC application / client secret を自動作成する。`login-client.pat` は login UI 用であり、HaoHao 用 Project / OIDC application 作成権限として扱わない。

### 削除対象

- DB / migration:
  - `drive_groups`
  - `drive_group_members`
  - `drive_group_external_mappings`
  - `dataset_permission_groups`
  - `dataset_permission_group_members`
  - `tenant_role_overrides`
  - `iam_group_bindings.dataset_permission_group_id`
  - `drive_groups.iam_group_id`
  - `dataset_permission_groups.iam_group_id`
- source:
  - `iam_groups.source` は `local | scim | zitadel | system` のみにする。
  - `tenant_memberships.source` は `local | scim | zitadel | system` のみにする。
  - `provider_claim`、`local_override`、`drive_group`、`dataset_permission_group` は廃止する。
- OpenFGA:
  - `dataset_group` type を削除する。
  - Dataset / Work Table / Data Pipeline / Data Scope の group principal はすべて `group#member` に統一する。
  - Drive と Data Access の group membership tuple は同じ IAM group tuple に統一する。
- API / service:
  - Drive group API を削除し、group 共有は IAM group Drive binding のみにする。
  - Data Access group API を削除し、group 権限は IAM group Data Access binding のみにする。
  - Dataset direct grant は user principal のみにし、group grant は `iam_group_bindings` に集約する。
  - Drive resource share の group subject を廃止し、user / share-link / direct resource share と IAM group binding を分離する。
- Role / authz:
  - global role としての `tenant_admin`、`todo_user`、`docs_reader`、`data_pipeline_user`、`customer_signal_user` を廃止する。
  - tenant role は `tenant_admin`、`tenant_user`、`tenant_viewer`、`tenant_contractor` と既存機能に必要な feature tenant role だけ残す。
  - `provider_claim` による runtime membership sync を削除し、Zitadel / SCIM sync job が DB を更新する形に統一する。
  - `tenant_role_overrides` 由来の allow / deny explanation と runtime 判定を削除する。

### 完了条件

- SQL query / generated code / runtime code から旧 table 参照が消えている。Phase 12 の説明文だけは例外。
- Fresh migration 後の DB に旧 table / column が存在しない。
- `roles` に旧 global role が seed されない。
- OpenAPI に旧 Drive group / Data Access group endpoint が出ない。
- IAM group binding だけで Drive file / Dataset / Pipeline permission が通る。
- IAM group から member を外すと OpenFGA check が deny になる。
- Zitadel / SCIM sync 後の group binding は旧 bridge table なしで有効になる。
- `scripts/setup-dev-env.sh` 完了後、`superadmin@haohao.local` と `.dev/credentials.env` の `DEV_SUPERADMIN_PASSWORD` で Zitadel login でき、`platform_system_superadmin` と `acme` tenant の `tenant_admin` を持つ。
- `scripts/setup-dev-env.sh` 完了後、`acme-admin@example.com / Password1!` で Zitadel login でき、active tenant が `acme` になる。
- 開発用 Zitadel user bootstrap は idempotent で、既存 user がある場合も password と HaoHao tenant membership を期待値へ戻す。

### 開発環境 bootstrap contract

Phase 12 後の local/dev bootstrap は、DB migration の互換検査ではなく「新規環境として使える状態」を作る責務を持つ。

- `scripts/setup-dev-env.sh` は `.env` / Caddy URL / OpenFGA / SeaweedFS / Zitadel / backend / frontend を一続きで初期化する。
- `.env` は `AUTH_MODE=zitadel`、`ZITADEL_ISSUER`、`ZITADEL_CLIENT_ID`、`ZITADEL_CLIENT_SECRET`、`ZITADEL_REDIRECT_URI` を含む状態になる。
- `scripts/create-dev-tenant.sh` は demo tenant `acme` と baseline role を idempotent に作成する。
- `scripts/create-dev-superadmin.sh` は Zitadel-backed user を作成し、HaoHao DB の `user_roles` に `platform_system_superadmin` を付与する。UI で tenant context が空にならないよう、demo tenant の `tenant_admin` も付与する。
- Zitadel fresh volume では `admin.pat` を作り、Project / OIDC application / client secret を自動作成する。
- 既存 volume で `admin.pat` が無い場合は、`.env` に既存 OIDC client 設定がある時だけ再利用する。OIDC client 設定も無い場合は失敗させる。
- `scripts/create-dev-zitadel-user.sh` は Zitadel user と HaoHao user / identity / `tenant_memberships.source = 'zitadel'` を作成または更新する。
- superadmin user は `superadmin@haohao.local` と setup script が生成する `.dev/credentials.env` の `DEV_SUPERADMIN_PASSWORD` とし、既存 user でも password を再設定する。固定 password は repo に置かない。
- 開発用 user は `acme-admin@example.com / Password1!` とし、既存 user でも password を再設定する。
- setup script に旧 table / column の存在確認を追加しない。clean baseline の検証は migration / schema / static check / smoke で行う。
- setup script 完了後の `AUTH_MODE=zitadel` sanity check は必須とする。backend / frontend は既存 process を再利用せず、`make backend-start` / `make frontend-start` で管理下 process として起動し直す。
- 開発中のログ確認は `make dev-ps`、`make dev-logs`、`make backend-logs`、`make frontend-logs`、`make docker-logs` を標準入口にする。scenario 失敗時に Docker / backend / frontend / Zitadel のログを読めない状態を残さない。
- API-only business scenario は `make smoke-iam-business-zitadel` を標準入口にする。この target は cleanup-only 実行後に本シナリオを実行し、最後に cleanup を行う。
- scenario 失敗時は `.dev/diagnostics/iam-scenario/<runId>/` に screenshot、HTML、Playwright trace、API error、backend log tail、Docker/Zitadel log tail を保存する。Cookie 値や password は保存しない。
- ClickHouse は fresh image / volume 直後に startup が healthcheck より遅れることがある。Compose の healthcheck には十分な `start_period` を置き、Caddy は ClickHouse の `service_started` だけに依存させる。実利用可否は `make clickhouse-wait` と backend `/readyz` で確認する。
- `make backend-start` / `make frontend-start` は `nohup` で起動し、`.dev/pids/*.pid` と `.dev/logs/*.log` を正本にする。`make dev-ps` は pid file と port listener を併記し、stale pid と実 process を切り分けられるようにする。

2026-05-24 の実環境確認:

- `scripts/create-dev-tenant.sh --slug acme --display-name Acme` は既存 tenant に対しても成功し、`acme / Acme / active` を維持した。
- `scripts/create-dev-superadmin.sh` は既存 superadmin に対しても成功し、Zitadel password を再設定し、HaoHao DB の `platform_system_superadmin` と `acme` tenant の `tenant_admin` を維持した。
- browser で `superadmin@haohao.local` と `.dev/credentials.env` の `DEV_SUPERADMIN_PASSWORD` による Zitadel login が成功し、callback 後に `http://haohao.local/` へ戻った。
- UI の tenant selector は `Acme / acme` を active tenant として表示した。
- Admin の Tenants 画面で `Acme`、slug `acme`、state `ACTIVE` が表示された。
- `make smoke-iam-business-zitadel` を再実行し、cleanup-only、preflight、本シナリオ、final cleanup が完了した。出力は `iam business scenarios ok` と `cleanup complete`。この再実行ではログイン失敗、Docker log 取得失敗、cleanup 失敗の blocker は発生していない。

2026-05-25 の IAM UI 実装 / 検証:

- IAM top page を追加した。
  - `platform_system_superadmin` は HaoHao 自体、全 system、全 setting、全 tenant を管理できる最上位管理者として表示する。
  - `platform_system_admin` は許可された system / tenant の管理者として表示し、全 tenant 所有者として扱わない。
  - `tenant_admin` は active tenant のみ管理でき、別 tenant 管理は許可しない境界として表示する。
- IAM group UI を追加した。
  - `/iam/groups`: active tenant の IAM group 一覧。
  - `/iam/groups/new`: IAM group 作成。初期 member 選択に対応する。
  - `/iam/groups/:groupPublicId`: group 詳細。overview、users、owners、permissions、join requests を表示する。
  - `/iam/groups/:groupPublicId/permissions/new`: tenant role / Drive / Data Access permission attach 画面。
- Group detail の `Permissions` tab は旧 Drive group / Data Access group API を使わず、次の IAM group binding API だけを表示・操作する。
  - tenant role binding
  - Drive binding
  - Data Access binding
- Permissions tab の count / list は `revoked` binding を現在権限として扱わない。削除後に revoked row が履歴として残っても、UI では current permission から除外する。
- Browser verification:
  - `AUTH_MODE=zitadel` で `acme-admin@example.com / Password1!` により Zitadel login した。
  - active tenant が `Acme / acme` であることを確認した。
  - IAM group `jjj` の permission attach 画面から `tenant_viewer` を選択した。
  - `PUT /api/v1/admin/tenants/acme/iam/groups/{groupPublicId}/bindings` が `200` で成功した。
  - group detail の Permissions tab に `tenant_viewer` / `Tenant role` / `ACTIVE` が表示された。
  - `DELETE /api/v1/admin/tenants/acme/iam/groups/{groupPublicId}/bindings/{bindingPublicId}` が `204` で成功した。
  - 削除後、Permissions count が `0` になり、empty state に戻ることを確認した。
- この UI 検証中に、tenant role binding 作成の `ON CONFLICT` 条件が実 DB の partial unique index と一致せず 500 になる問題を発見した。`CreateIAMGroupBinding` の conflict target を `status = 'active' AND scope_type = 'tenant'` に合わせ、`make sqlc` で generated query を更新した。
- 修正後、DB 上で `EXPLAIN INSERT ... ON CONFLICT` が `iam_group_bindings_active_tenant_role_key` を conflict arbiter として使うことを確認した。
- 確認コマンド:
  - `PATH=/home/pochy/.asdf/installs/golang/1.26.0/packages/bin:$PATH make sqlc`
  - `GOCACHE=/tmp/haohao-go-build go test ./backend/internal/service ./backend/internal/api`
  - `npm run build`
  - `git diff --check`

### 動作確認

```shell
rg "drive_groups|drive_group_members|dataset_permission_groups|dataset_permission_group_members|tenant_role_overrides|provider_claim|local_override|dataset_group" backend db openfga
make sqlc
make gen
GOCACHE=/tmp/haohao-go-build go test ./backend/...
make test-openfga-model
```

追加 smoke:

- IAM group Drive binding smoke
- IAM group Data Access binding smoke
- Zitadel identity sync smoke
- Zitadel step-up smoke
- `AUTH_MODE=zitadel` browser login smoke:
  - `GET /api/v1/auth/login` が Zitadel authorize URL へ 302 する。
  - `superadmin@haohao.local` と `.dev/credentials.env` の `DEV_SUPERADMIN_PASSWORD` で callback 後に `http://haohao.local/` へ戻る。
  - `acme-admin@example.com / Password1!` で callback 後に `http://haohao.local/` へ戻る。
  - `SESSION_ID` / `XSRF-TOKEN` cookie が発行される。
  - session の active tenant が `acme` になる。

## UI 以外の完了定義

Phase 12 完了後、UI 以外の IAM group / account authorization modernization は完了とみなす。

完了条件:

- Zitadel org / group / role assignment が HaoHao tenant / IAM group / role に同期される。
- Zitadel managed group の member は HaoHao 側で直接変更できない。
- HaoHao 側では managed group への binding と resource permission だけを管理する。
- Zitadel-HaoHao drift / repair を API と smoke で確認できる。
- OpenFGA drift / repair と Zitadel drift / repair の責務が分離されている。
- superadmin bootstrap が存在し、誰も superadmin でない状態を検出できる。
- high-risk API は Zitadel MFA / step-up なしでは通らない。
- sync / repair / step-up の audit trail が残る。
- UI 以外の smoke がすべて通る。

## IAM 管理 UI の現在地

Phase 12 後に、IAM 管理 UI の初期実装を開始した。

実装済み:

- Sidebar の Admin section に IAM entry を追加した。
- IAM top page:
  - 現在の管理境界を platform / tenant role として表示する。
  - IAM resources と quick links を表示する。
  - `platform_system_superadmin`、`platform_system_admin`、`tenant_admin` の意味を画面上で区別する。
- IAM group list:
  - active tenant の group 一覧、検索、permission count、status を表示する。
- IAM group create:
  - group name / display name / description / group type / initial members を入力して tenant IAM group を作成する。
- IAM group detail:
  - overview、users、owners、permissions、join requests を tab で表示する。
  - users / owners の追加・削除を行う。
  - permissions は tenant role / Drive / Data Access binding を統合して表示する。
  - tab は query string に連動し、`?tab=permissions` などの deep link で直接表示できる。
- IAM group permission attach:
  - AWS IAM の policy attach 画面を参考に、current permissions と available permissions を分けて表示する。
  - tenant role、Drive、Data Access の種別を選び、候補または manual public ID から binding を作成する。
  - tenant role attach は既存 active tenant role binding と選択した role の union を `PUT .../bindings` で保存する。
  - Drive / Data Access attach はそれぞれ `POST .../drive-bindings`、`POST .../data-access-bindings` を使う。
- IAM user list:
  - `/iam/users` で active tenant の user / role count / status / public ID を表示する。
  - tenant detail の memberships を正本として使い、旧 group API は参照しない。
- IAM user detail:
  - `/iam/users/:userPublicId` で overview、permissions、groups、tenant roles を表示する。
  - permissions は `GET /api/v1/admin/tenants/{tenantSlug}/users/{userPublicId}/effective-permissions` を使い、direct tenant role と group 経由 permission を同じ画面で確認する。
  - groups は tenant IAM group detail の members から解決し、IAM group detail へ deep link できる。
  - local source の direct tenant role は UI から revoke できる。Zitadel / SCIM managed role は表示のみ。
  - tenant admin password reset API を detail 画面から実行できる。
- IAM user create:
  - `/iam/users/new` で AWS IAM user create を参考にした 3 step wizard を実装した。
  - Step 1 で email / display name を入力する。
  - Step 2 で direct tenant role と initial IAM group membership を選択する。
  - Step 3 で内容を確認し、`POST /api/v1/admin/tenants/{tenantSlug}/users` を実行する。
  - `AUTH_MODE=zitadel` を正とし、Backend が Zitadel human user、HaoHao user identity、tenant membership、IAM group membership を作成する。
  - 新規作成または password recovery 時だけ初期 password を response で一度だけ表示する。DB / audit / log には保存しない。
- Backend:
  - `POST /api/v1/admin/tenants/{tenantSlug}/users` を追加した。
  - `tenant_admin` は `requireAdminTenantID` により自身の tenant の user だけ作成できる。
  - `platform_system_admin` / `platform_system_superadmin` も既存 tenant admin 境界に従う。
  - request body は `email`、`displayName`、`roleCodes`、`groupPublicIds`。
  - response は作成された tenant membership、追加された group public ID、identity status、必要な場合だけ generated password を返す。
  - group public ID は user / identity 作成前に active tenant IAM group であることを検証し、途中失敗で user だけ残る事故を避ける。
- IAM role list:
  - `/iam/roles` で active tenant の custom IAM role 一覧を表示する。
  - trusted entity は IAM group に限定し、AWS IAM の role list を参考に role name、trusted entity、group count、permission count、status、updated at を表示する。
  - platform/system role は v1 では作成対象にせず、tenant-local の reusable permission bundle として扱う。
- IAM role detail:
  - `/iam/roles/:rolePublicId` で overview、permissions、trusted groups を tab 表示する。
  - role-owned materialized binding だけを role archive 時に revoke する。既存の direct IAM group binding は role が同じ権限を参照していても削除しない。
  - permissions は tenant role / Drive / Data Access policy item を統合して表示し、trusted groups は IAM group detail へ deep link できる。
- IAM role create:
  - `/iam/roles/new` で AWS IAM role create を参考にした 3 step wizard を実装した。
  - Step 1 で role name / description を入力する。
  - Step 2 で trusted IAM groups と tenant role / Drive / Data Access permission items を選択する。
  - Step 3 で内容を確認し、`POST /api/v1/iam/tenants/{tenantSlug}/roles` を実行する。
  - Drive は workspace / folder / file、Data Access は data scope / dataset / work table / data pipeline を対象にできる。
  - 作成時に選択 group へ IAM group binding を materialize し、以後の authorization は既存 IAM group binding / OpenFGA 経路を使う。
- Backend:
  - `0067_iam_roles` で `iam_roles`、`iam_role_policy_items`、`iam_role_group_assignments`、`iam_role_materialized_bindings` を clean baseline migration として追加した。
  - `GET/POST /api/v1/iam/tenants/{tenantSlug}/roles` と `GET/PATCH/DELETE /api/v1/iam/tenants/{tenantSlug}/roles/{rolePublicId}` を追加した。
  - `IAMRoleService` は role definition と group assignment を保存し、tenant role / Drive / Data Access policy item を既存 IAM group binding API に materialize する。
  - role archive は `iam_role_materialized_bindings` に記録された active binding だけを revoke し、role とは別に作られた同一権限を巻き込まない。
- Generated / wiring:
  - `IAMRoleService` を `backend/cmd/main`、`app.New` dependencies、OpenAPI export dependencies に接続した。
  - `db/queries/iam_roles.sql`、SQLC generated、`db/schema.sql`、OpenAPI、frontend generated SDK / types を更新した。
  - `frontend/src/api/iam.ts` に role list / create / detail / update / archive wrapper を追加した。
- 2026-05-25 の調査結果:
  - 初回の `/iam/roles` 500 は、backend が migration 67 前提のコードへ更新された一方で live DB の `schema_migrations` が version 66 のままだったことが原因と判断した。
  - backend / frontend 再起動後、live DB は `67|false` になり、`iam_roles` 系 table が存在することを確認した。
  - `agent-browser --session haohao-iam` で `acme-admin@example.com` の dev Zitadel login 後、`GET /api/v1/admin/tenants/acme/iam/roles` が `200`、body が `items: []` であることを確認した。
- 2026-05-25 の確認コマンド:
  - `make sqlc`
  - `make gen`
  - `GOCACHE=/tmp/haohao-go-build go test ./backend/internal/service ./backend/internal/api ./backend/internal/app ./backend/cmd/main -run '^$'`
  - `npm run build`
  - `git diff --check`

現時点で意図的に未対応:

- Platform scope IAM group の UI 管理。
- Effective permission explanation UI の詳細 path visualization。
- Access review / governance UI との統合。
- Zitadel / SCIM managed group の同期状態、drift、repair の UI。
- Drive / Dataset / Pipeline 個別画面から IAM group binding を作る導線。
- User deactivate / tenant から外す操作。削除は destructive なので、別途 API と UX を設計してから追加する。
- Role edit 画面。v1 は detail 表示、create、archive を先に固定し、policy / trusted group の差分編集 UX は別途設計する。
- Role assignment の repair / retry UI。OpenFGA 書き込みや外部同期に失敗した場合の復旧は、当面 API / smoke / audit で検出する。
- UI E2E test の固定化。現時点では agent-browser による手動 browser verification。

UI 側の完了条件:

- `AUTH_MODE=zitadel` の実ログイン session で、tenant admin が自 tenant の IAM group / member / owner / binding を管理できる。
- `AUTH_MODE=zitadel` の実ログイン session で、tenant admin が自 tenant の user を作成し、初期 role / group を付与できる。
- IAM user create で返る generated password は一度だけ表示され、DB / audit / log に残らない。
- 作成した user が Zitadel login でき、active tenant / role / group permission が期待どおりになる。
- tenant admin が別 tenant の IAM group / binding を管理できない。
- superadmin / platform admin の UI 境界が support access / allowed tenant scope と矛盾しない。
- tenant role / Drive / Data Access の binding 作成、表示、削除が UI から成功する。
- binding 削除後、revoked row は current permissions として表示されない。
- IAM role create で group に materialize された tenant role / Drive / Data Access binding が、group permission UI と effective permission API で確認できる。
- IAM role archive 後、role-owned binding は inactive になり、同じ権限を別経路で付与していた direct IAM group binding は残る。
- UI で作成した binding が API-only business scenario と同じ authorization 結果になる。
- UI から同じ scenario を繰り返し実行でき、cleanup 後に test data が残らない。

## Phase 14: Fine-grained access control / boundary policy

Status: Implemented v1。AWS IAM 互換を目標にせず、HaoHao の業務 resource に合う細粒度 access control を、Zitadel / OpenFGA / HaoHao IAM の責務分離を維持したまま拡張した。

### 目的

Drive / Dataset / Work table / Data Pipeline の最小権限を、部署・プロジェクト・外部協力会社・期限付き業務・機密分類に耐える粒度まで細かくする。

設計方針:

- HaoHao DB を authorization source of truth にする。
- OpenFGA は relation / inheritance / expiry を高速に判定する authorization index として使う。
- Zitadel は user lifecycle、org / tenant mapping、group / role assignment、MFA / step-up の正本として使う。
- 細かい resource policy は Zitadel に置かない。
- v1 は explicit deny より Principal / Resource boundary を優先する。
- 汎用 policy language は作らず、HaoHao の action catalog と structured condition で始める。

### 現状分析

既に使える土台:

- `iam_group_bindings` は tenant role、Drive binding、Data Access binding を持てる。
- `iam_role_policy_items` は tenant role / Drive / Data Access の reusable permission bundle として使える。
- `IAMRoleService` は role definition を既存 IAM group binding に materialize し、runtime authorization は既存 OpenFGA 経路へ流れる。
- `openfga/drive.fga` は workspace / folder / file / dataset / work_table / data_pipeline / data_scope の relation と `not_expired` condition を持つ。
- `EffectivePermissionService` は direct / group / OpenFGA / expired / revoked / pending_sync / sync_error を説明できる。
- Zitadel sync は org / group / role assignment を HaoHao tenant / IAM group / tenant role に同期できる。
- Step-up は Zitadel auth strength を使って high-risk operation を保護できる。

不足しているもの:

- Drive / Data / Pipeline action の catalog が画面、API、governance、effective permissions で統一されていない。
- allow grant の上限を狭める boundary がない。
- `expiresAt` 以外の condition が policy item として表現されていない。
- tenant admin / support access / break-glass と通常 resource permission の境界がまだ粗い。
- resource classification や Drive tag / metadata を access decision に使う層がない。
- fine-grained denial の理由が UI / report で十分に可視化されていない。

### 実装内容

Phase 14A: Action catalog

Status: Implemented。DB schema と既存 authorization decision は変えず、静的 catalog を API / UI / effective permissions / governance report の共通 metadata として導入した。

- tenant ごとの権限操作を `action_catalog` として API から返す。
- 初期 catalog は Drive / Data / Pipeline に限定する。
- action は既存 role code / OpenFGA relation と対応付ける。

初期 action:

```text
drive.workspace.view / edit / delete / share
drive.folder.view / edit / delete / share
drive.file.view / download / edit / delete / share
data.dataset.view / preview / query / export / update / delete / manage_permissions
data.work_table.view / preview / query / export / update / delete / manage_permissions
data.pipeline.view / preview / run / update / delete / save_version / publish_version / manage_schedule / manage_permissions
data.scope.view / create_dataset / create_work_table / create_pipeline
```

互換方針:

- API の既存 `roleCode` はすぐ変更しない。
- catalog item は既存 `scopeType` + `roleCode` + representative action へ map する。
- UI は catalog label / sensitivity / requiredCondition を参照し、binding body は既存 shape を維持する。
- effective permissions は catalog action と既存 role code の両方を返す。

Implemented API:

```text
GET /api/v1/iam/tenants/{tenantSlug}/action-catalog
```

Catalog item:

```text
action
labelKey
domain
resourceType
scopeType
checkAction
iamBindingKind
iamRoleCode
directGrantAction
openfgaRelations[]
sensitivity
requiredConditions[]
```

実装済み連携:

- IAM group attach / IAM role create UI は catalog の `iamBindingKind`、`scopeType`、`iamRoleCode` から Drive / Data Access の選択肢を作る。
- Tenant Data Access UI は catalog の `directGrantAction` から direct grant action を作る。
- Effective permissions、sensitive permission report、access review report は `catalogAction`、`catalogLabelKey`、`sensitivity`、`requiredConditions` を返す。
- `can_export`、Drive `share`、`delete`、`manage_permissions` などは high-risk action として catalog から説明される。
- `data.scope.view` は既存 Data Access / IAM group binding 互換のため catalog に含める。

Phase 14B: Conditional policy item

Status: Implemented。IAM group binding と IAM role policy item に structured `conditions` を追加し、既存 `expiresAt` と `conditions.expiresAt` の互換を維持した。Phase 14B では condition の保存・返却・validation を実装し、runtime enforcement は Phase 14C / Phase 14E と残タスク実装で Drive / Dataset / Pipeline / boundary / effective permission check に接続した。

Implemented storage:

- `iam_group_bindings.conditions_json`
- `iam_role_policy_items.conditions_json`

Implemented API:

- IAM group tenant / Drive / Data Access binding の write / response body に `conditions` を追加。
- IAM role policy item の write / response body に `conditions` を追加。
- Effective permissions の IAM group source に `conditions` を追加。

互換ルール:

- 既存 top-level `expiresAt` は引き続き受け付ける。
- `conditions.expiresAt` だけを指定した場合も、既存 `expires_at` に同期する。
- top-level `expiresAt` と `conditions.expiresAt` を両方指定した場合、同値なら許可し、矛盾する場合は invalid input とする。
- response では `expiresAt` と `conditions.expiresAt` を両方返し、既存 client と condition-aware client の両方を維持する。

初期 condition は実装負荷と効果のバランスで次に限定する。

```text
expiresAt
requiresStepUp
allowedClientIpCidrs
resourceClassifications
resourceTags
allowedTriggerKinds
```

評価責務:

- Implemented: `expiresAt` は OpenFGA `not_expired` condition に同期する。
- Implemented: `requiresStepUp` は HaoHao service layer で Zitadel step-up state を評価する。
- Implemented: `allowedClientIpCidrs` は request metadata / audit request の client IP を使って HaoHao service layer で評価する。
- Implemented: `resourceClassifications` / `resourceTags` は HaoHao DB の Drive metadata、AI classification、dataset metadata を service layer で評価する。
- Implemented: `allowedTriggerKinds` は Data Pipeline run request の trigger kind を使って HaoHao service layer で評価する。
- OpenFGA に載せるのは relation と expiry までに限定し、resource metadata dependent condition は DB と同じ transaction boundary で評価する。

Implemented validation:

- `allowedClientIpCidrs` は CIDR として検証し、canonical string に正規化する。
- `resourceClassifications` / `resourceTags` / `allowedTriggerKinds` は trim、空文字除外、case-insensitive dedupe を行う。
- `allowedTriggerKinds` は既存 data pipeline run に合わせて `manual` / `scheduled` に限定する。

Phase 14C: Principal / resource boundary

Status: Implemented v1。Access boundary を「許可」ではなく OpenFGA allow 後の上限制約として扱い、active boundary が付いた principal は boundary 内の resource / action / condition に一致する場合だけ許可する。

Implemented:

- `iam_access_boundaries` を追加し、`user` / `iam_group` principal、scope/resource、action catalog の `allowedActions`、Phase 14B の `conditions`、active/revoked 状態を保存する。
- tenant-scoped IAM group は external managed group の v1 表現として扱う。tenant contractor は user principal boundary または所属 IAM group boundary で制限する。
- Drive / Dataset authorization と effective permission check に boundary evaluator を組み込み、direct / group allow があっても boundary 外の action は deny する。
- `expiresAt`、`requiresStepUp`、`allowedClientIpCidrs`、`resourceClassifications`、`resourceTags`、`allowedTriggerKinds` は runtime で評価する。session/resource/trigger context は HaoHao service layer で組み立て、OpenFGA には relation と expiry だけを渡す。
- tenant admin / platform admin bypass は Phase 14C では変更しない。`tenant_admin_break_glass_boundary` は Phase 14D の対象にする。
- `scripts/smoke-iam-business-scenarios-zitadel.mjs` に IAM Role + access boundary の業務シナリオを追加した。group role で `data.pipeline.run` が許可されていても boundary が `data.pipeline.view` のみなら run が 403 になり、effective permission check が `deniedBy: "boundary"` を返すことを検証する。

初期 boundary type:

```text
principal_resource_boundary
principal_action_boundary
external_user_boundary
tenant_admin_break_glass_boundary
```

v1 runtime 対象は `principal_resource_boundary` / `principal_action_boundary` 相当の user / IAM group boundary。`external_user_boundary` の専用意味付けと `tenant_admin_break_glass_boundary` は後続フェーズで扱う。

初期 API:

```text
GET    /api/v1/iam/tenants/{tenantSlug}/action-catalog
GET    /api/v1/iam/tenants/{tenantSlug}/access-boundaries
POST   /api/v1/iam/tenants/{tenantSlug}/access-boundaries
GET    /api/v1/iam/tenants/{tenantSlug}/access-boundaries/{boundaryPublicId}
PATCH  /api/v1/iam/tenants/{tenantSlug}/access-boundaries/{boundaryPublicId}
DELETE /api/v1/iam/tenants/{tenantSlug}/access-boundaries/{boundaryPublicId}
```

Boundary write body:

```json
{
  "name": "External reviewer boundary",
  "principalType": "iam_group",
  "principalPublicId": "<group-public-id>",
  "scopeType": "drive_folder",
  "resourcePublicId": "<folder-public-id>",
  "allowedActions": ["drive.file.view", "drive.file.download", "data.pipeline.view"],
  "conditions": {
    "expiresAt": "2026-06-30T23:59:59Z",
    "requiresStepUp": false,
    "resourceClassifications": ["public", "internal"]
  }
}
```

Decision order:

```text
1. tenant / resource ownership validation
2. user / tenant membership / deactivation validation
3. direct or group allow source lookup
4. OpenFGA check for resource relation
5. principal / resource boundary check
6. condition check
7. high-risk operation step-up check
8. audit / effective permission explanation
```

Phase 14D: Tenant admin / break-glass narrowing

Status: Implemented v1。通常 Drive user API の `tenant_admin` resource bypass を縮小し、tenant admin は通常 API では OpenFGA / binding に従う。管理 API は metadata view と content access を分離し、metadata view は audit を残して許可、content access session 開始と raw content download は step-up / break-glass session / reason / audit を要求する。

- Support access は `operation_scope` を保存・返却し、start 時に step-up を要求する。start / end audit には対象 tenant、理由、開始終了時刻、impersonated user、操作範囲を残す。
- Dataset work table export の create / download は対象 work table の `can_export` と step-up を要求する。Tenant data export download は既存 step-up に加えて download audit を残す。
- Smoke では tenant admin が通常 Drive API で未共有 file content を読めないこと、admin metadata は読めること、admin content / break-glass session は step-up なしで拒否されることを確認する。

Phase 14E: Explanation / governance integration

Status: Implemented v1。Effective permission response に action catalog / boundary / condition decision を追加し、Access review は boundary violation、condition missing、overbroad grant、break-glass usage の focus と summary を返す。

- Effective permission response に boundary / condition decision を追加する。

追加 field:

```text
matchedActionCatalogItem
boundaryDecision: allowed / denied / not_applicable
boundaryPublicId
conditionDecisions[]
deniedBy: boundary / condition / openfga / tenant / deactivated_user / step_up
```

- Access review に boundary violation、overbroad grant、condition missing、break-glass usage を追加する。
- Sensitive permission report は catalog の `sensitivity` を使って対象 action を決める。
- UI は effective permission detail に allow source と denial source を分けて表示する。
- Effective permission check は runtime condition 不一致を `deniedBy: "condition"` / `reason: "condition_denied"` として返し、評価した condition decision を `conditionDecisions[]` に含める。

### 実装判断

- AWS IAM の JSON policy、wildcard action、`NotAction`、汎用 `Deny` は v1 では採用しない。
- Google Cloud IAM の Principal Access Boundary / Deny Policy の考え方は参考にするが、HaoHao では structured boundary と condition に限定する。
- OpenFGA は source of truth にしない。DB に保存した binding / boundary / condition から必要 tuple だけを派生させる。
- Zitadel role claim は coarse role と sync input に限定する。resource-level decision は HaoHao / OpenFGA で行う。
- Role archive はこれまで通り role-owned materialized binding だけを revoke し、boundary は別 lifecycle とする。

### 完了条件

- Action catalog が Drive / Data / Pipeline の UI / API / governance / effective permissions で同じ意味を持つ。
- IAM role / IAM group binding に条件を付けられる。
- `expiresAt` は既存互換を維持しつつ condition として説明される。
- Contractor / external group に boundary を付け、許可済み resource / action 以外が deny される。
- `can_export` / `share` / `delete` / `manage_permissions` など high-risk action は sensitivity と step-up requirement を catalog から説明できる。
- Resource classification / tag 条件で Drive / Dataset access を制限できる。
- Tenant admin の content access は break-glass として通常 permission と区別される。
- Effective permissions が allow source と boundary / condition / step-up による deny reason を説明できる。
- Access review が overbroad grant と missing boundary を検出できる。

### 動作確認

Unit:

```shell
GOCACHE=/tmp/haohao-go-build go test ./backend/internal/service ./backend/internal/api
```

OpenFGA:

```shell
make test-openfga-model
make smoke-openfga
```

Frontend:

```shell
npm --prefix frontend run build
```

Smoke:

```shell
make smoke-iam-business-zitadel
```

追加 scenario:

- Implemented smoke: 外部協力会社 group に boundary を付け、指定 Drive file / Dataset / Pipeline 以外は deny になる。
- Implemented smoke: Drive tag 条件に一致する file は許可され、tag 不一致になると condition deny になる。
- Implemented smoke: `allowedClientIpCidrs` 外から同じ API を叩くと condition deny になる。
- Implemented smoke: `allowedTriggerKinds` 外の manual pipeline run が condition deny になる。
- Implemented smoke: tenant admin が通常 user API で content access できず、break-glass API では理由 / step-up / audit 付きで access できる。
- Implemented unit/API: `can_export` grant を持つ user が step-up なしで export すると `step_up_required` になり、step-up 後に export authorization が条件評価へ進む。
- Implemented effective permission: condition 不一致は `deniedBy: "condition"` と runtime `conditionDecisions[]` で説明される。

Phase 14F: Access review remediation workflow

Status: Implemented v1。Access review item の fingerprint は保存済み decision ではなく、現在の `AccessReviewReport` から毎回再検索して検証する。未一致の remediation request は 404 とする。

- `GET/POST /api/v1/iam/tenants/{tenantSlug}/governance/access-review/remediations/{fingerprint}` を追加した。
- 自動適用は安全側に限定する。IAM group binding の `requiresStepUp` 追加、direct user grant から明示 target IAM group への同等 binding 作成、local unused IAM group の archive、manual follow-up 後の `remediated` decision 保存だけを扱う。
- `create_group_binding` は user の group membership 追加と original grant revoke を行わない。`revokeOriginal=true` は v1 では `not_supported`。
- Direct data grant / direct Drive share / tenant admin direct grant の missing condition は自動変更せず、IAM group binding へ移す intent を返す。
- Boundary violation は boundary を更新せず、既存 boundary API に渡せる principal / scope / resource / allowed actions の候補だけを返す。
- Break-glass usage は自動修復せず、手動 follow-up と decision 保存を主導線にする。

### 2026-05-27 Phase 14 IAM UI 実装 / 検証

Phase 14 の action catalog、conditional policy、access boundary、governance を IAM ページ配下で操作できる UI を追加した。IAM / 認証・認可周りの管理導線は今後 `/iam` に集約する。

実装済み UI:

- `/iam/action-catalog`: tenant action catalog を表示し、domain / sensitivity / condition requirement を確認できる。
- `/iam/boundaries`: access boundary の一覧、作成、編集、revoke。principal は user / IAM group、scope は Drive / Data / Pipeline resource、conditions は structured form と JSON editor の両方に対応する。
- `/iam/governance/access-review`: sensitive permission、boundary violation、overbroad grant、remediation、attestation を確認する。
- `/iam/data-access`: 既存 Data Access permission 操作を IAM 配下に移動した wrapper。
- `/iam/drive-policy`: Drive authorization / break-glass / content access policy を IAM 配下に移動した wrapper。
- `/iam/support-access`: support access operation scope を IAM 配下に移動した wrapper。
- `/iam/machine-clients`: Machine Clients を IAM 配下に移動し、旧 `/machine-clients*` は新 route に redirect する。

API / route 集約:

- Phase 14 UI は tenant IAM API として `/api/v1/iam/tenants/{tenantSlug}/...` を使う。
- 旧 tenant-admin IAM 系 route の `/tenant-admin/{tenantSlug}/drive-policy`、`/support`、`/data-access`、`/access-review` は、それぞれ `/iam/drive-policy`、`/iam/support-access`、`/iam/data-access`、`/iam/governance/access-review` に redirect する。
- Machine Clients API は `/api/v1/iam/machine-clients` を使い、`machine_client_admin` に加えて `platform_system_superadmin` / `platform_system_admin` でも管理できる。

今回の不具合修正:

- Access Boundaries の保存ボタンで `Maximum recursive updates exceeded` が発生し POST / PATCH されない問題を修正した。`IamPolicyConditionsEditor` は同値の `update:modelValue` を再 emit しない。
- Access Boundaries の revoke は native `window.confirm()` をやめ、アプリ内 confirm dialog に統一した。cancel は無変更、confirm は DELETE 後に list refresh する。
- 旧 tenant-admin Data Access URL が IAM route に寄らず旧 path のまま表示されるケースを、router guard の明示 redirect で修正した。
- superadmin session で `/iam/machine-clients` が 403 になる問題を、Machine Clients 管理権限の platform admin 許可で修正した。

実行済み確認:

- `GOCACHE=/tmp/haohao-go-build go test ./backend/internal/api ./backend/internal/service`
- `npm --prefix frontend run build`
- `make smoke-iam-business-zitadel`
- agent-browser:
  - Access Boundary の作成、JSON conditions の invalid / valid 適用、PATCH、modal cancel、modal confirm revoke、DELETE 後の list refresh。
  - `/machine-clients` から `/iam/machine-clients` への redirect と `GET /api/v1/iam/machine-clients` 200。
  - Action Catalog、Access Review、Drive Policy、Data Access の IAM route 表示と、Phase 14 IAM API path。

## PR 分割案

大きすぎる PR は避け、次の単位で分ける。

| PR | 内容 | Runtime enforcement |
| --- | --- | --- |
| 1 | Phase 0-1: role taxonomy と migration | なし |
| 2 | Phase 2: platform / tenant guard helper と一部 guard 移行 | あり |
| 3 | Phase 3: IAM group registry CRUD | なし |
| 4 | Phase 4: tenant role group binding | あり |
| 5 | Phase 5: Drive / Dataset resource binding + OpenFGA sync | あり |
| 6 | Phase 6: effective permission API / UI | 説明機能 |
| 7 | Phase 7: SCIM Groups | あり |
| 8 | Phase 8: governance | あり |
| 9 | Phase 9: External identity mapping foundation | あり |
| 10 | Phase 10: External group / role sync + drift / repair | あり |
| 11 | Phase 11: Zitadel step-up / MFA enforcement | あり |
| 12 | Phase 12: clean baseline / legacy removal / bootstrap | あり |
| 13 | IAM admin UI: dashboard / groups / permissions | UI 操作 |
| 14 | Phase 14: action catalog / boundary / conditional policy | あり |

## 最小リリーススコープ

最初に product として価値が出る最小セットは Phase 1-4 である。

含める:

- Platform / tenant role taxonomy
- Platform / tenant guard 分離
- `iam_groups`
- `iam_group_members`
- `iam_group_owners`
- `iam_group_bindings`
- Tenant role binding
- Effective permission の API 最小版

含めない:

- Nested group
- Full explicit deny
- Full approval workflow
- Public self-join
- Full SCIM Groups
- Existing Drive group / Dataset permission group の即時統合
- Existing group table の削除

## 実装時の注意

- `global tenant_admin` はすぐ削除しない。
- `tenant_admin` の tenant-local 意味を壊さない。
- Platform admin と resource data access を混同しない。
- Tenant admin bypass は既存挙動を確認してから縮小する。
- Group membership change は session / permission cache invalidation と連動する。
- OpenFGA tuple write に成功するまで resource permission は有効扱いにしない。
- OpenFGA model を変更したら `openfga/drive.fga.yaml` の model test を増やす。
- IAM admin UI は Phase 12 後に dashboard / groups / permissions の初期実装まで進んだ。今後は effective permission explanation、external sync / drift / repair、access review と統合する。
- Audit は Phase 3 から必ず入れる。

## 総合確認

各 Phase の最後に最低限実行する。

```shell
make sqlc
make gen
GOCACHE=/tmp/haohao-go-build go test ./backend/internal/service ./backend/internal/api
npm --prefix frontend run build
```

OpenFGA を触った Phase では追加する。

```shell
make test-openfga-model
make smoke-openfga
scripts/smoke-iam-group-drive-bindings.sh
scripts/smoke-iam-group-data-access-bindings.sh
```

Tenant admin / account admin surface を触った Phase では追加する。

```shell
make smoke-tenant-admin
make smoke-common-services
```

## シナリオテスト / ユースケーステスト

IAM 周りの検証は、まず API に直接 request して実業務に近い multi-tenant / 部署別権限フローを固定する。その後、同じシナリオを UI からも繰り返し実行できるようにする。

### 実行入口と診断

標準実行:

```shell
make smoke-iam-business-zitadel
```

この target は、前回失敗や手動中断で残った test tenant / group / user / resource を先に cleanup-only で片付けてから、本シナリオを実行する。最後にも cleanup を行うため、UI 実装後も同じ業務シナリオを繰り返し実行できる。

前提:

- `scripts/setup-dev-env.sh` が完了している。
- backend は `AUTH_MODE=zitadel` で起動している。
- `haohao.local` と `zitadel.haohao.local` が解決できる。
- Playwright / agent browser が利用できる。
- OpenFGA が `OPENFGA_API_URL` で疎通できる。

preflight:

- browser executable が存在する。
- `http://haohao.local/healthz` が通る。
- backend `readyz` が通る。
- `/api/v1/auth/settings` の mode が `zitadel`。
- Zitadel discovery endpoint が通る。
- OpenFGA health endpoint が通る。

失敗時の診断:

- diagnostics directory は `.dev/diagnostics/iam-scenario/<runId>/`。
- login 失敗時は screenshot、HTML、現在 URL、console log、Playwright trace、cookie metadata を保存する。
- API / authorization 失敗時は request context、API error、backend log tail、frontend log tail、Docker compose ps/logs、Zitadel ps/logs を保存する。
- Cookie 値と password は保存しない。

手動 cleanup:

```shell
HAOHAO_IAM_SCENARIO_CLEANUP_ONLY=1 node scripts/smoke-iam-business-scenarios-zitadel.mjs
```

直近の確認結果:

- 2026-05-24 に `make smoke-iam-business-zitadel` を再実行した。
- cleanup-only、preflight、本シナリオ、final cleanup が完了した。
- 出力は `iam business scenarios ok` と `cleanup complete`。
- この再実行では、ログイン失敗、Docker log 取得失敗、cleanup 失敗の blocker は発生していない。

過去のつまずきと現在の対策:

- backend が古い `.env` のまま `AUTH_MODE=local` で動いていた問題は、setup script の auth settings sanity check と管理下 backend restart で検出する。
- Zitadel login 失敗で原因が追えなかった問題は、screenshot / HTML / trace / console log を保存して調査できるようにする。
- Docker / Zitadel log をすぐ読めなかった問題は、Makefile の log targets と scenario diagnostics で補う。
- cross-tenant hidden resource は 403 または 404 のどちらも許容し、list に混ざらないことを主 assertion にする。
- pipeline run には pipeline `can_run` だけでなく data scope / work table 作成権限も必要なため、scenario では必要な Data Access binding を明示的に付与する。

### 前提

- `AUTH_MODE=zitadel`
- ユーザー作成は Zitadel 側に作成し、HaoHao へ同期されたユーザーでログインする。
- API 検証は cookie session + CSRF token で行う。
- tenant slug は API 的には小文字推奨なので、表示名を `TEST_A`、slug を `test-a` のようにする。

### テストデータ

Tenant:

- `test-a` / `TEST_A`
- `test-b` / `TEST_B`
- `test-c` / `TEST_C`

各 tenant の部署 group:

- `org.sales` / 営業部
- `org.admin` / 管理部
- `org.engineering` / 開発部
- `org.onboarding` / 導入部

各 tenant のユーザー:

- tenant admin: 1人
- 各部署: 3人
- 部署横断ユーザー: 1人
  例: 営業部 + 導入部に所属する担当者
- 非所属ユーザー: 1人
  権限 deny 確認用

### 改善後のシナリオ

1. superadmin で tenant を3つ作成する。

   `POST /api/v1/admin/tenants`

   期待:

   - superadmin では3 tenant すべて作成・取得できる。
   - tenant admin では他 tenant の作成・更新ができない。

2. superadmin で各 tenant に tenant admin を追加する。

   `POST /api/v1/admin/tenants/{tenantSlug}/memberships`

   期待:

   - `test-a-admin` は `test-a` を active tenant にできる。
   - `test-a-admin` は `test-b` / `test-c` を active tenant にできない。
   - `GET /api/v1/tenants` に自 tenant 以外が出ない。

3. tenant admin で部署 group を作成する。

   `POST /api/v1/iam/tenants/{tenantSlug}/groups`

   期待:

   - `test-a-admin` は `test-a` の group を作れる。
   - `test-a-admin` が `/admin/tenants/test-b/...` に触ると 403。
   - group source は `local` または正規の source で、旧 source に依存しない。

4. tenant admin で部署 group に一般ユーザーを追加する。

   `POST /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/members`

   期待:

   - member 追加後、effective permissions に group 由来が出る。
   - member 削除後、該当 resource access が deny になる。
   - 複数 group 所属ユーザーは権限が union される。

5. 各部署ユーザーで CSV を Drive にアップロードする。

   `POST /api/v1/drive/files`

   作る CSV 例:

   - 営業部: `customer_leads.csv`
   - 管理部: `billing_export.csv`
   - 開発部: `incident_metrics.csv`
   - 導入部: `onboarding_tasks.csv`

   期待:

   - uploader は自分の file を読める。
   - 同 tenant の無関係ユーザーは binding なしでは読めない。
   - 他 tenant ユーザーは file public id を知っていても読めない。

6. Drive file を部署 group に共有する。

   `POST /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/drive-bindings`

   現実的なパターン:

   - 営業部 upload の `customer_leads.csv`
     - 営業部: `editor`
     - 管理部: `viewer`
     - 導入部: `viewer`
     - 開発部: 権限なし
   - 管理部 upload の `billing_export.csv`
     - 管理部: `editor`
     - 営業部: `viewer`
     - 開発部 / 導入部: 権限なし
   - 開発部 upload の `incident_metrics.csv`
     - 開発部: `editor`
     - 導入部: `viewer`
     - 営業部 / 管理部: 権限なし

   期待:

   - viewer は content GET 可、更新系は不可。
   - editor は編集系 API が通る。
   - 権限なし部署は 403。
   - group member を外すと即 403。
   - binding を削除すると group 全員が 403。

7. CSV を dataset / pipeline に接続する。

   Pipeline は業務っぽく以下にする:

   - 営業 leads CSV -> 正規化 pipeline
   - 管理 billing CSV -> 請求チェック pipeline
   - 導入 tasks CSV -> 導入進捗 pipeline

   API:

   - `POST /api/v1/data-pipelines`
   - `POST /api/v1/data-pipeline-versions/{versionPublicId}/publish`
   - `POST /api/v1/data-pipeline-versions/{versionPublicId}/runs`
   - Data Access binding は `POST /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/data-access-bindings`

   権限パターン:

   - 営業部: pipeline `can_view`
   - 導入部: pipeline `can_run`
   - 管理部: dataset `can_view`
   - 開発部: 権限なし

   期待:

   - `can_view` は pipeline detail/list は見えるが run はできない。
   - `can_run` は run 作成できる。
   - 権限なしは list/detail/run すべて deny。
   - tenant admin は自 tenant の pipeline/dataset を見られる。
   - 他 tenant の pipeline/dataset は tenant admin でも見られない。

8. tenant isolation を明示的に攻撃シナリオとして確認する。

   これは最重要。

   確認パターン:

   - `test-a` user が `test-b` の file public id を直接 GET
   - `test-a` user が active tenant を `test-b` に変更
   - `test-a-admin` が `/api/v1/admin/tenants/test-b/...` を叩く
   - `test-a` の group binding に `test-b` resource public id を指定
   - `test-a` の pipeline API で `test-b` pipeline public id を指定

   期待:

   - すべて 403 または 404。
   - list API に他 tenant の item が混ざらない。
   - public id を知っていても横断アクセス不可。

9. tenant admin の権限を確認する。

   期待:

   - 自 tenant の user / group / binding / Drive / dataset / pipeline を管理できる。
   - 自 tenant の Drive file は tenant admin bypass または管理 API で確認できる。
   - 他 tenant の tenant admin API は 403。
   - 他 tenant の Drive / dataset / pipeline は 403 または 404。

10. superadmin の権限を確認する。

    期待:

    - 3 tenant すべての tenant detail を取得できる。
    - 各 tenant の group / membership / binding を管理できる。
    - 各 tenant の Drive / dataset / pipeline に管理者としてアクセスできる。
    - ただし active tenant を切り替える必要がある API では、明示的に tenant switch してから操作する。

### 追加の複雑シナリオ

現実の業務では、部署単位の静的な共有だけでは足りない。兼務、異動、期限付き協力、監査、例外運用、誤設定が同時に起きる前提で検証する。

11. 兼務ユーザーの権限 union を確認する。

    例:

    - `test-a-sales-onboarding-01@example.com` を 営業部 + 導入部 に所属させる。
    - 営業部には `customer_leads.csv` の `editor` を付与する。
    - 導入部には `onboarding_tasks.csv` の `viewer` と `onboarding-progress` pipeline の `can_run` を付与する。
    - 管理部だけに `billing_export.csv` の `viewer` を付与する。

    期待:

    - 兼務ユーザーは営業部由来で `customer_leads.csv` を編集できる。
    - 兼務ユーザーは導入部由来で `onboarding_tasks.csv` を閲覧でき、`onboarding-progress` pipeline を実行できる。
    - 兼務ユーザーは管理部に属していないため `billing_export.csv` を閲覧できない。
    - effective permissions に複数 group 由来の許可が別々に説明される。

12. 人事異動による権限変更を確認する。

    例:

    - `test-a-user-transfer-01@example.com` を営業部から開発部へ異動させる。
    - 異動前は営業部 group に所属し、営業 lead dataset と営業 pipeline を閲覧できる。
    - 異動処理として営業部 group から削除し、開発部 group に追加する。

    期待:

    - 営業部 group 削除直後、営業 lead dataset / Drive file / pipeline は 403 になる。
    - 開発部 group 追加後、開発部の incident dataset / Drive file / pipeline は許可される。
    - session を refresh しなくても runtime authorization は最新 group membership を参照する。
    - list API からも旧部署の file / pipeline が消える。

13. 期限付きプロジェクト参加を確認する。

    例:

    - `project.q4-migration` group を作成する。
    - 営業部、開発部、導入部から各1人を `expiresAt` 付きで追加する。
    - group に migration folder の `viewer`、migration pipeline の `can_run` を付与する。

    期待:

    - 有効期限前は Drive folder / child file / pipeline run が許可される。
    - 有効期限後は同じ API が 403 になる。
    - effective permissions は期限切れの membership / binding を allowed として扱わない。
    - 期限切れ member を再追加するとアクセスが復活する。

14. 外部協力会社ユーザーの最小権限を確認する。

    例:

    - `test-a-contractor-01@example.com` を `tenant_contractor` として追加する。
    - `external.partner.import-reviewers` group に所属させる。
    - 導入部が upload した `partner_import_errors.csv` のみ `viewer` を付与する。
    - pipeline は `can_view` のみ付与し、`can_run` は付与しない。

    期待:

    - contractor は指定 file だけ閲覧できる。
    - contractor は同じ folder の別 file を見られない。
    - contractor は pipeline detail は見られるが run はできない。
    - contractor は tenant admin API、IAM group API、他部署 file list にアクセスできない。

15. 直属部署 + 横断プロジェクト + 個別 user share の優先関係を確認する。

    例:

    - 開発部 group に folder `incident-root` の `viewer` を付与する。
    - `project.incident-response` group に folder `incident-root` の `editor` を付与する。
    - 特定 user に file `incident-postmortem.csv` の direct `viewer` を付与する。

    期待:

    - 開発部だけの user は folder 配下を閲覧できるが編集できない。
    - project group user は同じ folder 配下を編集できる。
    - direct viewer だけの user は対象 file だけ閲覧でき、folder list では余計な sibling file が見えない。
    - effective permissions は group binding と direct share の両方を説明できる。

16. folder 継承と file 個別 binding の組み合わせを確認する。

    例:

    - 管理部 group に `finance-root` folder の `viewer` を付与する。
    - `finance-root/private-payroll.csv` は管理部内の給与担当 project group にだけ `viewer` を付与する。
    - `finance-root/monthly-summary.csv` は管理部 group の folder 継承で見せる。

    期待:

    - 管理部 user は `monthly-summary.csv` を閲覧できる。
    - 管理部 user でも給与担当 group にいない user は `private-payroll.csv` を閲覧できない。
    - 給与担当 group user は `private-payroll.csv` を閲覧できる。
    - list / search / content GET のすべてで同じ判定になる。

17. Data Access の action 差を確認する。

    例:

    - 営業部 group に customer dataset の `can_view` を付与する。
    - 管理部 group に同じ dataset の `can_query` を付与する。
    - `export.approvers` group に同じ dataset の `can_export` を付与する。

    期待:

    - `can_view` user は metadata / preview は見えるが query / export はできない。
    - `can_query` user は query はできるが export はできない。
    - `can_export` grant 作成や export 実行は step-up が必要な high-risk operation として扱われる。
    - `can_export` を revoke すると export だけ 403 になる。

18. Pipeline の閲覧・実行・管理権限差を確認する。

    例:

    - 営業部 group に `lead-normalize` pipeline の `can_view` を付与する。
    - 導入部 group に同 pipeline の `can_run` を付与する。
    - `pipeline.owners` group に `can_manage` を付与する。

    期待:

    - `can_view` user は detail / version を見られるが run / publish / schedule change はできない。
    - `can_run` user は manual run は作れるが permission / schedule / publish は変更できない。
    - `can_manage` user は permission / schedule / publish を管理できる。
    - 権限のない user は list にも detail にも出ない。

19. Tenant admin の break-glass / 管理閲覧を確認する。

    例:

    - 一般 user が機密 file を upload し、誰にも共有しない。
    - tenant admin が通常 user API と tenant admin 管理 API の両方で確認する。
    - 必要なら content access session を開始して metadata / content を確認する。

    期待:

    - tenant admin は自 tenant 内の管理対象として file metadata を確認できる。
    - content を読む操作が break-glass 扱いなら、理由・step-up・audit が必要になる。
    - tenant admin でも他 tenant の file は break-glass できない。
    - break-glass session 終了後、通常 user と同じ resource permission に戻る。

20. superadmin の support access と tenant 境界を確認する。

    例:

    - superadmin が `test-a` の support access を開始する。
    - `test-a` の Drive / dataset / pipeline を確認する。
    - support access を終了してから `test-b` を確認する。

    期待:

    - support access 中は対象 tenant が明示される。
    - support access 中でも request path / active tenant と異なる tenant resource は拒否される。
    - support access 終了後は対象 tenant の user-level API としての閲覧はできない。
    - audit に superadmin、対象 tenant、理由、開始・終了時刻が残る。

21. Zitadel / SCIM group sync と手動変更の競合を確認する。

    例:

    - `source=zitadel` または `source=scim` の group を import する。
    - sync で member を追加する。
    - HaoHao の通常 IAM group API から同 group の member を直接削除しようとする。
    - IdP 側で member を削除し、sync を再実行する。

    期待:

    - external source group の手動 member 変更は拒否される。
    - IdP 側の削除は HaoHao に反映される。
    - 削除後、Drive / Dataset / Pipeline 権限は deny になる。
    - drift / repair API が差分を説明できる。

22. 誤設定による cross-tenant binding を確認する。

    例:

    - `test-a` の tenant admin が `test-b` の resource public id を `test-a` group の binding に指定する。
    - `test-a` の group member がその resource へアクセスする。
    - superadmin が意図的に tenant path と resource tenant が一致しない request を投げる。

    期待:

    - binding 作成時に tenant mismatch として 400 / 404 / 403 のいずれかで拒否される。
    - 万一 binding row が作られても runtime authorization は cross-tenant access を拒否する。
    - list / search / effective permissions に他 tenant resource が出ない。

23. 共有リンクと IAM group binding の分離を確認する。

    例:

    - 営業部 file に IAM group viewer binding を付与する。
    - 同じ file に share link を作成する。
    - IAM group binding を削除する。
    - share link を revoke する。

    期待:

    - IAM group binding 削除は group member の authenticated access だけを消す。
    - share link は別 principal として維持される。
    - share link revoke 後は link 経由 access も拒否される。
    - Drive resource share の group subject が旧 API として復活していない。

24. Search / RAG / list API の permission filtering を確認する。

    例:

    - 各部署 file に部署名と機密 keyword を含める。
    - 営業部 user で検索し、営業部と共有済み file だけ出るか確認する。
    - 開発部 user で同じ keyword を検索する。
    - RAG query で citation に権限外 file が混ざらないか確認する。

    期待:

    - list / search / RAG citation で権限外 file が返らない。
    - snippet に権限外 file の本文が混ざらない。
    - tenant admin / superadmin の管理閲覧では audit / support context が区別される。

25. Deprovision / 退職処理を確認する。

    例:

    - `test-a-sales-03@example.com` を複数 group に所属させ、Drive / Dataset / Pipeline 権限を持たせる。
    - tenant membership を inactive にする、または Zitadel user を deactivate して sync する。
    - 既存 session が残っている状態で API を叩く。

    期待:

    - inactive user は session refresh 後だけでなく runtime check でも拒否される。
    - group membership が残っていても tenant membership inactive なら access できない。
    - deactivated user は active tenant を選択できない。
    - audit / effective permissions は deprovision による deny 理由を説明できる。

26. 権限変更直後の race / cache invalidation を確認する。

    例:

    - user が file content を連続 GET している間に group member から削除する。
    - pipeline run 作成直前に `can_run` binding を revoke する。
    - dataset export 作成直前に `can_export` binding を revoke する。

    期待:

    - revoke 後の新規 request は deny になる。
    - 既に開始済みの long-running job は設計通り cancel / continue のどちらかに統一される。
    - permission cache がある場合も revoke が TTL 依存で長時間残らない。

27. 大量 group / 大量 member の実用性を確認する。

    例:

    - 1 tenant に 50 group、各 group に 100 member を作成する。
    - 1 user を 20 group に所属させる。
    - 1 file / dataset / pipeline に複数 group binding を付与する。

    期待:

    - list / effective permissions / authorization check が実用的な時間で返る。
    - duplicate binding / duplicate member 作成が idempotent または conflict として扱われる。
    - OpenFGA tuple sync / repair が timeout しない。

28. 繰り返し実行のための cleanup を行う。

    API と UI の両方で同じシナリオを何度も実行できるように、テストデータを最後に片付ける。cleanup は原則として作成順の逆順で行い、tenant を消す前に resource binding / membership / external identity mapping を削除または deactivate する。

    対象:

    - test 用 share link / invitation / direct share
    - IAM group Drive binding
    - IAM group Data Access binding
    - IAM group tenant role binding
    - IAM group member / owner
    - IAM group
    - Data pipeline run / schedule / version / pipeline
    - Dataset / work table / source file object
    - Drive file / folder / workspace
    - tenant membership
    - Zitadel / SCIM identity mapping
    - Zitadel user / local test user
    - tenant `test-a` / `test-b` / `test-c`

    期待:

    - cleanup 後、`GET /api/v1/admin/tenants` に `test-a` / `test-b` / `test-c` が残らない、または inactive として明示される。
    - cleanup 後、`GET /api/v1/tenants` に test tenant が残らない。
    - cleanup 後、test user は login できない、または tenant を選択できない。
    - cleanup 後、test user の既存 session で Drive / Dataset / Pipeline API を叩いても 401 / 403 / 404 になる。
    - cleanup 後、OpenFGA drift / repair check で test resource 由来の stale tuple が残らない。
    - cleanup 後、同じ tenant slug / email / group name / file name でシナリオを再実行できる。
    - cleanup 自体は idempotent にし、途中で失敗した後に再実行しても安全に終わる。

    削除できない履歴:

    - audit event
    - completed job history
    - immutable security log

    これらは削除対象にしない。再実行時に検索や assertion が衝突しないよう、test run id を付けて区別する。

### 合格条件

- group binding だけで Drive / Dataset / Pipeline 権限が通る。
- user direct grant なしで group 由来の許可が説明できる。
- group member 削除で deny になる。
- binding 削除で deny になる。
- tenant 間の横断参照が一切できない。
- tenant admin は自 tenant だけ強い。
- superadmin は全 tenant を管理できる。
- `AUTH_MODE=zitadel` の実ログイン session で通る。
- 兼務 user は複数 group の権限 union が効くが、未所属 group の権限は得ない。
- 異動 / 退職 / deprovision 後、旧 group 由来の権限が残らない。
- 期限付き membership / binding は期限後に deny になる。
- external source group は IdP / SCIM sync が source of truth になり、HaoHao 側の通常 API で直接改変できない。
- folder 継承、file 個別 binding、direct share、share link、IAM group binding が混線しない。
- Search / RAG / list API が permission filtering を破らない。
- cross-tenant binding や tenant mismatch request が作成時または runtime で拒否される。
- high-risk operation は Zitadel step-up と audit を要求する。
- cleanup 後に test tenant / user / group / resource が通常 API から見えず、同じシナリオを再実行できる。

最終リリース前は、少なくとも次を手動確認する。

- Platform admin が tenant を作成できる。
- Tenant admin が自 tenant の group / member / binding を管理できる。
- Tenant admin が別 tenant の group を管理できない。
- Group binding で tenant role が有効になる。
- Group から member を外すと tenant role が消える。
- Group binding で Drive file / Dataset permission が有効になる。
- Group から member を外すと OpenFGA check が拒否になる。
- Effective permission に direct / group / OpenFGA の由来が出る。
- Deprecated `global tenant_admin` fallback が残っていないことを確認できる。
- Zitadel org と HaoHao tenant の mapping が説明できる。
- Zitadel group member change が HaoHao IAM group member に反映される。
- Zitadel role assignment が HaoHao platform / tenant role に反映される。
- Zitadel-HaoHao drift を検出し、repair で解消できる。
- superadmin bootstrap が動作し、superadmin 不在を検出できる。
- sensitive API が Zitadel MFA / step-up なしで拒否される。

## GUI 対応状況

2026-05-28 時点のコード調査では、IAM 周りの API 実装は **全て GUI 対応済みではない**。

現状 GUI で実用対応されているのは、主に tenant scope の IAM group / role / binding / effective permission / access review である。

Platform admin IAM group API、SCIM `/Groups`、Zitadel identity mapping / sync、Data Access OpenFGA drift repair、join request の本人申請・取消、member expiry 更新、direct / sensitive / unused の個別 report 画面は未対応または一部対応である。

判定では、generated client に関数が存在するだけでは GUI 対応とは見なさない。実際の view、frontend API wrapper、または画面からの呼び出しがあるものを GUI 対応として扱う。

| 計画 / API 領域 | GUI 対応 | コード上の根拠 | 不足 |
| --- | --- | --- | --- |
| Phase 3 tenant IAM group CRUD | 一部対応 | `/iam/groups`、`/iam/groups/new`、`/iam/groups/:groupPublicId` があり、`list/create/get/archiveTenantIAMGroup` を使う。`frontend/src/router/index.ts`、`frontend/src/api/iam.ts`、`frontend/src/views/IamGroupsListView.vue`、`frontend/src/views/IamGroupCreateView.vue`、`frontend/src/views/IamGroupDetailView.vue` | `PATCH /groups/{groupPublicId}` の更新画面は見当たらない。 |
| Phase 3 tenant group members / owners | 対応 | group detail 画面で member / owner の add / remove を行う。`frontend/src/views/IamGroupDetailView.vue`、`frontend/src/api/iam.ts` | `PATCH /members/{userPublicId}` の expiry 更新は未使用。 |
| Phase 3 platform IAM group CRUD / members / owners | 未対応 | backend には `/api/v1/admin/iam/groups...` がある。`backend/internal/api/iam_groups.go`。frontend では platform IAM group 関数は generated client にあるだけで、通常 wrapper / view から使われていない。 | platform group 管理 GUI がない。 |
| Phase 4 tenant role binding | 対応 | permission attach 画面で `replaceTenantIamGroupTenantRoleBindings` を使い、detail 画面で binding を削除する。`frontend/src/views/IamGroupPermissionAttachView.vue`、`frontend/src/views/IamGroupDetailView.vue`、`frontend/src/api/iam.ts` | 既存 binding の期限 / 条件を編集する UI は見当たらない。 |
| Phase 4 platform group binding | 未対応 | backend には `/api/v1/admin/iam/groups/{groupPublicId}/bindings` がある。frontend wrapper は tenant binding 中心である。 | platform group に tenant role binding する GUI がない。 |
| Phase 5 tenant Drive binding | 対応 | permission attach 画面で Drive workspace / folder / file candidate を選び、`createTenantIamGroupDriveBindingItem` を呼ぶ。`frontend/src/views/IamGroupPermissionAttachView.vue`、`frontend/src/api/iam.ts` | 既存 binding の期限 / 条件を編集する UI は見当たらない。 |
| Phase 5 tenant Data Access binding | 対応 | permission attach 画面で dataset / work table / data pipeline / data scope candidate を選び、`createTenantIamGroupDataAccessBindingItem` を呼ぶ。`frontend/src/views/IamGroupPermissionAttachView.vue`、`frontend/src/api/iam.ts` | 既存 binding の期限 / 条件を編集する UI は見当たらない。 |
| Phase 5 platform Drive / Data Access binding | 未対応 | backend には `/api/v1/admin/iam/groups/{groupPublicId}/drive-bindings` と `/data-access-bindings` がある。frontend wrapper は tenant endpoints のみ使っている。 | platform group resource binding GUI がない。 |
| Phase 5 Drive OpenFGA drift / repair | 対応 | tenant admin drive operations から drift / repair を使う。`frontend/src/api/tenant-admin.ts`、`frontend/src/views/tenant-admin/TenantAdminTenantDriveOperationsView.vue` | IAM group 専用画面ではなく、Drive admin operations としての対応である。 |
| Phase 5 Data Access OpenFGA drift / repair | 未対応 | generated client には `getTenantAdminDataAccessOpenFgaDrift` / `repairTenantAdminDataAccessOpenFgaSync` があるが、frontend view / wrapper から使われていない。 | `/api/v1/iam/tenants/{tenantSlug}/data-access/openfga-sync/*` の GUI がない。 |
| Phase 6 effective permissions | 対応 | user detail で tenant effective permission と任意 check を表示する。`frontend/src/views/IamUserDetailView.vue`、`frontend/src/api/iam.ts` | platform endpoint wrapper はあるが、GUI は tenant user detail 中心である。 |
| Phase 7 SCIM `/Groups` | 未対応 | 計画書上は SCIM API 実装済みだが、frontend に SCIM group 管理画面はない。 | IdP / SCIM client 用 API であり、ブラウザ GUI 対象外に近い。 |
| Phase 7 SCIM group tenant allowlist / tenant policies | 未対応 | backend / generated client に `tenant-policies` はあるが、frontend から使われていない。 | SCIM group をどの tenant に binding 可能にするか管理する GUI がない。 |
| Phase 8 direct grants report | 未対応 | backend endpoint はある。`backend/internal/api/iam_governance.go`。frontend は access review 経由中心である。 | 個別 `/governance/direct-grants` 画面がない。 |
| Phase 8 sensitive permissions report | 一部対応 | access review が sensitive findings を横断表示する。`frontend/src/views/tenant-admin/TenantAdminTenantAccessReviewView.vue` | 個別 `/governance/sensitive-permissions` 画面がない。 |
| Phase 8 unused groups report | 一部対応 | access review が unused group findings を横断表示する。`frontend/src/views/tenant-admin/TenantAdminTenantAccessReviewView.vue` | 個別 `/governance/unused-groups` 画面がない。 |
| Phase 8 access review report / decision / attestation / remediation | 対応 | `/iam/governance/access-review` と tenant admin view があり、report / decision / attestation / remediation を使う。`frontend/src/router/index.ts`、`frontend/src/api/tenant-admin.ts`、`frontend/src/views/tenant-admin/TenantAdminTenantAccessReviewView.vue` | reminder 設定変更 UI は計画上も後続である。 |
| Phase 8 join request 本人申請 / 取消 | 未対応 | generated client に `createTenantIamGroupJoinRequest`、`cancelTenantIamGroupJoinRequest`、`listMyTenantIamGroupJoinRequests` はあるが、frontend view / wrapper から使われていない。 | tenant member が自分で申請 / 取消する GUI がない。 |
| Phase 8 join request 承認 / 却下 | 一部対応 | group detail は join requests tab と一覧取得を持つ。`frontend/src/views/IamGroupDetailView.vue`、`frontend/src/api/iam.ts` | approve / reject 関数が wrapper / 画面で未使用。 |
| Phase 8 reminder job / notification | 一部対応 | backend job と通知は実装済み。通知は既存 Notifications UI で確認できる。 | reminder 設定 GUI はない。 |
| Phase 9+ Zitadel identity mapping / sync / drift | 未対応 | backend / cmd に service wiring はあるが、frontend に専用画面はない。 | mapping / sync / drift / repair 操作 GUI がない。 |

## 参照元

- `./ACCOUNT_AUTHORIZATION_MODEL_PROPOSAL.md`
- `./IAM_GROUP_AUTHORIZATION_PROPOSAL.md`
- `./ACCOUNT_IAM_GUI_GAP_IMPLEMENTATION_PLAN.md`
- `./AUTH_AUTHZ_CURRENT_STATE.md`
- `./OPENFGA_IMPLEMENTATION_PLAN.md`
- `./TUTORIAL_OPENFGA_P6_REMAINING_TASKS.md`
- `../backend/internal/service/authz_service.go`
- `../openfga/drive.fga`
- Zitadel: `https://zitadel.com/docs/guides/manage/console/projects-overview`
- Zitadel: `https://zitadel.com/docs/guides/integrate/retrieve-user-roles`
- Zitadel: `https://zitadel.com/docs/apis/resources/mgmt/management-service-add-user-grant`
- Zitadel: `https://zitadel.com/docs/apis/resources/group_service/group-service-list-groups`
- Zitadel: `https://zitadel.com/docs/guides/manage/user/scim2`
- OpenFGA: `https://openfga.dev/docs/modeling/conditions`
- OpenFGA: `https://openfga.dev/docs/interacting/contextual-tuples`
- Google Cloud IAM: `https://docs.cloud.google.com/iam/docs/principal-access-boundary-policies`
- Google Cloud IAM: `https://docs.cloud.google.com/iam/docs/deny-overview`
