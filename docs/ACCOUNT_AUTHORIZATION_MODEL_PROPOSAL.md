# Account Authorization Model Proposal

## 目的

HaoHao のアカウント、グループ、ロール、権限管理を、platform scope、tenant scope、resource scope に分けて整理する。

この文書は、グループだけではなく、HaoHao 自社ユーザー、テナントユーザー、システム管理者、テナント管理者、一般ユーザー、閲覧者、アルバイト・外部協力者のようなアカウント種別と権限境界を扱う。

目的は次の通り。

- HaoHao 自社の管理権限と tenant 内の管理権限を分離する。
- `tenant_admin` global role が platform admin 的に扱われる現状を、将来的に明確な platform role へ移行する。
- Zitadel、OpenFGA、HaoHao DB / service の責務境界を明確にする。
- 「誰がどの tenant / resource に対して何ができるか」を説明可能にする。
- アカウント種別を固定階層ではなく、scope ごとの role / group / permission の合成として扱う。

この文書は設計提案であり、DB migration、API、UI、OpenFGA model の変更は別タスクとして扱う。

## 基本方針

### 階層ツリーではなく scope 別の権限合成にする

ユーザーが提案した概念は次のような階層に見える。

```text
HaoHao
  - HaoHao Group
    - HaoHao User
  - Tenant
    - Tenant Group
      - Tenant User
```

権限上も次のような上下関係に見える。

```text
HaoHao system superadmin
  - HaoHao system admin
    - HaoHao User
      - HaoHao Viewer
      - HaoHao contractor
  - Tenant admin
    - Tenant User
      - Tenant Viewer
      - Tenant contractor
```

ただし、これを単純な継承ツリーとして実装しない。

理由:

- HaoHao 社員が特定 tenant では `tenant_admin` になることがある。
- HaoHao のアルバイトや外部協力者が、特定 dataset の品質チェックだけを担当することがある。
- Tenant Viewer が、特定 Drive folder だけ editor になることがある。
- Platform admin でも、本番データの閲覧は別承認にしたいことがある。
- 「上位 role は常に下位 role を含む」とすると、最小権限と監査説明が難しくなる。

そのため、HaoHao では次の 3 scope で権限を合成する。

```text
Platform scope
  HaoHao 全体、tenant 作成、platform 設定、system 運用を扱う。

Tenant scope
  特定 tenant の設定、member、invitation、tenant-local role を扱う。

Resource scope
  Drive file/folder/workspace、Dataset、Work Table、Data Pipeline など個別 resource を扱う。
```

### 設計要素を分離する

このモデルでは、次の 6 要素を混同しない。

| 要素 | 意味 | HaoHao での扱い |
| --- | --- | --- |
| Identity | 誰か。HaoHao 社員、tenant 社員、外部協力者、アルバイトなど | Zitadel / external IdP / SCIM から入り、HaoHao local user に解決する |
| Account / User | HaoHao にログインできる user | `users` を共通 principal として使う |
| Scope | 権限が効く範囲 | `platform`、`tenant`、Drive workspace、Drive folder/file、Dataset、Work Table、Data Pipeline |
| Group | user をまとめる単位 | platform group、tenant group、access group、collaboration group |
| Role | 粗い権限セット | platform role、tenant role、feature-specific tenant role |
| Resource permission | 個別 resource への細かい権限 | OpenFGA relation と HaoHao DB permission grant で表現する |

### User は共通にし、所属と権限で区別する

`HaoHao User` と `Tenant User` を別テーブル・別 identity として分けない。

HaoHao の local `users` を共通の principal とし、次の情報で意味を分ける。

```text
users
  -> platform roles
  -> tenant memberships
  -> group memberships
  -> resource permissions
  -> identity attributes
```

「HaoHao 社員か」「テナント所属者か」「アルバイトか」「外部協力者か」は、identity attribute、group、role、source で表現する。

「何ができるか」は、platform role、tenant role、IAM group binding、OpenFGA relation、service guard の合成で表現する。

### 管理権限とデータアクセス権限を分離する

管理者であることと、データを読めることは分ける。

例:

- `platform_system_admin` は tenant を作れるが、tenant の private dataset を読めるとは限らない。
- `tenant_admin` は tenant 設定と member 管理ができるが、すべての Drive file body を読めるとは限らない。
- `tenant_viewer` は tenant の一部画面を見られるが、Dataset export はできない。
- `contractor` は品質チェック用 dataset の一部 field だけ見られる。

