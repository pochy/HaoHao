# Agent Knowledge Index

作成日: 2026-05-16

## 目的

この文書は、HaoHao repository を別セッションの AI agent / 開発者が扱うときの入口です。docs が多いため、作業タイプごとに最初に読むべき文書、見るべきコード、最低限の検証コマンドをまとめます。

原則:

- まず `git status --short` を確認する。
- 既存のユーザー変更や未追跡ファイルは勝手に削除しない。
- GitHub 情報が必要な場合は `gh` を優先する。
- Data Pipeline / Drive / Dataset / Gold は DB、API、frontend、ClickHouse、authorization が絡むため、単一ファイルだけで判断しない。

## 共通で読むもの

最初に読む:

- `AGENTS.md`
- `docs/NEXT_IMPLEMENTATION_PLAN.md`
- `docs/DATA_PIPELINE_M01_M03_RETROSPECTIVE_2026-05-16.md`
- `docs/LARGE_UPLOAD_STORAGE_SESSION_RETROSPECTIVE_2026-05-16.md`
- `docs/DATA_PIPELINE_M01_M03_SESSION_HANDOFF.md`
- `docs/SESSION_RETROSPECTIVE_2026-05-21_DRIVE_PIPELINE_LLM_PREVIEW.md`

Data Pipeline docs の命名:

- `DATA_PIPELINE_M01_M03_*`: Month 1 から Month 3 までの全体実装、現状、引き継ぎ、振り返り。
- `DATA_PIPELINE_M02_*`: Month 2 の失敗処理 / review / quarantine 詳細。
- `DATA_PIPELINE_M03_*`: Month 3 の UI schema / validation endpoint / hardening 詳細。

共通コマンド:

```bash
git status --short
go test ./backend/...
npm --prefix frontend run build
git diff --check
```

OpenAPI / generated type を触った場合:

```bash
make gen
go test ./backend/internal/api
npm --prefix frontend run build
```

## Auth / Account / Tenant Admin を触る場合

読む docs:

- `docs/AUTH_AUTHZ_CURRENT_STATE.md`
- `docs/RUNBOOK_ACCOUNT_SETTINGS.md`
- `docs/RUNBOOK_TENANT_USER_ONBOARDING.md`
- `docs/RUNBOOK_DEV_CADDY_REVERSE_PROXY.md`

見るコード:

- `backend/internal/api/account.go`
- `backend/internal/api/tenant_admin.go`
- `backend/internal/service/account_service.go`
- `backend/internal/service/tenant_admin_service.go`
- `backend/internal/service/session_service.go`
- `db/queries/users.sql`
- `db/queries/identities.sql`
- `db/queries/tenant_admin.sql`
- `db/queries/password_reset_tokens.sql`
- `frontend/src/views/AccountView.vue`
- `frontend/src/views/ForgotPasswordView.vue`
- `frontend/src/views/ResetPasswordView.vue`
- `frontend/src/views/tenant-admin/TenantAdminTenantMembersView.vue`

検証:

```bash
GOCACHE=/tmp/haohao-go-build go test ./backend/internal/service ./backend/internal/api
npm --prefix frontend run build
```

OpenAPI / sqlc を触った場合:

```bash
GOCACHE=/tmp/haohao-go-build ./scripts/gen.sh
```

注意:

- `AUTH_MODE=zitadel` では local password login (`POST /api/v1/login`) は無効。API smoke で local login が必要な場合は別ポートで `AUTH_MODE=local` を明示して起動する。
- password reset request はアカウント存在有無を漏らさないため、UI は存在する email / 存在しない email で同じ成功表示にする。
- tenant admin password reset は password を直接設定せず、同一 tenant の active member に reset URL を発行する。`AUTH_MODE=zitadel` では reset 完了時に Zitadel password と local password hash の両方を更新する。
- local reset token の平文は DB に保存しない。`password_reset_tokens.token_hash` と `outbox_events` の email body を確認する。
- Zitadel password policy など provider 由来の拒否は `internal server error` にしない。`IdentityProviderError` として provider response body の detail を Browser API の `400` detail に返し、frontend の `toApiErrorMessage` で画面表示する。
- `account-smoke-20260521@example.com`、`reset-admin-smoke@example.com`、`reset-target-smoke@example.com` はローカル検証用。資格情報は会話ではなく DB / script / runbook の手順から再作成する。

## Data Pipeline Runtime を触る場合

