# GCP 上の非構造化データ Pipeline 構成案

この文書は、PDF、画像、CSV、Excel などのアップロードファイルを Google Cloud 上で処理し、データクレンジング、正規化、前処理、構造化、プレビュー、最終テーブル作成まで行うシステムの技術選択メモです。

前提要件は次のとおりです。

- Google Cloud 上にシステムを構築する
- ユーザーは PDF、画像、CSV、Excel ファイルなどをアップロードする
- アップロードされた非構造化データ、汚い CSV / Excel ファイルをデータクレンジング、正規化、前処理、データ構造化する
- PDF や画像は OCR で文字情報を抽出する
- PDF や画像はチラシ、パンフレットなどで、フォーマットがバラバラである
- CSV や Excel ファイルも中身、列数、行数、型、シート構成がバラバラである
- HaoHao のように、パイプライン構築中のプレビュー結果は消えてもよい
- パイプラインで条件を変えたらすぐにプレビューしたい
- プレビューは 100 件でよい
- データ件数は数件から数十万件までありうる

## 結論

本番実行は BigQuery / Cloud Storage / Document AI / Vertex AI を中心に置き、プレビューは DuckDB in-memory を使う二層構成がバランスがよいです。

ClickHouse に強く寄せる必要はありません。この要件なら、GCP 上では BigQuery を正式な分析・保存先にして、プレビューだけ軽い一時実行エンジンで高速化するのが自然です。

```text
Frontend
  ↓
Cloud Run API
  ↓
Cloud Storage
  - raw files: PDF / image / CSV / Excel
  - normalized extracts
  - preview cache artifacts if needed

Cloud SQL for PostgreSQL
  - users
  - workspaces
  - uploaded file metadata
  - pipeline graph
  - node config
  - run history
  - schema inference result

Document AI / Vertex AI
  - OCR
  - document understanding
  - structure extraction
  - messy flyer / brochure parsing

Preview Worker on Cloud Run
  - DuckDB :memory:
  - 100 row preview
  - CTE-based SQL-only preview
  - temporary materialized steps for hybrid preview

BigQuery
  - final structured tables
  - full pipeline run
  - large CSV / Excel output
  - downstream analytics

Cloud Tasks / Pub/Sub
  - OCR jobs
  - file import jobs
  - long-running pipeline runs
```

```mermaid
flowchart TB
    User["User / Browser"] --> FE["Frontend"]
    FE --> API["Cloud Run API"]

    API --> GCS[("Cloud Storage\nraw files / normalized extracts\npreview artifacts")]
    API --> PG[("Cloud SQL for PostgreSQL\nusers / workspaces / pipeline graph\nruns / schema inference")]
    API --> Tasks["Cloud Tasks / Pub/Sub\nOCR / import / long-running runs"]
    API --> Preview["Cloud Run Preview Worker\nDuckDB :memory:\nCTE / temporary tables"]

    Tasks --> Worker["Cloud Run Worker / Jobs"]
    Worker --> GCS
    Worker --> DocAI["Document AI\nOCR"]
    Worker --> Vertex["Vertex AI Gemini\ndocument understanding\nstructure extraction"]
    Worker --> BQ[("BigQuery\nfinal structured tables\nfull pipeline runs")]
    Worker --> PG

    Preview --> GCS
    Preview --> PG
    Preview --> DocAI
    Preview --> Vertex
    Preview --> FE

    BQ --> Downstream["Downstream analytics\nBI / export / later pipelines"]
```

```mermaid
flowchart LR
    subgraph public["Public ingress"]
        Browser["Browser"]
    end
    subgraph app["Cloud Run services"]
        API["API service"]
        Preview["Preview worker"]
        Worker["Run worker / Jobs"]
    end
    subgraph private["Private application data"]
        PG[("Cloud SQL for PostgreSQL")]
    end
    subgraph managed["Google managed services"]
        GCS[("Cloud Storage")]
        DocAI["Document AI"]
        Vertex["Vertex AI"]
        BQ[("BigQuery")]
        Tasks["Cloud Tasks / Pub/Sub"]
    end

    Browser --> API
    API --> Preview
    API --> Tasks
    Tasks --> Worker
    API --> PG
    Preview --> PG
    Worker --> PG
    API --> GCS
    Preview --> GCS
    Worker --> GCS
    Worker --> DocAI
    Worker --> Vertex
    Worker --> BQ
```

## 推奨技術選択

