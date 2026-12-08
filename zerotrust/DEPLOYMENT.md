# Docker deployment: Gateway + Resource Dashboard

## File locations

Place these files at the root of the Zero Trust repository:

- `gateway/Dockerfile`
- `resource/Dockerfile`
- `docker-compose.yml`
- `.dockerignore`
- `gateway/.env` (create from `gateway/.env.example`)
- `resource/.env` (create from `resource/.env.example`)

The Gateway Docker build context is the repository root because `gateway/go.mod`
uses `replace zerotrust => ..` and imports `zerotrust/x/zt/types`.

## Environment files

### `resource/.env`

Copy `resource/.env.example` to `resource/.env`, then set:

- `ADMIN_USERNAME`: dashboard username.
- `ADMIN_PASSWORD`: strong dashboard password.
- `ADMIN_SESSION_SECRET`: random secret of at least 32 characters.
- `RESOURCE_INTERNAL_TOKEN`: random shared secret of at least 32 characters.
- `ADMIN_COOKIE_SECURE=false` for local HTTP. Set true behind HTTPS.

`RESOURCE_REGISTRY_FILE` is `/app/data/resources.json` inside the container.
The Compose named volume `resource-registry` persists this file across container
recreation.

### `gateway/.env`

Copy `gateway/.env.example` to `gateway/.env`. Preserve any existing project
settings, and set:

- `CHAIN_GRPC_ADDR`: Cosmos gRPC address reachable from the container.
- `CHAIN_ID`: your actual chain ID.
- `CHAIN_RPC_ADDR`: Cosmos RPC address reachable from the container.
- `GATEWAY_KEY_NAME`: key name used by `recordAudit`.
- `KEYRING_BACKEND`: the backend used by that key.
- `RESOURCE_INTERNAL_TOKEN`: exactly the same value as in `resource/.env`.

For Docker Desktop with the chain running on the host, use
`host.docker.internal:9090` and `tcp://host.docker.internal:26657`. If the chain
runs as another Compose service, use that service name instead.

## Cosmos CLI binary and keyring

`audit.go` invokes `zerotrustd` as an external executable. Before starting
Compose, build the CLI binary from the repository root (assuming the standard
Cosmos app entrypoint `./cmd/zerotrustd`):

```bash
mkdir -p bin
 go build -o ./bin/zerotrustd ./cmd/zerotrustd
```

The binary must exist at `./bin/zerotrustd`; Compose mounts it read-only at
`/usr/local/bin/zerotrustd`.

Copy the Cosmos CLI home used by the `gateway` key into the repository root as
`./.gateway-home`. The Compose file mounts this directory at
`/home/app/.zerotrust`. If your app uses a different default home directory,
update this mount to match it. Ensure the mounted home contains the keyring
entry for `GATEWAY_KEY_NAME` and any required CLI configuration.

## Start

From the repository root:

```bash
cp resource/.env.example resource/.env
cp gateway/.env.example gateway/.env
# Edit both files; use the same RESOURCE_INTERNAL_TOKEN in both.
# Build the CLI binary and prepare .gateway-home as described above.
docker compose up --build -d
```

Dashboard: `http://localhost:8080/admin`
Gateway health: `http://localhost:8080/health`

Resource port 8081 is not published to the host. Gateway and Resource share a
private Compose bridge network; only Gateway publishes port 8080.

## Register a resource

For the existing Resource API, an example Registry entry is:

```json
{
  "resource_id": "doc-001",
  "name": "Document 001",
  "endpoint": "http://resource:8081",
  "base_path": "/documents/doc-001"
}
```

The Resource ID must already exist on Blockchain and match the ID sent in the
Gateway `/access` request. Dashboard registration itself does not submit a
Blockchain transaction.

## Notes

- Do not commit either `.env` file, `bin/zerotrustd`, or `.gateway-home`.
- If the chain is not on the host, change the two chain addresses to the
  container-reachable hostname.
- If the actual CLI main package is not `./cmd/zerotrustd`, change the build
  command to the repository's real CLI package path.
