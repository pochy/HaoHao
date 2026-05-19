# IAM 風認可基盤 導入計画

## 目的

HaoHao に AWS IAM の考え方を参考にしたポリシー管理・評価レイヤーを追加する。

この計画の狙いは、既存の認証・認可基盤を置き換えることではない。Zitadel、Cookie session、`AuthzService`、tenant role、OpenFGA を維持した上で、次のような横断的な認可判断を一貫した policy document として表現できるようにする。

- Browser / External / M2M API で共通に使える `Action` / `Resource` ベースの認可
- global role / tenant role より細かく、OpenFGA relation より横断的な権限制御
- explicit Deny、条件付き許可、resource 側 policy、machine client の権限制限
- 運用者がレビューしやすい JSON policy と audit 可能な評価結果

この文書は実装計画であり、DB migration、API、service 実装は別タスクとして扱う。

## 現状との接続

現在の HaoHao は、認証・認可の入口が API surface ごとに分かれている。

| Surface | 既存の認証 | 既存の主な認可 |
| --- | --- | --- |
| Browser | `SESSION_ID` Cookie + `X-CSRF-Token` | active tenant、tenant role、OpenFGA |
| External API | Zitadel JWT Bearer token | audience、scope、provider role、tenant access、route-level scope、OpenFGA |
| M2M | Zitadel JWT Bearer token | human claim 排除、registered machine client、allowed scope |
| SCIM | Zitadel JWT Bearer token | audience、`SCIM_REQUIRED_SCOPE` |
| Docs | Cookie session | `docs_reader` role |

IAM 風レイヤーは、この既存 flow の後段に置く。

```text
1. request を既存の認証方式で認証する
2. AuthzService / MachineClientService が principal と tenant access を解決する
3. 既存 surface guard を通す
4. tenant access / requested tenant / resource tenant を DB で照合する
5. feature gate / entitlement / resource state guard を通す
6. API または service が action / resource / context を組み立てる
7. IAM-like PolicyEvaluator が identity policy / resource policy / boundary を評価する
8. 必要に応じて既存の OpenFGA check を実行する
9. allow された場合だけ業務 operation を実行し audit を記録する
```

既存コンポーネントとの責務境界:

- Zitadel: user authentication、OIDC login、JWT issuer、provider group / role claim の提供
- `AuthzService`: local user 解決、global role / tenant role 同期、active tenant 解決
- `MachineClientService`: M2M token と registered machine client の対応確認
- OpenFGA: Drive / Dataset / Data Pipeline の resource relation と継承判定
- IAM 風レイヤー: policy document による横断 action / resource / condition 評価
- PostgreSQL: policy、attachment、resource policy、evaluation audit metadata の source of truth

### 既存 guard との関係

IAM 風レイヤーは、初期実装では既存 guard を置き換えない。runtime integration する API では、既存 guard と IAM 風評価を原則 AND で合成する。IAM policy は既存 guard を弱めず、追加の明示的な許可・拒否・boundary として機能する。

| Surface | 既存 guard | 初期 IAM 風評価との関係 |
| --- | --- | --- |
| Browser | session / CSRF、active tenant、API ごとの tenant role | 既存 guard 通過後に IAM 風評価を追加する。Data Pipeline の `data_pipeline_user` などは維持する |
| Browser Drive / Dataset | active tenant、resource tenant、Drive / Dataset service guard | tenant role が空指定の API は active tenant guard を維持し、resource permission は OpenFGA / domain guard と IAM 風評価を AND する |
| External API | audience、`EXTERNAL_REQUIRED_ROLE`、任意の scope prefix、route-level scope | provider role と route scope を維持し、route scope に対応する IAM action を追加評価する |
| M2M | human claim 排除、registered machine client、active flag、JWT scope と `allowed_scopes` の subset check | `allowed_scopes` を維持し、`machine_client` principal の policy attachment を追加評価する |
| SCIM / Docs | `SCIM_REQUIRED_SCOPE`、`docs_reader` role | 初期 runtime integration の対象外。導入する場合も既存 guard を先に通す |

