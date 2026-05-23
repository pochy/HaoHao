# IAM Group Authorization Proposal

## 目的

HaoHao に、グループを中心にユーザーと権限を管理する仕組みを導入する。

この提案の目的は、個人ユーザーへの直接権限付与を減らし、部署異動、退職、チーム変更、プロジェクト参加・離脱に伴う権限管理の手間と漏れを減らすことである。

参考にする考え方は Google Cloud IAM の group-based access management である。つまり、ユーザー個人に権限を付与するのではなく、職務やワークロードに対応するグループへ権限を付与し、ユーザーはグループ membership によって権限を継承する。

この文書は設計提案であり、DB migration や API 実装は別タスクとして扱う。

アカウント種別、platform role、tenant role、Zitadel / OpenFGA / HaoHao DB の全体的な責務分担は `./ACCOUNT_AUTHORIZATION_MODEL_PROPOSAL.md` を参照する。この文書は、その全体モデルのうち group、membership、binding、group governance に焦点を当てる。

実装順、フェーズ分け、動作確認方法は `./ACCOUNT_IAM_GROUP_IMPLEMENTATION_PLAN.md` を参照する。

## 現状

HaoHao には、グループに近い概念が用途別に存在する。

| 領域 | 現状 |
| --- | --- |
| Tenant role | `tenant_memberships` / `tenant_role_overrides` により user 単位で tenant role を管理する |
| Drive | `drive_groups` / `drive_group_members` により Drive file / folder 共有向け group を管理する |
| Data Access | `dataset_permission_groups` / `dataset_permission_group_members` により Dataset / Work Table / Data Pipeline 向け group を管理する |
| SCIM | `/Users` input の `groups` value を tenant membership / role sync に利用できる |
| OpenFGA | `group#member` / `dataset_group#member` userset による resource authorization を既に使っている |

一方で、開発部、営業部、人事部のような全体的な組織グループと、Drive / Dataset / Tenant role の権限管理を横断する共通 group registry はまだない。

また、SCIM `/Groups`、group source of truth、IdP group の rename / delete / membership removal を明示的に保存・diff・監査する仕組みも不足している。

## 基本方針

### 組織グループとアクセスグループを分離する

HaoHao では group を大きく次の 2 種類に分ける。

| 種別 | 例 | 目的 |
| --- | --- | --- |
| 組織グループ | `org.development`, `org.sales`, `org.hr` | 部署、チーム、雇用形態、職能など、人の所属を表す |
| アクセスグループ | `access.drive.product-docs-editors`, `access.data.customer-dataset-viewers` | 権限付与の単位として使う |

重要なルール:

- 組織グループには原則として直接リソース権限を付与しない。
- 権限はアクセスグループに付与する。
- ユーザーは組織グループに所属し、必要に応じてアクセスグループにも所属する。
- 組織グループからアクセスグループへの自動同期は後続フェーズで扱う。

この分離により、部署が大きすぎて一部メンバーに不要な権限まで渡る問題を避ける。

### 個人付与を例外扱いにする

個人ユーザーへの直接権限付与は完全には禁止しないが、例外として扱う。

個人付与が必要なケース:

- break-glass
- temporary access
- support access
- migration / incident response
- 少人数初期導入時の暫定運用

個人付与には、理由、期限、承認者、監査ログを必須にする。

### 権限判断はグループ、監査は個人

権限は group binding によって継承させる。一方で、実際に操作した actor は常に個人 user として audit event に残す。

監査ログには次を含める。

- actor user
- tenant
- request surface
- effective principal
- inherited group
- binding
- resource
- action
- decision

Cloud SQL IAM group authentication のように、権限管理はグループで簡素化しつつ、実行主体の追跡は個人単位で維持する。

## 概念モデル

グループ導入後の全体像は次のように整理する。

```text
Tenant
  owns Users
  owns IAM Groups
  owns Resources

User
  belongs to IAM Groups through IAM Group Memberships
  can still have exceptional direct roles or direct grants

IAM Group
  represents organization, access, collaboration, enforcement, or system group
  has Owners
  has Members
  has Bindings

IAM Group Binding
  grants a Role or Action
  to a Group
  on a Scope
  with optional Conditions

Resource
  can be tenant-wide or resource-specific
  includes Drive workspace/folder/file and Data resources

OpenFGA
  evaluates resource-level relationships
  consumes group membership and group-resource relation tuples

Zitadel
  authenticates users
  supplies identity, MFA, organization, role claims, and external IdP context
```

