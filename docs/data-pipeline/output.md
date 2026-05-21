# 出力（`output`）

## メタ情報

- **カテゴリ**: 入力 / 出力（`input_output`）
- **実行経路**: API プレビュー / 本番 Run ともに、入出力境界として ClickHouse ワークテーブルと連携します。
- **upstream**: 上流エッジ 1 本
- **upstream 本数（検証）**: 最小 1 / ちょうど 1 本
- **関連ドキュメント**: 
- [Data Pipeline 利用者マニュアル](../data-pipeline-manual.md)
- [UI と実装の概要](../data-pipeline-ui-and-implementation.md)
- [非構造化処理の背景](../data-pipeline-unstructured-processing.md)
- [Data Pipeline 概要](../data-pipeline.md)

## このノードでできること

**出力**（`output`）は、HaoHao Data Pipeline Block Library に登録される処理ステップです。ClickHouse 上の managed Work table へ結果を書き込み、スケジュール Run の最終成果物とする境界ノードです。 設定は Flow Builder の Inspector（Config UI / Config JSON）で編集し、Preview で最大 100 行程度のサンプルを確認できます。

UI の短い説明では「パイプライン結果を設定済みの出力先へ書き込みます。」と表現されています。

もう少し具体的には、最終的な書き込み先、表示名、書き込みモード、ストレージエンジンなどを設定します。

Run 完了時に managed Work table が作成または置換され、medallion catalog や Dataset UI から参照できます。Preview では output 直前の列構成を確認するのが最終チェックになります。

## まず理解するポイント

- **一言で言うと**: パイプライン結果を設定済みの出力先へ書き込みます。
- **実務上の意味**: パイプラインの最終結果を managed Work table へ書き込みます。下流利用者に見せる列、書き込みモード、ClickHouse engine 設定を確定する出口です。
- **UI 上の詳細説明**: 最終的な書き込み先、表示名、書き込みモード、ストレージエンジンなどを設定します。
- **入力の見方**: 最終整形済みの上流行。output columns を指定する場合は sourceColumn が存在する必要があります。
- **出力の見方**: ClickHouse 上の managed Work table。columns が空なら上流列をそのまま、指定時は定義した列だけを書き込みます。
- **このノードの責務**: `出力` は前後のノード全部を解決する万能処理ではなく、完成した行を保存し、利用者が参照できるテーブルにする役割に集中させると graph が読みやすくなります。

## いつ使うか / 使わない方がよい場合

### 使うとよい場面

- 完成した行を保存し、利用者が参照できるテーブルにする役割が必要で、Config で参照する列・キー・mode を説明できるとき。
- 出力の期待値を下流ノードや利用者に説明でき、Preview でサンプル確認できるとき。
- 同じ処理をスケジュール Run で繰り返し実行し、ClickHouse 上のテーブルを更新したいとき。
- 上流ノードまで含めた部分グラフを Draft Run Preview で検証済みのとき。

### 使わない方がよい場面

- 単一の SQL や Notebook で十分に表現でき、GUI で管理するメリットが小さいとき。
- 出力 が前提にする入力列・キー・ファイル参照をまだ用意できていないとき。
- 上流の列が未確定のまま 出力 の config を大量に書き、Preview を何度も再実行しているとき（先に profile や schema_inference を推奨）。
- 1 回きりの ad-hoc 分析だけが目的で、スケジュール運用や権限分離が不要なとき。
- グラフ上で upstream 本数の制約を満たせない（join/union/input のルール違反）とき。

## パイプライン上の位置づけ

```mermaid
flowchart LR
    UP[直前ノード] --> OUT[output]
    OUT --> CH[(ClickHouse 出力テーブル)]
```

上流エッジ 1 本 に従ってエッジを接続してください。複数入力を 1 行ストリームにまとめる場合は `join` / `union` を使い、単一 upstream ノードの後ろに直接 2 本を刺さないでください。


## 処理の流れ

```mermaid
flowchart TD
    A["上流データ / 設定"] --> B["1. 入力列を確認"]
    B --> C["2. columns で出力列を決める"]
    C --> D["3. writeMode に従って replace / append / scd2_merge する"]
    D --> E["4. engine と orderBy に従って保存先テーブルを作る"]
    E --> F["出力 の出力"]
```

