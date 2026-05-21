# 変換（`transform`）

## メタ情報

- **カテゴリ**: 変換（`transform`）
- **実行経路**: 主にパイプライン実行エンジン（コンパイル済み SQL / 行変換）で処理され、ClickHouse 上の中間結果として materialize されます。
- **upstream**: 上流エッジ 1 本
- **upstream 本数（検証）**: 最小 1 / ちょうど 1 本
- **関連ドキュメント**: 
- [Data Pipeline 利用者マニュアル](../data-pipeline-manual.md)
- [UI と実装の概要](../data-pipeline-ui-and-implementation.md)
- [非構造化処理の背景](../data-pipeline-unstructured-processing.md)
- [Data Pipeline 概要](../data-pipeline.md)

## このノードでできること

**変換**（`transform`）は、HaoHao Data Pipeline Block Library に登録される処理ステップです。変換カテゴリに属し、通常は上流 1 本から行ストリームを受け取り、列の追加・更新・フィルタ・注釈を行います。 設定は Flow Builder の Inspector（Config UI / Config JSON）で編集し、Preview で最大 100 行程度のサンプルを確認できます。

UI の短い説明では「列選択、フィルター、ソート、集計などでデータを変換します。」と表現されています。

もう少し具体的には、列選択、行フィルター、ソート、列名変更、集計など、汎用的なデータ整形を行います。

請求書処理・CRM 連携・商品カタログ・増分 ETL など、業務ドメインごとに config の列名とルールを合わせることで、同じ node 型を再利用できます。Preview で列の増減を確認してから Run に進めてください。

## まず理解するポイント

- **一言で言うと**: 列選択、フィルター、ソート、集計などでデータを変換します。
- **実務上の意味**: 列選択、列削除、列名変更、行フィルター、ソート、集計などの汎用変換を行います。専用ノードに当てはまらない表形式の整形を担当します。
- **UI 上の詳細説明**: 列選択、行フィルター、ソート、列名変更、集計など、汎用的なデータ整形を行います。
- **入力の見方**: 任意の上流行。operation に応じて columns / renames / conditions / sorts / aggregations を参照します。
- **出力の見方**: operation に応じた列集合を出します。select/drop/rename は列構成が変わり、filter/sort は主に行集合が変わります。
- **このノードの責務**: `変換` は前後のノード全部を解決する万能処理ではなく、表形式データを任意の形へ整える役割に集中させると graph が読みやすくなります。

## いつ使うか / 使わない方がよい場合

### 使うとよい場面

- 表形式データを任意の形へ整える役割が必要で、Config で参照する列・キー・mode を説明できるとき。
- 出力の期待値を下流ノードや利用者に説明でき、Preview でサンプル確認できるとき。
- 同じ処理をスケジュール Run で繰り返し実行し、ClickHouse 上のテーブルを更新したいとき。
- 上流ノードまで含めた部分グラフを Draft Run Preview で検証済みのとき。

### 使わない方がよい場面

- 単一の SQL や Notebook で十分に表現でき、GUI で管理するメリットが小さいとき。
- 変換 が前提にする入力列・キー・ファイル参照をまだ用意できていないとき。
- 上流の列が未確定のまま 変換 の config を大量に書き、Preview を何度も再実行しているとき（先に profile や schema_inference を推奨）。
- 1 回きりの ad-hoc 分析だけが目的で、スケジュール運用や権限分離が不要なとき。
- グラフ上で upstream 本数の制約を満たせない（join/union/input のルール違反）とき。

## パイプライン上の位置づけ

```mermaid
flowchart LR
    UP[上流 1 本] --> CUR["変換"]
    CUR --> N1[後続処理]
```

上流エッジ 1 本 に従ってエッジを接続してください。複数入力を 1 行ストリームにまとめる場合は `join` / `union` を使い、単一 upstream ノードの後ろに直接 2 本を刺さないでください。


## 処理の流れ

