# Account / IAM GUI Gap Implementation Plan

## 目的

`ACCOUNT_IAM_GROUP_IMPLEMENTATION_PLAN.md` の「GUI 対応状況」で未対応または一部対応とした IAM API を、tenant admin / platform admin が安全に使える GUI として完成させる。

この計画では、単に API を画面から呼べるようにするだけではなく、IAM の概念を理解しやすくし、誤操作を減らし、レビューと修復を日常運用に乗せることを優先する。

## 外部 IAM GUI 調査メモ

### Google Cloud IAM

Google Cloud IAM は、resource に対して principal と role binding を管理する構造を中心にしている。

参考:

- `https://cloud.google.com/iam/docs/granting-changing-revoking-access`
- `https://cloud.google.com/iam/docs/policy-types`
- `https://cloud.google.com/iam/docs/conditions-overview`

観察した UI / UX パターン:

- IAM ページで project / folder / organization を選び、その resource に対する principal と role を行単位で編集する。
- `Grant Access` から principal を入力し、role を検索して追加する。
- role は role name、product、permission、job function で探せるようにしている。
- inherited role は現在の resource 画面では直接編集できず、付与元 resource へ誘導する。
- condition は role binding の追加オプションとして扱い、通常の role 付与フローから一段深い編集にしている。
- allow policy、deny policy、principal access boundary policy など、policy type を分けて説明している。

HaoHao への示唆:

- 権限は「誰に」「何を」「どこへ」「なぜ」の 4 点で見せる。
- 継承や外部 source 由来の権限は、現在画面で変更できない理由と変更場所を明示する。
- role / action は検索可能にし、説明文、risk level、対象 resource type を併記する。
- condition は最初から巨大な式編集にせず、期限、IP / network、時間帯などの preset UI から始める。

### AWS IAM Identity Center / Access Analyzer

AWS IAM Identity Center は、user / group、permission set、account assignment を分け、assignment 作成を step wizard にしている。

参考:

- `https://docs.aws.amazon.com/singlesignon/latest/userguide/assignusers.html`
- `https://docs.aws.amazon.com/singlesignon/latest/userguide/howtoviewandchangepermissionset.html`
- `https://docs.aws.amazon.com/IAM/latest/UserGuide/access-analyzer-dashboard.html`
- `https://docs.aws.amazon.com/IAM/latest/UserGuide/access-analyzer-findings.html`

観察した UI / UX パターン:

- users / groups を選ぶ step、permission sets を選ぶ step、review and submit step を分ける。
- search box と selected users / groups の確認領域がある。
- permission set の detail から、どの account / user / group に適用されているかを逆引きできる。
- Access Analyzer は external / internal / unused access findings を summary dashboard と finding list で扱う。
- assignment 反映には時間がかかることを UI 上で説明する。

HaoHao への示唆:

- IAM group に権限を付ける操作は、対象選択、権限選択、条件設定、review の wizard にする。
- group detail、user detail、resource detail から同じ assignment を逆引きできるようにする。
- direct grant、sensitive permission、unused group、sync drift は dashboard と queue で扱う。
- OpenFGA / external IdP sync のような非同期処理は、pending / failed / repaired を明示する。

## HaoHao の GUI 設計方針

### 最優先の UX 原則

- IAM の主導線は group-based access に寄せる。user direct grant は「例外」または「移行対象」として扱う。
- 操作の開始点を 3 つに限定する。
  - `Groups`: group を作り、member / owner / permission を管理する。
  - `Users`: user が所属する group と effective permission を確認する。
  - `Governance`: direct grant、sensitive permission、unused group、drift を review / remediate する。
- platform admin と tenant admin の操作面を分ける。tenant admin 画面に platform group の操作を混ぜない。
- 「できない操作」は単に disabled にせず、理由と変更すべき場所を説明する。
- dangerous action は confirm dialog ではなく、影響 summary、対象件数、revoke / archive 後の結果を見せる。

### ヘルプアイコンと説明ダイアログ

複雑な概念の近くには `?` または `Info` icon button を置き、クリックで説明ダイアログを開く。

対象:

