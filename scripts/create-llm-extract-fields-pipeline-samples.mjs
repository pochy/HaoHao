const apiBaseURL = (process.env.HAOHAO_SMOKE_BASE_URL ?? process.env.HAOHAO_BASE_URL ?? 'http://127.0.0.1:8080').replace(/\/+$/, '')
const appBaseURL = (process.env.HAOHAO_APP_BASE_URL ?? apiBaseURL.replace(':8080', ':5173')).replace(/\/+$/, '')
const tenantSlug = process.env.HAOHAO_TENANT_SLUG ?? 'acme'
const email = process.env.HAOHAO_SMOKE_EMAIL ?? process.env.HAOHAO_DEMO_EMAIL ?? 'demo@example.com'
const password = process.env.HAOHAO_SMOKE_PASSWORD ?? process.env.HAOHAO_DEMO_PASSWORD ?? 'changeme123'
const lmStudioBaseURL = process.env.HAOHAO_LMSTUDIO_BASE_URL ?? 'http://127.0.0.1:1234'
const lmStudioModel = process.env.HAOHAO_LMSTUDIO_MODEL ?? 'qwen/qwen3-4b'
const configureLMStudio = process.env.HAOHAO_CONFIGURE_LMSTUDIO !== '0'
const runSamples = process.env.HAOHAO_RUN_SAMPLES !== '0'
const shareWithTenantMembers = process.env.HAOHAO_SHARE_WITH_TENANT_MEMBERS !== '0'
const shareWaitAttempts = Number.parseInt(process.env.HAOHAO_SHARE_WAIT_ATTEMPTS ?? '30', 10)

const cookies = new Map()

function cookieHeader() {
  return [...cookies.entries()].map(([key, value]) => `${key}=${value}`).join('; ')
}

function rememberCookies(headers) {
  for (const raw of headers.getSetCookie?.() ?? []) {
    const first = raw.split(';', 1)[0]
    const index = first.indexOf('=')
    if (index > 0) {
      cookies.set(first.slice(0, index), first.slice(index + 1))
    }
  }
}

function csrfToken() {
  return decodeURIComponent(cookies.get('XSRF-TOKEN') ?? '')
}

async function request(path, options = {}) {
  const headers = new Headers(options.headers ?? {})
  headers.set('Accept', 'application/json')
  if (cookies.size > 0) {
    headers.set('Cookie', cookieHeader())
  }
  const response = await fetch(`${apiBaseURL}${path}`, { ...options, headers })
  rememberCookies(response.headers)
  const text = await response.text()
  let body = text
  try {
    body = text ? JSON.parse(text) : {}
  } catch {}
  if (!response.ok) {
    throw new Error(`${options.method ?? 'GET'} ${path} returned ${response.status}: ${typeof body === 'string' ? body : JSON.stringify(body)}`)
  }
  return body
}

async function jsonRequest(path, method, body = {}, headers = {}) {
  return request(path, {
    method,
    headers: {
      'Content-Type': 'application/json',
      'X-CSRF-Token': csrfToken(),
      ...headers,
    },
    body: JSON.stringify(body),
  })
}

async function login() {
  const session = await request('/api/v1/login', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email, password }),
  })
  await jsonRequest('/api/v1/session/tenant', 'POST', { tenantSlug })
  return session.user
}

async function updateTenantPolicy() {
  if (!configureLMStudio) {
    return undefined
  }
  const settings = await request(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/settings`)
  const features = structuredClone(settings.features ?? {})
  const drive = structuredClone(features.drive ?? {})
  const ocr = structuredClone(drive.ocr ?? {})
  drive.ocr = {
    ...ocr,
    enabled: true,
    structuredExtractionEnabled: true,
    structuredExtractor: 'lmstudio',
    lmStudioBaseURL,
    lmStudioModel,
  }
  features.drive = drive
  const updated = await jsonRequest(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/settings`, 'PUT', {
    fileQuotaBytes: settings.fileQuotaBytes,
    notificationsEnabled: settings.notificationsEnabled,
    rateLimitLoginPerMinute: settings.rateLimitLoginPerMinute,
    rateLimitBrowserApiPerMinute: settings.rateLimitBrowserApiPerMinute,
    rateLimitExternalApiPerMinute: settings.rateLimitExternalApiPerMinute,
    features,
  })
  return updated.features?.drive?.ocr
}

async function resolveWorkspacePublicID() {
  const workspaces = await request('/api/v1/drive/workspaces?limit=100')
  const workspace = workspaces.items?.[0]
  if (!workspace?.publicId) {
    throw new Error('no Drive workspace is available')
  }
  return workspace.publicId
}

