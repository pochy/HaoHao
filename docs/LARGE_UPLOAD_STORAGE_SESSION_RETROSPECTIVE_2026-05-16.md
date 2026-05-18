# Large Upload / Storage Session Retrospective 2026-05-16

作成日: 2026-05-16

## 目的

この文書は、2026-05-16 の会話・作業セッションで発生した大容量 upload / Dataset import / local storage 枯渇問題の振り返りです。

同じことが再発したときに、別セッションの agent / 開発者が次を再現できることを目標にします。

- 何が起きたか。
- どの順番で切り分けたか。
- どのログ・DB・Docker 状態を見て原因を確定したか。
- 一時復旧として何をしたか。
- 恒久対応としてどのコードを直したか。
- 次回の調査で避けるべき判断ミスは何か。

手順だけを見たい場合は `docs/runbooks/large-upload-storage-incidents.md` を参照します。本書はセッション全体の経緯と判断の背景を残すものです。

## 全体結論

今回の障害は、単一の API bug ではありませんでした。

主因は、ローカル開発環境で 13GB 級のファイルを扱った結果、SeaweedFS と Docker Desktop / ClickHouse の容量制約が連鎖したことです。

確認できた問題は大きく 2 つです。

1. Drive upload は SeaweedFS の writable volume 枯渇により失敗していた。
2. Dataset import は ClickHouse の空き容量不足により失敗していたが、根本的には Docker Desktop の Linux VM disk が build cache などで埋まっていた。

さらに Dataset import では、失敗した巨大 import が outbox retry で 8 回繰り返され、ClickHouse Atomic database の DROP 遅延削除と組み合わさって disk pressure を増幅するリスクが見つかりました。

そのため、今回の対応は以下の 3 層で行いました。

- 運用・調査手順: runbook と knowledge index に大容量 upload / storage 障害の調査順を追加。
- 一時復旧: SeaweedFS volume の初期化、Docker build cache の削除、ClickHouse free space の回復。
- 実装修正: Drive storage capacity error の分類、raw Drive route の application error logging、Dataset import の事前 disk check、staging import、失敗時 cleanup、outbox retry 抑制。

## コミット要約

この調査と恒久対応は、次のコミットとして保存しました。

```text
a8d69834793d106cd84918f42bcd693a719aecca
Harden large upload storage handling
CommitDate: 2026-05-19 00:45:58 +0900
```

Codex 履歴上は、2026-05-16 の session `019e30e4-3d09-7d53-aeb7-3e908668d7f6` で 13GB 級 Drive upload と `hacknernews.csv` Dataset import の調査、復旧、実装修正、ドキュメント化を行い、2026-05-19 に別 session で commit しました。

commit に含めた主な変更:

- Drive storage capacity error を `drive.storage_capacity_exhausted` / HTTP 507 として分類する。
- raw Drive route の 5xx / 507 で `application_error` と stack trace を出す。
- Dataset import 前に ClickHouse free space を確認する。
- Dataset import を staging table に投入し、成功時だけ raw table に promote する。
- Dataset import 失敗時は staging table を cleanup する。
- import failure を business failure として扱い、outbox retry で同じ巨大 import を繰り返さない。
- runbook、retrospective、knowledge index に調査順と判断基準を残す。

## セッションで起きたこと

### 最初の症状: 13GB 級 Drive upload が 500 になる

ユーザーは 13GB 級ファイルの Drive upload で `/api/v1/drive/files` が 500 になる状態を共有しました。

API access log には以下のような情報だけが見えていました。

```json
{
  "method": "POST",
  "path": "/api/v1/drive/files",
  "status": 500,
  "error_type": "urn:haohao:error:drive.internal",
  "error_code": "drive.internal",
  "error_detail": "Drive request failed. Contact support with the request ID."
}
```

この時点では、HaoHao API の bug、SeaweedFS / S3 の容量不足、upload stream / temp file の問題、authorization や DB 登録前 failure などが候補でした。

ここで重要だったのは、access log の `drive.internal` だけで API bug と決めつけないことです。Drive upload route は storage dependency failure でも最終的に 500 を返すため、storage 側の log と DB row 作成有無を見る必要があります。

### SeaweedFS の writable volume 枯渇を確認

SeaweedFS log を該当時刻付近で確認したところ、以下のような容量枯渇ログが出ていました。

