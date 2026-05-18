# Large Upload Storage Incident Runbook

作成日: 2026-05-16

この runbook は、HaoHao の大容量ファイル upload / Dataset import で、Drive、SeaweedFS、ClickHouse、Docker Desktop の容量不足が絡む障害を再調査・復旧するための手順です。

今回の実例:

- 13GB 級の Drive file upload が `/api/v1/drive/files` で 500 になった。
- access log には `drive.internal` だけが出て、原因が分からなかった。
- SeaweedFS 側では writable volume 枯渇が起きていた。
- その後、約 11.85GiB の `hacknernews.csv` を Dataset import したところ、ClickHouse が `Cannot reserve 25.20 MiB, not enough space` で失敗した。
- ClickHouse 自体の table/log が主因ではなく、Docker Desktop の Linux VM disk 全体が build cache で埋まっていた。

## まず見る症状

### Drive upload が 500 になる

代表 log:

```json
{
  "msg": "http request",
  "log_type": "access",
  "method": "POST",
  "path": "/api/v1/drive/files",
  "status": 500,
  "error_type": "urn:haohao:error:drive.internal",
  "error_code": "drive.internal",
  "error_detail": "Drive request failed. Contact support with the request ID."
}
```

この access log だけでは原因は特定できない。server-side の `application_error` と storage service の log を必ず見る。

2026-05-16 の対応で、raw Drive route の 5xx/507 でも `application_error` と stack が出るように修正済み。今後は同じ request_id 周辺で application error log を探す。

### Dataset import / outbox event が ClickHouse disk error で dead になる

代表 error:

```text
send clickhouse batch: code: 243, message: Cannot reserve 25.20 MiB, not enough space
```

これは ClickHouse が insert / merge / reserve 用の disk space を確保できない状態。ClickHouse table 単体が大きい場合もあるが、Docker Desktop では Docker Linux VM 全体の空き容量不足が原因になりやすい。

2026-05-16 の追加調査で、13GB 級 CSV import では次の複合要因が確認された。

- `dataset.import_requested` outbox event が 8 回 retry されていた。
- retry ごとに `DROP TABLE` + `CREATE TABLE` + CSV 再投入が走っていた。
- ClickHouse Atomic database は `DROP TABLE` 後も `database_atomic_delay_before_drop_table_sec=480` 秒の遅延削除を行う。
- そのため DROP 済み table が `/var/lib/clickhouse/metadata_dropped` と `/var/lib/clickhouse/store/...` に残り、retry が disk pressure を増幅していた。
- 2 回目の失敗では `hh_t_1_raw.ds_82ca25f91ba14170ab9358926a3baecb` の DROP 済み UUID `4198d00c-d032-41ef-92d4-969fc46bc2a3` が 24GB を占有していた。
- 同 UUID には 50,000 行単位の初期 part が 566 個あり、少なくとも 28,300,000 行、ClickHouse query log 上で 14.60GiB まで投入後に `Cannot reserve 25.20 MiB` で失敗していた。

現在の実装修正後は、Dataset import は以下の方針になっている。

- import 開始前に ClickHouse `system.disks.free_space` を確認する。
- 必要空き容量は `max(CLICKHOUSE_IMPORT_MIN_FREE_BYTES, dataset.byte_size * CLICKHOUSE_IMPORT_DISK_AMPLIFICATION_FACTOR)`。
- デフォルトは `CLICKHOUSE_IMPORT_MIN_FREE_BYTES=1073741824`、`CLICKHOUSE_IMPORT_DISK_AMPLIFICATION_FACTOR=3.0`。
- 不足している場合は table 作成や INSERT を始めず、job/dataset を failed にする。
- INSERT は raw table ではなく staging table に行い、成功時だけ raw table へ rename する。
- 失敗時は staging table を `DROP TABLE ... SYNC` で cleanup する。
- import failure は business failure として扱い、outbox の自動 retry で同じ巨大 import を 8 回繰り返さない。

