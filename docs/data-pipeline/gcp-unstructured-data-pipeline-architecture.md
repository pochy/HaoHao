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
