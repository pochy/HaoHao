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

GET    /api/v1/admin/tenants/{tenantSlug}/iam/groups
POST   /api/v1/admin/tenants/{tenantSlug}/iam/groups
GET    /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}
PATCH  /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}
DELETE /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}

GET    /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/members
POST   /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/members
DELETE /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/members/{userPublicId}

GET    /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/owners
POST   /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/owners
DELETE /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/owners/{userPublicId}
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

GET    /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/bindings
PUT    /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/bindings
DELETE /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/bindings/{bindingPublicId}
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

GET    /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/drive-bindings
POST   /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/drive-bindings
DELETE /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/drive-bindings/{bindingPublicId}

GET    /api/v1/admin/iam/groups/{groupPublicId}/data-access-bindings
POST   /api/v1/admin/iam/groups/{groupPublicId}/data-access-bindings
DELETE /api/v1/admin/iam/groups/{groupPublicId}/data-access-bindings/{bindingPublicId}

GET    /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/data-access-bindings
POST   /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/data-access-bindings
DELETE /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/data-access-bindings/{bindingPublicId}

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
scripts/smoke-iam-group-non-ui-remaining.sh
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
- `GET /api/v1/admin/tenants/{tenantSlug}/iam/governance/direct-grants`
- Direct tenant role、tenant role override、Drive user share、Data Access user grant の検出
- `kind` / `includeInactive` / `limit` による Direct grant report filter
- `GET /api/v1/admin/tenants/{tenantSlug}/iam/governance/sensitive-permissions`
- Sensitive permission preset:
  - tenant role: `tenant_admin`
  - Drive: `owner`, `editor`
  - Data Access: `can_export`, `can_manage_permissions`
  - Data Pipeline: `can_run`, `can_manage_permissions`
- `kind=all|tenant_role|drive_permission|data_access_permission`
- `principalType=all|user|group`
- `includeInactive` / `limit` による Sensitive permission report filter
- Group principal は group-level grant / binding として検出し、member 展開はしない
- `GET /api/v1/admin/tenants/{tenantSlug}/iam/governance/unused-groups`
- Tenant IAM group の unused reason:
  - `no_active_members`
  - `no_owners`
  - `no_bindings`
  - `no_effective_bindings`
  - `sync_error`
  - `stale`
- `reason` / `source` / `includeSystem` / `staleDays` / `limit` による Unused group report filter
- `GET /api/v1/admin/tenants/{tenantSlug}/iam/governance/access-review`
- Sensitive permission と Unused group findings を `reviewKind` / `priority` / `recommendation` 付きの review item に正規化
- `focus=all|sensitive_permissions|unused_groups`
- `includeSystem` / `staleDays` / `limit` による Access review report filter
- `iam_group_join_requests`
- `POST /api/v1/tenants/{tenantSlug}/iam/groups/{groupPublicId}/join-requests`
- `GET /api/v1/tenants/{tenantSlug}/iam/join-requests`
- `POST /api/v1/tenants/{tenantSlug}/iam/groups/{groupPublicId}/join-requests/{requestPublicId}/cancel`
- `GET /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/join-requests`
- `POST /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/join-requests/{requestPublicId}/approve`
- `POST /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/join-requests/{requestPublicId}/reject`
- Join request の `pending|approved|rejected|cancelled` status と audit event
- `iam_access_review_decisions`
- `iam_access_review_attestations`
- Access review item の `fingerprint`
- Access review item の `decisionStatus` / `decisionNote` / `nextReviewAt` / `decidedAt`
- `PUT /api/v1/admin/tenants/{tenantSlug}/iam/governance/access-review/decisions/{fingerprint}`
- `POST /api/v1/admin/tenants/{tenantSlug}/iam/governance/access-review/attestations`
- `GET /api/v1/admin/tenants/{tenantSlug}/iam/governance/access-review/attestations`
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

追加 smoke の候補:

```text
scripts/smoke-iam-governance.sh
```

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

Status: Planned。高リスク操作を Zitadel の認証強度で守る。

### 目的

HaoHao 独自 MFA を作らず、Zitadel の MFA / step-up / recent authentication を使って sensitive operation を保護する。

### 実装内容

- session に Zitadel auth strength 情報を保持する。
  - `acr`
  - `amr`
  - `auth_time`
  - `sid`
- step-up guard を追加する。
  - MFA 済みであること
  - recent authentication であること
  - `platform_system_superadmin` role を持つこと
- `step_up_required` error response を追加する。
  - required level
  - current level
  - reason
  - optional Zitadel authorization URL hint
- step-up 対象操作を固定する。
  - `platform_system_superadmin` 必須操作
  - tenant create / delete / archive
  - external identity mapping update
  - external role mapping update
  - Zitadel sync repair
  - OpenFGA repair
  - Data export / `can_export` grant
  - high-risk Drive legal / security export
  - access review attestation submit
- step-up 成功後は既存 session に fresh auth state を反映する。
- step-up required / passed / failed を audit に残す。

### 実装判断

- HaoHao DB に MFA secret は保存しない。
- Zitadel token / session claim に MFA / auth_time がない場合は sensitive operation を拒否する。
- local auth mode では test / dev 用に explicit override を許可するが、本番設定では無効にする。
- `platform_system_admin` と `platform_system_superadmin` は分ける。system admin では通せない操作を明確に残す。

### 完了条件

- MFA / step-up なし session では high-risk API が `step_up_required` で拒否される。
- Zitadel で MFA / step-up 済み session では同じ API が許可される。
- `platform_system_admin` では足りず、`platform_system_superadmin` が必要な操作を拒否できる。
- data export / tenant lifecycle / sync repair の対象 API に guard が入っている。
- audit で「誰が、どの認証強度で、どの sensitive 操作をしたか」を追跡できる。
- HaoHao 側に MFA 秘密情報が保存されていない。
- local auth mode の dev override が本番設定で有効にならない。

### 動作確認

```shell
GOCACHE=/tmp/haohao-go-build go test ./backend/internal/service ./backend/internal/api ./backend/internal/config ./backend/cmd/main
npm --prefix frontend run build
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

## UI 以外の完了定義

Phase 9-11 完了後、UI 以外の IAM group / account authorization modernization は完了とみなす。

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
- UI は Phase 3 では最小でよく、Phase 6 で explanation を足す。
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
```

Tenant admin / account admin surface を触った Phase では追加する。

```shell
make smoke-tenant-admin
make smoke-common-services
```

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

## 参照元

- `./ACCOUNT_AUTHORIZATION_MODEL_PROPOSAL.md`
- `./IAM_GROUP_AUTHORIZATION_PROPOSAL.md`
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
