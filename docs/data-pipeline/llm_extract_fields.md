# LLM フィールド抽出（`llm_extract_fields`）

## メタ情報

- **カテゴリ**: 抽出（`extraction`）
- **実行経路**: 非構造化処理（OCR・LLM・ファイル解析）を伴うステップは Preview 負荷が高く、Draft Run Preview の対象になりやすいです。
- **upstream**: 上流エッジ 1 本
- **upstream 本数（検証）**: 最小 1 / ちょうど 1 本
- **関連ドキュメント**: 
- [LLM ノード設計](../data-pipeline-llm-node.md)
- [Data Pipeline 利用者マニュアル](../data-pipeline-manual.md)
- [UI と実装の概要](../data-pipeline-ui-and-implementation.md)
- [非構造化処理の背景](../data-pipeline-unstructured-processing.md)
- [Data Pipeline 概要](../data-pipeline.md)

## このノードでできること

**LLM フィールド抽出**（`llm_extract_fields`）は、HaoHao Data Pipeline Block Library に登録される処理ステップです。抽出カテゴリに属し、通常は上流 1 本から行ストリームを受け取り、列の追加・更新・フィルタ・注釈を行います。 設定は Flow Builder の Inspector（Config UI / Config JSON）で編集し、Preview で最大 100 行程度のサンプルを確認できます。

UI の短い説明では「ローカル LLM で設定フィールドを抽出し、証跡で検証します。」と表現されています。

もう少し具体的には、テナント設定済みのローカル構造化抽出モデルを呼び出し、モデルの自己申告 confidence ではなく、証跡の根拠、型、enum、必須項目の検証から各フィールドを採点します。

請求書処理・CRM 連携・商品カタログ・増分 ETL など、業務ドメインごとに config の列名とルールを合わせることで、同じ node 型を再利用できます。Preview で列の増減を確認してから Run に進めてください。

## まず理解するポイント

- **一言で言うと**: ローカル LLM で設定フィールドを抽出し、証跡で検証します。
- **実務上の意味**: ローカル LLM でテキストから構造化フィールドを抽出し、証跡・型・enum・必須項目で採点します。ルール化しづらい文面の読み取りに使います。
- **UI 上の詳細説明**: テナント設定済みのローカル構造化抽出モデルを呼び出し、モデルの自己申告 confidence ではなく、証跡の根拠、型、enum、必須項目の検証から各フィールドを採点します。
- **入力の見方**: `textColumn` と、任意の `contextColumns`。OCR 後の text と file_name を渡す構成が典型です。
- **出力の見方**: 各 field の値、`_confidence`, `_evidence_json`、全体の `fields_json`, `llm_status`, `llm_confidence`, `llm_reason`, `llm_warnings_json` を追加します。
- **このノードの責務**: `LLM フィールド抽出` は前後のノード全部を解決する万能処理ではなく、曖昧な自然文から業務フィールドを証跡付きで取り出す役割に集中させると graph が読みやすくなります。

## いつ使うか / 使わない方がよい場合

### 使うとよい場面

- 曖昧な自然文から業務フィールドを証跡付きで取り出す役割が必要で、Config で参照する列・キー・mode を説明できるとき。
- 出力の期待値を下流ノードや利用者に説明でき、Preview でサンプル確認できるとき。
- 同じ処理をスケジュール Run で繰り返し実行し、ClickHouse 上のテーブルを更新したいとき。
- 上流ノードまで含めた部分グラフを Draft Run Preview で検証済みのとき。

### 使わない方がよい場面

- 単一の SQL や Notebook で十分に表現でき、GUI で管理するメリットが小さいとき。
- LLM フィールド抽出 が前提にする入力列・キー・ファイル参照をまだ用意できていないとき。
- 上流の列が未確定のまま LLM フィールド抽出 の config を大量に書き、Preview を何度も再実行しているとき（先に profile や schema_inference を推奨）。
- 1 回きりの ad-hoc 分析だけが目的で、スケジュール運用や権限分離が不要なとき。
- グラフ上で upstream 本数の制約を満たせない（join/union/input のルール違反）とき。

## パイプライン上の位置づけ

```mermaid
flowchart LR
    UP[上流 1 本] --> CUR["LLM フィールド抽出"]
    CUR --> N1[後続処理]
```

上流エッジ 1 本 に従ってエッジを接続してください。複数入力を 1 行ストリームにまとめる場合は `join` / `union` を使い、単一 upstream ノードの後ろに直接 2 本を刺さないでください。


## 処理の流れ