関係を図にすると次の形になる。

```text
                    +----------------+
                    |    Zitadel     |
                    | AuthN / MFA /  |
                    | Org / Claims   |
                    +-------+--------+
                            |
                            v
+---------+        +--------+---------+        +-------------------+
|  User   +------->+ HaoHao Identity  +------->+ Authz Context     |
+----+----+        | / Session        |        | user / tenant /   |
     |             +------------------+        | roles / groups    |
     |                                             +-------+-------+
     |                                                     |
     v                                                     v
+----+----------------+      +----------------+      +-----+---------+
| IAM Group Member    +----->+ IAM Group      +----->+ IAM Binding   |
| user -> group       |      | org / access   |      | group-scope-  |
+---------------------+      +-------+--------+      | role/action   |
                                      |               +-----+---------+
                                      |                     |
                                      v                     v
                              +-------+--------+      +-----+---------+
                              | OpenFGA Tuple  +----->+ Resource      |
                              | group#member / |      | Drive / Data  |
                              | relation       |      | Tenant scope  |
                              +----------------+      +---------------+
```

### グループ種別モデル

| Group type | 直接権限付与 | 主な member | 例 | 備考 |
| --- | --- | --- | --- | --- |
| `org` | 原則不可 | user | `org.development` | 部署・チーム表現。人事・IdP 由来の source of truth と相性がよい |
| `access` | 可 | user | `access.drive.product-docs.editors` | 権限付与の主対象。最小権限単位で作る |
| `collaboration` | 可 | user | `collaboration.project-alpha.reviewers` | 期間限定の共同作業向け |
| `enforcement` | 条件次第 | user | `enforcement.external-users` | 制限、Deny、MFA 要求などの適用対象 |
| `system` | system managed | user | `system.dataset-managers` | migration / seed / system job が管理 |

### 権限継承モデル

ユーザーの有効権限は、複数の入力を合成して決める。

```text
effective_permissions(user, tenant, resource, action)
  = direct_user_grants
  + tenant_memberships
  + iam_group_bindings inherited through iam_group_members
  + existing Drive / Dataset domain grants
  + OpenFGA inherited relations
  - revoked bindings
  - expired memberships
  - deny rules
  - tenant policy restrictions
```

初期実装では、既存 guard を弱めないため次の合成にする。

```text
allow =
  existing_surface_guard_allows
  AND tenant_is_active
  AND user_is_active
  AND group_membership_is_active
  AND binding_is_active
  AND required_condition_allows
  AND domain_authorization_allows
```

`deny` を runtime enforcement する場合は、`allow` より優先する。ただし、初期実装では Deny の適用範囲を tenant role と一部 resource permission に限定し、既存 OpenFGA relation 全体への横断 Deny は後続フェーズにする。

### 権限評価フロー

Browser API の代表的な評価フロー:

```text
1. SESSION_ID Cookie を検証する。
2. CSRF が必要な操作では X-CSRF-Token を検証する。
3. AuthzService が user、active tenant、direct tenant roles を解決する。
4. IAM group service が user の active group memberships を解決する。
5. 対象 action / scope / resource を組み立てる。
6. IAM group bindings を検索し、direct role と group inherited role を合成する。
7. expires_at、source、MFA required など conditions を評価する。
8. Drive / Dataset など resource-level permission が必要な場合は OpenFGA check を実行する。
9. allow / deny / missing_permission の decision を audit metadata に残す。
10. allow の場合だけ業務 operation を実行する。
```

External / M2M API の場合も基本は同じだが、入口は Bearer token になる。

```text
1. Bearer token の issuer / audience / scope を検証する。
2. user または machine client principal を local DB に解決する。
3. tenant context を header / token / configured scope から解決する。
4. group membership と group binding を評価する。
5. resource-level permission が必要なら OpenFGA check を実行する。
6. audit event に token client、principal、group、binding、decision を残す。
```

### データ同期モデル

HaoHao DB を group 管理台帳の source of truth にする。

```text
External IdP / SCIM / OIDC Claims
        |
        v
HaoHao iam_groups / iam_group_members
        |
        +--> AuthzService effective role calculation
        |
        +--> OpenFGA tuple writer
        |
        +--> Drive / Dataset compatibility sync
        |
        +--> Audit / report / review
```

