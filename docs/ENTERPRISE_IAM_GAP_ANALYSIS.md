# Enterprise IAM Gap Analysis

## 目的

この文書は、HaoHao の認証・承認・認可・アカウント管理まわりを B2B / Enterprise SaaS の観点で点検し、実装済みの強み、不足している機能、優先して埋めるべき gap を整理する。

対象は次の領域である。

- Human authentication: password login、OIDC login、MFA、step-up、session
- Enterprise federation: tenant ごとの SSO、domain verification、OIDC / SAML
- Provisioning: SCIM、group sync、deactivation、reconcile
- Authorization: global role、tenant role、resource-level authorization、policy
- Account governance: session revoke、device、support access、audit
- Service account / M2M: machine client、scope、credential lifecycle

この文書は調査・分析メモであり、DB migration や API 実装の詳細設計ではない。個別の実装計画は、ここで示す優先度に沿って別タスクとして作る。

## 現状サマリ

HaoHao は enterprise IAM の土台として、すでに次を持っている。

| 領域 | 現状 |
| --- | --- |
| Browser auth | local password login、Zitadel OIDC browser login、Cookie session、CSRF、logout、session refresh |
| Account | profile 更新、password change / reset、email change / verification、auth mode に応じた capability 表示 |
| Tenant | active tenant selector、tenant role、tenant admin API/UI、tenant invitation |
| IdP integration | Zitadel OIDC、bearer API、provider group grammar `tenant:<slug>:<role>` による tenant membership sync |
| Provisioning | SCIM `/Users`、user upsert / list / get / replace / patch / deactivate、reconcile scheduler |
| Service account | machine client CRUD、registered M2M token verification、allowed scope |
| Authorization | `AuthzService` による global role / tenant role / active tenant、OpenFGA による Drive resource authorization |
| Governance | audit events、support access、tenant entitlements、tenant settings、rate limit、data export |
| API surfaces | browser / external / M2M / SCIM / docs の surface 分離と OpenAPI split |

主な根拠:

- `IMPL.md` の `Auth / tenant / M2M` セクション
- `backend/internal/api/session.go`
- `backend/internal/api/account.go`
- `backend/internal/api/oidc.go`
- `backend/internal/api/scim.go`
- `backend/internal/api/machine_clients.go`
- `backend/internal/service/authz_service.go`
- `.env.example`

現状は、single-tenant 風の SaaS ではなく、tenant-aware B2B SaaS の基礎として十分に強い。一方で、enterprise customer が自社の IdP、MFA、SCIM group、session、service account、policy を self-service で運用するにはまだ不足がある。

## 外部基準から見た評価軸

この分析では、次の公式資料を基準にする。

- NIST SP 800-63-4 Digital Identity Guidelines  
  https://pages.nist.gov/800-63-4/
- NIST SP 800-63B-4 Authentication and Authenticator Management  
  https://pages.nist.gov/800-63-4/sp800-63b.html
- OWASP ASVS 5.0 taxonomy  
  https://cornucopia.owasp.org/taxonomy/asvs-5.0
- OWASP ASVS 5.0 Session Management  
  https://cornucopia.owasp.org/taxonomy/asvs-5.0/07-session-management
- RFC 7643 SCIM Core Schema  
  https://www.rfc-editor.org/rfc/rfc7643.html
- RFC 7644 SCIM Protocol  
  https://www.rfc-editor.org/rfc/rfc7644
- OpenID Connect Core 1.0  
  https://openid.net/specs/openid-connect-core-1_0-18.html
- OASIS SAML 2.0  
  https://www.oasis-open.org/standard/saml/
- OASIS SAML 2.0 Technical Overview  
  https://docs.oasis-open.org/security/saml/Post2.0/sstc-saml-tech-overview-2.0.html

評価軸は次の通り。

| 軸 | 期待される状態 |
| --- | --- |
| Authentication assurance | MFA / phishing-resistant MFA / reauthentication / authenticator lifecycle を扱える |
| Federation | tenant ごとに IdP を接続し、domain と policy に基づいて SSO を強制できる |
| Provisioning | Users だけでなく Groups と discovery endpoint を持ち、IdP 側 lifecycle と整合する |
| Session governance | session lifetime、concurrent session、revoke、deactivation 時の termination を説明・実行できる |
| Authorization governance | role だけでなく resource、condition、deny、boundary、decision audit を扱える |
| Service account governance | machine client の owner、scope、credential lifecycle、last used、rotation、expiry を管理できる |
| Auditability | identity event、policy decision、admin action、support access を調査可能な形で残せる |