この挙動は `a8d69834793d106cd84918f42bcd693a719aecca` (`Harden large upload storage handling`, 2026-05-19 00:45:58 +0900) で導入した。

現行挙動を確認する場合は、まず以下を見る。

- Drive error mapping: `backend/internal/api/drive_types.go`, `backend/internal/service/drive_errors.go`
- raw Drive application error logging: `backend/internal/api/drive_files.go`, `backend/internal/api/errors.go`
- SeaweedFS/S3 capacity classification: `backend/internal/service/s3_file_storage.go`
- Dataset disk check / staging import / cleanup: `backend/internal/service/dataset_service.go`
- config: `CLICKHOUSE_IMPORT_MIN_FREE_BYTES`, `CLICKHOUSE_IMPORT_DISK_AMPLIFICATION_FACTOR`

## Drive upload / SeaweedFS 調査

### 1. SeaweedFS log を同時刻で確認する

ユーザーから受け取った access log の `time` は通常 JST。Docker log は UTC 表示の場合がある。たとえば `2026-05-16T22:04:22+09:00` は `2026-05-16T13:04:22Z`。

```bash
docker logs --since 2026-05-16T13:00:00Z --until 2026-05-16T13:10:00Z haohao-seaweedfs
```

または直近:

```bash
docker logs --tail 200 haohao-seaweedfs
```

容量不足時の代表 log:

```text
Volume 11 reaches full capacity (effective=1075054845, limit=1073741824).
Volume 10 reaches full capacity (effective=1075918825, limit=1073741824).
Volume 8 reaches full capacity (effective=1076813455, limit=1073741824).
Volume 12 reaches full capacity (effective=1075813455, limit=1073741824).
Volume 9 reaches full capacity (effective=1079641011, limit=1073741824).
create 7 volume, created 0: Not enough data nodes found!
failed to find writable volumes for collection:haohao-drive-dev replication:000 ttl: error: No writable volumes
failed to find writable volumes ... no free volumes left
chunked upload failed: assign volume: all filers failed
putToFiler: chunked upload failed
```

この組み合わせが出ていれば、HaoHao API ではなく SeaweedFS の writable volume 枯渇が主因。

### 2. DB に Drive file row が作成されたか確認する

Drive upload route は storage 保存後に `file_objects` を作る。該当時刻の row がなければ、metadata 作成前の storage 保存で失敗している可能性が高い。

```bash
make sql ARGS="-v ON_ERROR_STOP=1 -c \"select id, public_id, original_filename, content_type, byte_size, storage_driver, scan_status, created_at, updated_at from file_objects where purpose='drive' order by created_at desc limit 10;\""
```

今回の実例では、13GB upload の該当 row は作成されていなかった。

### 3. SeaweedFS volume を初期化する

開発環境で SeaweedFS data を消してよい場合のみ実行する。PostgreSQL や ClickHouse は消さない。

まず volume を掴んでいる container を確認する:

```bash
docker ps -a --filter volume=haohao_seaweedfs-data --format '{{.ID}} {{.Names}} {{.Status}}'
```

停止済み container が volume を掴んでいる場合、`docker volume rm` は失敗する。

```text
Error response from daemon: remove haohao_seaweedfs-data: volume is in use - [...]
```

この場合は container を削除してから volume を削除する。

```bash
docker rm haohao-seaweedfs
docker volume rm haohao_seaweedfs-data
make seaweedfs-up
```

期待される結果:

```text
Volume haohao_seaweedfs-data Created
Container haohao-seaweedfs Started
```

### 4. 13GB 級 upload を継続的に扱う場合

`compose.yaml` の SeaweedFS は `weed mini -dir=/data` だけで起動している。

```yaml
command:
  - mini
  - -dir=/data
```

`weed mini` は開発用途で、volume size limit が小さく自動設定される。今回の log では各 volume が約 1GiB で full になっていた。

大容量 upload を繰り返すなら、開発用でも volume size limit を増やす。