OpenFGA tuple は派生データとして扱う。DB 更新と OpenFGA 書き込みがずれた場合は、drift check / repair で DB 側を正として再同期する。

### 代表ユースケース

#### 開発部に Drive 編集権限を付ける

```text
1. `org.development` に開発部メンバーを追加する。
2. `access.drive.product-docs.editors` を作る。
3. 必要な開発部メンバーを access group に追加する。
4. access group に Drive workspace editor binding を付与する。
5. OpenFGA に `group:<id>#member editor workspace:<id>` を同期する。
```

部署全員に不要な権限を渡さないため、`org.development` には直接 editor を付けない。

#### 営業部に顧客 Dataset の閲覧権限を付ける

```text
1. `org.sales` を SCIM group から同期する。
2. `access.data.customer-dataset.viewers` を作る。
3. 営業部のうち必要な users を access group に追加する。
4. access group に dataset `can_view` binding を付与する。
5. Dataset permission grant と OpenFGA tuple を同期する。
```

#### 人事部に tenant admin を付けない

人事部は `org.hr` として管理するが、tenant admin 権限は `access.tenant-admins` にのみ付与する。

```text
org.hr
  -> no tenant admin binding

access.tenant-admins
  -> tenant role tenant_admin
  -> require MFA
  -> membership expires by default
```

これにより、部署所属と管理者権限を分離できる。

## 管理権限モデル

企業や組織の組織構成は変化する。部署の新設、統合、名称変更、プロジェクトチームの組み替え、外部協力会社の参加・離脱は通常運用として発生する。

そのため、HaoHao の IAM group は固定的なマスタではなく、HaoHao system admin と tenant admin が必要に応じて作成・変更・削除できる運用対象として扱う。

### 管理主体

| 管理主体 | 管理範囲 | できること | 制限 |
| --- | --- | --- | --- |
| HaoHao system admin | 全 tenant / system scope | すべての IAM group、membership、owner、binding を作成・変更・削除できる | 操作理由と audit event を必須にする |
| Tenant admin | 自 tenant | 自 tenant の `org` / `access` / `collaboration` group を作成・変更・削除できる。membership、owner、binding も管理できる | `system` group と system managed binding は原則変更できない |
| Group owner | owner である group | group description、用途、membership review、member 追加・削除 request の承認を行える | 権限 binding の変更や group 削除は tenant policy に従う |
| SCIM / IdP sync | source が `scim` / `oidc_claim` の group | 外部 IdP 由来の group name、external ID、membership を同期する | local override 可否は tenant policy で制御する |
| System job | `system` group | migration、seed、reconcile、repair のために system managed group を更新できる | user-facing UI からの直接変更は制限する |

### HaoHao system admin

HaoHao system admin は platform 運用者として、全 tenant の group 管理を行える。

できること:

- 任意の tenant に IAM group を作成する。
- 任意の tenant の IAM group を rename / update / archive / delete する。
- membership、owner、binding を追加・変更・削除する。
- `system` group を作成・変更・削除する。
- tenant admin の誤設定、障害対応、support access、migration、SCIM drift repair のために group を修正する。
- group / binding の drift check と repair を実行する。

必須条件:

- 操作理由を audit metadata に残す。
- 対象 tenant、group、member、binding、変更前後を audit event に残す。
- 強い権限を付与する場合は step-up / MFA requirement の対象にする。

### Tenant admin

Tenant admin は自 tenant 内の group を自由に作成・変更・削除できる。

できること:

- `org` group を作成する。
- `access` group を作成する。
- `collaboration` group を作成する。
- group の name / key / description / visibility / external member policy を変更する。
- group を archive または soft delete する。
- member を追加・削除する。
- group owner を追加・削除する。
- group binding を追加・削除する。
- effective permissions preview で変更の影響を確認する。

制限:

- 他 tenant の group は管理できない。
- `system` group は原則変更できない。
- `source=scim` の group は、tenant policy が許可しない限り rename や membership の local edit をできない。
- `tenant_admin` や data export など強い権限の binding には MFA / step-up / audit reason を要求する。
- group delete は soft delete または archive を基本にし、audit と rollback 可能性を残す。

### Group owner

Group owner は group の日常運用責任者である。

できること:

- group description と用途を維持する。
- member の追加・削除 request を承認または拒否する。
- membership review を実施する。
- 不要な member を削除する。
- group が不要になった場合に archive / delete を tenant admin に依頼する。

tenant policy によっては、Group owner に member 追加・削除を直接許可してもよい。ただし、権限 binding の変更は tenant admin 以上に限定する。

### 変更・削除の扱い

組織変更に追従するため、group の変更と削除は通常操作として扱う。

許可する変更:

- rename
- description update
- owner change
- membership change
- binding change
- source mapping update
- archive
- soft delete

原則:

- 削除は物理削除ではなく soft delete または archive を基本にする。
- 削除時は active membership と active binding を同時に失効させる。
- OpenFGA tuple、Drive share、Dataset permission grant などの派生データを outbox / retry で同期削除する。
- 削除済み group の public ID は再利用しない。
- 同じ key / name を再利用する場合も、旧 group とは別 group として扱う。

### 管理 API の責務

Admin API は、system admin と tenant admin の両方を扱えるようにする。

tenant-scoped API:

```text
GET    /api/v1/admin/tenants/{tenantSlug}/iam/groups
POST   /api/v1/admin/tenants/{tenantSlug}/iam/groups
PATCH  /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}
DELETE /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}
```

この API は次のどちらかを許可する。

- 対象 tenant の `tenant_admin`
- HaoHao system admin

system admin 用の横断管理 API は、必要になった段階で追加する。

```text
GET /api/v1/system/iam/groups
GET /api/v1/system/iam/groups/{groupPublicId}
```

横断 API は運用・調査・repair 用に限定し、通常の tenant 運用は tenant-scoped API に寄せる。

## 追加する概念

### IAM Group

HaoHao 横断の group registry。

```text
iam_groups
  id
  public_id
  scope_type
  tenant_id
  key
  name
  description
  type
  source
  external_id
  external_provider
  visibility
  external_members_allowed
  deleted_at
  created_at
  updated_at
