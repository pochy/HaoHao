# Data Pipeline ノードリファレンス

Block Library にある **37 種類**の pipeline node について、1 node 1 ファイルで詳細説明しています。利用者向けマニュアル [`data-pipeline-manual.md`](../data-pipeline-manual.md) は操作手順の正本です。本ディレクトリは **各 node の概念・設定・ユースケース** に特化したリファレンスです。

正本の step catalog は [`backend/internal/service/data_pipeline_step_catalog.go`](../../backend/internal/service/data_pipeline_step_catalog.go) および API `GET /api/v1/data-pipelines/step-catalog` です。

## 読み方

各ファイルは次の構成で統一しています。

- メタ情報（カテゴリ、実行経路、upstream 本数）
- まず理解するポイント（何を受け取り、何を返し、責務をどこに絞るか）
- いつ使うか / 使わない方がよい場合
- Mermaid による DAG・処理の流れ・入出力のイメージ
- 入出力契約（行数への影響、列数への影響）
- Config 一覧、設定の考え方、JSON 例
- Preview / Run の注意
- Graph 制約、接続のコツ、設計パターン
- よくある間違い、レビュー観点チェックリスト
- **ユースケース 3 例**（シナリオ、DAG、設定要点、期待出力）
- よく一緒に使うノード、トラブルシュート、関連資料

## カテゴリ別索引

### 入力 / 出力（2）

| Node | step type | ドキュメント |
| --- | --- | --- |
| 入力 | `input` | [input.md](./input.md) |
| 出力 | `output` | [output.md](./output.md) |

### 抽出（8）

| Node | step type | ドキュメント |
| --- | --- | --- |
| テキスト抽出 | `extract_text` | [extract_text.md](./extract_text.md) |
| JSON 抽出 | `json_extract` | [json_extract.md](./json_extract.md) |
| Excel 抽出 | `excel_extract` | [excel_extract.md](./excel_extract.md) |
| 文書分類 | `classify_document` | [classify_document.md](./classify_document.md) |
| フィールド抽出 | `extract_fields` | [extract_fields.md](./extract_fields.md) |
| LLM フィールド抽出 | `llm_extract_fields` | [llm_extract_fields.md](./llm_extract_fields.md) |
| テーブル抽出 | `extract_table` | [extract_table.md](./extract_table.md) |
| 商品抽出 | `product_extraction` | [product_extraction.md](./product_extraction.md) |

### 変換（11）

| Node | step type | ドキュメント |
| --- | --- | --- |
| プロファイル | `profile` | [profile.md](./profile.md) |
| 縦結合 | `union` | [union.md](./union.md) |
| 結合 | `join` | [join.md](./join.md) |
| 結合付加 | `enrich_join` | [enrich_join.md](./enrich_join.md) |
| エンティティ名寄せ | `entity_resolution` | [entity_resolution.md](./entity_resolution.md) |
| 単位変換 | `unit_conversion` | [unit_conversion.md](./unit_conversion.md) |
| 関係抽出 | `relationship_extraction` | [relationship_extraction.md](./relationship_extraction.md) |
| 変換 | `transform` | [transform.md](./transform.md) |
| パーティションフィルター | `partition_filter` | [partition_filter.md](./partition_filter.md) |
| ウォーターマークフィルター | `watermark_filter` | [watermark_filter.md](./watermark_filter.md) |
| SCD2 スナップショット | `snapshot_scd2` | [snapshot_scd2.md](./snapshot_scd2.md) |

### 品質（13）

| Node | step type | ドキュメント |
| --- | --- | --- |
| 言語検出 | `detect_language_encoding` | [detect_language_encoding.md](./detect_language_encoding.md) |
| クレンジング | `clean` | [clean.md](./clean.md) |
| 標準化 | `canonicalize` | [canonicalize.md](./canonicalize.md) |
| PII マスク | `redact_pii` | [redact_pii.md](./redact_pii.md) |
| 重複検出 | `deduplicate` | [deduplicate.md](./deduplicate.md) |
| 正規化 | `normalize` | [normalize.md](./normalize.md) |
| 検証 | `validate` | [validate.md](./validate.md) |
| 信頼度ゲート | `confidence_gate` | [confidence_gate.md](./confidence_gate.md) |
| 隔離 | `quarantine` | [quarantine.md](./quarantine.md) |
| 条件分岐 | `route_by_condition` | [route_by_condition.md](./route_by_condition.md) |
| 人手レビュー | `human_review` | [human_review.md](./human_review.md) |
| サンプル比較 | `sample_compare` | [sample_compare.md](./sample_compare.md) |
| 品質レポート | `quality_report` | [quality_report.md](./quality_report.md) |

### スキーマ（3）

| Node | step type | ドキュメント |
| --- | --- | --- |
| スキーママッピング | `schema_mapping` | [schema_mapping.md](./schema_mapping.md) |
| スキーマ補完 | `schema_completion` | [schema_completion.md](./schema_completion.md) |
| スキーマ推定 | `schema_inference` | [schema_inference.md](./schema_inference.md) |

## 専門ドキュメント（横断）

| トピック | ドキュメント |
| --- | --- |
| LLM 抽出の設計・運用 | [data-pipeline-llm-node.md](../data-pipeline-llm-node.md) |
| Draft Run Preview | [data-pipeline-draft-run-preview.md](../data-pipeline-draft-run-preview.md) |
| 非構造化処理の背景 | [data-pipeline-unstructured-processing.md](../data-pipeline-unstructured-processing.md) |
| Input のファイル種別 | [data-pipeline-input-file-types.md](../data-pipeline-input-file-types.md) |
