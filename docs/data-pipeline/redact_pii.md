# PII マスク（`redact_pii`）

## メタ情報

- **カテゴリ**: 品質（`quality`）
- **実行経路**: 行単位の注釈・分岐・検証を行い、下流の output や quarantine 分岐の前提データを作ります。
- **upstream**: 上流エッジ 1 本
- **upstream 本数（検証）**: 最小 1 / ちょうど 1 本
- **関連ドキュメント**: 
- [Data Pipeline 利用者マニュアル](../data-pipeline-manual.md)
- [UI と実装の概要](../data-pipeline-ui-and-implementation.md)
- [非構造化処理の背景](../data-pipeline-unstructured-processing.md)
- [Data Pipeline 概要](../data-pipeline.md)

## このノードでできること

**PII マスク**（`redact_pii`）は、HaoHao Data Pipeline Block Library に登録される処理ステップです。品質カテゴリに属し、通常は上流 1 本から行ストリームを受け取り、列の追加・更新・フィルタ・注釈を行います。 設定は Flow Builder の Inspector（Config UI / Config JSON）で編集し、Preview で最大 100 行程度のサンプルを確認できます。

UI の短い説明では「個人情報や秘密情報らしい値をマスクします。」と表現されています。

もう少し具体的には、選択列から代表的な個人情報・秘密情報パターンを検出し、マスク済み列と検出種別を出力します。

請求書処理・CRM 連携・商品カタログ・増分 ETL など、業務ドメインごとに config の列名とルールを合わせることで、同じ node 型を再利用できます。Preview で列の増減を確認してから Run に進めてください。

## まず理解するポイント

- **一言で言うと**: 個人情報や秘密情報らしい値をマスクします。
- **実務上の意味**: メール、電話番号、郵便番号、API key らしい値などを検出し、マスク済み列を作ります。RAG 前処理や外部共有前の安全化に使います。
- **UI 上の詳細説明**: 選択列から代表的な個人情報・秘密情報パターンを検出し、マスク済み列と検出種別を出力します。
- **入力の見方**: `columns` に指定したテキスト列。
- **出力の見方**: 対象列 + `outputSuffix` のマスク済み列、`pii_detected`, `pii_types_json` を追加します。
- **このノードの責務**: `PII マスク` は前後のノード全部を解決する万能処理ではなく、個人情報や秘密情報の露出を減らす役割に集中させると graph が読みやすくなります。

## いつ使うか / 使わない方がよい場合

### 使うとよい場面

- 個人情報や秘密情報の露出を減らす役割が必要で、Config で参照する列・キー・mode を説明できるとき。
- 出力の期待値を下流ノードや利用者に説明でき、Preview でサンプル確認できるとき。
- 同じ処理をスケジュール Run で繰り返し実行し、ClickHouse 上のテーブルを更新したいとき。
- 上流ノードまで含めた部分グラフを Draft Run Preview で検証済みのとき。

### 使わない方がよい場面

- 単一の SQL や Notebook で十分に表現でき、GUI で管理するメリットが小さいとき。
- PII マスク が前提にする入力列・キー・ファイル参照をまだ用意できていないとき。
- 上流の列が未確定のまま PII マスク の config を大量に書き、Preview を何度も再実行しているとき（先に profile や schema_inference を推奨）。
- 1 回きりの ad-hoc 分析だけが目的で、スケジュール運用や権限分離が不要なとき。
- グラフ上で upstream 本数の制約を満たせない（join/union/input のルール違反）とき。

## パイプライン上の位置づけ

```mermaid
flowchart LR
    UP[上流 1 本] --> CUR["PII マスク"]
    CUR --> N1[後続処理]
```

上流エッジ 1 本 に従ってエッジを接続してください。複数入力を 1 行ストリームにまとめる場合は `join` / `union` を使い、単一 upstream ノードの後ろに直接 2 本を刺さないでください。


## 処理の流れ

```mermaid
flowchart TD
    A["上流データ / 設定"] --> B["1. 入力列を確認"]
    B --> C["2. 指定列を PII pattern で走査する"]
    C --> D["3. mode に応じて値を mask / remove する"]
    D --> E["4. 検出有無と種別を JSON として残す"]
    E --> F["PII マスク の出力"]
```

上の図は実装内部の厳密な関数呼び出しではなく、利用者が Config を読むための概念図です。どの列を読み、どの列を増やし、どの行が下流へ進むのかを確認するために使ってください。

- 指定列を PII pattern で走査する
- mode に応じて値を mask / remove する
- 検出有無と種別を JSON として残す

## 入出力契約を言葉で確認する

| 観点 | 内容 |
| --- | --- |
| 受け取るデータ | `columns` に指定したテキスト列。 |
| 返すデータ | 対象列 + `outputSuffix` のマスク済み列、`pii_detected`, `pii_types_json` を追加します。 |
| 行数への影響 | 基本的には上流と同じ粒度です。ただし input / output は pipeline 境界なので、上流という概念が特殊です。 |
| 列数への影響 | ノード固有の結果列・メタデータ列を追加します。 |