上の図は実装内部の厳密な関数呼び出しではなく、利用者が Config を読むための概念図です。どの列を読み、どの列を増やし、どの行が下流へ進むのかを確認するために使ってください。

- columns で出力列を決める
- writeMode に従って replace / append / scd2_merge する
- engine と orderBy に従って保存先テーブルを作る

## 入出力契約を言葉で確認する

| 観点 | 内容 |
| --- | --- |
| 受け取るデータ | 最終整形済みの上流行。output columns を指定する場合は sourceColumn が存在する必要があります。 |
| 返すデータ | ClickHouse 上の managed Work table。columns が空なら上流列をそのまま、指定時は定義した列だけを書き込みます。 |
| 行数への影響 | 基本的には上流と同じ粒度です。ただし input / output は pipeline 境界なので、上流という概念が特殊です。 |
| 列数への影響 | columns を指定すると最終列だけに絞ります。空なら上流列を通します。 |

この表は、Config JSON を書く前の確認用です。特に **行数への影響** があるノードは、Preview の row_count を必ず見てください。行数が変わると下流の join、集計、output の期待値も変わります。


## 入出力のイメージ

```mermaid
flowchart TB
    subgraph IN["入力列のイメージ"]
        direction TB
        I1["最終整形済み列"]
    end
    subgraph NODE["出力"]
        direction TB
        N1["config に基づく変換"]
    end
    subgraph OUT["出力列のイメージ"]
        direction TB
        O1["ClickHouse managed Work table"]
    end
    IN --> NODE --> OUT
```

Preview では各 subgraph の列名がインスペクタの推奨スキーマと一致しているか確認します。欠損列は `missing_upstream_columns` 警告の対象になります。


## 設定（Config）

UI の既定値は `DataPipelineFlowBuilder` の `defaultConfig` に由来します。

| キー | 型の目安 | 説明 |
| --- | --- | --- |
| `displayName` | str | 出力先 Work table の表示名。 |
| `writeMode` | str | 出力テーブルへの書き込みモード（例: `replace`）。 |
| `engine` | str | ClickHouse テーブルエンジン（例: `MergeTree`）。 |
| `orderBy` | array | ClickHouse MergeTree の ORDER BY に使う列配列。 |
| `columns` | array | 対象列、出力列、または union/output の列定義配列。ノード種別で意味が少し変わります。 |

## 設定の考え方

Config は「どの列を読むか」「どの列を作るか」「どの条件で行を残すか」を明示する場所です。既定値のまま動く場合でも、運用 graph では列名と mode の意図が分かるようにレビューしてください。

| キー | 既定値 | 読み方 |
| --- | --- | --- |
| `displayName` | `"既定の出力テーブル"` | 出力先 Work table の表示名。 |
| `writeMode` | `"replace"` | 出力テーブルへの書き込みモード（例: `replace`）。 |
| `engine` | `"MergeTree"` | ClickHouse テーブルエンジン（例: `MergeTree`）。 |
| `orderBy` | `[]` | ClickHouse MergeTree の ORDER BY に使う列配列。 |
| `columns` | `[]` | 対象列、出力列、または union/output の列定義配列。ノード種別で意味が少し変わります。 |

設定を増やすときは、1 回の変更で 1 つの意図だけを変えると原因調査が簡単です。特に `mode`、`threshold`、`columns`、`keys` 系の変更は row_count と output schema に直結します。

## 設定例（JSON）

```json
{
  "displayName": "既定の出力テーブル",
  "writeMode": "replace",
  "engine": "MergeTree",
  "orderBy": [],
  "columns": []
}
```

## Preview / Run の注意

- **Preview**: config 保存後に自動 Preview される場合がある。出力 では、まず 10〜50 行程度で列の増減とエラー sample を確認してください。
- **Draft Run Preview**: 重いステップを含む場合、本番 Run 前に部分グラフの実行結果を確認します。
- **Run**: Publish 済みバージョンのみスケジュール実行されます。upstream の `output` より前のノードが失敗すると当該行は進みません。
- **コスト**: 抽出・LLM・OCR 系は行数 × トークン/ページ課金に注意し、partition / watermark で対象行を絞ってから掛けます。


## Graph 制約と接続のコツ

- 上流エッジ 1 本
- output ノードへ到達するパスを必ず 1 本以上確保する（孤立分岐は Run 対象外になりやすい）。
- 出力 の直後に **validate** や **confidence_gate** を置くと、本番 output 前にビジネスルール違反を検知しやすい。
- 右側データが別 dataset の場合は **join** ではなく **enrich_join** を使う。
- 複数 input をそのまま次ノードに接続せず、**union** / **join** で明示的に合流する。