| 領域 | 推奨 |
| --- | --- |
| ファイル保存 | Cloud Storage |
| メタデータ DB | Cloud SQL for PostgreSQL |
| プレビュー SQL | DuckDB in-memory |
| 本番分析・最終テーブル | BigQuery |
| OCR | Document AI OCR |
| バラバラな PDF / チラシ / パンフレットの構造化 | Vertex AI Gemini + schema 指定 |
| 非同期処理 | Cloud Tasks または Pub/Sub |
| API / worker | Cloud Run |
| 最終データ形式 | BigQuery table + Parquet / JSON export |

## GCP サービスの位置づけ

Cloud Storage は、PDF、画像、CSV、Excel などの raw file のアップロード先として自然です。Google Cloud では Cloud Storage への object upload が標準的なファイル保存手段として扱われており、ユーザーがアップロードした元ファイル、OCR 済みテキスト、構造化途中の JSON / Parquet、必要に応じた preview artifact を置く場所として使いやすいです。

Document AI には OCR Processor があり、文書からテキストを抽出する用途に向いています。Google Cloud の Document AI processor list では、Enterprise Document OCR が文書内の text、手書き text を含む OCR に対応し、200 以上の言語に対応する processor として説明されています。したがって、PDF や画像からまず文字情報を取り出す基盤としては Document AI OCR を第一候補にします。

Vertex AI Gemini は、PDF などの document understanding に使えます。ただし、OCR と構造化は別問題です。Document AI OCR で文字や layout を取り出し、その結果を Vertex AI Gemini に渡して、商品名、価格、期間、店舗名、住所、カテゴリなどの目的 schema に合わせて JSON 化する、という役割分担が現実的です。

BigQuery は Cloud Storage 上の外部データや object table も扱えます。外部テーブルや object table は、Cloud Storage 上のファイルや非構造化 object を BigQuery から参照する用途には便利です。一方で、外部テーブル / object table は読み取り専用などの制約があるため、クレンジング・正規化済みの最終成果物は BigQuery の標準テーブルに load / create する方が扱いやすいです。

## なぜこの構成がよいか

この要件では、プレビュー体験がかなり重要です。

```text
パイプラインで条件を変えたらすぐにプレビューして欲しい
プレビューは100件でいい
プレビューは消えてもいい
```

この条件なら、毎回 BigQuery に正式テーブルを作るより、Cloud Run 上で DuckDB in-memory にサンプルを読み込み、CTE で 100 件だけ返す方が体験がよいです。

```sql
WITH
step_input AS (
  SELECT *
  FROM input_sample
),
step_clean AS (
  SELECT *
  FROM step_input
  WHERE email IS NOT NULL
),
step_output AS (
  SELECT name, email
  FROM step_clean
)
SELECT *
FROM step_output
LIMIT 100;
```

この方式なら、HaoHao で整理した **SQL-only preview = 中間テーブルなし、CTE の 1 本 SQL** にできます。条件変更時も、同じサンプルに対して SQL を再生成して実行すればよいです。

一方、OCR、PDF 解析、LLM 構造化、重い Excel 展開などは SQL だけでは表現しにくいため、そこは **hybrid execution** にします。つまり、途中結果を一時的に DuckDB の temporary table、Cloud Storage 上の JSON / Parquet、または BigQuery staging table として持ちます。

```mermaid
flowchart TD
    Change["User changes node config"] --> Decide{"SQL-only graph?"}
    Decide -->|Yes| CTE["Compile selected upstream graph\ninto one DuckDB CTE query"]
    CTE --> Rows["Return 100 preview rows"]
    Decide -->|No| Hybrid["Run required non-SQL steps\nOCR / LLM / Excel parse"]
    Hybrid --> Temp["Materialize temporary JSON / Parquet\nor DuckDB temp tables"]
    Temp --> PreviewSQL["Run preview SELECT ... LIMIT 100"]
    PreviewSQL --> Rows
    Rows --> UI["Update preview table"]
```

## 実行モデル

HaoHao 風にするなら、pipeline graph は次のように扱います。

```text
Graph DSL / UI
  ↓
Logical Plan
  ↓
Preview Compiler
  - DuckDB SQL
  - CTE
  - temporary table
  ↓
Run Compiler
  - BigQuery SQL
  - Cloud Run worker
  - Document AI / Vertex AI jobs
```

SQL-only node だけなら CTE で十分です。

```text
input → clean → normalize → filter → output
```

非 SQL node が入ったら hybrid にします。

```text
input → OCR → LLM extract → normalize → validate → output
```

この場合、OCR や LLM 抽出の結果は、一時 JSON、Parquet、DuckDB temporary table、または BigQuery staging table にします。