```

`scope_type`:

- `platform`: HaoHao platform 全体の group。HaoHao system admin、platform 運用、横断的な社内 access group に使う。
- `tenant`: 特定 tenant 内の group。`tenant_id` を必須にする。

`tenant_id` は `scope_type=tenant` の場合に必須、`scope_type=platform` の場合は空にする。

`type`:

- `org`: 部署・チームなどの組織グループ
- `access`: 権限付与用グループ
- `collaboration`: 一時的な共同作業・共有用グループ
- `enforcement`: tenant policy や制限を適用するためのグループ
- `system`: system managed group

`source`:

- `local`: HaoHao 管理
- `scim`: SCIM provider 管理
- `oidc_claim`: OIDC / JWT claim 由来
- `system`: seed / migration / system job 管理

### IAM Group Member

```text
iam_group_members
  group_id
  subject_type
  subject_user_id
  subject_group_id
  source
  expires_at
  added_by_user_id
  deleted_at
  created_at
  updated_at
```

初期実装では `subject_type=user` のみを必須にする。

group nesting は複雑さと過剰権限の原因になりやすいため、初期実装では禁止する。将来導入する場合も、最大深さ 1 から始め、cycle detection と effective membership preview を必須にする。

### IAM Group Owner

```text
iam_group_owners
  group_id
  user_id
  owner_type
  created_at
```

すべてのアクセスグループには owner を 1 人以上必須にする。

owner の責務:

- membership の妥当性を定期確認する
- join request を承認または拒否する
- group description と用途を維持する
- 不要になった group を削除または archive する

### IAM Group Binding

group に権限を付与する単位。

```text
iam_group_bindings
  id
  public_id
  tenant_id
  group_id
  scope_type
  scope_public_id
  role_or_action
  effect
  conditions_json
  created_by_user_id
  revoked_at
  created_at
  updated_at
```

`scope_type`:

- `platform`
- `tenant`
- `drive_workspace`
- `drive_folder`
- `drive_file`
- `data_scope`
- `dataset`
- `work_table`
- `data_pipeline`

`effect`:

- `allow`
- `deny`

初期実装では `deny` は保存できるが runtime enforcement は限定的にする。明示的 deny は強力で、既存 OpenFGA relation や tenant role との合成ルールを慎重に設計する必要がある。

## 権限モデル

権限付与は次の 4 要素で表現する。

```text
誰に: group
何を: role / action
どこで: tenant / resource scope
条件: expiry / approval / source / external member policy
```

例:

```text
group: access.drive.product-docs-editors
scope: drive_workspace:<workspace_public_id>
role: editor
condition: none

