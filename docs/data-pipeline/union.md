# 縦結合（`union`）

## メタ情報

- **カテゴリ**: 変換（`transform`）
- **実行経路**: 主にパイプライン実行エンジン（コンパイル済み SQL / 行変換）で処理され、ClickHouse 上の中間結果として materialize されます。
- **upstream**: 上流エッジ 2 本以上（複数分岐の縦結合）
- **upstream 本数（検証）**: 最小 2 本
- **関連ドキュメント**: 
- [Data Pipeline 利用者マニュアル](../data-pipeline-manual.md)
- [UI と実装の概要](../data-pipeline-ui-and-implementation.md)
- [非構造化処理の背景](../data-pipeline-unstructured-processing.md)
- [Data Pipeline 概要](../data-pipeline.md)

## このノードでできること

**縦結合**（`union`）は、HaoHao Data Pipeline Block Library に登録される処理ステップです。2 本以上の上流分岐を列名ベースで縦結合（UNION ALL）し、1 つの行ストリームに統合します。 設定は Flow Builder の Inspector（Config UI / Config JSON）で編集し、Preview で最大 100 行程度のサンプルを確認できます。

UI の短い説明では「複数の上流分岐を列名で縦結合します。」と表現されています。

もう少し具体的には、2つ以上の上流分岐を UNION ALL で統合します。足りない列は空値で補い、任意の入力元ラベル列で分岐由来を保持できます。

複数拠点・複数フォーマットの分岐を 1 つの学習・分析用ストリームにまとめるときに使います。列名が一致しない場合は欠損列を NULL で補完します。

## まず理解するポイント

- **一言で言うと**: 複数の上流分岐を列名で縦結合します。
- **実務上の意味**: 2 本以上の上流分岐を UNION ALL で縦に結合します。拠点別、ファイル種別別、取り込み経路別のデータを 1 つの行ストリームにまとめます。
- **UI 上の詳細説明**: 2つ以上の上流分岐を UNION ALL で統合します。足りない列は空値で補い、任意の入力元ラベル列で分岐由来を保持できます。
- **入力の見方**: 同じ意味の列を持つ 2 本以上の上流分岐。列名が欠けていても NULL 補完されます。
- **出力の見方**: 全上流の列を統合した列集合と、任意の `sourceLabelColumn` を出します。
- **このノードの責務**: `縦結合` は前後のノード全部を解決する万能処理ではなく、複数経路の行を縦に積み、一つの処理対象にまとめる役割に集中させると graph が読みやすくなります。

## いつ使うか / 使わない方がよい場合

### 使うとよい場面

- 複数拠点・複数フォーマットのデータを縦に積み、後段で一括クレンジングするとき。
- 複数経路の行を縦に積み、一つの処理対象にまとめる役割が必要で、Config で参照する列・キー・mode を説明できるとき。
- 出力の期待値を下流ノードや利用者に説明でき、Preview でサンプル確認できるとき。
- 同じ処理をスケジュール Run で繰り返し実行し、ClickHouse 上のテーブルを更新したいとき。
- 上流ノードまで含めた部分グラフを Draft Run Preview で検証済みのとき。

### 使わない方がよい場面

- 単一の SQL や Notebook で十分に表現でき、GUI で管理するメリットが小さいとき。
- 縦結合 が前提にする入力列・キー・ファイル参照をまだ用意できていないとき。
- 上流の列が未確定のまま 縦結合 の config を大量に書き、Preview を何度も再実行しているとき（先に profile や schema_inference を推奨）。
- 1 回きりの ad-hoc 分析だけが目的で、スケジュール運用や権限分離が不要なとき。
- グラフ上で upstream 本数の制約を満たせない（join/union/input のルール違反）とき。

## パイプライン上の位置づけ

```mermaid
flowchart LR
    A[input 系] --> U[union]
    B[input 系] --> U
    C[任意の分岐] --> U
    U --> N1[clean / schema 等]
```

上流エッジ 2 本以上（複数分岐の縦結合） に従ってエッジを接続してください。複数入力を 1 行ストリームにまとめる場合は `join` / `union` を使い、単一 upstream ノードの後ろに直接 2 本を刺さないでください。


## 処理の流れ

```mermaid
flowchart TD
    A["上流データ / 設定"] --> B["1. 入力列を確認"]
    B --> C["2. 各 upstream の列集合を集める"]
    C --> D["3. columns 指定があれば出力列を制御する"]
    D --> E["4. 足りない列は NULL とし、sourceLabelColumn に由来を入れる"]
    E --> F["縦結合 の出力"]
```

上の図は実装内部の厳密な関数呼び出しではなく、利用者が Config を読むための概念図です。どの列を読み、どの列を増やし、どの行が下流へ進むのかを確認するために使ってください。

- 各 upstream の列集合を集める
- columns 指定があれば出力列を制御する
- 足りない列は NULL とし、sourceLabelColumn に由来を入れる

## 入出力契約を言葉で確認する