読む docs:

- `docs/DATA_PIPELINE_M01_M03_CURRENT_STATE.md`
- `docs/DATA_PIPELINE_M01_M03_IMPLEMENTATION_PLAN.md`
- `docs/DATA_PIPELINE_M01_M03_RETROSPECTIVE_2026-05-16.md`
- `docs/DATA_PIPELINE_M03_VALIDATION_ENDPOINT_PLAN.md`
- `docs/data-pipeline-draft-run-preview.md`
- `docs/SESSION_RETROSPECTIVE_2026-05-21_DRIVE_PIPELINE_LLM_PREVIEW.md`

見るコード:

- `backend/internal/service/data_pipeline_graph.go`
- `backend/internal/service/data_pipeline_compile.go`
- `backend/internal/service/data_pipeline_unstructured.go`
- `backend/internal/service/data_pipeline_service.go`
- `backend/internal/service/data_pipeline_output_schema.go`
- `db/queries/data_pipelines.sql`
- `db/migrations/0040_data_pipelines.up.sql`
- `db/migrations/0041_data_pipeline_run_outputs.up.sql`

検証:

```bash
go test ./backend/internal/service
go test ./backend/...
make smoke-data-pipeline-suite
```

注意:

- `data_pipeline_run_steps.metadata` は step 単位の実行結果 summary。
- `data_pipeline_run_outputs.metadata` は output 成果物の summary。
- ClickHouse の行データ列は後続 node が読む判定や注釈。
- metadata と行データ列を混同しない。
- Data Pipeline run と hybrid preview は、ClickHouse / LLM runtime へ同時突入させない。tenant 単位の advisory lock で順番待ちする。
- hybrid preview は backend cache で前段 node の materialized table を再利用する。`3 -> 4 -> 5 -> 6` の preview で毎回 `llm_extract_fields` を再実行するのは不具合。
- `outbox_events.status = processing` が古いまま残る場合は、stale reclaim 対象かを確認する。JOB は stuck せず再 claim されるべき。

## Drive / OpenFGA / Tenant Admin を触る場合

読む docs:

- `docs/DRIVE_OPENFGA_PERMISSIONS_SPEC.md`
- `docs/SESSION_RETROSPECTIVE_2026-05-21_DRIVE_PIPELINE_LLM_PREVIEW.md`
- `.agents/skills/haohao-drive-debug/SKILL.md`

見るコード:

- `backend/internal/service/drive_authorization_service.go`
- `backend/internal/service/drive_service.go`
- `backend/internal/service/drive_item_operations_service.go`
- `backend/internal/service/drive_types.go`
- `scripts/create-llm-extract-fields-pipeline-samples.mjs`

検証:

```bash
GOCACHE=/tmp/haohao-go-build go test ./backend/internal/service ./backend/internal/api
```

注意:

- HaoHao の `tenant_admin` は、所属 tenant のすべての機能、ファイル、フォルダ、Data Pipeline、成果物を読み書きできる。OpenFGA の resource tuple が無いことを tenant admin denial の理由にしない。
- 「DB 的には acme のファイル」でも、対象 user で Drive UI/API に見えなければサンプルとしては失敗。必ず `acme-admin@example.com` など tenant admin 視点でも確認する。
- sample script は uploader だけに見える状態にしない。同一 tenant の検証対象ユーザーが見える必要がある。

## 大容量 Upload / Storage 障害を調査する場合

読む docs:

- `docs/runbooks/large-upload-storage-incidents.md`
- `docs/LARGE_UPLOAD_STORAGE_SESSION_RETROSPECTIVE_2026-05-16.md`
- `docs/TUTORIAL_SEAWEEDFS_DRIVE_PLAN.md`
- `docs/RUNBOOK_OBSERVABILITY.md`

見る対象:

- Drive upload: SeaweedFS log、`file_objects`、`backend/internal/api/drive_files.go`、`backend/internal/service/s3_file_storage.go`
- Dataset import: `dataset_import_jobs`、`outbox_events`、ClickHouse `system.disks` / `system.parts`
- Docker Desktop: `docker system df`、build cache、local volumes

代表コマンド:

```bash
docker logs --tail 200 haohao-seaweedfs
docker exec haohao-clickhouse df -h /var/lib/clickhouse /var/log/clickhouse-server /tmp
docker exec haohao-clickhouse clickhouse-client --query "SELECT name, formatReadableSize(free_space) FROM system.disks"
docker system df
```