## CSV / Excel の扱い

CSV や Excel はファイルごとに列も型も違うため、最初から固定スキーマに押し込まない方がよいです。

推奨フローは次のとおりです。

```mermaid
flowchart LR
    Upload["CSV / Excel upload"] --> Raw["Save raw file\nCloud Storage"]
    Raw --> Inspect["Read headers / sheets\nsample rows"]
    Inspect --> Meta["Store inferred schema\nPostgreSQL"]
    Meta --> Sample["Load sample\nDuckDB :memory:"]
    Sample --> Preview["Preview clean / rename / cast\n100 rows"]
    Preview --> Run["Full run"]
    Run --> BQ[("BigQuery final table")]
```

```text
upload
  → raw file 保存
  → header / sheet / sample rows 解析
  → inferred schema を metadata DB に保存
  → preview 用に DuckDB へ sample load
  → user が clean / rename / cast / normalize を設定
  → full run で BigQuery table 作成
```

raw 時点では、基本的に全列を文字列として扱うのが安全です。

```text
__row_number
column_1 string
column_2 string
...
```

その後、pipeline の output node で型を決めます。

```sql
SELECT
  name,
  email,
  SAFE_CAST(age AS INT64) AS age,
  SAFE_CAST(price AS FLOAT64) AS price
FROM cleaned_input;
```

この考え方なら、汚い CSV / Excel を最初から正しい型に変換しようとして import 全体を失敗させるのではなく、まず raw dataset として取り込み、後段の pipeline で明示的に型変換できます。

## PDF / 画像の扱い

PDF や画像は、まず OCR 結果を作ります。

```mermaid
flowchart LR
    Upload["PDF / image upload"] --> Raw["Save raw file\nCloud Storage"]
    Raw --> OCR["Document AI OCR\ntext / pages / layout"]
    OCR --> Structure["Vertex AI Gemini\nschema-guided JSON extraction"]
    Structure --> Validate["Validate / normalize\nschema mapping"]
    Validate --> Preview["Preview 100 rows"]
    Validate --> BQ[("BigQuery final table")]
```

```text
PDF / image
  → Document AI OCR
  → pages / blocks / text / layout
  → Vertex AI Gemini で構造化
  → JSON rows
  → preview
  → BigQuery table
```

チラシやパンフレットのようにフォーマットがバラバラなものは、OCR だけでは不十分です。OCR は「文字を取る」処理で、構造化は別問題です。したがって、次の 2 段に分けるべきです。

```text
OCR = 文字抽出
LLM / rule / schema mapping = 構造化
```

たとえば「商品名、価格、期間、店舗名」を抽出したいなら、Vertex AI Gemini に JSON Schema 相当の出力制約を与え、結果を検証・修正できる UI を用意するのが現実的です。

## 商品データ中心のユースケース 5 パターン

商品データを扱う場合、ユーザーが最初にアップロードするファイルはきれいな商品マスタとは限りません。サプライヤー別の Excel、PDF カタログ、商品仕様書、販促チラシ、画像、既存 PIM / POS / CRM export などが混ざります。参考観点としては、商品情報を抽出し、構造化し、正規化し、カテゴリや属性を補完し、EC / ERP / 広告 / AI 活用に使える商品データへ整える流れを想定します。

ここでは、ユーザーが「汚いファイル」をアップロードするところから始める代表的な 5 パターンを示します。いずれも preview は 100 件程度でよく、ユーザーが条件を変えたら DuckDB in-memory で素早く見直し、確定したら BigQuery に最終テーブルを作る想定です。

### ユースケース 1: サプライヤー別の商品カタログ取り込み

**アップロードされる汚いファイル**

- サプライヤーごとに列名が違う Excel / CSV
- 結合セル、複数 header、注釈行、空行、単位混在を含む価格表
- PDF カタログやパンフレットから抜き出した商品一覧

**ユーザーがやりたいこと**

サプライヤー別の商品一覧を、SKU、JAN、商品名、ブランド、メーカー、カテゴリ、価格、単位、属性を持つ標準商品マスタへ変換したい。列名や単位がバラバラでも、PIM に入れられる形へ揃える。

**Preview で見るもの**

- header / sheet / range の解釈が正しいか
- 商品 1 件が 1 行になっているか
- SKU / JAN / 商品名 / 価格 / 単位が期待列に入っているか
- `unit_conversion` や `canonicalize` 後の値が想定通りか

**推奨 Pipeline**

