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

host を分けることで、Zitadel issuer を path proxy ではなく専用 origin として扱う。OIDC の設定は次の形に揃える。

```dotenv
APP_BASE_URL=http://haohao.local
FRONTEND_BASE_URL=http://haohao.local
ZITADEL_ISSUER=http://zitadel.haohao.local
ZITADEL_REDIRECT_URI=http://haohao.local/api/v1/auth/callback
ZITADEL_POST_LOGOUT_REDIRECT_URI=http://haohao.local/login
```

## 構成

Caddy は `compose.yaml` の `caddy` profile で起動する。既定の `make up` には含めない。

- `haohao.local` の `/api*`, `/schemas*`, `/openapi*`, `/docs*`, `/_docs*`, `/readyz`, `/healthz`, `/metrics` は backend へ転送する。
- それ以外の `haohao.local` request は Vite frontend へ転送する。
- `zitadel.haohao.local` は既存の Zitadel Traefik (`8081`) へ転送する。
- Caddy container から host process へは `host.docker.internal` を使う。
- 開発用途なので HTTP 固定。HTTPS はこの runbook では扱わない。

## 初期設定

開発機と別 PC の hosts に、開発機の LAN IP を登録する。

```text
192.168.1.28 haohao.local zitadel.haohao.local
```

IP は実際の開発機に合わせる。Linux / macOS は `/etc/hosts`、Windows は `C:\Windows\System32\drivers\etc\hosts` を編集する。

`.env` と `dev/zitadel/.env` を Caddy 用 URL に揃える。

```bash
scripts/configure-dev-caddy-env.sh
```

Zitadel が起動済みの場合、この script は dev bootstrap PAT を `.env` の `ZITADEL_MANAGEMENT_API_TOKEN` にも反映する。これにより招待 URL からの登録時に、Zitadel Human User の作成と未初期化ユーザーの復旧を行える。

host 名を変えたい場合は env で上書きする。

```bash
CADDY_HAOHAO_HOST=haohao.test \
CADDY_ZITADEL_HOST=zitadel.haohao.test \
scripts/configure-dev-caddy-env.sh
```

## 起動手順

Zitadel を起動または再起動する。

```bash
make zitadel-up
```

backend と frontend を起動する。

```bash
make backend-dev
make frontend-dev
```

Caddy を起動する。

```bash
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