注意:

- Drive upload の 500 は API bug とは限らない。SeaweedFS の `No writable volumes` / `no free volumes left` を確認する。
- ClickHouse の `Cannot reserve ... not enough space` は Docker Desktop の Linux VM disk 全体が埋まっている場合がある。
- `docker system prune --volumes` は PostgreSQL / ClickHouse / SeaweedFS の dev data を消し得るため、安易に使わない。

2026-05-19 の関連 commit:

- `a8d69834793d106cd84918f42bcd693a719aecca` (`Harden large upload storage handling`)
- Drive storage capacity error を HTTP 507 / `drive.storage_capacity_exhausted` に分類。
- raw Drive route の 5xx / 507 で `application_error` と stack trace を出す。
- Dataset import に ClickHouse free space 事前 check、staging table import、失敗時 cleanup、outbox retry 抑制を追加。

関連変更の検証:

```bash
go test ./backend/internal/api ./backend/internal/service
git diff --cached --check
```

## Data Pipeline UI / Inspector を触る場合

読む docs:

- `docs/data-pipeline/README.md`（全 37 step type のノード別リファレンス索引。各 `{step_type}.md` にユースケース 3 例）
- `docs/data-pipeline-manual.md`（利用者向け操作マニュアル）
- `docs/DATA_PIPELINE_M03_UI_COLUMN_INFERENCE.md`
- `docs/DATA_PIPELINE_M03_VALIDATION_ENDPOINT_PLAN.md`
- `docs/DATA_PIPELINE_M01_M03_RETROSPECTIVE_2026-05-16.md`

見るコード:

- `frontend/src/views/DataPipelineDetailView.vue`
- `frontend/src/components/DataPipelineFlowBuilder.vue`
- `frontend/src/components/DataPipelineInspector.vue`
- `frontend/src/components/DataPipelinePreviewPanel.vue`
- `frontend/src/stores/data-pipelines.ts`
- `frontend/src/api/data-pipelines.ts`
- `frontend/src/i18n/messages.ts`

検証:

```bash
npm --prefix frontend run build
git diff --check
```

注意:

- Inspector の missing-column warning は backend validation result を primary source にする。
- frontend fallback 推論は endpoint が取得できない場合の保険。
- 新しい node / 出力列を追加したら、runtime 出力、validation endpoint、Inspector fallback、smoke を同時に確認する。
- `TestInferOutputSchemasCoversEveryCatalogStep` は `dataPipelineStepCatalog` の全 step type が backend `inferOutputSchemas` で non-empty schema を返すことを確認する。step 追加時にこのテストが落ちた場合は、frontend fallback より先に backend schema 推論を更新する。
- 保存済み Data Pipeline の missing-column warning は validation endpoint を正本にする。validation 未取得時は Inspector の local fallback warning を出さず、列候補生成の fallback だけを残す。
- ノード別ドキュメントの再生成: `python3 scripts/generate_data_pipeline_node_docs.py`（catalog / `defaultConfig` / `messages.ts` から `docs/data-pipeline/*.md` を出力）

## SCD2 / Snapshot / Work table を触る場合

読む docs:

- `docs/DATA_PIPELINE_M01_M03_RETROSPECTIVE_2026-05-16.md`
- `docs/DATA_PIPELINE_M01_M03_SESSION_HANDOFF.md`
- `docs/DATA_PIPELINE_M01_M03_CURRENT_STATE.md`

見るコード:

- `backend/internal/service/data_pipeline_compile.go`
- `backend/internal/service/data_pipeline_service.go`
- `backend/internal/service/dataset_service.go`
- `backend/internal/api/datasets.go`
- `frontend/src/components/DatasetWorkTableBrowser.vue`
- `frontend/src/views/DatasetGoldDetailView.vue`

検証:

```bash
go test ./backend/internal/service ./backend/internal/api
make smoke-data-pipeline-snapshot-scd2
make smoke-data-pipeline-snapshot-append
make smoke-data-pipeline-snapshot-merge
make smoke-data-pipeline-snapshot-merge-backfill
npm --prefix frontend run build
```

注意:

- `current_only` merge は stage 側の `is_current=1` だけを見る。
- `rebuild_key_history` は stage に含まれる key の履歴全体を再計算する。
- `deleteDetection=close_current` と `sameValidFromPolicy=reject` は backend / smoke / Output 設定 UI まで実装済み。
- composite key drilldown は `scd2Summary.keyColumns` と `scd2-history?keyColumns=...&keyValues=...` で実装済み。

