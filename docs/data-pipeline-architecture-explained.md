# データパイプライン アーキテクチャ解説

HaoHao のデータパイプラインは、**Vue Flow 上のノード/エッジを DAG（有向非巡回グラフ）として保存し、バックエンドがトポロジカルソートで実行順を決めて SQL または段階的 materialize で実行する**仕組みです。キャンバス上の左右の並びは実行順ではありません。

> **このドキュメントの読み方（現状 vs 提案）**
>
> | 章 | 区分 | 内容 |
> |----|------|------|
> | **§1〜§6, §8** | **現行実装** | 実際に動作している仕組み（コード参照付き・事実ベース） |
> | **§7** | **設計評価** | 実行エンジン代替可能性の分析（実装方針の検討） |
> | **§9, §10** | **将来構想・提案** | 外部 I/O 拡張・プロダクト方針の提案（**未実装を含む**） |
> | **§11** | **現状＋拡張提案** | 人手レビューと修正フィードバックループ（実装済みの範囲と未実装の境界） |
>
> 「実装済みの挙動」と「提案・評価」を取り違えないよう、各章の冒頭にも区分を明記しています。実装根拠が必要な場合は、本文中の「実装:」で示すファイル・関数を参照してください。

---

## 1. 全体の仕組み

```text
UI (Vue Flow)          Backend                    実行基盤
─────────────          ───────                    ────────
nodes / edges  ──→  graph JSON (version 管理)
                     ↓
                   validation (DAG, 入出力制約)
                     ↓
              compile / execute
                     ↓
         ┌───────────┴───────────┐
   SQL-only path          Hybrid path
   (clean, join 等)        (OCR, LLM 等)
         ↓                     ↓
   ClickHouse CTE      ノードごとに中間テーブル
   SELECT ... LIMIT     materialize → SELECT LIMIT
```

フロントは `@vue-flow/core` で DAG を編集し、graph は Vue Flow 互換の JSON として PostgreSQL に version 管理されます。UI とバックエンドは同じ contract（`nodes` / `edges` / `stepType` / `config`）を共有します。

参照: `docs/data-pipeline.md` の Graph Contract セクション

各ノードは `stepType`（`input`, `clean`, `join`, `llm_extract_fields` など）を持ち、バックエンドの **compiler** が step ごとに ClickHouse SQL（CTE）か materialize 処理に変換します。

### 1.1 グラフ契約（UI ↔ Backend は同じ JSON 形）

ノード/エッジは **フロントとバックエンドで同型の型** を持ち、間を Vue Flow 互換 JSON が流れます。フロントの型とバックエンドの Go 構造体は JSON タグ（`stepType` / `source` / `target`）で一致します。

| | フロント型（`frontend/src/api/data-pipelines.ts`） | Go 構造体（`backend/internal/service/data_pipeline_graph.go`） |
|---|---|---|
| グラフ | `DataPipelineGraph { nodes, edges }` | `DataPipelineGraph { Nodes, Edges }` |
| ノード | `{ id, type?, position{x,y}, data{ label?, stepType, config? } }` | `{ ID, Type, Position map[string]float64, Data{ Label, StepType, Config map[string]any } }` |
| エッジ | `{ id, source, target }` | `{ ID, Source, Target }` |

送信される JSON の例:

```json
{
  "graph": {
    "nodes": [
      {
        "id": "input_1",
        "type": "pipelineStep",
        "position": { "x": 60, "y": 120 },
        "data": {
          "label": "Input",
          "stepType": "input",
          "config": { "sourceKind": "dataset", "datasetPublicId": "..." }
        }
      }
    ],
    "edges": [
      { "id": "edge_input_output", "source": "input_1", "target": "output_1" }
    ]
  }
}
```

- `node.id`: 追加時に `{stepType}_{連番}_{random}` 形式で生成。
- `node.type`: Vue Flow のカスタムノード種別で、常に `'pipelineStep'`（描画は `DataPipelineNode.vue`）。
- `node.data.stepType`: backend の step catalog（§1.4）と対応する文字列。
- `node.data.config`: ステップ固有の任意設定。
- `edge.source` / `edge.target`: ノード ID 参照。`edge.id` は `edge_{source}_{target}_{random}`。

グラフ上限: **ノード 50・エッジ 80**（`data_pipeline_graph.go`）。

### 1.2 UI での編集フロー（Vue Flow）

実装: `frontend/src/components/DataPipelineFlowBuilder.vue`

- `VueFlow` に `v-model:nodes` / `v-model:edges` をバインドし、`@connect` / `@node-click` / `@node-drag-stop` 等を購読します。
- **ノード追加** (`addNode`): パレットから stepType を選ぶと、ID 生成・デフォルト config 付与でノードを `nodes` 配列に push。
- **エッジ作成** (`onConnect`): ドラッグでハンドルを繋ぐと、`{ id, source, target }` を `edges` に push。
- **設定編集**: `DataPipelineInspector.vue` が選択ノードの `label` / `config` を更新し、`update:graph` を emit。
- **ドラッグ**: 移動中は transient 扱い、`node-drag-stop` で確定（Undo/Redo 履歴も `position` だけの移動は記録対象を分離）。

#### ハンドル（接続）の制約

実装: `frontend/src/components/DataPipelineNode.vue`

全ステップ共通で **左 = target（入力）1 個 / 右 = source（出力）1 個** のハンドルを持ちます。per-step のハンドル数制限は UI 側には **ありません**。`onConnect` が UI で拒否するのは次の 4 つだけです。

1. auto-layout 実行中
2. source / target が欠落
3. 自己ループ（`source === target`）
4. 同一 `(source, target)` の重複エッジ

「join はちょうど 2 入力」「input に上流を付けない」などの **構造ルールは UI では緩く、保存・公開・プレビュー時にバックエンドの validation が拒否** します（§2・§8.2）。

### 1.3 graphSignature（キャッシュ無効化キー）

実装: `graphPreviewSignature` in `frontend/src/stores/data-pipelines.ts`

プレビュー/検証キャッシュの無効化キーとして、グラフを安定化した署名にします。

- **含む**: ノードの `id` / `stepType` / `config`（キー順ソート）、エッジの `source` / `target`（ソート）。
- **含まない**: `position`、`label`、`type`、`edge.id`。

つまり **ノードを動かしただけ（position だけの変更）ではキャッシュは無効化されません**。設定や接続を変えたときだけプレビューを再実行します（§3-d）。

### 1.4 ステップカタログ（stepType の一覧）

実装: `backend/internal/service/data_pipeline_step_catalog.go`（API: `GET /api/v1/data-pipelines/step-catalog`）

現在 **37 種類** の stepType があり、`category` でフロントのパレットに分類されます。

| category | 主な stepType |
|----------|---------------|
| **input_output** | `input`, `output` |
| **extraction** | `extract_text`, `json_extract`, `excel_extract`, `classify_document`, `extract_fields`, `llm_extract_fields`, `extract_table`, `product_extraction` |
| **transform** | `profile`, `union`, `join`, `enrich_join`, `entity_resolution`, `unit_conversion`, `relationship_extraction`, `transform`, `partition_filter`, `watermark_filter`, `snapshot_scd2` |
| **quality** | `clean`, `canonicalize`, `redact_pii`, `deduplicate`, `normalize`, `validate`, `detect_language_encoding`, `confidence_gate`, `quarantine`, `human_review`, `route_by_condition`, `sample_compare`, `quality_report` |
| **schema** | `schema_mapping`, `schema_completion`, `schema_inference` |

各 stepType は **compiler の `compileNode` の switch**（§2.4）で ClickHouse SQL もしくは materialize 処理にマップされます。

---

## 2. なぜ「順番を気にせず」 split / join できるのか

### キャンバス上の位置 ≠ 実行順

ノードの `position` は見た目用です。実行順は **エッジが表す依存関係** から決まります。バックエンドは Kahn 法でトポロジカルソートし、indegree 0 のノードから順に処理します。

実装: `backend/internal/service/data_pipeline_graph.go` の `dataPipelineTopologicalOrder`

`position` は Go 構造体の定義（`DataPipelineNode.Position`）以外、バックエンドの `data_pipeline*.go` のどこでも参照されません。**実行順序・SQL 生成・materialize 順は 100% `graph.Edges` から導かれます。**

### 2.1 Kahn 法の中身（決定論的トポロジカルソート）

`dataPipelineTopologicalOrder` の手順:

1. 全ノードの `indegree` を 0 で初期化。
2. 各エッジで `outgoing[source]` に追加し `indegree[target]++`（存在しないノードを指すエッジはスキップ）。
3. `indegree == 0` のノードを `ready` に集め、**`sort.Strings` で ID 辞書順に整列**（同時に処理可能なノード間の tie-break を決定論化）。
4. `ready` から 1 つ取り出して順序列に追加 → その下流の `indegree` を減算 → 0 になった下流を `ready` に追加（毎回ソート）。
5. **`len(ordered) != len(nodes)` なら循環** とみなし `graph must be acyclic` エラー。

この決定論性により、同じグラフは常に同じ実行順・同じ SQL になります（キャンバスのどこに置いても結果は不変）。トポ順は compile（CTE 生成）・validation・Hybrid materialize・出力スキーマ推論で共通利用されます。

### 分岐・合流のルール

| パターン | ノード種別 | 上流エッジ数 |
|---------|-----------|-------------|
| 通常処理（clean, normalize 等） | 1 本 | |
| **分岐（fan-out）** | 1 ノード → 複数 downstream | 各 downstream は 1 本 |
| **合流（join）** | `join` | ちょうど 2 本 |
| **合流（union）** | `union` | 2 本以上 |
| **条件分岐** | `route_by_condition` | 1 本（列追加 or フィルタ） |

分岐は「1 ノードから複数エッジを出す」形で表現します。合流は専用ノードが必要です。`join` は 2 入力を SQL JOIN に、`union` は `UNION ALL` にコンパイルされます。

実装:

- validation: `backend/internal/service/data_pipeline_graph.go`
- `compileUnion`: `backend/internal/service/data_pipeline_compile.go`

ループは validation で拒否されます（acyclic 必須）。だから「分割 → JOIN → 再分割」を自由な見た目で組んでも、エッジの依存関係さえ正しければ compiler が正しい順序を導きます。

### 2.2 compiler は「ノード = 1 CTE」を名前で参照する

実装: `compileToNode` / `compileNode` in `backend/internal/service/data_pipeline_compile.go`

ここが「順番を気にしなくていい」核心です。compiler はトポ順に各ノードを **1 回だけ** コンパイルし、結果を `relations[nodeID] = { CTE: "step_<id>", SQL, Columns }` に保存します。

```text
WITH
  step_input_1 AS ( SELECT * FROM raw.table ),
  step_clean_1 AS ( SELECT ... FROM step_input_1 ),
  step_norm_1  AS ( SELECT ... FROM step_input_1 ),   ← 同じ step_input_1 を再利用
  step_join_1  AS ( SELECT ... FROM step_clean_1 AS l JOIN step_norm_1 AS r ON ... )
SELECT * FROM step_join_1
```

- **fan-out（分割）**: 上流ノード A は 1 回だけ `step_A` として定義され、下流 B・C はそれぞれ `FROM step_A` と **名前参照** するだけ。A が二重に評価されることはありません。
- **split → join → 再 split**: すべて「すでに定義済みの CTE を名前で参照する」操作なので、グラフが acyclic であれば任意の形に組めます。compiler 側に「順番を気にする」コードは存在しません。
- 通常ノードは `singleUpstream`（上流ちょうど 1 本）で `relations[source]` を引き、`join`/`union` は `incoming[node]` から複数の上流 relation を引きます（`compileNode` の switch が stepType ごとに dispatch）。

### 2.3 join の left / right はキャンバスの左右ではない

実装: `compileJoin` / `joinUpstreams` in `data_pipeline_compile.go`

注意点として、`join` の **left（`AS l`）/ right（`AS r`）は `graph.Edges` 配列での出現順** で決まります（compile パスは `incoming` をソートしません）。つまり「その join ノードへ向かうエッジを UI でどの順に繋いだか」が left/right を決め、**キャンバス上の見た目の左右や position とは無関係** です。`leftKeys` / `rightKeys` のキー対応もこの順序に従います。

- `incoming[join]` の先頭 → left（`upstreams[0]`）
- 2 番目 → right（`upstreams[1]`）
- `enrich_join` は left がグラフ上の唯一の上流、right は config の `rightSourceKind` から DB 解決（§8.3）。

### 2.4 Hybrid 実行も同じグラフ参照モデル

実装: `executeHybridGraph` in `data_pipeline_unstructured.go`

OCR/LLM を含む Hybrid 実行でも、同じトポロジカルソート＋同じ `compileNode` を使います。違いは「CTE 名」の代わりに「materialize した中間テーブル名」を `relations` に入れて参照する点だけです。構造化でも Hybrid でも **グラフ参照モデルは同一** なので、split/join の挙動は変わりません。

### 2.5 サイクルの拒否

実装: `validateDataPipelineGraphForUse` → `dataPipelineTopologicalOrder`

validation 内でトポロジカルソートを試み、循環があれば `graph must be acyclic` をエラーに追加します。自己ループは別途 `self-loop is not allowed` で拒否されます。だから「分割 → JOIN → 再分割」を自由な見た目で組んでも、エッジの依存関係さえ正しければ compiler が正しい順序を導きます。

---

## 3. プレビューが速い理由

プレビューは **本番 Run とは別経路** で、複数の最適化が重なっています。

### (a) 選択ノードまでの subgraph だけ実行

ノードを選ぶと、そのノードと **上流の祖先だけ** を抽出します。下流や無関係な枝は実行しません。

実装: `dataPipelinePreviewSubgraph` in `backend/internal/service/data_pipeline_graph.go`