```mermaid
flowchart TD
    A["上流データ / 設定"] --> B["1. 入力列を確認"]
    B --> C["2. maxInputChars で本文を切り、contextColumns と field 定義を prompt に渡す"]
    C --> D["3. LLM の structured output を受け取る"]
    D --> E["4. 型・enum・required・evidence を検証し、自己申告ではない confidence を計算する"]
    E --> F["LLM フィールド抽出 の出力"]
```

上の図は実装内部の厳密な関数呼び出しではなく、利用者が Config を読むための概念図です。どの列を読み、どの列を増やし、どの行が下流へ進むのかを確認するために使ってください。

- maxInputChars で本文を切り、contextColumns と field 定義を prompt に渡す
- LLM の structured output を受け取る
- 型・enum・required・evidence を検証し、自己申告ではない confidence を計算する

## 入出力契約を言葉で確認する

| 観点 | 内容 |
| --- | --- |
| 受け取るデータ | `textColumn` と、任意の `contextColumns`。OCR 後の text と file_name を渡す構成が典型です。 |
| 返すデータ | 各 field の値、`_confidence`, `_evidence_json`、全体の `fields_json`, `llm_status`, `llm_confidence`, `llm_reason`, `llm_warnings_json` を追加します。 |
| 行数への影響 | 設定により変わります。Preview で row_count を確認してください。 |
| 列数への影響 | ノード固有の結果列・メタデータ列を追加します。 |

この表は、Config JSON を書く前の確認用です。特に **行数への影響** があるノードは、Preview の row_count を必ず見てください。行数が変わると下流の join、集計、output の期待値も変わります。


## 入出力のイメージ

```mermaid
flowchart TB
    subgraph IN["入力列のイメージ"]
        direction TB
        I1["textColumn + contextColumns"]
    end
    subgraph NODE["LLM フィールド抽出"]
        direction TB
        N1["config に基づく変換"]
    end
    subgraph OUT["出力列のイメージ"]
        direction TB
        O1["field 値 + confidence + evidence + llm_status"]
    end
    IN --> NODE --> OUT
```

Preview では各 subgraph の列名がインスペクタの推奨スキーマと一致しているか確認します。欠損列は `missing_upstream_columns` 警告の対象になります。


## 設定（Config）

UI の既定値は `DataPipelineFlowBuilder` の `defaultConfig` に由来します。

| キー | 型の目安 | 説明 |
| --- | --- | --- |
| `textColumn` | str | LLM や言語検出の対象テキスト列。 |
| `contextColumns` | array | LLM 抽出時に本文以外の文脈として渡す列。 |
| `outputPrefix` | str | 抽出結果の列名に付与する接頭辞。複数抽出結果の衝突を避けます。 |
| `promptVersion` | str | LLM 抽出プロンプトのバージョン識別子。 |
| `confidenceThreshold` | float | 合格扱いにする信頼度の下限。 |
| `maxInputChars` | int | LLM に渡す本文の最大文字数。コストと取りこぼしのバランスを決めます。 |
| `maxRows` | int | Preview / Run で処理する最大行数の上限。重い抽出処理の安全弁です。 |
| `fields` | array | 抽出・検証・マッピング対象のフィールド定義配列。 |

## 設定の考え方

Config は「どの列を読むか」「どの列を作るか」「どの条件で行を残すか」を明示する場所です。既定値のまま動く場合でも、運用 graph では列名と mode の意図が分かるようにレビューしてください。

| キー | 既定値 | 読み方 |
| --- | --- | --- |
| `textColumn` | `"text"` | LLM や言語検出の対象テキスト列。 |
| `contextColumns` | `["file_name"]` | LLM 抽出時に本文以外の文脈として渡す列。 |
| `outputPrefix` | `""` | 抽出結果の列名に付与する接頭辞。複数抽出結果の衝突を避けます。 |
| `promptVersion` | `"llm_extract_fields_v1"` | LLM 抽出プロンプトのバージョン識別子。 |
| `confidenceThreshold` | `0.8` | 合格扱いにする信頼度の下限。 |
| `maxInputChars` | `6000` | LLM に渡す本文の最大文字数。コストと取りこぼしのバランスを決めます。 |
| `maxRows` | `1000` | Preview / Run で処理する最大行数の上限。重い抽出処理の安全弁です。 |
| `fields` | `[{"name": "invoice_number", "description": "Invoice number", "type": "string"...` | 抽出・検証・マッピング対象のフィールド定義配列。 |

設定を増やすときは、1 回の変更で 1 つの意図だけを変えると原因調査が簡単です。特に `mode`、`threshold`、`columns`、`keys` 系の変更は row_count と output schema に直結します。