```text
input
  → excel_extract
  → schema_inference
  → clean
  → product_extraction
  → unit_conversion
  → canonicalize
  → schema_mapping
  → validate
  → output
```

```mermaid
flowchart LR
    Upload["Upload dirty supplier catalog\nExcel / CSV / PDF"] --> Input["input"]
    Input --> Excel["excel_extract\nsheet / range / rows"]
    Excel --> Infer["schema_inference\ncolumns / candidate types"]
    Infer --> Clean["clean\nempty rows / notes / duplicates"]
    Clean --> Product["product_extraction\nSKU / JAN / name / price / attributes"]
    Product --> Unit["unit_conversion\nkg / g / ml / yen"]
    Unit --> Canon["canonicalize\nbrand / maker / category labels"]
    Canon --> Map["schema_mapping\nPIM standard columns"]
    Map --> Validate["validate\nrequired / type / range"]
    Validate --> Output["output"]
    Output --> BQ[("BigQuery\nstandard_product_master")]
```

**Full run 後の BigQuery 出力**

- `standard_product_master`
- `supplier_product_import_errors`
- `product_attribute_json`
- `product_evidence_json`

**注意点**

サプライヤー別ファイルは、同じ列名でも意味が違うことがあります。最初から型を強制せず、raw では文字列として取り込み、`schema_mapping` と `validate` で PIM 向けの型と必須項目を確定します。

### ユースケース 2: 仕様書・規格書からの商品属性構造化

**アップロードされる汚いファイル**

- PDF 仕様書、規格書、製品安全データシート
- 画像化されたスペック表
- Excel の複数シートに分かれた寸法、素材、成分、注意事項

**ユーザーがやりたいこと**

商品名や型番だけでなく、サイズ、重量、素材、成分、容量、対応規格、注意事項、使用条件などを属性として構造化したい。商品ページ、検索フィルター、比較表、AI レコメンドで使える属性辞書を作る。

**Preview で見るもの**

- OCR text の抜けや文字化けがないか
- 商品単位で仕様情報がまとまっているか
- 属性名が同義語を吸収できているか
- 数値、単位、範囲表現が正規化されているか

**推奨 Pipeline**

```text
input
  → extract_text
  → detect_language_encoding
  → product_extraction
  → schema_inference
  → unit_conversion
  → canonicalize
  → confidence_gate
  → human_review
  → output
```

```mermaid
flowchart LR
    Upload["Upload product specs\nPDF / image / Excel"] --> Input["input"]
    Input --> OCR["extract_text\nOCR / layout text"]
    OCR --> Lang["detect_language_encoding\nencoding / language"]
    Lang --> Product["product_extraction\nproduct candidate + spec evidence"]
    Product --> Infer["schema_inference\nattribute candidates"]
    Infer --> Unit["unit_conversion\nsize / weight / capacity"]
    Unit --> Canon["canonicalize\nattribute names / values"]
    Canon --> Gate["confidence_gate\nlow confidence split"]
    Gate --> Review["human_review\nfix ambiguous specs"]
    Gate --> Output["output"]
    Review --> Output
    Output --> BQ[("BigQuery\nproduct_attribute_dictionary")]
```

**Full run 後の BigQuery 出力**

- `product_attribute_dictionary`
- `product_spec_evidence`
- `product_attribute_review_queue`

**注意点**

仕様書は layout に意味があるため、OCR text だけでなく page、block、table、evidence の保持が重要です。属性抽出結果をそのまま信じず、confidence と evidence を一緒に出力し、曖昧な項目は `human_review` に流します。

### ユースケース 3: チラシ・パンフレット・商品画像からの販促商品データ化

**アップロードされる汚いファイル**

- スーパーや小売店のチラシ PDF / 画像
- 商品写真、POP、パンフレット、キャンペーン画像
- 価格、期間、訴求文、注釈が画像内に散らばった非構造データ

**ユーザーがやりたいこと**

チラシやパンフレットから、商品名、ブランド、価格、割引、販売期間、店舗、キャンペーン文言、画像参照、証跡を抽出し、EC 掲載、販促管理、価格比較、広告出稿に使える行データへ変換したい。

**Preview で見るもの**

- 商品候補が過剰分割・不足抽出されていないか
- 価格と商品名の対応が正しいか
- キャンペーン期間、店舗、注釈が商品行に紐づいているか
- 低 confidence 商品が review に分岐しているか

**推奨 Pipeline**

```text
input
  → extract_text
  → product_extraction
  → normalize
  → validate
  → confidence_gate
  → human_review
  → output
```

