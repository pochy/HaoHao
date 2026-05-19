# Data Pipeline Month 4 Implementation Plan

作成日: 2026-05-16

## Summary

Month 4 は、Month 1-3 で整えた品質、失敗処理、graph runtime、Gold publish 接続の上に、Local Search / Drive RAG を日常運用できる状態へ仕上げる期間である。

Month 4 の優先順位は次のように分ける。

1. Month4 core: Local Search / Drive RAG の評価、trace、failure reason、schema mapping evidence 管理、runbook を製品化する。
2. Month4 extended: Data Pipeline の最初の LLM node として `llm_extract_fields` v1 を追加し、OCR / text extraction の後段で field 候補、confidence、evidence、review 連携を扱えるようにする。2026-05-19 時点で実装、サンプル、専用 smoke まで追加済み。

親計画である `docs/NEXT_IMPLEMENTATION_PLAN.md` の Month 4 は Local Search / RAG の製品化を中心にしている。そのため、この文書でも Month4 core の完了判定は RAG 製品化に置く。`llm_extract_fields` v1 は Month4 の Data Pipeline side track として扱い、core とは別に完了判定する。

Month 4 では新しい AI 機能を広げすぎない。RAG は既存の `POST /api/v1/drive/rag/query`、Drive semantic / hybrid search、tenant policy、citation guard を前提に、原因調査と regression 検出を強くする。LLM node は `llm_extract_fields` だけに絞り、raw LLM output を正解扱いせず、`confidence_gate`、`validate`、`quarantine`、`human_review` に渡せる監査可能な候補生成 node として実装する。

## Current State

Data Pipeline Month 1-3 は完了扱いである。`data_pipeline_run_steps.metadata`、`profile`、`validate`、`quality_report`、`confidence_gate`、`quarantine`、`human_review`、`route_by_condition`、`union`、`partition_filter`、`watermark_filter`、typed output、`snapshot_scd2`、output `append` / `scd2_merge`、Gold publish への最小 UI 導線、SCD2 運用 UI、source quality summary は実装済み。

Local Search / RAG 側は、pgvector local search、schema mapping candidate / evidence、Drive semantic / hybrid search、permission-filtered RAG API、structured citation guard、RAG answer panel、tenant admin RAG policy UI、LM Studio starter smoke が動いている。`DriveRAGResult` には `RetrievalTrace` があり、API response type も `retrievalTrace` を返せるが、通常 UI / admin debug での表示は限定的である。

Month4 core の主な残課題は次である。

- RAG broad smoke が local model latency と outbox / index readiness に左右されるため、quick gate と broad gate の役割を分ける。
- RAG policy disabled、index 未完了、generation runtime unavailable、citation 不足を、UI / job detail / runbook から迷わず切り分けられるようにする。
- schema mapping evidence の共有、却下、rebuild 状態を tenant admin が安全に管理できる形に磨く。

Month4 extended の状態は次である。

- `llm_extract_fields` v1 は backend step catalog、graph validation / output schema inference、frontend palette / Inspector、preview summary、sample pipeline 作成 script まで実装済み。
- confidence は LLM の自己申告ではなく、evidence grounding、required、type / enum validation から HaoHao 側で決定論的に算出する。
- 専用 smoke `make smoke-data-pipeline-llm-extract-fields` で pass run と needs_review run を検証する。local LM Studio 依存のため通常 suite には含めない。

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

Phase 2 は Data Pipeline LLM node v1 の side track として実施した。Month4 core の RAG 製品化とは独立して完了扱いにする。

#### 5. `llm_extract_fields` v1 を追加する

- Status: 完了。新 step type `llm_extract_fields` を backend step catalog、graph validation、output schema inference、frontend palette / Inspector に追加した。
- v1 の config は `textColumn`、`contextColumns`、`fields`、`promptVersion`、`outputPrefix`、`confidenceThreshold`、`maxInputChars`、`maxRows` を扱う。
- v1 provider は tenant Drive OCR structured extraction policy の local runtime に限定する。`structuredExtractor=lmstudio` または `ollama` のみ許可し、remote provider は扱わない。
- `fields` は field name、description、type、required、enumValues を持つ。LLM の出力値は候補として扱い、最終的な業務判定は後続の `confidence_gate`、`validate`、`quarantine`、`human_review` に渡す。
- LLM には structured JSON output を要求する。LM Studio / Ollama の応答揺れに備えて、JSON object、bare array、説明文付き JSON、`<think>` 付き fenced JSON、文字列 confidence を parser で許容する。
- provider timeout、parse failure、evidence missing、low confidence は run 全体を即失敗させず、行単位で `failed` または `needs_review` に落とす。