## 設計パターン

- 最終契約列だけを columns に明示すると利用者に優しい
- append は重複対策、replace は再計算、scd2_merge は履歴維持と使い分ける
- orderBy はよく絞るキーや時刻列を中心に設計する

### 前後に置くノードの考え方

- **前段**: 対象列を作るノード、行数を絞るノード、文字化けや表記揺れを直すノードを置くと `output` の設定が安定します。
- **後段**: `output` の出力をそのまま信じず、`validate`、`confidence_gate`、`quality_report`、`output` のどれかで結果確認や保存につなげます。
- **分岐**: 低信頼・検証失敗・対象外の行を残したい場合は、削除ではなく `route_by_condition` / `quarantine` / `human_review` を使って理由付きで分離します。


## よくある間違い

- columns が空だと途中のメタ列まで出る場合がある
- append で再実行すると同じ行が増える可能性がある
- scd2_merge は uniqueKeys と履歴列の整合が必要

Preview で見つけたいのは、最終成果物の見た目だけではありません。**列が存在するか、行数が想定通りか、低信頼・失敗・欠損の行が説明可能か** を確認します。


## ユースケース

### 例1：請求書受領トレイからの構造化

**シナリオ**

会計チームが毎朝アップロードされる PDF 請求書を、取引先マスタと突合しながら仕訳候補テーブルへ載せたい。 以下の DAG では **`output`**（出力）がこの流れの中核になります。

**このノードの具体的な役割**

`output` はこの例で、完成した行を保存し、利用者が参照できるテーブルにする役割を担います。前段で必要な列を作り、後段で検証・分岐・出力できるようにするのが目的です。ユースケース全体を理解するときは、「このノードが何を増やすか」「どの行を通すか」「失敗時にどの列で理由を残すか」を確認してください。

**推奨 DAG**

```
input → extract_text → classify_document → llm_extract_fields → entity_resolution → validate → output
```

```mermaid
flowchart LR
    input["input"]
    extract_text["extract_text"]
    classify_document["classify_document"]
    llm_extract_fields["llm_extract_fields"]
    entity_resolution["entity_resolution"]
    validate["validate"]
    output["output"]
    input --> extract_text
    extract_text --> classify_document
    classify_document --> llm_extract_fields
    llm_extract_fields --> entity_resolution
    entity_resolution --> validate
    validate --> output
```

**設定の要点**

- text 列の品質を先に確認し、document_type で請求書のみを通す。LLM フィールドは maxRows でコスト上限を設ける。
- Flow Builder の `defaultConfig` を起点に、列名は上流 Preview で実在確認してから編集する。
- 初回は maxRows / sampleLimit を小さくし、Draft Run Preview で行数とエラー sample を確認する。

**期待される出力**

invoice_number, amount, vendor_normalized などが揃った行集合。低信頼行は gate_status で注釈。


### 例2：増分 ETL（ウォーターマーク）

**シナリオ**

操作ログテーブルから updated_at が前回実行以降の行だけを取り込み、SCD2 履歴を維持したい。 以下の DAG では **`output`**（出力）がこの流れの中核になります。

**このノードの具体的な役割**

`output` はこの例で、完成した行を保存し、利用者が参照できるテーブルにする役割を担います。前段で必要な列を作り、後段で検証・分岐・出力できるようにするのが目的です。ユースケース全体を理解するときは、「このノードが何を増やすか」「どの行を通すか」「失敗時にどの列で理由を残すか」を確認してください。

**推奨 DAG**

```
input → watermark_filter → transform → snapshot_scd2 → output
```

```mermaid
flowchart LR
    input["input"]
    watermark_filter["watermark_filter"]
    transform["transform"]
    snapshot_scd2["snapshot_scd2"]
    output["output"]
    input --> watermark_filter
    watermark_filter --> transform
    transform --> snapshot_scd2
    snapshot_scd2 --> output
```

**設定の要点**

- watermarkValue は前回 Run のメタデータと合わせる。snapshot_scd2 の uniqueKeys は業務キー id。
- Flow Builder の `defaultConfig` を起点に、列名は上流 Preview で実在確認してから編集する。
- 初回は maxRows / sampleLimit を小さくし、Draft Run Preview で行数とエラー sample を確認する。