- Platform group と tenant group の違い。
- Group owner と tenant admin の違い。
- Tenant role binding、Drive binding、Data Access binding の違い。
- Direct grant と group inherited grant の違い。
- `pending_sync`、`sync_error`、`expired`、`revoked`、`member_removed` の意味。
- SCIM / Zitadel managed group が HaoHao 側で直接編集できない理由。
- Tenant policy allowlist の意味。
- Access review の decision / attestation / remediation の違い。
- Data Access OpenFGA drift と repair の意味。

説明ダイアログの要件:

- タイトルは概念名にする。
- 本文は 3 段落以内にする。
- 可能なら「この画面でできること」「この画面でできないこと」を分ける。
- related action がある場合は、対象画面への link button を置く。
- 開発者向け API 名や DB table 名は初期表示しない。必要な場合だけ expandable section に置く。

### 情報設計

`/iam` 配下を次の構造に整理する。

```text
/iam
  Overview
  Groups
    Tenant groups
    Platform / external groups
  Users
  Roles
  Assignments
  Governance
    Access review
    Direct grants
    Sensitive permissions
    Unused groups
    Sync health
  External identity
    SCIM groups
    Zitadel mappings
    Sync jobs
  Machine clients
  Support access
```

Tenant admin view では platform / external identity 管理を隠し、tenant に関係する group、assignment、review、sync health だけを表示する。

## 画面別対応計画

### 1. Group Detail の完成

対象 API:

- `PATCH /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}`
- `PATCH /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/members/{userPublicId}`
- tenant role / Drive / Data Access binding の条件 / 期限表示

実装内容:

- group metadata edit drawer を追加する。
- member row に expiry 表示と `Edit expiry` action を追加する。
- permission row に condition summary と expiry summary を表示する。
- binding 編集は初期実装では delete + recreate に寄せてもよいが、UI 上は「変更内容 preview」を必ず出す。
- source が `scim` / `zitadel` / `drive_group` / `dataset_permission_group` の group は read-only banner を出す。

UX 要件:

- group type、source、status の横に help icon を置く。
- read-only の場合は「なぜ編集できないか」と「どこで変更するか」を説明する。
- member expiry は date picker と `No expiry` checkbox にする。

### 2. Permission Attach Wizard の再設計

対象 API:

- tenant group binding APIs
- platform group binding APIs
- Drive binding APIs
- Data Access binding APIs

実装内容:

- 現在の permission attach 画面を step wizard にする。
  - Step 1: 対象 group の確認。
  - Step 2: permission kind を選ぶ。
  - Step 3: resource を検索 / 選択する。
  - Step 4: role / action を選ぶ。
  - Step 5: expiry / condition を設定する。
  - Step 6: review and submit。
- action catalog を role picker の primary data source にする。
- selected permissions の impact summary を表示する。
- duplicate / already attached / inherited permission は inline warning として表示する。

UX 要件:

- Google Cloud IAM の role search に近く、role name だけでなく action、resource type、risk level で検索できるようにする。
- AWS IAM Identity Center の assignment wizard に近く、最後に users / groups / permissions / resources の確認 step を置く。
- high-risk role は warning tone にし、step-up が必要な場合は submit 前に説明する。

### 3. Platform IAM Admin GUI

対象 API:

- `/api/v1/admin/iam/groups`
- `/api/v1/admin/iam/groups/{groupPublicId}/members`
- `/api/v1/admin/iam/groups/{groupPublicId}/owners`
- `/api/v1/admin/iam/groups/{groupPublicId}/bindings`
- `/api/v1/admin/iam/groups/{groupPublicId}/drive-bindings`
- `/api/v1/admin/iam/groups/{groupPublicId}/data-access-bindings`

実装内容:

- `/iam/platform/groups` を追加する。
- platform group list / create / detail / edit / archive を追加する。
- platform group detail には tenant policies、tenant role bindings、Drive bindings、Data Access bindings を tab で表示する。
- platform group binding wizard では tenant selector を最初に置く。
- platform system admin / superadmin のみ表示する。

UX 要件:

- tenant group 画面と visual pattern は揃えるが、scope badge を常に表示する。
- platform group は blast radius が大きいため、submit 前に affected tenants / resources を summary する。
- tenant admin から見えない理由を Help dialog に明記する。

### 4. SCIM / Zitadel Managed Group GUI

対象 API:

