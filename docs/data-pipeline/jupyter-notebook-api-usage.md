# Jupyter Notebook から Data Pipeline ノードを API 経由で使う設計案

このドキュメントは、Data Pipeline の 37 種類のノードをローカルの Jupyter Notebook から API 経由で利用し、前処理、クレンジング、データ構造化、別システム向けアウトプット、データ加工、分析、レポート作成に活用するための設計案です。

結論としては、Jupyter Notebook 側で 37 ノードをローカル実装として再現するのではなく、HaoHao の Data Pipeline を **リモート実行エンジン** として扱うのがよいです。

Notebook 側は、次の役割に絞ります。

- パイプライン graph を組み立てる
- API で validate / preview / run を呼び出す
- 結果を pandas / polars DataFrame として受け取る
- 分析、可視化、レポート、外部システム連携を行う

Data Pipeline 側は、次の役割を担当します。

- 37 種類のノードを正規の仕様どおりに実行する
- LLM 抽出、OCR、スキーマ処理、結合、品質検証などの重い処理を実行する
- Pipeline version、run、output table、監査ログを管理する
- Notebook 以外の UI / batch / API からも同じ処理を再利用できるようにする

## API 経由で node を使うという意味

Jupyter Notebook から Data Pipeline node を使う、というのは **node を 1 つずつ REST API で実行する** という意味ではありません。

正しい単位は **graph 全体** です。つまり、API 経由の利用は **graph 単位** で考えます。Notebook は UI と同じ形式の graph JSON を組み立て、その graph を `validate`、`preview`、`run` API に渡します。サーバー側は graph を DAG として解釈し、依存関係、upstream / downstream、列の受け渡し、OCR / LLM / ClickHouse 実行をまとめて処理します。

```mermaid
flowchart LR
    NB[Jupyter Notebook] --> GRAPH[graph JSON]
    GRAPH --> VALIDATE[validate API]
    GRAPH --> PREVIEW[preview API]
    GRAPH --> VERSION[version / publish]
    VERSION --> RUN[run API]
    VALIDATE --> SERVER[Data Pipeline Engine]
    PREVIEW --> SERVER
    RUN --> SERVER
    SERVER --> WT[(Managed Work table)]
    WT --> ANALYSIS[pandas / polars / report]
    WT --> EXPORT[export / Gold / 外部連携]
```

この考え方にすると、Notebook 側とサーバー側で node 実装が二重化しません。Notebook は graph の生成、試行、Run 起動、成果物の取得、分析に集中し、実処理は常に HaoHao の正規 Data Pipeline Engine に任せます。

## 全体像

```mermaid
flowchart TB
    subgraph nb["Jupyter Notebook"]
        BUILD[graph JSON 組み立て]
        VAL[validate / preview]
        RUN[Run 起動・ポーリング]
        READ[データ取得・分析]
        EXT[別システムへ出力]
    end

    subgraph api["HaoHao API"]
        STEP[step-catalog]
        VAPI[validate API]
        PAPI[preview API]
        RAPI[run API]
        WTAPI[Work table preview / export / Gold]
    end

    subgraph server["サーバー実行"]
        ENGINE[Data Pipeline Engine]
        NODES[37 種類の node]
        CH[(ClickHouse)]
    end

    STEP --> BUILD
    BUILD --> VAL
    VAL --> VAPI
    VAL --> PAPI
    BUILD --> RUN
    RUN --> RAPI
    VAPI --> ENGINE
    PAPI --> ENGINE
    RAPI --> ENGINE
    ENGINE --> NODES
    NODES --> CH
    CH --> WTAPI
    WTAPI --> READ
    READ --> EXT
```

Notebook を「処理エンジン」にすると、UI 側の Data Pipeline と Notebook 側の実装が二重化します。これは、ノード仕様の差分、LLM prompt の差分、出力 schema の差分、品質判定の差分を生みやすくなります。

そのため、Notebook は「設計、確認、分析、レポートの操作面」として使い、実行は HaoHao の Data Pipeline API に寄せる方が安定します。

## 基本方針

ローカル Jupyter Notebook からの利用では、`haohao-pipeline` という薄い Python SDK を用意するのが一番効果が高いです。

SDK は、Data Pipeline の内部 JSON graph を直接書かせないための薄いラッパーです。Notebook 利用者は、`Graph().clean().normalize().output()` のような Python DSL でパイプラインを組み立てます。

```python
from haohao_pipeline import Client, Graph

client = Client(
    base_url="http://localhost:8080",
    session_id="...",
    csrf_token="..."
)

graph = (
    Graph()
    .input_dataset("input", dataset_public_id="ds_xxx")
    .clean("clean", rules=[
        {"operation": "drop_null_rows", "columns": ["email"]},
        {"operation": "trim", "columns": ["name", "email"]},
    ])
    .normalize("normalize", rules=[
        {"operation": "lowercase", "columns": ["email"]}
    ])
    .deduplicate("dedupe", keys=["email"])
    .quality_report("quality", columns=["email", "amount", "created_at"])
    .output("output", name="customer_cleaned")
)

df = client.preview(graph, node_id="quality", limit=100).to_pandas()
df.head()
```

この形にすると、Notebook 利用者は Data Pipeline の node JSON、edge JSON、position、stepType、config の細かい構造を覚えなくてもよくなります。

## 利用モード

Jupyter Notebook からは、次の 3 モードで使い分けるのがよいです。

### 1. Preview Mode

Preview Mode は、Notebook で前処理やクレンジングを試行錯誤するためのモードです。

既存の draft preview API を使い、未保存または編集中の graph を API に渡して、任意ノードまでの結果を DataFrame として取得します。

```mermaid
sequenceDiagram
    participant NB as Jupyter Notebook
    participant SDK as Python SDK
    participant API as Data Pipeline API
    participant ENG as Pipeline Engine

    NB->>SDK: graph を Python DSL で作成
    SDK->>API: draft preview request
    API->>ENG: 指定 node まで実行
    ENG-->>API: preview rows / columns / schemas
    API-->>SDK: JSON response
    SDK-->>NB: pandas / polars DataFrame
```

Preview Mode は、次の用途に向いています。

- クレンジングルールの調整
- 正規化ルールの調整
- LLM 抽出 prompt の確認
- schema mapping の確認
- validate / quality_report の確認
- downstream に渡す前の中間結果確認

ただし、preview はあくまでサンプル確認用です。大量データの正式処理や外部システム出力には使わず、通常は `limit=100` 程度で確認します。API 定義上の上限は `1000` ですが、OCR / LLM / 大きな join を含む graph では小さく保つ方が安全です。

### 2. Run Mode

Run Mode は、パイプラインを正式に実行するモードです。

graph を version 化して publish し、run を作成します。大量データ、別システム向けアウトプット、定期処理、監査ログが必要な処理はこちらを使います。

```mermaid
sequenceDiagram
    participant NB as Jupyter Notebook
    participant SDK as Python SDK
    participant API as Data Pipeline API
    participant ENG as Pipeline Engine
    participant OUT as Output Table

    NB->>SDK: graph を確定
    SDK->>API: validate
    SDK->>API: create version
    SDK->>API: publish
    SDK->>API: create run + Idempotency-Key
    API->>ENG: pipeline run
    ENG->>OUT: 結果を書き込み
    SDK->>API: run status polling
    API-->>SDK: completed
    SDK-->>NB: workTablePublicId を取得
```

Run Mode は、次の用途に向いています。

- 本番に近い大量データ処理
- DWH / CRM / BI / 会計システム向けの出力
- 日次、週次、月次の定期処理
- 人手レビューや quarantine を含む品質管理
- Pipeline version と run 履歴を残したい処理

Notebook は、正式処理そのものを抱え込まず、ジョブ投入、進捗確認、完了後の結果取得を担当します。

Notebook はセルの再実行が起きやすいため、run 作成時は `Idempotency-Key` を付ける設計にします。同じ意図の再試行で二重 Run を作らないことが、Notebook 運用では重要です。

### 3. Report Mode

Report Mode は、実行済みの output table や preview 結果を読み込み、Notebook 上で分析、可視化、レポート化するモードです。

```mermaid
flowchart TD
    OUT[Pipeline Output] --> DF[pandas / polars]
    DF --> PROF[集計・品質確認]
    DF --> VIZ[Plotly / matplotlib]
    DF --> NOTE[Notebook Report]
    NOTE --> HTML[HTML]
    NOTE --> PDF[PDF]
    NOTE --> SLIDE[Slide / Dashboard]
```

Report Mode は、次の用途に向いています。

- データ品質レポート
- 欠損率、重複率、異常値の分析
- LLM 抽出精度の確認
- 前回 run との差分比較
- 顧客、商品、請求、契約などの業務レポート
- `nbconvert` や Quarto を使った HTML / PDF 化

## Notebook の二冊構成

Notebook は、次の 2 冊に分けると運用しやすくなります。

| Notebook | 役割 | 副作用 |
| --- | --- | --- |
| `pipeline_ops.ipynb` | graph 生成、validate、preview、version 作成、publish、run 起動、export 作成 | あり |
| `analysis_report.ipynb` | Work table ID を受け取り、読み取り、分析、可視化、レポート化 | 原則なし |

`pipeline_ops.ipynb` は、Run 作成や export 作成などの副作用を集約します。`analysis_report.ipynb` は読み取り専用に寄せ、`workTablePublicId`、pipeline version、run ID をパラメータとして受け取ります。

この分離により、分析ノートブックを何度再実行しても pipeline run が増えません。レポートの再生成、グラフ調整、集計条件の変更だけを安全に繰り返せます。

## SDK の推奨構成

最初に作るべきものは、ローカル Jupyter 用の Python SDK と graph builder DSL です。

```text
python/haohao_pipeline/
  __init__.py
  client.py        # API 呼び出し
  graph.py         # Graph DSL
  dataframe.py     # pandas / polars 変換
  catalog.py       # step-catalog からノード定義取得
  reports.py       # 品質・分析レポート補助
  exporters.py     # CSV, Parquet, Excel, REST, DB 出力
  examples/
    cleansing_report.ipynb
    invoice_ocr_review.ipynb
    customer_360_profile.ipynb
```

SDK が持つべき機能は、次のとおりです。

- `/step-catalog` から 37 ノードの定義を取得する
- graph JSON を生成する
- graph を validate する
- 任意ノードまで preview する
- preview 結果を pandas / polars DataFrame に変換する
- pipeline version を作成する
- version を publish する
- run を実行する
- run の完了を待つ
- run response / run history から `outputs[].metadata.workTablePublicId` を取得する
- Work table preview / export / Gold publication API を呼び出す
- output Work table を DataFrame として取得する
- Notebook から graph を保存、読み込み、再利用する
- CSV / Parquet / Excel / DB / REST API への出力を補助する

## API クライアントのイメージ

最小限の API クライアントは、次のような形から始められます。

