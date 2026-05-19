# Data Pipeline Month 5 Implementation Plan

Month 5 は Gold / Lineage / Data Mart を運用者が日常的に確認できる状態へ進める。Month 4 で Local Search / RAG の trace と failure reason を製品化したため、次は Gold publication が「どの Work table / Pipeline / publish run から来たか」を Dataset detail、Gold detail、Job detail で一貫して読めるようにする。

## Phase 1: Gold lineage entrance

Status: 実装中。

- Gold publication を lineage graph の resource として扱う。resource type は `gold_table`、relation type は `gold_publish` とする。
- Gold detail に read-only lineage panel を追加し、source Work table -> Gold publication の publish edge、保存済み parser / manual lineage、timeline を確認できるようにする。
- 新しい Data Mart 専用 table はまだ作らない。既存の `dataset_gold_publications`、publish history、medallion catalog metadata を使う。
- API は `GET /api/v1/gold-publications/{goldPublicId}/lineage` を追加し、既存の `DatasetLineageBody` を返す。

完了条件:

- Gold detail で source Work table、schema / row count、publish history、lineage が一画面で確認できる。
- Work table lineage でも Gold publication への downstream edge が確認できる。
- parser / manual / metadata の source kind と confidence は既存 lineage 表示と同じ意味で表示される。

## Phase 2: Data Mart metadata v1

Phase 2 では Gold publication を業務利用しやすくするためのメタデータを追加する。

- owner、説明、主要指標、更新頻度を Gold publication または medallion metadata として扱う。
- 一覧では owner、status、row count、last publish、更新頻度を比較できるようにする。
- detail では source lineage、quality summary、publish history、主要指標を同じ文脈で読めるようにする。

## Phase 3: publish safety / lineage review

- publish 失敗時に既存 Gold を読み続けられる pointer / swap 方式を維持し、その状態を UI と job detail で明示する。
- parser / manual lineage change set の承認、差し戻し、公開履歴を Dataset / Gold の両方から扱えるようにする。
- Job detail から関連する Gold publication、source Work table、source Data Pipeline run へ戻れる導線を整理する。

## Verification

- `go test ./backend/internal/service`
- `go test ./backend/internal/api`
- `npm --prefix frontend run build`
- `make gen`
- Gold detail をブラウザで開き、lineage panel と publish history の両方を確認する。