```mermaid
flowchart LR
    Upload["Upload flyer / brochure / product image"] --> Input["input"]
    Input --> OCR["extract_text\nOCR text + layout"]
    OCR --> Product["product_extraction\nname / price / campaign / evidence"]
    Product --> Normalize["normalize\nprice / date / text cleanup"]
    Normalize --> Validate["validate\nrequired fields / price range"]
    Validate --> Gate["confidence_gate\nreview threshold"]
    Gate --> Review["human_review\nfix product-price pairs"]
    Gate --> Output["output"]
    Review --> Output
    Output --> BQ[("BigQuery\npromotion_product_items")]
```

**Full run 後の BigQuery 出力**

- `promotion_product_items`
- `promotion_campaigns`
- `promotion_product_evidence`

**注意点**

販促画像では、商品名、価格、期間が近くにあるとは限りません。preview では 100 件の行だけでなく、evidence JSON や元画像の page / region を確認できる UI が必要です。

### ユースケース 4: EC モール・広告・ERP 向けフォーマット変換

**アップロードされる汚いファイル**

- 既存 PIM から出した商品 CSV / Excel
- EC モールごとの出品テンプレート
- 広告 feed、ERP 連携、社内販売管理向けの独自フォーマット

**ユーザーがやりたいこと**

同じ商品データを、Amazon、楽天、Shopify、広告 feed、ERP、社内 BI など出力先ごとのカラム名、必須項目、カテゴリコード、禁止文字、文字数制限、型に合わせて変換したい。

**Preview で見るもの**

- 出力先ごとの必須列が埋まっているか
- 商品説明やタイトルが文字数制限に収まるか
- カテゴリコードや属性コードがマッピングできているか
- 出力できない行が理由付きで quarantine / review されているか

**推奨 Pipeline**

```text
input
  → clean
  → canonicalize
  → enrich_join
  → schema_mapping
  → validate
  → route_by_condition
  → output
```

```mermaid
flowchart LR
    Upload["Upload product export\nCSV / Excel"] --> Input["input"]
    Input --> Clean["clean\nnull / duplicate / invalid chars"]
    Clean --> Canon["canonicalize\nbrand / category / units"]
    Canon --> Enrich["enrich_join\nchannel category map / code table"]
    Enrich --> Map["schema_mapping\nEC / ad / ERP template"]
    Map --> Validate["validate\nrequired / length / enum"]
    Validate --> Route["route_by_condition\nvalid / invalid"]
    Route --> OutputOK["output\nchannel-ready table"]
    Route --> OutputNG["output\nrejects with reasons"]
    OutputOK --> BQ1[("BigQuery\nchannel_product_feed")]
    OutputNG --> BQ2[("BigQuery\nproduct_feed_rejects")]
```

**Full run 後の BigQuery 出力**

- `channel_product_feed`
- `product_feed_rejects`
- `channel_mapping_audit`

**注意点**

出力先ごとのルールは頻繁に変わります。変換ロジックをコードに埋め込まず、カテゴリマップ、禁止文字、必須属性、文字数制限を右側 Dataset / Work table として管理し、`enrich_join` と `schema_mapping` で適用します。

### ユースケース 5: 既存 PIM / POS / CRM 由来の商品データ統合と AI-ready 化

**アップロードされる汚いファイル**

- 既存 PIM の商品マスタ export
- POS の売上明細、店舗別商品コード、在庫 CSV
- CRM、問い合わせ、レビュー、返品理由などの商品関連テキスト
- 同じ商品を別 ID、別表記、別カテゴリで持つ複数ファイル

**ユーザーがやりたいこと**

散在する商品データを統合し、商品 ID の名寄せ、属性補完、品質スコアリング、レビューや問い合わせとの紐付けを行い、AI 検索、レコメンド、需要予測、商品改善分析に使える統合テーブルを作りたい。

**Preview で見るもの**

- 商品 ID / SKU / JAN / 型番の名寄せ候補が妥当か
- PIM と POS / CRM の join 結果が増えすぎていないか
- 欠損属性の補完候補と根拠が説明可能か
- AI 活用向けの text / attribute / evidence が揃っているか

**推奨 Pipeline**

```text
input
  → union
  → entity_resolution
  → deduplicate
  → schema_completion
  → quality_report
  → schema_mapping
  → output
```