```text
Volume ... reaches full capacity
create ... volume, created 0: Not enough data nodes found!
failed to find writable volumes ... no free volumes left
chunked upload failed: assign volume: all filers failed
putToFiler: chunked upload failed
```

これにより、Drive upload の 500 は API handler 単体の問題ではなく、SeaweedFS が新しい chunk / object を受け付けられないことが直接原因だと判断しました。

DB 側でも `file_objects` の Drive row を新しい順に確認し、該当 13GB upload の row が作られていないことを見ました。Drive upload route は storage 保存後に metadata row を作るため、row がない場合は storage 保存段階で落ちている可能性が高いです。

確認に使った代表コマンド:

```bash
docker logs --tail 200 haohao-seaweedfs
make sql ARGS="-v ON_ERROR_STOP=1 -c \"select id, public_id, original_filename, content_type, byte_size, storage_driver, scan_status, created_at, updated_at from file_objects where purpose='drive' order by created_at desc limit 10;\""
```

### SeaweedFS volume を初期化して一時復旧

開発環境で SeaweedFS data を消してよい前提で、SeaweedFS volume を初期化しました。

最初に `docker volume rm haohao_seaweedfs-data` を試すと、停止済み `haohao-seaweedfs` container が volume を掴んでいて削除できませんでした。そのため、container を削除してから volume を削除し、`make seaweedfs-up` で再作成しました。

手順:

```bash
docker ps -a --filter volume=haohao_seaweedfs-data --format '{{.ID}} {{.Names}} {{.Status}}'
docker rm haohao-seaweedfs
docker volume rm haohao_seaweedfs-data
make seaweedfs-up
```

注意点:

- これは開発環境の SeaweedFS data を消す操作です。
- PostgreSQL / ClickHouse / SeaweedFS をまとめて消す `docker system prune --volumes` は使いませんでした。
- 消してよい volume を明示してから `docker volume rm` するのが重要です。

### 次の症状: hacknernews.csv Dataset import が ClickHouse disk error で失敗

SeaweedFS 復旧後、約 11.85GiB の `hacknernews.csv` を Dataset import したところ、Dataset import job が失敗しました。

job URL / outbox URL の例:

```text
http://127.0.0.1:8080/jobs/dataset_import/019e30f6-4cf6-79d9-8a3b-1f0db8467928
http://127.0.0.1:8080/jobs/outbox_event/019e30f6-4cf7-7249-9756-9ff1fbfff0ce
```

DB で確認した結果:

```text
outbox_events:
  event_type = dataset.import_requested
  aggregate_type = dataset
  status = dead
  attempts = 8
  max_attempts = 8
  last_error = send clickhouse batch: code: 243, message: Cannot reserve 25.20 MiB, not enough space

dataset_import_jobs:
  status = failed
  total_rows = 0
  valid_rows = 0
  invalid_rows = 0
  error_summary = send clickhouse batch: code: 243, message: Cannot reserve 25.20 MiB, not enough space

source file:
  original_filename = hacknernews.csv
  byte_size = 12718039463
  storage_driver = seaweedfs_s3
```

ここで重要だったのは、`Cannot reserve ... not enough space` を見て、すぐに「ClickHouse table が大きすぎる」と決めないことです。Docker Desktop では ClickHouse container の `/var/lib/clickhouse` も Docker Linux VM disk 上にあるため、build cache や他 volume が disk を埋めても ClickHouse は書けなくなります。

### ClickHouse と Docker の容量を切り分け

ClickHouse container 内の filesystem と `system.disks` を確認しました。

```bash
docker exec haohao-clickhouse df -h /var/lib/clickhouse /var/log/clickhouse-server /tmp
docker exec haohao-clickhouse clickhouse-client --query "SELECT name, formatReadableSize(total_space) AS total, formatReadableSize(free_space) AS free, formatReadableSize(keep_free_space) AS keep_free FROM system.disks"
```

失敗時の状態:

```text
/dev/vda1  59G  56G  23M  100%  /var/lib/clickhouse
system.disks free = 22.75 MiB
```

ClickHouse が `25.20 MiB` を reserve できないという error に対し、free が `22.75 MiB` しかなかったため、disk full は確定しました。

次に ClickHouse の active table / logs / filesystem usage と Docker 全体を比較しました。