## Gold / Dataset / Lineage を触る場合

読む docs:

- `docs/DATA_PIPELINE_M01_M03_RETROSPECTIVE_2026-05-16.md`
- `docs/DATA_PIPELINE_M01_M03_CURRENT_STATE.md`
- `docs/DATA_LINEAGE_DEPENDENCY_GRAPH.md`

見るコード:

- `backend/internal/service/dataset_gold_service.go`
- `backend/internal/api/dataset_gold_publications.go`
- `backend/internal/service/dataset_service.go`
- `backend/internal/service/medallion_catalog_service.go`
- `frontend/src/views/DatasetGoldDetailView.vue`
- `frontend/src/views/DatasetsView.vue`
- `frontend/src/components/DatasetWorkTableBrowser.vue`

検証:

```bash
go test ./backend/internal/service ./backend/internal/api
npm --prefix frontend run build
```

注意:

- Gold publication は Work table 起点。
- Data Pipeline output は managed Work table として登録されるため、Gold とは Work table を介してつながる。
- Gold detail は `sourceScd2Summary`、`sourceDataPipelineRun`、`sourceDataPipelineRun.qualitySummary` を表示する。
- Gold publish history の各 run row も `sourceDataPipelineRun` を返し、UI から同期元 Data Pipeline detail の該当 `runPublicId` / `outputNodeId` へ戻れる。
- `dataset_gold_publish_runs.source_data_pipeline_run_id` / `source_data_pipeline_run_output_id` を追加済み。新規 Gold publish run は作成時点の source Data Pipeline run/output を保存し、表示時は保存済み output を優先する。既存行や参照欠落時だけ `source_work_table_id` から最新 completed output へ fallback する。
- Data Pipeline output row は `latestGoldPublication` から Gold detail へ進める。

## Drive / OCR / Product Extraction を触る場合

読む docs:

- `docs/TUTORIAL_P19_DRIVE_LOCAL_OCR_PRODUCT_EXTRACTION.md`
- `docs/TUTORIAL_OPENFGA_P9_DRIVE_PRODUCT_COMPLETION.md`
- `docs/RUNBOOK_DRIVE_PADDLEOCR.md`
- `docs/RUNBOOK_DRIVE_LMSTUDIO_OCR.md`

使う skill:

- `.agents/skills/haohao-drive-debug`

見るコード:

- `backend/internal/service/drive_*.go`
- `backend/internal/service/drive_ocr_service.go`
- `backend/internal/service/drive_product_extraction*.go`
- `frontend/src/views/DriveView.vue`
- `frontend/src/components/DriveFileDetailPage.vue`

検証:

```bash
go test ./backend/internal/service ./backend/internal/api
npm --prefix frontend run build
```

注意:

- Drive visibility 問題は DB row、workspace/folder、API response、authorization filtering、frontend filters の順で見る。
- OpenFGA / Dataset resource permission と DB tenant guard を混同しない。

## Local Search / RAG を触る場合

読む docs:

- `docs/VECTOR_SEARCH_RAG_IMPLEMENTATION_PLAN.md`
- `docs/DRIVE_AGENTIC_RAG_IMPLEMENTATION_PLAN.md`
- `docs/RUNBOOK_VECTOR_SEARCH_RAG.md`
- `docs/RUNBOOK_OPENWEBUI_RURI_EMBEDDINGS.md`

見るコード:

- `backend/internal/service/local_search_service.go`
- `backend/internal/service/drive_rag_service.go`
- `backend/internal/service/tenant_settings_service.go`
- `frontend/src/views/DriveView.vue`
- `frontend/src/views/tenant-admin/TenantAdminTenantDrivePolicyView.vue`

注意:

- RAG smoke は local model latency と outbox indexing readiness に左右される。
- policy disabled、runtime unavailable、index 未完了、citation 不足を分けて見る。
- 外部 cloud AI / OCR API は既定で使わない。local runtime と tenant policy を優先する。

## OpenFGA / Authorization を触る場合

読む docs:

- `docs/DRIVE_OPENFGA_PERMISSIONS_SPEC.md`
- `docs/OPENFGA_IMPLEMENTATION_PLAN.md`
- `docs/runbooks/drive-openfga-dr.md`

