# AffiliateVideo development logging

## Correlation ID

The UI creates one UUID and sends it as `X-Request-ID`. The Go API
validates the header, returns it in the response header, and writes the same
UUID in its JSONL log. If the header is missing or invalid, the API generates
a UUID.

Use one UUID to follow the complete flow:

```text
ui.action -> api.request -> http.request -> api.response
```

## Browser log

Development mode writes JSON lines to the browser console and stores the most
recent 200 entries in `localStorage` under `affiliate-video.logs.v1`.

Inspect or export the stored entries from the browser console:

```javascript
window.affiliateVideoLogs.get()
window.affiliateVideoLogs.download()
window.affiliateVideoLogs.clear()
```

Browser entries include:

- `requestID`
- `component` (`ui` or `api`)
- `event` (`ui.action`, `api.request`, `api.response`, or `api.error`)
- `action`, `method`, `path`, `status`, `elapsed_ms`
- `input` and `output`

Browser logging is enabled in development and production builds.

## Backend JSONL log

`make dev-backend` writes JSONL to `/tmp/affiliate-video-backend.log` by
default. Override the path with `BACKEND_LOG_FILE`.

```bash
make dev-backend
make dev-backend BACKEND_LOG_FILE=/tmp/my-backend.jsonl
```

Backend entries include `event`, `requestID`, `method`, `path`, `status`,
`elapsed_ms`, `user_id`, `input`, and `output`.

Each request writes two lines:

- `http.request.started` — before the handler runs
- `http.request.completed` — after the handler returns, with status and elapsed time

Every JSONL entry uses the timestamp format `YYYY-MM-DDTHH24:MM:SS`.

Follow or grep the log:

```bash
make backend-log-tail
make backend-log-grep BACKEND_LOG_REQUEST_ID=<requestID>
```

The log file is append-only. Remove it explicitly when a fresh demo is needed:

```bash
rm /tmp/affiliate-video-backend.log
```