## Gap 1: MFA / Step-up / 認証強度の伝播

### 現状

- OIDC login は Zitadel に委任されている。
- `AuthzService` は user、global role、tenant role、active tenant を解決する。
- `AuthContext` は provider、subject、authorized party、scope、group、role を持つ。
- account password change / email change / support access / Drive break-glass / tenant admin / data export など、高リスク操作は複数存在する。

### 不足

- `amr`、`acr`、`auth_time` のような OIDC authentication strength 情報が `AuthContext` や session record に保存されていない。
- MFA 済み session と password-only / low assurance session を HaoHao 側で区別できない。
- 高リスク操作に step-up reauthentication を要求できない。
- 「MFA 必須 tenant」「phishing-resistant MFA 必須 tenant」「support access 開始時は再認証必須」のような policy を表現できない。

### なぜ重要か

NIST SP 800-63B-4 は authentication assurance level、reauthentication、authenticator lifecycle を重視している。OWASP ASVS 5.0 でも、sensitive account attribute の変更前に full re-authentication を要求する項目がある。Enterprise customer は、管理操作やデータ export に対して MFA / step-up を要求することが多い。

### 推奨実装

- OIDC ID token / UserInfo から `amr`、`acr`、`auth_time` を取り込み、session metadata に保存する。
- `service.AuthContext` に `AuthenticationMethods []string`、`AuthenticationContextClass string`、`AuthenticatedAt time.Time` 相当を追加する。
- `SessionService` に `RequireRecentAuthentication(maxAge)` と `RequireMFA()` のような helper を追加する。
- 高リスク操作に step-up guard を段階導入する。
  - password / email change
  - tenant role grant / revoke
  - tenant data export download
  - support access start
  - Drive break-glass start
  - webhook secret rotate
  - machine client create / update / disable
- tenant settings に `requireMFAForAdminActions`、`requireMFAForDataExport`、`stepUpMaxAgeSeconds` のような policy を追加する。
- step-up redirect は Zitadel の prompt / acr values を使う。local auth mode では password re-entry を step-up として扱う。

### 優先度

P0。Enterprise readiness の中核であり、後続の support access、break-glass、data export、machine client governance の安全性に直結する。

## Gap 2: Tenant ごとの Enterprise SSO / Domain Verification

### 現状

- `.env` ベースの単一 Zitadel 設定がある。
- `GET /api/v1/auth/settings` は現在の auth mode と Zitadel issuer/client ID を返す。
- tenant membership は provider group grammar `tenant:<slug>:<role>` から同期できる。
- tenant admin UI は tenant settings、memberships、invitations を扱う。

### 不足

- tenant ごとの IdP 接続設定がない。
- verified domain に基づく IdP routing がない。
- tenant admin が自社 IdP を登録・検証・有効化する self-service UI がない。
- SSO 必須化、local password fallback 禁止、JIT provisioning 可否、claim mapping、role mapping を tenant policy として管理できない。
- SAML Service Provider としての endpoint / metadata / certificate lifecycle がない。

### なぜ重要か

Enterprise customer は、自社 domain の user を自社 IdP で認証し、退職・異動・MFA policy を IdP 側で統制したい。大企業では OIDC に加えて SAML 2.0 を要求されることも多い。OASIS SAML 2.0 は Web Browser SSO Profile を定義しており、SAML IdP しか提供しない顧客への対応には SP 実装が必要になる。

### 推奨実装

- tenant identity provider table を追加する。
  - tenant ID
  - provider type: `oidc` / `saml`
  - display name
  - status: `draft` / `verified` / `active` / `disabled`
  - issuer / metadata URL / JWKS URL / SAML metadata
  - client ID / encrypted client secret
  - claim mapping
  - role mapping
  - JIT provisioning setting
  - SSO enforcement setting
- tenant verified domain table を追加する。
  - domain
  - verification method: DNS TXT
  - verification token hash
  - status
  - verified at
- login start flow を email domain / tenant hint / verified domain で IdP routing できるようにする。
- tenant admin UI に SSO setup wizard を追加する。
- SAML は最初から高度な全機能を狙わず、SP-initiated Web Browser SSO、signed assertions、metadata import/export、certificate rotation から始める。
- `AUTH_MODE=zitadel` の global setting は platform default とし、tenant IdP がある場合は tenant routing を優先する。

### 優先度

P0。B2B / Enterprise の商談で最も早く問われる機能の一つであり、SCIM / MFA / domain policy と密接に関係する。

## Gap 3: SCIM Groups / Discovery Endpoint

### 現状