#### 6. LLM output / metadata / review 連携を固定する

- `llm_extract_fields` は上流列を保持し、field ごとの通常列、`*_confidence`、`*_evidence_json`、`fields_json`、`llm_status`、`llm_confidence`、`llm_reason`、`llm_warnings_json` を出力する。
- `outputPrefix` は configured field columns と LLM metadata columns の両方に適用できる。v1 で複数 LLM node を置く場合は prefix を設定する。
- `data_pipeline_run_steps.metadata.llmExtractFields` には `model_policy`、`model`、`prompt_version`、`input_rows`、`completed_rows`、`needs_review_rows`、`failed_rows`、`avg_confidence`、`provider_errors`、`warnings`、`latency_ms`、`text_column`、`field_count` を保存する。
- raw prompt / raw response は保存しない。
- `llm_status=needs_review` と `llm_confidence` は `confidence_gate` に接続できる。required 欠損や型不一致は `validate -> quarantine` へ渡せる。
- `human_review(createReviewItems=true)` は LLM の reason、evidence、warnings を review reason として使える。専用 smoke で review item の `sourceSnapshot` に LLM 候補、confidence、status、warnings が残ることを確認する。

#### 7. LLM runbook を更新する

- Status: 完了。`docs/data-pipeline-llm-node.md` と `docs/data-pipeline.md` に、背景、目的、向く使い方、向かない使い方、confidence 算出、sample pipeline の見方、local runtime の前提を追加した。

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
- 専用 smoke `make smoke-data-pipeline-llm-extract-fields` が pass / needs_review の両方を検証する。

## Public Interfaces

- 既存 RAG API:
  - `POST /api/v1/drive/rag/query`
  - response の `retrievalTrace` は debug / admin 表示に使う。通常利用者向けの回答 contract は壊さない。
- 新規 Data Pipeline step type:
  - `llm_extract_fields`
- `llm_extract_fields` config:
  - `textColumn?: string`
  - `contextColumns?: string[]`
  - `fields: Array<{ name: string; description?: string; type?: "string" | "number" | "integer" | "date" | "boolean" | "json"; required?: boolean; enumValues?: string[] }>`
  - `promptVersion?: string`
  - `outputPrefix?: string`
  - `confidenceThreshold?: number`
  - `maxInputChars?: number`
  - `maxRows?: number`
- `llm_extract_fields` output columns:
  - configured field columns
  - configured field confidence columns: `<field>_confidence`
  - configured field evidence columns: `<field>_evidence_json`
  - `fields_json`
  - `llm_status`
  - `llm_confidence`
  - `llm_reason`
  - `llm_warnings_json`
- `data_pipeline_run_steps.metadata` stable keys:
  - `llmExtractFields.model_policy`
  - `model`
  - `prompt_version`
  - `input_rows`
  - `completed_rows`
  - `needs_review_rows`
  - `failed_rows`
  - `avg_confidence`
  - `provider_errors`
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
node --check scripts/smoke-data-pipeline.mjs
go test ./backend/internal/service
npm --prefix frontend run build
make smoke-data-pipeline-llm-extract-fields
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

```bash
make smoke-data-pipeline-llm-extract-fields
```

- unit test で step catalog、graph validation、output schema inference、invalid config rejection、metadata aggregation を確認する。
- service / smoke で `drive_file -> extract_text -> llm_extract_fields -> confidence_gate -> validate -> quarantine -> human_review -> output` を確認する。
- provider timeout、JSON parse failure、schema mismatch、evidence missing、low confidence、raw response disabled を確認する。
- review item 作成時に LLM 候補、confidence、evidence、reason が追えることを確認する。

## Assumptions

- Month 4 の親計画は Local Search / RAG の製品化が中心であり、core 完了判定も RAG 製品化に置く。
- `llm_extract_fields` v1 は Month 4 内で扱うが、Month4 core とは別の extended / Data Pipeline side track として完了判定を分ける。
- Data Pipeline 側の Month 4 は、`docs/DATA_PIPELINE_M01_M03_IMPLEMENTATION_PLAN.md` の `llm_extract_fields` v1 記述を前提にする。
- v1 の LLM / RAG runtime は local runtime に限定する。remote LLM provider は Month 4 の範囲外とする。
- broad RAG smoke は CI 必須 gate ではなく、任意の長時間評価として扱う。
- LLM node は候補生成 node であり、最終判断は deterministic validation、confidence gate、human review、quarantine に渡す。