```mermaid
flowchart LR
    Upload["Upload PIM / POS / CRM exports"] --> Input["input"]
    Input --> Union["union\nmerge product sources"]
    Union --> Resolve["entity_resolution\nSKU / JAN / name matching"]
    Resolve --> Dedupe["deduplicate\ncanonical product rows"]
    Dedupe --> Complete["schema_completion\nmissing attributes / AI-ready text"]
    Complete --> Quality["quality_report\ncoverage / confidence / rejects"]
    Quality --> Map["schema_mapping\nanalytics / AI feature table"]
    Map --> Output["output"]
    Output --> BQ[("BigQuery\nai_ready_product_profile")]
```

**Full run 後の BigQuery 出力**

- `ai_ready_product_profile`
- `product_identity_graph`
- `product_quality_report`
- `product_attribute_coverage`

**注意点**

AI-ready 化では、単に全データを 1 行に詰め込むのではなく、根拠、出所、更新日時、confidence、欠損理由を残す必要があります。後で検索、推薦、生成 AI、分析に使うため、商品本文、構造化属性、カテゴリ、レビュー要約、evidence を分けて保持します。

## BigQuery だけでプレビューしない理由

BigQuery でも CTE は使えますし、100 件 preview もできます。ただし、条件を変えるたびに即時 preview したい場合、BigQuery だけに寄せると以下が気になります。

- query 起動の体感遅延
- 小さい preview でも都度 query job になる
- dirty CSV / Excel の読み込み前処理が別途必要
- OCR や LLM 結果との一時的な結合が面倒
- ユーザーが試行錯誤するたびにコストが発生しやすい

そのため、**プレビューは DuckDB、確定実行は BigQuery** がよいです。

## Preview runtime

preview runtime は、ユーザーが pipeline 条件を変えたときにすぐ返すことを優先します。

推奨方針は次のとおりです。

- preview は 100 件に制限する
- raw file 全体を毎回読まない
- upload / import 時に sample rows、schema inference、OCR text sample を作っておく
- SQL-only node は DuckDB の CTE 1 本で実行する
- non-SQL node は必要な箇所だけ temporary table / JSON / Parquet として materialize する
- preview 結果は消えてよい
- preview cache は Cloud Run process memory、短命 object、または Redis / Memorystore などで管理する

SQL-only preview は次のような形です。

```sql
WITH
step_input AS (
  SELECT *
  FROM input_sample
),
step_filter AS (
  SELECT *
  FROM step_input
  WHERE status = 'active'
),
step_normalize AS (
  SELECT
    lower(email) AS email,
    trim(name) AS name
  FROM step_filter
)
SELECT *
FROM step_normalize
LIMIT 100;
```

ここでの `input_sample` は、1 億件の full table ではなく、preview 用に小さく切り出した入力を指します。`LIMIT 100` は最終的に返す行数を 100 件にするだけで、query engine が必ず 100 件しか読まないという意味ではありません。途中に `sort`、`join`、`deduplicate`、`aggregate` があれば、100 件を返すために多くの行を読む可能性があります。

そのため、巨大ファイルでは次の順番にします。

```text
Cloud Storage 上の raw file / full dataset
  ↓
source row / key / error location で preview window を先に切る
  ↓
DuckDB :memory: に 100〜数千件だけ読み込む
  ↓
CTE で SQL-only preview を実行する
  ↓
UI に 100 件返す
```

つまり、プレビューの基本方針は「1 億件の `input_sample` に対して `WITH ... LIMIT 100` を投げる」ではありません。「指定位置の周辺だけを先に `input_sample` として作り、その小さい入力に対して CTE chain を試す」です。

### Preview の開始位置を変えたい場合

通常の preview は先頭 100 件を返します。ただし、パイプライン構築中に「最初の 100 件では問題が見えないが、120523 件目あたりからデータが壊れている」と分かった場合は、preview の開始位置を指定できる設計にします。

このとき、単純に大きな `OFFSET 120522 LIMIT 100` を使うより、CSV / Excel import 時に保持している `__row_number` のような安定した source row anchor を使う方が扱いやすいです。

理由は 2 つあります。1 つ目は性能です。`OFFSET 120522 LIMIT 100` は、返す行が 100 件だけでも、その前の 120522 件を読み飛ばす必要が出やすく、`sort`、`join`、`deduplicate`、`aggregate` などを含むと特に重くなります。2 つ目は意味の違いです。`OFFSET` は「現在の query 結果セットの 120523 件目」を指しますが、`__row_number >= 120523` は「元ファイルの 120523 行目以降」を指します。元データの問題行を調べたい場合、この 2 つは同じではありません。

```sql
-- 避けたい例: 現在の結果セットから 120522 件を読み飛ばす
SELECT *
FROM step_normalize
OFFSET 120522
LIMIT 100;
```