- SCIM `/Users` がある。
- create / list / get / replace / patch / delete に相当する user lifecycle を扱える。
- SCIM bearer audience と required scope が設定できる。
- group value を user input に含め、role / tenant membership sync に利用できる。

### 不足

- SCIM `/Groups` がない。
- `/ServiceProviderConfig`、`/ResourceTypes`、`/Schemas` がない。
- group membership の source of truth として IdP group を明示的に保存・diff・監査する仕組みが弱い。
- IdP 側 group rename / delete / membership removal の挙動が customer に説明しづらい。

### なぜ重要か

RFC 7643 は User と Group を core resource として定義している。RFC 7644 は `/Schemas`、`/ResourceTypes`、`/ServiceProviderConfig` などの discovery endpoint を定義している。Okta、Microsoft Entra ID、Google Workspace などの enterprise provisioning では、Groups と discovery endpoint の有無が連携品質に影響する。

### 推奨実装

- SCIM discovery endpoints を追加する。
  - `GET /api/scim/v2/ServiceProviderConfig`
  - `GET /api/scim/v2/ResourceTypes`
  - `GET /api/scim/v2/Schemas`
- SCIM Groups を追加する。
  - `POST /Groups`
  - `GET /Groups`
  - `GET /Groups/{id}`
  - `PUT /Groups/{id}`
  - `PATCH /Groups/{id}`
  - `DELETE /Groups/{id}`
- SCIM group table と membership table を追加し、provider group external ID と local role / tenant mapping を分離する。
- group から tenant role への mapping は、既存の `tenant:<slug>:<role>` grammar 互換を維持しつつ、将来は tenant admin UI で explicit mapping できるようにする。
- SCIM user deactivation 時は session termination と tenant membership inactive 化を連動させる。

### 優先度

P1。Users だけでも最小 provisioning はできるが、大企業導入では Groups と discovery がないと運用負荷が高い。

## Gap 4: Session Governance / Device Governance

### 現状

- Redis-backed session、CSRF、session refresh、logout がある。
- `SESSION_TTL` を設定できる。
- Drive sync device は Drive 領域で登録・revoke・remote wipe を持つ。
- support access では banner と audit がある。

### 不足

- user が自分の active sessions を一覧・終了できない。
- admin が user の session を terminate できない。
- password change / password reset / email change / SCIM deactivate / role revoke 時に active session をどう扱うかの policy が明確でない。
- concurrent session limit がない。
- session に device name、IP、user agent、created at、last seen、auth strength を表示する UX がない。
- Drive sync device と browser session device が別物として存在し、全体 device inventory として見えない。

### なぜ重要か

OWASP ASVS 5.0 は session lifetime、concurrent session、federated session coordination、session termination、disabled account の session termination を検証項目としている。Enterprise customer は退職・端末紛失・権限変更時に「今ある access を止められるか」を確認する。

### 推奨実装

- Redis session store に index を追加し、user ID から active sessions を列挙できるようにする。
- account UI に session list を追加する。
  - current session
  - created at
  - last seen at
  - IP / user agent
  - auth method / MFA state
  - revoke button
- tenant / platform admin API に user session termination を追加する。
- `SessionService` に次を追加する。
  - revoke current session
  - revoke all other sessions
  - revoke all sessions for user
  - revoke sessions older than auth event
- SCIM deactivate と tenant membership revoke 時に session invalidation policy を適用する。
- session lifetime と inactivity timeout を分ける。現状の `SESSION_TTL` は absolute lifetime として扱い、inactivity timeout を別設定にする。
- Drive sync device は Drive product surface として残しつつ、account security UI から device / session / sync device を横断表示できるようにする。

### 優先度

P0。MFA / step-up と並ぶ account security の基礎であり、SCIM deprovisioning と強く結びつく。

## Gap 5: Authorization Governance / Policy Unification

### 現状

- global role と tenant role がある。
- Drive は OpenFGA で file / folder / workspace / group / share link relation を扱う。
- Dataset / Data Pipeline / Drive の一部には resource permission や admin boundary がある。
- `docs/IAM_LIKE_AUTHORIZATION_PLAN.md` に IAM 風 policy layer の計画がある。

### 不足

- Drive 以外の業務 API で横断的な resource-level policy が統一されていない。
- explicit deny、permission boundary、condition key、emergency deny を runtime で評価する基盤は未実装。
- policy decision log がない。
- support access、break-glass、machine client、external bearer、browser session を同じ action/resource モデルで説明できない。
- tenant admin が「誰が何にアクセスできるか」を横断的に確認する access review UI がない。

### なぜ重要か