```python
import requests
import pandas as pd


class HaoHaoPipelineClient:
    def __init__(self, base_url, session_id=None, csrf_token=None, api_key=None):
        self.base_url = base_url.rstrip("/")
        self.session = requests.Session()
        self.api_key = api_key
        self.csrf_token = csrf_token

        if session_id:
            self.session.cookies.set("SESSION_ID", session_id)

    def _headers(self):
        headers = {}

        # 将来 API key / PAT 認証を追加した場合の形。現状の browser API は
        # SESSION_ID cookie + X-CSRF-Token が基本です。
        if self.api_key:
            headers["Authorization"] = f"Bearer {self.api_key}"

        if self.csrf_token:
            headers["X-CSRF-Token"] = self.csrf_token

        return headers

    def preview_draft(self, pipeline_public_id, graph, node_id, limit=100):
        res = self.session.post(
            f"{self.base_url}/api/v1/data-pipelines/{pipeline_public_id}/preview",
            json={
                "graph": graph,
                "nodeId": node_id,
                "limit": limit,
            },
            headers=self._headers(),
        )
        res.raise_for_status()

        body = res.json()
        return pd.DataFrame(body["previewRows"]), body

    def create_run(self, version_public_id, idempotency_key):
        res = self.session.post(
            f"{self.base_url}/api/v1/data-pipeline-versions/{version_public_id}/runs",
            headers={
                **self._headers(),
                "Idempotency-Key": idempotency_key,
            },
        )
        res.raise_for_status()
        return res.json()

    def list_runs(self, pipeline_public_id, limit=25):
        res = self.session.get(
            f"{self.base_url}/api/v1/data-pipelines/{pipeline_public_id}/runs",
            params={"limit": limit},
            headers=self._headers(),
        )
        res.raise_for_status()
        return res.json()["items"]
```

Notebook からは、次のように使います。

```python
client = HaoHaoPipelineClient(
    base_url="http://localhost:8080",
    session_id="...",
    csrf_token="..."
)

df, raw = client.preview_draft(
    pipeline_public_id="pipe_xxx",
    graph=graph.to_dict(),
    node_id="quality",
    limit=100,
)

display(df.head())
raw["columns"]
```

## Graph DSL のイメージ

Data Pipeline の graph は、本来は `nodes` と `edges` を持つ JSON です。Notebook で直接この JSON を書くと読みにくく、設定ミスも増えます。

そのため、Python DSL で宣言的に書けるようにします。

```python
graph = (
    Graph()
    .input_dataset("input", dataset_public_id="ds_customer")
    .clean("clean", rules=[
        {"operation": "drop_null_rows", "columns": ["email"]},
        {"operation": "trim", "columns": ["name", "email"]},
    ])
    .canonicalize("canonicalize", columns=["company_name"])
    .normalize("normalize", rules=[
        {"operation": "lowercase", "columns": ["email"]},
        {"operation": "normalize_phone", "columns": ["phone"]},
    ])
    .deduplicate("dedupe", keys=["email"])
    .validate("validate", rules=[
        {"column": "email", "rule": "email"},
        {"column": "amount", "rule": "numeric"},
    ])
    .quality_report("quality")
    .output("output", name="customer_cleaned")
)
```

内部的には、次のような graph JSON に変換します。

```json
{
  "nodes": [
    {
      "id": "input",
      "data": {
        "stepType": "input",
        "config": {
          "datasetPublicId": "ds_customer"
        }
      }
    },
    {
      "id": "clean",
      "data": {
        "stepType": "clean",
        "config": {
          "rules": [
            {
              "operation": "drop_null_rows",
              "columns": ["email"]
            }
          ]
        }
      }
    }
  ],
  "edges": [
    {
      "source": "input",
      "target": "clean"
    }
  ]
}
```

## Python DSL 設計で参考になるライブラリ

HaoHao の Notebook 用 DSL を設計するときは、既に広く使われている Python DSL の書き味を参考にできます。特に重要なのは、**Python らしく読めること**、**実行前に graph / plan として検査できること**、**最終的には HaoHao API に渡せる graph JSON へ確実に変換できること**です。