この表は、Config JSON を書く前の確認用です。特に **行数への影響** があるノードは、Preview の row_count を必ず見てください。行数が変わると下流の join、集計、output の期待値も変わります。


## 入出力のイメージ

```mermaid
flowchart TB
    subgraph IN["入力列のイメージ"]
        direction TB
        I1["PII を含む可能性がある列"]
    end
    subgraph NODE["PII マスク"]
        direction TB
        N1["config に基づく変換"]
    end
    subgraph OUT["出力列のイメージ"]
        direction TB
        O1["redacted 列 + pii_detected + pii_types_json"]
    end
    IN --> NODE --> OUT
```

Preview では各 subgraph の列名がインスペクタの推奨スキーマと一致しているか確認します。欠損列は `missing_upstream_columns` 警告の対象になります。


## 設定（Config）

UI の既定値は `DataPipelineFlowBuilder` の `defaultConfig` に由来します。

| キー | 型の目安 | 説明 |
| --- | --- | --- |
| `columns` | array | 対象列、出力列、または union/output の列定義配列。ノード種別で意味が少し変わります。 |
| `types` | array | Flow Builder の `defaultConfig` における既定フィールドです。 |
| `mode` | str | 行を残して注釈するか、条件に合う行だけを通すかなどの挙動。 |
| `outputSuffix` | str | Flow Builder の `defaultConfig` における既定フィールドです。 |

## 設定の考え方

Config は「どの列を読むか」「どの列を作るか」「どの条件で行を残すか」を明示する場所です。既定値のまま動く場合でも、運用 graph では列名と mode の意図が分かるようにレビューしてください。

| キー | 既定値 | 読み方 |
| --- | --- | --- |
| `columns` | `["text"]` | 対象列、出力列、または union/output の列定義配列。ノード種別で意味が少し変わります。 |
| `types` | `["email", "phone", "postal_code", "api_key_like"]` | このノード固有の設定値です。 |
| `mode` | `"mask"` | 行を残して注釈するか、条件に合う行だけを通すかなどの挙動。 |
| `outputSuffix` | `"_redacted"` | このノード固有の設定値です。 |

設定を増やすときは、1 回の変更で 1 つの意図だけを変えると原因調査が簡単です。特に `mode`、`threshold`、`columns`、`keys` 系の変更は row_count と output schema に直結します。

## 設定例（JSON）

```json
{
  "columns": [
    "text"
  ],
  "types": [
    "email",
    "phone",
    "postal_code",
    "api_key_like"
  ],
  "mode": "mask",
  "outputSuffix": "_redacted"
}
```

## Preview / Run の注意

- **Preview**: config 保存後に自動 Preview される場合がある。PII マスク では、まず 10〜50 行程度で列の増減とエラー sample を確認してください。
- **Draft Run Preview**: 重いステップを含む場合、本番 Run 前に部分グラフの実行結果を確認します。
- **Run**: Publish 済みバージョンのみスケジュール実行されます。upstream の `redact_pii` より前のノードが失敗すると当該行は進みません。
- **コスト**: 抽出・LLM・OCR 系は行数 × トークン/ページ課金に注意し、partition / watermark で対象行を絞ってから掛けます。


## Graph 制約と接続のコツ

- 上流エッジ 1 本
- output ノードへ到達するパスを必ず 1 本以上確保する（孤立分岐は Run 対象外になりやすい）。
- PII マスク の直後に **validate** や **confidence_gate** を置くと、本番 output 前にビジネスルール違反を検知しやすい。
- 右側データが別 dataset の場合は **join** ではなく **enrich_join** を使う。
- 複数 input をそのまま次ノードに接続せず、**union** / **join** で明示的に合流する。


## 設計パターン

- 元列を残すかどうかは用途で決める。RAG には redacted 列を使うのが安全
- PII 検出後に quality_report を置くと混入率を把握できる
- 秘密情報らしい値も types に含める

### 前後に置くノードの考え方

- **前段**: 対象列を作るノード、行数を絞るノード、文字化けや表記揺れを直すノードを置くと `redact_pii` の設定が安定します。
- **後段**: `redact_pii` の出力をそのまま信じず、`validate`、`confidence_gate`、`quality_report`、`output` のどれかで結果確認や保存につなげます。
- **分岐**: 低信頼・検証失敗・対象外の行を残したい場合は、削除ではなく `route_by_condition` / `quarantine` / `human_review` を使って理由付きで分離します。


## よくある間違い

- 正規表現ベースの検出は過検知・見逃しがある
- 元列を output にそのまま出すとマスクの意味が薄れる
- 住所や氏名など文脈依存 PII は別途レビューが必要