既存 guard を IAM 風 policy に吸収する場合は、API 単位で移行計画、互換性テスト、rollback 方針を別途作る。Phase 3 / Phase 4 では「既存 guard AND IAM 風評価」を完了条件とし、既存 guard の削除は非対象にする。

## IAM 風コア概念

### Principal

認可判断の主体。HaoHao では provider-specific subject をそのまま policy に入れず、local DB の stable identifier に正規化する。

| Principal type | 例 | 用途 |
| --- | --- | --- |
| `user` | `user:<users.public_id>` | Browser / External user |
| `iam_group` | `iam_group:<iam_groups.public_id>` | IAM 風 policy attachment 用の横断 group |
| `drive_group` | `drive_group:<drive_groups.public_id>` | resource policy で Drive group を明示的に principal にする場合 |
| `dataset_group` | `dataset_group:<dataset_permission_groups.public_id>` | resource policy で Dataset permission group を明示的に principal にする場合 |
| `iam_role` | `iam_role:<iam_roles.public_id>` | IAM 風 role assumption 後の主体 |
| `machine_client` | `machine_client:<machine_clients.public_id>` | M2M client |
| `service` | `service:<name>` | background job や internal service |
| `support_session` | `support_session:<public_id>` | support access の明示的な委任 session |

Browser session の actor と impersonated user は区別する。support access 中は、policy evaluation context に `haohao:ActorUserId` と `haohao:SubjectUserId` を両方入れる。

現行 `machine_clients` table には `public_id` がないため、IAM 風 principal を導入する migration で `machine_clients.public_id UUID NOT NULL DEFAULT uuidv7()` と unique index を追加する。provider client ID は token issuer 側の識別子であり、policy document に直接保存しない。

### Group

複数 principal をまとめる単位。初期実装では、既存の tenant membership、Drive group、Dataset permission group をそのまま IAM 風 group に自動変換しない。横断 policy 用 group は `iam_groups` として別テーブルに分け、policy attachment の `group` は `iam_group` のみを指す。

理由:

- Drive group は Drive relation のための group であり、全 API の policy group と責務が異なる
- Dataset permission group は Dataset / Work Table / Data Pipeline の権限 UI と OpenFGA tuple 管理に紐づく
- IdP group claim は既に global role / tenant role 同期に使われている
- 自動同期を混ぜると Deny や boundary の影響範囲が読みづらくなる

resource policy で既存 domain group を principal にしたい場合は、`drive_group:<public_id>` や `dataset_group:<public_id>` のように namespace を明示し、対象 service だけが解決する。

### Role

一時的に引き受けられる権限セット。既存の `tenant_admin` や `todo_user` のような tenant role とは別概念として扱う。tenant role は既存 guard と evaluation context の属性として残し、policy principal にはしない。

IAM 風 role は次を持つ。

- role public ID
- tenant scope
- trust policy: どの principal が assume できるか
- permission policy attachments
- max session duration
- active / disabled state

初期実装では、role assumption は M2M と admin tooling を優先し、Browser UI での手動 role switch は後続フェーズに回す。

### Policy

権限を JSON document として定義する単位。policy は reusable な customer-managed policy として DB に保存し、versioning する。

初期実装では AWS managed policy 相当は作らない。HaoHao 標準 policy が必要な場合も、seeded customer-managed policy として扱い、名前空間で区別する。

### Policy Attachment

policy を principal や role に紐付ける単位。

初期の attach 先:

- user
- IAM 風 group (`iam_group`)
- IAM 風 role
- machine client
- tenant boundary

tenant boundary は、その tenant 内でどれだけ identity policy が Allow していても越えられない上限として評価する。boundary 自体は Allow を増やさず、許可済み action を絞る。

### Resource Policy

resource 側に保存する policy。identity policy と違い、`Principal` を statement に含める。

初期対象は、横断的な公開・連携が必要な resource に限定する。

- Drive share link や external integration endpoint
- Dataset export / import integration
- Webhook endpoint
- 将来の cross-tenant sharing

Drive file / folder の通常共有は、引き続き OpenFGA と Drive DB 状態を source of truth にする。resource policy は OpenFGA relation の置き換えではない。

