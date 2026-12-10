---
title: Uploads and security
keywords: file upload admin panel, secure upload serving, stored XSS
description: File uploads in Quaestor - endpoints, storage configuration,
  permissions and XSS-safe serving.
---


# Uploads & security

## Endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| POST | `/admin/upload` | multipart upload, field `file` |
| GET | `/_quaestor/uploads/{file}` | serve an uploaded file (default `UploadURL`) |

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

| Adapter field | Default | Meaning |
| --- | --- | --- |
| `UploadDir` | `os.TempDir()/quaestor-uploads` | storage directory |
| `UploadURL` | `/_quaestor/uploads` | public base URL |
| `UploadPermission` | - | permission key for upload writes (and for serving when set) |
| `MaxUploadBytes` | 16 MB | request size limit |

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

## File fields

`fileupload` widgets post to `/admin/upload?resource=<resource>` (when the
resource is known) and store the returned URL:

```yaml
form:
  fields:
    photo: { label: Photo, type: fileupload, mode: image, accept: "image/*", maxSize: 5120 }
```