| 観点 | 内容 |
| --- | --- |
| 受け取るデータ | 同じ意味の列を持つ 2 本以上の上流分岐。列名が欠けていても NULL 補完されます。 |
| 返すデータ | 全上流の列を統合した列集合と、任意の `sourceLabelColumn` を出します。 |
| 行数への影響 | 複数 upstream の行数を足し合わせる方向に増えます。 |
| 列数への影響 | 複数入力の列を統合します。列衝突や欠損補完に注意します。 |

この表は、Config JSON を書く前の確認用です。特に **行数への影響** があるノードは、Preview の row_count を必ず見てください。行数が変わると下流の join、集計、output の期待値も変わります。


## 入出力のイメージ

```mermaid
flowchart TB
    subgraph IN["入力列のイメージ"]
        direction TB
        I1["複数分岐の列（欠損は NULL）"]
    end
    subgraph NODE["縦結合"]
        direction TB
        N1["config に基づく変換"]
    end
    subgraph OUT["出力列のイメージ"]
        direction TB
        O1["縦積み + source_node_id"]
    end
    IN --> NODE --> OUT
```

Preview では各 subgraph の列名がインスペクタの推奨スキーマと一致しているか確認します。欠損列は `missing_upstream_columns` 警告の対象になります。


## 設定（Config）

UI の既定値は `DataPipelineFlowBuilder` の `defaultConfig` に由来します。

| キー | 型の目安 | 説明 |
| --- | --- | --- |
| `columns` | array | 対象列、出力列、または union/output の列定義配列。ノード種別で意味が少し変わります。 |
| `sourceLabelColumn` | str | union 後に、どの上流分岐から来た行かを書き込む列名。 |

## 設定の考え方

Config は「どの列を読むか」「どの列を作るか」「どの条件で行を残すか」を明示する場所です。既定値のまま動く場合でも、運用 graph では列名と mode の意図が分かるようにレビューしてください。

| キー | 既定値 | 読み方 |
| --- | --- | --- |
| `columns` | `[]` | 対象列、出力列、または union/output の列定義配列。ノード種別で意味が少し変わります。 |
| `sourceLabelColumn` | `"source_node_id"` | union 後に、どの上流分岐から来た行かを書き込む列名。 |

設定を増やすときは、1 回の変更で 1 つの意図だけを変えると原因調査が簡単です。特に `mode`、`threshold`、`columns`、`keys` 系の変更は row_count と output schema に直結します。

## 設定例（JSON）

```json
{
  "columns": [],
  "sourceLabelColumn": "source_node_id"
}
```

## Preview / Run の注意

- **Preview**: config 保存後に自動 Preview される場合がある。縦結合 では、まず 10〜50 行程度で列の増減とエラー sample を確認してください。
- **Draft Run Preview**: 重いステップを含む場合、本番 Run 前に部分グラフの実行結果を確認します。
- **Run**: Publish 済みバージョンのみスケジュール実行されます。upstream の `union` より前のノードが失敗すると当該行は進みません。
- **コスト**: 抽出・LLM・OCR 系は行数 × トークン/ページ課金に注意し、partition / watermark で対象行を絞ってから掛けます。


## Graph 制約と接続のコツ

- 上流エッジ 2 本以上（複数分岐の縦結合）
- output ノードへ到達するパスを必ず 1 本以上確保する（孤立分岐は Run 対象外になりやすい）。
- 縦結合 の直後に **validate** や **confidence_gate** を置くと、本番 output 前にビジネスルール違反を検知しやすい。
- 右側データが別 dataset の場合は **join** ではなく **enrich_join** を使う。
- 複数 input をそのまま次ノードに接続せず、**union** / **join** で明示的に合流する。


## 設計パターン

- union 前に schema_mapping で列名を揃えると後段が簡単になる
- sourceLabelColumn を残すと拠点別品質や異常調査がしやすい
- 結合後すぐに clean / schema_completion / quality_report を置く

### 前後に置くノードの考え方

- **前段**: 対象列を作るノード、行数を絞るノード、文字化けや表記揺れを直すノードを置くと `union` の設定が安定します。
- **後段**: `union` の出力をそのまま信じず、`validate`、`confidence_gate`、`quality_report`、`output` のどれかで結果確認や保存につなげます。
- **分岐**: 低信頼・検証失敗・対象外の行を残したい場合は、削除ではなく `route_by_condition` / `quarantine` / `human_review` を使って理由付きで分離します。


## よくある間違い

- 意味が違う同名列を union すると後段で区別できない
- 列名が揃っていないと NULL が増え、品質が落ちたように見える
- join と違い横結合ではないため、同じ ID の行は統合されない

Preview で見つけたいのは、最終成果物の見た目だけではありません。**列が存在するか、行数が想定通りか、低信頼・失敗・欠損の行が説明可能か** を確認します。


## ユースケース

### 例1：複数ソースの縦結合

**シナリオ**

国内・海外拠点それぞれの input から同じスキーマに近いデータを 1 つの学習用データセットにまとめたい。 以下の DAG では **`union`**（縦結合）がこの流れの中核になります。

**このノードの具体的な役割**

`union` はこの例で、複数経路の行を縦に積み、一つの処理対象にまとめる役割を担います。前段で必要な列を作り、後段で検証・分岐・出力できるようにするのが目的です。ユースケース全体を理解するときは、「このノードが何を増やすか」「どの行を通すか」「失敗時にどの列で理由を残すか」を確認してください。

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