### Temporary Session

role assumption により発行される短命 session。AWS STS 相当の概念だが、AWS 互換 API は目標にしない。

Temporary Session は次を持つ。

- session public ID
- assumed role
- source principal
- tenant
- session policy
- expires at
- reason / audit metadata

session policy は permission を増やさず、assumed role の権限をさらに絞るために使う。

## ポリシー JSON 仕様

AWS IAM 完全互換ではなく、HaoHao 専用の IAM 風 JSON とする。

最小構造:

```json
{
  "Version": "2026-01-01",
  "Statement": [
    {
      "Sid": "AllowDriveReadFromOffice",
      "Effect": "Allow",
      "Action": [
        "drive:GetFile",
        "drive:ListFolder"
      ],
      "Resource": [
        "arn:haohao:drive:acme:file/*",
        "arn:haohao:drive:acme:folder/*"
      ],
      "Condition": {
        "IpAddress": {
          "haohao:SourceIp": "203.0.113.0/24"
        }
      }
    }
  ]
}
```

Resource policy の例:

```json
{
  "Version": "2026-01-01",
  "Statement": [
    {
      "Sid": "AllowPartnerExportRead",
      "Effect": "Allow",
      "Principal": {
        "MachineClient": [
          "machine_client:018f9c0c-8a0a-7b80-b4e2-9dd5b07c4f22"
        ]
      },
      "Action": [
        "dataset:GetExport"
      ],
      "Resource": [
        "arn:haohao:dataset:acme:export/01905d0d-2f63-760f-8ca2-e91c86a1f122"
      ],
      "Condition": {
        "DateLessThan": {
          "haohao:CurrentTime": "2026-12-31T23:59:59Z"
        }
      }
    }
  ]
}
```

### Principal schema

`Principal` は resource policy の statement だけで使う。JSON key は次の PascalCase 名を canonical とし、値は `Principal` 節で定義した lowercase namespace 付き identifier の配列にする。未知の key や `machine_client` のような lowercase key は validation error にする。

| JSON key | 値の形式 |
| --- | --- |
| `User` | `user:<users.public_id>` |
| `IAMGroup` | `iam_group:<iam_groups.public_id>` |
| `DriveGroup` | `drive_group:<drive_groups.public_id>` |
| `DatasetGroup` | `dataset_group:<dataset_permission_groups.public_id>` |
| `IAMRole` | `iam_role:<iam_roles.public_id>` |
| `MachineClient` | `machine_client:<machine_clients.public_id>` |
| `Service` | `service:<name>` |
| `SupportSession` | `support_session:<support_access_sessions.public_id>` |

複数 key を指定した場合は OR として扱う。resource policy に `Principal` がない場合は invalid document とする。identity policy では `Principal` を禁止し、attachment 側の principal が評価主体になる。

### Statement fields

| Field | 必須 | 説明 |
| --- | --- | --- |
| `Sid` | 任意 | statement identifier。audit と troubleshooting 用 |
| `Effect` | 必須 | `Allow` または `Deny` |
| `Principal` | resource policy では必須 | 許可または拒否対象の principal |
| `Action` | 必須 | `service:VerbResource` 形式の action |
| `Resource` | 必須 | `arn:haohao:<service>:<tenantSlug>:<resourceType>/<publicId>` 形式 |
| `Condition` | 任意 | request context に対する条件 |

`NotAction`、`NotResource`、`NotPrincipal` は初期実装では採用しない。明示的な deny と wildcard の組み合わせだけで開始し、評価の説明可能性を優先する。

### Action naming

Action は API route 名ではなく、業務 operation 名として定義する。

例:

- `drive:GetFile`
- `drive:DownloadFile`
- `drive:CreateFolder`
- `drive:ShareResource`
- `dataset:QueryWorkTable`
- `dataset:ExportDataset`
- `data_pipeline:RunPipeline`
- `admin:UpdateTenantSettings`
- `machine_client:RotateSecret`

