import type { AppLocale } from '../i18n/locales'

export type IamHelpTopicKey =
  | 'tenantGroup'
  | 'platformGroup'
  | 'groupOwner'
  | 'permissionBinding'
  | 'tenantRoleBinding'
  | 'driveBinding'
  | 'dataAccessBinding'
  | 'directVsInherited'
  | 'policyCondition'
  | 'expiresAt'
  | 'externalManagedGroup'
  | 'tenantPolicyAllowlist'
  | 'accessReview'
  | 'syncHealth'

export type IamHelpTopic = {
  key: IamHelpTopicKey
  title: string
  body: string[]
  actionLabel?: string
  actionTo?: string
}

const topics: Record<AppLocale, Record<IamHelpTopicKey, IamHelpTopic>> = {
  en: {
    tenantGroup: {
      key: 'tenantGroup',
      title: 'Tenant IAM group',
      body: [
        'A tenant IAM group collects users inside the active tenant and is the normal place to grant application, Drive, and Data Access permissions.',
        'Use groups instead of direct user grants when access should be reviewed, expired, or removed for a team.',
      ],
    },
    platformGroup: {
      key: 'platformGroup',
      title: 'Platform group',
      body: [
        'A platform group is managed by HaoHao platform administrators and can be allowed into one or more tenants.',
        'Tenant admins should treat these as external or shared groups. Membership and tenant allowlists are managed from the platform surface.',
      ],
    },
    groupOwner: {
      key: 'groupOwner',
      title: 'Group owner',
      body: [
        'A group owner manages membership and access requests for this group.',
        'Ownership is narrower than tenant admin. It does not automatically grant every tenant administration permission.',
      ],
    },
    permissionBinding: {
      key: 'permissionBinding',
      title: 'Permission binding',
      body: [
        'A binding connects this group to a permission on a tenant, Drive resource, or Data Access resource.',
        'Prefer one clear group-to-resource binding over many direct user grants so access can be reviewed and removed predictably.',
      ],
    },
    tenantRoleBinding: {
      key: 'tenantRoleBinding',
      title: 'Tenant role binding',
      body: [
        'A tenant role binding grants application-level roles such as tenant_admin, tenant_user, or feature-specific roles inside the active tenant.',
        'Use this for product administration and tenant-wide application capabilities, not for file or dataset access.',
      ],
    },
    driveBinding: {
      key: 'driveBinding',
      title: 'Drive binding',
      body: [
        'A Drive binding grants access to a Drive workspace, folder, or file.',
        'Choose the narrowest scope that still matches the workflow. Folder and file grants are safer than workspace grants when only a subset is needed.',
      ],
    },
    dataAccessBinding: {
      key: 'dataAccessBinding',
      title: 'Data Access binding',
      body: [
        'A Data Access binding grants access to tenant data scope, datasets, work tables, or data pipelines.',
        'Export, query, and permission-management roles should be reviewed carefully because they can expose or propagate business data.',
      ],
    },
    directVsInherited: {
      key: 'directVsInherited',
      title: 'Direct and inherited access',
      body: [
        'Direct access is granted to a specific user or group. Inherited access comes through a parent resource, group membership, or tenant-wide role.',
        'When removing access, check both paths. Removing a direct binding may not remove inherited permission from another group or parent scope.',
      ],
    },
    policyCondition: {
      key: 'policyCondition',
      title: 'Policy condition',
      body: [
        'A condition limits when a binding is effective, for example by time, region, source, or approved use case.',
        'Conditions reduce risk, but they should be understandable to the approver. Avoid opaque rules unless they are centrally documented.',
      ],
    },
    expiresAt: {
      key: 'expiresAt',
      title: 'Expiry',
      body: [
        'Expiry automatically stops a membership or binding after a chosen time.',
        'Use expiry for contractors, temporary projects, incident access, and any access that should be reviewed before becoming permanent.',
      ],
    },
    externalManagedGroup: {
      key: 'externalManagedGroup',
      title: 'SCIM or Zitadel managed group',
      body: [
        'Externally managed groups are synchronized from an identity provider. HaoHao may show them as read-only because membership is owned by that provider.',
        'Change membership in the identity provider, then use sync health to confirm HaoHao has the latest state.',
      ],
    },
    tenantPolicyAllowlist: {
      key: 'tenantPolicyAllowlist',
      title: 'Tenant policy allowlist',
      body: [
        'A tenant policy allowlist controls which platform or external groups may be used inside a tenant.',
        'It prevents broad platform groups from being attached to tenants where they should not operate.',
      ],
    },
    accessReview: {
      key: 'accessReview',
      title: 'Access review',
      body: [
        'Access review collects stale, sensitive, or unusual permissions so admins can keep, reduce, or remove them.',
        'The goal is to turn audit findings into concrete changes, not just record that someone looked at them.',
      ],
    },
    syncHealth: {
      key: 'syncHealth',
      title: 'Sync health and drift',
      body: [
        'Sync health shows whether IAM state, external identity state, and authorization tuples agree.',
        'A repair should show the expected impact first, then report exactly what changed after it runs.',
      ],
    },
  },
  ja: {
    tenantGroup: {
      key: 'tenantGroup',
      title: 'テナント IAM グループ',
      body: [
        'テナント IAM グループは、有効なテナント内のユーザーをまとめ、アプリ、Drive、Data Access の権限を付与する標準の単位です。',
        'レビュー、期限切れ、チーム単位の削除が必要なアクセスは、ユーザーへの直接付与ではなくグループに集約します。',
      ],
    },
    platformGroup: {
      key: 'platformGroup',
      title: 'プラットフォームグループ',
      body: [
        'プラットフォームグループは HaoHao の platform 管理者が管理し、許可された tenant で利用できます。',
        'tenant 管理者は外部・共有グループとして扱います。メンバーや tenant allowlist は platform 側で管理します。',
      ],
    },
    groupOwner: {
      key: 'groupOwner',
      title: 'グループオーナー',
      body: [
        'グループオーナーは、このグループのメンバーと参加リクエストを管理します。',
        'tenant_admin より狭い権限です。tenant 全体の管理権限を自動的に持つわけではありません。',
      ],
    },
    permissionBinding: {
      key: 'permissionBinding',
      title: '権限バインディング',
      body: [
        'バインディングは、このグループと tenant、Drive リソース、Data Access リソース上の権限を結びます。',
        '直接ユーザーへ付与するより、グループとリソースの関係として管理すると、レビューと削除が分かりやすくなります。',
      ],
    },
    tenantRoleBinding: {
      key: 'tenantRoleBinding',
      title: 'テナントロールバインディング',
      body: [
        'tenant_admin、tenant_user、機能別 role など、有効な tenant 内のアプリケーション権限を付与します。',
        'プロダクト管理や tenant 全体の機能権限に使います。file や dataset へのアクセスには Drive / Data Access binding を使います。',
      ],
    },
    driveBinding: {
      key: 'driveBinding',
      title: 'Drive バインディング',
      body: [
        'Drive workspace、folder、file へのアクセスを付与します。',
        '必要な業務範囲に合う最小スコープを選びます。一部だけ必要なら workspace ではなく folder / file の付与を優先します。',
      ],
    },
    dataAccessBinding: {
      key: 'dataAccessBinding',
      title: 'Data Access バインディング',
      body: [
        'tenant data scope、dataset、work table、data pipeline へのアクセスを付与します。',
        'export、query、permission 管理系の role は業務データの露出や権限伝播につながるため、特に慎重に確認します。',
      ],
    },
    directVsInherited: {
      key: 'directVsInherited',
      title: '直接アクセスと継承アクセス',
      body: [
        '直接アクセスはユーザーやグループへ明示的に付与された権限です。継承アクセスは親リソース、グループ所属、tenant-wide role などから届く権限です。',
        '削除時は両方を確認します。直接 binding を消しても、別グループや親スコープから権限が残ることがあります。',
      ],
    },
    policyCondition: {
      key: 'policyCondition',
      title: 'ポリシー条件',
      body: [
        '条件は、時間、地域、接続元、承認済み用途などで binding が有効になる範囲を制限します。',
        'リスクを下げられますが、承認者が理解できることが重要です。複雑な条件は近くに説明を置きます。',
      ],
    },
    expiresAt: {
      key: 'expiresAt',
      title: '期限',
      body: [
        '期限を設定すると、指定した時刻以降に membership や binding が自動的に効かなくなります。',
        '業務委託、短期プロジェクト、障害対応、一時的な強権限など、恒久化したくないアクセスに使います。',
      ],
    },
    externalManagedGroup: {
      key: 'externalManagedGroup',
      title: 'SCIM / Zitadel 管理グループ',
      body: [
        '外部管理グループは identity provider から同期されます。メンバー管理元が外部のため、HaoHao では読み取り専用になることがあります。',
        'メンバー変更は identity provider 側で行い、同期状態で HaoHao に反映されたことを確認します。',
      ],
    },
    tenantPolicyAllowlist: {
      key: 'tenantPolicyAllowlist',
      title: 'テナントポリシー allowlist',
      body: [
        'tenant policy allowlist は、platform / external group をどの tenant で利用できるか制御します。',
        '広い platform group が意図しない tenant に付与されることを防ぎます。',
      ],
    },
    accessReview: {
      key: 'accessReview',
      title: 'アクセスレビュー',
      body: [
        '古い権限、機密度の高い権限、不自然な権限を集め、維持・縮小・削除を判断するための画面です。',
        '「見た」だけで終わらせず、実際の binding 変更や remediation につなげることが目的です。',
      ],
    },
    syncHealth: {
      key: 'syncHealth',
      title: '同期状態と drift',
      body: [
        'IAM の状態、外部 identity の状態、authorization tuple が一致しているかを確認します。',
        'repair は実行前に影響を見せ、実行後に何が変わったかを明確に表示する必要があります。',
      ],
    },
  },
}

export function getIamHelpTopic(locale: AppLocale, key: IamHelpTopicKey): IamHelpTopic {
  return topics[locale]?.[key] ?? topics.en[key]
}