```bash
docker exec haohao-clickhouse clickhouse-client --query "SELECT database, table, formatReadableSize(sum(bytes_on_disk)) AS disk, sum(rows) AS rows FROM system.parts WHERE active GROUP BY database, table ORDER BY sum(bytes_on_disk) DESC LIMIT 20"
docker exec haohao-clickhouse du -h -d 2 /var/lib/clickhouse | sort -h | tail -30
docker exec haohao-clickhouse du -h -d 2 /var/log/clickhouse-server /tmp | sort -h | tail -30
docker system df
```

結果として、ClickHouse active table / logs だけでは 59GB disk を埋めていませんでした。

確認できた代表値:

```text
ClickHouse data:
  /var/lib/clickhouse = 5.5G
  /var/log/clickhouse-server = 28M

largest active ClickHouse table:
  hh_t_1_raw.ds_8c5e9fcd2f0f44939da8712647840f06 = 871.09 MiB, 7,631,000 rows

Docker:
  Images = 18.33GB
  Local Volumes = 17.77GB
  Build Cache = 33.22GB
```

このため、主因は ClickHouse table ではなく Docker build cache だと判断しました。

### Docker build cache を削除して容量回復

まず build cache だけを削除しました。

```bash
docker builder prune -af
```

削除結果:

```text
Total: 33.22GB
```

削除後、ClickHouse が見ている free space は回復しました。

```text
/dev/vda1  59G  37G  20G  66%  /var/lib/clickhouse
system.disks free = 19.36 GiB
Build Cache = 0B
```

この時点で、ClickHouse の `Cannot reserve ... not enough space` については一時復旧できたと判断しました。

### DROP 済み ClickHouse table の遅延削除が retry と相性悪いことを確認

追加調査で、Dataset import retry の途中に ClickHouse Atomic database の DROP 遅延削除が disk pressure を増幅する構造も見つかりました。

確認できた内容:

- `dataset.import_requested` outbox event は 8 回 retry されていた。
- retry ごとに import が raw table を DROP / CREATE し直し、CSV 再投入を試みていた。
- ClickHouse Atomic database は `DROP TABLE` 後、既定で `database_atomic_delay_before_drop_table_sec=480` 秒の遅延削除を行う。
- そのため DROP 済み table が `/var/lib/clickhouse/metadata_dropped` と `/var/lib/clickhouse/store/...` に残り得る。
- 失敗した巨大 import では、DROP 済み UUID `4198d00c-d032-41ef-92d4-969fc46bc2a3` が 24GB を占有していた。
- 同 UUID には 50,000 行単位の初期 part が 566 個あり、少なくとも 28,300,000 行、ClickHouse query log 上で 14.60GiB まで投入後に失敗していた。

この発見により、単に disk を空けるだけでは不十分で、巨大 import を retry で何度も繰り返さない実装にする必要があると判断しました。

## 実装修正

### Drive 側

Drive upload では、storage dependency failure が `drive.internal` だけに潰れて原因が追いづらかったため、以下を修正しました。

関連ファイル:

- `backend/internal/api/drive_files.go`
- `backend/internal/api/drive_types.go`
- `backend/internal/api/errors.go`
- `backend/internal/service/s3_file_storage.go`
- `backend/internal/service/drive_errors.go`
- `backend/cmd/main/main.go`
- `backend/internal/config/config.go`

修正内容:

- raw Drive route の 5xx / 507 でも `application_error` log と stack trace が出るようにした。
- S3 / SeaweedFS の capacity 系 error を検出し、`drive.storage_capacity_exhausted` として扱うようにした。
- storage capacity exhausted は HTTP 507 として返せるようにした。
- S3 upload が temp file を使うことを踏まえ、temp dir 設定・ログの確認性を上げた。

次回同じ upload failure が起きた場合、access log だけで終わらせず、同じ request_id 付近の `application_error` を確認します。

### Dataset import 側

Dataset import では、巨大 CSV を ClickHouse に投入し始めてから disk full で失敗し、それを outbox が何度も retry することが問題でした。

関連ファイル:

- `backend/internal/service/dataset_service.go`
- `backend/internal/service/dataset_service_test.go`
- `backend/internal/api/datasets.go`

修正内容:

- import 開始前に ClickHouse `system.disks.free_space` を確認するようにした。
- 必要空き容量を `max(CLICKHOUSE_IMPORT_MIN_FREE_BYTES, dataset.byte_size * CLICKHOUSE_IMPORT_DISK_AMPLIFICATION_FACTOR)` で見積もるようにした。
- デフォルトを `CLICKHOUSE_IMPORT_MIN_FREE_BYTES=1073741824`、`CLICKHOUSE_IMPORT_DISK_AMPLIFICATION_FACTOR=3.0` とした。
- 空き容量不足なら table 作成や INSERT を始めず、job / dataset を failed にするようにした。
- raw table に直接 INSERT せず、staging table に投入して成功時だけ raw table へ rename するようにした。
- 失敗時には staging table を `DROP TABLE ... SYNC` で cleanup するようにした。
- import failure は business failure として扱い、outbox retry で同じ巨大 import を 8 回繰り返さないようにした。

この対応により、次回の同種障害では「巨大 import が中途半端に ClickHouse を埋めながら retry され続ける」状態を避けられる見込みです。

## 作成・更新したドキュメント

### `docs/runbooks/large-upload-storage-incidents.md`

大容量 upload / storage 障害の具体的な調査・復旧手順をまとめました。

含めた内容:

- Drive upload 500 の初動。
- SeaweedFS log の見方。
- `file_objects` row の確認。
- SeaweedFS volume 初期化手順。
- Dataset import job / outbox event の確認。
- ClickHouse `system.disks` / `system.parts` / filesystem usage の確認。
- Docker build cache と image / volume の切り分け。
- `docker builder prune -af` による一時復旧。
- 失敗 job の再実行方針。
- ClickHouse partial data / dropped table の確認。
- よくある判断ミス。
- 関連コード。
- 2026-05-16 の実施履歴。

### `docs/AGENT_KNOWLEDGE_INDEX.md`

次回の agent が最初に読む入口として、大容量 Upload / Storage 障害セクションを追加しました。

追加したポイント:

- まず読む docs に runbook を追加。
- Drive upload / Dataset import / Docker Desktop の見る対象を整理。
- 代表コマンドを掲載。
- `docker system prune --volumes` を安易に使わない注意を明記。

### 本書

runbook だけでは残りにくい、会話・調査・判断の流れを保存するために本書を追加しました。

## 次回同じことが起きたときの最短手順

### Drive upload が 500 / 507 になる場合

1. access log の `request_id`、`error_code`、時刻を控える。
2. 同じ時刻の `application_error` log を探す。
3. SeaweedFS log を見る。
4. `No writable volumes` / `no free volumes left` / `chunked upload failed` があれば SeaweedFS 容量を疑う。
5. `file_objects` に該当 upload row が作られているか確認する。
6. row がなければ storage 保存前後の failure と見る。
7. 開発環境で消してよい場合だけ SeaweedFS volume を初期化する。
8. 13GB 級 upload を継続するなら SeaweedFS の volume size limit と Docker Desktop disk size を見直す。

代表コマンド:

```bash
docker logs --tail 200 haohao-seaweedfs
make sql ARGS="-v ON_ERROR_STOP=1 -c \"select id, public_id, original_filename, byte_size, storage_driver, created_at from file_objects where purpose='drive' order by created_at desc limit 10;\""
docker ps -a --filter volume=haohao_seaweedfs-data --format '{{.ID}} {{.Names}} {{.Status}}'
```

### Dataset import が ClickHouse disk error になる場合

1. job URL と outbox URL から public id を控える。
2. `dataset_import_jobs` と `outbox_events` を確認する。
3. source file の `byte_size` と `storage_driver` を確認する。
4. ClickHouse `system.disks.free_space` を確認する。
5. ClickHouse active table / logs / filesystem usage を見る。
6. Docker 全体の `docker system df` を確認する。
7. build cache が大きければ、まず `docker builder prune -af` だけを実行する。
8. 既に failed / dead になった job は自動再開しないため、UI / API から作り直す。
9. 手動で job / outbox を pending に戻すのは原則避ける。

代表コマンド:

```bash
docker exec haohao-clickhouse clickhouse-client --query "SELECT name, formatReadableSize(total_space) AS total, formatReadableSize(free_space) AS free, formatReadableSize(keep_free_space) AS keep_free FROM system.disks"
docker exec haohao-clickhouse clickhouse-client --query "SELECT database, table, formatReadableSize(sum(bytes_on_disk)) AS disk, sum(rows) AS rows FROM system.parts WHERE active GROUP BY database, table ORDER BY sum(bytes_on_disk) DESC LIMIT 20"
docker system df
docker builder prune -af
```