```mermaid
flowchart TD
    A["上流データ / 設定"] --> B["1. 入力列を確認"]
    B --> C["2. operation を選ぶ"]
    C --> D["3. operation ごとの設定を上流列に適用する"]
    D --> E["4. 下流が期待する列・行順・集計粒度へ整える"]
    E --> F["変換 の出力"]
```

上の図は実装内部の厳密な関数呼び出しではなく、利用者が Config を読むための概念図です。どの列を読み、どの列を増やし、どの行が下流へ進むのかを確認するために使ってください。

- operation を選ぶ
- operation ごとの設定を上流列に適用する
- 下流が期待する列・行順・集計粒度へ整える

## 入出力契約を言葉で確認する

| 観点 | 内容 |
| --- | --- |
| 受け取るデータ | 任意の上流行。operation に応じて columns / renames / conditions / sorts / aggregations を参照します。 |
| 返すデータ | operation に応じた列集合を出します。select/drop/rename は列構成が変わり、filter/sort は主に行集合が変わります。 |
| 行数への影響 | 設定により行を除外することがあります。annotate / filter 系 mode の違いに注意してください。 |
| 列数への影響 | 設定により列を選択、削除、追加、リネームします。 |

この表は、Config JSON を書く前の確認用です。特に **行数への影響** があるノードは、Preview の row_count を必ず見てください。行数が変わると下流の join、集計、output の期待値も変わります。


## 入出力のイメージ

```mermaid
flowchart TB
    subgraph IN["入力列のイメージ"]
        direction TB
        I1["任意の上流行"]
    end
    subgraph NODE["変換"]
        direction TB
        N1["config に基づく変換"]
    end
    subgraph OUT["出力列のイメージ"]
        direction TB
        O1["選択 / 変換 / 集計後の行"]
    end
    IN --> NODE --> OUT
```

Preview では各 subgraph の列名がインスペクタの推奨スキーマと一致しているか確認します。欠損列は `missing_upstream_columns` 警告の対象になります。


## 設定（Config）

UI の既定値は `DataPipelineFlowBuilder` の `defaultConfig` に由来します。

| キー | 型の目安 | 説明 |
| --- | --- | --- |
| `operation` | str | clean / normalize / transform などで実行する操作名。 |
| `columns` | array | 対象列、出力列、または union/output の列定義配列。ノード種別で意味が少し変わります。 |

## 設定の考え方

Config は「どの列を読むか」「どの列を作るか」「どの条件で行を残すか」を明示する場所です。既定値のまま動く場合でも、運用 graph では列名と mode の意図が分かるようにレビューしてください。

| キー | 既定値 | 読み方 |
| --- | --- | --- |
| `operation` | `"select_columns"` | clean / normalize / transform などで実行する操作名。 |
| `columns` | `[]` | 対象列、出力列、または union/output の列定義配列。ノード種別で意味が少し変わります。 |

設定を増やすときは、1 回の変更で 1 つの意図だけを変えると原因調査が簡単です。特に `mode`、`threshold`、`columns`、`keys` 系の変更は row_count と output schema に直結します。

## 設定例（JSON）

```json
{
  "operation": "select_columns",
  "columns": []
}
```

## Preview / Run の注意

- **Preview**: config 保存後に自動 Preview される場合がある。変換 では、まず 10〜50 行程度で列の増減とエラー sample を確認してください。
- **Draft Run Preview**: 重いステップを含む場合、本番 Run 前に部分グラフの実行結果を確認します。
- **Run**: Publish 済みバージョンのみスケジュール実行されます。upstream の `transform` より前のノードが失敗すると当該行は進みません。
- **コスト**: 抽出・LLM・OCR 系は行数 × トークン/ページ課金に注意し、partition / watermark で対象行を絞ってから掛けます。


## Graph 制約と接続のコツ

- 上流エッジ 1 本
- output ノードへ到達するパスを必ず 1 本以上確保する（孤立分岐は Run 対象外になりやすい）。
- 変換 の直後に **validate** や **confidence_gate** を置くと、本番 output 前にビジネスルール違反を検知しやすい。
- 右側データが別 dataset の場合は **join** ではなく **enrich_join** を使う。
- 複数 input をそのまま次ノードに接続せず、**union** / **join** で明示的に合流する。