service prefix は既存 domain 名に合わせ、初期候補を `drive`、`dataset`、`data_pipeline`、`admin`、`machine_client` に固定する。Phase 1 の完了条件として、API operation、IAM action、OpenFGA relation、既存 route scope の対応表を action catalog として作る。

wildcard は service 単位と suffix 単位のみ許可する。

- 許可: `drive:*`
- 許可: `dataset:Get*`
- 非推奨: `*`
- 初期実装では禁止: `*:*`

### Resource ARN

Resource は次の形式に統一する。

```text
arn:haohao:<service>:<tenantSlug>:<resourceType>/<publicId>
```

例:

```text
arn:haohao:drive:acme:file/01905c1c-67f1-7de6-8bfd-30f06dce3e91
arn:haohao:drive:acme:folder/*
arn:haohao:dataset:acme:dataset/01905d0d-2f63-760f-8ca2-e91c86a1f122
arn:haohao:admin:acme:tenant/acme
```

tenant slug は ARN に含めるが、tenant 境界の source of truth にはしない。認可評価前に DB の `tenant_id` と active tenant / requested tenant を必ず照合する。

### Condition

初期実装でサポートする condition operator:

| Operator | 用途 |
| --- | --- |
| `StringEquals` | tenant slug、auth method、provider、resource state |
| `StringLike` | action tag、resource tag、path prefix |
| `Bool` | support access、machine client flag |
| `IpAddress` | source IP 制限 |
| `DateLessThan` | expiry |
| `DateGreaterThan` | not-before |

初期 context keys:

| Key | 例 |
| --- | --- |
| `haohao:AuthMethod` | `session`, `bearer`, `m2m` |
| `haohao:TenantSlug` | `acme` |
| `haohao:SourceIp` | `203.0.113.10` |
| `haohao:PrincipalType` | `user`, `machine_client`, `iam_role` |
| `haohao:ActorUserId` | user public ID |
| `haohao:SubjectUserId` | impersonated user public ID |
| `haohao:ResourceType` | `file`, `dataset`, `tenant` |
| `haohao:ResourceOwnerUserId` | owner user public ID |
| `haohao:SupportAccess` | `true` |

存在しない context key は condition 不一致として扱う。

MFA 条件は初期実装では扱わない。現行 session record と bearer claim 正規化には MFA 状態がないため、将来 `amr` / `acr` などの OIDC claim を session / `AuthContext` / `MachineClientContext` に保存・伝播できるようにしてから `haohao:MfaPresent` を追加する。

## 評価ロジック

評価結果は `Allow`、`ExplicitDeny`、`ImplicitDeny`、`NotApplicable` を区別する。

最終判定の原則:

1. 認証できない request は policy evaluation に入らず `401`。
2. 既存 surface guard が拒否する request は policy evaluation に入らず拒否する。
3. tenant が存在しない、inactive、または principal が tenant に入れない場合は `403` または存在秘匿のため `404`。
4. resource DB guard が deleted / locked / retention / tenant mismatch を拒否する場合は policy Allow でも拒否。
5. entitlement / feature gate が無効な場合は policy Allow でも拒否。
6. identity policy、resource policy、permission boundary、session policy を評価する。
7. どこかに一致する explicit `Deny` があれば拒否。
8. permission boundary または session policy がある場合、identity/resource policy の Allow は boundary 内に収まる必要がある。
9. 一致する Allow がなければ `ImplicitDeny`。
10. IAM 風評価で Allow された後、必要な domain では OpenFGA check を実行する。
11. OpenFGA が fail-closed で unavailable の場合は `503`。
12. すべて通った場合だけ業務 operation を実行する。

推奨評価順:

```text
Authentication
  -> AuthContext / MachineClientContext resolution
  -> existing surface guard
       Browser: CSRF + active tenant + API-specific tenant role when required
       External: audience + provider role + scope prefix + route-level scope
       M2M: registered active client + JWT scope subset of allowed_scopes
  -> tenant access guard
  -> resource existence / tenant / state guard
  -> feature gate / entitlement guard
  -> IAM-like explicit Deny scan
  -> IAM-like Allow + boundary + session policy evaluation
  -> OpenFGA relation check when domain requires it
  -> business operation
  -> audit
```