Enterprise の認可は、単純な role だけでは説明しきれない。管理者には tenant role があるが file body は読めない、support agent は理由付き session 中だけ代理操作できる、machine client は scope と tenant boundary に制限される、というように、複数の guard を整合的に説明・監査する必要がある。

### 推奨実装

- `docs/IAM_LIKE_AUTHORIZATION_PLAN.md` を実装計画の正本として進める。
- 初期 integration 対象は high-risk / cross-surface API に限定する。
  - tenant role grant / revoke
  - tenant data export create / download
  - machine client create / update / disable
  - webhook secret rotate
  - Drive break-glass
  - external Drive API
- policy evaluation result を audit metadata に残す。
  - action
  - resource
  - principal
  - allow / deny
  - matched policy ID / statement ID
  - reason code
- OpenFGA は resource relation、IAM-like policy は cross-surface condition / explicit deny / boundary として責務分離する。
- tenant admin UI に access review / policy preview を追加する。

### 優先度

P1。既存 guard は機能しているため緊急ではないが、enterprise governance と M2M 拡張を進める前に必要になる。

## Gap 6: M2M / Service Account Governance

### 現状

- machine client CRUD がある。
- M2M token は registered machine client、provider client ID、allowed scope、audience、required scope prefix で検証される。
- `IMPL.md` では、M2M / external bearer 用の TODO / Customer Signals API は未追加と明記されている。

### 不足

- machine client に stable public ID がない。
- owner、created by、last used、last IP、last user agent、credential expiry、rotation due、disabled reason が不足している。
- secret / private key / certificate lifecycle を HaoHao 側で管理しない。
- tenant-scoped service account と platform-scoped service account の境界が明確でない。
- M2M 用の業務 API surface が限定的で、scope taxonomy がまだ薄い。
- machine client の access review、unused client detection、emergency disable がない。

### なぜ重要か

Enterprise customer は CI/CD、ETL、DWH、SIEM、DLP、eDiscovery、監査 export などで service account を使う。Human user と違い、credential が長寿命になりやすく、owner 不明・未使用・過剰権限が問題になりやすい。

### 推奨実装

- `machine_clients` に public ID と governance metadata を追加する。
- credential model を追加する。
  - type: client secret / private key JWT / mTLS certificate
  - key ID
  - created at
  - expires at
  - rotated at
  - last used at
  - status
- machine client UI に last used、owner、expiry、rotation warning を表示する。
- scope taxonomy を action/resource に寄せる。
  - `drive:read`
  - `drive:write`
  - `drive:share`
  - `tenant:data_export:read`
  - `customer_signal:read`
  - `customer_signal:write`
- M2M business APIs は read-only から始め、write は idempotency と audit を必須にする。
- unused machine client alert と emergency disable を追加する。

### 優先度

P1。外部連携・自動化を販売する段階で必要になる。横断 policy layer と一緒に進めると設計が安定する。

## Gap 7: Account Recovery / Password Policy / Local Auth Hardening

### 現状

- local password login がある。
- password reset、password change がある。
- `AUTH_MODE=zitadel` では provider-managed account capability を返せる。
- password reset token TTL が設定できる。

### 不足

- password policy の詳細が enterprise policy として tenant ごとに管理されていない。
- breached password check、password history、password reset abuse detection は見えない。
- account recovery が MFA / session revoke と連動していない。
- local auth を production で禁止する tenant policy がない。

### なぜ重要か

Zitadel / enterprise IdP を使う場合は IdP 側に寄せるのが自然だが、local mode や fallback を残すなら account recovery は攻撃面になる。Password reset 後に既存 session をどう扱うかも session governance と合わせて定義が必要である。

### 推奨実装

- production では platform default として `ENABLE_LOCAL_PASSWORD_LOGIN=false` を推奨する。
- tenant SSO enforced の場合、local login / password reset を tenant user に対して無効化する。
- local auth を残す場合は password policy と breached password check を導入する。
- password reset / recovery 完了後に all other sessions revoke を選択または強制する。
- password reset request は user enumeration resistant なまま、rate limit と suspicious event audit を強化する。

### 優先度

P2。Enterprise IdP 前提なら優先度は下がるが、local auth を production で残す場合は P0 に上がる。

## Gap 8: Audit / Security Event / Access Review

### 現状

- `audit_events` がある。
- 重要 mutation は audit される。
- support access は actor user と impersonated user を区別できる。
- Drive / OpenFGA には deny spike alert などの observability がある。

### 不足

- authentication event の audit が全体として弱い。
  - failed login
  - OIDC callback failure
  - MFA / step-up success/failure
  - session revoke
  - SCIM deactivation
  - machine client token use
