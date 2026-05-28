# Development Caddy Reverse Proxy Runbook

作成日: 2026-05-20

## 背景

HaoHao の通常開発構成は、frontend、backend、Zitadel が別々の origin で動く。

| Service | 既定 URL |
| --- | --- |
| Vite frontend | `http://127.0.0.1:5173` |
| Go backend | `http://127.0.0.1:8080` |
| Zitadel dev stack | `http://localhost:8081` |

この形は同じ PC の browser だけで使う場合は単純だが、別 PC から開発環境へ入ると `localhost` と `127.0.0.1` が別 PC 自身を指してしまう。特に OIDC は issuer、authorize endpoint、callback URL、post logout URL が厳密に一致するため、ひとつでも loopback URL が混ざると login が失敗する。

## 課題

- 別 PC の browser から `http://<dev-machine-ip>:5173/login` を開くと、Zitadel authorize URL が `localhost:8081` に向きやすい。
- `ZITADEL_REDIRECT_URI` を LAN IP に直しても、Zitadel application 側の allowed redirect URI や Login v2 base URI が残っていると失敗する。
- IP address を env に直接入れると、開発機の IP が変わるたびに `.env`、`dev/zitadel/.env`、Zitadel Console 設定を直す必要がある。
- frontend、backend、Zitadel を port で覚える必要があり、client PC から見える public URL と service 内部 URL の区別が曖昧になりやすい。

## 目的

Caddy を開発用 edge proxy として置き、browser から見える URL を固定する。

| Public URL | Upstream |
| --- | --- |
| `http://haohao.local` | Vite frontend + Go backend API |
| `http://zitadel.haohao.local` | Zitadel dev stack |
| `http://postgres.haohao.local` | pgweb for local PostgreSQL |
| `http://redis.haohao.local` | redis-commander for local Redis |
| `http://mailpit.haohao.local` | Mailpit UI |
| `http://clickhouse.haohao.local` | ClickHouse HTTP interface |
| `http://seaweedfs.haohao.local` | SeaweedFS master UI |
| `http://seaweedfs-filer.haohao.local` | SeaweedFS filer UI |

host を分けることで、Zitadel issuer を path proxy ではなく専用 origin として扱う。OIDC の設定は次の形に揃える。

```dotenv
APP_BASE_URL=http://haohao.local
FRONTEND_BASE_URL=http://haohao.local
ZITADEL_ISSUER=http://zitadel.haohao.local
ZITADEL_REDIRECT_URI=http://haohao.local/api/v1/auth/callback
ZITADEL_POST_LOGOUT_REDIRECT_URI=http://haohao.local/login
```

## 構成

Caddy は `compose.yaml` の `caddy` profile で起動する。現在の `make up` には Caddy profile も含める。

- `haohao.local` の `/api*`, `/schemas*`, `/openapi*`, `/docs*`, `/_docs*`, `/readyz`, `/healthz`, `/metrics` は backend へ転送する。
- それ以外の `haohao.local` request は Vite frontend へ転送する。
- `zitadel.haohao.local` は既存の Zitadel Traefik (`8081`) へ転送する。
- `postgres.haohao.local` は Caddy profile で起動する pgweb へ転送する。標準 Caddy は PostgreSQL の raw TCP protocol を proxy しないため、DB 接続そのものは従来どおり `DATABASE_URL` / `make psql` を使う。
- `redis.haohao.local` は Caddy profile で起動する redis-commander へ転送する。Redis の raw TCP protocol は Caddy 経由では扱わない。
- `mailpit.haohao.local` は Mailpit UI (`8025`) へ転送する。
- `clickhouse.haohao.local` は ClickHouse HTTP interface (`8123`) へ転送する。
- `seaweedfs.haohao.local` は SeaweedFS master UI (`9333`) へ転送する。
- `seaweedfs-filer.haohao.local` は SeaweedFS filer UI (`8888`) へ転送する。SeaweedFS は `make up` で起動する。個別に起動する場合は `make seaweedfs-up` を使う。
- Caddy container から host process へは `host.docker.internal` を使う。
- 既定構成は HTTP 固定。HTTPS が必要な場合は、この runbook の「ローカル HTTPS を警告なしで使う」を明示的に適用する。

## 初期設定

開発機と別 PC の hosts に、開発機の LAN IP を登録する。