## 設計パターン

- 単純な列整理は output 直前にまとめると読みやすい
- rename は schema_mapping と責務が重なるため、契約名への変換は schema_mapping に寄せる
- filter は行を落とすため Preview で件数差を見る

### 前後に置くノードの考え方

- **前段**: 対象列を作るノード、行数を絞るノード、文字化けや表記揺れを直すノードを置くと `transform` の設定が安定します。
- **後段**: `transform` の出力をそのまま信じず、`validate`、`confidence_gate`、`quality_report`、`output` のどれかで結果確認や保存につなげます。
- **分岐**: 低信頼・検証失敗・対象外の行を残したい場合は、削除ではなく `route_by_condition` / `quarantine` / `human_review` を使って理由付きで分離します。


## よくある間違い

- select_columns で必要列を落とすと下流の missing_upstream_columns が出る
- aggregate 後は粒度が変わるため join key が使えなくなる場合がある
- sort は最終出力の物理順を保証するものではない

Preview で見つけたいのは、最終成果物の見た目だけではありません。**列が存在するか、行数が想定通りか、低信頼・失敗・欠損の行が説明可能か** を確認します。


## ユースケース

### 例1：増分 ETL（ウォーターマーク）

**シナリオ**

操作ログテーブルから updated_at が前回実行以降の行だけを取り込み、SCD2 履歴を維持したい。 以下の DAG では **`transform`**（変換）がこの流れの中核になります。

**このノードの具体的な役割**

`transform` はこの例で、表形式データを任意の形へ整える役割を担います。前段で必要な列を作り、後段で検証・分岐・出力できるようにするのが目的です。ユースケース全体を理解するときは、「このノードが何を増やすか」「どの行を通すか」「失敗時にどの列で理由を残すか」を確認してください。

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


### 例2：社内規程の RAG 前処理

**シナリオ**

Drive 上の規程 PDF をテキスト化し、PII を落としてからチャンク単位でベクトル DB に載せたい。 以下の DAG では **`transform`**（変換）がこの流れの中核になります。

**このノードの具体的な役割**

`transform` はこの例で、表形式データを任意の形へ整える役割を担います。前段で必要な列を作り、後段で検証・分岐・出力できるようにするのが目的です。ユースケース全体を理解するときは、「このノードが何を増やすか」「どの行を通すか」「失敗時にどの列で理由を残すか」を確認してください。

**推奨 DAG**

```
input → extract_text → detect_language_encoding → redact_pii → transform → output
```

```mermaid
flowchart LR
    input["input"]
    extract_text["extract_text"]
    detect_language_encoding["detect_language_encoding"]
    redact_pii["redact_pii"]
    transform["transform"]
    output["output"]
    input --> extract_text
    extract_text --> detect_language_encoding
    detect_language_encoding --> redact_pii
    redact_pii --> transform
    transform --> output
```

**設定の要点**

- chunkMode は page。redact_pii は email/phone を mask。transform で select_columns により必要列のみ。
- Flow Builder の `defaultConfig` を起点に、列名は上流 Preview で実在確認してから編集する。
- 初回は maxRows / sampleLimit を小さくし、Draft Run Preview で行数とエラー sample を確認する。

**期待される出力**

normalized_text と file メタデータ付きの安全な行。


### 例3：商品カタログ（PIM）の正規化

**シナリオ**

メーカーごとに異なる SKU 表記の Excel を、共通のカテゴリツリーと単位に揃えて EC 連携用に出力したい。 以下の DAG では **`transform`**（変換）がこの流れの中核になります。

**このノードの具体的な役割**

`transform` はこの例で、表形式データを任意の形へ整える役割を担います。前段で必要な列を作り、後段で検証・分岐・出力できるようにするのが目的です。ユースケース全体を理解するときは、「このノードが何を増やすか」「どの行を通すか」「失敗時にどの列で理由を残すか」を確認してください。