多層 guard の初期合成:

- Browser: API が要求する tenant role AND tenant access / resource guard AND feature gate AND IAM 風評価 AND domain が必要とする OpenFGA。
- Browser Drive / Dataset: active tenant guard AND resource guard AND IAM 風評価 AND Drive / Dataset が必要とする OpenFGA。tenant role が空指定の route に、IAM 風 policy だけで広い tenant role を要求する変更は入れない。
- External: bearer audience / scope prefix AND provider role AND route-level scope AND tenant access AND IAM 風評価 AND domain が必要とする OpenFGA。
- M2M: M2M token 検証 AND registered machine client active AND JWT scope subset of `allowed_scopes` AND IAM 風評価 AND domain が必要とする OpenFGA。

### Platform admin / tenant_admin

global `tenant_admin` は現行どおり platform admin として扱い、active な全 tenant を選択できる。ただし IAM 風評価を挿入した action では、platform admin も explicit `Deny`、tenant boundary、resource state guard には従う。Drive の OpenFGA bypass は、tenant / resource validation と IAM 風評価が通った後の domain relation check にだけ適用する。

platform admin の boundary は requested tenant を基準に評価する。複数 tenant を横断する管理操作を IAM 風評価の対象にする場合は、`arn:haohao:admin:<tenantSlug>:tenant/<tenantSlug>` のように対象 tenant ごとの resource ARN に分解する。全 tenant 横断の emergency deny は、tenant boundary ではなく platform-level policy として別途設計する。

HTTP status の扱い:

| 状況 | Status |
| --- | --- |
| unauthenticated | `401` |
| tenant access denied | `403` |
| resource tenant mismatch | `404` |
| explicit Deny | `403` |
| implicit Deny | `403` |
| invalid policy document | policy write 時は `400`、runtime は disabled policy として fail-closed |
| evaluator unavailable | `503` |
| OpenFGA unavailable with fail-closed | `503` |

評価結果は audit へ残す。ただし policy JSON 全文、secret、signed URL、file body、raw bearer token は audit metadata に入れない。

## DB / API 設計方針

### DB

初期 migration で追加する候補:

- `iam_policies`
- `iam_policy_versions`
- `iam_policy_attachments`
- `iam_resource_policies`
- `iam_groups`
- `iam_group_members`
- `iam_roles`
- `iam_role_trust_policies`
- `iam_temporary_sessions`

既存 table に対する追加:

- `machine_clients.public_id UUID NOT NULL DEFAULT uuidv7()`
- `machine_clients_public_id_key` unique index

方針:

- policy は immutable version として保存し、attachment は active version を指す
- policy document は JSONB で保存し、write 時に schema validation する
- disabled policy は評価対象から外す
- attachment には tenant ID、principal type、principal ID、policy version ID、boundary flag を持たせる
- attachment の group principal は `iam_groups` のみを指す。Drive group / Dataset group は attachment 先にしない
- tenant boundary policy は tenant ごとに 0 または 1 個から開始する
- resource policy は resource owner table に埋め込まず、resource type / resource ID / policy version ID で別管理する
- runtime の評価結果は既存の `audit_events` に metadata として保存する。別 table は初期実装では作らない
- `audit_events.actor_machine_client_id` は既存どおり `machine_clients.id` への FK とし、audit metadata には `machine_clients.public_id` を併記する

policy simulation や high-volume debug で statement 単位の詳細履歴が必要になった場合だけ、後続 migration で `iam_evaluation_details` を追加する。その場合も `audit_events.public_id` または `request_id` と関連付け、監査の source of truth は `audit_events` に残す。

### Service

新しい service の候補:

- `IAMPolicyService`: CRUD、versioning、validation
- `IAMAttachmentService`: principal / role / tenant boundary への attachment 管理
- `IAMRoleService`: role と trust policy、temporary session 発行
- `IAMPolicyEvaluator`: runtime evaluation

API handler から policy JSON を直接評価しない。operation 層は action、resource ARN、context を組み立て、service 層に評価を委譲する。