```text
192.168.1.28 haohao.local zitadel.haohao.local postgres.haohao.local redis.haohao.local mailpit.haohao.local clickhouse.haohao.local seaweedfs.haohao.local seaweedfs-filer.haohao.local
```

IP は実際の開発機に合わせる。Linux / macOS は `/etc/hosts`、Windows は `C:\Windows\System32\drivers\etc\hosts` を編集する。

別 PC から使う場合は、その別 PC の hosts で `haohao.local` を `127.0.0.1` に向けない。`127.0.0.1` は接続元自身を指すため、開発機ではなく client PC の port 80 / 443 / 5173 へ接続しに行く。

悪い例:

```text
127.0.0.1 haohao.local zitadel.haohao.local
192.168.1.28 haohao.local zitadel.haohao.local
```

このように同じ host が複数行にあると、OS や resolver の挙動によって先に `127.0.0.1` が使われる。別 PC では LAN IP の行だけにする。

`.env` と `dev/zitadel/.env` を Caddy 用 URL に揃える。

```bash
scripts/configure-dev-caddy-env.sh
```

Zitadel が起動済みの場合、この script は dev bootstrap PAT を `.env` の `ZITADEL_MANAGEMENT_API_TOKEN` にも反映する。これにより招待 URL からの登録時に、Zitadel Human User の作成と未初期化ユーザーの復旧を行える。

host 名を変えたい場合は env で上書きする。

```bash
CADDY_HAOHAO_HOST=haohao.test \
CADDY_ZITADEL_HOST=zitadel.haohao.test \
CADDY_POSTGRES_HOST=postgres.haohao.test \
CADDY_REDIS_HOST=redis.haohao.test \
CADDY_MAILPIT_HOST=mailpit.haohao.test \
CADDY_CLICKHOUSE_HOST=clickhouse.haohao.test \
CADDY_SEAWEEDFS_MASTER_HOST=seaweedfs.haohao.test \
CADDY_SEAWEEDFS_FILER_HOST=seaweedfs-filer.haohao.test \
scripts/configure-dev-caddy-env.sh
```

## 起動手順

Docker 開発サービス、SeaweedFS、Caddy、Zitadel を起動する。

```bash
make up
```

backend と frontend を起動する。

```bash
make backend-dev
make frontend-dev
```

Caddy だけを個別に起動する場合:

```bash
make caddy-up
```

`make caddy-up` は Caddy profile の補助 UI として pgweb と redis-commander も起動する。SeaweedFS UI も Caddy 経由で使う場合は、`make up` または `make seaweedfs-up` で SeaweedFS を起動しておく。

```bash
make seaweedfs-up
make caddy-up
```

ログを見る場合:

```bash
make caddy-logs
```

停止する場合:

```bash
make caddy-down
```

## ローカル HTTPS を警告なしで使う

既定の Caddy 開発構成は HTTP だけを公開する。`https://haohao.local/` を開くと接続できない、または証明書警告が出るのは正常な挙動である。

警告なしの HTTPS にするには、server certificate だけでなく、その certificate を発行した CA を browser / OS が信頼している必要がある。`haohao.local` は public DNS の実ドメインではないため、通常の Let's Encrypt HTTP-01 では証明書を取れない。現実的な選択肢は次の 3 つ。

| 方法 | 向いている用途 | 注意点 |
| --- | --- | --- |
| `mkcert` | 開発機と少数の client PC | mkcert の root CA を接続元端末ごとに信頼させる必要がある |
| Caddy `tls internal` | Caddy だけで閉じたいローカル検証 | Caddy の local CA root を接続元端末ごとに信頼させる必要がある |
| 実ドメイン + DNS-01 | 共有検証環境、警告なしを全員に配りたい場合 | DNS 管理と ACME DNS challenge 設定が必要 |

`haohao.local` のまま LAN 内で使うなら、まず `mkcert` を使うのが一番単純。

### mkcert で証明書を作る

開発機で `mkcert` を入れ、開発機の OS trust store に root CA を入れる。

```bash
mkcert -install
```

証明書を作る。LAN IP でも直接アクセスする可能性があるなら IP も SAN に入れる。

```bash
mkdir -p dev/caddy/certs
mkcert \
  -cert-file dev/caddy/certs/haohao.local.pem \
  -key-file dev/caddy/certs/haohao.local-key.pem \
  haohao.local "*.haohao.local" 192.168.1.28
```

