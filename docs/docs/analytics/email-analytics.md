---
sidebar_position: 2
title: Email Analytics
description: Detailed email analytics and trends
---

# Email Analytics

Posta provides detailed analytics on email delivery performance with date range filtering. All workspace analytics routes require the `X-Posta-Workspace-Id` header alongside a JWT bearer token.

## Filters

Every workspace analytics route below (daily, dashboard, providers, breakdown and failures) takes the same optional filters, so all figures can be narrowed to part of your sending:

| Parameter | Description |
|-----------|-------------|
| `server` | SMTP server IDs: only emails sent through these servers. |
| `template` | Template names. |
| `sender` | Sender addresses. A sender stored as `Billing <billing@example.com>` matches `billing@example.com`; case is ignored. |
| `source` | `api` (sent with an API key), `campaign` (sent by a campaign) or `other` (everything else, such as emails sent from the dashboard). |

Each parameter takes a comma-separated list of up to 50 values, which match if any of them does: `source=api,campaign`. Different parameters must all match: `server=3&source=api` is the API emails sent through server 3. Bounce figures count the bounces of matching emails.

```bash
curl "http://localhost:9000/api/v1/workspaces/current/analytics/dashboard?from=2026-01-01&to=2026-01-31&source=campaign&template=newsletter" \
  -H "Authorization: Bearer <jwt>" \
  -H "X-Posta-Workspace-Id: 1"
```

## Daily Analytics

```
GET /api/v1/workspaces/current/analytics?from=2026-01-01&to=2026-01-31&status=sent
```

Query parameters:

| Parameter | Type | Description |
|-----------|------|-------------|
| `from` | date (YYYY-MM-DD) | Start of date range (default: 30 days ago) |
| `to` | date (YYYY-MM-DD) | End of date range (default: today) |
| `status` | string | Filter by status: `sent`, `failed`, `queued`, etc. |

```bash
curl "http://localhost:9000/api/v1/workspaces/current/analytics?from=2026-01-01&to=2026-01-31" \
  -H "Authorization: Bearer <jwt>" \
  -H "X-Posta-Workspace-Id: 1"
```

Response:

```json
{
  "success": true,
  "data": {
    "daily_counts": [
      {"date": "2026-01-01", "count": 153},
      {"date": "2026-01-02", "count": 205}
    ],
    "status_breakdown": [
      {"status": "sent", "count": 14890},
      {"status": "failed", "count": 230},
      {"status": "queued", "count": 12}
    ]
  }
}
```

## Dashboard Analytics

```
GET /api/v1/workspaces/current/analytics/dashboard?from=2026-01-01&to=2026-01-31
```

Provides:

- **Delivery rate trends** — Daily sent/failed counts and delivery rate percentage per day
- **Bounce rate trends** — Daily hard, soft, and complaint bounce counts
- **Latency percentiles** — p50, p75, p90, p99 and average email delivery latency (seconds)

```bash
curl "http://localhost:9000/api/v1/workspaces/current/analytics/dashboard?from=2026-01-01&to=2026-01-31" \
  -H "Authorization: Bearer <jwt>" \
  -H "X-Posta-Workspace-Id: 1"
```

Response:

```json
{
  "success": true,
  "data": {
    "delivery_rate_trends": [
      {"date": "2026-01-01", "sent": 150, "failed": 3, "total": 153, "delivery_rate": 98.04}
    ],
    "bounce_rate_trends": [
      {"date": "2026-01-01", "hard": 1, "soft": 2, "complaint": 0, "total": 3}
    ],
    "latency_percentiles": {
      "p50": 1.2,
      "p75": 2.1,
      "p90": 4.5,
      "p99": 12.3,
      "avg": 1.8
    }
  }
}
```

## Provider Breakdown

Returns sent/failed counts and delivery rate grouped by recipient mailbox provider (Gmail, Outlook, Yahoo, and others):

```
GET /api/v1/workspaces/current/analytics/providers?from=2026-01-01&to=2026-01-31
```

```bash
curl "http://localhost:9000/api/v1/workspaces/current/analytics/providers?from=2026-01-01&to=2026-01-31" \
  -H "Authorization: Bearer <jwt>" \
  -H "X-Posta-Workspace-Id: 1"
```