評価時は policy / attachment / active version を request ごとに DB から全量取得しない。Phase 1 で cache key と invalidation 単位を設計し、Phase 3 runtime integration までに tenant ID、principal type、principal public ID、policy version ID を含む cache を導入する。policy version activation、attachment 変更、principal group membership 変更、machine client disable で invalidation する。

`IAMPolicyEvaluator` は短い timeout を持ち、timeout / cache corruption / validator mismatch は fail-closed にする。fail-closed の結果は `evaluator_error_class` として audit metadata と metrics に残す。

### API

初期 API は tenant admin surface に限定し、現行の `requireAdminTenantID` と同じく global `tenant_admin` または対象 tenant の `tenant_admin` を要求する。Phase 2 の policy CRUD / simulation は既存 tenant admin guard だけで守り、IAM 風 policy による IAM 管理 API 自体の認可は runtime integration 後の別フェーズに回す。

```text
GET    /api/v1/admin/tenants/{tenantSlug}/iam/policies
POST   /api/v1/admin/tenants/{tenantSlug}/iam/policies
GET    /api/v1/admin/tenants/{tenantSlug}/iam/policies/{policyId}
POST   /api/v1/admin/tenants/{tenantSlug}/iam/policies/{policyId}/versions
POST   /api/v1/admin/tenants/{tenantSlug}/iam/policy-attachments
DELETE /api/v1/admin/tenants/{tenantSlug}/iam/policy-attachments/{attachmentId}
POST   /api/v1/admin/tenants/{tenantSlug}/iam/simulate
```

`simulate` は運用前の検証用で、principal、action、resource、context を入力し、どの statement が一致したかを返す。secret や private token を受け取らない。

External / M2M からの policy 管理 API は初期実装では提供しない。

## OpenFGA との責務境界

IAM 風レイヤーは OpenFGA を置き換えない。

OpenFGA が担当し続けるもの:

- Drive file / folder / workspace の owner / editor / viewer
- folder inheritance
- group member relation
- share link relation と expiration condition
- Dataset / Work Table / Data Pipeline の resource permission relation

IAM 風レイヤーが担当するもの:

- operation の大枠の許可 / 拒否
- M2M client や external client の action 制限
- tenant boundary や emergency deny
- IP、auth method、support access、time window など request context 条件
- resource policy による cross-principal access の明示

Drive download の例:

```text
1. Browser session を検証
2. active tenant guard を通す
3. active tenant と file tenant を DB で確認
4. feature gate と file state を確認
5. IAM-like evaluator で drive:DownloadFile を評価
6. OpenFGA で file can_download を評価
7. signed URL または file stream を返す
```

この順序により、tenant boundary や emergency deny は OpenFGA relation より前に効く。一方、IAM 風 policy が `drive:DownloadFile` を Allow しても、OpenFGA の `can_download` が通らなければ download はできない。

## 段階的実装計画

### Phase 1. Policy document と evaluator skeleton

- JSON schema、Go type、validator を追加する
- action catalog を作り、API operation / IAM action / OpenFGA relation / 既存 route scope の対応を固定する
- action / resource ARN parser を追加する
- Principal JSON schema と canonical key を固定する
- statement matching、wildcard matching、condition matching を実装する
- explicit Deny、implicit Deny、Allow、boundary の unit test を追加する
- evaluator timeout、fail-closed error class、cache key / invalidation 単位を設計する
- runtime integration はまだ行わず、simulate service だけで検証する

### Phase 2. DB と tenant admin API

- policy / version / attachment / resource policy / group / role 用 migration を追加する
- `machine_clients.public_id` migration を追加する
- sqlc query を追加する
- tenant admin API で policy CRUD と attachment CRUD を提供する
- `simulate` endpoint を追加する
- OpenAPI artifact と frontend 生成 client を更新する

### Phase 3. Browser API integration

- Drive と Dataset の read 系 operation から段階的に IAM 風評価を挿入する
- 既存の active tenant / tenant role / entitlement / resource state guard は維持し、IAM 風評価を追加の AND 条件にする
- deny / allow / boundary / evaluator unavailable の error mapping を固定する
- audit event に evaluation decision、matched policy IDs、matched statement SID を残す
- feature flag で tenant ごとに有効化できるようにする

