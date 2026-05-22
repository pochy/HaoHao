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