Response:

```json
{
  "success": true,
  "data": {
    "providers": [
      {
        "provider": "Gmail",
        "sent": 8200,
        "failed": 80,
        "bounced": 15,
        "total": 8295,
        "delivery_rate": 99.03
      },
      {
        "provider": "Outlook",
        "sent": 3100,
        "failed": 45,
        "bounced": 8,
        "total": 3153,
        "delivery_rate": 98.57
      },
      {
        "provider": "Other",
        "sent": 3590,
        "failed": 105,
        "bounced": 17,
        "total": 3712,
        "delivery_rate": 97.15
      }
    ]
  }
}
```

Providers are sorted by total volume, descending. The `bounced` field counts suppressed emails for that provider. Results cover the requested date range and default to the last 30 days when no range is supplied.

## Breakdown by Template, Recipient Domain or Sender

```
GET /api/v1/workspaces/current/analytics/breakdown?by=template&from=2026-01-01&to=2026-01-31
```

`by` is required: `template` groups by template name (an empty key collects emails sent without a template), `domain` by the domain of each email's first recipient, `sender` by sender address (lowercased, without the display name). Up to 50 groups are returned, largest first.

```bash
curl "http://localhost:9000/api/v1/workspaces/current/analytics/breakdown?by=domain&from=2026-01-01&to=2026-01-31" \
  -H "Authorization: Bearer <jwt>" \
  -H "X-Posta-Workspace-Id: 1"
```

Response:

```json
{
  "success": true,
  "data": {
    "by": "domain",
    "rows": [
      {
        "key": "example.com",
        "sent": 1180,
        "failed": 20,
        "suppressed": 4,
        "bounced": 9,
        "total": 1204,
        "delivery_rate": 98.33,
        "bounce_rate": 0.75
      }
    ]
  }
}
```

`bounced` counts the emails with at least one bounce or complaint. Both rates are percentages of `sent` plus `failed`, as on the rest of the analytics page.

## Failure Reasons

Groups the failed emails of a date range by their error, most frequent first:

```
GET /api/v1/workspaces/current/analytics/failures?from=2026-01-01&to=2026-01-31&limit=5
```

Recipient addresses are masked as `<address>`, so the same error for different recipients is one row. `limit` is 1–50 (default 5). Each reason has a `kind`:

| Kind | Meaning |
|------|---------|
| `rejected` | The receiving server refused the address or message (a 5xx reply). |
| `temporary` | A 4xx reply that usually clears on retry. |
| `server` | Your SMTP server could not be reached, refused the login or answered `421`. |
| `setup` | No SMTP server of the workspace may send as the sender. |
| `other` | Anything else. |

```json
{
  "success": true,
  "data": {
    "reasons": [
      {"reason": "550 5.1.1 <address>: Recipient address rejected: User unknown", "kind": "rejected", "count": 23}
    ]
  }
}
```

## In the dashboard

The **Dashboard** shows the last 7, 30 or 90 days, each figure compared with the period of the same length before it, the failure reasons above and the state of the workspace's SMTP servers. A paused or failing SMTP server also shows as a banner there and as a dot next to **SMTP Servers** in the sidebar.

The **Analytics** page adds tables by SMTP server (from each server's own counters, see [Sending Statistics](/docs/smtp-domains/smtp-servers#sending-statistics)), by template and by recipient domain. Each template and domain links to the matching emails in the email log.

The **Server**, **Template**, **Sender** and **Source** chips under the date range apply the [filters](#filters) above to every figure on the page, the comparison with the previous period included. They are kept in the page address, so a filtered report can be bookmarked or shared. The *By SMTP server* table comes from each server's own counters, which do not know the template, sender or source of an email, so only the server filter narrows it.

## Admin Platform Analytics

Administrators can view platform-wide analytics:

```
GET /api/v1/admin/analytics?from=2026-01-01&to=2026-01-31
```

```
GET /api/v1/admin/analytics/dashboard?from=2026-01-01&to=2026-01-31
```

```
GET /api/v1/admin/analytics/providers?from=2026-01-01&to=2026-01-31
```

These endpoints aggregate data across all workspaces and users.