- policy decision log がない。
- access review / recertification workflow がない。
- audit export / SIEM integration の dedicated surface がない。

### なぜ重要か

Enterprise customer は SOC2 / ISO 27001 / 内部監査 / incident response で「誰が、いつ、どの認証強度で、何に、なぜアクセスしたか」を確認する。Mutation audit だけでは、認証失敗や policy deny の調査に不足する。

### 推奨実装

- identity event taxonomy を追加する。
  - `auth.login.success`
  - `auth.login.failed`
  - `auth.oidc.callback_failed`
  - `auth.step_up.success`
  - `auth.step_up.failed`
  - `session.revoked`
  - `session.revoked_all`
  - `scim.user.deactivated`
  - `machine_client.token.accepted`
  - `machine_client.token.denied`
- high-volume event は audit table と metrics / log の責務を分ける。
- tenant admin に audit export / filter / retention policy を提供する。
- access review workflow を追加する。
  - tenant role review
  - machine client review
  - support access review
  - Drive break-glass review
- SIEM webhook / syslog / external export は outbound webhook 基盤の extension として扱う。

### 優先度

P1。Enterprise deal の compliance review では重要だが、MFA / SSO / session revoke の実装後に価値が最大化する。

## 優先ロードマップ

### P0: Enterprise readiness baseline

1. MFA / step-up claim plumbing
2. session governance: active sessions、revoke、SCIM deactivate 時の termination
3. tenant domain verification
4. tenant SSO settings: OIDC first、SSO enforcement、claim / role mapping
5. high-risk operation guard: tenant admin、data export、support access、Drive break-glass、machine client

P0 の完了条件:

- tenant admin が自社 domain と OIDC IdP を登録できる。
- user session に authentication strength が保存される。
- high-risk operation が MFA / recent auth を要求できる。
- admin または user が active session を revoke できる。
- SCIM deactivate 後に対象 user の active sessions が無効化される。

### P1: Provisioning and governance

1. SCIM discovery endpoints
2. SCIM Groups
3. M2M governance metadata
4. M2M read-only business APIs
5. IAM-like policy layer の high-risk API integration
6. identity event audit taxonomy
7. audit export / access review MVP

P1 の完了条件:

- Okta / Entra ID / Google Workspace との SCIM group provisioning を説明できる。
- machine client の owner、last used、expiry、rotation が見える。
- high-risk API の policy decision が audit できる。
- tenant admin が role / machine client / support access を review できる。

### P2: Advanced enterprise controls

1. SAML SP support
2. phishing-resistant MFA policy / `acr` enforcement
3. conditional access hooks
4. emergency deny / tenant boundary policy
5. SIEM export
6. access recertification workflow
7. local auth hardening if production local auth remains enabled

P2 の完了条件:

- SAML-only enterprise customer に対応できる。
- tenant ごとに high assurance auth policy を設定できる。
- emergency deny を短時間で rollout / rollback できる。
- audit / access review を compliance workflow に接続できる。

## 実装時の注意点

- `AuthzService`、OpenFGA、IAM-like policy の責務を混ぜない。OpenFGA は resource relation、IAM-like policy は cross-surface action / condition / deny / boundary として扱う。
- provider subject、provider client ID、raw token を policy document に保存しない。local stable ID に正規化する。
- tenant SSO は global `AUTH_MODE` を置き換えるのではなく、platform default と tenant override の関係として設計する。
- SCIM Groups は既存の provider group grammar と互換を保ちつつ、将来の explicit mapping UI に移行できるようにする。
- step-up は user experience に影響が大きいため、最初は high-risk operation に限定する。
- audit metadata には secret、raw token、raw reset token、webhook secret、share link token を保存しない。
- local auth は dev / fallback と production policy を明確に分ける。

## 結論

HaoHao は、B2B SaaS の IAM foundation としてはすでに広い面を持っている。特に tenant-aware auth context、SCIM Users、M2M、support access、audit、OpenFGA Drive resource authorization は強い。

ただし enterprise readiness では、customer 自身が IdP / MFA / session / group / service account / policy を運用できることが求められる。現状の主な gap は次の 6 つである。

1. MFA / step-up / authentication strength の伝播
2. tenant self-service SSO と domain verification
3. SCIM Groups と discovery endpoints
4. session / device governance
5. Drive 以外も含む横断 authorization policy
6. M2M / service account governance

最初に着手すべきは、MFA / step-up claim plumbing、session governance、tenant SSO / domain verification である。この 3 つを先に入れると、support access、Drive break-glass、tenant data export、machine client、SCIM deactivation の安全性をまとめて引き上げられる。