仕組みは「選択ノードから incoming エッジを逆向きに BFS し、たどり着いた祖先ノードと、その両端が含まれるエッジだけ」で部分グラフを組み立てるものです（`nodeId` 未指定なら最初の `output` ノードを起点）。さらに構造化 path では `compileToNode` が **トポ順で選択ノードに到達した時点で即 return** し、選択ノードより下流の CTE を生成しません。例えば 10 ノードの graph で 3 番目をプレビューすると、無関係な枝はもちろん 4〜10 番も評価対象外です。

### (b) 構造化パイプライン → 1 本の SQL + LIMIT 100

OCR/LLM を含まない graph は、全 step を **WITH ... CTE チェーン** にコンパイルし、最後に `LIMIT 100` を付けて ClickHouse で 1 クエリ実行します。

実装: `compilePreviewSelect` in `backend/internal/service/data_pipeline_compile.go`

- 行数は **`limit <= 0` または `limit > 1000` のとき 100 に丸め**ます（フロントは draft プレビューで 100 を固定送信）。上限定数は `datasetPreviewRowLimit = 1000`。
- 生成 SQL は `WITH <CTEチェーン> SELECT * FROM <選択ノードのCTE> LIMIT 100` の **1 本**で、`conn.Query` を **1 回**呼ぶだけです。
- ClickHouse 側にも安全弁があり、preview 用の query settings は `max_result_rows: 1000` / `result_overflow_mode: break` を付けます（SQL の `LIMIT 100` と二重の歯止め）。

ClickHouse が列指向で集約・フィルタを効率よく処理するため、数百万行の Dataset でも「100 行だけ見る」用途では十分速くなります。

### (c) Hybrid パイプライン（OCR/LLM）→ ノード単位キャッシュ

Drive ファイル入力や `llm_extract_fields` 等を含む graph は **Hybrid 実行** になります。各ノードを一時テーブルに materialize しますが、**同一 actor / graph / source / policy** なら backend の in-memory キャッシュで **既 materialize 済みノードを再利用** します。

実装: `executeHybridGraph` / `dataPipelinePreviewCache` in `backend/internal/service/data_pipeline_unstructured.go`

キャッシュキー（`dataPipelinePreviewCacheKey`）は次を JSON 化して SHA1 先頭 12 桁にハッシュしたものです。どれか 1 つでも変われば別キーになります。

| 構成要素 | 内容 |
|----------|------|
| `tenantID` / `actorUserID` | テナント・実行者 |
| `graph` | グラフ全体（フル draft graph） |
| `ocrPolicyHash` | tenant の Drive OCR ポリシーのハッシュ |
| `sourceFiles` | 入力 Drive ファイルの `filePublicId:sha256/etag` 指紋（ソート済み） |

- 格納先は **プロセス内の `map[string]*entry` + `sync.Mutex`**、デフォルト TTL **30 分**。`get`/`put` のたびに有効期限をスライディング延長し、期限切れエントリは中間テーブルごと drop します。
- キャッシュヒット時は materialize を再実行せず、**既存テーブルを再 COUNT するだけ**（行数・統計の取得のみ）。ミス時だけ `materializeHybridNode` で新テーブルを作ります。
- キャッシュ有効時は中間テーブルを run 終了時に drop せず残し、安定 prefix `__dp_preview_<hash>` で再利用します。