```sql
-- 推奨例: 元ファイルの行番号を anchor にして見る
SELECT *
FROM step_normalize
WHERE __row_number >= 120523
ORDER BY __row_number
LIMIT 100;
```

```sql
WITH
step_input AS (
  SELECT *
  FROM input_rows
  WHERE __row_number >= 120523
  ORDER BY __row_number
  LIMIT 1000
),
step_filter AS (
  SELECT *
  FROM step_input
  WHERE status = 'active'
),
step_normalize AS (
  SELECT
    __row_number,
    lower(email) AS email,
    trim(name) AS name
  FROM step_filter
)
SELECT *
FROM step_normalize
ORDER BY __row_number
LIMIT 100;
```

この例では、最初の `step_input` で元ファイルの 120523 行目から 1000 件だけを preview window として切り出しています。その後の `step_filter` や `step_normalize` は、その小さい window にだけ適用されます。ユーザーが条件を変えてトライアンドエラーするときも、同じ window に対して SQL を再生成して実行すればよいため、体感速度を保ちやすくなります。

`LIMIT 1000` のように preview window を最終表示件数の 100 件より少し大きくする理由は、途中の filter / validation / null 除外で行が減る可能性があるためです。たとえば元ファイルの 120523 行目から 100 件だけ読み、後続 filter で 60 件落ちると、画面には 40 件しか出ません。100 件の表示を維持したい場合は、入力 window を 100 件より大きく取り、最後に `LIMIT 100` します。

ただし、この方式の意味は「元ファイルの 120523 行目から 1000 件を処理した結果」です。「clean / filter / sort 後の結果セットにおける 120523 件目から 100 件」ではありません。後者が必要な場合は `output_offset` preview であり、前段の変換結果を広く計算する必要があるため、materialize、cache、BigQuery 側の query などを検討します。

UI / API の指定は、概念的には次のようにします。

```json
{
  "nodeId": "normalize_1",
  "limit": 100,
  "startRow": 120523,
  "anchorMode": "source_row"
}
```

開始位置の指定方法は、用途ごとに分けます。

| 指定方法 | 意味 | 向いている用途 |
| --- | --- | --- |
| `source_row` | 元 CSV / Excel の `__row_number >= startRow` から 100 件を見る | 元ファイルの 120523 行目付近に問題があると分かっている場合 |
| `output_offset` | 現在の node 出力結果の 120523 件目から 100 件を見る | filter / sort 後の結果をページングしたい場合 |
| `key_anchor` | SKU、JAN、商品 ID など特定キーの周辺を見る | 商品データで特定商品・特定IDを基準に調査したい場合 |

今回のように「元データの 120523 件目から問題がある」と分かっている場合は、`output_offset` ではなく `source_row` を使います。`filter`、`sort`、`join`、`deduplicate`、`aggregate` などを通した後の「120523 件目」は、元ファイルの 120523 行目とは別物になるためです。

Google Cloud 上では、次の流れにします。

```mermaid
flowchart TD
    Problem["User finds bad data around source row 120523"] --> SetAnchor["Set preview startRow=120523\nanchorMode=source_row"]
    SetAnchor --> API["Cloud Run API\npreview request"]
    API --> Worker["Preview Worker\nDuckDB :memory:"]
    Worker --> Raw["Cloud Storage raw file\nor sampled artifact"]
    Worker --> Meta["PostgreSQL metadata\nfile / sheet / row mapping"]
    Raw --> Window["Load row window around __row_number"]
    Meta --> Window
    Window --> CTE["Run DuckDB CTE preview\nWHERE __row_number >= 120523\nLIMIT 100"]
    CTE --> UI["Return preview rows"]
    UI --> Tune["User adjusts rules\nclean / normalize / schema mapping"]
    Tune --> SetAnchor
    Tune --> Run["When satisfied: full run"]
    Run --> BQ[("BigQuery final table")]
```

`source_row` preview では、Cloud Storage 上の raw file 全体を毎回読む必要はありません。upload / import 時に `__row_number`、file ID、sheet name、sheet index、row number、sample artifact の位置を metadata として持っておき、Preview Worker が該当 window だけを DuckDB に読み込めるようにします。

SQL-only preview では、CTE chain の最後の `SELECT` に `WHERE __row_number >= startRow` を付けます。Hybrid preview では、temporary table / JSON / Parquet / DuckDB temp table から選択 node の結果を読むタイミングで同じ anchor 条件を適用します。どちらの場合も、開始位置指定は preview のための表示範囲であり、Full run の処理範囲を制限するものではありません。

