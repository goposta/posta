# Posta

<p align="center">
  <img src="https://raw.githubusercontent.com/goposta/posta/main/logo.png" alt="Posta" width="150" />
</p>

<p align="center">
Self-hosted email platform for sending, receiving, and relaying email through a unified API and SMTP.
</p>
<p align="center">
  <a href="#overview">Overview</a> ·
  <a href="#quick-start">Quick Start</a> ·
  <a href="#core-features">Features</a> ·
  <a href="#architecture">Architecture</a> ·
  <a href="#api-documentation">API</a> ·
  <a href="#dashboard">Dashboard</a> ·
  <a href="#official-sdks">SDKs</a> ·
  <a href="https://app.goposta.dev/">Live Demo</a> ·
  <a href="https://docs.goposta.dev/">Docs</a> ·
  <a href="#support-the-project">Support</a>
</p>

[![CI](https://github.com/goposta/posta/actions/workflows/ci.yml/badge.svg)](https://github.com/goposta/posta/actions/workflows/ci.yml)
[![Go](https://img.shields.io/github/go-mod/go-version/goposta/posta)](https://go.dev/)
[![Go Reference](https://pkg.go.dev/badge/github.com/goposta/posta.svg)](https://pkg.go.dev/github.com/goposta/posta)
[![GitHub Release](https://img.shields.io/github/v/release/goposta/posta)](https://github.com/goposta/posta/releases)
![Docker Image Size (latest by date)](https://img.shields.io/docker/image-size/jkaninda/posta?style=flat-square)
![Docker Pulls](https://img.shields.io/docker/pulls/jkaninda/posta?style=flat-square)
[![Deploy on Miabi](https://miabi.io/badge.svg?style=flat-square&label=deploy)](https://marketplace.miabi.io/templates/posta)




---

## Overview

**Posta** is a self-hosted, developer-first email platform that handles **outbound**, **inbound**, and **relayed** email — driven by a single HTTP API, with SMTP available for the paths that need it.

- **Outbound** — send transactional and marketing email over your own SMTP, with templates, localization, campaigns, subscriber lists, bounce and complaint handling, and delivery analytics.
- **Inbound** — receive email at your domains, parse messages and attachments, and forward the structured payloads to your application via webhooks.
- **Relay** — point an existing SMTP client at Posta and its mail flows through the same outbound pipeline as the API, so you can migrate to the HTTP API at your own pace.
- **Forms** — let a website contact form post straight to Posta, scan each submission for spam, and reply to the sender from the dashboard through the same domains and suppression list as everything else.
- **Live chat** — add a chat widget to your website with one script tag, and answer visitors in real time from the dashboard, with replies by email once they have left. Posta Enterprise adds a home screen for your own links and announcements.

It is designed as a fully self-hostable alternative to services like SendGrid, Mailgun, and Postmark — giving you complete ownership of your email infrastructure, data, and deliverability.

[![Website](https://img.shields.io/badge/Website-goposta.dev-blue?style=flat-square)](https://www.goposta.dev/)
[![Try it](https://img.shields.io/badge/Try%20it-app.goposta.dev-green?style=flat-square)](https://app.goposta.dev/)
[![Source Code](https://img.shields.io/badge/Source%20Code-GitHub-181717?style=flat-square&logo=github)](https://github.com/goposta/posta)
[![Community](https://img.shields.io/badge/Community-Discourse-000000?style=flat-square&logo=discourse)](https://goposta.discourse.group/)
---

## Quick Example

Send your first email:

```bash
curl -X POST http://localhost:9000/api/v1/emails/send \
  -H "Authorization: Bearer YOUR_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "from": "Acme <hello@example.com>",
    "to": ["Jonas Kaninda <jonas@example.com>","bob@example.com"],
    "subject": "Hello from Posta",
    "html": "<h1>Hello!</h1>"
  }'
```

> The `from`, `to`, and other address fields accept a plain address (`hello@example.com`)
> or RFC 5322 display-name format (`Acme <hello@example.com>`).

Response:

```json
{
  "id": "0ae4b04e-5c64-4b2f-bad6-460f8d5d98b3",
  "status": "queued"
}
```

Receive a website form submission — no JavaScript, no backend of your own:

```html
<form action="http://localhost:9000/api/v1/f/YOUR_FORM_KEY" method="POST">
  <input type="email" name="email" required>
  <textarea name="message" required></textarea>
  <button type="submit">Send</button>
</form>
```

The submission is scanned, stored, and shown in the dashboard, where a person
replies to the sender. There is no auto-responder.

---

## Core Features

### Email Delivery

* REST API for transactional, batch, and templated emails
* Attachments, custom headers, and unsubscribe support
* Web view ("view in browser") with signed, expiring links
* Scheduled sending and preview mode
* Email address verification (syntax, MX, disposable & role-account checks)
* Async processing with Redis and Asynq
* Automatic retries and priority queues

### Inbound Email

* Built-in SMTP receiver with TLS
* HTTP webhook ingest with HMAC verification
* Raw message, headers & attachment storage
* Forwarding with status tracking
* Spam scoring & retry on failure
* Real-time SSE stream for inbound notifications

### Web Form Messages

* Public ingest endpoint per form — `POST /api/v1/f/{key}`, no API key on the page
* Accepts plain HTML form posts, JSON, and multipart uploads; works without JavaScript
* Origin allowlist, honeypot field, single-use nonces, and per-IP, per-form, per-sender and per-workspace rate limits
* Spam scanning with a score, the reasons behind it, and an action ladder — allow, flag, quarantine, reject
* Workspace spam filters by keyword, phrase, regex, email, domain, or IP, with a dry-run before you commit
* Manual replies from the dashboard through the normal sending pipeline — no auto-responder
* Inbox states, assignment, attachments, and a live event stream
* Immediate, hourly, or daily digest notifications to the addresses each form nominates
* Off by default behind `POSTA_MESSAGES_ENABLED`

### Live Chat

* Embeddable widget, one script tag; works under a strict Content Security Policy and themes with CSS variables
* Real-time conversations with typing indicators, read receipts, agent presence and business hours
* Replies go out by email when the visitor has left, and their emailed answer comes back into the chat
* Signed visitor identity (HMAC) so signed-in users are verified and keep their history across devices
* Canned replies, assignment, image and PDF attachments, and a unified inbox with form messages and inbound email
* Spam scanning, origin allowlist, rate limits and bans, with per-widget retention and GDPR export and erasure
* `chat.*` webhook events
* Posta Enterprise: a home screen with help links, auto-assign, teasers and chat analytics
* Off by default behind `POSTA_CHAT_ENABLED`

### Email Relay

* Point an existing SMTP client at Posta — no code changes
* Relays into the same pipeline as the send API
* Domain verification, suppression & rate limits still apply
* Workspace-scoped credentials with IP allowlist
* Instant revocation, no redeploy
* Off by default — built for private networks

### Templates

* Versioned and multi-language templates
* Drag-and-drop visual email builder, or a code editor with syntax highlighting and a live preview
* Variable substitution and stylesheet inlining
* System variables for web view and one-click unsubscribe links
* Import/export, HTML file import, and desktop/mobile preview
* Templates as code: keep them in git and sync them from CI with [postatpl](#templates-as-code)

### Campaigns

* Bulk email campaigns with scheduling and subscriber targeting
* Draft, scheduled, sending, paused, and cancelled lifecycle states
* A/B testing with multi-variant splits and per-variant performance metrics

### SMTP & Domains

* Multiple SMTP providers with TLS support
* Shared SMTP pools for teams
* Domain verification (SPF, DKIM, DMARC)
* Verified sender enforcement

### Security

* API keys with expiration, hashing, and IP allowlisting
* JWT authentication and RBAC
* Two-factor authentication (TOTP)
* OAuth / SSO login (Google, Keycloak, authentik, and more)
* Rate limiting and session management

### Contacts & Subscribers

* Auto-tracked contacts with per-recipient send/failure stats
* Subscriber management with static and dynamic (segmented) lists
* Bulk import via JSON or CSV with column mapping
* Subscriber lifecycle (active, bounced, unsubscribed)
* Hard/soft bounce and complaint handling with automatic suppression

### Unsubscribe Lists

* RFC 8058 one-click unsubscribe scoped per list
* Posta-minted signed URLs and `List-Unsubscribe` header
* Scoped opt-outs so receipts and password resets keep flowing
* Management API and dashboard for CRUD and opt-out browsing
* `email.unsubscribed` webhook event
* Resubscribe individual addresses without lifting a global block

### Tracking

* Pixel-based open tracking
* Click tracking with link rewriting
* Per-email engagement metrics

### Workspaces

* Multi-tenant architecture with isolated workspaces
* Role-based access control (owner, admin, editor, viewer)
* Member invitations and scoped API keys
* Data export/import and GDPR contact/log deletion

### Webhooks & Events

* Event-driven architecture with webhook delivery
* Retry strategies and delivery tracking
* Audit logs and real-time event streaming

### Analytics & Monitoring

* Email delivery, open, and click metrics, compared against the preceding period
* Delivery and bounce trends, plus time-to-deliver percentiles
* Deliverability broken down by recipient mailbox provider — Gmail, Outlook, Yahoo, and the rest
* CSV export of any report
* Prometheus integration
* Health endpoints and daily reports

### Admin Platform

* User and API key management
* Platform dashboard, metrics, and logs
* Domains across every workspace, with a manual ownership override for the cases DNS cannot settle
* Announcements broadcast to every user's in-app inbox, retractable after the fact
* SMTP pool management
* Usage plans with quotas and per-workspace assignment
* OAuth/SSO provider configuration
* Platform configuration and retention policies

### Dashboard

* Vue-based UI for managing all resources
* Analytics, templates, SMTP, domains, contacts, campaigns, messages, and logs
* Per-user notification inbox with dismissible workspace health alerts
* Dark/light mode and user preferences

---

## Architecture

Posta ships as a single binary that runs in two modes: `posta` serves the HTTP API,
dashboard, website widgets, and SMTP listeners; `posta worker` consumes the job queue. Both
modes are stateless — all state lives in the shared PostgreSQL, Redis, and object storage —
so you can run as many servers and workers as your traffic and send volume need.

```mermaid
flowchart LR
    App["Your app<br/>REST API / SMTP client"]
    MX["Inbound mail<br/>MX delivery"]
    Site["Your website<br/>forms, surveys and signups<br/>live chat widget"]
    Team["Your team<br/>dashboard · chat inbox"]

    subgraph posta["Posta"]
        Server["<b>posta</b><br/>HTTP API :9000 · Dashboard<br/>Form and chat APIs · widget scripts<br/>Inbound SMTP :2525 · Relay :2526"]
        W1["<b>worker 1</b><br/>asynq consumer"]
        W2["<b>worker 2</b><br/>asynq consumer"]
    end

    subgraph shared["Shared state"]
        Redis[("Redis<br/>Asynq queues + scheduler<br/>realtime pub/sub")]
        PG[("PostgreSQL<br/>emails · templates · contacts<br/>messages · responses · chats")]
        Blob[("Object storage<br/>S3-compatible or filesystem<br/>attachments · raw inbound · chat files")]
    end

    Providers["SMTP providers<br/>outbound delivery"]
    Hooks["Your webhook<br/>endpoints"]

    App --> Server
    MX --> Server
    Site <-->|"posts · SSE"| Server
    Team <-->|SSE| Server
    Server -- enqueue --> Redis
    Server <-->|pub/sub| Redis
    Redis -- dequeue --> W1
    Redis -- dequeue --> W2
    Server <--> PG
    W1 <--> PG
    W2 <--> PG
    Server -.-> Blob
    W1 & W2 -.-> Blob
    W1 & W2 --> Providers
    W1 & W2 --> Hooks
```

Running the API without a dedicated worker works for evaluation, but production
deployments should split them so sending, retries, campaigns, and scheduled jobs scale
independently of request traffic — see
[`deploy/compose/docker-compose-full.yml`](deploy/compose/docker-compose-full.yml).

Object storage is optional (dashed above). With `POSTA_BLOB_PROVIDER` unset, attachments
and raw inbound messages stay in the database; point it at `s3` or `fs` to move them out.
Any multi-node deployment should use `s3` — a local `fs` path is not shared between the
server and its workers.

### Website widgets

Forms and live chat run on your own site from scripts Posta serves, with a public key per
form or widget and no API key on the page.

* **Forms, surveys and signups**: `/widget/v1/posta-form.js` renders the form, or a plain
  HTML form posts to `/api/v1/f/{key}`. Contact messages land in the shared inbox; surveys,
  registrations and signups are kept as responses, summarised per question. Notifications,
  replies and webhooks go out through the worker.
* **Live chat**: `/widget/v1/posta-chat.js` talks to the visitor API under `/api/v1/chat/{key}`.
  Visitors and agents follow a conversation over server-sent events; any server can hold
  the stream, because messages, typing and presence travel between servers through Redis
  pub/sub. Replies to visitors who have left, and alerts about waiting visitors, are
  emailed by the worker.

Both are off by default, behind `POSTA_MESSAGES_ENABLED` and `POSTA_CHAT_ENABLED`, and
check the page's origin against each form's or widget's allowlist.

### Stack

* Backend: Go (Okapi framework)
* Frontend: Vue 3 + Vite
* Database: PostgreSQL
* Queue: Redis + Asynq
* Metrics: Prometheus

---

## Requirements

* Go 1.27+
* PostgreSQL
* Redis

---

## Quick Start

### Docker Compose

```bash
docker compose up -d
```

Access the dashboard:

```
http://localhost:9000
```

Default credentials:

```
Email: admin@example.com
Password: admin1234
```

---

### Local Development

```bash
git clone https://github.com/goposta/posta.git
cd posta

make dev-deps
make dev
make dev-worker
```

---

## API Documentation

Every Posta instance serves its own interactive API documentation:

* API Reference: `/docs` on your Posta instance
* OpenAPI Spec: `/openapi.json` on your Posta instance

Running locally with the default port, that is [http://localhost:9000/docs](http://localhost:9000/docs).
---

# Dashboard

Posta includes a web dashboard for managing templates, SMTP servers, domains, contacts, forms, live chat, API keys, and analytics.

<p align="center">
  <img src="https://raw.githubusercontent.com//goposta/posta/main/docs/static/img/screenshots/dashboard.png" alt="Posta Dashboard" width="900"/>
</p>

### Email Analytics

<p align="center">
  <img src="https://raw.githubusercontent.com//goposta/posta/main/docs/static/img/screenshots/analytics.png" alt="Email Analytics" width="900"/>
</p>

### Form Messages

<p align="center">
  <img src="https://raw.githubusercontent.com/goposta/posta/main/docs/static/img/screenshots/messages.png" alt="Form messages inbox" width="900"/>
</p>

### Live Chat

<p align="center">
  <img src="https://raw.githubusercontent.com/goposta/posta/main/docs/static/img/screenshots/chat.png" alt="Answering a live chat conversation in the dashboard" width="900"/>
</p>

### Chat Widget

<p align="center">
  <img src="https://raw.githubusercontent.com/goposta/posta/main/docs/static/img/screenshots/chat-widget.png" alt="The live chat widget's home screen open on a website" width="900"/>
</p>

### Form Widget

<p align="center">
  <img src="https://raw.githubusercontent.com/goposta/posta/main/docs/static/img/screenshots/form-widget.png" alt="A contact form widget embedded on a website" width="900"/>
</p>

### Shared Form Link

<p align="center">
  <img src="https://raw.githubusercontent.com/goposta/posta/main/docs/static/img/screenshots/form-share.png" alt="A survey opened from its share link" width="900"/>
</p>

### Form Responses

<p align="center">
  <img src="https://raw.githubusercontent.com/goposta/posta/main/docs/static/img/screenshots/form-responses.png" alt="Form responses summary" width="900"/>
</p>

### Template Detail

<p align="center">
  <img src="https://raw.githubusercontent.com//goposta/posta/main/docs/static/img/screenshots/template-detail.png" alt="Template Detail" width="900"/>
</p>

### Template Editor

<p align="center">
  <img src="https://raw.githubusercontent.com//goposta/posta/main/docs/static/img/screenshots/template-editor.png" alt="Template Editor" width="900"/>
</p>

### Admin Platform Metrics

<p align="center">
  <img src="https://raw.githubusercontent.com//goposta/posta/main/docs/static/img/screenshots/admin-platform-metrics.png" alt="Admin Platform Metrics" width="900"/>
</p>

### Admin Platform Metrics (Dark)

<p align="center">
  <img src="https://raw.githubusercontent.com//goposta/posta/main/docs/static/img/screenshots/admin-platform-metrics-dark.png" alt="Admin Platform Metrics Dark" width="900"/>
</p>

---

## Managed Posta on Miabi

Posta is available in the **[Miabi Marketplace](https://marketplace.miabi.io/templates/posta)** as a ready-to-run template, deployed with a **dedicated worker** so queued sending, automatic retries, campaigns, and scheduled jobs work from the start.


[![Deploy on Miabi](https://miabi.io/badges/deploy-on-miabi-purple.svg)](https://marketplace.miabi.io/templates/posta)


This is still self-hosted Posta — your own instance, your data, the same AGPL-3.0 build. You just skip the setup: no Docker Compose to write, no services to wire together. Miabi deploys and manages it for you.

<p align="center">
  <img src="https://raw.githubusercontent.com/goposta/posta/main/docs/static/img/screenshots/miabi-posta.png" alt="Posta in the Miabi Marketplace" width="900" />
</p>
---

## Official SDKs

* Go: [https://github.com/goposta/posta-go](https://github.com/goposta/posta-go)
* PHP: [https://github.com/goposta/posta-php](https://github.com/goposta/posta-php)
* Java: [https://github.com/goposta/posta-java](https://github.com/goposta/posta-java)
* Node: [https://github.com/goposta/posta-node](https://github.com/goposta/posta-node)
* .NET: [https://github.com/goposta/posta-node](https://github.com/goposta/posta-node)

### Go Example

```go
package main

import (
    "fmt"
    "log"

    posta "github.com/goposta/posta-go"
)

func main() {
    client := posta.New("https://posta.example.com", "your-api-key")

    resp, err := client.Emails.Send(&posta.SendEmailRequest{
        From:    "sender@example.com",
        To:      []string{"recipient@example.com"},
        Subject: "Hello from Posta",
        HTML:    "<h1>Hello!</h1><p>This is a test email.</p>",
    })
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("Email sent: id=%s status=%s\n", resp.ID, resp.Status)
}
```

---

## Templates as Code

Keep your email templates in a folder next to your code, review changes in pull requests, and
deploy them from CI with [postatpl](https://github.com/goposta/postatpl). It compares the folder
with a workspace and pushes only what changed: a new version for each changed template, so
earlier versions stay available for rollback.

```
templates/
  stylesheets/brand.css
  welcome-email/
    template.yaml
    en.html          # subject in front matter
    fr.html
```

```shell
postatpl plan --exit-code   # on pull requests: fails when the workspace differs
postatpl push               # on main
```

It is also a Docker image (`goposta/postatpl`) and a Go package that can sync templates
embedded in your binary when the app starts.
See [Templates as Code](https://docs.goposta.dev/docs/templates/templates-as-code) in the docs.

---

## Support the Project

Posta is free and open source, but running it in public is not. Your support helps cover:

* the **`goposta.dev` domain**
* the **server** that runs the [live demo](https://app.goposta.dev/), the [documentation](https://docs.goposta.dev/) and the [website](https://www.goposta.dev/)

If Posta is useful to you or your team, a contribution helps keep these online and gives more time for new features and fixes.

<a href="https://ko-fi.com/jkaninda" target="_blank"><img src="https://ko-fi.com/img/githubbutton_sm.svg" alt="Support Posta on Ko-fi" /></a>

Other ways to help, at no cost:

* ⭐ Star the repository on GitHub
* Report bugs and suggest features in [issues](https://github.com/goposta/posta/issues)
* Ask questions and share what you've built on the [community forum](https://goposta.discourse.group/)
* Share Posta with others who self-host their email

---

## Contributing

Contributions are welcome. Please open an issue before submitting a pull request, and read
[CONTRIBUTING.md](./CONTRIBUTING.md) for the development setup, checks and licensing terms.

---

## License

Posta is free and open-source software licensed under the
GNU Affero General Public License v3.0 or later ([AGPL-3.0-or-later](LICENSE)).

Enterprise features are built with the `enterprise` tag and require a valid commercial license. [LICENSING.md](./LICENSING.md) has the full breakdown.

## Copyright

Copyright (c) 2026 Jonas Kaninda