**推奨 DAG**

```
input → excel_extract → product_extraction → unit_conversion → canonicalize → schema_mapping → output
```

```mermaid
flowchart LR
    input["input"]
    excel_extract["excel_extract"]
    product_extraction["product_extraction"]
    unit_conversion["unit_conversion"]
    canonicalize["canonicalize"]
    schema_mapping["schema_mapping"]
    output["output"]
    input --> excel_extract
    excel_extract --> product_extraction
    product_extraction --> unit_conversion
    unit_conversion --> canonicalize
    canonicalize --> schema_mapping
    schema_mapping --> output
```

**設定の要点**

- excel_extract で headerRow を固定。unit_conversion で重量を kg に統一。canonicalize でブランド名揺れを吸収。
- Flow Builder の `defaultConfig` を起点に、列名は上流 Preview で実在確認してから編集する。
- 初回は maxRows / sampleLimit を小さくし、Draft Run Preview で行数とエラー sample を確認する。

**期待される出力**

sku, title, category_path, weight_kg など EC 連携向け列。


## よく一緒に使うノード

- [入力](./input.md)
- [単位変換](./unit_conversion.md)
- [関係抽出](./relationship_extraction.md)
- [パーティションフィルター](./partition_filter.md)
- [ウォーターマークフィルター](./watermark_filter.md)

## レビュー観点チェックリスト

- [ ] operation 後の列一覧を確認したか
- [ ] 行粒度が変わる操作か
- [ ] schema_mapping / clean / normalize で表現した方が明確ではないか
- [ ] Preview の sample 行で正常系・境界値・欠損値を見たか
- [ ] Run 後に見るべき row_count / error_sample / output schema が分かっているか
- [ ] このノードの設定変更が downstream の output 契約を壊さないか


## トラブルシュート

1. **Preview が空**: 上流の列名が config と一致しているか、`missing_upstream_columns` 警告を確認する。
2. **行数が想定より少ない**: 変換 の filter / gate / quarantine 設定で落としていないか、partition・watermark の境界値を見直す。
3. **Graph 保存エラー**: upstream 本数（input=0, join=2, union=2+）と、output へ到達不能な分岐がないかを確認する。
4. **Run は成功だがテーブルが古い**: output の writeMode と orderBy、スケジュールの重複 skip 条件（前 Run pending）を確認する。

## 関連資料

- [Data Pipeline 利用者マニュアル](../data-pipeline-manual.md)
- [UI と実装の概要](../data-pipeline-ui-and-implementation.md)
- [非構造化処理の背景](../data-pipeline-unstructured-processing.md)
- [Data Pipeline 概要](../data-pipeline.md)

## 運用上の補足

### 監視とメタデータ

Run 後は `data_pipeline_run_steps` に `transform` の row_count と error_sample が記録されます。急激な row_count の減少は filter 系、増加は join のカーディナリティ疑いを示します。

### 権限とテナント

変換 が参照する dataset / ファイルはテナント境界を跨ぎません。input / enrich_join の publicId は同一テナント内のリソースを指定してください。

### バージョニング

Publish 前のバージョンは Preview 専用です。本番スケジュールが参照するのは Published の graph のみです。config 変更時は差分を JSON でレビューし、下流の output スキーマへの影響を確認してください。

### テスト戦略

代表行（正常・境界・文字化け・欠損キー）を 3〜5 件含むサンプル dataset を用意し、transform 単体ではなく「上流 2 ホップ + 当ノード + validate」までを Preview するのが効率的です。

- （補足 1）列名変更は下流すべてに波及するため、schema_mapping で一度だけリネームするパターンが安全です。

- （補足 2）スケジュール Run が skip された場合は前回 Run が pending/processing の可能性があります。manual 再実行前に状態を確認してください。

- （補足 3）品質系ノードを連続させるときは、annotate モードで行を落とさずにから、最後に quarantine で物理分離する設計がトレースしやすいです。