この分離は、Zitadel role だけではなく、HaoHao DB と OpenFGA の両方で実現する。

## 概念モデル

```text
Identity Provider
  Zitadel / External IdP
    -> authenticates subject
    -> supplies MFA / SSO / role claim / group claim

HaoHao User
  local users row
    -> platform roles
    -> tenant memberships
    -> group memberships
    -> resource permissions

Platform Role
  controls platform-wide administration

Tenant Role
  controls tenant administration and coarse tenant access

IAM Group
  groups users for organization or access management
    -> platform group
    -> tenant group
    -> access group

Resource Permission
  controls fine-grained object access
    -> OpenFGA relation
    -> Drive / Dataset / Pipeline permission
```

関係図:

```text
                 +----------------------+
                 | Zitadel / External   |
                 | IdP / SCIM           |
                 +----------+-----------+
                            |
                            v
 +----------------+   +-----+------+   +------------------+
 | HaoHao User    +-->| Session /  +-->| Authz Context    |
 | users.public_id|   | Bearer     |   | user / tenant /  |
 +-------+--------+   +------------+   | roles / groups   |
         |                             +---------+--------+
         |                                       |
         v                                       v
 +-------+---------+     +----------------+  +---+----------------+
 | Platform Roles  |     | Tenant Roles   |  | IAM Group Bindings |
 | system admin    |     | tenant admin   |  | group -> scope ->  |
 | viewer          |     | viewer         |  | role/action        |
 +-------+---------+     +--------+-------+  +---+----------------+
         |                        |              |
         +------------------------+--------------+
                                  |
                                  v
                       +----------+-----------+
                       | Effective Permission |
                       | Calculation         |
                       +----------+-----------+
                                  |
                                  v
                       +----------+-----------+
                       | OpenFGA / Service    |
                       | Resource Guards      |
                       +----------------------+
```

## Role モデル

### Platform roles

Platform role は HaoHao 全体に影響する操作を制御する。

推奨 role:

| Role | 意味 | 主な操作 |
| --- | --- | --- |
| `platform_system_superadmin` | 最高権限。システム全体に影響する設定を変更できる | platform 設定、全 tenant 管理、system group、break-glass、危険操作 |
| `platform_system_admin` | 一部 platform 設定と tenant 管理を行う | tenant 作成・更新、tenant admin 招待・付与、運用 repair |
| `platform_user` | HaoHao 社内の一般ユーザー | 許可された tenant / resource の利用、pipeline 実行、file upload |
| `platform_viewer` | 指定された tenant / data の閲覧者 | 許可された tenant / data の read-only access |
| `platform_contractor` | アルバイト、外部協力者、短期作業者 | 許可された data quality check、限定作業 |

`platform_system_superadmin` は最小人数に限定する。MFA / step-up / audit reason を必須にする。

`platform_system_admin` は tenant 作成や tenant admin 招待などの platform 管理はできるが、system-wide security setting や emergency bypass はできない。

`platform_user` 以下は platform の管理者ではない。アクセス権のある tenant や resource に対して業務操作を行うだけで、tenant 設定や system 設定は変更できない。

### Tenant roles

Tenant role は特定 tenant 内の管理と粗い利用権限を制御する。

推奨 role:

| Role | 意味 | 主な操作 |
| --- | --- | --- |
| `tenant_admin` | 所属 tenant の管理者 | tenant 設定、member 管理、group 管理、invitation、tenant-local role grant |
| `tenant_user` | tenant の一般ユーザー | tenant 内の業務操作。実際の data access は resource permission に従う |
| `tenant_viewer` | tenant の閲覧者 | tenant 内の許可された情報を read-only で閲覧 |
| `tenant_contractor` | tenant の限定作業者 | 品質チェック、レビュー、限定 workflow |

Tenant role だけで、すべての data access を許可しない。

例:

- `tenant_user` でも、Dataset `can_query` がなければ query はできない。
- `tenant_viewer` でも、Drive file `viewer` relation がなければ file body は見られない。
- `tenant_admin` でも、tenant policy により sensitive data export は別 permission を要求できる。

### Resource roles / actions

Resource scope では OpenFGA と domain service の relation / action を使う。

例:

| Resource | Role / Action | 意味 |
| --- | --- | --- |
| Drive workspace | `owner`, `editor`, `viewer` | workspace 単位の Drive 権限 |
| Drive folder | `owner`, `editor`, `viewer` | folder 継承を含む Drive 権限 |
| Drive file | `owner`, `editor`, `viewer`, `can_download` | file 単位の権限 |
| Dataset | `can_view`, `can_query`, `can_export`, `can_update` | Dataset 操作 |
| Work Table | `can_view`, `can_query`, `can_export`, `can_update` | Work Table 操作 |
| Data Pipeline | `can_view`, `can_run`, `can_update`, `can_manage`, `can_manage_schedule` | Pipeline 操作 |

Resource permission は OpenFGA relation と HaoHao DB state の両方で管理する。

## 現状との差分

### 現状

現在の HaoHao は次を持っている。

- `roles` / `user_roles` による global role
- `tenant_memberships` / `tenant_role_overrides` による tenant role
- `AuthzService` による local user / tenant / role 解決
- provider / SCIM / bearer claim からの global role / tenant membership sync
- OpenFGA による Drive / Dataset / Data Pipeline の resource authorization

主な参照先:

- `backend/internal/service/authz_service.go`: `supportedGlobalRoles`、`supportedTenantRoles`、`SyncGlobalRoles`、`SyncTenantMemberships`
- `docs/AUTH_AUTHZ_CURRENT_STATE.md`: global role / tenant role / OpenFGA の現状整理
- `openfga/drive.fga`: `group#member`、`dataset_group#member`、`viewer` / `editor` / `owner` などの resource relation model

現行の supported global roles には `tenant_admin` があり、この global `tenant_admin` は platform admin 的に扱われる。

現行の supported tenant roles にも `tenant_admin` があり、こちらは tenant admin として扱われる。

この同名 role は混乱を招く。

```text
global tenant_admin
  -> platform admin 相当

tenant tenant_admin
  -> tenant 内 admin
```

### 推奨変更

Platform 管理権限を `tenant_admin` から分離する。

```text
Before:
  global tenant_admin = platform admin
  tenant tenant_admin = tenant admin

After:
  platform_system_superadmin = platform highest admin
  platform_system_admin = platform admin
  tenant_admin = tenant admin only
```

移行期間は互換性のため global `tenant_admin` を残してもよいが、新規付与は禁止し、UI では deprecated と表示する。

## 責務分担

### Zitadel

Zitadel が担当すること:

- login / logout
- OIDC / SSO
- MFA / step-up
- external IdP federation
- user identity lifecycle の一部
- coarse role claim / group claim の発行
- SCIM や external provisioning の入口

Zitadel に持たせないこと:

- Drive file / folder の permission graph
- Dataset / Pipeline の fine-grained permission
- HaoHao 独自の effective permission calculation
- access review / audit source of truth
- group binding の最終的な source of truth

Zitadel から受ける claim の例:

```text
platform_system_admin
tenant:acme:tenant_admin
tenant:acme:tenant_user
```

HaoHao はこれらを DB の role / membership に同期する。

### OpenFGA

OpenFGA が担当すること:

- resource-level relationship evaluation
- `group#member` userset
- Drive workspace / folder / file の owner / editor / viewer
- Dataset / Work Table / Data Pipeline の viewer / updater / query_runner / exporter
- folder / workspace / scope からの permission inheritance
- この user / group が file を見られるか、この group が folder の editor か、Dataset に `can_query` できるか、Pipeline を `can_run` できるかの判定

OpenFGA に持たせないこと:

- platform system admin の定義
- tenant 作成権限
- user が社員かアルバイトかの属性管理
- SCIM group の source of truth
- audit / approval / expiry の管理台帳

OpenFGA tuple は HaoHao DB から派生する authorization index として扱う。DB と OpenFGA がずれた場合は、HaoHao DB を正として drift check / repair する。

### HaoHao DB / service

HaoHao DB が担当すること:

- users
- tenants
- platform roles
- tenant roles
- groups
- group memberships
- group bindings
- direct grants
- audit events
- approval / expiry / review state

HaoHao service が担当すること:

- system admin guard
- tenant admin guard
- active tenant guard
- effective permission calculation
- group binding evaluation
- OpenFGA check orchestration
- audit event recording
- cache invalidation
- outbox / retry / drift repair

### SCIM

SCIM が担当すること:

- external user provisioning
- external group provisioning
- membership sync
- deactivation / removal
- IdP group external ID mapping

SCIM は入口であり、runtime authorization の最終判断は HaoHao DB / service / OpenFGA で行う。

## Effective permission model

有効権限は次の合成で決める。

```text
effective_permissions(user, tenant, resource, action)
  = platform_roles
  + tenant_roles
  + group_inherited_roles
  + direct_user_grants
  + resource_relations
  - expired_memberships
  - revoked_bindings
  - explicit_denies
  - tenant_policy_restrictions
```

初期実装では、既存 guard を弱めない。

```text
allow =
  authenticated
  AND user_active
  AND tenant_active_when_required
  AND existing_surface_guard_allows
  AND platform_or_tenant_role_allows_when_required
  AND group_binding_allows_when_required
  AND OpenFGA_allows_when_resource_permission_required
  AND entitlement_allows
  AND tenant_policy_allows
```

OpenFGA が allow しても、session 無効、tenant role 不足、entitlement off、tenant policy deny なら拒否する。

逆に platform role が強くても、resource body access は別 permission を要求できる。

## 代表シナリオ

### HaoHao system superadmin

```text
User: alice@haohao.example
Platform role: platform_system_superadmin
Tenant membership: optional
Resource permission: not automatically all data
```

できること:

- platform settings を変更する。
- tenant を作成・削除・修復する。
- system group / role / policy を管理する。
- emergency operation を実行する。

注意:

- 本番 tenant data の閲覧は別途 audit reason / break-glass / resource permission を要求できる。
- MFA / step-up は必須。

### HaoHao system admin

```text
User: bob@haohao.example
Platform role: platform_system_admin
```

できること:

- tenant を作成・管理する。
- tenant admin を招待・付与する。
- tenant の基本設定を運用目的で修正する。

できないこと:

- system-wide security setting の変更。
- superadmin 専用の emergency bypass。
- 明示的に許可されていない tenant data の閲覧。

### HaoHao user

```text
User: carol@haohao.example
Platform role: platform_user
Tenant membership: tenant_user on selected tenants
Resource permission: per tenant / resource
```

できること:

- アクセス権のある tenant の data を扱う。
- 許可された pipeline を実行する。
- 許可された Drive workspace に file を upload する。

できないこと:

- tenant 設定の変更。
- member / group / invitation の管理。
- 許可されていない tenant / resource の閲覧。

### HaoHao viewer

```text
User: dave@haohao.example
Platform role: platform_viewer
Tenant membership: tenant_viewer on selected tenants
Resource permission: viewer only
```

できること:

- 指定 tenant / resource の閲覧。

できないこと:

- pipeline 実行。
- file upload。
- export。
- tenant 設定変更。

### HaoHao contractor

```text
User: erin@vendor.example
Platform role: platform_contractor
Tenant membership: tenant_contractor on selected tenants
Resource permission: quality-check target only
```

できること:

- 許可された data quality check。
- 限定 workflow の review。

できないこと:

- tenant 全体の閲覧。
- raw sensitive data の閲覧。
- admin 操作。

### Tenant admin

```text
User: frank@customer.example
Tenant role: tenant_admin on tenant acme
```

できること:

- 自 tenant の設定変更。
- member 管理。
- tenant group 管理。
- invitation。
- tenant role / group binding の管理。

できないこと:

- 他 tenant の管理。
- HaoHao platform setting の変更。
- tenant policy が制限する sensitive data export。

### Tenant user / viewer / contractor

```text
Tenant user:
  tenant role: tenant_user
  resource permission: workflow に応じて付与

Tenant viewer:
  tenant role: tenant_viewer
  resource permission: viewer 中心

Tenant contractor:
  tenant role: tenant_contractor
  resource permission: limited task only
```

これらは単なる例であり、実際の見える data と実行できる操作は resource permission と group binding で決める。

## 実装方針

### Phase 1: Role taxonomy を追加する

追加する role:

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

既存:

```text
tenant_admin
data_pipeline_user
docs_reader
todo_user
customer_signal_user
...
```

対応:

- `roles` seed に追加する。
- `supportedGlobalRoles` に platform roles を追加する。
- `supportedTenantRoles` に tenant roles を追加する。
- global `tenant_admin` は deprecated として残すが、新規付与しない。

### Phase 2: Guard を分離する

追加する guard:

```text
requirePlatformRole(platform_system_superadmin)
requirePlatformRole(platform_system_admin)
requireTenantRole(tenant_admin)
requireTenantRole(tenant_user)
requireResourcePermission(action, resource)
```

既存の tenant admin API は、段階的に次へ移行する。

```text
Before:
  global tenant_admin OR tenant tenant_admin

After:
  platform_system_admin OR tenant tenant_admin
```

system-wide API は `platform_system_admin` 以上を要求する。

high-risk system-wide API は `platform_system_superadmin` を要求する。

### Phase 3: Group / binding と接続する

`IAM_GROUP_AUTHORIZATION_PROPOSAL.md` の group binding を、この role taxonomy に接続する。

例:

```text
group: haohao-platform-admins
scope: platform
role: platform_system_admin

group: acme-tenant-admins
scope: tenant:acme
role: tenant_admin

group: acme-quality-checkers
scope: dataset:<dataset_public_id>
action: can_view / can_update_review_item
```

### Phase 4: Effective permission preview

Admin UI に、次を表示する。

- user が持つ platform roles
- user が持つ tenant roles
- group inherited roles
- resource permissions
- denied / expired / revoked permissions
- permission の由来

例:

```text
can_query dataset:customers
  allowed by group access.data.customer-dataset.query-runners
  inherited from membership valid until 2026-12-31
```

## 移行方針

### global tenant_admin の扱い

現状の global `tenant_admin` は強すぎるため、次の段階で移行する。

1. `platform_system_admin` を追加する。
2. 現在 global `tenant_admin` を持つ user に `platform_system_admin` を付与する。
3. UI で global `tenant_admin` を deprecated 表示にする。
4. 新規付与を禁止する。
5. guard を `platform_system_admin` / `platform_system_superadmin` に切り替える。
6. 互換期間後に global `tenant_admin` の platform admin 扱いを削除する。

### Tenant roles の扱い

既存 tenant role は維持する。

`tenant_user`, `tenant_viewer`, `tenant_contractor` を追加し、徐々に UI / API guard で使う。

`data_pipeline_user`, `docs_reader`, `todo_user` は feature-specific tenant role として残すか、将来的に IAM policy / group binding に寄せる。

### OpenFGA の扱い

既存 OpenFGA model は維持する。

Platform / tenant role の整理だけでは resource permission は自動では変わらない。

Drive / Dataset / Pipeline の permission は、引き続き OpenFGA relation と HaoHao DB permission grant で管理する。

## 設計上の注意

- Role 名に `HaoHao` を入れず、実装上は `platform_*` を使う。
- `tenant_admin` は tenant 内管理に限定する。
- Platform admin と data access は分離する。
- Contractor / アルバイトは role だけでなく membership expiry と review 対象にする。
- Viewer は read-only の意味に限定し、export や download は別 action にする。
- Effective permission は必ず「由来」を説明できるようにする。
- Emergency / break-glass は superadmin でも audit reason、MFA、期限を必須にする。
- Zitadel の role claim は入力であり、HaoHao DB の role / membership が runtime source of truth になる。
- OpenFGA は resource authorization engine であり、account type や platform role の source of truth ではない。

## 関連文書

- Group / membership / binding の詳細設計: `./IAM_GROUP_AUTHORIZATION_PROPOSAL.md`
- Account / IAM group の実装計画: `./ACCOUNT_IAM_GROUP_IMPLEMENTATION_PLAN.md`
- IAM 風 policy layer の詳細設計: `./IAM_LIKE_AUTHORIZATION_PLAN.md`
- 現行 Auth/AuthZ 状態: `./AUTH_AUTHZ_CURRENT_STATE.md`
- Enterprise IAM gap analysis: `./ENTERPRISE_IAM_GAP_ANALYSIS.md`

## 参照元

- ZITADEL Docs: Roles and Role Assignments  
  https://zitadel.com/docs/guides/manage/console/roles
- ZITADEL Docs: Retrieve User Roles  
  https://zitadel.com/docs/guides/integrate/retrieve-user-roles
- OpenFGA Docs: User Groups  
  https://openfga.dev/docs/modeling/user-groups
- OpenFGA Docs: Usersets  
  https://openfga.dev/docs/modeling/building-blocks/usersets
- OpenFGA Docs: Modeling advanced concepts  
  https://openfga.dev/docs/modeling
