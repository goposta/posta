---
sidebar_position: 9
title: Content Hash
description: Tell whether a template's content changed without downloading it
---

# Content Hash

Every template version carries a `content_hash`, computed by Posta whenever the version, one of its
localizations or its stylesheet changes. Two versions with the same hash have the same content.

The template list also returns the hash of each template's active version:

```
GET /api/v1/workspaces/current/templates
```

```json
{
  "id": 12,
  "name": "welcome",
  "active_content_hash": "v1:2dcfefc7c241951e65ec88cbc67e691c5945f98a58e888296333672998ffae59"
}
```

A deploy tool can compute the hash of its local files, compare it with `active_content_hash`, and
skip the template when they match. Then a sync that runs on every boot costs one request instead
of one export per template.

## Concurrent deploys

When several replicas of an app sync templates as they start, two of them can read the same
`active_content_hash`, build the same new version, and both activate it. To prevent that, activate
with the hash you planned against:

```
POST /api/v1/workspaces/current/templates/{templateId}/activate/{versionId}?expected_active_hash=<active_content_hash>
```

Only the first replica succeeds. The others get `409 Conflict`; they delete the version they
built, read the list again, and usually find that the template now matches. The
[posta-tpl](/docs/templates/templates-as-code) Go package does all of this in `Sync`; the `posta-tpl push` command deletes its version and reports
the conflict.

## What is hashed

| Included                              | Not included                    |
|---------------------------------------|---------------------------------|
| The stylesheet name (empty when none) | Sample data                     |
| Each localization's language          | Version notes and numbers       |
| Each localization's subject           | The builder JSON                |
| Each localization's HTML              | The stylesheet's CSS            |
| Each localization's text              | Template name and description   |

The CSS is left out on purpose: the hash says which stylesheet a version uses, not what that
stylesheet contains, so editing a stylesheet does not change the hash of every version that uses
it. Deleting a stylesheet detaches it from its versions and so changes their hash.

## Canonical form (v1)

1. Normalize each value: replace every `\r\n` with `\n`, then remove trailing spaces, tabs and
   newlines. Leading whitespace is kept.
2. Sort the localizations by language code (byte order).
3. Build the text below, where each field is written as its name, a space, the byte length of
   the normalized value in decimal, a newline, the value, and a newline:

   ```
   posta-template-content-v1\n
   stylesheet <len>\n<stylesheet name>\n
   language <len>\n<code>\n        (then, for each localization in order:)
   subject <len>\n<subject>\n
   html <len>\n<html>\n
   text <len>\n<text>\n
   ```

4. The hash is `v1:` followed by the lowercase hex SHA-256 of that text (UTF-8).

The `v1:` prefix names the canonical form. If it ever changes, the prefix changes too, so compare
hashes only when their prefixes match, and treat a prefix you don't know as "changed".

## Test vectors

A version with stylesheet `brand` and two localizations:

| language | subject            | html                  | text          |
|----------|--------------------|-----------------------|---------------|
| `en`     | `Hello {{name}}`   | `<p>Hi {{name}}</p>`  | `Hi {{name}}` |
| `fr`     | `Bonjour {{name}}` | `<p>Bonjour</p>`      | (empty)       |

```
v1:2dcfefc7c241951e65ec88cbc67e691c5945f98a58e888296333672998ffae59
```

A version with no stylesheet and no localizations:

```
v1:795f95226003ab9e5ef40e00ae0c846ec40f6670b7edd70738f19c9828afe979
```

In a shell, the first vector is:

```sh
printf 'posta-template-content-v1\nstylesheet 5\nbrand\nlanguage 2\nen\nsubject 14\nHello {{name}}\nhtml 18\n<p>Hi {{name}}</p>\ntext 11\nHi {{name}}\nlanguage 2\nfr\nsubject 16\nBonjour {{name}}\nhtml 14\n<p>Bonjour</p>\ntext 0\n\n' | shasum -a 256
```

## Exports

Template exports include `content_hash` on each version. On import it is ignored and computed
again from the imported content.