- SCIM group は read-only 表示中心。
- `/api/v1/admin/iam/groups/{groupPublicId}/tenant-policies`
- Zitadel identity mapping / sync / drift / repair APIs

実装内容:

- `/iam/external-identity` を追加する。
- tabs:
  - `SCIM groups`
  - `Zitadel mappings`
  - `Sync health`
- SCIM / Zitadel group list は source、external id、last synced at、member count、allowed tenants を表示する。
- tenant policy allowlist editor を追加する。
- sync health では drift count、last sync、sync error、repair action を表示する。

UX 要件:

- external source group は metadata / member を HaoHao で編集できないことを banner で説明する。
- allowlist は「この group に権限付与してよい tenant」を選ぶ画面として表現し、authorization binding とは分ける。
- sync repair は dry-run result を先に表示してから実行する。

### 5. Governance Report の分離画面

対象 API:

- `GET /api/v1/iam/tenants/{tenantSlug}/governance/direct-grants`
- `GET /api/v1/iam/tenants/{tenantSlug}/governance/sensitive-permissions`
- `GET /api/v1/iam/tenants/{tenantSlug}/governance/unused-groups`
- existing access review APIs

実装内容:

- `/iam/governance/direct-grants`
- `/iam/governance/sensitive-permissions`
- `/iam/governance/unused-groups`
- `/iam/sync-health`
- Access review は横断 queue として維持する。
- 各 report 画面から remediation action へ誘導する。

UX 要件:

- Dashboard には counts、priority、last reviewed、oldest finding を表示する。
- finding list は filter chips と saved filter を持つ。
- remediation は destructive action を即実行せず、impact preview を出す。
- Access Analyzer に近い summary dashboard を置き、finding type ごとの分布を見せる。

### 6. Join Request GUI

対象 API:

- `POST /api/v1/tenants/{tenantSlug}/iam/groups/{groupPublicId}/join-requests`
- `GET /api/v1/tenants/{tenantSlug}/iam/join-requests`
- `POST /api/v1/tenants/{tenantSlug}/iam/groups/{groupPublicId}/join-requests/{requestPublicId}/cancel`
- `GET /api/v1/iam/tenants/{tenantSlug}/groups/{groupPublicId}/join-requests`
- approve / reject APIs

実装内容:

- tenant member 向けに `/account/access-requests` を追加する。
- group list に `Request access` action を追加する。
- request dialog は reason、requested duration、business context を入力させる。
- group owner / tenant admin 向けに group detail の join request tab で approve / reject を実装する。
- approval 時には membership expiry を設定できるようにする。

UX 要件:

- requester には request status と cancel action を見せる。
- approver には requester、reason、target group、group permissions、risk summary を見せる。
- approve / reject 後に audit に残ることを明示する。

### 7. Sync Health / Drift Repair GUI

対象 API:

- Drive OpenFGA drift / repair
- Data Access OpenFGA drift / repair
- Zitadel / SCIM sync drift / repair

実装内容:

- `/iam/sync-health` に統合する。
- cards:
  - Drive authorization sync
  - Data Access authorization sync
  - External identity sync
  - Access review reminder job
- 各 card は status、last checked、drift count、pending sync count、last error、actions を表示する。
- repair 実行前に dry-run / preview を表示する。

UX 要件:

- `pending_sync` と `sync_error` の help dialog を置く。
- repair 後は result summary と affected bindings を表示する。
- admin が OpenFGA や Zitadel の内部用語を知らなくても判断できる文言にする。

## 実装フェーズ

### Phase UI-0: UX foundation

- `HelpIconButton` と `HelpDialog` component を追加する。
- IAM 用語説明 registry を作る。
- IAM table / empty state / status badge / impact summary の共通 component を整える。
- Playwright で help dialog、keyboard focus、dialog close、mobile layout を確認する。

完了条件:

- IAM 画面で同じ概念説明を再利用できる。
- help icon は keyboard 操作で開閉できる。
- dialog は mobile viewport で本文が溢れない。

実装メモ:

- `frontend/src/iam/help.ts` に IAM 用語説明 registry を追加する。
- `IamHelpIconButton` / `IamHelpDialog` を追加し、group detail と permission attach 画面で再利用する。
- `IamImpactSummary` を追加し、permission attach 画面で選択中の grant 数、権限種別、高リスク grant 数を表示する。
- agent-browser で desktop / mobile viewport の help dialog 表示、Escape close、impact summary 更新を確認する。

### Phase UI-1: Tenant group detail の不足補完

- group metadata edit。
- member expiry edit。
- permission row の condition / expiry 表示。
- join request approve / reject。

完了条件:

- tenant admin が group 管理の基本操作を GUI だけで完了できる。
- read-only group の理由が GUI で説明される。

実装メモ:

- group detail の Overview から local / active group の name、displayName、description、groupType を編集できるようにする。
- 外部管理または inactive group では read-only 理由を表示し、metadata / membership 操作を無効化する。
- members tab で member expiry の更新とクリアを行えるようにする。
- join requests tab で pending request の approve / reject と decision note 入力を行えるようにする。

### Phase UI-2: Permission wizard 改修

- tenant binding wizard を完成させる。
- role / action search を action catalog ベースにする。
- impact preview と help dialog を追加する。

完了条件:

- tenant role / Drive / Data Access binding を同じ UX で付与できる。
- high-risk permission が review step で明確に分かる。

実装メモ:

- 権限付与画面を Permission type / Target and role / Conditions / Review の 4 step wizard に再構成した。
- tenant role、Drive、Data Access を同じステッパーと review UX で扱い、選択済み grant がない場合は次 step を抑止する。
- Drive / Data Access では action catalog の `iamBindingKind`、`scopeType`、`iamRoleCode` に基づくロール候補とアクションプレビューを表示する。
- Review step に impact summary、選択 grant 一覧、high-risk warning を表示し、誤付与の確認ポイントを付与直前に集約した。
- help dialog は各 step の近くに配置し、閉じた dialog が DOM 上の操作対象に残らないようにした。

### Phase UI-3: Governance report 分離

- direct grants、sensitive permissions、unused groups の個別画面を追加する。
- access review から個別 finding detail へ遷移できるようにする。
- remediation preview を追加する。

完了条件:

- tenant admin が direct grant を見つけ、group binding へ移行する作業を GUI で完了できる。
- sensitive / unused finding が action 可能な queue になる。

実装メモ:

- Governance nav に Direct Grants、Sensitive Permissions、Unused Groups の個別画面を追加した。
- Direct Grants 画面では direct grant report API を使い、ユーザー単位の付与を一覧化して IAM group 移行導線を表示する。
- Sensitive Permissions / Unused Groups 画面では専用 report API を使い、finding list と remediation preview を並べて表示する。
- Access Review は `focus` query と `fingerprint` path に対応し、finding row から個別 detail URL へ遷移できるようにした。
- Sensitive / unused finding の次操作は Access Review queue に集約し、既存の decision / remediation panel を使って action できるようにした。

### Phase UI-4: Platform / external identity admin

- platform group 画面を追加する。
- SCIM / Zitadel managed group の read-only list と tenant policy allowlist を追加する。
- Zitadel mapping / sync health を追加する。

完了条件:

- platform admin が platform group と external managed group の tenant allowlist / binding を GUI で管理できる。
- tenant admin と platform admin の画面責務が混ざらない。

実装メモ:

- `/iam/platform-groups` を追加し、platform-scoped group の一覧、作成、tenant policy allowlist 編集を tenant IAM group 画面から分離した。
- Platform group detail 側では tenant allowlist を「この group に binding してよい tenant」の安全境界として表示し、binding そのものとは分けた。
- SCIM / Zitadel など外部管理 source の group は managed groups として read-only 表示し、HaoHao 側で直接編集できない理由を表示する。
- `/iam/external-identity` を追加し、Zitadel role / tenant mapping、sync health、drift item、repair action を platform admin 用の画面に集約した。
- Tenant admin 用の group / governance 画面には platform group 管理と外部 ID repair を混ぜず、責務境界をナビゲーション上でも分離した。

### Phase UI-5: Join request self-service

- tenant member の request access / cancel / my requests を追加する。
- group owner / tenant admin の approve / reject を完成させる。
- approval 時の expiry 設定を追加する。

完了条件:

- tenant member が自分で access request を作成、追跡、取消できる。
- approver が group の既存 permission と request 理由を見て判断できる。

実装メモ:

- `/iam/join-requests` を追加し、tenant member が group を選択して参加理由と希望期限を添えて access request を作成できる self-service 画面を用意した。
- 同画面で自分の join request を status 別に確認し、pending request は GUI から取消できるようにした。
- IAM group detail の join requests タブに申請理由と希望期限を表示し、group owner / tenant admin が既存 permission タブと照合しながら approve / reject できるようにした。
- 希望期限と権限概念の近くに help icon を配置し、複雑な判断点を画面近くで確認できるようにした。
- `npm run build` と agent-browser で `/iam/join-requests`、group detail join requests タブ、mobile viewport を確認した。

### Phase UI-6: Sync health / repair

- Drive / Data Access / external identity sync health を統合する。
- Data Access OpenFGA drift / repair GUI を追加する。
- repair preview と result summary を追加する。

完了条件:

- admin が GUI から drift を確認し、影響を理解して repair できる。
- sync error が権限不整合として放置されにくくなる。

実装メモ:

- `/iam/sync-health` を追加し、Drive OpenFGA、Data Access OpenFGA、External Identity の sync health を 1 画面で確認できるようにした。
- Drive / Data Access は tenant admin scope、External Identity は platform admin scope として個別に読み込み、片方が権限不足でも他の health check を阻害しない構成にした。
- 各 card で drift 件数、status、正本、dry-run preview、repair action、repair result summary を表示する。
- Data Access OpenFGA drift / repair API を frontend API wrapper に追加し、GUI から修復を実行できるようにした。
- 権限不足や service error で確認できない sync target は `unavailable` として表示し、clean と誤認しないようにした。
- `syncHealth` help icon を画面上部に置き、drift / repair の意味を近くで確認できるようにした。
- `npm run build` と agent-browser で `/iam/sync-health`、help dialog、mobile viewport を確認した。

### Phase UI-7: Documentation reconciliation

- `ACCOUNT_IAM_GROUP_IMPLEMENTATION_PLAN.md` の GUI 対応表を最新コードに合わせて更新する。
- 実装済み、部分対応、意図的な GUI 非対象を分ける。
- `/iam/governance/sync-health` という古い表記は実 route の `/iam/sync-health` に統一する。

実装メモ:

- GUI 対応状況では generated client の存在だけを対応扱いせず、view / frontend API wrapper から呼ばれているかで判定する。
- SCIM `/Groups` CRUD は IdP / SCIM client 用 API のため、ブラウザ GUI 非対象として明記した。
- reminder job は notification 表示まで GUI 対応、interval / stale days 設定は env 管理として残事項に整理した。

### Phase UI-8: Platform group full admin

- `/iam/platform-groups` を master-detail 画面として拡張する。
- platform group の metadata update / archive、member / owner の add / remove、member expiry 更新を追加する。
- external source group は read-only とし、編集できない理由を画面に表示する。

実装メモ:

- `frontend/src/api/platform-iam.ts` に platform group CRUD、members、owners、expiry wrapper を追加した。
- `frontend/src/views/IamPlatformGroupsView.vue` に Overview / Members / Owners / Tenant allowlist / Bindings tab を追加した。
- group archive 前に impact summary と confirmation を表示し、誤操作を避ける。

### Phase UI-9: Platform binding wizard

- local platform group の tenant role / Drive / Data Access binding を GUI から作成・削除できるようにする。
- SCIM / Zitadel 由来 group の tenant allowlist は、外部 managed group 専用の安全境界として扱う。
- 操作前に tenant、resource、role、expiry を同じ場所で確認できるようにする。
- allowlist と binding の違いを UI 近くで説明する。

実装メモ:

- Bindings tab に tenant role、Drive、Data Access の追加フォームと既存 binding 一覧を追加した。
- tenant allowlist API は backend 仕様通り SCIM / Zitadel 由来 group だけで呼び、local group では表示しない。
- resource selector は初期実装では public ID 入力とし、検索 UI は後続改善に残す。
- complex condition は raw editor を出さず、期限を最初の安全な条件として扱う。

### Phase UI-10: External identity / Zitadel mapping admin