```yaml
command:
  - mini
  - -dir=/data
  - -master.volumeSizeLimitMB=4096
```

注意:

- 13GB object は 4GiB volume でも複数 volume に分かれる。
- Docker Desktop の disk image / ホストの空き容量も必要。
- `S3FileStorage.PutObject` は現在、一度 `/tmp` に temp file を作ってから S3 PUT する。つまり upload 元 13GB + backend temp 13GB + SeaweedFS 保存分 13GB が同時に必要になり得る。
- 本番相当では `weed mini` ではなく、master / volume / filer / s3 gateway を分割し、volume server の容量と台数を明示する。

## Dataset import / ClickHouse 調査

### 1. job と outbox event を DB で確認する

URL 例:

```text
http://127.0.0.1:8080/jobs/dataset_import/019e30f6-4cf6-79d9-8a3b-1f0db8467928
http://127.0.0.1:8080/jobs/outbox_event/019e30f6-4cf7-7249-9756-9ff1fbfff0ce
```

`dataset_import_jobs`:

```bash
make sql ARGS="-v ON_ERROR_STOP=1 -c \"select public_id, tenant_id, dataset_id, source_file_object_id, requested_by_user_id, outbox_event_id, status, total_rows, valid_rows, invalid_rows, left(error_summary::text, 800) as error_summary, left(error_sample::text, 800) as error_sample, created_at, updated_at, completed_at from dataset_import_jobs where public_id = '<dataset_import_public_id>';\""
```

`outbox_events`:

```bash
make sql ARGS="-v ON_ERROR_STOP=1 -c \"select public_id, event_type, aggregate_type, aggregate_id, status, attempts, max_attempts, last_error, available_at, created_at, updated_at from outbox_events where public_id = '<outbox_event_public_id>';\""
```

`outbox_events.payload`:

```bash
make sql ARGS="-v ON_ERROR_STOP=1 -c \"select public_id, payload from outbox_events where public_id = '<outbox_event_public_id>';\""
```

今回の実例:

```text
outbox_event:
  event_type = dataset.import_requested
  aggregate_type = dataset
  status = dead
  attempts = 8
  max_attempts = 8
  last_error = send clickhouse batch: code: 243, message: Cannot reserve 25.20 MiB, not enough space
  payload = {"tenantId": 1, "datasetId": 2, "importJobId": 2}

dataset_import:
  status = failed
  total_rows = 0
  valid_rows = 0
  invalid_rows = 0
  error_summary = send clickhouse batch: code: 243, message: Cannot reserve 25.20 MiB, not enough space
```

### 2. 対象 dataset と source file を確認する

```bash
make sql ARGS="-v ON_ERROR_STOP=1 -c \"select dij.public_id as job_public_id, d.public_id as dataset_public_id, d.name as dataset_name, f.public_id as file_public_id, f.original_filename, f.content_type, f.byte_size, f.storage_driver, f.created_at as file_created_at from dataset_import_jobs dij left join datasets d on d.id=dij.dataset_id left join file_objects f on f.id=dij.source_file_object_id where dij.public_id = '<dataset_import_public_id>';\""
```

今回の実例:

```text
dataset_name = hacknernews
original_filename = hacknernews.csv
content_type = text/csv
byte_size = 12718039463
storage_driver = seaweedfs_s3
```

### 3. ClickHouse disk 空き容量を確認する

container 内の filesystem:

```bash
docker exec haohao-clickhouse df -h /var/lib/clickhouse /var/log/clickhouse-server /tmp
```

ClickHouse が認識している disk:

```bash
docker exec haohao-clickhouse clickhouse-client --query "SELECT name, formatReadableSize(total_space) AS total, formatReadableSize(free_space) AS free, formatReadableSize(keep_free_space) AS keep_free FROM system.disks"
```

今回の失敗時:

```text
Filesystem      Size  Used Avail Use% Mounted on
/dev/vda1        59G   56G   23M 100% /var/lib/clickhouse

system.disks:
default  58.37 GiB  22.75 MiB  0.00 B
```

`Cannot reserve 25.20 MiB` に対して free が `22.75 MiB` しかないので、原因は disk full と確定。

### 4. ClickHouse の table / log / Docker 全体のどれが主因か切り分ける

ClickHouse table usage:

```bash
docker exec haohao-clickhouse clickhouse-client --query "SELECT database, table, formatReadableSize(sum(bytes_on_disk)) AS disk, sum(rows) AS rows FROM system.parts WHERE active GROUP BY database, table ORDER BY sum(bytes_on_disk) DESC LIMIT 20"
```

filesystem usage:

```bash
docker exec haohao-clickhouse du -h -d 2 /var/lib/clickhouse | sort -h | tail -30
docker exec haohao-clickhouse du -h -d 2 /var/log/clickhouse-server /tmp | sort -h | tail -30
```

Docker 全体:

```bash
docker system df
```

今回の実例:

```text
ClickHouse data:
  /var/lib/clickhouse = 5.5G
  /var/log/clickhouse-server = 28M

largest active CH table:
  hh_t_1_raw.ds_8c5e9fcd2f0f44939da8712647840f06 = 871.09 MiB, 7,631,000 rows

Docker:
  Images = 18.33GB
  Local Volumes = 17.77GB
  Build Cache = 33.22GB
```

この場合、ClickHouse table ではなく Docker build cache が主因。

### 5. Docker build cache を削除する

まず build cache だけ削除する。これで十分に空くなら image prune は不要。

```bash
docker builder prune -af
```

今回の結果:

```text
Total: 33.22GB
```

削除後:

```bash
docker exec haohao-clickhouse df -h /var/lib/clickhouse /var/log/clickhouse-server /tmp
docker exec haohao-clickhouse clickhouse-client --query "SELECT name, formatReadableSize(total_space) AS total, formatReadableSize(free_space) AS free, formatReadableSize(keep_free_space) AS keep_free FROM system.disks"
docker system df
```

今回の回復後:

```text
/dev/vda1  59G  37G  20G  66%  /var/lib/clickhouse
system.disks free = 19.36 GiB
Build Cache = 0B
```

それでも足りない場合だけ image prune を検討する。

```bash
docker image prune -af
```

注意:

- `docker image prune -af` は未使用 image を削除する。再 build / 再 pull が必要になる可能性がある。
- `docker system prune --volumes` は volume も消すため危険。PostgreSQL / ClickHouse / SeaweedFS の dev data を失う可能性がある。明示的に data を消す意図がない限り使わない。

## 失敗 job の再実行

Disk を空けても、既に terminal 状態になった job は自動再開しない。

今回の実例:

```text
dataset_import_jobs.status = failed
outbox_events.status = dead
```

推奨:

1. UI / API から失敗 dataset を削除、または別名で作り直す。
2. 同じ CSV を再 upload / import する。
3. 実行中に ClickHouse free space を監視する。

監視:

```bash
docker exec haohao-clickhouse clickhouse-client --query "SELECT name, formatReadableSize(free_space) FROM system.disks"
```

手動で `dataset_import_jobs` / `outbox_events` を `pending` に戻す方法は避ける。理由:

- failed dataset の status / raw_table / columns の整合性を壊しやすい。
- `outbox_events.attempts` や `available_at` も調整が必要。
- partial table が残っている場合、import の再実行経路が想定通り recreate するか確認が必要。

開発環境でどうしても手動復旧する場合は、事前に dataset / import job / outbox / ClickHouse table の状態を全て控える。

## 部分投入と残骸確認

失敗後に ClickHouse table が部分的に残ることがある。

raw dataset tables:

```bash
docker exec haohao-clickhouse clickhouse-client --query "SELECT database, name, total_rows, formatReadableSize(total_bytes) FROM system.tables WHERE database='hh_t_1_raw' ORDER BY total_bytes DESC"
```