| ライブラリ | DSL の型 | HaoHao で参考になる点 |
| --- | --- | --- |
| [Prefect](https://docs.prefect.io/v3/concepts/flows) | `@flow` / `@task` decorator | 普通の Python 関数を workflow として扱う書き味。Notebook 利用者にとって読みやすい。 |
| [Dagster](https://docs.dagster.io/) | `@asset` / asset graph | 処理手順ではなく、データ成果物を中心に graph を考える設計。Work table / Gold publication と相性がよい。 |
| [Apache Airflow TaskFlow API](https://airflow.apache.org/docs/apache-airflow/stable/tutorial/taskflow.html) | `@dag` / `@task` decorator | DAG を Python コードで定義し、依存関係を明示する設計。定期実行や外部 orchestration の参考になる。 |
| [Ibis](https://ibis-project.org/reference/expression-tables) | DataFrame / SQL expression DSL | Python で式を組み立て、実行は SQL backend に委譲する設計。HaoHao DSL も graph を組み、実行は server に委譲する。 |
| [Polars LazyFrame](https://docs.pola.rs/api/python/stable/reference/lazyframe/) | lazy expression chain | すぐ実行せず logical plan を作る設計。`preview` 前に graph を inspect / validate しやすい。 |
| [SQLAlchemy Core](https://docs.sqlalchemy.org/en/20/core/expression_api.html) | SQL Expression Language | raw SQL 文字列ではなく構造化 expression を作る設計。HaoHao config も dict の直書きだけにしない方が安全。 |
| [Great Expectations](https://docs.greatexpectations.io/docs/core/define_expectations) | Expectation DSL | 検証ルールを宣言的に書く設計。`validate` / `quality_report` の config 設計で参考になる。 |
| [Pandera](https://pandera.readthedocs.io/en/stable/schema_inference.html) | DataFrame schema DSL | pandas / DataFrame の schema validation。`schema_inference`、`schema_mapping`、`validate` の補助設計で参考になる。 |
| [scikit-learn Pipeline](https://scikit-learn.org/stable/modules/generated/sklearn.pipeline.Pipeline) | named step pipeline | step 名付きで直列処理を組む設計。HaoHao の node ID、stepType、config の対応を説明しやすい。 |

HaoHao で最初に参考にするとよいのは、**Prefect の読みやすさ**、**Ibis / Polars の lazy plan 思想**、**Great Expectations / Pandera の宣言的検証**、**scikit-learn Pipeline の named step** です。

Notebook 用 DSL は、まずは method chain 型に寄せるのが扱いやすいです。

ここでいう method chain 型は、jQuery のようにメソッド呼び出しをつなげて書くスタイルです。

```javascript
$("#customer-table")
    .addClass("active")
    .show()
    .text("loaded")
```

HaoHao の DSL でも見た目は似ています。ただし、jQuery の method chain が DOM 要素へ即時に操作を適用することが多いのに対し、HaoHao の method chain は **その場でデータ処理を実行しません**。各メソッドは Data Pipeline の node と edge を追加し、最終的に API へ渡す graph JSON を組み立てます。

```python
graph = (
    Graph("crm_cleaning")
    .input_dataset("input", dataset_public_id="ds_xxx")
    .clean("clean", rules=[...])
    .normalize("normalize", rules=[...])
    .validate("validate", rules=[...])
    .quality_report("quality")
    .output("output", name="crm_cleaned")
)

validation = client.validate(pipeline_public_id="pipe_xxx", graph=graph)
sample = client.preview(pipeline_public_id="pipe_xxx", graph=graph, node_id="quality", limit=100)
```

この形にすると、Notebook 利用者は上から順に処理を読めます。同時に、SDK 側では `graph.to_dict()` により HaoHao API と同じ graph JSON へ変換できます。

つまり、`clean()` や `normalize()` を呼んだ時点では、データはまだクレンジングされません。内部的には次のような情報を積み上げています。

- `nodes[]` に `stepType=clean` や `stepType=normalize` の node を追加する
- `edges[]` に node 間の接続を追加する
- 各 node の `config` に rules や mappings を保存する
- `validate` / `preview` / `run` API に渡せる graph JSON を生成する

この意味では、HaoHao の method chain DSL は jQuery よりも、Ibis や Polars LazyFrame に近いです。Python 側では処理計画を作り、実行は後で backend に委譲します。

```python
query = (
    table
    .filter(...)
    .select(...)
    .order_by(...)
)
```

HaoHao でも同じように、Notebook 上では graph plan を組み立て、実行は `client.preview(...)` や `client.create_run(...)` で HaoHao API に委譲します。そのため、この DSL は「ローカル実行 DSL」ではなく **graph builder DSL** として設計します。

設計原則は次のとおりです。

- **Python らしく書ける**: Prefect のように、Notebook 利用者が普通の Python として読める形にする。
- **node ID を明示する**: scikit-learn Pipeline の named step のように、`clean`、`validate`、`quality` などの ID を人が追えるようにする。
- **実行前 plan を持つ**: Ibis / Polars のように、実行前に graph を inspect、validate、serialize できるようにする。
- **検証ルールは宣言的にする**: Great Expectations / Pandera のように、品質ルールをレビューしやすい config として表現する。
- **実行は server に任せる**: DSL は graph builder であり、ローカル実行エンジンにはしない。

一方で、最初から decorator DSL に寄せすぎるのは慎重に考えた方がよいです。`@task` や `@node` は気持ちよく書けますが、HaoHao では既存の node config、edge、position、stepType、Graph validation、UI との互換性が重要です。まずは method chain 型 DSL を正本にし、将来的に必要なら decorator 型を薄い別表現として追加するのが安全です。

## Graph DSL の実行モデル

Notebook 用 DSL で組み立てる graph は、一般的には **DAG-based query execution**、**dataflow graph execution**、**logical plan / query plan compilation** に近い設計です。Notebook 上の method chain は処理を即時実行する API ではなく、実行前の logical plan を作る API です。`client.preview(...)` や `client.create_run(...)` が呼ばれた時点で、backend が graph を DAG として解釈し、SQL または中間テーブルを使った実行計画に変換します。

このときの基本単位は「直前のノードの結果 relation を、次のノードが upstream として読む」という関係です。たとえば次のような chain があるとします。

```text
input
  → extract_text
  → transform(sort)
  → detect_language_encoding
  → redact_pii
  → transform(sort)
  → output
```

```mermaid
flowchart LR
    Input["input"] --> Extract["extract_text"]
    Extract --> Sort1["transform(sort)\nnode: sort_1"]
    Sort1 --> Lang["detect_language_encoding"]
    Lang --> Redact["redact_pii"]
    Redact --> Sort2["transform(sort)\nnode: sort_2"]
    Sort2 --> Output["output"]
```

この graph では `transform(sort)` が 2 回登場します。DSL 上は同じ `sort` 操作に見えても、graph としては別々の node ID を持つ 2 つの transform node です。各 node は自身の config を持ち、edge によって前後関係が決まります。

```mermaid
flowchart TB
    Chain["Notebook method chain"] --> Graph["Graph JSON\nnodes[] / edges[]"]
    Graph --> Validate["Graph validation\nDAG / config / reachability"]
    Validate --> Plan["Logical plan\nupstream subgraph"]
    Plan --> Decide{"Contains hybrid node?"}
    Decide -->|No| SQL["SQL-only compiler\nCTE SELECT"]
    Decide -->|Yes| Hybrid["Hybrid executor\nmaterialized steps"]
    SQL --> Preview["Preview rows / Run output"]
    Hybrid --> Preview
```

### 実行経路の全体像

HaoHao の Data Pipeline は、同じ graph でも preview / run、SQL-only / hybrid によって実行方法が変わります。UI で node を選んで preview する場合も、まず選択 node までの upstream subgraph を切り出し、その subgraph に hybrid 対象 node が含まれるかを見ます。

| 操作 | 対象範囲 | 実行方法 | 物理中間テーブル |
| --- | --- | --- | --- |
| SQL-only preview | 選択 node までの upstream subgraph | CTE 付きの 1 本の `SELECT` | 作らない |
| Hybrid preview | 選択 node までの upstream subgraph | node ごとに materialize して最後に `SELECT ... LIMIT` | 作る。`__dp_preview_...` prefix |
| SQL-only run | output node までの graph | output ごとに `CREATE TABLE ... AS <compiled SELECT>` | 基本的に作らない。stage table は作る |
| Hybrid run | output node までの graph | node ごとに materialize し、stage table 経由で output table へ promote | 作る。`__dp_node_...` prefix |

ここでいう SQL-only は、Dataset / Work table を読み、`clean`、`normalize`、`transform`、`join`、`validate`、`output` などを SQL に compile できる経路です。Drive file input、`extract_text`、JSON / Excel 展開、LLM 抽出、`detect_language_encoding`、`redact_pii`、review / quarantine 系など、SQL だけで完結しにくい node を含む場合は hybrid 経路になります。

```mermaid
flowchart LR
    subgraph sqlonly["SQL-only preview"]
        A1["Selected upstream graph"] --> A2["Compile each node as CTE"]
        A2 --> A3["One SELECT ... LIMIT 100"]
        A3 --> A4["No intermediate table\nNo cache entry"]
    end

    subgraph hybrid["Hybrid preview"]
        B1["Selected upstream graph"] --> B2["Execute nodes in dependency order"]
        B2 --> B3["Materialize preview tables\n__dp_preview_..."]
        B3 --> B4["SELECT selected node table\nLIMIT 100"]
        B4 --> B5["Cache entry tracks tables\n30 min TTL"]
    end
```

「graph の順番で実行されているように見える」という感覚は、どちらの経路にもあります。ただし SQL-only preview では見た目が順番に見えるだけで、DB に渡るのは 1 本の SQL です。一方で hybrid 経路では、backend が実際に node ごとの table を作り、後段 node がその table を upstream として読みます。

### SQL-only preview の場合

SQL だけで表現できる graph の preview では、backend は graph をトポロジカル順にたどり、各 node を CTE（Common Table Expression）として組み立てます。CTE は `WITH ... AS (...)` で名前付きの中間 query を表す SQL の一般的な機能で、ClickHouse に限らず PostgreSQL、MySQL 8+、DuckDB、BigQuery などでも同じ考え方で使えます。

CTE は、SQL 文の中だけで使える名前付きサブクエリです。たとえば `WITH active_customers AS (...) SELECT * FROM active_customers` と書いた場合、`active_customers` という物理テーブルが DB に作られるわけではありません。`active_customers` はその 1 本の SQL の中でだけ参照できる名前です。SQL 文の実行が終わると、その名前は使えなくなります。

たとえば、普通の SQL は次のように書けます。

```sql
SELECT id, name
FROM customers
WHERE status = 'active';
```

この query に `active_customers` という名前を付けて、後段の `SELECT` から参照できるようにしたものが CTE です。

```sql
WITH active_customers AS (
  SELECT id, name
  FROM customers
  WHERE status = 'active'
)
SELECT *
FROM active_customers;
```

ここで重要なのは、`active_customers` という本物の table が DB に作成されるわけではないことです。`CREATE TABLE active_customers ...` を実行していないため、次の SQL を別途実行しても `active_customers` は通常参照できません。

```sql
SELECT *
FROM active_customers;
```

これは多くの DB では「そのような table は存在しない」というエラーになります。CTE の名前は、あくまでその `WITH ... SELECT ...` の 1 文の中だけで有効です。

複数段階の処理も CTE で書けます。次の SQL は、`orders` から paid order だけを選び、顧客別に集計し、最後に合計金額順に並べる例です。

```sql
WITH
paid_orders AS (
  SELECT customer_id, amount, paid_at
  FROM orders
  WHERE status = 'paid'
),
customer_totals AS (
  SELECT
    customer_id,
    count(*) AS order_count,
    sum(amount) AS total_amount,
    max(paid_at) AS last_paid_at
  FROM paid_orders
  GROUP BY customer_id
),
ranked_customers AS (
  SELECT *
  FROM customer_totals
  ORDER BY total_amount DESC
)
SELECT *
FROM ranked_customers
LIMIT 100;
```

この SQL には `paid_orders`、`customer_totals`、`ranked_customers` という 3 つの名前が出てきますが、どれも CTE 名です。物理的な table として永続保存されるわけではありません。Data Pipeline で graph node を SQL に変換するときは、この CTE 名を node の途中結果名として使えます。

この点が、hybrid execution の中間テーブルと大きく違います。CTE は処理計画の中の名前であり、backend が `CREATE TABLE` を実行して保存するものではありません。中間テーブルは DB 上に実体として作られる table ですが、CTE は optimizer が inline 化したり、DB 内部で一時的に評価したりする logical query fragment です。

実装上の SQL-only preview は、概念的には次の順で進みます。

1. UI / API から `node_id` と graph を受け取る
2. `node_id` までに必要な upstream node だけを subgraph として切り出す
3. subgraph が hybrid 対象を含まないことを確認する
4. topological order に沿って各 node を CTE として compile する
5. 最後に `SELECT * FROM <selected node CTE> LIMIT <preview limit>` を付ける
6. ClickHouse に 1 本の query として投げ、返ってきた rows を preview rows として返す

この経路では `CREATE TABLE`、`DROP TABLE`、preview cache entry の作成は行いません。DB engine が query 実行中に内部メモリや一時 spill を使うことはありますが、それは HaoHao が管理する中間テーブルではなく、ユーザーや backend が後で参照する object でもありません。

概念的には次のような SQL になります。

```sql
WITH
step_input AS (
  SELECT *
  FROM source_table
),
step_sort_1 AS (
  SELECT *
  FROM step_input
  ORDER BY created_at DESC
),
step_filter AS (
  SELECT *
  FROM step_sort_1
  WHERE status = 'active'
),
step_sort_2 AS (
  SELECT *
  FROM step_filter
  ORDER BY name ASC
)
SELECT *
FROM step_sort_2
LIMIT 100;
```

上の SQL は、次の graph に対応する単純化した形です。

```text
input
  → transform(sort: created_at DESC)
  → transform(filter: status = 'active')
  → transform(sort: name ASC)
```

`sort` が 2 回ある場合でも、SQL-only preview では `step_sort_1` と `step_sort_2` のように別々の CTE 名へ compile できます。2 回の sort が別々の SQL 文として発行されるという意味ではなく、1 本の SQL の中に 2 つの CTE がある、という意味です。

preview で途中 node を選択した場合は、最後の `SELECT` が変わります。たとえば 1 回目の sort node を preview するなら、後続の filter や 2 回目の sort は不要なので、概念的には次のようになります。

```sql
WITH
step_input AS (
  SELECT *
  FROM source_table
),
step_sort_1 AS (
  SELECT *
  FROM step_input
  ORDER BY created_at DESC
)
SELECT *
FROM step_sort_1
LIMIT 100;
```

一方で 2 回目の sort node を preview するなら、そこに到達するまでの upstream は必要なので、`step_input`、`step_sort_1`、`step_filter`、`step_sort_2` までを含む SQL になります。このため UI では「前の node の結果から順番に SELECT している」ように見えますが、SQL-only preview では backend が upstream subgraph を CTE chain にまとめ、最後に選択 node の CTE を `SELECT` しています。

CTE を使わずに同じことを書くなら、subquery を深く nest する必要があります。

```sql
SELECT *
FROM (
  SELECT *
  FROM (
    SELECT *
    FROM (
      SELECT *
      FROM source_table
    ) AS step_input
    ORDER BY created_at DESC
  ) AS step_sort_1
  WHERE status = 'active'
) AS step_filter
ORDER BY name ASC
LIMIT 100;
```

この書き方でも近い処理は表現できますが、node ごとの名前が見えにくく、debug や SQL 生成結果の確認が難しくなります。CTE は graph node を SQL に落とすときに、段階ごとの名前を保ったまま 1 本の query として表現できるため扱いやすいです。

この形を見ると、graph の順番どおりに SQL が実行されているように見えます。しかし CTE 版では、DB に渡る SQL は基本的に 1 本です。実際の評価順、CTE の inline 化、不要処理の削除、join や filter の並び替えなどは DB optimizer が決めます。そのため、CTE は「node ごとの処理計画を読みやすく名前付けしたもの」であり、「必ず node ごとに別 query が順番に発行される」という意味ではありません。

### Hybrid execution の場合

`extract_text`、`detect_language_encoding`、`redact_pii`、LLM 抽出、OCR、外部 API 呼び出しなど、SQL だけで表現しにくい node を含む graph では hybrid execution を使います。この場合、backend は graph の依存順に node を処理し、必要に応じて node ごとの結果を中間テーブルとして materialize します。

ここでいう **materialize** は、計算結果を一度実体として保存するという一般的な DB / data engineering 用語です。ClickHouse 固有の概念ではありません。たとえば `WITH step AS (...)` は論理的な中間 query として optimizer に inline 化されることがありますが、次のように一時テーブルや通常テーブルを作れば結果は実体化されます。

```sql
CREATE TEMP TABLE step AS
SELECT *
FROM orders
WHERE status = 'paid';

SELECT *
FROM step;
```

`materialize` は「計算式や query のまま扱う」のではなく、「その時点の結果を table などに固定して保存する」という意味です。普通の言葉としては「実体化する」に近く、DB では materialized view、materialized CTE、temporary table、staging table などの文脈で使われます。

CTE と materialized table の違いを並べると次のようになります。

```sql
-- CTE: step_paid_orders はこの SQL 文の中だけの名前
WITH step_paid_orders AS (
  SELECT *
  FROM orders
  WHERE status = 'paid'
)
SELECT *
FROM step_paid_orders;
```

```sql
-- materialized table: step_paid_orders という table を実際に作る
CREATE TABLE step_paid_orders AS
SELECT *
FROM orders
WHERE status = 'paid';

-- 別の SQL 文からも読める
SELECT *
FROM step_paid_orders;

-- 不要になったら明示的に消す
DROP TABLE step_paid_orders;
```

前者は 1 本の SQL の中の名前で、後者は DB 上の object です。HaoHao の hybrid preview で作られる中間テーブルは後者に近く、preview cache が table 名と有効期限を覚え、期限切れ後に `DROP TABLE` します。

HaoHao の hybrid execution では、SQL で表せる transform node も、前段の materialized table を upstream として読み、次の materialized table を作る形になります。概念的には次のような流れです。

```sql
CREATE TABLE __dp_preview_abc_step_sort_1 AS
SELECT *
FROM __dp_preview_abc_step_extract_text
ORDER BY created_at DESC;

CREATE TABLE __dp_preview_abc_step_detect_language AS
SELECT ...
FROM __dp_preview_abc_step_sort_1;

CREATE TABLE __dp_preview_abc_step_redact_pii AS
SELECT ...
FROM __dp_preview_abc_step_detect_language;

CREATE TABLE __dp_preview_abc_step_sort_2 AS
SELECT *
FROM __dp_preview_abc_step_redact_pii
ORDER BY name ASC;

SELECT *
FROM __dp_preview_abc_step_sort_2
LIMIT 100;
```

この場合は、SQL-only preview よりも「graph の順番で node ごとの処理が走る」という理解に近くなります。中間結果を保存するため、debug、preview cache、監査、重い処理の再利用には向いています。一方で、テーブル作成と削除、保存領域、optimizer による全体最適化の制約というコストがあります。

### 中間テーブルとは何か

中間テーブルは、SQL 標準や ClickHouse 固有の特別なオブジェクト名ではなく、**pipeline の途中結果を保持するための役割名**です。DB から見ると普通の物理テーブル、一時テーブル、managed table のどれかとして作られます。違いはテーブル種別そのものではなく、誰に公開するか、どのタイミングで消すか、最終成果物として扱うかどうかです。

HaoHao の hybrid execution でいう中間テーブルは、backend が node 間の受け渡し用に ClickHouse 上へ作る物理テーブルです。たとえば `step_redact_pii` は DB 上では通常の table と同じように `SELECT` できますが、利用者が直接読む正式な output table ではありません。次の node が upstream として読むため、または preview cache、debug、監査用 metadata を取るために使われます。

関連する用語は次のように分けて考えます。

| 用語 | 意味 | 実体化されるか | 主な用途 |
| --- | --- | --- | --- |
| CTE | `WITH step AS (...)` の名前付き query | DB optimizer 次第 | 1 本の SQL 内で logical plan を読みやすくする |
| 中間テーブル | pipeline 途中結果を保存する table | される | node 間の受け渡し、debug、cache、監査 |
| temporary table | DB の一時 table 機能 | される | session / transaction / job 単位の一時保存 |
| staging table | 最終 table に昇格する前の置き場 | される | replace / append / merge 前の安全な準備 |
| output table / work table | 利用者が読む正式な成果物 | される | Notebook 分析、export、BI、後続 pipeline |

したがって「中間テーブルは普通のテーブルと違うのか」という問いには、**DB オブジェクトとしては普通のテーブルであることが多く、pipeline の途中用途で使うから中間テーブルと呼ぶ**、という答えになります。HaoHao では、最終成果物は output table / managed work table として登録し、中間テーブルは backend 内部の実行単位に紐づけて作成・再利用・削除される対象として扱います。

### Hybrid preview cache と削除タイミング

UI から hybrid 対象を含む node を preview すると、選択 node までの中間テーブルが tenant work database に作られます。preview 用の table prefix は `__dp_preview_...` です。

現状の preview cache は ClickHouse table 側の TTL ではなく、Go backend の in-memory cache です。cache entry は「実データそのもの」ではなく、preview で作った table の場所と metadata を覚える管理レコードです。

```text
preview cache entry
  key: tenant / user / graph / source file fingerprint
  expiresAt: now + 30 minutes
  nodes:
    input:
      table: __dp_preview_xxx_step_input
      columns: [...]
      rowCount: 100
      metadata: {...}
    redact_pii:
      table: __dp_preview_xxx_step_redact_pii
      columns: [...]
      rowCount: 100
      metadata: {...}
```

削除タイミングは次のようになります。

1. hybrid preview 実行時に `__dp_preview_...` table 群を作る
2. cache entry に table 名、columns、row count、metadata、`expiresAt` を保存する
3. 同じ tenant / user / graph / source file fingerprint の preview なら table を再利用する
4. 再利用時は `expiresAt` をさらに 30 分先へ延長する
5. 期限切れ後、次の hybrid preview 開始時に expired entry を見つける
6. backend が `DROP TABLE IF EXISTS ...` を実行して対応 table を削除する

つまり、TTL は ClickHouse table 自体に設定されているわけではありません。backend が 30 分キャッシュとして table 名を覚えておき、期限切れ後の掃除処理で best effort に `DROP TABLE` します。そのため、TTL が切れた瞬間に table が自動で消えるとは限りません。次の hybrid preview が走るまで残ることがあります。

また、cache は in-memory なので、backend process が再起動すると cache entry は失われます。この場合、ClickHouse 側の `__dp_preview_...` table は残る可能性があります。運用上は tenant work database で `__dp_preview_%` prefix を確認すれば、残存した preview 中間テーブルを探せます。

### `sort` が複数ある場合の考え方

`transform(sort)` が 2 回ある場合、graph 上は 2 つの sort node です。ただし、どちらの sort が最終的に意味を持つかは後続 node と実行モードによって変わります。

- SQL-only preview では、それぞれの sort は CTE 内の `ORDER BY` として表現されます。
- Hybrid execution では、それぞれの sort は upstream table から `ORDER BY` 付きで次の中間テーブルを作る処理になります。
- SQL-only run では、正式 output table 作成時の中間 `transform(sort)` は原則として省略されます。Run materialization では最終 table の ordering を `output.orderBy` に寄せるためです。
- Hybrid run では、node ごとの materialize 経路で `transform(sort)` が中間 table 作成 query に入ることがあります。ただし最終 output table の物理的な ordering はやはり `output.orderBy` が基準です。
- Run の最終出力順を安定させたい場合は、途中の `transform(sort)` ではなく `output.orderBy` を使うのが基本です。
- CTE 内や中間 node の `ORDER BY` は、後段の node が再度並び替えたり、DB が実行計画を変えたりすると、最終出力の順序保証にはなりません。

特に、`detect_language_encoding` や `redact_pii` のような行単位処理を挟む場合、前段の sort は後段の処理結果そのものに影響しないことが多いです。人間が preview で確認しやすくするための sort なのか、最終 output table の物理的な ordering を決めたいのかを分けて考えるべきです。

たとえば会話中の例をより具体化すると、次のような graph です。

```mermaid
flowchart LR
    I["input"] --> E["extract_text"]
    E --> S1["sort_1\nuploaded_at DESC"]
    S1 --> L["detect_language_encoding"]
    L --> R["redact_pii"]
    R --> S2["sort_2\ncustomer_name ASC"]
    S2 --> O["output"]
```

```text
input
  → extract_text
  → transform(sort: uploaded_at DESC)
  → detect_language_encoding
  → redact_pii
  → transform(sort: customer_name ASC)
  → output
```

SQL-only で表せる node だけなら、2 つの sort は 1 本の SQL 内に次のように入ります。

```sql
WITH
step_input AS (
  SELECT *
  FROM dataset_raw_table
),
step_sort_uploaded AS (
  SELECT *
  FROM step_input
  ORDER BY uploaded_at DESC
),
step_language AS (
  SELECT
    *,
    'ja' AS detected_language,
    'utf-8' AS detected_encoding
  FROM step_sort_uploaded
),
step_redact AS (
  SELECT
    *,
    replaceRegexpAll(email, '[^@]+@', '***@') AS email_redacted
  FROM step_language
),
step_sort_customer AS (
  SELECT *
  FROM step_redact
  ORDER BY customer_name ASC
)
SELECT *
FROM step_sort_customer
LIMIT 100;
```

ただし、実際の `extract_text`、`detect_language_encoding`、`redact_pii` が SQL だけで表せない実装なら hybrid 経路になります。その場合は、1 本の SQL ではなく、backend が node ごとに結果 table を作りながら進めます。

```sql
-- extract_text の結果を backend が作る
CREATE TABLE __dp_preview_abc_extract_text AS
SELECT
  file_id,
  extracted_text,
  uploaded_at,
  customer_name,
  email
FROM ...;

-- 1 回目の sort
CREATE TABLE __dp_preview_abc_sort_uploaded AS
SELECT *
FROM __dp_preview_abc_extract_text
ORDER BY uploaded_at DESC;

-- detect_language_encoding の結果
CREATE TABLE __dp_preview_abc_language AS
SELECT
  *,
  detected_language,
  detected_encoding
FROM ...;

-- redact_pii の結果
CREATE TABLE __dp_preview_abc_redact AS
SELECT
  *,
  email_redacted,
  pii_detected,
  pii_types_json
FROM ...;

-- 2 回目の sort
CREATE TABLE __dp_preview_abc_sort_customer AS
SELECT *
FROM __dp_preview_abc_redact
ORDER BY customer_name ASC;

-- UI preview は選択 node の table から読む
SELECT *
FROM __dp_preview_abc_sort_customer
LIMIT 100;
```

このように、同じ graph でも SQL-only なら「CTE の 1 本 SQL」、hybrid なら「node ごとの materialized table 作成 + 最後の SELECT」という実行形になります。

### CSV Dataset と可変スキーマの表現

Drive にアップロードされた CSV は、ファイルごとに行数、列数、列名、内容が違います。HaoHao では、すべての CSV を 1 つの巨大な共通 table や JSON 列に押し込むのではなく、**CSV ごとに Dataset の raw table schema を作る**形で表現します。

Dataset import の基本的な流れは次のとおりです。

1. Drive file を `dataset_source` として登録する
2. CSV の 1 行目を header として読む
3. header を ClickHouse identifier として安全な列名へ sanitize する
4. `dataset_columns` metadata に元の header 名、sanitize 後の列名、ordinal、型を保存する
5. tenant raw database に、その CSV 専用の ClickHouse table を作る
6. 2 行目以降を row として insert する

現状の CSV import では、CSV 内の値は原則として文字列として取り込みます。内部列として `__row_number UInt64` を追加し、ユーザー列は `Nullable(String)` で作ります。

たとえば、次の CSV があるとします。

```csv
name,email,age
Alice,a@example.com,30
Bob,b@example.com,42
```

この Dataset の raw table は概念的には次のようになります。

```sql
CREATE TABLE hh_t_1_raw.dataset_a (
  `__row_number` UInt64,
  `name` Nullable(String),
  `email` Nullable(String),
  `age` Nullable(String)
) ENGINE = MergeTree
ORDER BY `__row_number`;
```

別の CSV が次のような内容なら、同じ schema に合わせるのではなく、別 Dataset / 別 raw table として別の列構成になります。

```csv
sku,price,currency,stock
A001,1200,JPY,5
B002,980,JPY,12
```

```sql
CREATE TABLE hh_t_1_raw.dataset_b (
  `__row_number` UInt64,
  `sku` Nullable(String),
  `price` Nullable(String),
  `currency` Nullable(String),
  `stock` Nullable(String)
) ENGINE = MergeTree
ORDER BY `__row_number`;
```

行数の違いは table の row count の違いとして表現します。列数や列名の違いは、Dataset ごとの table schema と `dataset_columns` metadata の違いとして表現します。CSV の途中行で header と列数が合わない場合、その行に合わせて schema を増減させるのではなく、invalid row として import job の error sample / invalid row count に記録します。

Pipeline の `input` node は、選択された Dataset の `raw_database.raw_table` と `dataset_columns` を解決して、graph 内の最初の列集合を作ります。つまり Notebook DSL や Flow Builder 上で見えている列候補は、CSV ファイルを毎回直接読んで推測しているのではなく、import 済み Dataset metadata と ClickHouse table schema から来ます。

中間テーブルと最終 output table も、同じように「その時点の node 出力列」で schema が決まります。

| Node / 処理 | 列集合の扱い |
| --- | --- |
| `input(dataset)` | Dataset の列一覧を upstream columns にする |
| `transform(select_columns)` | 指定列だけを残す |
| `transform(drop_columns)` | 指定列を除く |
| `transform(rename_columns)` | 列名を変更する |
| `redact_pii` | 上流列に加えて `*_redacted`、`pii_detected`、`pii_types_json` などを追加する |
| `detect_language_encoding` | 上流列に加えて `language`、`encoding`、normalized text 系の列を追加する |
| `output` | `columns` 未指定なら上流列をそのまま、指定時は列選択、rename、型変換を行う |

したがって、CSV 由来の Dataset は import 直後はほぼ文字列 table ですが、最終 `output` では必要に応じて `int64`、`float64`、`bool`、`date`、`datetime` などへ cast できます。たとえば `age` や `price` は raw table では `Nullable(String)` ですが、output node の typed columns で `toInt64OrNull(...)` や `toFloat64OrNull(...)` に変換して、最終 Work table の列型を変えられます。

この設計により、CSV ごとの可変 schema を許容しつつ、Pipeline graph 内では各 node が「現在の列集合」を明示的に受け渡します。固定の共通 schema を強制しない代わりに、列名の sanitize、metadata 保存、node ごとの output schema 推論、最終 output の型指定で整合性を取ります。

たとえば CSV raw table では `age` が文字列でも、output node で型を決めると、最終 table 作成 SQL は概念的には次のようになります。

```sql
CREATE TABLE hh_t_1_work.customer_output
ENGINE = MergeTree
ORDER BY `customer_name`
AS
SELECT
  `__row_number` AS source_row_number,
  `name` AS customer_name,
  `email` AS email,
  toInt64OrNull(`age`) AS age
FROM hh_t_1_raw.dataset_a;
```

別の CSV から作る output は、列も型も別の table として作れます。

```sql
CREATE TABLE hh_t_1_work.inventory_output
ENGINE = MergeTree
ORDER BY `sku`
AS
SELECT
  `sku`,
  toFloat64OrNull(`price`) AS price,
  `currency`,
  toInt64OrNull(`stock`) AS stock
FROM hh_t_1_raw.dataset_b;
```

つまり、中間テーブルや最終テーブルは「全 CSV 共通の万能 schema」ではありません。入力 Dataset と graph node の結果列に応じて、その pipeline 実行時点の schema を持つ table として作られます。

### PostgreSQL / SQLite など他 DB での扱い

Graph node を CTE chain に compile する設計は、ClickHouse 以外の DB でも一般的に可能です。PostgreSQL でも `WITH` を使えば同じように node ごとの logical plan を表現できます。

```sql
WITH
step_input AS (
  SELECT *
  FROM source_table
),
step_clean AS (
  SELECT *
  FROM step_input
  WHERE email IS NOT NULL
),
step_output AS (
  SELECT id, email
  FROM step_clean
)
SELECT *
FROM step_output;
```

PostgreSQL で中間結果を実体化したいなら、temporary table や `CREATE TABLE AS SELECT` を使えます。

```sql
CREATE TEMP TABLE step_clean AS
SELECT *
FROM source_table
WHERE email IS NOT NULL;

CREATE TEMP TABLE step_output AS
SELECT id, email
FROM step_clean;

SELECT *
FROM step_output
LIMIT 100;
```

SQLite でも CTE は使えます。

```sql
WITH
step_input AS (
  SELECT *
  FROM source_table
),
step_clean AS (
  SELECT *
  FROM step_input
  WHERE email IS NOT NULL
),
step_output AS (
  SELECT id, email
  FROM step_clean
)
SELECT *
FROM step_output
LIMIT 100;
```

SQLite で中間 table を作る場合も、概念的には同じです。

```sql
CREATE TEMP TABLE step_clean AS
SELECT *
FROM source_table
WHERE email IS NOT NULL;

CREATE TEMP TABLE step_output AS
SELECT id, email
FROM step_clean;
```

ただし、DB ごとに CTE の最適化挙動は異なります。PostgreSQL では `WITH ... AS MATERIALIZED` や `WITH ... AS NOT MATERIALIZED` のように CTE の materialization 方針を指定できる場合があります。中間結果を確実に保存したい場合は、CTE だけに頼らず、一時テーブル、managed work table、`CREATE TABLE AS SELECT` などを使う設計にします。

SQLite でも、同じ発想は小〜中規模のローカル実行やテスト runtime として成立します。SQLite には CTE、`CREATE TABLE AS SELECT`、temporary table、`JOIN`、`GROUP BY`、window function があるため、graph を CTE chain や中間テーブル列に変換できます。ただし、同時書き込み、大規模 scan / aggregation、query ごとの詳細な実行統計、tenant 分離、resource limit などは ClickHouse や PostgreSQL と同じ前提では扱えません。

HaoHao の設計では、Notebook DSL は DB 固有の実行手順を直接書かせるものではありません。利用者は graph を logical plan として組み立て、backend が node 種別、preview / run、SQL-only / hybrid、output 設定に応じて、CTE SQL または materialized step execution に compile します。この考え方自体は DB 非依存にできます。

一方で、現状の HaoHao 実装は ClickHouse runtime を前提にしています。これは Data Pipeline の概念が ClickHouse でしか実現できないという意味ではなく、現在の compiler / executor / Dataset storage が ClickHouse 方言と運用モデルに合わせて実装されているという意味です。

ClickHouse に寄せている主な理由は、PostgreSQL の業務 DB と分析実行層を分けるためです。PostgreSQL は tenant、認可、metadata、run 履歴、Drive 情報などの transactional source of truth を担当します。ClickHouse は Dataset / Work table / Pipeline preview / Run の大きめの scan、join、集計、output 作成を担当します。大きな CSV や長い pipeline run を PostgreSQL に載せると、通常のアプリ操作や metadata 更新と負荷がぶつかりやすくなります。

現実装で使っている ClickHouse 固有または ClickHouse 寄りの要素には、次のようなものがあります。

- `CREATE TABLE ... ENGINE = MergeTree ORDER BY ... AS SELECT ...`
- `ORDER BY tuple()` による中間テーブル / stage table の作成
- `multiIf`、`toString`、`toInt64OrNull`、`toFloat64OrNull`、`parseDateTimeBestEffortOrNull`、`lowerUTF8`
- `countIf`、`uniqExact`、`arrayStringConcat`、`arrayFilter`、`cityHash64`
- ClickHouse の `ANY` / `ALL` join strictness
- `system.query_log` と query id による `read_rows`、`read_bytes`、`query_duration_ms` の収集
- clickhouse-go の query settings、memory limit、external sort spill 設定
- tenant ごとの raw / work database、native batch insert、Parquet export / import 周辺の実装

そのため、PostgreSQL runtime や SQLite runtime を追加する場合は、graph DSL や DAG 実行モデルを捨てる必要はありませんが、SQL dialect、型変換、table lifecycle、query stats、resource limit、import / export を runtime ごとに実装し直す必要があります。

| Runtime | 実現可能な範囲 | 向いている用途 | 注意点 |
| --- | --- | --- | --- |
| ClickHouse | 現行 runtime。CTE、materialized step、managed work table を実装済み | 大きめの Dataset、分析 query、pipeline preview / run | SQL 方言と table engine が ClickHouse 前提 |
| PostgreSQL | CTE、temporary table、`CREATE TABLE AS SELECT` で実装可能 | transactional DB と近い小〜中規模 pipeline、metadata と一体化した処理 | 業務DB負荷との分離、SQL dialect、resource limit、query stats を要設計 |
| SQLite | CTE、temporary table、`CREATE TABLE AS SELECT` で実装可能 | ローカル Notebook、テスト、軽量サンプル runtime | 同時実行、大規模処理、tenant 分離、詳細 stats には不向き |

つまり、ClickHouse は Data Pipeline graph 実行の必須条件ではありません。現在は、分析実行層としての性能、業務 DB との負荷分離、既存 Dataset / Work table 基盤との整合性から ClickHouse runtime を採用している、という位置づけです。

### In-memory SQL runtime という選択肢

永続性が不要で、SQL 文を使って graph preview やテストをしたいだけなら、in-memory SQL database も選択肢になります。代表的には DuckDB の `:memory:` 接続、SQLite の `:memory:` 接続、Java 系なら H2 / HSQLDB、ClickHouse 内なら Memory engine があります。

この話で重要なのは、**SQL が使えること**と**永続化すること**は別の要件だという点です。SQL-only preview は、入力データを一時的に読み込み、CTE chain を 1 本の query として実行し、結果 rows を返せれば成立します。その結果を後で参照する必要がなければ、DB file や永続 table は必須ではありません。

DuckDB の in-memory 接続なら、概念的には次のように使えます。

```python
import duckdb

con = duckdb.connect(":memory:")

con.execute("""
CREATE TABLE input_csv AS
SELECT *
FROM read_csv_auto('customers.csv')
""")

rows = con.execute("""
WITH
step_input AS (
  SELECT *
  FROM input_csv
),
step_clean AS (
  SELECT *
  FROM step_input
  WHERE email IS NOT NULL
),
step_output AS (
  SELECT
    name,
    email,
    try_cast(age AS BIGINT) AS age
  FROM step_clean
)
SELECT *
FROM step_output
LIMIT 100
""").fetchall()
```

この例では、`input_csv` table も `step_input` / `step_clean` / `step_output` の CTE も process 内の一時的な実行文脈で使われます。connection を閉じれば in-memory database の内容は失われます。preview 目的ならそれで十分なことがあります。

SQLite の in-memory 接続でも、CTE や temporary table を使えます。

```python
import sqlite3

con = sqlite3.connect(":memory:")

con.execute("""
CREATE TABLE input_csv (
  name TEXT,
  email TEXT,
  age TEXT
)
""")

con.executemany(
    "INSERT INTO input_csv (name, email, age) VALUES (?, ?, ?)",
    [
        ("Alice", "a@example.com", "30"),
        ("Bob", None, "42"),
    ],
)

rows = con.execute("""
WITH
step_input AS (
  SELECT *
  FROM input_csv
),
step_clean AS (
  SELECT *
  FROM step_input
  WHERE email IS NOT NULL
),
step_output AS (
  SELECT
    name,
    email,
    CAST(age AS INTEGER) AS age
  FROM step_clean
)
SELECT *
FROM step_output
LIMIT 100
""").fetchall()
```

SQLite は軽量で組み込みや unit test に向いています。一方で、CSV / Parquet の直接読み込み、分析 SQL、列指向 scan、大きめの集計を考えると DuckDB の方が Data Pipeline preview には近いです。DuckDB は「ローカル分析用の in-process SQL engine」として使いやすく、永続化しない `:memory:` 実行にも向いています。

Hybrid execution に近い動きを in-memory DB で表すこともできます。CTE ではなく temporary table を作れば、node ごとの materialize を process 内だけで再現できます。

```sql
CREATE TEMP TABLE step_input AS
SELECT *
FROM input_csv;

CREATE TEMP TABLE step_clean AS
SELECT *
FROM step_input
WHERE email IS NOT NULL;

CREATE TEMP TABLE step_output AS
SELECT
  name,
  email,
  CAST(age AS INTEGER) AS age
FROM step_clean;

SELECT *
FROM step_output
LIMIT 100;
```

この場合の `step_input`、`step_clean`、`step_output` は物理的には temporary table ですが、永続 table ではありません。connection / session / process の寿命に従って消えます。HaoHao の hybrid preview cache のように 30 分 TTL で再利用する設計とは異なり、in-memory runtime では「process が持っている間だけ使う」設計になりやすいです。

ClickHouse にも Memory engine はあります。

```sql
CREATE TABLE preview_step_clean
ENGINE = Memory
AS
SELECT *
FROM source_table
WHERE email IS NOT NULL;
```

ただしこれは「ClickHouse server 上に Memory engine の table を作る」という意味であり、DuckDB や SQLite のようにアプリ process 内だけで完結する embedded in-memory DB とは運用感が違います。ClickHouse server の lifecycle、tenant database、query settings、権限、cleanup を考える必要があります。

| In-memory 候補 | SQL / CTE | CSV / 分析処理 | 向いている用途 | 注意点 |
| --- | --- | --- | --- | --- |
| DuckDB `:memory:` | 強い | 強い。CSV / Parquet を直接扱いやすい | Notebook preview、ローカル分析、テスト runtime | ClickHouse 方言とは違うため runtime adapter が必要 |
| SQLite `:memory:` | 基本的な SQL / CTE は可能 | CSV はアプリ側 import が基本 | unit test、軽量な local preview | 型、分析関数、大規模処理は限定的 |
| H2 / HSQLDB | Java 系で使いやすい | Java app のテスト向き | JVM backend の test DB | HaoHao の Go / ClickHouse runtime とは距離がある |
| ClickHouse Memory engine | ClickHouse SQL と同じ文脈で使える | ClickHouse server の機能を利用 | ClickHouse 内の短命 table | server 運用前提。embedded in-memory DB ではない |

したがって、永続性不要の SQL-only preview や SDK / Notebook の概念実証だけなら、DuckDB in-memory が有力です。SQLite in-memory でも成立しますが、CSV 中心・分析 SQL 中心なら DuckDB の方が自然です。一方、本番の HaoHao runtime としては、preview cache、tenant 分離、run 履歴、query stats、output table 管理、Drive / Dataset import との統合が必要になるため、単に in-memory DB に置き換えればよいわけではありません。

### 巨大入力に対する preview window

`input_sample` が実際には 1 億件の full table を指している場合、CTE の最後に `LIMIT 100` を付けても preview は軽くなるとは限りません。`LIMIT 100` は返却件数の制限であり、読み取り件数の上限ではありません。特に `sort`、`join`、`deduplicate`、`aggregate`、複雑な filter があると、engine は 100 件を決めるために多くの行を読む可能性があります。

そのため、HaoHao の preview では `input_sample` を「全量 dataset」ではなく「preview 用に先に切った小さい入力」として扱います。

```text
full dataset / raw file
  ↓
source_row / key_anchor / error location で preview window を選ぶ
  ↓
input_sample として DuckDB :memory: や temporary table に読み込む
  ↓
CTE chain を実行する
  ↓
最後に LIMIT 100 で UI に返す
```

たとえば元 CSV の 120523 行目から問題があると分かっている場合、まず入力側で `__row_number` を使って window を切ります。

```sql
WITH
step_input AS (
  SELECT *
  FROM input_rows
  WHERE __row_number >= 120523
  ORDER BY __row_number
  LIMIT 1000
),
step_clean AS (
  SELECT *
  FROM step_input
  WHERE email IS NOT NULL
),
step_output AS (
  SELECT
    __row_number,
    name,
    lower(email) AS email
  FROM step_clean
)
SELECT *
FROM step_output
ORDER BY __row_number
LIMIT 100;
```

この方式は、ユーザーの直感に近い「最初に指定位置から 100 件、または少し多めに 1000 件取ってから pipeline を試す」preview です。条件を変えるたびに 1 億件へ query するのではなく、同じ小さい window に対して SQL を再生成して実行します。

ただし、これは **source row preview** です。意味は「元ファイルの 120523 行目から取った入力 window を処理した結果」であり、「変換後の結果セットの 120523 件目から 100 件」ではありません。

```sql
-- source row preview: 元ファイルの行番号で先に切る
WITH step_input AS (
  SELECT *
  FROM input_rows
  WHERE __row_number >= 120523
  ORDER BY __row_number
  LIMIT 1000
)
SELECT *
FROM step_input
LIMIT 100;
```

```sql
-- output offset preview: 変換後の結果セットを paging する
WITH step_clean AS (
  SELECT *
  FROM input_rows
  WHERE email IS NOT NULL
),
step_sorted AS (
  SELECT *
  FROM step_clean
  ORDER BY created_at DESC
)
SELECT *
FROM step_sorted
OFFSET 120522
LIMIT 100;
```

`output offset preview` は、filter や sort 後の「現在 node の 120523 件目」を見たいときに必要です。しかし、この場合は変換後の順序や件数を確定する必要があるため、source row preview より重くなりやすいです。必要なら、前段結果を materialize して cache する、BigQuery で実行する、または keyset pagination に寄せる設計を選びます。

preview window は最終表示件数の 100 件と同じである必要はありません。途中の filter で行が減ることを考えると、入力 window は 100 件より大きく、たとえば 1000 件程度を読み、最後の UI 表示だけ `LIMIT 100` にする方が扱いやすいです。

### WITH / CTE を学ぶための参考資料

HaoHao の pipeline preview を理解するうえで、`WITH` / CTE は重要な実装手段です。ただし、`WITH` だけを独立して丸ごと扱う参考書は多くありません。一般には、SQL 設計、分析 SQL、PostgreSQL / DuckDB / ClickHouse の query optimization、data engineering の文脈で CTE が説明されます。

最初に読むべきなのは、参考書よりも各 DB の公式ドキュメントです。理由は、CTE の構文自体は SQL 標準に近くても、**inline されるか、materialize されるか、親 query の filter や limit が push down されるか** は DB ごとに違うためです。

| 資料 | 位置づけ | HaoHao で参考になる点 |
| --- | --- | --- |
| [PostgreSQL: WITH Queries](https://www.postgresql.org/docs/current/queries-with.html) | CTE の基本、recursive CTE、`MATERIALIZED` / `NOT MATERIALIZED` の公式説明 | CTE が「1 query 内だけの temporary table のような名前」であること、materialization が optimizer に与える影響 |
| [DuckDB: WITH Clause](https://duckdb.org/docs/current/sql/query_syntax/with) | DuckDB の CTE と materialization 方針 | 将来の DuckDB in-memory preview を考える場合、CTE が materialized by default であり、条件により inline される点 |
| [ClickHouse CTE video / docs](https://clickhouse.com/videos/how-common-table-engines-work-in-clickhouse) | ClickHouse 文脈の CTE 解説 | 現行 HaoHao runtime が ClickHouse に CTE SQL を投げるため、方言差や挙動確認の入口になる |
| [Use The Index, Luke!](https://use-the-index-luke.com/) | SQL performance / index / execution plan の学習資料 | `LIMIT 100` でも必ず 100 行だけ読むわけではないこと、filter / sort / index / scan の考え方 |
| [SQL Antipatterns](https://pragprog.com/titles/bksap1/sql-antipatterns-volume-1/) | SQL 設計の失敗パターンを扱う書籍 | 複雑な query、メタデータ設計、正規化、階層構造など、pipeline graph の設計で避けたい考え方 |
| [PostgreSQL Query Optimization](https://www.oreilly.com/library/view/postgresql-query-optimization/9781484268858/) | PostgreSQL の query optimization 書籍 | CTE、subquery、join、execution plan、optimizer の実務的理解 |

HaoHao の文脈では、読む順番は次がよいです。

1. PostgreSQL 公式の `WITH Queries` で CTE の概念を押さえる。
2. DuckDB 公式の `WITH Clause` で in-memory preview engine としての挙動を見る。
3. ClickHouse の CTE 解説で現行 runtime の方言を確認する。
4. Use The Index, Luke! で `LIMIT`、index、scan、sort のコスト感を学ぶ。
5. Query optimization 系の本で、CTE と optimizer の関係を深掘りする。

HaoHao の実装に直結する観点は、次の 5 つです。

- `WITH` は graph node に名前を付けて 1 本の SQL にするための表現手段である。
- CTE は原則として永続 table ではなく、SQL 文の中だけの名前である。
- CTE が実際に inline されるか materialize されるかは DB と query 形状に依存する。
- `LIMIT 100` は preview の返却件数を制限するが、読み取り件数を必ず 100 件にする保証ではない。
- 巨大入力では、CTE の末尾に `LIMIT` を付けるだけでなく、`source_row` / `key_anchor` で入力 window を先に切る設計が必要になる。

したがって、HaoHao で `WITH` を学ぶ目的は、単に SQL の書き方を覚えることではありません。Graph DSL がどのように logical plan になり、それが SQL-only preview では CTE chain に、hybrid preview では materialized step に変換されるかを理解することです。

### 用語まとめ

この実行モデルでは似た言葉が多いため、次のように分けて使います。

| 用語 | この文書での意味 |
| --- | --- |
| method chain | Notebook DSL の書き方。呼び出し時点では処理せず graph JSON を組み立てる |
| graph | `nodes[]` と `edges[]` を持つ pipeline 定義 |
| DAG | cycle のない依存 graph。backend は topological order で解釈する |
| logical plan / query plan | 実行前の処理計画。SQL や materialized steps に compile される前の形 |
| query compilation | graph / node config を SQL、CTE、`CREATE TABLE AS SELECT` などに変換すること |
| CTE | `WITH name AS (...)` で作る SQL 文内だけの名前付きサブクエリ |
| materialize | 計算結果を table などの実体として保存すること |
| 中間テーブル | pipeline 途中結果を受け渡すための table。DB 固有機能名ではなく役割名 |
| stage table | 最終 output table へ promote / rename する前の準備 table |
| output table / work table | 利用者が分析、export、後続 pipeline で読む正式な成果物 |
| cache entry | preview 中間 table の名前、columns、row count、metadata、期限を覚える backend memory 上の管理レコード |

実装者向けに最も重要なのは、**SQL-only preview は CTE 付きの 1 本の query であり、中間テーブルも cache entry も作らない**こと、そして **hybrid preview は物理中間テーブルを作り、backend の in-memory cache entry がそれを 30 分単位で管理する**ことです。

## 認証の考え方

Notebook から API を使う場合、認証は重要です。

現状の Data Pipeline API は browser API と同じく、`SESSION_ID` cookie と `X-CSRF-Token` を前提にします。フロントエンドでは `GET /api/v1/csrf` で `XSRF-TOKEN` cookie を用意し、状態変更 request に `X-CSRF-Token` を付けています。

そのため、Notebook 連携の初期版は **ログイン済みセッションの再利用** から始めるのが現実的です。

```python
client = Client(
    base_url="http://localhost:8080",
    session_id="...",
    csrf_token="..."
)
```

本格運用では、Notebook 用に Personal Access Token、API key、machine client などの認証を追加する方が扱いやすくなります。その場合は、token に対して次の権限を明確に分けます。

- step catalog の読み取り
- pipeline の読み取り
- draft preview の実行
- version 作成
- publish
- run 作成
- run status 読み取り
- output 読み取り
- output export

権限を分けることで、分析者には preview と output 読み取りだけを許可し、publish や run 作成はデータ管理者だけに許可する、といった運用ができます。

現時点の実装に合わせるなら、Notebook SDK は次の順に対応するのがよいです。

1. 開発用: `SESSION_ID` と `XSRF-TOKEN` / `X-CSRF-Token` を明示的に受け取る
2. 半自動運用: browser login 後の cookie を安全な場所から読み込む
3. 将来運用: PAT / API key / machine 認証を追加し、Notebook から cookie を扱わない

## API の利用イメージ

Notebook SDK からは、主に次の API を使います。

| 用途 | API |
| --- | --- |
| ノード定義を取得する | `GET /api/v1/data-pipelines/step-catalog` |
| draft graph を検証する | `POST /api/v1/data-pipelines/{pipelinePublicId}/validate` |
| draft graph を preview する | `POST /api/v1/data-pipelines/{pipelinePublicId}/preview` |
| version 済み graph を preview する | `POST /api/v1/data-pipeline-versions/{versionPublicId}/preview` |
| pipeline version を作成する | `POST /api/v1/data-pipelines/{pipelinePublicId}/versions` |
| version を publish する | `POST /api/v1/data-pipeline-versions/{versionPublicId}/publish` |
| run を作成する | `POST /api/v1/data-pipeline-versions/{versionPublicId}/runs` |
| run 一覧を取得する | `GET /api/v1/data-pipelines/{pipelinePublicId}/runs` |
| Work table preview を取得する | `GET /api/v1/dataset-work-tables/{workTablePublicId}/preview` |
| Work table export を作成する | `POST /api/v1/dataset-work-tables/{workTablePublicId}/exports` |
| Work table を Gold publication 化する | `POST /api/v1/dataset-work-tables/{workTablePublicId}/gold-publications` |
| Gold publication を参照する | `GET /api/v1/gold-publications/{goldPublicId}` |
| Dataset query job を作成する | `POST /api/v1/dataset-query-jobs` |

Preview API の request body は、Notebook から見ると次のような形になります。

```json
{
  "graph": {
    "nodes": [],
    "edges": []
  },
  "nodeId": "quality",
  "limit": 100
}
```

Preview API の response は、DataFrame に変換しやすい形です。

```json
{
  "nodeId": "quality",
  "stepType": "quality_report",
  "columns": ["column", "missing_rate", "duplicate_rate"],
  "previewRows": [
    {
      "column": "email",
      "missing_rate": 0.01,
      "duplicate_rate": 0.03
    }
  ],
  "outputSchemas": []
}
```

## Run 後の Work table 取得と外部連携

Data Pipeline の `output` node は、最終成果物として managed Work table を作ります。Notebook で分析や外部連携を行う場合は、Run 完了後に run response または run history から `workTablePublicId` を取り出し、その Work table を downstream の入力にします。

Run output には、output node ごとの情報が `outputs[]` として入ります。成功した output では、`outputs[].metadata.workTablePublicId` に Work table の public ID が入ります。

```python
runs = client.list_runs(pipeline_public_id="pipe_xxx")
latest = runs[0]

work_table_ids = [
    output["metadata"]["workTablePublicId"]
    for output in latest["outputs"]
    if output["status"] == "completed"
]

work_table_id = work_table_ids[0]
```

以降の使い分けは、次のように考えます。

| 目的 | 使う API / 方法 |
| --- | --- |
| 少量の確認 | `GET /api/v1/dataset-work-tables/{workTablePublicId}/preview` |
| ファイル化 | `POST /api/v1/dataset-work-tables/{workTablePublicId}/exports` |
| 定期ファイル出力 | `POST /api/v1/dataset-work-tables/{workTablePublicId}/export-schedules` |
| 社内標準データ化 | `POST /api/v1/dataset-work-tables/{workTablePublicId}/gold-publications` |
| Gold の確認 | `GET /api/v1/gold-publications/{goldPublicId}` / `GET /api/v1/gold-publications/{goldPublicId}/preview` |
| Notebook で自由分析 | Work table preview または Dataset query job の結果を pandas / polars に変換 |
| 外部 REST / DB 連携 | Notebook が Work table を読み、加工済み DataFrame を外部へ送る |

`output` node は HaoHao 内の managed Work table を作るところまでを責務とし、S3 互換 export、Gold publication、外部 REST POST、DWH 連携などは Work table 後段の処理として分けると設計が読みやすくなります。

## ユースケース 1: 前処理・クレンジング

顧客マスタ、問い合わせ履歴、売上明細などを Notebook で確認しながらクレンジングするケースです。

```mermaid
flowchart LR
    input[input] --> clean[clean]
    clean --> normalize[normalize]
    normalize --> canonicalize[canonicalize]
    canonicalize --> deduplicate[deduplicate]
    deduplicate --> validate[validate]
    validate --> quality[quality_report]
    quality --> output[output]
```

このユースケースでは、Notebook で `quality_report` の preview を見ながら、欠損、重複、表記揺れ、型不正を減らしていきます。

```python
graph = (
    Graph()
    .input_dataset("input", dataset_public_id="ds_customer")
    .clean("clean", rules=[
        {"operation": "drop_null_rows", "columns": ["email"]},
        {"operation": "trim", "columns": ["name", "email"]},
    ])
    .normalize("normalize", rules=[
        {"operation": "lowercase", "columns": ["email"]}
    ])
    .canonicalize("canonicalize", columns=["company_name"])
    .deduplicate("dedupe", keys=["email"])
    .validate("validate", rules=[
        {"column": "email", "rule": "email"}
    ])
    .quality_report("quality")
    .output("output", name="customer_cleaned")
)

quality_df = client.preview(graph, node_id="quality", limit=100).to_pandas()
quality_df
```

この処理が安定したら、同じ graph を version 化して正式 run に回します。

## ユースケース 2: 非構造化データの構造化

PDF、画像、メール本文、問い合わせ文、契約書、請求書などから、必要な項目を抽出して構造化するケースです。

```mermaid
flowchart LR
    input[input] --> extract_text[extract_text]
    extract_text --> lang[detect_language_encoding]
    lang --> classify[classify_document]
    classify --> llm[llm_extract_fields]
    llm --> gate[confidence_gate]
    gate --> review[human_review]
    review --> schema_mapping[schema_mapping]
    schema_mapping --> validate[validate]
    validate --> output[output]
```

このユースケースでは、LLM 抽出結果を Notebook で確認し、prompt、抽出 schema、confidence threshold、validate rule を調整します。Notebook から LLM を直接呼ぶのではなく、証跡・型検証・信頼度計算を含むサーバー側の `llm_extract_fields` node に任せます。

```python
graph = (
    Graph()
    .input_files("input", folder_public_id="fld_invoice")
    .extract_text("text", ocr=True)
    .detect_language_encoding("lang", text_column="text")
    .classify_document("classify", labels=["invoice", "receipt", "contract"])
    .llm_extract_fields("extract", fields=[
        {"name": "invoice_number", "type": "string"},
        {"name": "vendor_name", "type": "string"},
        {"name": "invoice_date", "type": "date"},
        {"name": "total_amount", "type": "number"},
    ])
    .confidence_gate("gate", score_column="llm_confidence", threshold=0.8)
    .human_review("review", queue="invoice_review")
    .schema_mapping("map", target_schema="invoice_v1")
    .validate("validate", rules=[
        {"column": "invoice_number", "rule": "required"},
        {"column": "total_amount", "rule": "positive_number"},
    ])
    .output("output", name="invoice_structured")
)

extract_df = client.preview(graph, node_id="extract", limit=50).to_pandas()
extract_df[["invoice_number", "vendor_name", "total_amount"]].head()
```

Notebook 側では、抽出成功率、未抽出率、confidence 分布、文書タイプ別の失敗傾向を分析します。

## ユースケース 3: 別システム向けアウトプット

HaoHao 内で整えたデータを、CRM、会計、BI、DWH、外部 REST API などに渡すケースです。

```mermaid
flowchart LR
    input[input] --> transform[transform]
    transform --> mapping[schema_mapping]
    mapping --> validate[validate]
    validate --> output[output]
    output --> export[CSV / Parquet / DB / REST API]
```

このユースケースでは、別システムが要求するカラム名、型、必須項目、コード体系、日付形式に合わせてから出力します。

```python
graph = (
    Graph()
    .input_dataset("input", dataset_public_id="ds_customer_cleaned")
    .transform("transform", expressions=[
        {"target": "full_name", "expr": "concat(last_name, ' ', first_name)"},
        {"target": "amount_jpy", "expr": "round(amount)"},
    ])
    .schema_mapping("map", target_schema="crm_contact_v2")
    .validate("validate", rules=[
        {"column": "external_id", "rule": "required"},
        {"column": "email", "rule": "email"},
    ])
    .output("output", name="crm_contacts_export")
)

version = client.save_version(pipeline_public_id="pipe_xxx", graph=graph)
client.publish(version["publicId"])
run = client.create_run(
    version_public_id=version["publicId"],
    idempotency_key="crm_contacts_2026_05_22",
)
run = client.wait_until_completed(pipeline_public_id="pipe_xxx", run_public_id=run["publicId"])
work_table_id = client.first_output_work_table_id(run)

export_df = client.work_table_preview(work_table_id, limit=1000).to_pandas()
export_df.head()
```

ファイルとして出す場合は、Notebook で DataFrame を直接保存するより、Work table export API を優先します。Notebook は export request の作成と状態確認を担当し、HaoHao 側で成果物を管理します。

```python
client.create_work_table_export(work_table_id, format="parquet")
client.create_work_table_export(work_table_id, format="csv")
client.create_gold_publication(work_table_id, display_name="CRM Contacts")
```

外部 REST API や自社 DB へ送る処理は、HaoHao の Work table / export / Gold で足りるかを先に確認します。足りない場合だけ、Notebook が Work table を読み取って外部へ POST する補助処理にします。

## ユースケース 4: 分析・レポート

Pipeline で前処理済みのデータを Notebook に読み込み、分析やレポートを作成するケースです。

```mermaid
flowchart TD
    run[Pipeline Run] --> output[Output Table]
    output --> df[pandas DataFrame]
    df --> agg[集計]
    df --> quality[品質指標]
    df --> chart[グラフ]
    chart --> report[Notebook / HTML / PDF]
```

```python
df = client.fetch_output(run_id="run_xxx").to_pandas()

summary = (
    df
    .groupby("document_type")
    .agg(
        records=("id", "count"),
        missing_amount=("total_amount", lambda s: s.isna().mean()),
        avg_confidence=("confidence", "mean"),
    )
    .reset_index()
)

summary
```

この使い方では、Data Pipeline がデータを整え、Notebook が分析と説明を担当します。レポートは `nbconvert` や Quarto で HTML / PDF にできます。

## ローカル実装しない方がよいノード

Notebook 側に実装を持たせない方がよいノードがあります。

- `extract_text`
- `llm_extract_fields`
- `product_extraction`
- `enrich_join`
- `output`
- `snapshot_scd2`
- `human_review`
- `quarantine`

これらは、OCR、LLM、外部参照、管理テーブル、レビュー状態、履歴管理などに依存しやすいため、ローカル Notebook に再実装すると仕様差分が大きくなります。

これらのノードは、API 経由で正規の Data Pipeline Engine に実行させるべきです。

## ローカル補助実装してもよいノード

一方で、将来的に Notebook 側で軽量な補助実装を持ってもよいノードもあります。

- `clean`
- `normalize`
- `canonicalize`
- `deduplicate`
- `validate`
- `schema_mapping`
- `schema_completion`
- `quality_report`
- `sample_compare`
- `transform`

ただし、これらも最初からローカル実装する必要はありません。まずは API 経由の preview / run を優先し、Notebook 側のローカル実装は「高速な事前チェック」「オフライン確認」「小さなサンプルの補助」に限定するのがよいです。

## 避けた方がよいこと

API 経由の Notebook 連携では、次の設計を避けます。

| 避けること | 理由 |
| --- | --- |
| 37 node を pandas / polars で再実装する | サーバー実装、OCR / LLM、権限、Run metadata と乖離するため |
| node を 1 つずつ API 実行する前提で設計する | 現行 API の実行単位は graph / selected node preview / version run であり、node 単体実行 API ではないため |
| Preview の少量サンプルだけで本番品質を判断する | `join`、`aggregate`、OCR / LLM、分岐では全件 Run 時の分布が変わるため |
| Run 作成で `Idempotency-Key` を使わない | Notebook セル再実行で二重 Run を作りやすいため |
| Work table ID を記録しない | レポート再現、外部連携、Gold publication、監査で成果物を追えなくなるため |
| cookie / CSRF token を Notebook に直書きして共有する | セッション漏えいや権限誤用につながるため |

## 発展的な運用アイデア

次のアイデアは有用ですが、最初から必須にはしません。まずは thin SDK と `pipeline_ops.ipynb` / `analysis_report.ipynb` の分離を優先し、運用が固まってから採用します。

- **GitOps 風 graph 管理**: graph 生成の Python テンプレートや YAML / CSV のルール表を Git 管理する。UI は複雑な DAG の確認用、Notebook は自動生成と実行用に寄せる。
- **Papermill / パラメータ付き Notebook**: `partition_start`、`partition_end`、`dataset_public_id` をパラメータ化し、日次・拠点別の Run とレポートを定型化する。
- **Notebook から外部 REST / DB 連携**: Work table / export / Gold で足りない場合だけ、Notebook が加工済み DataFrame を外部 API や DB に送る。
- **複数 pipeline の連鎖**: 1 本の graph が大きくなりすぎる場合は、クレンジング pipeline と構造化 pipeline を分け、Notebook が順番に Run する。

Jupyter / pandas / polars 以外にも、周辺用途ごとに相性のよいライブラリやツールがあります。ただし、これらは HaoHao node の正式実装を置き換えるものではありません。Notebook 側では試作、追加検証、可視化、レポート、運用自動化に使い、安定した前処理・クレンジング・正規化・検証ルールは HaoHao の graph config へ戻すのが基本です。

| 用途 | ツール例 | HaoHao / API とのつなぎ方 |
| --- | --- | --- |
| データ品質・検証 | Great Expectations、Pandera、Pydantic | `validate` / `quality_report` / `schema_inference` の結果や Work table preview を読み、Notebook 側で追加の品質レポートを作る。正式な失敗判定は HaoHao の `validate` config に戻す。 |
| EDA・プロファイリング | ydata-profiling、Sweetviz、skimpy、missingno | `dataset-work-tables/{workTablePublicId}/preview` や `dataset-query-jobs` の結果を使い、欠損、分布、外れ値、相関を探索する。発見した問題は `clean` / `normalize` / `quality_report` へ反映する。 |
| クレンジング・正規化ルール試作 | pyjanitor、RapidFuzz、python-slugify | Notebook 上で列名整理、文字列正規化、表記揺れ照合、類似度閾値を試し、固まった処理を `clean` / `normalize` / `canonicalize` / `deduplicate` の config に移す。 |
| スキーマ・データ契約 | JSON Schema、Pydantic、Frictionless Data、LinkML | 外部システムや Gold publication の期待 schema を定義し、`schema_mapping` / `schema_completion` / `validate` のターゲット定義として使う。 |
| 可視化 | Plotly、Altair、Seaborn、Matplotlib | Run 後の Work table、Gold preview、`quality_report` JSON を DataFrame 化し、分布、時系列、品質指標、抽出 confidence を可視化する。 |
| レポート生成 | Quarto、nbconvert、Jupyter Book、Observable Framework | `analysis_report.ipynb` を HTML / PDF / 静的サイトへ変換する。レポートには pipeline version、run ID、`workTablePublicId` を必ず埋め込む。 |
| 大きめデータの分析 | DuckDB、Ibis、PyArrow | Work table export の Parquet / CSV や query job の結果をローカルで効率的に分析する。全件を無条件に Notebook へ吸い上げず、HaoHao 側で絞ってから読む。 |
| ワークフロー運用 | Dagster、Prefect、Airflow | HaoHao node の代替ではなく、HaoHao API の Run 起動、完了待ち、Work table export、レポート生成を外側からオーケストレーションする。 |
| BI・ダッシュボード | Metabase、Superset、Evidence、Streamlit、Dash | Work table、Gold publication、export 済みデータを参照し、業務利用者向けのダッシュボードを作る。正本データは HaoHao の Run / Gold に置く。 |

たとえば、請求書 OCR の構造化 pipeline では、HaoHao で `extract_text`、`llm_extract_fields`、`confidence_gate`、`validate`、`output` を実行し、Notebook 側で `quality_report` JSON を Plotly で可視化します。抽出失敗が多い項目を見つけたら、Notebook 内だけで補正するのではなく、field 定義、confidence threshold、validate rule を graph に戻して再 Run します。

また、CRM 連携用のクレンジング pipeline では、RapidFuzz で会社名の類似度閾値を試し、良さそうな辞書や閾値を `canonicalize` / `entity_resolution` の設定へ移します。Notebook は実験場、HaoHao graph は再現可能な正本、という役割分担にすると運用が崩れにくくなります。

## 今日からできる最小手順

まずは現行 API だけで、次の手順から始めます。

1. UI で 1 本 pipeline を作り、`GET /api/v1/data-pipelines/{pipelinePublicId}` の `versions[].graph` を確認する。
2. Notebook で同じ graph を読み込み、`POST /api/v1/data-pipelines/{pipelinePublicId}/validate` に渡す。
3. `clean`、`quality_report`、`llm_extract_fields` など確認したい node を指定し、`POST /api/v1/data-pipelines/{pipelinePublicId}/preview` で DataFrame 化する。
4. 問題なければ `POST /api/v1/data-pipelines/{pipelinePublicId}/versions` と `POST /api/v1/data-pipeline-versions/{versionPublicId}/publish` で version を固定する。
5. `POST /api/v1/data-pipeline-versions/{versionPublicId}/runs` を `Idempotency-Key` 付きで呼び、`GET /api/v1/data-pipelines/{pipelinePublicId}/runs` で完了まで待つ。
6. `outputs[].metadata.workTablePublicId` を取り出し、Work table preview / export / Gold publication / Notebook 分析へ進む。
7. 慣れてきたら graph 生成を Python DSL やテンプレートへ移し、`pipeline_ops.ipynb` と `analysis_report.ipynb` を定型化する。

## 実装ロードマップ

最初は小さく始めるのがよいです。

### Phase 1: Thin SDK

- `Client` を作る
- `SESSION_ID` / `X-CSRF-Token` を扱えるようにする
- `step-catalog` を取得できるようにする
- draft preview を呼べるようにする
- response を pandas DataFrame に変換できるようにする
- Notebook example を 1 つ作る

### Phase 2: Graph Builder DSL

- `Graph` class を作る
- `input_dataset`、`clean`、`normalize`、`deduplicate`、`validate`、`quality_report`、`output` から対応する
- graph JSON を保存、読み込みできるようにする
- API の validate を SDK から呼べるようにする

### Phase 3: Run / Output 連携

- version 作成を SDK から呼ぶ
- publish を SDK から呼ぶ
- `Idempotency-Key` 付きで run を SDK から作成する
- run 完了待ちを実装する
- `outputs[].metadata.workTablePublicId` を取得する
- Work table preview を DataFrame として取得する

### Phase 4: Report / Export

- 品質レポート用 helper を作る
- LLM 抽出評価用 helper を作る
- Work table export API の helper を追加する
- Gold publication API の helper を追加する
- DB / REST API 連携は Work table からの外部補助処理として追加する
- Notebook template を複数用意する

## 運用上の注意

Notebook 連携では、次の点に注意します。

- preview はサンプル確認用に限定する
- preview は通常 `limit=100` 程度にし、API 上限 `1000` を常用しない
- 大量データや正式出力は run mode を使う
- Notebook から publish / run できる権限を制限する
- `SESSION_ID`、`X-CSRF-Token`、将来の API key は Notebook に直書きせず、環境変数や secret manager から読む
- run 作成時は `Idempotency-Key` を使う
- graph JSON は保存して再現可能にする
- レポートには pipeline version、run ID、`workTablePublicId` を必ず残す
- 副作用のある操作は `pipeline_ops.ipynb` に集約し、分析用 Notebook は読み取り専用に寄せる
- 外部システム出力前には validate を必ず通す
- LLM 抽出では confidence と未抽出率を必ず確認する

## まとめ

ローカル Jupyter Notebook から Data Pipeline の 37 ノードを使う場合、Notebook を実行エンジンにするのではなく、HaoHao の Data Pipeline API を実行基盤として使うのがよいです。

API 経由で node を使うとは、node 単体を 1 つずつ呼ぶことではなく、graph JSON を `validate` / `preview` / `run` に渡してサーバーに DAG 実行させることです。Run 後は `outputs[].metadata.workTablePublicId` を起点に、Work table preview、export、Gold publication、Notebook 分析へ進みます。

Notebook は、graph の設計、preview による試行錯誤、Run 起動、Work table 取得、DataFrame での分析、可視化、レポート作成、外部システム連携に集中します。

最初に作るべきものは、`haohao-pipeline` という薄い Python SDK です。まずは session / CSRF 対応、preview、DataFrame 変換から始め、次に graph builder DSL、Run / Work table 連携、report / export helper の順に育てるのが現実的です。