`dev/caddy/certs` は private key を含むため commit しない。必要なら `.gitignore` に次を追加する。

```gitignore
dev/caddy/certs/
```

別 PC / Mac / iPhone / Android からも警告なしで開くには、mkcert の root CA をその端末へ配布して信頼させる。root CA の場所は次で確認できる。

```bash
mkcert -CAROOT
```

配布するのは root CA certificate だけにする。`rootCA-key.pem` は CA の秘密鍵なので配布しない。

### Caddy を HTTPS 対応にする

`compose.yaml` の Caddy service に 443 の公開と certificate mount を追加する。

```yaml
services:
  caddy:
    ports:
      - "${CADDY_HTTP_PORT:-80}:80"
      - "${CADDY_HTTPS_PORT:-443}:443"
    volumes:
      - ./dev/caddy/Caddyfile:/etc/caddy/Caddyfile:ro
      - ./dev/caddy/certs:/certs:ro
      - caddy-data:/data
      - caddy-config:/config
```

`.env` に HTTPS port を追加する。

```dotenv
CADDY_HTTPS_PORT=443
```

`dev/caddy/Caddyfile` は HTTP と HTTPS を両方受ける形にする。HTTPS 側で `tls` に mkcert の certificate / key を指定する。

```caddyfile
{
	auto_https off
}

http://{$CADDY_HAOHAO_HOST:haohao.local} {
	redir https://{host}{uri} 308
}

https://{$CADDY_HAOHAO_HOST:haohao.local} {
	tls /certs/haohao.local.pem /certs/haohao.local-key.pem

	@backend path /api* /schemas* /openapi* /docs* /_docs* /readyz /healthz /metrics

	handle @backend {
		reverse_proxy {$CADDY_BACKEND_UPSTREAM:host.docker.internal:8080}
	}

	handle {
		reverse_proxy {$CADDY_FRONTEND_UPSTREAM:host.docker.internal:5173}
	}
}

http://{$CADDY_ZITADEL_HOST:zitadel.haohao.local} {
	redir https://{host}{uri} 308
}

https://{$CADDY_ZITADEL_HOST:zitadel.haohao.local} {
	tls /certs/haohao.local.pem /certs/haohao.local-key.pem
	reverse_proxy {$CADDY_ZITADEL_UPSTREAM:host.docker.internal:8081}
}
```

補助 UI も HTTPS にしたい場合は、`postgres.haohao.local` なども同じように `http://...` から `https://...` へ redirect し、HTTPS site block 側に `tls /certs/haohao.local.pem /certs/haohao.local-key.pem` と `reverse_proxy` を置く。

HaoHao / Zitadel の URL も HTTPS に揃える。

```dotenv
APP_BASE_URL=https://haohao.local
FRONTEND_BASE_URL=https://haohao.local
ZITADEL_ISSUER=https://zitadel.haohao.local
ZITADEL_REDIRECT_URI=https://haohao.local/api/v1/auth/callback
ZITADEL_POST_LOGOUT_REDIRECT_URI=https://haohao.local/login
COOKIE_SECURE=true
```

Zitadel Console の Web application にも HTTPS の redirect URI と post logout redirect URI を追加する。

```text
Redirect URI:
https://haohao.local/api/v1/auth/callback

Post logout redirect URI:
https://haohao.local/login
```

ローカル HTTP 検証も残したい場合は、既存の `http://haohao.local/...` URI を削除せず併存させる。

### HTTPS 化後の検証

Caddy の compose config を確認する。

```bash
docker compose --profile caddy config --quiet
```

Caddy を再作成する。

```bash
make caddy-up
```

443 が公開されていることを確認する。

```bash
docker compose --profile caddy ps caddy
```

期待値は `0.0.0.0:443->443/tcp` が表示されること。

HTTP から HTTPS へ redirect されることを確認する。

```bash
curl -I http://haohao.local/
```

期待値は `308` と `Location: https://haohao.local/`。

HTTPS の証明書検証込みで通ることを確認する。`-k` を付けると証明書検証を無効化してしまうため、警告なし HTTPS の確認には使わない。

```bash
curl -I https://haohao.local/
curl -I https://zitadel.haohao.local/.well-known/openid-configuration
```

browser では次を確認する。