## 設定例（JSON）

```json
{
  "textColumn": "text",
  "contextColumns": [
    "file_name"
  ],
  "outputPrefix": "",
  "promptVersion": "llm_extract_fields_v1",
  "confidenceThreshold": 0.8,
  "maxInputChars": 6000,
  "maxRows": 1000,
  "fields": [
    {
      "name": "invoice_number",
      "description": "Invoice number",
      "type": "string",
      "required": true,
      "enumValues": []
    }
  ]
}
```

## Preview / Run の注意

- **Preview**: 手動 Preview（Manual preview）になりやすい。LLM フィールド抽出 では、まず 10〜50 行程度で列の増減とエラー sample を確認してください。
- **Draft Run Preview**: 重いステップを含む場合、本番 Run 前に部分グラフの実行結果を確認します。
- **Run**: Publish 済みバージョンのみスケジュール実行されます。upstream の `llm_extract_fields` より前のノードが失敗すると当該行は進みません。
- **コスト**: 抽出・LLM・OCR 系は行数 × トークン/ページ課金に注意し、partition / watermark で対象行を絞ってから掛けます。

詳細は [LLM ノード設計](../data-pipeline-llm-node.md) を参照してください。コストと latency は maxRows・maxInputChars に直結します。


## Graph 制約と接続のコツ

- 上流エッジ 1 本
- output ノードへ到達するパスを必ず 1 本以上確保する（孤立分岐は Run 対象外になりやすい）。
- LLM フィールド抽出 の直後に **validate** や **confidence_gate** を置くと、本番 output 前にビジネスルール違反を検知しやすい。
- 右側データが別 dataset の場合は **join** ではなく **enrich_join** を使う。
- 複数 input をそのまま次ノードに接続せず、**union** / **join** で明示的に合流する。


## 設計パターン

- field description は帳票上の言い換えや例を含めて具体的に書く
- classify_document 後に置いて文書種別ごとに field 定義を分ける
- confidence_gate と human_review を後続に置き、低信頼行を人が見られるようにする

### 前後に置くノードの考え方

- **前段**: 対象列を作るノード、行数を絞るノード、文字化けや表記揺れを直すノードを置くと `llm_extract_fields` の設定が安定します。
- **後段**: `llm_extract_fields` の出力をそのまま信じず、`validate`、`confidence_gate`、`quality_report`、`output` のどれかで結果確認や保存につなげます。
- **分岐**: 低信頼・検証失敗・対象外の行を残したい場合は、削除ではなく `route_by_condition` / `quarantine` / `human_review` を使って理由付きで分離します。


## よくある間違い

- maxInputChars が小さいと後半ページの値が欠落する
- required を増やしすぎると llm_status が失敗寄りになりやすい
- enumValues が現場の表記揺れを含まないと正しい値も低信頼になる

Preview で見つけたいのは、最終成果物の見た目だけではありません。**列が存在するか、行数が想定通りか、低信頼・失敗・欠損の行が説明可能か** を確認します。


## ユースケース

### 例1：請求書受領トレイからの構造化

**シナリオ**

会計チームが毎朝アップロードされる PDF 請求書を、取引先マスタと突合しながら仕訳候補テーブルへ載せたい。 以下の DAG では **`llm_extract_fields`**（LLM フィールド抽出）がこの流れの中核になります。

**このノードの具体的な役割**

`llm_extract_fields` はこの例で、曖昧な自然文から業務フィールドを証跡付きで取り出す役割を担います。前段で必要な列を作り、後段で検証・分岐・出力できるようにするのが目的です。ユースケース全体を理解するときは、「このノードが何を増やすか」「どの行を通すか」「失敗時にどの列で理由を残すか」を確認してください。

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


### 例2：CRM エクスポートと社内マスタの突合

**シナリオ**

Salesforce から夜間に落ちる CSV を、社内の取引先コード体系に揃えてカスタマー 360 テーブルを更新したい。 以下の DAG では **`llm_extract_fields`**（LLM フィールド抽出）がこの流れの中核になります。

**このノードの具体的な役割**

`llm_extract_fields` はこの例で、曖昧な自然文から業務フィールドを証跡付きで取り出す役割を担います。前段で必要な列を作り、後段で検証・分岐・出力できるようにするのが目的です。ユースケース全体を理解するときは、「このノードが何を増やすか」「どの行を通すか」「失敗時にどの列で理由を残すか」を確認してください。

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


### 例3：品質ゲートと人手レビュー