### 例2：CRM エクスポートと社内マスタの突合

**シナリオ**

Salesforce から夜間に落ちる CSV を、社内の取引先コード体系に揃えてカスタマー 360 テーブルを更新したい。 以下の DAG では **`union`**（縦結合）がこの流れの中核になります。

**このノードの具体的な役割**

`union` はこの例で、複数経路の行を縦に積み、一つの処理対象にまとめる役割を担います。前段で必要な列を作り、後段で検証・分岐・出力できるようにするのが目的です。ユースケース全体を理解するときは、「このノードが何を増やすか」「どの行を通すか」「失敗時にどの列で理由を残すか」を確認してください。

**推奨 DAG**

```
input → json_extract → clean → schema_mapping → enrich_join → deduplicate → output
```

```mermaid
flowchart LR
    input["input"]
    json_extract["json_extract"]
    clean["clean"]
    schema_mapping["schema_mapping"]
    enrich_join["enrich_join"]
    deduplicate["deduplicate"]
    output["output"]
    input --> json_extract
    json_extract --> clean
    clean --> schema_mapping
    schema_mapping --> enrich_join
    enrich_join --> deduplicate
    deduplicate --> output
```

**設定の要点**

- json_extract でネスト列をフラット化。enrich_join の right は社内マスタ dataset。deduplicate は email + account_id。
- Flow Builder の `defaultConfig` を起点に、列名は上流 Preview で実在確認してから編集する。
- 初回は maxRows / sampleLimit を小さくし、Draft Run Preview で行数とエラー sample を確認する。

**期待される出力**

顧客 1 行 1 レコードで、重複は duplicate_status に残る。


### 例3：商品カタログ（PIM）の正規化

**シナリオ**

メーカーごとに異なる SKU 表記の Excel を、共通のカテゴリツリーと単位に揃えて EC 連携用に出力したい。 以下の DAG では **`union`**（縦結合）がこの流れの中核になります。

**このノードの具体的な役割**

`union` はこの例で、複数経路の行を縦に積み、一つの処理対象にまとめる役割を担います。前段で必要な列を作り、後段で検証・分岐・出力できるようにするのが目的です。ユースケース全体を理解するときは、「このノードが何を増やすか」「どの行を通すか」「失敗時にどの列で理由を残すか」を確認してください。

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
- [クレンジング](./clean.md)
- [スキーマ補完](./schema_completion.md)
- [出力](./output.md)

## レビュー観点チェックリスト

- [ ] 同名列の意味と型が一致しているか
- [ ] sourceLabelColumn を出すか
- [ ] union 後の行数が各 upstream の合計に近いか
- [ ] Preview の sample 行で正常系・境界値・欠損値を見たか
- [ ] Run 後に見るべき row_count / error_sample / output schema が分かっているか
- [ ] このノードの設定変更が downstream の output 契約を壊さないか


## トラブルシュート

1. **Preview が空**: 上流の列名が config と一致しているか、`missing_upstream_columns` 警告を確認する。
2. **行数が想定より少ない**: 縦結合 の filter / gate / quarantine 設定で落としていないか、partition・watermark の境界値を見直す。
3. **Graph 保存エラー**: upstream 本数（input=0, join=2, union=2+）と、output へ到達不能な分岐がないかを確認する。
4. **Run は成功だがテーブルが古い**: output の writeMode と orderBy、スケジュールの重複 skip 条件（前 Run pending）を確認する。

## 関連資料

- [Data Pipeline 利用者マニュアル](../data-pipeline-manual.md)
- [UI と実装の概要](../data-pipeline-ui-and-implementation.md)
- [非構造化処理の背景](../data-pipeline-unstructured-processing.md)
- [Data Pipeline 概要](../data-pipeline.md)

## 運用上の補足

### 監視とメタデータ

Run 後は `data_pipeline_run_steps` に `union` の row_count と error_sample が記録されます。急激な row_count の減少は filter 系、増加は join のカーディナリティ疑いを示します。

### 権限とテナント

縦結合 が参照する dataset / ファイルはテナント境界を跨ぎません。input / enrich_join の publicId は同一テナント内のリソースを指定してください。

### バージョニング

Publish 前のバージョンは Preview 専用です。本番スケジュールが参照するのは Published の graph のみです。config 変更時は差分を JSON でレビューし、下流の output スキーマへの影響を確認してください。

### テスト戦略

代表行（正常・境界・文字化け・欠損キー）を 3〜5 件含むサンプル dataset を用意し、union 単体ではなく「上流 2 ホップ + 当ノード + validate」までを Preview するのが効率的です。

- （補足 1）列名変更は下流すべてに波及するため、schema_mapping で一度だけリネームするパターンが安全です。

- （補足 2）スケジュール Run が skip された場合は前回 Run が pending/processing の可能性があります。manual 再実行前に状態を確認してください。

- （補足 3）品質系ノードを連続させるときは、annotate モードで行を落とさずにから、最後に quarantine で物理分離する設計がトレースしやすいです。