async function uploadText(workspacePublicId, filename, text) {
  const form = new FormData()
  form.set('workspacePublicId', workspacePublicId)
  form.set('file', new Blob([text], { type: 'text/plain' }), filename)
  return request('/api/v1/drive/files', {
    method: 'POST',
    headers: { 'X-CSRF-Token': csrfToken() },
    body: form,
  })
}

async function waitForFileShareable(filePublicId, initialFile) {
  if (!shareWithTenantMembers || initialFile?.scanStatus !== 'pending') {
    return initialFile
  }
  const attempts = Number.isFinite(shareWaitAttempts) && shareWaitAttempts > 0 ? shareWaitAttempts : 30
  let latest = initialFile
  for (let attempt = 0; attempt < attempts; attempt += 1) {
    await new Promise((resolve) => setTimeout(resolve, 1000))
    latest = await request(`/api/v1/drive/files/${encodeURIComponent(filePublicId)}`)
    if (latest.scanStatus !== 'pending') {
      return latest
    }
  }
  return latest
}

async function listTenantMembers() {
  if (!shareWithTenantMembers) {
    return []
  }
  const detail = await request(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}`)
  return (detail.memberships ?? [])
    .filter((member) => member?.userPublicId && !member.deactivated && (member.roles ?? []).some((role) => role.active !== false))
    .map((member) => ({
      userPublicId: member.userPublicId,
      email: member.email,
      displayName: member.displayName,
    }))
}

async function shareFileWithTenantMembers(filePublicId, tenantMembers, currentUserPublicId) {
  if (!shareWithTenantMembers) {
    return { enabled: false, role: 'viewer', targetCount: 0, shares: [] }
  }
  const seen = new Set()
  const targets = tenantMembers.filter((member) => {
    if (!member.userPublicId || member.userPublicId === currentUserPublicId || seen.has(member.userPublicId)) {
      return false
    }
    seen.add(member.userPublicId)
    return true
  })
  const shares = []
  for (const member of targets) {
    const share = await jsonRequest(`/api/v1/drive/files/${encodeURIComponent(filePublicId)}/shares`, 'POST', {
      subjectType: 'user',
      subjectPublicId: member.userPublicId,
      role: 'viewer',
    })
    shares.push({
      sharePublicId: share.publicId,
      userPublicId: member.userPublicId,
      email: member.email,
      role: share.role,
      status: share.status,
    })
  }
  return { enabled: true, role: 'viewer', targetCount: targets.length, shares }
}

function node(id, stepType, label, x, y, config = {}) {
  return {
    id,
    type: 'pipelineStep',
    position: { x, y },
    data: { stepType, label, config },
  }
}

function edge(source, target) {
  return { id: `${source}-${target}`, source, target }
}

function sampleGraph(sample, filePublicId, suffix) {
  const threshold = sample.confidenceThreshold ?? 0.8
  return {
    nodes: [
      node('input', 'input', '1. Sample source text', 60, 140, {
        sourceKind: 'drive_file',
        filePublicIds: [filePublicId],
      }),
      node('extract_text', 'extract_text', '2. Extract OCR text column', 340, 140, {
        chunkMode: 'full_text',
      }),
      node('llm_extract_fields', 'llm_extract_fields', sample.llmLabel, 640, 140, {
        textColumn: 'text',
        contextColumns: ['file_public_id'],
        confidenceThreshold: threshold,
        maxInputChars: 6000,
        maxRows: 20,
        promptVersion: 'llm_extract_fields_v1',
        fields: sample.fields,
      }),
      node('confidence_gate', 'confidence_gate', `4. Gate llm_confidence >= ${threshold}`, 980, 140, {
        threshold,
        mode: 'annotate',
        scoreColumns: ['llm_confidence'],
        statusColumn: 'gate_status',
      }),
      node('human_review', 'human_review', '5. Review needs_review rows', 1300, 140, {
        queueColumn: 'review_queue',
        reviewStatusColumn: 'review_status',
        reasonColumns: ['llm_reason', 'gate_reason', 'llm_warnings_json'],
        reviewItemLimit: 100,
      }),
      node('output', 'output', '6. Persist reviewed sample output', 1620, 140, {
        displayName: sample.outputDisplayName,
        tableName: `sample_llm_extract_${suffix}`,
        writeMode: 'replace',
        orderBy: ['file_public_id'],
      }),
    ],
    edges: [
      edge('input', 'extract_text'),
      edge('extract_text', 'llm_extract_fields'),
      edge('llm_extract_fields', 'confidence_gate'),
      edge('confidence_gate', 'human_review'),
      edge('human_review', 'output'),
    ],
  }
}

const samples = [
  {
    key: 'invoice_pass',
    name: 'Sample: llm_extract_fields 01 clean invoice pass',
    description: [
      '見る場所: 3. LLM extracts invoice fields ノードの Preview table。',
      '期待値: invoice_number/vendor/currency/total_amount が抽出され、*_confidence と *_evidence_json が入り、llm_status は passed になります。',
      '狙い: LLM を候補抽出に使い、根拠が入力 text に存在するかを deterministic validation で確認します。',
    ].join('\n'),
    filename: 'sample-llm-invoice-pass.txt',
    llmLabel: '3. LLM extracts invoice fields',
    outputDisplayName: 'LLM invoice pass sample output',
    confidenceThreshold: 0.8,
    text: [
      'Invoice No: INV-2026-0519',
      'Vendor: Sakura Office Supplies',
      'Currency: JPY',
      'Total Amount: 184500',
      'Payment Status: unpaid',
      'Notes: Monthly office furniture and stationery purchase.',
    ].join('\n'),
    fields: [
      { name: 'invoice_number', description: 'Invoice number or invoice ID', type: 'string', required: true },
      { name: 'vendor', description: 'Vendor or supplier name', type: 'string', required: true },
      { name: 'currency', description: 'Invoice currency', type: 'string', required: true, enumValues: ['JPY', 'USD', 'EUR'] },
      { name: 'total_amount', description: 'Total amount as a number without currency symbol', type: 'number', required: true },
      { name: 'payment_status', description: 'Payment status', type: 'string', required: false, enumValues: ['paid', 'unpaid', 'unknown'] },
    ],
  },
  {
    key: 'purchase_enum_review',
    name: 'Sample: llm_extract_fields 02 purchase enum review',
    description: [
      '見る場所: 3. LLM extracts purchase approval fields ノードの Preview table。',
      '期待値: request_id/requester/amount は抽出され、risk_category は enum 正規化候補として残ります。値そのものが本文に無い場合は confidence が下がり needs_review になります。',
      '狙い: 自由記述の業務理由を管理用カテゴリへ寄せつつ、自動確定せず review に回します。',
    ].join('\n'),
    filename: 'sample-llm-purchase-enum-review.txt',
    llmLabel: '3. LLM extracts purchase approval fields',
    outputDisplayName: 'LLM purchase enum review sample output',
    confidenceThreshold: 0.8,
    text: [
      'Purchase Request',
      'Request ID: PR-2026-77',
      'Requester: Mina Tanaka',
      'Department: IT',
      'Amount: 9500',
      'Approval State: pending',
      'Business Justification: Replace damaged monitor for support desk.',
    ].join('\n'),
    fields: [
      { name: 'request_id', description: 'Purchase request ID', type: 'string', required: true },
      { name: 'requester', description: 'Requester name', type: 'string', required: true },
      { name: 'department', description: 'Requester department', type: 'string', required: true },
      { name: 'amount', description: 'Requested amount as a number', type: 'number', required: true },
      { name: 'approval_state', description: 'Approval state', type: 'string', required: true, enumValues: ['pending', 'approved', 'rejected', 'unknown'] },
      { name: 'risk_category', description: 'Procurement risk category', type: 'string', required: true, enumValues: ['hardware_replacement', 'software_subscription', 'travel', 'other'] },
    ],
  },
  {
    key: 'support_enum_review',
    name: 'Sample: llm_extract_fields 03 support enum review',
    description: [
      '見る場所: 3. LLM extracts support triage fields ノードの Preview table。',
      '期待値: order_id/customer_name/requested_action は抽出され、issue_type は enum 正規化候補として残ります。根拠が直接一致しない場合は confidence が下がり needs_review になります。',
      '狙い: 自由文を業務用 enum に寄せつつ、言い換えの判断は自動確定せず review に回します。',
    ].join('\n'),
    filename: 'sample-llm-support-enum-review.txt',
    llmLabel: '3. LLM extracts support triage fields',
    outputDisplayName: 'LLM support triage sample output',
    confidenceThreshold: 0.8,
    text: [
      'Customer message',
      'Order ID: ORD-7788',
      'Customer: Blue River Cafe',
      'Issue: The delivered espresso machine arrived with a cracked water tank.',
      'Requested Action: replacement',
      'Urgency: high',
      'Promised Response Date: 2026-05-20',
      'The customer says their store opening is this week.',
    ].join('\n'),
    fields: [
      { name: 'order_id', description: 'Order ID', type: 'string', required: true },
      { name: 'customer_name', description: 'Customer name', type: 'string', required: true },
      { name: 'issue_type', description: 'Support issue type', type: 'string', required: true, enumValues: ['damaged_item', 'late_delivery', 'billing', 'other'] },
      { name: 'requested_action', description: 'Customer requested action', type: 'string', required: true, enumValues: ['replacement', 'refund', 'repair', 'callback', 'unknown'] },
      { name: 'urgency', description: 'Urgency level', type: 'string', required: false, enumValues: ['high', 'medium', 'low', 'unknown'] },
      { name: 'promised_response_date', description: 'Promised response date in YYYY-MM-DD', type: 'date', required: false },
    ],
  },
]

function extractedSummary(row, fields) {
  const summary = {}
  for (const field of fields) {
    summary[field.name] = row[field.name]
    summary[`${field.name}_confidence`] = row[`${field.name}_confidence`]
  }
  summary.llm_status = row.llm_status
  summary.llm_confidence = row.llm_confidence
  summary.llm_reason = row.llm_reason
  summary.llm_warnings_json = row.llm_warnings_json
  return summary
}

async function waitForRun(pipelinePublicId, runPublicId) {
  for (let attempt = 0; attempt < 30; attempt += 1) {
    const runs = await request(`/api/v1/data-pipelines/${encodeURIComponent(pipelinePublicId)}/runs?limit=10`)
    const run = runs.items?.find((item) => item.publicId === runPublicId)
    if (run && !['pending', 'processing'].includes(run.status)) {
      return run
    }
    await new Promise((resolve) => setTimeout(resolve, 1000))
  }
  return { publicId: runPublicId, status: 'timeout' }
}

async function createSample(workspacePublicId, sample, tenantMembers, currentUserPublicId) {
  const suffix = `${sample.key}_${Date.now()}`
  const file = await uploadText(workspacePublicId, `${suffix}-${sample.filename}`, sample.text)
  const shareableFile = await waitForFileShareable(file.publicId, file)
  const tenantShare = await shareFileWithTenantMembers(file.publicId, tenantMembers, currentUserPublicId)
  const graph = sampleGraph(sample, file.publicId, suffix)
  const pipeline = await jsonRequest('/api/v1/data-pipelines', 'POST', {
    name: sample.name,
    description: sample.description,
  }, { 'Idempotency-Key': crypto.randomUUID() })
  const preview = await jsonRequest(`/api/v1/data-pipelines/${encodeURIComponent(pipeline.publicId)}/preview`, 'POST', {
    graph,
    nodeId: 'llm_extract_fields',
    limit: 5,
  })
  const version = await jsonRequest(`/api/v1/data-pipelines/${encodeURIComponent(pipeline.publicId)}/versions`, 'POST', { graph })
  const published = await jsonRequest(`/api/v1/data-pipeline-versions/${encodeURIComponent(version.publicId)}/publish`, 'POST')
  let run
  if (runSamples) {
    const requested = await jsonRequest(`/api/v1/data-pipeline-versions/${encodeURIComponent(published.publicId)}/runs`, 'POST', {}, { 'Idempotency-Key': crypto.randomUUID() })
    run = await waitForRun(pipeline.publicId, requested.publicId)
  }
  const row = preview.previewRows?.[0] ?? {}
  return {
    key: sample.key,
    name: sample.name,
    pipelinePublicId: pipeline.publicId,
    versionPublicId: published.publicId,
    filePublicId: file.publicId,
    fileScanStatus: shareableFile?.scanStatus,
    tenantShare,
    detailUrl: `${appBaseURL}/data-pipelines/${pipeline.publicId}`,
    runPublicId: run?.publicId,
    runStatus: run?.status,
    preview: extractedSummary(row, sample.fields),
  }
}

async function main() {
  const user = await login()
  const tenantOCR = await updateTenantPolicy()
  const tenantMembers = await listTenantMembers()
  const workspacePublicId = await resolveWorkspacePublicID()
  const results = []
  for (const sample of samples) {
    results.push(await createSample(workspacePublicId, sample, tenantMembers, user?.publicId))
  }
  console.log(JSON.stringify({
    tenantSlug,
    workspacePublicId,
    shareWithTenantMembers,
    tenantMemberCount: tenantMembers.length,
    lmStudioConfigured: configureLMStudio ? {
      structuredExtractor: tenantOCR?.structuredExtractor,
      structuredExtractionEnabled: tenantOCR?.structuredExtractionEnabled,
      lmStudioBaseURL: tenantOCR?.lmStudioBaseURL,
      lmStudioModel: tenantOCR?.lmStudioModel,
    } : false,
    runSamples,
    results,
  }, null, 2))
}

main().catch((error) => {
  console.error(error)
  process.exitCode = 1
})
