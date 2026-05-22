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

「外部依存」列は、そのノードを使うときに **LLM / OCR / Drive / 別 Dataset / レビューキューなど、ノード固有で追加依存するサービス・システム** があるかを示します。HaoHao API、Pipeline 実行エンジン、内部 DB / ClickHouse など全ノード共通の実行基盤は、この列では原則省略します。

```mermaid
flowchart LR
    Input["入力 / 出力\ninput / output"] --> Extract["抽出\nOCR / JSON / Excel / LLM / table"]
    Extract --> Transform["変換\nprofile / transform / join / union"]
    Transform --> Quality["品質\nclean / normalize / validate\nredact / quarantine"]
    Quality --> Schema["スキーマ\nschema inference / mapping / completion"]
    Schema --> Output["出力\nmanaged Work table"]

    Extract -. non-SQL / external .-> Hybrid["Hybrid path\nDrive / OCR / LLM / review"]
    Transform -. SQL compile .-> SQL["SQL-only path\nClickHouse SELECT / CTE"]
    Quality -. SQL compile .-> SQL
```

### 入力 / 出力（2）

| Node | step type | 外部依存 | ドキュメント |
| --- | --- | --- | --- |
| 入力 | `input` | あり: 入力元（Dataset / Work table / Drive） | [input.md](./input.md) |
| 出力 | `output` | あり: 出力先（Work table / ClickHouse） | [output.md](./output.md) |

### 抽出（8）

| Node | step type | 外部依存 | ドキュメント |
| --- | --- | --- | --- |
| テキスト抽出 | `extract_text` | あり: OCR（Drive OCR） | [extract_text.md](./extract_text.md) |
| JSON 抽出 | `json_extract` | なし | [json_extract.md](./json_extract.md) |
| Excel 抽出 | `excel_extract` | あり: Drive file / Excel 解析 | [excel_extract.md](./excel_extract.md) |
| 文書分類 | `classify_document` | なし（ルール分類） | [classify_document.md](./classify_document.md) |
| フィールド抽出 | `extract_fields` | なし（正規表現） | [extract_fields.md](./extract_fields.md) |
| LLM フィールド抽出 | `llm_extract_fields` | あり: LLM | [llm_extract_fields.md](./llm_extract_fields.md) |
| テーブル抽出 | `extract_table` | なし（テキスト解析） | [extract_table.md](./extract_table.md) |
| 商品抽出 | `product_extraction` | あり: Drive 商品抽出 | [product_extraction.md](./product_extraction.md) |

### 変換（11）

| Node | step type | 外部依存 | ドキュメント |
| --- | --- | --- | --- |
| プロファイル | `profile` | なし | [profile.md](./profile.md) |
| 縦結合 | `union` | なし | [union.md](./union.md) |
| 結合 | `join` | なし（graph 内 2 入力） | [join.md](./join.md) |
| 結合付加 | `enrich_join` | あり: 右側 Dataset / Work table | [enrich_join.md](./enrich_join.md) |
| エンティティ名寄せ | `entity_resolution` | 条件付き: 辞書 / マスタ | [entity_resolution.md](./entity_resolution.md) |
| 単位変換 | `unit_conversion` | 条件付き: 換算表 | [unit_conversion.md](./unit_conversion.md) |
| 関係抽出 | `relationship_extraction` | なし（正規表現） | [relationship_extraction.md](./relationship_extraction.md) |
| 変換 | `transform` | なし | [transform.md](./transform.md) |
| パーティションフィルター | `partition_filter` | なし | [partition_filter.md](./partition_filter.md) |
| ウォーターマークフィルター | `watermark_filter` | 条件付き: 前回 Run watermark | [watermark_filter.md](./watermark_filter.md) |
| SCD2 スナップショット | `snapshot_scd2` | なし（入力内履歴計算） | [snapshot_scd2.md](./snapshot_scd2.md) |

### 品質（13）

| Node | step type | 外部依存 | ドキュメント |
| --- | --- | --- | --- |
| 言語検出 | `detect_language_encoding` | なし（ローカル判定） | [detect_language_encoding.md](./detect_language_encoding.md) |
| クレンジング | `clean` | なし | [clean.md](./clean.md) |
| 標準化 | `canonicalize` | 条件付き: 表記揺れ辞書 | [canonicalize.md](./canonicalize.md) |
| PII マスク | `redact_pii` | なし（パターン検出） | [redact_pii.md](./redact_pii.md) |
| 重複検出 | `deduplicate` | なし | [deduplicate.md](./deduplicate.md) |
| 正規化 | `normalize` | 条件付き: 変換辞書 | [normalize.md](./normalize.md) |
| 検証 | `validate` | 条件付き: 業務ルール定義 | [validate.md](./validate.md) |
| 信頼度ゲート | `confidence_gate` | なし | [confidence_gate.md](./confidence_gate.md) |
| 隔離 | `quarantine` | なし | [quarantine.md](./quarantine.md) |
| 条件分岐 | `route_by_condition` | なし | [route_by_condition.md](./route_by_condition.md) |
| 人手レビュー | `human_review` | 条件付き: レビューキュー / 人手運用 | [human_review.md](./human_review.md) |
| サンプル比較 | `sample_compare` | なし（同一行内比較） | [sample_compare.md](./sample_compare.md) |
| 品質レポート | `quality_report` | なし | [quality_report.md](./quality_report.md) |

### スキーマ（3）

| Node | step type | 外部依存 | ドキュメント |
| --- | --- | --- | --- |
| スキーママッピング | `schema_mapping` | 条件付き: ターゲットスキーマ定義 | [schema_mapping.md](./schema_mapping.md) |
| スキーマ補完 | `schema_completion` | 条件付き: ターゲットスキーマ定義 | [schema_completion.md](./schema_completion.md) |
| スキーマ推定 | `schema_inference` | なし（サンプル推定） | [schema_inference.md](./schema_inference.md) |

## 専門ドキュメント（横断）

```mermaid
flowchart TB
    Manual["利用者向けマニュアル\ndata-pipeline-manual.md"] --> Ref["Node reference\nthis directory"]
    Impl["実装計画\ndata-pipeline.md"] --> Ref
    Notebook["Notebook API利用案\njupyter-notebook-api-usage.md"] --> Ref
    GCP["GCP構成案\ngcp-unstructured-data-pipeline-architecture.md"] --> Ref
    Ref --> Nodes["37 node docs\ninput / clean / normalize / ..."]
```

| トピック | ドキュメント |
| --- | --- |
| LLM 抽出の設計・運用 | [data-pipeline-llm-node.md](../data-pipeline-llm-node.md) |
| Draft Run Preview | [data-pipeline-draft-run-preview.md](../data-pipeline-draft-run-preview.md) |
| 非構造化処理の背景 | [data-pipeline-unstructured-processing.md](../data-pipeline-unstructured-processing.md) |
| Input のファイル種別 | [data-pipeline-input-file-types.md](../data-pipeline-input-file-types.md) |
| Jupyter Notebook からの API 利用案 | [jupyter-notebook-api-usage.md](./jupyter-notebook-api-usage.md) |
| GCP 上の非構造化データ Pipeline 構成案 | [gcp-unstructured-data-pipeline-architecture.md](./gcp-unstructured-data-pipeline-architecture.md) |
