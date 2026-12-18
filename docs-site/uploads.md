---
title: Uploads and security
keywords: file upload admin panel, secure upload serving, stored XSS
description: File uploads in Quaestor - endpoints, storage configuration,
  permissions and XSS-safe serving.
---

# Uploads & security

## Endpoints

| Method | Path                        | Purpose                                      |
| ------ | --------------------------- | -------------------------------------------- |
| POST   | `/admin/upload`             | multipart upload, field `file`               |
| GET    | `/_quaestor/uploads/{file}` | serve an uploaded file (default `UploadURL`) |

```bash
curl -F "file=@photo.png" http://localhost:8000/admin/upload
```

```json
{
  "url": "/_quaestor/uploads/1a2b3c4d5e6f7890-photo.png",
  "path": "1a2b3c4d5e6f7890-photo.png",
  "name": "1a2b3c4d5e6f7890-photo.png",
  "size": 12345,
  "disk": ""
}
```

The stored file name is randomized; the absolute server path is never returned.

## Configuration

| Adapter field      | Default                         | Meaning                                                     |
| ------------------ | ------------------------------- | ----------------------------------------------------------- |
| `UploadDir`        | `os.TempDir()/quaestor-uploads` | storage directory                                           |
| `UploadURL`        | `/_quaestor/uploads`            | public base URL                                             |
| `UploadPermission` | -                               | permission key for upload writes (and for serving when set) |
| `MaxUploadBytes`   | 16 MB                           | request size limit                                          |

If `UploadURL` is an absolute URL (CDN/domain), the local serve route is not
registered - the files are served elsewhere.

## Security defaults

- **Path traversal** is blocked when serving (`{file}` must be a plain file
  name inside `UploadDir`).
- **No sniffing**: responses carry `X-Content-Type-Options: nosniff` and
  `Content-Security-Policy: sandbox`.
- **Active types download**: HTML, SVG, XML and JavaScript are served with
  `Content-Disposition: attachment`, so an uploaded file cannot execute in the
  admin origin (stored-XSS defense). Images, audio, video, PDF and plain text
  render inline.
- **Permissions**: upload writes are fail-closed once a permission checker is
  configured without an `UploadPermission`; reads use the randomized file name
  as a capability and are open unless `UploadPermission` or `?resource=` is
  supplied. See [Permissions & auth](/permissions#uploads).

## CSRF and cross-origin writes

Quaestor does not own CSRF tokens. When the host app authenticates with
cookies, it must keep CSRF (or equivalent same-origin) protection on the admin
routes - Laravel's `web` group does this by default for the PHP adapter.

For the Go adapter, the same-origin guard is **on by default** for every
state-changing request (CRUD writes, bulk delete, import, upload, relation
mutations, mutating Builder API): a mutation whose `Origin`/`Referer` host
differs from the request host is rejected with 403, and a mutation with neither
header is rejected too. GET/HEAD/OPTIONS/TRACE are unaffected. Opt out only when
another layer already enforces CSRF:

```go
a := &laravelgo.Adapter{ /* ... */ DisableSameOrigin: true }
```

It is not a replacement for a CSRF token or `SameSite` cookies - use it in
addition to them.

The UI helps: every raw `fetch` mutation (uploads, imports, relation actions)
sends `X-Requested-With: XMLHttpRequest` and, when the `XSRF-TOKEN` cookie is
present, echoes it as `X-XSRF-TOKEN` (URL-decoded) - the same convention
Inertia's axios client uses. Cookie/session setups that validate that header
therefore accept these requests without extra UI work.

## File fields

`fileupload` widgets post to `/admin/upload?resource=<resource>&field=<name>`
(when the resource is known; the field is only passed for top-level names) and
store the returned URL:

```yaml
form:
  fields:
    photo: { label: Photo, type: fileupload, mode: image, accept: "image/*", maxSize: 5120 }
```

The adapter enforces `accept`/`maxSize` server-side when `field` is present:
`maxSize` is in kilobytes (`413` when exceeded) and `accept` tokens are matched
against the sniffed content. The sniffer cannot identify every valid media type
(SVG sniffs as XML, AVIF/HEIC as octet-stream), so list those as extensions
(`.svg`, `.avif`, `.heic`) rather than relying on `image/*`.