ノード 3 → 4 → 5 → 6 と順にプレビューしても、3・4 の OCR/LLM は再実行されません（graph が変わらない限り）。Preview と Run でのキャッシュ有無の対比は [§5 キャッシュ](#5-プレビューと実行runの違い) を参照。

詳細: `docs/data-pipeline-draft-run-preview.md`

### (d) フロント側キャッシュ + debounce

実装: `frontend/src/stores/data-pipelines.ts` / `frontend/src/views/DataPipelineDetailView.vue`

- `previewByNodeId[nodeId] = { graphSignature, result }` で結果を保持。**現在の `graphSignature` と一致すれば API を呼ばずキャッシュを返す**（§1.3 の通り position 変更では無効化されない）。
- 同一 `nodeId:graphSignature` の同時リクエストは `pendingPreviewKeys` で重複排除。
- 自動プレビューは **350ms debounce**。タイマー発火時に最新の対象キーと一致する場合のみ実行。
- **構造化 step は自動プレビュー、OCR/LLM・`drive_file` 入力など重い系は手動プレビュー**（`isDataPipelineDraftRunPreviewGraph` / `manualPreviewStepTypes` で判定）。自動かつ手動対象のときは即 return し API を呼びません。

### (e) tenant 単位の実行ロック（Preview と Run の排他）

実装: `acquireRunExecutionLock` in `backend/internal/service/data_pipeline_service.go`

Preview も Run も、tenant 単位の **PostgreSQL advisory lock**（`pg_advisory_lock`、キー `haohao:data_pipeline_run:{tenantID}`）を取ってから実行します。これにより同一 tenant で **Preview と Run が同時に走らず**、ClickHouse 上の中間テーブル名衝突やリソース競合を防ぎます（Run 実行中の Preview は lock 待ちになる）。

---

## 4. LLM など重い処理の扱い

LLM / OCR など SQL だけでは完結しない step は **Hybrid 実行** になり、ノードごとに ClickHouse 中間テーブルへ materialize します。プレビューと Run の具体的な違いは [§5 プレビューと実行（Run）の違い](#5-プレビューと実行runの違い) を参照。

### 4.0 用語整理: 「materialize」と ClickHouse の MATERIALIZED VIEW は別物

本ドキュメントで言う **「materialize（マテリアライズ／materialize 処理）」は、ノードの処理結果を ClickHouse の "ふつうのテーブル" に一度書き出すこと**を指す動詞です。「CTE のように SQL 上の仮想的な中間結果のまま」ではなく、**物理的な実体（テーブル）として落とす**、というニュアンスです。

**ClickHouse の `MATERIALIZED VIEW`（マテビュー）とは別物です。** コードベースでも `CREATE MATERIALIZED VIEW` は一切使っておらず、`CREATE TABLE ... ENGINE = MergeTree` を使います。

実装: `materializeHybridNode` / `createHybridStringTable` in `backend/internal/service/data_pipeline_unstructured.go`

具体的には 2 通りの作り方があります（どちらも普通の MergeTree テーブル）。

| パターン | 使う step | SQL |
|----------|-----------|-----|
| **SQL で計算できる** node | clean / join / normalize 等を Hybrid 内で処理する場合 | `CREATE TABLE <db>.<tbl> ENGINE = MergeTree ORDER BY tuple() AS <SELECT>` |
| **Go 側で行を生成する** node | `extract_text`(OCR) / `llm_extract_fields` / `classify_document` 等、外部 API 結果を行にする場合 | `CREATE TABLE <db>.<tbl> (...) ENGINE = MergeTree` の後に `INSERT`（バッチ）|

この「一度テーブルに落とす」ことで、後続ノードは前ノードの中間テーブルを `FROM` で参照できます（SQL だけでは表現できない OCR/LLM の結果も、以降は普通の SQL として扱える）。中間テーブルは `__dp_node_...` / `__dp_preview_...` / `__dp_stage_...` という一時テーブルで、Run 後に drop（preview はキャッシュ管理、§3-c）されます。

#### MATERIALIZED VIEW との違い

| 観点 | 本ドキュメントの「materialize」 | ClickHouse の `MATERIALIZED VIEW` |
|------|-------------------------------|-----------------------------------|
| **実体** | 実行のたびに作る **一時テーブル**（MergeTree） | 永続的に存在する **ビュー的オブジェクト** |
| **更新契機** | パイプラインの Preview / Run 実行時に **その場で 1 回** 作る | 元テーブルへの **INSERT に反応して自動で追記更新** される（トリガ的） |
| **寿命** | 処理が終われば drop（preview はキャッシュ TTL） | 明示的に DROP するまで存在し続ける |
| **目的** | DAG の途中結果を物理化して次ノードへ渡す | 集計の事前計算・ストリーミング集約の常設 |
| **使用有無** | パイプラインで使用（中核） | パイプラインでは **未使用** |

> 補足: 一般的な DB 用語の「materialized view」は「クエリ結果を実体化して保存したビュー（手動/定期 REFRESH）」を指し、ClickHouse の `MATERIALIZED VIEW`（INSERT トリガ型）とも挙動が異なります。いずれにせよ本パイプラインの「materialize」は **"中間結果を一時テーブルに書き出す処理"** という意味で、ビューの一種ではありません。

### 本番 Run = Outbox ジョブ（非同期）

Run 作成時に PostgreSQL に `data_pipeline_runs`（pending）を INSERT し、**outbox event `data_pipeline.run_requested`** を同トランザクションで enqueue します。API はすぐ返り、**OutboxWorker** が `HandleRunRequested` を呼んで実処理します。

実装:

- `createRunWithQueries`: `backend/internal/service/data_pipeline_service.go`
- `HandleRunRequested`: 同上
- outbox handler: `backend/internal/service/outbox_handler.go`
- outbox worker: `backend/internal/jobs/outbox_worker.go`

#### なぜ outbox（transactional outbox）なのか

run レコードの INSERT と「実行してほしい」というイベントの登録を **同一トランザクション** で行うため、「run は作られたがジョブが消えた」「ジョブは出たが run がない」という不整合が原理的に起きません。API は run record（`pending`）を返した時点で完了し、重い処理は別 goroutine に移ります。

#### OutboxWorker の動作

実装: `OutboxWorker.Start` / `runBatch` in `backend/internal/jobs/outbox_worker.go`

| 項目 | 値（デフォルト） |
|------|------------------|
| ポーリング間隔 | **5 秒**（`OUTBOX_WORKER_INTERVAL`） |
| 1 バッチのイベント数 | **20**（`OUTBOX_WORKER_BATCH_SIZE`） |
| 1 バッチのタイムアウト | **10 分**（`OUTBOX_WORKER_TIMEOUT`） |
| 最大試行回数 | **8**（`OUTBOX_WORKER_MAX_ATTEMPTS`） |

- イベント取得は `Claim`（`SELECT ... FOR UPDATE SKIP LOCKED` + `status='processing'` へ更新 + `attempts++`）。複数 worker / 複数インスタンスでも同じイベントを二重処理しません。
- バッチ内のイベントは **for ループで逐次** ディスパッチ。`atomic.Bool` で同一 worker の `runBatch` 重複起動も防止。

#### リトライ / dead letter

実装: `OutboxService.MarkFailed` in `backend/internal/service/outbox_service.go`

- 失敗時、`attempts >= max_attempts(8)` なら **`dead`**（dead letter）、未満なら `failed` + `available_at = now() + backoff` で再試行予約。
- **backoff = `attempts` 秒**（最小 1・最大 60）。1 回目失敗→1 秒後、5 回目→5 秒後…。
- worker クラッシュ等で `processing` のまま **15 分** 滞留したイベントは stale とみなして再 claim（`Claim` の WHERE で救済）。
- 未知のイベント種別（`ErrUnknownOutboxEvent`）は即 dead。

`outbox_events` テーブルの主な列: `status`（pending/processing/sent/failed/dead）、`attempts`、`max_attempts`、`available_at`、`locked_at`、`locked_by`、`last_error`。

フロントは 4 秒間隔で run status をポーリングします（`hasActiveRuns` が pending/processing の run を持つ間だけ `refreshRuns`）。

### HandleRunRequested の流れ

実装: `HandleRunRequested` in `backend/internal/service/data_pipeline_service.go`

1. `acquireRunExecutionLock`（tenant 単位 advisory lock、Preview と排他）
2. `MarkDataPipelineRunProcessing`（`pending` → `processing`）
3. 全 graph ノードで `run_steps` を作成、output ノードで `run_outputs` を作成（初期 `pending`）
4. `executeRun`（structured / hybrid に分岐）
5. step / output を complete or fail に遷移
6. `FinishDataPipelineRun`（`completed` / `failed`）→ audit / medallion 記録

run のステータス遷移: `pending`（INSERT）→ `processing`（handler 開始）→ `completed` / `failed`。

### LLM の実装

`llm_extract_fields` は Hybrid materialize 内で、upstream 行を **最大 `maxRows`（デフォルト 1000、`<=0` or `>100000` なら 1000 にクランプ）** まで読み、**1 行ずつ LLM API を呼び**、結果を ClickHouse テーブルに書き込みます。プレビューでも Run でも同じ materialize 経路ですが、プレビューは upstream が小さく、キャッシュも効きます。

実装: `materializeLLMExtractFields` in `backend/internal/service/data_pipeline_llm_extract_fields.go`

重要な性質:

- **逐次・非並行**。`materializeLLMExtractFields` には goroutine / WaitGroup / errgroup / semaphore は **無く**、行を for ループで 1 件ずつ処理します。**バッチ化・並列化・レート制限の仕組みは現状ありません**。
- 1 行ごとに `generator.Generate`（`MaxTokens: 1200`, `Temperature: 0`）を呼び、入力テキストは `maxInputChars`（デフォルト 6000・上限 30000）で truncate。
- 行単位のエラーはカウントして **その行を `failed` 扱いで継続**（ジョブ全体は abort しない）。全行処理後に **一括** で ClickHouse テーブルへ書き込み。
- LLM ランタイムは tenant の Drive OCR ポリシーの `StructuredExtractor`（`ollama` / `lmstudio` 等）。プロンプトは `promptVersion`（デフォルト `llm_extract_fields_v1`）で管理。

OCR も同様に Hybrid 経路で、Drive OCR service（`EnsureCompletedForPipeline`）経由の外部呼び出しです。**パイプライン内 OCR は別 outbox イベントを使わず、`HandleRunRequested` の処理チェーン内で同期的・逐次に実行**されます（Drive UI 経由の OCR は別経路の outbox イベント）。

> **重い処理の「非同期境界」はどこか**: 非同期なのは **Run 単位の 1 outbox イベント**（`data_pipeline.run_requested`）だけです。その Run の内部で行う OCR・LLM・SQL は、OutboxWorker の goroutine 上で **同期的・逐次** に流れます（tenant advisory lock 付き）。したがって行数の多い LLM 抽出は線形に時間がかかり、**worker のバッチタイムアウト（デフォルト 10 分）が実質的な 1 Run の上限** になりえます。大量行を捌くには `maxRows` 制限・schedule 分割・将来的な並列化が前提になります。

### 2 つの実行エンジン

`dataPipelineGraphNeedsHybrid(graph)` で分岐:

- **Structured path**: clean / join / normalize 等 → 1 本の ClickHouse SQL（`executeRun` → `compileRunSelect`、output ごとに `CREATE TABLE ... AS SELECT`）
- **Hybrid path**: OCR / LLM / classify 等 → ノード順に中間テーブル作成 → 最終 output を Work table に書き込み（`executeHybridRun`）

### スケジュール実行も同じ経路

実装: `RunDueSchedules` in `backend/internal/service/data_pipeline_service.go`（scheduler job はデフォルト 1 分間隔）

due になった schedule は `createRunWithQueries(..., "scheduled", &scheduleID)` で Run を作るだけで、**manual Run と完全に同じ outbox 経路**を通ります。同一 schedule に pending/processing の run があれば skip します。

---

## 5. プレビューと実行（Run）の違い

> 本章が **Preview / Run の差分の正典**です。§3（速さ）・§4（重い処理）で触れた論点（subgraph 限定・ノードキャッシュ・outbox 非同期）も、対象・データ量・永続化・キャッシュ・API の観点で以下の表に集約しています。

プレビューと Run は **同じ compiler / executor を共有** しますが、目的・対象 graph・データ量・永続化・ API の振る舞いが異なります。設計中はプレビュー、確定後は Run、という使い分けになっています。

### 目的

| | Preview | Run（本番実行） |
|---|---------|----------------|
| **目的** | 設計中に「この node までの結果が期待どおりか」を確認する | output Work table を作り、Dataset / lineage / medallion に載せる |
| **典型用途** | normalize の確認、OCR 後の列確認、join キーの検証 | 定期バッチ、本番データ更新、下流分析の入力作成 |

Preview は Run を待たずに試行錯誤するための機能です。Run は HTTP レスポンス時点では処理完了しません。

### 対象 graph とバリデーション

| | Preview | Run |
|---|---------|-----|
| **graph の出所** | 未保存 **draft graph**（`PreviewDraft`）または保存済み version（`Preview`） | **published version のみ**（`RequestRun`） |
| **Publish 要否** | 不要（draft のまま実行可） | 必須。`published_version_id` と一致しない version は `ErrDataPipelineVersionUnpublished` |
| **validation** | `validateDataPipelinePreviewGraph` — output node **不要** | `validateDataPipelineGraph` — output node **必須**、output config も検証 |
| **実行範囲** | 選択 node とその **上流 subgraph のみ**（`dataPipelinePreviewSubgraph`） | **graph 全体**（全 output node ごとに実行） |

draft 中は output node を置いていなくても、途中 node のプレビューは可能です。Run 作成時は publish 済みの完全な graph が必要です。

### API・応答モデル

| | Preview | Run |
|---|---------|-----|
| **エンドポイント例** | `PreviewDraft` / `Preview` | `createDataPipelineRun` → `RequestRun` |
| **HTTP 応答** | 同期。最大 100 行 + 列定義をその場で返す | run record（`pending`）だけ返し、処理は後続 |
| **非同期処理** | なし（Hybrid でも同一リクエスト内で完結） | outbox `data_pipeline.run_requested` → `HandleRunRequested` |
| **進捗確認** | loading 状態のみ | `data_pipeline_runs` / `run_steps` をポーリング（FE は 4 秒間隔） |
| **権限** | `DataActionPreview` | `DataActionRun` + 入力 dataset 権限 + `DataActionCreateWorkTable`（output あり時） |

### データ量と SQL の違い

| | Preview | Run |
|---|---------|-----|
| **返却行数** | デフォルト **100 行**（`LIMIT`、上限超過時も 100 に丸め） | 全件 |
| **構造化 path** | 1 本の `WITH ... SELECT * ... LIMIT 100` | output ごとに `CREATE TABLE ... AS SELECT`（`LIMIT` なし） |
| **Hybrid path（LLM 等）** | upstream を `maxRows` 等で制限しつつ materialize | 全行を materialize |
| **transform の sort** | preview 用 compile では sort を含む | run 用 compile では `omitSort=true` で sort step を passthrough（大規模 run のコスト抑制） |

構造化 graph では ClickHouse が 1 クエリで upstream から selected node までを評価します。Run では output node までの **全 DAG** を評価し、結果を Work table サイズで書き出します。

### ClickHouse 上の成果物

| | Preview | Run |
|---|---------|-----|
| **中間テーブル prefix** | `__dp_preview_...` | `__dp_node_...`（Hybrid 中間）、`__dp_stage_...`（output 直前） |
| **最終テーブル** | 作らない（preview rows を API レスポンスで返すだけ） | output node の `tableName` 等で **managed Work table** に promote |
| **中間テーブルの寿命** | Hybrid preview は正常系で `defer` 削除。backend キャッシュ利用時は TTL 管理 | Hybrid run の node 中間 table は output 処理後に drop |
| **Work table 登録** | なし | Dataset service 経由で登録 → lineage / medallion に反映 |
| **OCR reason タグ** | `data_pipeline_preview` | `data_pipeline` |

プレビュー結果は「消えてよい」アドホックデータです。Run 成果物は tenant work database 上の正式な Work table です。

### メタデータ・監査

| | Preview | Run |
|---|---------|-----|
| **DB 記録** | 原則なし（結果は FE store にキャッシュ） | `data_pipeline_runs`, `data_pipeline_run_steps`, `data_pipeline_run_outputs` |
| **step 単位 status** | なし | pending → processing → completed / failed |
| **error sample / row count** | API エラーのみ | run / step / output ごとに永続化 |
| **audit / medallion** | なし | run 完了時に audit / medallion catalog へ記録 |
| **human_review 等** | preview 中は review item を永続化しない | Run 完了時に `persistDataPipelineReviewItems` |

### キャッシュ

| | Preview | Run |
|---|---------|-----|
| **フロント** | `graphSignature + nodeId` ごとに結果キャッシュ、350ms debounce | なし |
| **バックエンド（Hybrid）** | 同一 actor / graph / source / policy で **node 単位 materialize 再利用** | なし（毎 run フル実行） |

連続プレビュー（node 3 → 4 → 5）では upstream の OCR / LLM を再実行しません。Run は常にフル実行です。

### 処理フロー（並べて見る）

**Preview**

```text
PreviewDraft / Preview
  → dataPipelinePreviewSubgraph（選択 node の上流だけ）
  → validateDataPipelinePreviewGraph
  → checkGraphInputPermissions
  → acquireRunExecutionLock（tenant 単位、Run と排他）
  → dataPipelineGraphNeedsHybrid?
      false: compilePreviewSelect → ClickHouse SELECT ... LIMIT 100
      true:  previewHybridGraph
             → executeHybridGraph（node キャッシュあり）
             → SELECT * FROM materialized table LIMIT 100
             → 中間 table cleanup（キャッシュ未使用時）
  → 100 行 + columns を HTTP レスポンス
```

**Run**

```text
createDataPipelineRun
  → RequestRun（published version のみ）
  → validateDataPipelineGraph（output 必須）
  → data_pipeline_runs insert（pending）
  → outbox data_pipeline.run_requested enqueue
  → HTTP 200 で run record（pending）を返却

（非同期）HandleRunRequested
  → run steps / outputs レコード作成
  → executeRun
      structured: compileRunSelect（omitSort）→ __dp_stage_... → rename → Work table 登録
      hybrid:     executeHybridGraph（キャッシュなし）→ __dp_stage_... → Work table 登録
  → step / output / run を complete or fail
  → audit / medallion 記録
```

Schedule も Run と同じ executor に入ります。Schedule 自体はデータを処理せず、due 時刻に `createRunWithQueries` で Run を作るだけです。

### 使い分けの目安

- **設定を変えた直後** → Preview（保存前 draft でも可）
- **OCR / LLM の出力品質を確認** → Preview（重い step は手動。連続 preview ではキャッシュが効く）
- **下流 Dataset や BI に載せたい** → Publish → Run
- **定期更新** → Publish → Schedule（内部では Run と同じ）

プレビュー結果が Run 結果と **完全一致するとは限りません**。件数制限、`omitSort`、Hybrid の `maxRows`、preview キャッシュの有無などにより、Run では見えない差分が出る場合があります。最終確認は publish 後の Run で行います。

---

## 6. まとめ

| 質問 | 答え |
|------|------|
| **仕組みは？** | UI/Backend 同型の graph JSON（§1.1）→ validation → compiler が「ノード = 1 CTE / 中間テーブル」に変換（§2.2）→ ClickHouse |
| **プレビューが速いのは？** | 祖先 subgraph 限定 + 選択ノードで CTE 打ち切り + LIMIT 100 の SQL 1 発（構造化）+ ノード単位 in-memory キャッシュ 30 分（Hybrid）+ FE キャッシュ/350ms debounce + tenant 実行ロック（§3） |
| **プレビューと Run の違いは？** | §5 参照。draft / subgraph / LIMIT 100 / 非永続 vs published / 全 graph / 全件 / Work table |
| **LLM 等の重い処理は？** | 非同期境界は Run 単位の outbox イベント 1 個。worker は 5 秒ポーリング・最大 8 回 retry・dead letter。Run 内部の LLM/OCR は **逐次・同期**（並列/レート制限なし、`maxRows` 既定 1000）（§4） |
| **順番を気にしなくていいのは？** | `position` は見た目専用。実行順はエッジ DAG を Kahn 法で決定し、各ノードを 1 CTE 化して名前参照するため split→join→再 split が自由（§2）。ただし join の left/right は **エッジ追加順**（§2.3） |
| **DuckDB / SQLite / PG 18 でも可能？** | §7 参照。DAG モデルは engine 非依存。現行 SQL / storage は ClickHouse 前提 |
| **入力と出力は？** | §8 参照。Dataset / Work table / Drive file → managed Work table（Gold 等は後段） |
| **外部 I/O 拡張の方針は？** | §9 参照。Connector + Work table ハブ、段階的ロードマップ |
| **外部と直結せず HaoHao に一旦置く？** | §10 参照。**強い product 方針**。ingest → process → deliver の三層 |
| **業界では何と呼ぶ？** | §10.10 参照。**Medallion + Landing Zone + Data Platform** が近い |
| **修正は学習されて賢くなる？** | §11 参照。人手レビューのキュー化までは実装済み。**自動学習ループは未実装（拡張は現実的）** |

要するに、UI は **「データフローの設計図（DAG）」** を描くツールで、実行エンジンは **依存関係グラフをコンパイルして ClickHouse / LLM を順に回す** もの、プレビューはその **縮小版（100 行・キャッシュ付き）**、Run は **非同期バッチ** という三層構造になっています。

---

## 7. 実行エンジン代替可能性（ClickHouse vs DuckDB / SQLite / PostgreSQL 18）

> **区分: 設計評価（未実装の検討）**。本章は「現行は ClickHouse だが他エンジンでも成立するか」という設計上の評価です。現行実装は ClickHouse 前提（§7.2）であり、ここで述べる DuckDB / SQLite / PostgreSQL 対応は実装されていません。

パイプライン UI の **DAG モデル・Preview / Run 分離・outbox 非同期・Hybrid materialize** は、実行エンジンに ClickHouse が必須という意味ではありません。一方、現行 HaoHao 実装は ClickHouse 向け SQL と storage 前提で書かれており、エンジン差し替えには **compiler / executor の dialect 抽象化** と **データ配置の見直し** が必要です。

### 7.1 エンジン非依存な部分（どの DB でも同様に可能）

次の概念は RDBMS / OLAP エンジンに依存しません。

| レイヤ | 内容 |
|--------|------|
| **UI / graph contract** | Vue Flow の nodes / edges JSON、validation（DAG acyclic、join/union 制約） |
| **実行順序** | エッジ依存のトポロジカルソート |
| **Preview スコープ** | 選択 node の upstream subgraph のみ実行 |
| **Preview vs Run** | 同期・LIMIT 100・非永続 vs 非同期・全件・Work table 永続化 |
| **Hybrid パターン** | SQL だけで書けない step を中間テーブルへ materialize → 後続 step が参照 |
| **重い外部処理** | OCR / LLM は DB 外の service 呼び出し（エンジン非依存） |
| **Run オーケストレーション** | PostgreSQL metadata + outbox + worker |

つまり「ノードとエッジで処理の流れを組み、Preview で試し、Run で確定する」という **プロダクト設計そのもの** は DuckDB / SQLite / PostgreSQL 18 でも再現可能です。

### 7.2 現行実装が ClickHouse 前提な部分

`backend/internal/service/data_pipeline_compile.go` 等は、標準 SQL だけでなく ClickHouse 方言に依存しています。

| カテゴリ | 例 |
|----------|-----|
| **テーブル DDL** | `ENGINE = MergeTree ORDER BY ...` |
| **JOIN 方言** | `INNER ALL JOIN` / `LEFT ANY JOIN`（PostgreSQL / SQLite には無い） |
| **型変換・文字列** | `toString`, `toInt64OrNull`, `lowerUTF8`, `trimBoth` |
| **日時** | `parseDateTimeBestEffort`, `toDateOrNull` |
| **集計・プロファイル** | `countIf`, `uniqExact`, `count()` |
| **ハッシュ** | `cityHash64`（SCD2 の change hash 等） |
| **正規表現** | `replaceRegexpAll`, `match` |
| **実行統計** | `system.query_log` 参照 |
| **データ配置** | tenant work database、Dataset の raw table が ClickHouse 上 |

エンジンを替える場合、compiler に **dialect backend**（関数・JOIN・DDL の emit 先）を設け、Work table / Dataset の read/write 先も合わせて変更する必要があります。

### 7.3 エンジン別の適性

#### 総合比較

| 観点 | ClickHouse（現行） | DuckDB | SQLite | PostgreSQL 18 |
|------|-------------------|--------|--------|---------------|
| **DAG + Preview / Run モデル** | ◎ 実装済 | ◎ 可能 | ○ 小規模のみ | ◎ 可能 |
| **構造化 Preview（CTE + LIMIT 100）** | ◎ | ◎ | ○ | ○〜◎ |
| **構造化 Run（全件 CTAS）** | ◎ 大規模向け | △ 単一ノード上限 | ✗ 非推奨 | △ 中規模まで |
| **Hybrid materialize** | ◎ | ◎ | ○ 小サンプルのみ | ◎ |
| **インタラクティブ Preview 速度** | ○ | ◎（in-process / 列指向） | ◎（極小データ） | ○ |
| **マルチテナント分析基盤** | ◎ | △ | ✗ | △ |
| **既存 HaoHao との整合** | ◎ Dataset/Work table 統合済 | △ 別 runtime 追加 | ✗ 本番 storage として不適 | △ メタデータ DB と役割分担 |

凡例: ◎ 向いている / ○ 条件付きで可能 / △ 限定的 / ✗ 本番用途には不向き

---

#### DuckDB

**結論: Preview（および小〜中規模 Run）には非常に向く。大規模本番 Run の単独置き換えは限定的。**

| 可能なこと | 詳細 |
|------------|------|
| CTE チェーン Preview | `WITH ... SELECT ... LIMIT 100` は標準的にサポート |
| Hybrid materialize | `CREATE TABLE ... AS SELECT`、temp table、Parquet / CSV 直読み |
| 高速 Preview | in-process（`:memory:` や file-backed）で試行錯誤向き |
| 二層 runtime | `docs/data-pipeline/gcp-unstructured-data-pipeline-architecture.md` が推奨する **Preview=DuckDB / Run=BigQuery（または ClickHouse）** と同型 |

| 注意点 | 詳細 |
|--------|------|
| 大規模 Run | 分散・レプリケーション・tenant 単位の巨大 Work table 管理は ClickHouse より弱い |
| SQL 方言 | 現行 compiler の ClickHouse 関数は DuckDB 用に書き換えが必要（`regexp_replace` / `hash` / 標準 JOIN 等） |
| 入力データ | 現行の ClickHouse Dataset をそのまま読めない。Preview 用 **sample / Parquet slice** を事前に用意する設計が現実的 |

HaoHao 文脈では、DuckDB は **Preview runtime の追加** として最も自然な選択肢です。Run は ClickHouse のまま、という **デュアルエンジン** がコストと UX のバランスが良いです。

---

#### SQLite

**結論: デモ・単体テスト・極小サンプル Preview なら可能。本番パイプライン engine としては非推奨。**

| 可能なこと | 詳細 |
|------------|------|
| DAG 実行モデル | CTE（3.8.3+）、`CREATE TABLE AS`、temp table で同型の compiler は組める |
| ローカル Preview | 組み込み DB として CI / オフライン開発向き |

| 向かないこと | 詳細 |
|--------------|------|
| 本番 Run | 書き込みロック、単一ファイル、大容量非向け |
| マルチテナント並行 | 同時 Run / Preview が競合しやすい |
| 分析関数 | `countIf` / `uniqExact` / ClickHouse 系関数は自前実装 or 省略 |
| Work table 基盤 | HaoHao の tenant 分析層の置き換えにはならない |

「同様のことが可能か」に対しては **アーキテクチャの概念実証レベルでは Yes、プロダクション同等には No** です。

---

#### PostgreSQL 18

**結論: パイプライン executor として技術的には可能だが、HaoHao の「分析は ClickHouse」方針と scale 特性から、本番 Run の主 engine への全面置換は推奨しにくい。Preview や中規模 Work table には選択肢になる。**

| 可能なこと | 詳細 |
|------------|------|
| 標準 SQL pipeline | CTE、`CREATE TABLE ... AS SELECT`、window functions、通常の `INNER/LEFT JOIN` |
| Hybrid materialize | `TEMP TABLE` / `UNLOGGED TABLE` / schema 単位の中間テーブル |
| tenant 分離 | schema + RLS（既存メタデータ DB と親和性が高い） |
| PG 18 の恩恵 | Async I/O 等で **大きな sequential scan / CTAS** は改善するが、列指向 OLAP 専用 engine には及ばない |

| 注意点 | 詳細 |
|--------|------|
| 役割分担 | `docs/CONCEPT.md` — PostgreSQL は業務トランザクション、ClickHouse は分析層 |
| 負荷の分離 | 重い CTAS Run を PG 18 に載せると、outbox / auth / metadata クエリとリソース競合 |
| ClickHouse 方言 | `ALL JOIN` / `cityHash64` / `parseDateTimeBestEffort` 等は PG 関数へマッピングが必要 |
| 大規模 analytics | 億行級の join / aggregate / dedupe は ClickHouse / DuckDB より不利になりやすい |
| Preview 速度 | 100 行 Preview は可能だが、**full table に LIMIT 100 だけ付ける** 現行パターンでは中間 step の sort/join/dedupe コストは残る（DuckDB と同様、sample window 前提が望ましい） |

PostgreSQL 18 は **メタデータ・Run 履歴・outbox** には既に使われており、パイプライン **実行結果の永続先** として追加するなら「tenant ごと schema + 中規模 Work table」程度のスコープが現実的です。

---

### 7.4 Preview / Run ごとの向き不向き（まとめ）

| 用途 | ClickHouse | DuckDB | SQLite | PostgreSQL 18 |
|------|------------|--------|--------|---------------|
| **構造化 Preview** | ◎ 現行 | ◎ 推奨候補 | ○ 極小 | ○ |
| **Hybrid Preview（OCR/LLM）** | ◎ 現行 | ◎ sample 前提 | △ | ○ temp table |
| **構造化 Run（全件）** | ◎ | △ | ✗ | △ 中規模 |
| **Hybrid Run（全件）** | ◎ | △ | ✗ | △ |
| **Schedule / 定期バッチ** | ◎ | △ | ✗ | △ |

### 7.5 実装観点: エンジン差し替えに必要なもの

エンジンを増やす・替える場合、UI と graph contract はそのままに、次を抽象化する必要があります。

1. **SQL dialect emitter** — 関数・JOIN・識別子引用・DDL
2. **Materialize backend** — `CREATE TABLE AS` vs `CREATE UNLOGGED TABLE` vs in-memory DuckDB
3. **Input resolver** — Dataset / Work table の read 先（CH table / PG table / Parquet path）
4. **Output registrar** — Work table メタデータと physical table の対応
5. **Preview sample strategy** — full table に LIMIT だけ付けるか、事前 sample / row anchor window を切るか

OCR / LLM / outbox / run metadata はエンジンに依存しないため、**変更の中心は compiler + dataset storage 層** です。

### 7.6 結論

| 質問 | 答え |
|------|------|
| **DuckDB でも同様のことは可能？** | **はい。** 特に Preview / 試行錯誤 runtime として最適。Run は規模次第で ClickHouse 併用が現実的。 |
| **SQLite でも可能？** | **概念・小規模テストでは可能。** 本番の tenant 分析基盤・Run engine としては不可。 |
| **PostgreSQL 18 でも可能？** | **中規模までなら可能。** 標準 SQL との親和性は高いが、HaoHao の大規模分析 Run の主 engine 置換は scale / 役割分担上むずかしい。 |
| **UI / DAG / Preview vs Run の設計は？** | **どの engine でもそのまま使える。** 差分は SQL 生成と storage 層。 |

現行 HaoHao が ClickHouse を選んでいる理由は、パイプライン **モデル** そのものではなく、**tenant 単位の大規模 Work table・列指向集計・Dataset 統合** にあります。Preview だけ別 engine（DuckDB）に分離する案は、リポジトリ内ドキュメントとも整合的です。

---

## 8. 入力と出力（現状）

パイプラインの **入力** は `input` node（および `join` / `enrich_join` の副入力）で指定し、**出力** は `output` node で **tenant の managed Work table（ClickHouse）** に書き込みます。Dataset Gold・S3 export・外部 DB への直接出力は `output` node の責務外で、Work table 作成後の別 API / 機能で行います。

### 8.1 全体像

```text
【入力】
  Dataset (ClickHouse raw)     ─┐
  Work table (ClickHouse work) ─┼─→ input / join / enrich_join ─→ 処理 DAG ─→ output node
  Drive file (メタデータ→OCR)   ─┘

【出力（Run 成功時）】
  output node
    → ClickHouse: hh_t_{tenantId}_work.{tableName}
    → PostgreSQL: dataset_work_tables（managed Work table として登録）
    → lineage / medallion catalog / audit

【出力後の利用（パイプライン外）】
  Work table preview / export
  Gold publication（POST .../gold-publications）
  別パイプラインの input（sourceKind=work_table）
  BI / Notebook 等
```

物理データは **ClickHouse**、Work table の public ID・displayName・lineage 等の **メタデータは PostgreSQL** にあります。

---

### 8.2 入力ソース（`input` node）

UI の Inspector では `sourceKind` に次の 3 種類を選べます（`frontend/src/components/DataPipelineInspector.vue`）。

| sourceKind | 説明 | config キー | 物理的な read 先 |
|------------|------|-------------|------------------|
| **`dataset`** | tenant の Dataset（取込済み tabular データ） | `datasetPublicId` | ClickHouse `{raw_database}.{raw_table}`（例: `hh_t_{tenantId}_raw.*`） |
| **`work_table`** | 既存の managed Work table | `workTablePublicId` | ClickHouse `{database}.{table}`（例: `hh_t_{tenantId}_work.*`） |
| **`drive_file`** | Drive 上のファイル（非構造化パイプライン） | `filePublicIds[]`（最大 50 件） | ファイル本体は Drive / OCR 経由。パイプライン内ではまず file メタ行を Hybrid materialize |

#### `dataset` / `work_table`（構造化 path）

- public ID は API 層で tenant 内レコードに解決し、compiler には **fully qualified table ref** だけ渡す（`resolveSource` in `data_pipeline_compile.go`）。
- Dataset は `dataset.RawDatabase` / `dataset.RawTable`、Work table は `workTable.Database` / `workTable.Table` を読む。
- 実行は `SELECT * FROM database.table` 相当から開始。

#### `drive_file`（Hybrid path）

- `filePublicIds` に Drive file の public ID を列挙。
- 最初の step で `file_public_id`, `file_name`, `mime_type`, `file_revision` 等の行テーブルを ClickHouse に materialize（`materializeDriveFileInput`）。
- 後続の `extract_text` 等が Drive OCR service を呼び、テキスト・layout を行データ化。
- **`drive_file` を含む graph は常に Hybrid 実行**（`dataPipelineGraphNeedsHybrid`）。
- Inspector では `driveInputMode`（files / spreadsheet / json）で Drive ファイルの選び方を切り替え可能。

#### 入力に関する制約

- graph には **input node が 1 個以上** 必要（複数 input による多源 join / union は可）。
- input node に upstream edge は付けられない。
- **同一 tenant 内** の Dataset / Work table のみ（cross-tenant / 外部 DB 直 read は不可）。
- v1 計画で **未対応** とされているもの: 外部 S3 / Parquet 直指定、任意 SQL input、外部 DB 接続（`docs/data-pipeline.md`）。

---

### 8.3 副入力（graph 内・graph 外の追加ソース）

| 取り込み方 | node | 入力の意味 |
|------------|------|------------|
| **graph 内 2 分支** | `join` | 上流 2 edge から来た **パイプライン内中間結果** を JOIN |
| **graph 内 2 分支以上** | `union` | 複数 branch の結果を `UNION ALL` |
| **外部 table 参照** | `enrich_join` | 主 stream 1 本 + **`rightSourceKind`** で Dataset または Work table を追加 JOIN |

`enrich_join` の右側:

- `rightSourceKind`: `dataset` または `work_table`（**`drive_file` は不可** — UI でも enrich 用 source から除外）
- `rightDatasetPublicId` / `rightWorkTablePublicId`
- v1 は `joinType: left` のみ、キー 1〜5 列

---

### 8.4 権限（入力・出力）

Preview / Run 前に `checkGraphInputPermissions` が走ります（`dataset` / `work_table` のみ明示チェック）。

| 操作 | 必要な権限（例） |
|------|------------------|
| Dataset 入力 | `DataActionView` + `DataActionQuery` on dataset |
| Work table 入力 | `DataActionView` + `DataActionQuery` on work table |
| Run（output あり） | 上記に加え `DataActionRun` on pipeline、`DataActionCreateWorkTable` |
| Preview | `DataActionPreview` on pipeline |

`drive_file` は graph validation / OCR 実行時に tenant 内 file の存在を確認しますが、input permission チェックの switch には含まれていません（Drive 側の OCR / file access で実質ガード）。

---

### 8.5 出力先（`output` node）

Run 成功時、**各 `output` node ごとに 1 つの managed Work table** が作成されます。1 run に複数 output node を置ける（`data_pipeline_run_outputs` に node 単位で記録）。

#### 設定項目（Inspector）

| config | 意味 |
|--------|------|
| `displayName` | UI 表示名。未指定時は table 名にフォールバック |
| `tableName` | ClickHouse 上の table 名（任意）。未指定・不正時は `dp_{runPublicId}_{nodeId}` 系を自動生成 |
| `writeMode` | `replace`（default）/ `append` / `scd2_merge` |
| `engine` | 現状 UI では `MergeTree` のみ |
| `orderBy` | MergeTree の ORDER BY。未指定時は先頭 1〜3 列 |
| `columns[]` | 出力列の選択・rename・cast（`compileOutput`） |
| `scd2_merge` 系 | `uniqueKeys`, `validFromColumn`, `deleteDetection`, `scd2MergePolicy` 等 |

#### 物理書き込みフロー（Run）

```text
compileRunSelect（output までの SQL）
  → CREATE TABLE hh_t_{tenant}_work.__dp_stage_{run}_{node} AS ...
  → promoteDataPipelineOutputTable（replace / append / scd2_merge）
  → hh_t_{tenant}_work.{tableName} が確定
  → registerDatasetWorkTableForRef → PostgreSQL dataset_work_tables
  → OpenFGA owner tuple（Run 実行者）
  → medallion / audit 記録
```

- **tenant work database**: `hh_t_{tenantId}_work`（`datasetWorkDatabaseName`）
- Hybrid run では output 直前まで `__dp_node_...` 中間 table を経由。

#### Preview 時の「出力」

Preview は **Work table を作りません**。選択 node の結果を **最大 100 行** API レスポンスで返すだけです。Hybrid preview の中間 table（`__dp_preview_...`）は一時的で、キャッシュ TTL 後または defer で削除されます。

---

### 8.6 出力後にできること（パイプラインの外）

`output` node が作るのは **managed Work table** までです。それ以降は HaoHao の既存 Dataset 機能を使います。

| 利用 | 経路 |
|------|------|
| **プレビュー・SQL 探索** | Work table preview API / Dataset UI |
| **別パイプラインの入力** | 新 graph の `input` で `sourceKind=work_table` |
| **Gold publication** | `POST /api/v1/dataset-work-tables/{workTablePublicId}/gold-publications` |
| **lineage / medallion** | Run 完了時に自動記録。Gold detail から source run を逆引き可能（lineage の詳細は §8.9） |
| **export** | Work table export 系 API |
| **human_review 成果** | Run 完了時 `persistDataPipelineReviewItems`（review queue） |

**直接出力できないもの（現状）:**

- Dataset raw table への in-place 上書き
- Gold table（`hh_t_{tenant}_gold`）への直接 write（Gold は publication フロー経由）
- S3 / 外部 DWH / 任意 REST endpoint（`output` node 未実装。Work table 後段で対応）

---

### 8.7 典型パターン

**構造化 ETL**

```text
input(dataset) → clean → normalize → join(← input(work_table)) → output
```

**非構造化（Drive OCR + LLM）**

```text
input(drive_file) → extract_text → llm_extract_fields → confidence_gate → output
```

**SCD2 履歴**

```text
input(dataset) → snapshot_scd2 → output(writeMode=scd2_merge, tableName=dim_customer)
```

**分岐・合流**

```text
input → route_by_condition → branch A → clean ─┐
                    └→ branch B → normalize ─┼→ union → output
```

---

### 8.8 実装参照

| 関心 | ファイル |
|------|----------|
| input 解決（dataset / work_table） | `backend/internal/service/data_pipeline_compile.go` — `resolveInputSource`, `resolveSource` |
| drive_file materialize | `backend/internal/service/data_pipeline_unstructured.go` — `materializeDriveFileInput` |
| output 書き込み・promote | `data_pipeline_compile.go` — `executeRun`, `promoteDataPipelineOutputTable` |
| Work table 登録 | `backend/internal/service/dataset_service.go` — `registerDatasetWorkTableForRef` |
| 権限 | `data_pipeline_service.go` — `checkGraphInputPermissions`, `RequestRun` |
| UI 入力/出力設定 | `frontend/src/components/DataPipelineInspector.vue` |

---

### 8.9 データリネージ（lineage）とは

> **区分: 現行実装**。lineage は dataset 機能の一部として実装済みで、パイプライン Run はその「来歴グラフ」に乗ります。

#### ひとことで言うと

**lineage（リネージ／来歴）= 「このデータはどこから来て、どこへ行ったか」を表すグラフ** です。ノード（Dataset / Work table / Query job / Gold table など）とエッジ（`source_dataset` / `query_created_work_table` / `gold_publish` など）で、データの流れを **上流（どの入力から作られたか）** と **下流（どこで使われ・配信されたか）** の両方向にたどれます。

パイプライン文脈では、Run が作った Work table を起点に「元の Dataset（raw）→ パイプライン Work table → Gold publication / export」という鎖を可視化・逆引きできる仕組みを指します。

実装: `backend/internal/service/dataset_lineage.go`（自動）/ `dataset_lineage_v2.go`（永続）

```mermaid
flowchart LR
  subgraph UP[上流 upstream]
    DS["Dataset (raw)<br/>resource"]
  end
  subgraph CORE[起点 root]
    WT["Work table<br/>(パイプライン output)<br/>resource"]
  end
  subgraph DOWN[下流 downstream]
    GOLD["Gold publication<br/>resource"]
    EXP["Export<br/>CSV/JSON/Parquet"]
    PROMO["promoted Dataset"]
  end

  DS -- "source_dataset" --> WT
  QJ["Query job"] -. "query_created_work_table" .-> WT
  WT -- "gold_publish" --> GOLD
  WT -- "work_table_export" --> EXP
  WT -- "promoted_dataset" --> PROMO

  %% 列レベル（parser）/ 手動（manual）の重ね合わせ
  COL1["col: amount"]:::col -- "column_derives" --> COL2["col: total"]:::col

  classDef col fill:#eef,stroke:#88a,stroke-dasharray:3 3;
```

- 実線エッジ = `metadata`（DB 参照関係から自動構築）。
- 点線 `column_derives` = `parser`（SQL 解析による列レベル導出）。
- `manual` ノード/エッジは人が UI で重ね描きしたもの（上図では省略）。
- 上図は lineage 一般の例です。**パイプライン出力 Work table の上流リンクは自動では付かない**点に注意（理由は後述「パイプライン Run との接点」）。

#### パイプライングラフとの違い（スコープが違う）

**「パイプライングラフを見れば流れは分かるのでは？」は半分正解で、半分は別物です。** パイプライングラフ（§1・§2）と lineage は、見ているレイヤとスコープが違います。

| | パイプライングラフ（DAG） | lineage（来歴グラフ） |
|---|--------------------------|----------------------|
| **ノードの意味** | 処理 **ステップ**（input / clean / join / llm_extract_fields / output） | データ **資産**（Dataset / Work table / Query job / Gold / export / 列） |
| **エッジの意味** | ステップ間の **実行依存** | 資産間の **由来関係**（source_dataset / gold_publish / column_derives 等） |
| **スコープ** | **1 つのパイプライン（1 version）の内部** | **テナント全体**のデータ資産。複数パイプライン＋アドホック SQL＋export＋Gold＋sync をまたぐ |
| **答える問い** | この 1 本の出力を **どう作るか**（どの処理を・どの順で） | この資産が **どこから来て・どこへ流れたか**（プラットフォーム全体で） |
| **粒度** | ステップ単位（列レベルの追跡は持たない） | リソース単位 + **列レベル**（parser が SQL から抽出） |
| **時間軸** | 設計図（design）。何度でも実行される **レシピ** | 実在する資産と、その実現された **来歴** |
| **パイプライン外の対象** | 対象外（パイプライン内だけ） | アドホック SQL クエリ・手動 Dataset・export・sync など **パイプラインを使わずに作られた資産も含む** |

ポイントは次の 3 つです。

1. **ズームの方向が逆**。パイプライングラフは「1 つの変換の **中** をズームイン」（clean→normalize→join…の手順）。lineage は「資産同士のつながりを **ズームアウト**」して俯瞰します。lineage から見ると、**1 本のパイプライン全体は「入力資産 → 出力 Work table」という 1 区間に畳まれ**、内部の clean/normalize/join の手順は見えません。逆にパイプライングラフからは、出力がその後 Gold 化・export・別パイプラインの入力に使われたかは見えません。
2. **パイプラインの境界を越える**。パイプライン A の出力 Work table が、別パイプライン B の入力になり、アドホック SQL で参照され、Gold に publish され、CSV に export される——この **横断的なつながり**は、A のパイプライングラフには一切現れません。lineage はこれら全部を 1 枚のグラフで繋ぎます。
3. **パイプライン以外の出自も扱う**。lineage のノードには `dataset_query_job`（手動 SQL）・`dataset_sync_job`・`export` などがあり、**パイプラインを通っていない資産**も来歴に乗ります。

ひとことで言えば、**パイプライングラフ = 1 つのレシピ（材料→手順→料理）**、**lineage = 厨房全体の食材・料理の流通マップ**で、1 つのレシピはその中の 1 本の矢印に過ぎません。両者は **補完関係**（zoom-in / zoom-out）です。

#### なぜ重要か

| 用途 | 説明 |
|------|------|
| **影響範囲調査** | ある Dataset を変更/削除すると、どの Work table・Gold・export が壊れるかを下流方向で確認 |
| **デバッグ・原因追跡** | 出力がおかしいとき、上流方向に遡って「どの入力・どのクエリ・どの列由来か」を特定 |
| **監査・コンプライアンス** | データの出所と加工経路を証跡として残す（個人情報の流れの説明等） |
| **Gold の逆引き** | Gold publication から source work table → source run へ遡れる（§8.6） |
| **再実行・移行** | どの入力から再生成すればよいかが明確になる（§10 の staging-first とも整合） |

#### 3 つのソース（lineage の作られ方）

lineage のノード/エッジには `sourceKind` があり、**生成のされ方が 3 種類** あります。

| sourceKind | 作られ方 | 永続化 | confidence | 例 |
|------------|----------|--------|------------|-----|
| **`metadata`** | DB 上の参照関係から **クエリ時に自動構築**（`source_dataset_id` / `created_from_query_job_id` / `source_work_table_id` / gold publication / export / sync job をたどる） | しない（毎回その場で計算） | `metadata` | raw Dataset → Work table → Gold の標準的な鎖 |
| **`parser`** | Query job の **SQL を構文解析**して table 参照・列導出を抽出（ClickHouse SQL パーサ） | する（change set として保存） | `parser_exact` / `parser_partial` | `SELECT a.x FROM t1 a JOIN t2 b` から列レベルの導出エッジ |
| **`manual`** | 人が **UI で手描き・編集**した依存関係 | する（change set として保存） | `manual` | 自動検出できない外部依存を補足 |

`metadata` は「現在の DB 状態」から都度組み立てるため常に最新で、保存されません。`parser` / `manual` は **change set（後述）** として永続化し、`metadata` グラフに **マージ** されて返ります（`mergePersistedLineage`）。

#### 粒度（level）

| level | 内容 |
|-------|------|
| **table** | リソース単位（Dataset / Work table / Query job / Gold 等）の繋がりだけ（デフォルト） |
| **column** | 列レベルの導出（`column_derives`）まで含む。`parser` が SQL から抽出 |
| **both** | 両方 |

#### データモデル（永続側）

実装: `db/migrations/0034_dataset_lineage_v2.up.sql`

| テーブル | 役割 |
|----------|------|
| `dataset_lineage_change_sets` | lineage の編集単位。`status`: `draft` → `published` → （古いものは）`archived` / `rejected`。root リソースと `source_kind`（parser/manual）を持つ |
| `dataset_lineage_nodes` | change set 内のノード。`node_kind`: `resource` / `column` / `custom`。`resource_type`・`resource_public_id`・`column_name`・`position` 等 |
| `dataset_lineage_edges` | change set 内のエッジ。`relation_type`・`confidence`・`expression`（列導出式）。**自己ループ不可**・**非循環必須**（`ensureLineageAcyclic`） |
| `dataset_lineage_parse_runs` | SQL パース実行の記録（`table_ref_count` / `column_edge_count` / status） |

永続グラフの上限はノード 200・エッジ 400（`datasetLineageMaxPersistedNodes/Edges`）。

#### ノード種別・リソース種別・リレーション種別

| 区分 | 値（抜粋） |
|------|-----------|
| **node_kind** | `resource`（テーブル等の実体）/ `column`（列）/ `custom`（未解決・手動の箱） |
| **resource_type** | `dataset`, `dataset_work_table`, `dataset_query_job`, `gold_table`, `dataset_work_table_export`, `dataset_work_table_export_schedule`, `dataset_sync_job`, `custom` |
| **relation_type** | `source_dataset`, `promoted_dataset`, `query_input`, `query_created_work_table`, `gold_publish`, `work_table_export`, `export_schedule`, `column_derives`, `manual_dependency` 等 |

#### パイプライン Run との接点（現状の重要な注意点）

ここは誤解されやすいので正確に書きます。**パイプラインの「入力 → 出力 Work table」という資産レベルの来歴は、`dataset_lineage`（§8.9 の本体）ではなく medallion カタログに記録されます。**

- Run が output node から Work table を作るとき、`registerDatasetWorkTableForRef(ctx, …, nil, nil, …)` と **source 参照を `nil` で登録**します（実装: `data_pipeline_compile.go` / `data_pipeline_unstructured.go`）。つまり Work table 行に `source_dataset_id` / `created_from_query_job_id` は **入りません**。
- そのため `dataset_lineage` の `metadata` ビルダーは、**パイプライン入力 → 出力 Work table の上流エッジを自動では描きません**（このエッジが自動で付くのは、アドホック Query job が作った Work table や、Dataset から promote した Work table のように source 参照を持つケース）。
- 一方、Run 完了時に `recordMedallionRun` → `RecordPipelineRun` が **source 資産（dataset / work_table）→ target 資産（work_table）** を medallion カタログに記録します（実装: `data_pipeline_service.go`）。**パイプラインの資産レベル来歴はこちらが正典**です。
- 出力 Work table の **下流**（`work table → Gold publication / export / promoted dataset / sync`）は、それらが Work table を ID 参照するため `dataset_lineage` の `metadata` にも現れます。

```mermaid
sequenceDiagram
    participant R as Pipeline Run
    participant CH as ClickHouse
    participant PG as PostgreSQL
    participant M as Medallion catalog
    participant L as dataset_lineage builder

    R->>CH: output node → Work table を作成
    R->>PG: registerDatasetWorkTableForRef(source=nil, queryJob=nil)
    Note over PG: source 参照は付かない
    R->>M: recordMedallionRun<br/>source(dataset/work_table) → target(work_table)
    Note over M: 入力→出力の資産来歴は<br/>medallion が保持
    L->>PG: GetWorkTableLineage（後から）
    Note over L: 上流(入力→出力)は自動では出ない<br/>下流(Gold/export等)は出る
```

> まとめると、パイプラインの「どの入力からこの出力ができたか」を資産レベルで追うのは **medallion カタログ**、出力 Work table から先の流れ（Gold/export 等）は **dataset_lineage**、そしてパイプライン内部の処理手順は **パイプライングラフ**、という 3 層で見ます。`source_dataset_id` 等による `dataset_lineage` 上流自動リンクを **パイプライン出力にも付けるかどうかは将来の改善余地**です。

#### 「正確な流れは見えるのか？」（どこで何が見えるか）

**見えなくなるわけではありません。** 入力→処理→出力→配信の流れは**追跡可能**です。ただし **1 つの `dataset_lineage` グラフに統合されておらず、3 つの場所に分かれている**のが現状です。

| 知りたいこと | どこで見えるか | 完全性 |
|--------------|----------------|--------|
| パイプライン内部の処理手順（clean/join/…の順序） | **パイプライングラフ**（version の graph） | ◎ 完全 |
| この出力がどの入力から作られたか（全入力含む） | **パイプライングラフの input ノード**（`datasetPublicId` / `workTablePublicId`）＋ `data_pipeline_run_outputs` | ◎ 完全（全 input が見える） |
| Run 単位の入力→出力 資産来歴 | **medallion カタログ**（`RecordPipelineRun`） | △ **主入力のみ**（後述） |
| 出力 Work table から先（Gold / export / promote / sync） | **dataset_lineage**（`metadata` 自動） | ◎ |
| 出力 Work table の **上流**（入力 Dataset）を lineage グラフ上で | dataset_lineage では **自動では出ない**（manual 追記すれば可） | ✗ 自動なし |

**つまり「正確な流れが完全に見えない」のではなく、「1 枚の lineage 図には自動で繋がらない」** という話です。事実関係はパイプライングラフ＋run records に完全に残っています。

##### 多入力（join / union）での注意

medallion に記録される source は `compiled.Source`＝**主入力（join なら左側 `upstreams[0]` をたどった最初の input）1 つだけ**です（実装: `recordMedallionRun` が単一 source を渡す）。そのため **join / union / enrich_join で複数入力を結合したパイプラインでは、medallion 来歴に現れるのは主入力のみ**で、副入力は現れません。

> 複数入力を含む完全な入力集合を確実に知りたい場合は、**パイプライングラフの input / join / enrich_join ノード**（§8.2・§8.3）を見るのが正典です。資産レベル来歴（medallion）と lineage グラフ上流自動リンクの拡充（全入力の記録）は、いずれも将来の改善余地です。

#### API と取得オプション

実装: `GetDatasetLineage` / `GetWorkTableLineage` / `GetGoldPublicationLineage` / `GetQueryJobLineage`、SQL パースは `ParseQueryJobLineage`

| オプション | 値 | 既定 |
|------------|-----|------|
| `direction` | `upstream` / `downstream` / `both` | `both` |
| `depth` | 1〜2（上限 2） | 1 |
| `level` | `table` / `column` / `both` | `table` |
| `sources` | `metadata` / `parser` / `manual` の組み合わせ | 全部 |
| `includeHistory` | export / sync 等の履歴ノードを含めるか | false |
| `changeSetPublicId` | 特定 change set だけを見る | - |

change set の編集フローは **draft で `SaveLineageChangeSetGraph` → `PublishLineageChangeSet`**（publish 時に同 root の旧 published を `archived` 化）→ 必要なら `RejectLineageChangeSet`。publish 前に非循環チェックが入ります。

```mermaid
stateDiagram-v2
    [*] --> draft: CreateLineageChangeSet
    draft --> draft: SaveLineageChangeSetGraph<br/>(nodes/edges を編集・非循環チェック)
    draft --> published: PublishLineageChangeSet<br/>(非循環チェック → 旧 published を archived 化)
    draft --> rejected: RejectLineageChangeSet
    published --> archived: 同 root の新 publish 時に自動
    rejected --> [*]
    archived --> [*]
```

`parser` ソースは `ParseQueryJobLineage` が draft の change set を自動生成し、その場でグラフを保存します。`manual` は人が draft を編集して publish します。

#### medallion との違い（混同しやすい）

- **lineage** = データ間の **来歴グラフ**（どこから来てどこへ行ったか）。
- **medallion** = Bronze / Silver / Gold の **品質段階の分類**（§10.10）。

両者は別概念ですが、Run 完了時にどちらも記録され、Gold 詳細から source を逆引きする導線で組み合わさります（§8.6 の「lineage / medallion」行）。

#### 実装参照

| 関心 | ファイル / 関数 |
|------|----------------|
| 自動（metadata）lineage 構築 | `backend/internal/service/dataset_lineage.go` — `GetWorkTableLineage`, `datasetLineageBuilder` |
| 永続（parser / manual）+ マージ | `backend/internal/service/dataset_lineage_v2.go` — `mergePersistedLineage`, `SaveLineageChangeSetGraph`, `PublishLineageChangeSet` |
| SQL パース → 列リネージ | `dataset_lineage_v2.go` — `ParseQueryJobLineage`, `parseQueryJobLineage` |
| 非循環チェック | `dataset_lineage_v2.go` — `ensureLineageAcyclic` |
| DB スキーマ | `db/migrations/0034_dataset_lineage_v2.up.sql` |
| API | `backend/internal/api/datasets.go`, `dataset_gold_publications.go` |

---

## 9. 外部 I/O 拡張提案の評価（将来機能）

> **区分: 将来構想・提案（未実装）**。本章で扱う外部 connector（GCS / S3 / BigQuery / 外部 PostgreSQL / Google Drive / Box）や通知ルールは、現時点では実装されていません。§8 の現行入出力（Dataset / Work table / HaoHao Drive）との差分として読んでください。

本章は、入力・出力を外部システムへ広げる機能提案に対する **設計上の評価** と **推奨ロードマップ** をまとめたものです。現行実装（§8）との差分を意識し、すべてを `input` / `output` node に直結するのではなく、**Connector + Work table ハブ** として段階的に足す方針を推奨します。

### 9.1 提案一覧

| カテゴリ | 提案内容 |
|----------|----------|
| **入力ソース** | Google Cloud Storage、AWS S3、Google Drive、Box、BigQuery、PostgreSQL |
| **出力形式** | CSV、Excel、JSON 等の一般的フォーマット |
| **出力先** | ストレージパス指定、日時サフィックス（ログローテーション型）、BigQuery / PostgreSQL への insert・新規 table |
| **運用** | スケジュール複数、複数入力の結合（GCS CSV + BQ + PG）、品質/欠損/成功/失敗の分離保存、メール・Slack 通知 |

### 9.2 総評

| 観点 | 所感 |
|------|------|
| **方向性** | エンタープライズ ETL/ELT として自然。v1 計画で「外に出す」としていた領域（`docs/data-pipeline.md`）を埋める提案 |
| **最大の設計判断** | 外部 I/O を **パイプライン compiler に全部直書き** するか、**Connector 層 + Work table 正本** にするか |
| **推奨** | 後者。Run の正本は Work table（または tenant sandbox staging）に置き、GCS/S3/BQ/PG/ファイル出力は connector として追加 |

**§10 で述べる「Staging-first / Data Landing」** は、この推奨を product 方針として一段強く打ち出すものです。外部と直 read/write せず、**一旦 HaoHao 内にコピーしてから処理・配信する** モデルは、技術的にも訴求上も整合します。

現行 HaoHao は「**ClickHouse Work table をハブにした tenant 内データ処理**」です。外部システム直 read/write を一括で足すと、認証・Preview・lineage・retry・コスト・tenant 分離が一気に複雑になります。

```text
【推奨アーキテクチャ】

  External sources          Connector / staging        Existing pipeline
  ─────────────────         ───────────────────        ─────────────────
  GCS / S3 / BQ / PG   →    sample or full stage   →   DAG (join/clean/…)
  Google Drive / Box   →    temp rows in CH/BQ     →   quarantine / validate
                                                       ↓
  External sinks       ←    connector write phase  ←   output / branch outputs
  (GCS, BQ, PG, Slack)
```

---

### 9.3 現状ですでに近いもの（重複に注意）

提案の一部は **別の形で既に存在** します。新機能として設計する前に、既存機能の露出・UX 改善で足りるかを確認する価値があります。

| 提案 | 現状 |
|------|------|
| **品質・欠損の分離** | `validate`, `confidence_gate`, `quarantine`, `route_by_condition`, `human_review` |
| **成功/失敗の分離** | `quarantine`（`outputMode`: `pass_only` / `quarantine_only`）、複数 `output` node で branch ごとに別 Work table へ保存可能 |
| **定期実行** | `data_pipeline_schedules` あり。pipeline あたり **複数 schedule** を API / store 上で配列管理 |
| **CSV / JSON 出力** | Work table **export**（CSV / JSON / Parquet）+ export 用 schedule（`dataset_work_table_exports`） |
| **Google Drive 的入力** | HaoHao **Drive**（`drive_file`）+ OCR/LLM Hybrid path。**Google Drive API 直結ではない** |
| **S3** | 開発環境は SeaweedFS S3 互換。パイプライン input としては **未実装** |
| **複数入力の結合（graph 内）** | 複数 `input` + `join` / `union` / `enrich_join` で **モデルは対応済** |

---

### 9.4 入力ソース別の評価

#### Google Cloud Storage / AWS S3 — 優先度: 高

| | |
|---|---|
| **評価** | 実務で最も要望が多い類。**強く推奨** |
| **Preview** | full object を毎回読まない。`docs/data-pipeline/gcp-unstructured-data-pipeline-architecture.md` と同様、**sample window / Parquet slice / row anchor** 前提 |
| **実装案** | `sourceKind=object_storage`（または `gcs` / `s3`）+ `uri` / `glob` / `format`（csv, parquet, json, ndjson） |
| **認証** | tenant 単位の接続設定（Secret 管理、GCP SA / AWS IAM role 委譲） |
| **Run** | staging table（ClickHouse または一時 BQ table）へ取り込み → 以降は既存 DAG |

#### Google Drive / Box — 優先度: 中〜高（Phase 3）

| | |
|---|---|
| **評価** | **推奨**だが HaoHao Drive（`drive_file`）とは **別 connector** として設計 |
| **理由** | OAuth、folder 監視、revision、レート制限、Preview 用 file picker UX が必要 |
| **共通化** | 「クラウドファイル → 一時行テーブル」部分は Box / Google Drive で共通化可能 |

#### BigQuery — 優先度: 高（出力）、中（入力）

| | |
|---|---|
| **出力** | **自然**。`destinationKind=bigquery` + `writeDisposition`（WRITE_TRUNCATE / WRITE_APPEND / CREATE_IF_NEEDED） |
| **入力** | `enrich_join` の BigQuery 版として有用。Preview は **課金・latency** のため sampling 必須 |
| **整合** | `docs/data-pipeline/gcp-unstructured-data-pipeline-architecture.md` の「Preview=DuckDB / Run=BigQuery」と整合。Run 出力先の一選択肢として筋が良い |

#### PostgreSQL — 優先度: 高（出力）、中〜高（入力）

| | |
|---|---|
| **出力** | insert / upsert / 新規 table は実務でよく使う |
| **入力** | `enrich_join` 拡張として自然 |
| **注意** | HaoHao **業務 PG（メタデータ）** と **外部 PG（分析/連携先）** を connector で明確に分離 |
| **大量 pull** | cursor / batch / watermark（`watermark_filter` 連携）必須 |

---

### 9.5 出力形式・パス・DB 書き込み

#### CSV / Excel / JSON 等

| | |
|---|---|
| **評価** | **賛成**。ただし **output node 直書きより export 拡張** が一貫性が高い |
| **現状** | CSV / JSON / Parquet は Work table export で **既存**（`dataset_service.go`） |
| **追加候補** | xlsx, ndjson, avro, orc（需要・ライブラリライセンス次第） |

#### ストレージパス + 日時サフィックス（ログローテーション型）

| | |
|---|---|
| **評価** | **賛成** |
| **例** | `s3://bucket/exports/{pipeline}/{yyyy}/{MM}/{dd}/{run_id}.csv` |
| **設計** | `{run_started_at}`, `{pipeline_name}`, `{version}`, `{node_id}` 等の **テンプレート変数** を export / connector 共通 spec に |
| **注意** | 日次フォルダ + **同日複数 run** 時の上書き vs 連番ファイルの仕様を明文化 |

#### BigQuery / PostgreSQL への insert・新規 table

| | |
|---|---|
| **評価** | **賛成** |
| **推奨フロー** | Run では Work table を正本に作成 → connector write を **同一 run の最終 phase** として実行 |
| **run status** | 「CH のみ成功・BQ のみ失敗」等を output 単位で分離記録 |
| **lineage** | Work table 経由を残すと replay / debug が効く。直 write のみは lineage が弱くなる |

---

### 9.6 スケジュール複数

| | |
|---|---|
| **評価** | **ほぼ既存**。新規大機能というより **UX・ポリシー強化** |
| **現状** | `ListDataPipelineSchedules` で pipeline あたり複数 schedule を保持可能 |
| **足りうるもの** | UI での schedule 一覧、cron 式、timezone、schedule ごとの enabled window |
| **既存挙動** | 同一 schedule で pending/processing run がある場合は skip（`RunDueSchedules`） |

---

### 9.7 複数入力の結合（GCS CSV + BigQuery + PostgreSQL）

| | |
|---|---|
| **評価** | **価値は高いが最難関** |
| **graph モデル** | 複数 `input` + `join` / `enrich_join` で **既に表現可能** |
| **実行の難所** | 3 系統を 1 本の ClickHouse CTE に載せるには **事前 staging 統一** が必要 |
| **現実解** | 各 connector が tenant sandbox に **一時 table を materialize** → 既存 join compiler で結合 |
| **Preview** | 各 source から **小さな sample だけ stage** して join |
| **運用リスク** | join キーの型・timezone・null 扱い。schema validation / join key 検証 UI が必要 |

```text
input(gcs_csv)  ──→ stage_gcs ──┐
input(bigquery) ──→ stage_bq  ──┼→ join → clean → output
input(postgres) ──→ stage_pg  ──┘
```

---

### 9.8 品質分離・成功/失敗分離・通知

#### 品質・欠損・成功/失敗の分離保存

| | |
|---|---|
| **graph 内** | **既存**。`quarantine`, `route_by_condition`, 複数 `output` node |
| **不足** | 分離先を **外部 sink**（GCS errors/ prefix、BQ quarantine table、PG review queue）に書く connector |
| **推奨** | 専用 node を増やすより、`output` node に **`destinationKind`**（work_table / gcs / bigquery / postgres）を足す |

```text
… → confidence_gate → route_by_condition
                         ├→ output(destination=bigquery, table=prod)
                         └→ output(destination=gcs, path=errors/{date}/)
```

#### メール・Slack 通知

| | |
|---|---|
| **評価** | **賛成** |
| **配置** | パイプライン **node ではなく run イベント層**（notification rule） |
| **トリガー例** | run failed、quarantine row > 0、validation warning 率 > 閾値、BQ write 失敗 |
| **統合** | 既存 `notifications` / outbox と統合。Slack webhook、メールは tenant 設定 |
| **Preview** | **通知しない**（試行錯誤で spam になる） |

---

### 9.9 避けた方がよいアンチパターン

1. **15 種類の sourceKind を compiler に直書き** — dialect と credential 管理が爆発する
2. **Preview でも外部 API を毎回 full scan** — コストと UX が崩れる
3. **Work table を経由せず外部直 write のみ** — lineage / replay / debug が効かない
4. **通知を各 node config に埋め込む** — 設定が散らばり保守不能
5. **Google Drive = 既存 `drive_file`（HaoHao Drive）** と混同 — ユーザー期待と実装がズレる

---

### 9.10 推奨ロードマップ

```text
Phase 1（基盤）
  - Connector 抽象（credential, health check, sample read, full read, write）
  - Object storage input/output（GCS, S3）+ パステンプレート
  - Export に xlsx、export schedule 連携の UI 強化

Phase 2（DB 連携）
  - PostgreSQL / BigQuery output（append, replace, new table）
  - enrich_join 相当の external table read（PG, BQ）

Phase 3（SaaS ファイル）
  - Google Drive / Box connector（OAuth, folder sync）

Phase 4（運用）
  - 通知ルール（Slack / email）on run events
  - 複数 destination の run outcome（pass / quarantine / fail 各出力）
  - federated multi-source join の運用ツール（schema diff, join key 検証）
```

---

### 9.11 提案ごとの結論（一覧）

| 提案 | 結論 |
|------|------|
| GCS / S3 入出力 | **強く推奨**。Connector + パステンプレートから着手 |
| Google Drive / Box | **推奨**。OAuth SaaS として Phase 3。HaoHao Drive とは別物 |
| BigQuery / PostgreSQL | **推奨**。出力優先。入力は staging 経由 join |
| CSV / Excel / JSON 出力 | **推奨**。export 拡張が第一。output node 直書きは第二 |
| パス + 日時ローテーション | **推奨**。export / connector 共通 spec に |
| スケジュール複数 | **既に近い**。UX・ポリシー強化で足りる部分が大きい |
| 複数入力結合（跨システム） | **価値大・難度高**。connector staging + 既存 join |
| 品質/成功/失敗分離 | **graph は既存**。**外部への分岐出力**を connector で |
| メール/Slack 通知 | **推奨**。run イベント層。Preview 対象外 |

全体として「やる価値は高い」。ただし **パイプライン engine の作り直し** ではなく、**Work table ハブ + Connector + Export/Notification** として足すのが、tenant 境界・Preview/Run 分離・lineage・outbox と最も整合する。

---

### 9.12 実装時に必要な共通 spec（草案）

将来 connector を足すとき、UI / API / backend で共有する contract の例:

```json
{
  "connectionId": "018f…",
  "kind": "gcs",
  "read": {
    "uri": "gs://bucket/prefix/*.csv",
    "format": "csv",
    "sampleLimit": 1000
  },
  "write": {
    "uriTemplate": "gs://bucket/out/{pipeline}/{yyyy}/{MM}/{dd}/{run_id}.csv",
    "format": "csv",
    "writeMode": "create_new"
  }
}
```

```json
{
  "destinationKind": "bigquery",
  "connectionId": "018f…",
  "dataset": "analytics",
  "table": "customer_clean",
  "writeDisposition": "WRITE_APPEND"
}
```

```json
{
  "notificationRule": {
    "on": ["run_failed", "quarantine_rows_gt"],
    "threshold": { "quarantine_rows_gt": 0 },
    "channels": ["slack_webhook", "email"]
  }
}
```

これらは **現行 graph JSON とは別リソース**（connection / export job / notification rule）として持ち、Run 完了時に pipeline output と紐づける形が拡張しやすい。

---

## 10. Staging-first / Data Landing 方針（プロダクト評価）

> **区分: プロダクト方針の提案（未実装の構想を含む）**。本章は §9 の技術提案を product / Go-to-market の観点で言語化したものです。マーケティング上の言い回し（§10.5）や業界用語の対応付け（§10.10）も含みますが、これらは「現行で謳える事実」と「将来の構想」を分けて記述しています。現状の実装対応は §10.6 を参照してください。

外部システムとパイプラインを **直接 read/write しない**。まず HaoHao 内に **取り込み（ingest）・加工結果の保存** を行い、外部への **配信（deliver）** は任意の後段フェーズにする——この方針は、§9 の Connector 推奨を product レベルで言い切ったものです。

### 10.1 結論：**アピールポイントとして強い**

| 観点 | 評価 |
|------|------|
| **技術整合** | 現行の Dataset（raw）/ Work table / Drive / Gold / outbox / lineage と **同じ方向** |
| **訴求力** | 「**まず HaoHao に入れておけば、処理・品質管理・再実行・将来の移行までカバーできる**」は B2B で刺さる |
| **差別化** | 「外部 DWH への直通 ETL」より **tenant 内に operational copy を持つ data hub** として説明しやすい |
| **トレードオフ** | ストレージコスト・取込 latency は増える。**コストと引き換えに制御性・復旧性・移行性** を売る |

一言で言うと、**「オリジナル相当のデータの置き場所を HaoHao に置ける」** は、パイプライン機能単体より **プラットフォーム価値** として強いです。ただしマーケ文言では後述の **スコープ（正本 vs 運用コピー）** をはっきりさせる必要があります。

---

### 10.2 三層モデル：Ingest → Process → Deliver

```text
【Staging-first】

  Ingest（取込）              Process（加工）           Deliver（配信・任意）
  ─────────────              ──────────────           ──────────────────
  GCS / S3 / BQ / PG    →    パイプライン DAG    →    BQ / PG / GCS / CSV
  Google Drive / Box    →    validate / quarantine →    Slack / email 通知
  HaoHao Drive          →    Work table / Gold     →    クライアント側 DWH
        │                          │
        └─ HaoHao 内に正本コピー ──┘
              （tenant 境界内）
```

| フェーズ | HaoHao 内の居場所 | 役割 |
|----------|-------------------|------|
| **Ingest** | Drive（ファイル）、Dataset raw（tabular）、connector staging table | 外部データの **スナップショット / 増分コピー** |
| **Process** | Work table、Hybrid 中間 table、review queue | クレンジング・結合・OCR/LLM・品質分岐 |
| **Deliver** | export job、connector write、Gold publication | **HaoHao 外への配信**。失敗しても内部正本は残る |

パイプライン graph は **Process 層** の DSL。Ingest / Deliver は graph の外側の **ライフサイクル API** として持つと拡張しやすい（§9.12 の connection / export / notification と同型）。

---

### 10.3 なぜ強いか（メリット）

#### 出力失敗時のハンドリング

外部 write（BQ insert、S3 put、PG load）が失敗しても、**Run 成果物は tenant 内 Work table に残る**。

- run status を「内部成功 / 外部配信失敗」に分離できる
- **配信だけ retry** 可能（全パイプライン再実行不要）
- 調査用に内部 table を preview しながら connector 設定を直せる

#### クライアント移行・ベンダー変更

将来 DWH を BigQuery → Snowflake、S3 → GCS に変えても、**加工済み・取込済みデータは HaoHao 内にある**。

- 新 connector への **再 export / 再 sync** だけで移行開始できる
- パイプライン定義（graph）と **データ資産** を分離して移せる
- 「HaoHao から出ていけばデータごと持っていける」は **ロックイン緩和** のメッセージにもなる

#### Preview / 品質 / 監査

- Preview は常に **内部コピー** に対して実行（外部 API 課金・latency に依存しにくい）
- `quarantine` / `human_review` の結果が内部に残り、**何行がなぜ落ちたか** を後から追える
- lineage / medallion / audit が **一貫した tenant 内 ID** で張れる

#### tenant 境界とセキュリティ

- 取込時点で **tenant_id で物理・論理分離** 済み
- 外部 credential は connector 層に閉じ、compiler は internal table ref だけ見る
- データ residency 要件は「HaoHao のデプロイリージョンに置く」で説明しやすい

---

### 10.4 コストと正直に言うべきトレードオフ

| トレードオフ | 内容 | 対策 |
|--------------|------|------|
| **ストレージコスト** | 外部と HaoHao の二重保持 | 保持 tier（hot/warm）、Parquet 圧縮、保持日数ポリシー |
| **取込 latency** | copy → process の 2 段 | 増分 ingest、watermark、schedule 最適化 |
| **既に DWH がある顧客** | 「またコピー？」の抵抗 | **運用正本は HaoHao** / **法務正本は元システム** の役割分担を明示 |
| **鮮度** | バッチ取込ならリアルタイム性は落ちる | CDC / 短 interval schedule / 将来 streaming ingest |
| **コンプライアンス** | コピー自体が禁止のデータあり | connector ごとに ingest 可否、マスキング ingest、地域制限 |

「コストは上がる」は事実として前面に出し、**その代わり何が買えるか**（再実行、配信 retry、移行、品質分離）をセットで語るのがよい。

---

### 10.5 マーケティング上の言い方（推奨）

#### 強く言えること

- 「**データの処理ハブとして、まず HaoHao に集約できます**」
- 「**外部への出力が失敗しても、tenant 内の成果物は失われません**」
- 「**将来の出力先変更は、再配信で対応しやすい**」
- 「**Drive / CSV / DWH / DB から入れて、同じパイプラインで品質管理まで一気通貫**」

#### 慎重に言うこと

| 避けたい言い方 | 理由 | 代わり |
|----------------|------|--------|
| 「すべてのオリジナルデータの法的正本」 | 顧客の SoR は ERP/既存 DWH のことが多い | 「**運用上の processing copy / landing zone**」 |
| 「外部システムは不要」 | 最終利用は BI/DWH に出すケースが大半 | 「**HaoHao を hub に、配信先は自由**」 |
| 「無限に安く保管」 | ストレージコストは実在 | 「保持ポリシー付き landing」 |

**推奨キャッチコピー案:**

> **「処理の前に、一度 HaoHao に。」**  
> 取込・加工・品質管理・再実行は tenant 内で完結。外部への配信は、そのあとで。

---

### 10.6 現行実装との対応（すでに半分できている）

Staging-first は **新規発明ではなく、現行レイヤの明示化** です。

| レイヤ | 現状 | Staging-first での位置づけ |
|--------|------|---------------------------|
| **Drive** | ファイル原本 + OCR | 非構造データの **Ingest** |
| **Dataset (raw)** | ClickHouse `hh_t_*_raw` | tabular の **Ingest** |
| **Work table** | パイプライン output / 中間成果 | **Process 正本** |
| **Gold** | publication | **Deliver 準備**（社内正本寄り） |
| **Work table export** | CSV/JSON/Parquet → object storage | **Deliver** |
| **外部 connector** | §9 で計画 | **Ingest / Deliver の統一 API** |

足りないのは主に **外部ソースからの ingest connector** と **deliver 失敗時の独立 retry**、およびそれを一画面で説明する **product narrative（Landing → Pipeline → Export）** です。

---

### 10.7 §9 外部 I/O との関係（設計原則）

§9 の connector 拡張は、次の原則に従うと §10 と矛盾しません。

1. **connector read は常に ingest** — 外部 table/object を直接 CTE に載せない。staging table / Dataset / Drive に materialize してから graph を実行。
2. **pipeline output の default 正本は Work table** — 外部 write は deliver phase。
3. **deliver は idempotent + retry 可能** — run_id / snapshot version で「同じ内部正本から再配信」。
4. **Preview は ingest 済み sample に対してのみ** — 外部 full scan preview は避ける。

```text
❌ 避ける:  GCS ──read──→ join ←──read── BigQuery ──→ BQ write
✅ 推奨:  GCS ──ingest──→ stage_gcs ──┐
         BQ  ──ingest──→ stage_bq  ──┼→ join → output(work) ──deliver──→ BQ
```

---

### 10.8 実装・プロダクト上の次の一手

| 優先 | 内容 |
|------|------|
| 1 | **Ingest job** を first-class に（connection + schedule + snapshot metadata） |
| 2 | Run を **process_succeeded / deliver_failed** 等に status 分割 |
| 3 | UI で **Landing（取込一覧）→ Pipeline → Delivery（配信履歴）** の導線 |
| 4 | 保持ポリシー（tenant 設定: raw 90 日、work 1 年等） |
| 5 | 「この Work table から再配信」ボタン（deliver retry） |

---

### 10.9 まとめ

| 質問 | 答え |
|------|------|
| **一旦 HaoHao にコピーする方針は？** | **強く推奨**。§9 の技術推奨を product として言語化したもの |
| **アピールポイントになる？** | **なる**。「processing hub / landing zone」として B2B に刺さる |
| **コストは？** | ストレージ・取込分増。**制御性・復旧・移行** とセットで価値説明 |
| **何を売る？** | 直通 ETL ではなく **「入れておけば処理も品質も再実行も」** の安心 |

HaoHao を「パイプライン UI」だけでなく **tenant 内 data landing + processing platform** として位置づけるなら、この方針は技術・Go-to-market の両方で筋が良い。

---

### 10.10 業界用語：これは何と呼ぶか

Staging-first（§10）の仕組みを **データレイク / データマート / データウェアハウス** のどれか一つに当てはめるのは難しく、実際には **複数の概念の組み合わせ** として説明するのが正確です。

#### 各用語の一般的な意味

| 用語 | 英語 | 一般的な意味 | 典型イメージ |
|------|------|--------------|--------------|
| **データウェアハウス** | Data Warehouse (DWH) | 分析・レポート向けに **構造化・統合** したデータ store。スキーマオンライト、SQL、履歴管理 | Snowflake, BigQuery, Redshift |
| **データマート** | Data Mart | DWH の **一部域**（部門・用途特化）。小さく使いやすい star schema 等 | 「営業マート」「在庫マート」 |
| **データレイク** | Data Lake | オブジェクトストレージ上の **生データ置き場**。形式混在、スキーマオンリード | S3 / ADLS + Parquet, JSON, CSV |
| **レイクハウス** | Lakehouse | レイクの柔軟性 + DWH 的な SQL / ACID / 性能 | Delta Lake, Iceberg, Databricks |
| **メダリオン** | Medallion Architecture | **Bronze（生）→ Silver（整備）→ Gold（業務利用）** の段階的品質向上 | Databricks の命名が広く使われる |
| **ランディングゾーン** | Landing Zone | 外部から **最初にデータが着地する** 領域。加工前の staging | クラウドの ingest バケット、raw DB |
| **データプラットフォーム** | Data Platform | ingest / 加工 / 配信 / ガバナンスを **一式** 提供する基盤 | 上記を束ねた product 全体 |

#### HaoHao の Staging-first に当てはめると

**単一の用語ではなく、次のように分解するのが近い** です。

| HaoHao の部分 | 近い業界用語 |
|---------------|--------------|
| 外部 → HaoHao への取込（Drive, Dataset raw, 将来 connector ingest） | **Landing Zone** / **Bronze 層** |
| パイプライン加工・Work table・品質分岐 | **Silver 層** / **Processing zone** / **Curated layer** |
| Gold publication・用途別 Work table | **Gold 層** / 用途によっては **Data Mart** 相当 |
| tenant 全体（ClickHouse + Drive + pipeline + lineage） | **Data Platform** / **Lakehouse 的構成** |
| 「まず HaoHao に入れておく」という product メッセージ | **Data Landing** / **Operational copy hub** |

```text
業界の Medallion          HaoHao（Staging-first）
────────────────          ──────────────────────
Bronze (raw)         ≈    Drive / Dataset raw / ingest staging
Silver (cleaned)     ≈    Work table / パイプライン中間成果
Gold (business)      ≈    Gold publication / 配信用 Work table
Deliver (外部)       ≈    export / BQ・PG connector（DWH へ push）
```

HaoHao はコードベース上も **medallion catalog** を持っており、Bronze/Silver/Gold の考え方と **明示的に整合** しています。

#### よくある誤解

| 言い方 | なぜピッタリではないか |
|--------|------------------------|
| **「HaoHao はデータレイク」だけ** | ファイル raw だけでなく、Work table・SQL パイプライン・品質 node があり、**レイクより加工基盤寄り** |
| **「HaoHao はデータウェアハウス」だけ** |  classic DWH は star schema / 全社統合 BI 前提が多く、**OCR・LLM・Drive・tenant パイプライン** は DWH 単体の定義を超える |
| **「HaoHao はデータマート」だけ** | マートは **一用途・一部門** が中心。HaoHao は **取込から配信まで tenant 全体** を扱う |

#### 対外説明で使いやすい呼び方（推奨）

用途に応じて使い分けるとよいです。

| 聴衆 | 推奨する言い方 |
|------|----------------|
| **技術者（データエンジニア）** | **Medallion / Landing Zone + Processing**、**tenant-scoped Lakehouse 的 platform** |
| **経営・業務** | **データの処理ハブ**、**一度入れておけば品質管理・再実行できる置き場** |
| **競合比較（Fivetran + dbt + DWH）** | **Ingest + Transform + Deliver を tenant 内で一体** した **data platform** |
| **ストレージ比較（S3 レイク）** | レイク単体ではなく **ランディング後に SQL/OCR/品質ゲートまで持つ layer** |

**一言で言うなら:**

> **「tenant 内 Medallion 型のデータプラットフォーム（Landing → Process → Deliver）」**

「データレイクでも DWH でもなく、その **間を tenant 内で完結させる processing hub**」が、Staging-first の本質に近い説明です。

#### 関連するが別概念の用語

| 用語 | 関係 |
|------|------|
| **ODS（Operational Data Store）** | 運用システム統合の **現行スナップショット**。HaoHao の Work table の一部用途と重なるが、HaoHao は分析加工・OCR まで含むので ODS より広い |
| **System of Record（正本）** | 法務・業務上の正本。HaoHao は **運用上の processing copy** であり、SoR そのものではない（§10.5） |
| **CDP（Customer Data Platform）** | 顧客データ特化。HaoHao は汎用 data platform |
| **ETL / ELT** | **手法**。HaoHao は **ELT 寄り**（先に landing、後から SQL/パイプラインで transform） |

---

## 11. 人手レビューと修正フィードバックループ（現状と拡張）

> **区分: 現状（§11.1-11.2）＋拡張提案（§11.3 以降は未実装）**。非構造化データの構造化や LLM/OCR 抽出を伴うパイプラインでは、「人が修正した結果を学習し、次回以降の精度向上や NG 表現の抑止に反映する」という **修正フィードバックループ** が期待されがちです。本章では、現行で**どこまで実装されているか**と、**ループを閉じるために何が必要か**を切り分けます。

非構造化入力（PDF / Excel / 画像 / OCR）を扱うパイプラインでは、自動抽出が常に 100% 正しいとは限らず、**人手レビューでの修正**が運用に組み込まれます。その際によくある要望が次の 3 点です。

1. 人が直した「正しい値」が**次回以降の自動処理に反映される**こと
2. レビューで弾いた表現（業界 NG ワード等）が**次回以降に自動で抑止される**こと
3. 修正の蓄積で**抽出・分類の精度が継続的に向上する**こと

---

### 11.1 現状で実装されている範囲（人手レビュー運用）

人手レビュー自体は **node + レビューキュー + 承認ワークフロー** として実装済みです。

| レイヤ | 実装 | 役割 |
|--------|------|------|
| **フラグ付与** | `human_review` node | 要確認行に `review_status` / `review_queue` / `review_reason_json` を付与（削除せず annotate） |
| **永続化** | `persistDataPipelineReviewItems`（`data_pipeline_service.go`） | Run 完了時に review item を `data_pipeline_review_items` へ upsert（`status` / `queue` / `reason` / `source_snapshot` / `source_fingerprint`） |
| **レビュー操作** | `TransitionReviewItem`（同上） | 担当者が `status` を遷移（承認 / 却下等）し、`decision_comment` を残す。コメント API も別途あり |
| **品質分岐** | `confidence_gate` / `route_by_condition` / `quarantine` | 低信頼・検証失敗の行を理由付きで分離し、レビューや隔離へ振り分け |
| **抽出のプロンプト管理** | `materializeLLMExtractFields` の `promptVersion`（既定 `llm_extract_fields_v1`） | 抽出プロンプトを**バージョン文字列**で管理 |

ここまでで「**どの行を・なぜ・誰が確認したか**」は構造化され、トレースできます。

---

### 11.2 現状の限界 — フィードバックループは「閉じていない」

上記は **レビュー（承認）ワークフロー** であり、**修正結果を次回処理へ戻す学習ループにはなっていません**。具体的には次の 4 点が未実装です。

| 期待される挙動 | 現状 | 根拠 |
|----------------|------|------|
| 人が直した**正しい値の構造化保存** | ✗ | review item は `status` と `decision_comment` を更新するのみ。`resolved_value` 相当の確定値カラムが無い |
| **NG キーワードの自動学習** | ✗ | 検証・NG 表現の辞書は**静的 config**。却下理由から辞書を自動更新する経路が無い |
| **LLM 抽出精度の自動向上** | ✗ | system prompt は固定。過去の修正を **few-shot 例として注入する仕組みが無い**（`promptVersion` は手動切替の文字列） |
| 修正の**次回 Run への自動反映** | ✗ | Run は毎回フル実行で、レビュー結果を入力に取り込む経路が無い |

> 補足: tenant 設定の **AI 学習オプトアウトフラグ**（`aiTrainingOptOut`）は「学習に使わせない」ための**プライバシー設定**であり、フィードバック学習を駆動する機構ではありません。混同しないよう注意してください。

つまり「**構造化・品質分岐・人手レビューのキュー化までは実機能**だが、その先の『直したら賢くなる』部分は現状アプリ側では閉じていない」というのが正確な整理です。デモ等で学習ループを謳う場合は、**将来構想／ロードマップとして扱う**のが安全です。

---

### 11.3 クローズドループ化の拡張案（提案・未実装）

ゼロからの新規開発ではなく、**既存部品の接続**で実現できる見込みです。拡張ポイントが明確な順に挙げます。

1. **補正値の構造化保存** — review item に確定値（`resolved_value` / 修正後フィールド JSON）を追加し、`TransitionReviewItem` で記録する。`source_fingerprint` があるため「どの行の・どの列を」直したかを一意に紐付け可能。
2. **NG 辞書の蓄積と参照** — 却下理由・修正パターンから tenant 単位の NG 辞書テーブルを蓄積し、`validate` / `redact_pii` が参照する。静的 config を「初期辞書 + 学習辞書」の二層にする。
3. **LLM 抽出への few-shot 注入** — 確定済みの (入力 → 正しい値) ペアを少数例としてプロンプトに注入する。`promptVersion` の仕組みがあるため、バージョンごとに採用する例セットを切り替えやすい。
4. **次回 Run への取り込み** — 確定値・学習辞書を `enrich_join` 相当の参照ソース、または抽出前処理として graph に組み込み、medallion lineage で「どの修正がどの行に効いたか」を追跡する。

```text
【現状（ループは開いている）】
  抽出 → human_review → review item（status/comment）→ 終了

【拡張後（ループを閉じる）】
  抽出 → human_review → 確定値・NG パターンを構造化保存
            ↓（蓄積）
  次回 Run: 学習辞書 + few-shot を参照して抽出 → 精度向上・NG 抑止
```

---

### 11.4 まとめ

| 質問 | 答え |
|------|------|
| 人手レビューは使える？ | **はい（実装済み）**。node + キュー + 承認ワークフロー + 品質分岐まで揃う |
| 修正は次回に「学習」される？ | **いいえ（現状未実装）**。補正値の構造化保存・NG 辞書自動更新・few-shot 注入・次回反映のいずれも未対応 |
| ループを閉じるのは現実的？ | **現実的**。`source_fingerprint` / `promptVersion` / `enrich_join` / lineage など接続先が明確で、段階的に追加できる |
| 対外説明では？ | 構造化・品質分岐・レビューキューは**実機能**として、自動学習ループは**ロードマップ**として切り分けて説明する |

---

## 関連ドキュメント

- `docs/data-pipeline.md` — 実装計画・Graph Contract・Node Catalog
- `docs/data-pipeline-draft-run-preview.md` — Hybrid プレビューとノードキャッシュ
- `docs/DATA_PIPELINE_M01_M03_CURRENT_STATE.md` — Preview / Run フローの現状整理
- `docs/data-pipeline/gcp-unstructured-data-pipeline-architecture.md` — Preview に DuckDB、Run に BigQuery を使う二層 runtime の設計メモ（§7 の評価と整合）
- `docs/data-pipeline/jupyter-notebook-api-usage.md` — Work table export / Gold publication 等の後段連携