### Phase 4. External / M2M integration

- External API の route-level scope と IAM 風 action を対応付ける
- External API は provider role、scope prefix、route-level scope を維持しつつ、追加で IAM 風評価を行う
- machine client の `allowed_scopes` を維持しつつ、追加で policy attachment を評価する
- M2M Drive / Dataset 操作では `machine_client` principal と tenant boundary を評価する
- session policy 相当の temporary session を role assumption に接続する

### Phase 5. Operations hardening

- policy drift / invalid policy / disabled attachment の metrics を追加する
- evaluation cache の hit / miss / invalidation metrics と timeout metrics を追加する
- policy simulation UI を tenant admin に追加する
- emergency deny policy の runbook を作る
- policy evaluation audit の retention と search を整える
- high risk action には deny-first の production checklist を追加する

## テスト・運用

### Unit tests

- invalid JSON / unknown version / missing required field
- exact action match
- wildcard action match
- resource ARN exact match
- resource ARN wildcard match
- principal match for resource policy
- missing context key condition mismatch
- `StringEquals` / `StringLike` / `Bool` / `IpAddress` / date condition
- explicit Deny wins
- boundary narrows Allow
- session policy narrows assumed role
- Principal JSON canonical key validation
- evaluator timeout returns fail-closed result

### Integration tests

- Browser API with missing existing tenant role is rejected before IAM evaluation
- Browser user with Allow can pass IAM evaluation but still needs OpenFGA
- Browser user with OpenFGA permission is blocked by explicit Deny
- platform admin is still blocked by IAM explicit Deny on an IAM-integrated action
- External bearer without route-level scope is rejected before IAM evaluation
- External bearer with provider role and route-level scope is blocked by IAM Deny
- M2M token outside `allowed_scopes` is rejected before IAM evaluation
- M2M registered client with valid scopes is blocked when policy does not Allow action
- tenant boundary blocks cross-tenant ARN even with permissive identity policy
- resource tenant mismatch returns not found before policy detail leaks

### Smoke / runbook

- policy creation and version activation
- attachment to user / machine client
- simulation with matched statement output
- emergency deny rollout and rollback
- evaluator disabled / unavailable behavior
- OpenFGA unavailable with IAM Allow still returns fail-closed `503`

### Observability

Metrics:

- `iam_policy_evaluations_total{decision, surface, service, action}`
- `iam_policy_evaluation_duration_seconds{surface, service}`
- `iam_policy_invalid_total{reason}`
- `iam_policy_denies_total{deny_type, service, action}`

Audit metadata:

- principal type and public ID
- actor user public ID / subject user public ID when support access is active
- machine client public ID in metadata, while `audit_events.actor_machine_client_id` remains the internal FK
- tenant slug / tenant public ID
- action
- resource ARN
- final decision
- deny type
- matched policy IDs
- matched statement SIDs
- evaluator error class

## 明示的な非対象

初期実装では次を扱わない。

- AWS IAM API 互換
- AWS ARN 互換
- AWS policy simulator 互換
- `NotAction` / `NotResource` / `NotPrincipal`
- SCP、permission set、IAM Identity Center 相当の完全再現
- 既存 OpenFGA model の置き換え
- すべての API を一度に IAM 風 evaluator へ移行すること
- Phase 3 / Phase 4 で既存 tenant role、External route scope、M2M `allowed_scopes` を削除または緩和すること
- policy JSON に secret、token、signed URL を保存すること

## 追加調査候補

実装前に深掘りする優先度:

1. Drive / Dataset / Data Pipeline / Admin / M2M の action catalog を Phase 1 blocker として作る。
2. Resource ARN と既存 public ID の対応表を作る。
3. 既存 guard、IAM action、OpenFGA relation、entitlement の matrix を API operation ごとに作る。
4. platform admin、support access、M2M の evaluation context を固定する。
5. tenant admin UI の policy editor / simulator の最小 UX を決める。
6. emergency deny policy の production runbook を作る。
7. OpenFGA check と IAM 風 evaluation の audit event を統合する。
