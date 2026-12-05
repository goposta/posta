---
sidebar_position: 7
title: Email Log
description: List, search, and filter a workspace's sent email
---

# Email Log

Browse the emails a workspace has sent. This workspace-scoped endpoint backs the
**Emails** page in the dashboard and supports pagination plus an operator-based
search string. All routes require a JWT and the workspace header:

```
Authorization: Bearer <jwt>
X-Posta-Workspace-Id: 1
```

:::tip
For the full request/response schema, see the interactive API Reference at `/docs` on your Posta instance.
:::

## List Emails

```
GET /api/v1/workspaces/current/emails
```

Returns a paginated list scoped to the current workspace, newest first.

Query parameters:

| Param | Type | Description |
|-------|------|-------------|
| `page` | int | Zero-based page index (default `0`). |
| `size` | int | Page size, 1–100 (default `20`). |
| `q` | string | Search string with optional operators (see below). |
| `sort` | string | Sort key (see [Sorting](#sorting)); default is newest first. |

```bash
curl "http://localhost:9000/api/v1/workspaces/current/emails?page=0&size=20" \
  -H "Authorization: Bearer <jwt>" \
  -H "X-Posta-Workspace-Id: 1"
```

## Search operators

The `q` parameter is a single search string that accepts operators. Words
without an operator match the **subject or any recipient** — the body is not
searched (it may be stored as a blob or redacted).

| Operator | Matches | Example |
|----------|---------|---------|
| _(bare text)_ | Subject or any recipient | `invoice reminder`, `bob@example.com` |
| `subject:` | Subject | `subject:"weekly report"` |
| `from:` | Sender address | `from:alice@acme.com` |
| `to:` | Any recipient | `to:bob@example.com` |
| `template:` | Template name | `template:welcome` |
| `provider:` | Mailbox provider of the first recipient (Gmail, Yandex, Other, …), comma-separated | `provider:gmail,yandex` |
| `server:` | Hostname or name of the SMTP server used to send, comma-separated | `server:smtp.acme.com`, `server:billing` |
| `server_id:` | ID of the workspace SMTP server used to send, comma-separated, exact | `server_id:3` |
| `key:` | Name of the API key used to send, comma-separated | `key:billing` |
| `has:attachment` | Emails that have attachments | `has:attachment` |
| `status:` | One or more statuses (comma-separated) | `status:failed,suppressed` |
| `after:` | Created on/after a date | `after:2026-07-01` |
| `before:` | Created on/before a date (inclusive) | `before:2026-07-20` |

**Matching rules**

- Text operators (`from:`, `to:`, `subject:`, `template:`, `provider:`,
  `server:`, `key:`) and bare words use
  **case-insensitive substring** matching.
- Use `*` as a wildcard: `to:*@example.com` matches addresses ending in
  `@example.com`; `subject:invoice*` matches subjects that start with "invoice".
- Wrap multi-word values in quotes: `subject:"payment failed"`.
- `server_id:` matches exactly. Each email records the workspace SMTP server
  that sent it, so after failover it names the server that delivered, not the
  first one tried. Emails sent before this was recorded, and emails sent through
  a shared server, have no server ID; `server:` still finds them by hostname.
  The **View Emails** button on an SMTP server's page runs this search.
- `status:`, `provider:`, `server:`, `server_id:` and `key:` accept a comma-separated list;
  an email matches if it matches **any** of the listed values. See
  [Email Status](/docs/email-sending/email-status) for the status values.
- Dates bound `created_at`. A `YYYY-MM-DD` value is treated as a whole day, so
  `before:` is inclusive of that day; a full RFC3339 timestamp is used as the
  exact instant.
- Operators combine with **AND**. When `subject:` is present, bare words are
  merged into the subject search and recipients are not searched.

## Sorting

The `sort` parameter orders the results. Prefix a field with `-` for descending.
Any unknown value falls back to the default (`-created_at`, newest first), so the
default ordering is always safe.

| Sort key | Orders by |
|----------|-----------|
| `created_at` / `-created_at` | Creation time (default: `-created_at`) |
| `sent_at` / `-sent_at` | Delivery time |
| `subject` / `-subject` | Subject |
| `sender` / `-sender` | Sender address |
| `template` / `-template` | Template name |
| `status` / `-status` | Status |

```bash
curl "http://localhost:9000/api/v1/workspaces/current/emails?sort=-sent_at" \
  -H "Authorization: Bearer <jwt>" \
  -H "X-Posta-Workspace-Id: 1"
```

Example — failed or suppressed invoices that carry an attachment, from July 2026:

```bash
curl -G http://localhost:9000/api/v1/workspaces/current/emails \
  -H "Authorization: Bearer <jwt>" \
  -H "X-Posta-Workspace-Id: 1" \
  --data-urlencode "q=invoice has:attachment status:failed,suppressed after:2026-07-01 before:2026-07-31"
```

## Count by status

```
GET /api/v1/workspaces/current/emails/status-counts?q=...
```

Returns how many emails match the search for each status, ignoring the search's
own `status:` operator, so every status can show its count while one is selected.

```json
{
  "success": true,
  "data": [
    {"status": "failed", "count": 55},
    {"status": "sent", "count": 1046},
    {"status": "suppressed", "count": 10}
  ]
}
```

## In the dashboard

The **Emails** page exposes the same capability: a search box that accepts every
operator above, plus quick filters for status (multi-select), a date range, and
an attachments toggle. Tabs above the list switch between All, Sent, Failed,
Suppressed and In progress, each with its count for the current search. Clicking
a column header sorts by it (click again to reverse, once more to clear). The
active query and sort are stored in the page URL, so a view can be bookmarked or
shared, and it survives reloads and pagination.

Each row shows how long ago the email was sent; hover it for the full date and
time in your browser's timezone. Clicking a row opens a panel beside the list
with the sender, recipients, the SMTP server that sent it, what happened to it
and the error of a failed send, with **Retry** and a link to the full details.

Select rows with their checkboxes to retry the failed ones or add their
recipients to the suppression list in one step.

## Email details

Fetch the full record for one email by its UUID:

```
GET /api/v1/workspaces/current/emails/{id}
```

Email content may be redacted depending on the administrator's privacy settings.
To retry a failed send, see [Email Status](/docs/email-sending/email-status).