system parts:

```bash
docker exec haohao-clickhouse clickhouse-client --query "SELECT database, table, partition, name, active, rows, formatReadableSize(bytes_on_disk), modification_time FROM system.parts WHERE database='hh_t_1_raw' ORDER BY bytes_on_disk DESC LIMIT 20"
```

今回の実例:

```text
hh_t_1_raw.ds_8c5e9fcd2f0f44939da8712647840f06  7,631,000 rows  871.09 MiB
hh_t_1_raw.ds_4c0525b9593245db8ecc0d09524beaf5  0 rows         0.00 B
```

失敗した `hacknernews` の raw table は 0 rows / 0 bytes だったため、ClickHouse 側に大きな partial data は残っていなかった。

## よくある判断ミス

### access log の 500 だけで API bug と判断する

Drive upload は storage dependency failure でも API 側は 500/507 を返す。SeaweedFS / S3 の log と application error log を必ず見る。

### ClickHouse error だから ClickHouse table が大きすぎると決める

Docker Desktop では ClickHouse container の `/var/lib/clickhouse` は Docker Linux VM の同じ disk 上にある。Docker build cache / images / unrelated volumes が disk を埋めると ClickHouse は書けなくなる。

### `docker system prune --volumes` を安易に使う

これは PostgreSQL / ClickHouse / SeaweedFS の volume を消し得る。消す対象を決めてから `docker volume rm <name>` する。

### 13GB file の必要容量を 13GB と見積もる

実際は以下が同時に必要になり得る。

- source file
- browser / backend upload stream
- backend の S3 temp file
- SeaweedFS object body
- ClickHouse import data
- ClickHouse merge / reservation 用 free space

大容量検証前は、Docker Desktop disk と host disk の両方に十分な余裕を確保する。

## 関連コード

Drive upload / error mapping:

- `backend/internal/api/drive_files.go`
- `backend/internal/api/drive_types.go`
- `backend/internal/api/errors.go`
- `backend/internal/service/s3_file_storage.go`
- `backend/internal/service/drive_errors.go`

Dataset import / ClickHouse:

- `backend/internal/service/dataset_service.go`
- `backend/internal/service/outbox_handler.go`
- `backend/internal/service/system_job_service.go`
- `db/queries/datasets.sql`
- `db/queries/outbox.sql`

Docker / local infra:

- `compose.yaml`
- `Makefile`
- `docs/TUTORIAL_SEAWEEDFS_DRIVE_PLAN.md`
- `docs/RUNBOOK_OBSERVABILITY.md`

## 2026-05-16 の実施履歴

### Drive / SeaweedFS

1. 13GB upload が `/api/v1/drive/files` で 500。
2. SeaweedFS log に `No writable volumes` / `no free volumes left` / `chunked upload failed` を確認。
3. `file_objects` に該当 Drive row がないことを確認。
4. raw Drive route の 5xx/507 application logging と stack trace を実装。
5. S3/SeaweedFS capacity error を `drive.storage_capacity_exhausted` / HTTP 507 に分類するよう実装。
6. 停止済み `haohao-seaweedfs` container が volume を掴んでいたため削除。
7. `haohao_seaweedfs-data` volume を削除。
8. `make seaweedfs-up` で空の SeaweedFS を再作成。

### Dataset import / ClickHouse

1. `dataset_import/019e30f6-4cf6-79d9-8a3b-1f0db8467928` と `outbox_event/019e30f6-4cf7-7249-9756-9ff1fbfff0ce` を調査。
2. outbox は `dead`, attempts `8/8`。
3. import job は `failed`。
4. source file は `hacknernews.csv`, `12718039463 bytes`, `seaweedfs_s3`。
5. ClickHouse free space が `22.75 MiB` しかないことを確認。
6. `docker system df` で build cache `33.22GB` を確認。
7. `docker builder prune -af` を実行。
8. ClickHouse free space が `19.36 GiB` まで回復。