商品データでは `source_row` だけでなく、`key_anchor` も重要です。たとえば「SKU `ABC-123` の周辺だけ確認したい」「JAN が欠損している商品だけ見たい」という調査では、`startRow` よりも SKU / JAN / product_id を指定する preview の方が実務上使いやすいです。

Hybrid preview は次のような形です。

```sql
CREATE TEMP TABLE step_ocr AS
SELECT *
FROM ocr_sample;

CREATE TEMP TABLE step_extract AS
SELECT *
FROM llm_structured_sample;

CREATE TEMP TABLE step_clean AS
SELECT
  trim(product_name) AS product_name,
  try_cast(price AS DOUBLE) AS price
FROM step_extract;

SELECT *
FROM step_clean
LIMIT 100;
```

## Full run runtime

full run は、プレビューとは別に考えます。数十万件規模の CSV / Excel や、大量ページの PDF / 画像を扱う場合、Cloud Run request の同期処理に閉じ込めない方がよいです。

推奨フローは次のとおりです。

```mermaid
sequenceDiagram
    participant User
    participant API as Cloud Run API
    participant Queue as Cloud Tasks / PubSub
    participant Worker as Cloud Run Worker
    participant AI as Document AI / Vertex AI
    participant BQ as BigQuery
    participant PG as PostgreSQL

    User->>API: Start full run
    API->>PG: Create run record
    API->>Queue: Enqueue job
    Queue->>Worker: Deliver run job
    Worker->>AI: OCR / structure when needed
    Worker->>BQ: Create final table
    Worker->>PG: Save run status and output metadata
    API-->>User: Run status can be polled
```

```text
user starts run
  → run record を PostgreSQL に作成
  → Cloud Tasks / Pub/Sub に job を enqueue
  → Cloud Run worker / Cloud Run Jobs が処理
  → OCR / LLM / BigQuery SQL を実行
  → BigQuery final table を作成
  → run status / output metadata を PostgreSQL に保存
```

BigQuery の最終テーブル作成は、概念的には次のようになります。

```sql
CREATE OR REPLACE TABLE dataset.cleaned_customers AS
SELECT
  name,
  email,
  SAFE_CAST(age AS INT64) AS age
FROM dataset.raw_customers
WHERE email IS NOT NULL;
```

OCR / LLM を含む run は、途中成果物を Cloud Storage または BigQuery staging table に置き、最後に output table として promote します。

## データ件数ごとの扱い

| データ量 | Preview | Full run |
| --- | --- | --- |
| 数件 | DuckDB in-memory に直接読み込み | Cloud Run worker だけでも可 |
| 数百〜数千件 | sample rows を DuckDB で preview | BigQuery または Cloud Run worker |
| 数万〜数十万件 | 100 件 sample / stratified sample を preview | BigQuery 中心 |
| PDF / 画像大量 | OCR 済み sample text を preview | Document AI batch + Cloud Tasks / Pub/Sub |

プレビューは「全件の正確な実行」ではなく「条件変更時の即時フィードバック」と割り切るべきです。最終 run では BigQuery / Document AI / Vertex AI を使って全件処理します。

## 私ならこう作る

最初の実装は次の構成で始めます。

```text
1. Cloud Storage に raw file 保存
2. PostgreSQL に file / dataset / pipeline metadata 保存
3. CSV / Excel は DuckDB で sample preview
4. PDF / image は Document AI OCR
5. 構造化は Vertex AI Gemini
6. preview は Cloud Run + DuckDB :memory:
7. full run は Cloud Run Jobs / Cloud Tasks 経由
8. final output は BigQuery table
```

この構成なら、数件の小さいファイルにも対応でき、数十万件の CSV にも拡張できます。プレビューは軽く、消えてもよく、本番結果は BigQuery に残せます。

## 参考

- Google Cloud Storage uploads: https://cloud.google.com/storage/docs/uploading-objects
- Document AI OCR processors: https://cloud.google.com/document-ai/docs/processors-list
- Vertex AI document understanding: https://cloud.google.com/vertex-ai/generative-ai/docs/multimodal/document-understanding
- BigQuery external tables: https://cloud.google.com/bigquery/docs/external-tables
- BigQuery object tables: https://cloud.google.com/bigquery/docs/object-table-introduction
- Cloud Run autoscaling: https://cloud.google.com/run/docs/about-instance-autoscaling
- Cloud Tasks async processing: https://cloud.google.com/run/docs/triggering/using-tasks