1. `https://haohao.local/` が証明書警告なしで開く。
2. login 開始時の authorize URL が `https://zitadel.haohao.local/...` になる。
3. callback の `redirect_uri` が `https://haohao.local/api/v1/auth/callback` になる。
4. logout 後に `https://haohao.local/login` へ戻る。

### Caddy `tls internal` を使う場合

mkcert の代わりに Caddy の local CA を使うこともできる。その場合の site block は次のようになる。

```caddyfile
https://{$CADDY_HAOHAO_HOST:haohao.local} {
	tls internal

	@backend path /api* /schemas* /openapi* /docs* /_docs* /readyz /healthz /metrics

	handle @backend {
		reverse_proxy {$CADDY_BACKEND_UPSTREAM:host.docker.internal:8080}
	}

	handle {
		reverse_proxy {$CADDY_FRONTEND_UPSTREAM:host.docker.internal:5173}
	}
}
```

ただし、警告を消すには Caddy が生成した root CA を接続元端末へ信頼登録する必要がある。container 内の CA は Caddy data volume に保存されるため、取り出しと配布の手間がある。少数端末の開発では mkcert の方が扱いやすい。

## Bruno で API を確認する

Bruno は desktop API client なので、Caddy の upstream service としては追加しない。HaoHao API へは既存の `http://haohao.local` を使う。

repo には Caddy 開発用の Bruno collection を置く。

```text
bruno/haohao
```

Bruno app でこの directory を collection として開き、environment に `local-caddy` を選ぶ。初期変数は次のとおり。

```text
baseUrl=http://haohao.local
tenantSlug=acme
sessionId=
csrfToken=
```

非認証 smoke request は、Caddy と backend が起動していればそのまま実行できる。

- `System / Readiness`: `GET {{baseUrl}}/readyz`
- `System / Auth Settings`: `GET {{baseUrl}}/api/v1/auth/settings`
- `System / OpenAPI YAML`: `GET {{baseUrl}}/docs/openapi.yaml`

認証付き request は、先に browser で `http://haohao.local/login` にログインする。DevTools の Application / Storage で `SESSION_ID` と `XSRF-TOKEN` Cookie を確認し、Bruno の `local-caddy` environment の `sessionId` と `csrfToken` に貼り付ける。

OpenAPI から Bruno 側へ全量 import したい場合は、Bruno の OpenAPI import で次の URL を指定する。

```text
http://haohao.local/docs/openapi.yaml
```

CLI を使う場合、`bru` が入っていれば非認証 smoke request だけを実行できる。

```bash
cd bruno/haohao
bru run --env local-caddy --tags smoke
```

2026-05-21 の実地確認では、sandbox 内の通常権限では `haohao.local:80` への接続が `EPERM` になったが、Docker/Caddy と同じローカルネットワークへ接続できる権限で実行すると次の 3 request がすべて `200 OK` になった。

```text
System/Readiness
System/Auth Settings
System/OpenAPI YAML
```

Bruno collection には secret や実 Cookie 値を commit しない。`local-caddy` environment の `sessionId` と `csrfToken` は空のまま commit し、必要な開発者が自分の browser session から一時的に貼り付ける。

## Zitadel application 設定

Zitadel Console で HaoHao browser login 用 Web application を開き、redirect URI と post logout redirect URI を追加する。

```text
Redirect URI:
http://haohao.local/api/v1/auth/callback

Post logout redirect URI:
http://haohao.local/login
```

既存の `127.0.0.1` URI は同じ PC だけで検証する場合に便利なので、削除せず併存させてよい。

Console 自体は次で開く。

```text
http://zitadel.haohao.local/ui/console?login_hint=zitadel-admin@zitadel.localhost
```

## 検証

Caddy の compose config を確認する。

```bash
docker compose --profile caddy config --quiet
```

Zitadel compose config を確認する。

```bash
docker compose --env-file dev/zitadel/.env.example -f dev/zitadel/docker-compose.yml config --quiet
```

frontend build を確認する。

```bash
npm --prefix frontend run build
```

Caddy 起動後、host header 経由で転送先を確認する。

```bash
curl -I -H 'Host: haohao.local' http://127.0.0.1/login
curl -I -H 'Host: haohao.local' http://127.0.0.1/api/v1/auth/settings
curl -I -H 'Host: zitadel.haohao.local' http://127.0.0.1/.well-known/openid-configuration
curl -I -H 'Host: redis.haohao.local' http://127.0.0.1/
curl -I -H 'Host: mailpit.haohao.local' http://127.0.0.1/
curl -I -H 'Host: clickhouse.haohao.local' http://127.0.0.1/
curl -I -H 'Host: seaweedfs.haohao.local' http://127.0.0.1/
curl -I -H 'Host: seaweedfs-filer.haohao.local' http://127.0.0.1/
curl -I http://haohao.local/docs/openapi.yaml
```

