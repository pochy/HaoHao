# Data Pipeline Month 4 Implementation Plan

作成日: 2026-05-16

## Summary

Month 4 は、Month 1-3 で整えた品質、失敗処理、graph runtime、Gold publish 接続の上に、Local Search / Drive RAG を日常運用できる状態へ仕上げる期間である。

Month 4 の優先順位は次のように分ける。

1. Month4 core: Local Search / Drive RAG の評価、trace、failure reason、schema mapping evidence 管理、runbook を製品化する。
2. Month4 extended: Data Pipeline の最初の LLM node として `llm_extract_fields` v1 を追加し、OCR / text extraction の後段で field 候補、confidence、evidence、review 連携を扱えるようにする。

親計画である `docs/NEXT_IMPLEMENTATION_PLAN.md` の Month 4 は Local Search / RAG の製品化を中心にしている。そのため、この文書でも Month4 core の完了判定は RAG 製品化に置く。`llm_extract_fields` v1 は Month4 の Data Pipeline side track として扱い、core 完了後または core と並行できるタイミングで着手する。

Month 4 では新しい AI 機能を広げすぎない。RAG は既存の `POST /api/v1/drive/rag/query`、Drive semantic / hybrid search、tenant policy、citation guard を前提に、原因調査と regression 検出を強くする。LLM node は `llm_extract_fields` だけに絞り、raw LLM output を正解扱いせず、`confidence_gate`、`validate`、`quarantine`、`human_review` に渡せる監査可能な候補生成 node として実装する。

## Current State

Data Pipeline Month 1-3 は完了扱いである。`data_pipeline_run_steps.metadata`、`profile`、`validate`、`quality_report`、`confidence_gate`、`quarantine`、`human_review`、`route_by_condition`、`union`、`partition_filter`、`watermark_filter`、typed output、`snapshot_scd2`、output `append` / `scd2_merge`、Gold publish への最小 UI 導線、SCD2 運用 UI、source quality summary は実装済み。

Local Search / RAG 側は、pgvector local search、schema mapping candidate / evidence、Drive semantic / hybrid search、permission-filtered RAG API、structured citation guard、RAG answer panel、tenant admin RAG policy UI、LM Studio starter smoke が動いている。`DriveRAGResult` には `RetrievalTrace` があり、API response type も `retrievalTrace` を返せるが、通常 UI / admin debug での表示は限定的である。

Month4 core の主な残課題は次である。

- RAG broad smoke が local model latency と outbox / index readiness に左右されるため、quick gate と broad gate の役割を分ける。
- RAG policy disabled、index 未完了、generation runtime unavailable、citation 不足を、UI / job detail / runbook から迷わず切り分けられるようにする。
- schema mapping evidence の共有、却下、rebuild 状態を tenant admin が安全に管理できる形に磨く。

Month4 extended の残課題は次である。

- `llm_extract_fields` v1 を、既存の confidence / validation / quarantine / review flow に接続する。

## Implementation Plan

### Phase 1: Month4 core

Phase 1 は Local Search / Drive RAG の製品化を完了条件にする。Data Pipeline LLM node はこの phase の完了条件に含めない。

#### 1. RAG smoke を quick gate / broad gate に分ける

- `make smoke-lmstudio-drive-rag` は quick gate として維持し、1-2 個の代表 document / query で API contract、policy、citation guard、answer panel regression を短時間で検出する。
- `HAOHAO_SMOKE_RAG_BROAD=1 make smoke-lmstudio-drive-rag` は任意の broad gate とし、12+ query / 16 documents 規模で citation coverage、answer fact coverage、no-citation block rate、denied exclusion、p50 / p95 latency、index readiness 待ち時間を記録する。
- broad gate は CI 必須にしない。local LM Studio / Ollama の latency、モデル load 状態、outbox worker 設定に依存するため、手動評価または nightly 相当の長時間評価として扱う。
- smoke output は失敗 query、期待 citation、期待 fact、readiness timeout、runtime error を分けて表示する。実装 regression と評価環境問題を同じ失敗として扱わない。

#### 2. RAG trace / failure reason の UI を製品化する

- Drive RAG answer panel に、管理者または debug 表示として retrieval trace を折りたたみ表示する。
- trace には query、intent、plan source、search mode、result count、merged count、retry、retry reason、missing signals を表示する。raw prompt、raw context、tenant ID、user ID、file storage key は表示しない。
- policy disabled、local search vector disabled、index 未完了、generation runtime unavailable、no citation / no usable context を別の user-facing reason として扱う。
- Tenant Admin の Data / Drive Policy 周辺に、Local Search Index の最新 job 状態、pending / completed / failed count、RAG policy の有効条件、runtime URL / model の到達性確認結果をまとめる。
- job detail または debug UI から、RAG が失敗したときに「policy」「index」「retrieval」「generation」「citation guard」のどこで止まったか分かるようにする。

#### 3. schema mapping evidence 管理を運用者向けに整理する