group: access.data.customer-dataset-viewers
scope: dataset:<dataset_public_id>
action: can_view
condition: expires_at=2026-12-31T23:59:59Z

group: access.tenant-admins
scope: tenant:<tenant_slug>
role: tenant_admin
condition: require_mfa=true
```

## Zitadel の活用方針

Zitadel は認証と identity lifecycle の中心として活用する。

活用する機能:

- Organization
- OIDC login
- MFA / step-up
- Project roles
- Role assignments
- JWT role / group claim
- SCIM / external IdP 連携の入口

ただし、Zitadel を HaoHao の全グループ権限の唯一の source of truth にはしない。

理由:

- Zitadel の role assignment は user と project role の結びつきであり、HaoHao の Drive / Dataset / Data Pipeline resource permission までは直接表現しない。
- Zitadel の role の `Group` は複数 role を選択しやすくする管理上の分類であり、Google Groups のような user group そのものではない。
- Zitadel の user group 相当機能は、metadata や project role で代替する運用が中心で、HaoHao 横断の権限台帳としては弱い。

推奨する責務分担:

| コンポーネント | 責務 |
| --- | --- |
| Zitadel | 認証、MFA、SSO、Organization、基本 role claim、identity lifecycle |
| HaoHao DB | group registry、membership、binding、owner、audit source of truth |
| SCIM / OIDC claims | 外部 IdP group の同期入口 |
| OpenFGA | resource authorization の評価 |

## OpenFGA の活用方針

OpenFGA は group-based resource authorization の評価に積極的に使う。

OpenFGA は `group#member` のような userset を扱えるため、次のような表現ができる。

```text
user:alice member group:engineering
group:engineering#member viewer file:roadmap
```

HaoHao の既存 `openfga/drive.fga` も `group#member` と `dataset_group#member` を使っているため、方向性は合っている。

ただし OpenFGA は group 管理台帳ではない。

HaoHao DB に持つべき情報:

- group name
- description
- owner
- source
- external provider ID
- membership expiry
- join approval state
- audit metadata
- SCIM sync state

OpenFGA に持つべき情報:

- user が group member である tuple
- group member が resource relation を持つ tuple
- relation inheritance
- permission check

## 既存実装との接続

### Drive group

現状の `drive_groups` / `drive_group_members` は Drive に閉じた group である。

初期実装では破壊的統合を避ける。

方針:

1. `iam_groups` を新設する。
2. Drive group は既存 API と既存 UI を維持する。
3. 新しい IAM group UI から Drive permission を付与する場合は、OpenFGA tuple と `drive_resource_shares` へ同期する。
4. 既存 Drive group を IAM group に移行する migration は後続フェーズにする。

### Dataset permission group

現状の `dataset_permission_groups` は Data Access UI と Dataset / Work Table / Data Pipeline permission grant に結びついている。

方針:

1. Data Access group は当面維持する。
2. `iam_group_bindings` から Dataset permission grant を作れるようにする。
3. `dataset_permission_groups` への同期は service 層で行う。
4. 将来的に共通 `iam_groups` を source of truth に寄せる。

### Tenant role

現状の `tenant_memberships` は user 単位で role を持つ。

追加する仕組み:

- `iam_group_bindings.scope_type=tenant`
- `role_or_action=tenant_admin | data_pipeline_user | docs_reader | todo_user | ...`
- effective tenant roles = direct tenant membership + group inherited tenant roles

ただし、既存 guard との互換性のため、初期実装では direct `tenant_memberships` を残す。

## SCIM Groups

Enterprise readiness のため、SCIM `/Groups` を追加する。

追加する endpoint:

```text
GET    /api/scim/v2/Groups
POST   /api/scim/v2/Groups
GET    /api/scim/v2/Groups/{id}
PUT    /api/scim/v2/Groups/{id}
PATCH  /api/scim/v2/Groups/{id}
DELETE /api/scim/v2/Groups/{id}
```

あわせて discovery endpoint も追加する。