pgweb は `HEAD /` に `404` を返す場合があるため、PostgreSQL UI は `GET` で確認する。

```bash
curl -fsS -o /tmp/haohao-postgres-ui.html -w 'postgres %{http_code}\n' -H 'Host: postgres.haohao.local' http://127.0.0.1/
```

補助 UI を含めた container の起動状態を確認する。

```bash
docker compose --profile caddy ps
```

期待値:

- `haohao-caddy` が `Up`。
- `haohao-postgres-ui` が `Up`。
- `haohao-redis-ui` が `Up` または `healthy`。
- `haohao-mailpit` が `Up` または `healthy`。
- `haohao-clickhouse` が `healthy`。
- SeaweedFS UI も使う場合は、`haohao-seaweedfs` が `Up`。起動していなければ `make seaweedfs-up` を実行する。

2026-05-21 の実地確認では、`make caddy-up` 後に `haohao-caddy`、`haohao-postgres-ui`、`haohao-redis-ui`、`haohao-mailpit`、`haohao-clickhouse`、`haohao-seaweedfs` が起動していることを `docker compose --profile caddy ps` で確認した。さらに Caddy 経由で次の応答を確認した。

```text
postgres.haohao.local        GET  / -> 200
redis.haohao.local           HEAD / -> 200
mailpit.haohao.local         HEAD / -> 200
clickhouse.haohao.local      HEAD / -> 200
seaweedfs.haohao.local       HEAD / -> 200
seaweedfs-filer.haohao.local HEAD / -> 200
```

login redirect を確認する。

```bash
curl -sS -D - -o /dev/null http://haohao.local/api/v1/auth/login
```

期待値:

- `Location` が `http://zitadel.haohao.local/oauth/v2/authorize...` になる。
- query の `redirect_uri` が `http://haohao.local/api/v1/auth/callback` になる。

別 PC からの browser smoke では次を確認する。

1. `http://haohao.local/login` を開ける。
2. **Sign in with Zitadel** が `http://zitadel.haohao.local/oauth/v2/authorize...` へ遷移する。
3. Tenant Admin の Invitations で作成した招待は、`http://haohao.local/invitations/accept?token=...` の HaoHao URL だけをユーザーに見せる。
4. 招待 URL から登録し、HaoHao の session が発行される。
5. logout 後に HaoHao session が消え、再度 Sign in with Zitadel した時に `localhost` や LAN IP ではなく `zitadel.haohao.local` を使う。

Account settings の browser smoke では次も確認する。

1. `/login` に **Forgot password?** が表示される。
2. `/forgot-password` で password reset request が成功メッセージを返す。
3. `/account` で display name を変更できる。
4. email change request が成功し、verification code 入力欄が表示される。
5. password change 後、logout して新しい password で Zitadel login できる。

2026-05-21 の実地確認では、Caddy 経由の `http://haohao.local` と `http://zitadel.haohao.local` で、forgot password、Zitadel login、profile update、email change request、password change、変更後 password による再ログインまで確認した。email verification code の最終入力は、実メールまたは返却コードの取得が必要なため、mail delivery 設定に依存する。

## トラブルシューティング

### `haohao.local` が開けない

hosts が開発機と client PC の両方に入っているか確認する。client PC から `ping haohao.local` したとき、開発機の LAN IP に解決される必要がある。

`http://192.168.1.28:5173/` は開けるが `https://haohao.local/` が開けない場合、まず protocol と port を分けて考える。

- `192.168.1.28:5173` は Vite dev server へ直接接続している。
- `http://haohao.local/` は Caddy の port 80 へ接続している。
- `https://haohao.local/` は Caddy の port 443 へ接続している。

既定構成では Caddy は port 80 だけを host に公開し、Caddyfile も `http://...` site block だけを定義する。`docker compose --profile caddy ps caddy` で `0.0.0.0:80->80/tcp` だけが表示され、`0.0.0.0:443->443/tcp` がなければ `https://haohao.local/` は動かない。この場合は `http://haohao.local/` を使うか、「ローカル HTTPS を警告なしで使う」を適用する。