見るコード:

- `backend/internal/service/authorization*.go`
- `backend/internal/service/dataset_authorization_service.go`
- `backend/internal/service/drive_authorization_service.go`
- `backend/internal/service/openfga*.go`

注意:

- tenant-aware table は必ず `tenant_id` で絞る。
- tenant 外 resource は原則 404 として隠す。
- Drive file body、OCR text、embedding、RAG context、product extraction は source file 権限なしに読めない前提。

## DB / sqlc / migration を触る場合

読む docs:

- `docs/RUNBOOK_OPERABILITY.md`
- `docs/DATA_PIPELINE_M01_M03_CURRENT_STATE.md`

使う skill:

- `.agents/skills/haohao-db-dev`
- `.agents/skills/supabase-postgres-best-practices`

見る場所:

- `db/migrations/*.sql`
- `db/queries/*.sql`
- `backend/internal/db/*.go`

検証:

```bash
make gen
go test ./backend/...
```

注意:

- migration を追加したら down migration も確認する。
- sqlc query を変えたら generated code と API / service call site を同時に確認する。

## Frontend visual / browser check を触る場合

読む docs:

- `docs/TUTORIAL_P9_UI_PLAYWRIGHT_E2E.md`
- `docs/DATA_PIPELINE_M01_M03_RETROSPECTIVE_2026-05-16.md`

検証:

```bash
npm --prefix frontend run build
```

browser 確認:

- local target は `agent-browser` を使う。
- `make up`
- `make backend-dev`
- `make frontend-dev`

注意:

- local login / OIDC mode の違いで browser smoke が失敗することがある。
- UI smoke は API smoke より session state に依存する。
- Data Pipeline detail / Gold detail / Work table preview は、できれば固定 sample public ID を使って確認する。

## 現在の代表未完了リスト

Data Pipeline:

- Month 3 v1 と optional hardening は完了扱い。`mark_deleted` と `latest_ingested_wins` は実装済み。
- SCD2 の概念、列の意味、HaoHao での `snapshot_scd2` / `scd2_merge` の違い、使いどころ、誤解しやすい点は `docs/DATA_PIPELINE_M01_M03_CURRENT_STATE.md` の「SCD2 を初めて読む人向けの説明」を参照する。
- `highest_source_priority_wins`、`highest_confidence_wins`、`manual_review_wins` などの追加 winner policy は業務要件が決まってから検討する。
- output schema inference は保存済み pipeline の通常経路では backend validation / preview の `outputSchemas` を正本にする。frontend palette / node catalog は `/api/v1/data-pipelines/step-catalog` 取得へ移行済み。`frontend/src/utils/data-pipeline-step-output-schema.ts` は new draft / validation 未取得時の fallback として残る。
- `validate` status column と quarantine 連携は実装済み。`validate` は `validation_status` / `validation_errors_json` を出し、`quarantine` は `statusColumn` 未指定時に `validation_status` を優先して `error` / `warning` を隔離対象にする。
- Month4 extended の `llm_extract_fields` v1 は実装済み。`docs/data-pipeline-llm-node.md` に背景、向く使い方、向かない使い方、confidence 算出、sample pipeline、専用 smoke をまとめている。
- 次の主タスクは Month4 core の Local Search / Drive RAG 製品化。quick / broad RAG smoke 分離、retrieval trace / failure reason UI、schema mapping evidence 運用、RAG runbook 更新を進める。

Gold / Lineage:

- Gold publish history と Data Pipeline run history の相互リンクは、publish history row から source run/output への deep link、publish run 作成時点の source run/output ID 永続化、既存行の best-effort backfill migration まで完了。
- 2026-05-16 local DB で `make db-up` により 0049 / 0050 を適用済み。`schema_migrations.version=50, dirty=false`、既存 `dataset_gold_publish_runs` の source run/output 参照は 4/4 件補完済み。`make smoke-data-pipeline-snapshot-merge` と `make smoke-data-pipeline-snapshot-merge-delete` も成功。
- source run step detail を Gold detail から直接見るかどうかの設計。

Review:

- review item assignee。
- review 修正値の再投入 run。
- review 履歴 UI。

AI coding:

- `haohao-data-pipeline-debug` skill。
- `haohao-openapi-gen` skill。
- smoke 結果を artifact / docs へ残す仕組み。
- local browser smoke session の標準化。