**期待される出力**

現行行 is_current=true と履歴行が分離されたスナップショット。


### 例3：複数ソースの縦結合

**シナリオ**

国内・海外拠点それぞれの input から同じスキーマに近いデータを 1 つの学習用データセットにまとめたい。 以下の DAG では **`output`**（出力）がこの流れの中核になります。

**このノードの具体的な役割**

`output` はこの例で、完成した行を保存し、利用者が参照できるテーブルにする役割を担います。前段で必要な列を作り、後段で検証・分岐・出力できるようにするのが目的です。ユースケース全体を理解するときは、「このノードが何を増やすか」「どの行を通すか」「失敗時にどの列で理由を残すか」を確認してください。

**推奨 DAG**

```
input (JP) ─┐
input (US) ─┼→ union → clean → output
input (EU) ─┘
```

```mermaid
flowchart LR
    input_jp["input (JP)"] --> union
    input_us["input (US)"] --> union
    input_eu["input (EU)"] --> union
    union["union"]
    clean["clean"]
    output["output"]
    union --> clean
    clean --> output
```

**設定の要点**

- union の sourceLabelColumn で由来ノードを保持。列欠損は schema_completion で補完。
- Flow Builder の `defaultConfig` を起点に、列名は上流 Preview で実在確認してから編集する。
- 初回は maxRows / sampleLimit を小さくし、Draft Run Preview で行数とエラー sample を確認する。

**期待される出力**

source_node_id 付きの統合行。拠点別件数は quality_report で確認可能。


## よく一緒に使うノード

- [検証](./validate.md)
- [スキーママッピング](./schema_mapping.md)
- [変換](./transform.md)

## レビュー観点チェックリスト

- [ ] 出力列が利用者向けの契約になっているか
- [ ] writeMode が再実行時の期待と一致しているか
- [ ] orderBy と SCD2 設定をレビューしたか
- [ ] Preview の sample 行で正常系・境界値・欠損値を見たか
- [ ] Run 後に見るべき row_count / error_sample / output schema が分かっているか
- [ ] このノードの設定変更が downstream の output 契約を壊さないか


## トラブルシュート

1. **Preview が空**: 上流の列名が config と一致しているか、`missing_upstream_columns` 警告を確認する。
2. **行数が想定より少ない**: 出力 の filter / gate / quarantine 設定で落としていないか、partition・watermark の境界値を見直す。
3. **Graph 保存エラー**: upstream 本数（input=0, join=2, union=2+）と、output へ到達不能な分岐がないかを確認する。
4. **Run は成功だがテーブルが古い**: output の writeMode と orderBy、スケジュールの重複 skip 条件（前 Run pending）を確認する。

## 関連資料

- [Data Pipeline 利用者マニュアル](../data-pipeline-manual.md)
- [UI と実装の概要](../data-pipeline-ui-and-implementation.md)
- [非構造化処理の背景](../data-pipeline-unstructured-processing.md)
- [Data Pipeline 概要](../data-pipeline.md)

## 運用上の補足

### 監視とメタデータ

Run 後は `data_pipeline_run_steps` に `output` の row_count と error_sample が記録されます。急激な row_count の減少は filter 系、増加は join のカーディナリティ疑いを示します。

### 権限とテナント

出力 が参照する dataset / ファイルはテナント境界を跨ぎません。input / enrich_join の publicId は同一テナント内のリソースを指定してください。

### バージョニング

Publish 前のバージョンは Preview 専用です。本番スケジュールが参照するのは Published の graph のみです。config 変更時は差分を JSON でレビューし、下流の output スキーマへの影響を確認してください。

### テスト戦略

代表行（正常・境界・文字化け・欠損キー）を 3〜5 件含むサンプル dataset を用意し、output 単体ではなく「上流 2 ホップ + 当ノード + validate」までを Preview するのが効率的です。

- （補足 1）列名変更は下流すべてに波及するため、schema_mapping で一度だけリネームするパターンが安全です。

- （補足 2）スケジュール Run が skip された場合は前回 Run が pending/processing の可能性があります。manual 再実行前に状態を確認してください。

- （補足 3）品質系ノードを連続させるときは、annotate モードで行を落とさずにから、最後に quarantine で物理分離する設計がトレースしやすいです。