- 既存の private / tenant shared evidence、accepted / rejected decision、materialized status、rebuild search documents 導線を Tenant Admin Data 画面の運用単位として整理する。
- rejected evidence は ranking 抑制に効くことを UI 上で分かる表示にし、tenant shared に昇格できる evidence と private に留める evidence の違いを明確にする。
- rebuild 実行後は、対象件数、indexed / skipped / failed、最新 job status、失敗 reason を同じ画面で確認できるようにする。
- candidate API は引き続き row-level evidence payload を公開せず、counts と score explanation だけを返す。private evidence は current pipeline に限定し、tenant shared evidence だけを pipeline 横断 ranking に使う。

#### 4. Runbook を更新する

- `docs/RUNBOOK_VECTOR_SEARCH_RAG.md` に quick / broad RAG smoke の役割、推奨 env、標準 embedding model、generation model、localhost proxy、outbox worker timeout / batch size の推奨値を追記する。
- `RAG policy disabled`、`index not ready`、`generation runtime unavailable`、`no citation answer blocked` の切り分け手順を runbook の troubleshooting に追加する。
- schema mapping evidence の共有 / private 化 / reject / rebuild の運用手順を追記する。

### Phase 2: Month4 extended

Phase 2 は Data Pipeline LLM node v1 の side track として実施する。Month4 core の完了後に着手するのが基本だが、RAG trace / evidence 管理と競合しない範囲で並行してもよい。

#### 5. `llm_extract_fields` v1 を追加する

- 新 step type `llm_extract_fields` を backend step catalog、graph validation、output schema inference、frontend palette / Inspector に追加する。
- v1 の config は `inputColumns`、`contextColumns`、`fields`、`promptVersion`、`modelPolicy`、`outputPrefix`、`confidenceThreshold`、`maxInputChars`、`batchSize`、`redactBeforeSend`、`storeRawResponse` を扱う。`storeRawResponse` の既定は `false` にする。
- v1 provider は local runtime のみ許可する。remote LLM provider は data handling policy、audit redaction、cost control が固まるまで扱わない。
- `fields` は field name、description、type、required、optional evidence requirement を持つ。最終的な型検査、required、range、regex は後続の `validate` に任せる。
- LLM には structured JSON output を要求し、backend で JSON schema validation、field type normalization、evidence text presence check を行う。
- provider timeout、parse failure、schema mismatch、evidence missing、low confidence は run 全体を即失敗させず、行単位で `failed` または `needs_review` に落とせる mode を既定にする。

#### 6. LLM output / metadata / review 連携を固定する

- `llm_extract_fields` は上流列を保持し、field ごとの通常列に加えて、`llm_status`、`llm_confidence`、`llm_reason`、`llm_evidence_json`、`llm_warnings_json`、`llm_result_json` を出力する。
- `outputPrefix` は v1 では configured field columns だけに適用する。`llm_status`、`llm_confidence`、`llm_reason`、`llm_evidence_json`、`llm_warnings_json`、`llm_result_json` は後続 node から参照しやすいように固定名にする。
- 同一 pipeline に複数の `llm_extract_fields` node を置く構成は v1 では非推奨とし、graph validation で warning を出す。複数 LLM node の共通列衝突を安全に扱う設計は、v2 以降で検討する。
- `data_pipeline_run_steps.metadata` には `modelPolicy`、`model`、`promptVersion`、`inputRows`、`completedRows`、`needsReviewRows`、`failedRows`、`skippedRows`、`avgConfidence`、`tokenUsage`、`latencyMs`、`providerErrors`、`warnings` を保存する。
- raw prompt / raw response は既定保存しない。保存を許可する場合も、tenant admin 限定、短期 TTL、redaction 済み、audit 対象にする。
- `llm_status=needs_review` と `llm_confidence` は `confidence_gate` に接続できるようにし、required 欠損や型不一致は `validate -> quarantine` へ渡せるようにする。
- `human_review(createReviewItems=true)` は LLM の reason、evidence、warnings を review reason として使えるようにし、review item では LLM 候補値と人が承認 / 修正した値を区別する。

#### 7. LLM runbook を更新する

- `llm_extract_fields` 用に、local runtime の設定、tenant policy、prompt version 更新、raw response 保存禁止、review / quarantine への流し方を Data Pipeline manual または新規 runbook section に追加する。

## Completion Criteria

Month4 core complete:

- `make smoke-lmstudio-drive-rag` が quick gate として短時間で RAG API、policy、citation guard の regression を検出できる。
- `HAOHAO_SMOKE_RAG_BROAD=1 make smoke-lmstudio-drive-rag` が任意の broad gate として citation coverage、fact coverage、denied exclusion、latency、index readiness を記録できる。
- Drive RAG UI または admin debug UI で retrieval trace と failure reason を確認できる。
- Tenant Admin で schema mapping evidence の shared / private / accepted / rejected / rebuild 状態を運用者が追える。
- `docs/RUNBOOK_VECTOR_SEARCH_RAG.md` に RAG smoke、failure reason、index readiness、runtime troubleshooting、schema mapping evidence 運用がまとまっている。

Month4 extended complete:

- `llm_extract_fields` v1 が backend step catalog、graph validation、output schema inference、frontend palette / Inspector に追加されている。
- `drive_file -> extract_text -> llm_extract_fields -> confidence_gate -> validate -> quarantine -> human_review -> output` の flow が検証できる。
- LLM の候補値、confidence、evidence、reason、warnings、provider metadata が run output / run step metadata / review item から追える。
- raw prompt / raw response は既定保存されず、local runtime のみが v1 provider として許可されている。

## Public Interfaces

- 既存 RAG API:
  - `POST /api/v1/drive/rag/query`
  - response の `retrievalTrace` は debug / admin 表示に使う。通常利用者向けの回答 contract は壊さない。
- 新規 Data Pipeline step type:
  - `llm_extract_fields`
- `llm_extract_fields` config:
  - `inputColumns: string[]`
  - `contextColumns?: string[]`
  - `fields: Array<{ name: string; description?: string; type?: "string" | "number" | "date" | "datetime" | "boolean"; required?: boolean; requireEvidence?: boolean }>`
  - `promptVersion: string`
  - `modelPolicy: string`
  - `outputPrefix?: string`
  - `confidenceThreshold?: number`
  - `maxInputChars?: number`
  - `batchSize?: number`
  - `redactBeforeSend?: boolean`
  - `storeRawResponse?: boolean`
- `llm_extract_fields` output columns:
  - configured field columns
  - configured field columns are prefixed by `outputPrefix` when configured
  - `llm_status`
  - `llm_confidence`
  - `llm_reason`
  - `llm_evidence_json`
  - `llm_warnings_json`
  - `llm_result_json`
  - shared `llm_*` columns are fixed names in v1 and are not prefixed
- `data_pipeline_run_steps.metadata` stable keys:
  - `modelPolicy`
  - `model`
  - `promptVersion`
  - `inputRows`
  - `completedRows`
  - `needsReviewRows`
  - `failedRows`
  - `skippedRows`
  - `avgConfidence`
  - `tokenUsage`
  - `latencyMs`
  - `providerErrors`
  - `warnings`

## Test Plan

実装単位ごとの targeted test:

- RAG smoke script 変更時:

```bash
node --check scripts/smoke-lmstudio-drive-rag.mjs
make smoke-lmstudio-drive-rag
HAOHAO_SMOKE_RAG_BROAD=1 make smoke-lmstudio-drive-rag
```

- RAG UI / Tenant Admin UI 変更時:

```bash
npm --prefix frontend run build
```

- backend RAG / search / evidence 変更時:

```bash
go test ./backend/internal/service
```

- Data Pipeline LLM node 変更時:

```bash
go test ./backend/internal/service
npm --prefix frontend run build
```

最終確認:

```bash
go test ./backend/...
npm --prefix frontend run build
git diff --check
```

`make gen` は API、OpenAPI、generated TypeScript type、sqlc 生成物に影響する変更を入れた場合だけ実行する。生成差分が出た場合は、生成元と生成物を同じ commit に含める。

RAG:

```bash
make smoke-lmstudio-drive-rag
HAOHAO_SMOKE_RAG_BROAD=1 make smoke-lmstudio-drive-rag
node --check scripts/smoke-lmstudio-drive-rag.mjs
```

- quick gate は代表請求書 query で answer、citation、blocked=false、policy disabled 表示を確認する。
- broad gate は citation coverage、answer fact coverage、denied exclusion、no-citation block rate、p50 / p95 latency、index readiness timeout を記録する。
- UI regression では Drive search の RAG panel、retrieval trace details、Tenant Admin の Drive Policy / Data の状態表示を確認する。

schema mapping evidence:

```bash
E2E_BASE_URL=http://127.0.0.1:5174 npm --prefix frontend run e2e -- ../e2e/schema-mapping-evidence.spec.ts
```

- Share、Make private、accepted / rejected filter、Rebuild search docs、Local Search rebuild、job row 表示を通常 click で確認する。

Data Pipeline LLM:

- unit test で step catalog、graph validation、output schema inference、invalid config rejection、metadata aggregation を確認する。
- service / smoke で `drive_file -> extract_text -> llm_extract_fields -> confidence_gate -> validate -> quarantine -> human_review -> output` を確認する。
- provider timeout、JSON parse failure、schema mismatch、evidence missing、low confidence、redaction enabled、raw response disabled を確認する。
- review item 作成時に LLM 候補、confidence、evidence、reason が追えることを確認する。

## Assumptions

- Month 4 の親計画は Local Search / RAG の製品化が中心であり、core 完了判定も RAG 製品化に置く。
- `llm_extract_fields` v1 は Month 4 内で扱うが、Month4 core とは別の extended / Data Pipeline side track として完了判定を分ける。
- Data Pipeline 側の Month 4 は、`docs/DATA_PIPELINE_M01_M03_IMPLEMENTATION_PLAN.md` の `llm_extract_fields` v1 記述を前提にする。
- v1 の LLM / RAG runtime は local runtime に限定する。remote LLM provider は Month 4 の範囲外とする。
- broad RAG smoke は CI 必須 gate ではなく、任意の長時間評価として扱う。
- LLM node は候補生成 node であり、最終判断は deterministic validation、confidence gate、human review、quarantine に渡す。