```text
GET /api/scim/v2/ServiceProviderConfig
GET /api/scim/v2/ResourceTypes
GET /api/scim/v2/Schemas
```

SCIM group は `iam_groups.source=scim` として保存する。

必要な同期情報:

- SCIM group external ID
- displayName
- members
- provider
- last synced at
- deleted / deactivated state
- raw SCIM payload hash

group から tenant role への mapping は、既存の `tenant:<slug>:<role>` grammar 互換を維持しつつ、将来は tenant admin UI で explicit mapping できるようにする。

## UI / API

### Admin UI

Tenant admin 配下に IAM Groups 画面を追加する。

画面:

- Groups list
- Group detail
- Members
- Owners
- Bindings
- Effective permissions preview
- Audit history

主な操作:

- group 作成
- group 更新
- member 追加 / 削除
- owner 追加 / 削除
- binding 追加 / 削除
- user が継承している権限の確認
- group が付与されている resource の確認

### API

最小 API:

```text
GET    /api/v1/admin/tenants/{tenantSlug}/iam/groups
POST   /api/v1/admin/tenants/{tenantSlug}/iam/groups
GET    /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}
PATCH  /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}
DELETE /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}

POST   /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/members
DELETE /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/members/{userPublicId}

POST   /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/owners
DELETE /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/owners/{userPublicId}

GET    /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/bindings
PUT    /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/bindings

GET    /api/v1/admin/tenants/{tenantSlug}/iam/users/{userPublicId}/effective-permissions
GET    /api/v1/admin/tenants/{tenantSlug}/iam/groups/{groupPublicId}/effective-permissions
```

## 運用ルール

### Naming

推奨命名:

```text
org.<department>
org.<department>.<team>
access.<domain>.<resource-or-workload>.<role>
external.access.<domain>.<purpose>
system.<purpose>
```

例:

```text
org.development
org.sales
org.hr
org.development.platform
access.drive.product-docs.editors
access.drive.product-docs.viewers
access.data.customer-dataset.viewers
access.pipeline.invoice-import.runners
external.access.drive.partner-review.viewers
system.dataset-managers
```

### Review

アクセスグループは定期棚卸し対象にする。

推奨:

- 強い権限: 30 日ごと
- 本番データ閲覧: 90 日ごと
- 通常 viewer: 180 日ごと
- 外部メンバーを含む group: 30 日ごと

### Expiry

強い権限の membership は期限付きにする。

対象例:

- tenant admin
- data export
- Drive security admin
- support access
- legal discovery
- machine client admin

### External members

外部メンバーを許可する group は明示的に分ける。

例:

```text
external.access.drive.partner-review.viewers
external.access.data.audit-export.reviewers
```

外部メンバー許可 group では次を必須にする。

- owner
- expiry
- approval
- audit reason
- periodic review

## 導入ステップ

### Phase 1: Local IAM group

目的:

- HaoHao DB に共通 group registry を追加する。
- tenant admin が local group を作成し、member を管理できるようにする。

実装:

- `iam_groups`
- `iam_group_members`
- `iam_group_owners`
- group CRUD API
- member CRUD API
- audit event

検証:

- group 作成・更新・削除
- member 追加・削除
- owner 必須 validation
- audit event

### Phase 2: Group binding

目的:

- group に tenant role / resource permission を付与できるようにする。

実装:

- `iam_group_bindings`
- effective permission calculation
- tenant role inheritance
- Data Access / Drive permission sync の最小版

検証:

- group 経由で tenant role が有効になる
- group 経由で Drive viewer / editor が有効になる
- group 経由で Dataset can_view / can_query が有効になる
- 個人 direct grant と group grant の両方が audit で区別できる

### Phase 3: OpenFGA sync

目的:

- group membership と resource binding を OpenFGA tuple に反映する。

実装:

- group member tuple sync
- group resource relation tuple sync
- repair / drift check
- sync failure retry

検証:

- OpenFGA check で group inherited permission が評価される
- group member removal 後に権限が消える
- drift repair で DB と OpenFGA が再同期される

### Phase 4: SCIM Groups

目的:

- 外部 IdP group を HaoHao group として同期する。

実装:

- SCIM `/Groups`
- SCIM discovery endpoints
- SCIM group external ID mapping
- group membership diff
- deactivation / delete handling