**シナリオ**

OCR 抽出の信頼度がばらつく帳票を、自動通過・隔離・人手確認の 3 経路に振り分けたい。 以下の DAG では **`llm_extract_fields`**（LLM フィールド抽出）がこの流れの中核になります。

**このノードの具体的な役割**

`llm_extract_fields` はこの例で、曖昧な自然文から業務フィールドを証跡付きで取り出す役割を担います。前段で必要な列を作り、後段で検証・分岐・出力できるようにするのが目的です。ユースケース全体を理解するときは、「このノードが何を増やすか」「どの行を通すか」「失敗時にどの列で理由を残すか」を確認してください。

**推奨 DAG**

```
… → confidence_gate → route_by_condition → quarantine / human_review → output
```

```mermaid
flowchart LR
    上流処理["上流処理"]
    confidence_gate["confidence_gate"]
    上流処理 --> confidence_gate
    route_by_condition["route_by_condition"]
    confidence_gate --> route_by_condition
    quarantine["quarantine"]
    route_by_condition --> quarantine
    human_review["human_review"]
    route_by_condition --> human_review
    output["output"]
    quarantine --> output
    human_review --> output
```

**設定の要点**

- confidence_gate は annotate で全行保持。route_by_condition で needs_review ルートを定義。
- Flow Builder の `defaultConfig` を起点に、列名は上流 Preview で実在確認してから編集する。
- 初回は maxRows / sampleLimit を小さくし、Draft Run Preview で行数とエラー sample を確認する。

**期待される出力**

本番 output、quarantine 用 work table、レビューキュー列が揃ったデータ。


## よく一緒に使うノード

- [テキスト抽出](./extract_text.md)
- [信頼度ゲート](./confidence_gate.md)
- [人手レビュー](./human_review.md)
- [検証](./validate.md)

## レビュー観点チェックリスト

- [ ] field 名が output スキーマとして扱いやすい snake_case か
- [ ] description が人間にもモデルにも分かる具体性か
- [ ] maxRows と maxInputChars でコスト上限を決めているか
- [ ] Preview の sample 行で正常系・境界値・欠損値を見たか
- [ ] Run 後に見るべき row_count / error_sample / output schema が分かっているか
- [ ] このノードの設定変更が downstream の output 契約を壊さないか


## トラブルシュート

1. **Preview が空**: 上流の列名が config と一致しているか、`missing_upstream_columns` 警告を確認する。
2. **抽出が空**: textColumn の中身、maxInputChars 切り詰め、confidenceThreshold によるフィルタを確認する。
3. **Graph 保存エラー**: upstream 本数（input=0, join=2, union=2+）と、output へ到達不能な分岐がないかを確認する。
4. **Run は成功だがテーブルが古い**: output の writeMode と orderBy、スケジュールの重複 skip 条件（前 Run pending）を確認する。

## 関連資料

- [LLM ノード設計](../data-pipeline-llm-node.md)
- [Data Pipeline 利用者マニュアル](../data-pipeline-manual.md)
- [UI と実装の概要](../data-pipeline-ui-and-implementation.md)
- [非構造化処理の背景](../data-pipeline-unstructured-processing.md)
- [Data Pipeline 概要](../data-pipeline.md)

## 運用上の補足

### 監視とメタデータ

Run 後は `data_pipeline_run_steps` に `llm_extract_fields` の row_count と error_sample が記録されます。急激な row_count の減少は filter 系、増加は join のカーディナリティ疑いを示します。

### 権限とテナント

LLM フィールド抽出 が参照する dataset / ファイルはテナント境界を跨ぎません。input / enrich_join の publicId は同一テナント内のリソースを指定してください。

### バージョニング

Publish 前のバージョンは Preview 専用です。本番スケジュールが参照するのは Published の graph のみです。config 変更時は差分を JSON でレビューし、下流の output スキーマへの影響を確認してください。

### テスト戦略

代表行（正常・境界・文字化け・欠損キー）を 3〜5 件含むサンプル dataset を用意し、llm_extract_fields 単体ではなく「上流 2 ホップ + 当ノード + validate」までを Preview するのが効率的です。

- （補足 1）列名変更は下流すべてに波及するため、schema_mapping で一度だけリネームするパターンが安全です。

- （補足 2）スケジュール Run が skip された場合は前回 Run が pending/processing の可能性があります。manual 再実行前に状態を確認してください。

- （補足 3）品質系ノードを連続させるときは、annotate モードで行を落とさずにから、最後に quarantine で物理分離する設計がトレースしやすいです。