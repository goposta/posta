---
sidebar_position: 5
title: Attachments
description: Send emails with file attachments
---

# Attachments

Attach files to emails by providing base64-encoded content in the `attachments` array.

:::tip
For the full request/response schema, see the interactive API Reference at `/docs` on your Posta instance.
:::

## Example

```bash
# First, base64-encode your file
BASE64_CONTENT=$(base64 -i report.pdf)

curl -X POST http://localhost:9000/api/v1/emails/send \
  -H "Authorization: Bearer your-api-key" \
  -H "Content-Type: application/json" \
  -d '{
    "from": "sender@example.com",
    "to": ["recipient@example.com"],
    "subject": "Your Report",
    "html": "<p>Please find the report attached.</p>",
    "attachments": [
      {
        "filename": "report.pdf",
        "content": "'$BASE64_CONTENT'",
        "content_type": "application/pdf"
      }
    ]
  }'
```

## Multiple Attachments

You can attach multiple files in a single email:

```json
{
  "attachments": [
    {
      "filename": "report.pdf",
      "content": "<base64-encoded>",
      "content_type": "application/pdf"
    },
    {
      "filename": "data.csv",
      "content": "<base64-encoded>",
      "content_type": "text/csv"
    }
  ]
}
```

## Inline Images (Content-ID)

To show an image inside the HTML body, give the attachment a `content_id` and reference it with `cid:` in the HTML. Posta sends it as an inline part, so mail clients display it in place instead of listing it as a separate file.

```json
{
  "from": "sender@example.com",
  "to": ["recipient@example.com"],
  "subject": "Welcome",
  "html": "<p><img src=\"cid:logo\" alt=\"Acme\" width=\"120\"></p><p>Welcome aboard.</p>",
  "attachments": [
    {
      "filename": "logo.png",
      "content": "<base64-encoded>",
      "content_type": "image/png",
      "content_id": "logo"
    },
    {
      "filename": "terms.pdf",
      "content": "<base64-encoded>",
      "content_type": "application/pdf"
    }
  ]
}
```

Here the logo appears in the body and `terms.pdf` remains a regular attachment.

- `content_id` is accepted with or without angle brackets: `logo` and `<logo>` are the same.
- It must be printable ASCII without spaces or angle brackets, at most 255 characters, and unique within the email.
- Inline images count toward the same size limits as other attachments.
- If the email has no HTML body, attachments with a `content_id` are sent as regular attachments.

Prefer `cid:` images over `data:` URIs: Gmail and Outlook block `data:` images, and the base64 in the HTML can push the message past Gmail's ~102 KB clipping limit.

## Common MIME Types

| Extension | MIME Type |
|-----------|----------|
| `.pdf` | `application/pdf` |
| `.csv` | `text/csv` |
| `.xlsx` | `application/vnd.openxmlformats-officedocument.spreadsheetml.sheet` |
| `.png` | `image/png` |
| `.jpg` | `image/jpeg` |
| `.zip` | `application/zip` |

## With SDKs

import Tabs from '@theme/Tabs';
import TabItem from '@theme/TabItem';

<Tabs>
<TabItem value="go" label="Go">

```go
resp, err := client.SendEmail(&posta.SendEmailRequest{
    From:    "sender@example.com",
    To:      []string{"recipient@example.com"},
    Subject: "Your Report",
    HTML:    "<p>Report attached.</p>",
    Attachments: []posta.Attachment{{
        Filename:    "report.pdf",
        Content:     base64EncodedContent,
        ContentType: "application/pdf",
    }},
})
```

</TabItem>
</Tabs>

The SDKs do not expose `content_id` yet. To send inline images, call the HTTP API as shown in [Inline Images](#inline-images-content-id).