検証:

- SCIM group create / update / delete
- SCIM user deactivation 時の membership removal
- IdP group rename の扱い
- audit event

### Phase 5: Governance

目的:

- Enterprise 運用に必要な棚卸し、申請、期限、レポートを追加する。

実装:

- join request
- approval workflow
- membership expiry
- review reminder
- effective permission report
- direct grant detection
- unused group detection

検証:

- 期限切れ membership が失効する
- owner が review できる
- direct grant が検出される
- user の effective permissions が説明可能になる

## 最小実装スコープ

最初に作るべき最小セット:

```text
iam_groups
iam_group_members
iam_group_owners
iam_group_bindings

GET/POST/PATCH/DELETE /api/v1/admin/tenants/{tenantSlug}/iam/groups
POST/DELETE /groups/{groupPublicId}/members
PUT /groups/{groupPublicId}/bindings
GET /users/{userPublicId}/effective-permissions
```

最初の対象権限:

- tenant role: `tenant_admin`, `data_pipeline_user`, `docs_reader`, `todo_user`
- Drive: `viewer`, `editor`
- Data Access: `can_view`, `can_query`, `can_export`

対象外:

- nested group
- public self-join
- full approval workflow
- full explicit deny runtime enforcement
- full migration from existing Drive / Dataset groups

## 設計上の注意

- 既存の Drive group / Dataset group をすぐに削除しない。
- OpenFGA を group 管理台帳にしない。
- Zitadel role group を HaoHao group と混同しない。
- 組織グループに直接強い権限を付けない。
- group membership change は session / permission cache invalidation と連動する。
- group binding change は OpenFGA sync failure を考慮して outbox / retry 対象にする。
- effective permission preview は admin UI の必須機能にする。
- audit event は「誰が」「どの group に」「どの権限を」「どの scope で」「なぜ」付けたかを残す。

## 参照元

- Google Cloud Documentation: Google Cloud コンソールで Google グループを作成して管理する  
  https://docs.cloud.google.com/iam/docs/groups-in-cloud-console?hl=ja
- Google Cloud Documentation: Google グループの使用に関するベスト プラクティス  
  https://docs.cloud.google.com/iam/docs/groups-best-practices?hl=ja
- Google Cloud Blog: IAM グループを通じた Cloud SQL 認証の導入  
  https://cloud.google.com/blog/ja/products/databases/introducing-cloud-sql-iam-group-authentication
- G-gen Tech Blog: Google Cloud の IAM を徹底解説  
  https://blog.g-gen.co.jp/entry/iam-explained
- Zenn: Google Cloud IAM 少人数チームでメンバーの権限を管理する  
  https://zenn.dev/catnose99/articles/a128e22a3e4467
- Uzabase for Engineers: GCP の IAM を整理し始めています  
  https://tech.uzabase.com/entry/2023/06/23/165510
- DevelopersIO: Google Cloud IAM で「最小権限の原則」を試してみた  
  https://dev.classmethod.jp/articles/cloud-identity-iam-group-best-practice/
- TD SYNNEX Blog: Google Cloud の IAM についてわかりやすく解説  
  https://jp.tdsynnex.com/blog/google/google-cloud-iam/
- ZITADEL Docs: Roles and Role Assignments  
  https://zitadel.com/docs/guides/manage/console/roles
- ZITADEL Docs: Retrieve User Roles  
  https://zitadel.com/docs/guides/integrate/retrieve-user-roles
- ZITADEL Docs: Organizations  
  https://zitadel.com/docs/guides/manage/console/organizations-overview
- ZITADEL Knowledge Base: Understanding how user groups work in ZITADEL  
  https://help.zitadel.com/understanding-how-user-groups-work-in-zitadel
- OpenFGA Docs: User Groups  
  https://openfga.dev/docs/modeling/user-groups
- OpenFGA Docs: Usersets  
  https://openfga.dev/docs/modeling/building-blocks/usersets
- HaoHao: 現行 IAM 風認可基盤計画  
  ./IAM_LIKE_AUTHORIZATION_PLAN.md
- HaoHao: Enterprise IAM Gap Analysis  
  ./ENTERPRISE_IAM_GAP_ANALYSIS.md
- HaoHao: Current Auth/AuthZ State  
  ./AUTH_AUTHZ_CURRENT_STATE.md
