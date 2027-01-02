---
sidebar_position: 1
title: Installation
description: Deploy Posta with Docker Compose or from source
---

# Installation

Posta can be deployed using Docker Compose (recommended) or built from source.

:::tip Don't want to write Docker Compose?
Deploy the same self-hosted Posta from the [Miabi Marketplace](https://marketplace.miabi.io/templates/posta) — a ready-to-run template with a dedicated worker, provisioned and managed for you. See [Managed Posta](./managed-posta).
:::

:::tip
Ready-to-use Docker Compose files and Miabi manifests are in the [`deploy/`](https://github.com/goposta/posta/tree/main/deploy) folder of the repository. To run Posta on Miabi from a manifest or by hand in its console, see [Deploy on Miabi](./miabi).
:::

## Docker Compose — Embedded Worker (Simple)

This setup runs Posta with the embedded worker enabled. The email processing worker runs inside the main server process, so no separate worker container is required. Ideal for development and small deployments.

See [`deploy/compose/compose.yml`](https://github.com/goposta/posta/blob/main/deploy/compose/compose.yml)

```yaml
services:
  posta:
    image: jkaninda/posta:latest
    ports:
      - "9000:9000"
    environment:
      POSTA_DB_HOST: posta-db
      POSTA_DB_NAME: posta
      POSTA_DB_USER: posta
      POSTA_DB_PASSWORD: posta
      POSTA_DB_PORT: 5432
      POSTA_DB_SSL_MODE: disable
      POSTA_REDIS_ADDR: "posta-redis:6379"
      POSTA_JWT_SECRET: "change-me-in-production"
      POSTA_ADMIN_EMAIL: "admin@example.com"
      POSTA_ADMIN_PASSWORD: "admin1234"
      POSTA_EMBEDDED_WORKER: "true"
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://localhost:9000/healthz"]
      interval: 30s
      timeout: 5s
      start_period: 10s
      retries: 3
    depends_on:
      posta-db:
        condition: service_healthy
      posta-redis:
        condition: service_healthy
    restart: unless-stopped

  posta-db:
    image: postgres:17-alpine
    environment:
      POSTGRES_USER: posta
      POSTGRES_PASSWORD: posta
      POSTGRES_DB: posta
    volumes:
      - db_data:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U posta"]
      interval: 5s
      timeout: 5s
      retries: 5

  posta-redis:
    image: redis:7-alpine
    volumes:
      - redis_data:/data
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 5s
      timeout: 5s
      retries: 5

volumes:
  db_data:
  redis_data:
```

Start the services:

```bash
docker compose up -d
```

Posta will be available at `http://localhost:9000`.

## Docker Compose — Dedicated Worker (Production)

For production environments, run the worker as a separate container. This allows the API server and background processing to scale independently.

See [`deploy/compose/docker-compose-full.yml`](https://github.com/goposta/posta/blob/main/deploy/compose/docker-compose-full.yml)

```yaml
services:
  posta:
    image: jkaninda/posta:0.24.0
    ports:
      - "127.0.0.1::9000"
    environment:
      POSTA_DB_HOST: posta-db
      POSTA_DB_NAME: posta
      POSTA_DB_USER: posta
      POSTA_DB_PASSWORD: posta
      POSTA_DB_PORT: 5432
      POSTA_DB_SSL_MODE: disable
      POSTA_REDIS_ADDR: "posta-redis:6379"
      # Compose refuses to start until the required values are set.
      POSTA_JWT_SECRET: "${POSTA_JWT_SECRET:?required, min 32 chars, generate with openssl rand -hex 32}"
      # Encrypts stored SMTP passwords; without it they are only base64-encoded.
      # The server and the worker need the same value. Keep a copy, and don't
      # change it: passwords already encrypted could no longer be read.
      POSTA_ENCRYPTION_KEY: "${POSTA_ENCRYPTION_KEY:?required, generate with openssl rand -hex 32}"
      # Public address, the base of the links in emails.
      POSTA_WEB_URL: "${POSTA_WEB_URL:?required, e.g. https://posta.example.com}"
      POSTA_ADMIN_EMAIL: "admin@example.com"
      POSTA_ADMIN_PASSWORD: "${POSTA_ADMIN_PASSWORD:?required, min 12 chars, sets the initial admin password}"
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://localhost:9000/healthz"]
      interval: 30s
      timeout: 5s
      start_period: 10s
      retries: 3
    depends_on:
      posta-db:
        condition: service_healthy
      posta-redis:
        condition: service_healthy
    restart: unless-stopped

  worker:
    image: jkaninda/posta:0.24.0
    command: ["worker"]
    environment:
      POSTA_DB_HOST: posta-db
      POSTA_DB_NAME: posta
      POSTA_DB_USER: posta
      POSTA_DB_PASSWORD: posta
      POSTA_DB_PORT: 5432
      POSTA_DB_SSL_MODE: disable
      POSTA_REDIS_ADDR: "posta-redis:6379"
      # Same values as the server: the worker signs links and decrypts SMTP passwords.
      POSTA_JWT_SECRET: "${POSTA_JWT_SECRET:?required, min 32 chars, generate with openssl rand -hex 32}"
      POSTA_ENCRYPTION_KEY: "${POSTA_ENCRYPTION_KEY:?required, generate with openssl rand -hex 32}"
      POSTA_WEB_URL: "${POSTA_WEB_URL:?required, e.g. https://posta.example.com}"
      POSTA_WORKER_CONCURRENCY: "10"
      POSTA_WORKER_MAX_RETRIES: "5"
    depends_on:
      posta-db:
        condition: service_healthy
      posta-redis:
        condition: service_healthy
    restart: unless-stopped

  posta-db:
    image: postgres:17-alpine
    environment:
      POSTGRES_USER: posta
      POSTGRES_PASSWORD: posta
      POSTGRES_DB: posta
    volumes:
      - db_data:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U posta"]
      interval: 5s
      timeout: 5s
      retries: 5

  posta-redis:
    image: redis:7-alpine
    volumes:
      - redis_data:/data
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 5s
      timeout: 5s
      retries: 5

volumes:
  db_data:
  redis_data:
```

Put the required values in a `.env` file next to it, then start the services:

```bash
cat > .env <<EOF
POSTA_JWT_SECRET=$(openssl rand -hex 32)
POSTA_ENCRYPTION_KEY=$(openssl rand -hex 32)
POSTA_ADMIN_PASSWORD=$(openssl rand -hex 16)
POSTA_WEB_URL=https://posta.example.com
EOF
docker compose -f docker-compose-full.yml up -d
```

Port `9000` is not open to the network: `"127.0.0.1::9000"` binds a random port on localhost. Put a reverse proxy on the same Docker network in front of the `posta` service, and serve it over HTTPS. For a proxy on the host, use `"127.0.0.1:9000:9000"`; to open Posta without a proxy, use `"9000:9000"`.

Keep a copy of `POSTA_ENCRYPTION_KEY` with your backups: a restored database can't be fully read without it. If you add a key to an install that ran without one, Posta still reads the SMTP passwords it already stored, but they stay base64-encoded until you enter them again.

You can run multiple worker instances for horizontal scaling. All workers share the same Redis queue.

## Build from Source

### Prerequisites

- Go 1.25+
- PostgreSQL 14+
- Redis 7+
- Node.js 18+ (for building the dashboard)

### Steps

```bash
# Clone the repository
git clone https://github.com/goposta/posta.git
cd posta

# Build the binary
make build

# Run the server
./bin/posta server
```

For standalone worker mode:

```bash
# API server
./bin/posta server

# Worker (separate process)
./bin/posta worker
```

## Health Checks

Once running, verify the deployment:

```bash
# Liveness probe
curl http://localhost:9000/healthz

# Readiness probe (checks DB + Redis)
curl http://localhost:9000/readyz
```