## 判断基準

### API bug を疑う前に見るもの

Drive upload:

- SeaweedFS log。
- `file_objects` row 作成有無。
- raw Drive route の `application_error`。
- S3 / SeaweedFS capacity error mapping。

Dataset import:

- `dataset_import_jobs.status`。
- `outbox_events.status` / `attempts` / `last_error`。
- ClickHouse `system.disks.free_space`。
- Docker build cache / images / volumes。
- ClickHouse dropped metadata / dropped table remnants。

### 容量見積もり

13GB file を扱う場合、必要容量は 13GB では足りません。

同時に必要になり得るもの:

- browser / upload client 側の source file。
- backend の multipart / request processing。
- `S3FileStorage.PutObject` の temp file。
- SeaweedFS の object body / chunk。
- Dataset import の source object。
- ClickHouse insert data。
- ClickHouse merge / reservation 用 free space。
- 失敗時の staging / dropped table remnants。
- Docker build cache / images / unrelated volumes。

開発環境で大容量検証をする前に、host disk と Docker Desktop disk の両方に十分な余裕を作る必要があります。

## 検証

今回の変更では、少なくとも以下の観点をテスト対象にしました。

- Drive storage capacity error が期待する API error / status に分類されること。
- API error 型が `drive.storage_capacity_exhausted` を扱えること。
- S3 / SeaweedFS capacity error 文字列を検出できること。
- Dataset import が disk free check を行うこと。
- disk 不足時に import を開始せず failed にできること。
- staging table import / rename / cleanup の挙動。
- import failure が outbox retry を不要にする business failure として扱われること。

関連テスト:

- `backend/internal/api/drive_errors_test.go`
- `backend/internal/api/errors_test.go`
- `backend/internal/service/s3_file_storage_test.go`
- `backend/internal/service/dataset_service_test.go`

commit 前に確認したコマンド:

```bash
go test ./backend/internal/api ./backend/internal/service
git diff --cached --check
```

## 残課題

### SeaweedFS 構成

`weed mini` は開発用途で、今回のような 13GB 級 object を繰り返し扱うには容量設定が弱いです。

今後の候補:

- `compose.yaml` で `-master.volumeSizeLimitMB=4096` などを設定する。
- master / volume / filer / s3 gateway を分割する。
- 大容量 upload 検証用の Docker profile を別に用意する。
- SeaweedFS free capacity を application health / admin UI から見えるようにする。

### Backend upload path

`S3FileStorage.PutObject` は temp file を使うため、巨大 upload では backend temp 領域にも同等サイズの空き容量が必要です。

今後の候補:

- request body から S3 multipart upload へ直接 stream する。
- temp dir の空き容量を事前チェックする。
- upload size limit と storage free capacity を user-facing error にする。

### Dataset import

今回、巨大 import の前段で disk free check と staging import を入れましたが、さらに改善余地があります。

今後の候補:

- ClickHouse free space / estimated required space を UI に表示する。
- import job の error message に required / available bytes を含める。
- dropped table remnants の検出を runbook から管理 API / health check へ昇格する。
- 13GB 級 CSV の chunked import / partitioned import / resumable import を検討する。
- outbox retry policy を event type ごとにさらに明確化する。

### Observability

次回の調査をさらに短縮するため、以下を検討します。

- request_id から access log、application error、storage error を追いやすくする。
- Drive upload failure に storage driver / bucket / object key / capacity classification を含める。
- Dataset import job detail に outbox attempts と ClickHouse free space snapshot を表示する。
- Docker Desktop 固有の disk pressure を local dev health check に含める。

## 次回 agent への注意

- 最初に `git status --short` を見る。
- 既存の未追跡ファイルや変更を勝手に削除しない。
- Drive upload 500 は SeaweedFS / S3 を必ず見る。
- ClickHouse disk error は Docker Desktop 全体の disk usage を必ず見る。
- `docker system prune --volumes` は使わない。消す volume を明示する。
- 失敗 job / dead outbox を DB update で無理に戻さない。
- 13GB file の検証では、必要容量を file size の 3 倍以上として見積もる。
- GitHub 情報が必要な場合は `gh` を使う。