Preview で見つけたいのは、最終成果物の見た目だけではありません。**列が存在するか、行数が想定通りか、低信頼・失敗・欠損の行が説明可能か** を確認します。


## ユースケース

### 例1：社内規程の RAG 前処理

**シナリオ**

Drive 上の規程 PDF をテキスト化し、PII を落としてからチャンク単位でベクトル DB に載せたい。 以下の DAG では **`redact_pii`**（PII マスク）がこの流れの中核になります。

**このノードの具体的な役割**

`redact_pii` はこの例で、個人情報や秘密情報の露出を減らす役割を担います。前段で必要な列を作り、後段で検証・分岐・出力できるようにするのが目的です。ユースケース全体を理解するときは、「このノードが何を増やすか」「どの行を通すか」「失敗時にどの列で理由を残すか」を確認してください。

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


### 例2：CRM エクスポートと社内マスタの突合

**シナリオ**

Salesforce から夜間に落ちる CSV を、社内の取引先コード体系に揃えてカスタマー 360 テーブルを更新したい。 以下の DAG では **`redact_pii`**（PII マスク）がこの流れの中核になります。

**このノードの具体的な役割**

`redact_pii` はこの例で、個人情報や秘密情報の露出を減らす役割を担います。前段で必要な列を作り、後段で検証・分岐・出力できるようにするのが目的です。ユースケース全体を理解するときは、「このノードが何を増やすか」「どの行を通すか」「失敗時にどの列で理由を残すか」を確認してください。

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


### 例3：請求書受領トレイからの構造化

**シナリオ**

会計チームが毎朝アップロードされる PDF 請求書を、取引先マスタと突合しながら仕訳候補テーブルへ載せたい。 以下の DAG では **`redact_pii`**（PII マスク）がこの流れの中核になります。

**このノードの具体的な役割**

`redact_pii` はこの例で、個人情報や秘密情報の露出を減らす役割を担います。前段で必要な列を作り、後段で検証・分岐・出力できるようにするのが目的です。ユースケース全体を理解するときは、「このノードが何を増やすか」「どの行を通すか」「失敗時にどの列で理由を残すか」を確認してください。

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


## よく一緒に使うノード

- [入力](./input.md)
- [クレンジング](./clean.md)
- [標準化](./canonicalize.md)
- [重複検出](./deduplicate.md)
- [正規化](./normalize.md)

## レビュー観点チェックリスト

- [ ] 下流が redacted 列を参照しているか
- [ ] pii_detected=true の行を監視しているか
- [ ] 元列を保存する必要とリスクを確認したか
- [ ] Preview の sample 行で正常系・境界値・欠損値を見たか
- [ ] Run 後に見るべき row_count / error_sample / output schema が分かっているか
- [ ] このノードの設定変更が downstream の output 契約を壊さないか


## トラブルシュート

1. **Preview が空**: 上流の列名が config と一致しているか、`missing_upstream_columns` 警告を確認する。
2. **行数が想定より少ない**: PII マスク の filter / gate / quarantine 設定で落としていないか、partition・watermark の境界値を見直す。
3. **Graph 保存エラー**: upstream 本数（input=0, join=2, union=2+）と、output へ到達不能な分岐がないかを確認する。
4. **Run は成功だがテーブルが古い**: output の writeMode と orderBy、スケジュールの重複 skip 条件（前 Run pending）を確認する。

## 関連資料

- [Data Pipeline 利用者マニュアル](../data-pipeline-manual.md)
- [UI と実装の概要](../data-pipeline-ui-and-implementation.md)
- [非構造化処理の背景](../data-pipeline-unstructured-processing.md)
- [Data Pipeline 概要](../data-pipeline.md)

## 運用上の補足

### 監視とメタデータ

Run 後は `data_pipeline_run_steps` に `redact_pii` の row_count と error_sample が記録されます。急激な row_count の減少は filter 系、増加は join のカーディナリティ疑いを示します。

### 権限とテナント

PII マスク が参照する dataset / ファイルはテナント境界を跨ぎません。input / enrich_join の publicId は同一テナント内のリソースを指定してください。

### バージョニング

Publish 前のバージョンは Preview 専用です。本番スケジュールが参照するのは Published の graph のみです。config 変更時は差分を JSON でレビューし、下流の output スキーマへの影響を確認してください。

### テスト戦略

代表行（正常・境界・文字化け・欠損キー）を 3〜5 件含むサンプル dataset を用意し、redact_pii 単体ではなく「上流 2 ホップ + 当ノード + validate」までを Preview するのが効率的です。

- （補足 1）列名変更は下流すべてに波及するため、schema_mapping で一度だけリネームするパターンが安全です。

- （補足 2）スケジュール Run が skip された場合は前回 Run が pending/processing の可能性があります。manual 再実行前に状態を確認してください。

- （補足 3）品質系ノードを連続させるときは、annotate モードで行を落とさずにから、最後に quarantine で物理分離する設計がトレースしやすいです。