開発機または client PC で名前解決先を確認する。

```bash
getent hosts haohao.local
```

macOS では次を使う。

```bash
dscacheutil -q host -a name haohao.local
```

別 PC から使う場合、`haohao.local` が `127.0.0.1` に解決されてはいけない。次のように `127.0.0.1` と LAN IP の両方に同じ host を置くと、`127.0.0.1` が先に返り、client PC 自身へ接続してしまうことがある。

```text
127.0.0.1 haohao.local
192.168.1.28 haohao.local
```

別 PC の hosts は LAN IP の行だけにする。

```text
192.168.1.28 haohao.local zitadel.haohao.local
```

### `make caddy-up` が port 80 conflict で失敗する

既に port 80 を使う service がある。別 port で起動する場合は `.env` の `CADDY_HTTP_PORT` を変更し、URL も port 付きにする。

```dotenv
CADDY_HTTP_PORT=8082
APP_BASE_URL=http://haohao.local:8082
FRONTEND_BASE_URL=http://haohao.local:8082
ZITADEL_ISSUER=http://zitadel.haohao.local:8082
ZITADEL_REDIRECT_URI=http://haohao.local:8082/api/v1/auth/callback
ZITADEL_POST_LOGOUT_REDIRECT_URI=http://haohao.local:8082/login
```

### 補助 UI の container が起動していないように見える

`postgres-ui` と `redis-ui` は `caddy` profile の service なので、通常の `docker compose ps` だけでは意図した起動対象を見落とすことがある。まず次を使う。

```bash
docker compose --profile caddy ps
```

`haohao-postgres-ui` や `haohao-redis-ui` がない場合は、Caddy profile を起動する。

```bash
make caddy-up
```

SeaweedFS は `seaweedfs` profile の service なので、Caddy profile だけでは新規起動されない。SeaweedFS の master / filer UI を使う場合は次を実行する。

```bash
make seaweedfs-up
make caddy-up
```

container は起動しているが browser で `*.haohao.local` が開けない場合は、Caddy ではなく OS の名前解決を疑う。開発機で使うなら `127.0.0.1`、別 PC から使うなら開発機の LAN IP を hosts に登録する。

```text
127.0.0.1 haohao.local zitadel.haohao.local postgres.haohao.local redis.haohao.local mailpit.haohao.local clickhouse.haohao.local seaweedfs.haohao.local seaweedfs-filer.haohao.local
```

### Zitadel が `redirect_uri is missing in the client configuration` を返す

Zitadel application に `http://haohao.local/api/v1/auth/callback` が登録されていない。Console で redirect URI を追加する。

### Invitation 登録で `Zitadel identity provisioning is not configured` が出る

backend が `ZITADEL_MANAGEMENT_API_TOKEN` なしで起動している。Zitadel 起動後に次を実行し、backend を再起動する。

```bash
scripts/configure-dev-caddy-env.sh
make backend-dev
```

現在の招待 UX では、invitation 作成時点では Zitadel user を作らない。Zitadel Management API token が必要になるのは、ユーザーが HaoHao の招待 URL から登録し、backend が Zitadel Human User を作成または復旧する時である。

### Account email change が `internal server error` になる

Zitadel Management API token と user API の応答を確認する。Zitadel v2 の email change payload は `{"email":"new@example.com","sendCode":{}}` の形にする。`sendCode.email` のように email をネストすると provider 側で拒否される。

### Zitadel login 画面への redirect が `localhost` のまま

`dev/zitadel/.env` の `ZITADEL_DOMAIN` が `zitadel.haohao.local` になっているか確認し、`make zitadel-up` を再実行する。

既存 dev DB に古い Login v2 base URI が projection として残っている場合がある。まず Console から instance feature / login 設定を更新する。ローカル dev を急いで復旧するだけなら、DB projection の `login_v2` base URI を確認する。

```sql
SELECT key, value
FROM projections.instance_features5
WHERE key = 'login_v2';
```

本番や共有環境で projection を直接書き換えない。

### Vite が blocked host を返す

`frontend/vite.config.ts` は既定で `haohao.local` を許可する。別 host を使う場合は frontend 起動時に `VITE_ALLOWED_HOSTS` を追加する。

```bash
VITE_ALLOWED_HOSTS=haohao.test make frontend-dev
```