- `/iam/external-identity` で Zitadel role mapping、tenant mapping、group import を管理できるようにする。
- sync / drift / repair と mapping 管理を同じ画面に置き、外部 ID の正本が Zitadel であることを説明する。

実装メモ:

- `frontend/src/api/platform-iam.ts` に create / revoke role mapping、create / revoke tenant mapping、group import wrapper を追加した。
- `frontend/src/views/IamExternalIdentityView.vue` に mapping 作成フォーム、取消 action、group import form を追加した。
- drift item の `yes/no` 表示を i18n 済みの enabled / disabled 表示へ変更した。

### Phase UI-11: Join approval expiry

- join request approve 時に、承認者が membership expiry を上書きできるようにする。
- 未指定時は既存通り request の `requestedExpiresAt` を採用する。

実装メモ:

- `IAMGroupJoinRequestDecisionBody` / `IAMGroupJoinRequestDecisionInput` に `approvedExpiresAt` を追加した。
- `IAMGroupService.decideJoinRequest` は approve 時に `approvedExpiresAt` があれば優先し、なければ `requestedExpiresAt` を使う。
- group detail の join requests tab に承認期限入力を追加した。

### Phase UI-12: Direct grant migration guidance

- direct grants report で、group-based access へ移す手順を画面上に表示する。
- 自動 revoke がない grant は手動 follow-up として残す前提を明示する。

実装メモ:

- `/iam/governance/direct-grants` の detail panel に migration steps を追加した。
- 次操作は IAM groups 画面へ誘導し、継続アクセスを group binding に移す流れを説明する。

## 優先順位

1. `Phase UI-0` から `Phase UI-12` まで実装済み。
2. 次の改善候補は resource selector の検索化、既存 binding の inline edit、reminder 設定 GUI である。
3. いずれも API 呼び出しの露出よりも、誤操作を減らす review / impact summary を優先する。

## 非目標

- SCIM `/Groups` 自体をブラウザから作成 / 更新 / 削除する画面は作らない。SCIM client / IdP が source of truth である。
- raw OpenFGA tuple editor は作らない。admin は drift / repair と permission explanation だけを扱う。
- condition の raw expression editor は初期実装では作らない。preset UI で表現できない条件は後続にする。
- reminder interval / stale days の GUI 設定は初期実装では作らない。現状は env / job 設定を source of truth とする。

## 検証

- `npm --prefix frontend run build`
- IAM 主要画面の Playwright E2E
  - group create / edit / archive
  - member add / remove / expiry edit
  - tenant role / Drive / Data Access binding wizard
  - platform group overview / members / owners / tenant allowlist / bindings
  - external identity mapping create / revoke / import / sync / repair
  - join request approve with approved expiry
  - direct grant migration guidance
  - effective permission explanation
  - access review decision / attestation / remediation
  - join request create / approve / reject
  - help dialog open / close / keyboard navigation
- mobile viewport screenshot check
  - `/iam/groups`
  - `/iam/groups/{groupPublicId}`
  - `/iam/groups/{groupPublicId}/permissions/new`
  - `/iam/governance/access-review`
  - `/iam/sync-health`

## 参照

- `./ACCOUNT_IAM_GROUP_IMPLEMENTATION_PLAN.md`
- `./IAM_GROUP_AUTHORIZATION_PROPOSAL.md`
- `./AUTH_AUTHZ_CURRENT_STATE.md`
- Google Cloud IAM: `https://cloud.google.com/iam/docs/granting-changing-revoking-access`
- Google Cloud IAM policy types: `https://cloud.google.com/iam/docs/policy-types`
- Google Cloud IAM conditions: `https://cloud.google.com/iam/docs/conditions-overview`
- AWS IAM Identity Center assignments: `https://docs.aws.amazon.com/singlesignon/latest/userguide/assignusers.html`
- AWS IAM Identity Center permission sets: `https://docs.aws.amazon.com/singlesignon/latest/userguide/howtoviewandchangepermissionset.html`
- AWS IAM Access Analyzer dashboard: `https://docs.aws.amazon.com/IAM/latest/UserGuide/access-analyzer-dashboard.html`
- AWS IAM Access Analyzer findings: `https://docs.aws.amazon.com/IAM/latest/UserGuide/access-analyzer-findings.html`
