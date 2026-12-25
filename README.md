# FreeKiosk Lightweight Mock Cloud Server

A self-hosted lightweight FreeKiosk Cloud server built with:

- **Backend (`backend/`)**: **Go 1.27+**, **GORM** (`gorm.io/gorm` + pure-Go SQLite `github.com/glebarez/sqlite`), and **Official Laravel for Go** (`go.laravel.com`).
- **Frontend (`frontend/`)**: **React 19 + TypeScript + Vite** admin console with a blue-and-white operational UI.

It implements the FreeKiosk Cloud device wire protocol (`CloudSyncService.ts` & `CloudCommandService.ts`) plus full **Fleet Management** capabilities:

- **Device Groups & Config Profiles**: Organize devices by site/line, push OTA or commands to a whole group (`group:<id>`), author reusable structured FreeKiosk config templates (with visual form + raw JSON), and toggle per-group/per-device sync mode between **Monitor Only (`sync_action: "none"`, preserves ADB)** and **Managed (`sync_action: "apply"`)**.
- **Zero-Touch Provisioning QR**: Generate Android Device Owner setup-wizard QR codes with auto-computed `PACKAGE_CHECKSUM`, time-limited HMAC-signed APK download URLs, Wi-Fi onboarding, and `ADMIN_EXTRAS_BUNDLE` (`enroll_token`, `cloud_url`, `org_id`).
- **Alerts & Notification Engine**: Background 30s monitor for offline transitions, online recovery, low battery, and low storage with cooldown deduplication and delivery to **Feishu**, **WeCom**, **Slack**, **Discord**, **signed Webhooks (`X-FreeKiosk-Signature`)**, **ntfy**, and **Email (SMTP)**.
- **Audit Logs, CSV Export, Capability-Aware UI & Telemetry History**: Full searchable activity audit log with UTF-8 CSV export, capability-gated OTA/reboot actions, AES-256-GCM encrypted `sensitive_config` (including one-way remote PIN reset), and 7-day telemetry sparkline charts.

---

## Architecture & Directory Layout

```text
freekiosk-cloud/
├── backend/                     # Go + GORM + Official Laravel Go (go.laravel.com)
│   ├── main.go                  # HTTP / HTTPS server entrypoint & static SPA mount
│   ├── app/
│   │   ├── app.go               # laravel.New(...) wiring, middleware & CloudService registration
│   │   ├── models/models.go     # GORM models: Setting, EnrollmentToken, Device, ApkUpdate, DeviceCommand
│   │   ├── services/cloud.go    # GORM SQLite store, APK/screenshot storage, Bearer auth
│   │   ├── middleware/          # Trailing-slash normalizer + Admin / Device Bearer auth
│   │   └── http/controllers/    # Device API, Admin REST API & SPA controllers
│   ├── routes/
│   │   ├── api.go               # FreeKiosk /api/v1/* device protocol routes
│   │   └── bare.go              # /health, /admin/*, React SPA fallback
│   └── server_test.go           # End-to-end protocol & SQLite restart persistence tests
└── frontend/                    # React + TypeScript + Vite (Blue & White Admin Console)
    ├── src/
    │   ├── api/client.ts
    │   ├── components/          # DevicesTable, OtaPushPanel, ApkLibraryPanel, TokensAdbPanel, etc.
    │   └── styles/app.css
    └── vite.config.ts
```

---

## Quick Start

### 1. Build the Frontend Admin Panel (Single-Port Mode)

```powershell
cd frontend
npm install
npm run build
```

When `frontend/dist/index.html` exists, the Go backend serves the React console directly at `/` on the same port (`8787`) — zero separate frontend server needed in production!

### 2. Run the Go Backend

```powershell
cd backend
go run .
```

On first launch, it creates `backend/data/cloud.db` (SQLite WAL mode) and prints your generated `Admin token` (or set `ADMIN_TOKEN` via environment variable). Open `http://localhost:8787` and sign in with that token.

### Development Mode (Hot Reload)

Run backend on `:8787` and Vite dev server on `:5173` (which proxies `/admin`, `/api`, `/health` to `http://127.0.0.1:8787`):

```powershell
# Terminal 1
cd backend
$env:ADMIN_TOKEN = "dev-admin-token"
go run .

# Terminal 2
cd frontend
npm run dev
```

---

## Environment Variables

| Variable | Default | Description |
| --- | --- | --- |
| `HOST` | `0.0.0.0` | Listen address |
| `PORT` | `8787` | Listen port |
| `DATA_DIR` | `./data` | Root directory for `cloud.db`, `apks/`, and `screenshots/` |
| `DB_PATH` | `<DATA_DIR>/cloud.db` | Custom SQLite database path |
| `ADMIN_TOKEN` | auto-generated & persisted | Bearer token required for `/admin/*` and Admin Console login |
| `ENCRYPTION_KEY` | auto-generated & persisted | 32-byte hex/base64 key (or passphrase) used for AES-256-GCM encryption of `sensitive_config` |
| `ORG_NAME` | `FreeKiosk Local Cloud` | Organization name returned on device enrollment |
| `PUBLIC_BASE_URL` | inferred from request | External URL used to construct APK `download_url` (set `https://...` behind reverse proxy) |
| `TLS_CERT` / `TLS_KEY` | empty | Optional PEM cert/key paths to serve native HTTPS directly |
| `FRONTEND_DIST` | auto-detected `../frontend/dist` | Path to compiled React `dist/` folder |

---

## Important FreeKiosk Constraints

1. **HTTPS is mandatory for Silent OTA**: `ManagedAppInstallerModule.kt` enforces `https://` on `download_url`. Put this server behind Caddy / Nginx / Cloudflare Tunnel and set `PUBLIC_BASE_URL=https://your-domain`, or provide `TLS_CERT` & `TLS_KEY`.
2. **ADB Compatibility (`sync_action: "none"`)**:
   - FreeKiosk wipes local settings **once** during initial `POST /api/v1/devices/enroll/`.
   - **Recommended workflow**: Enroll first with a token from the console, wait ~5 seconds, then apply your existing ADB configuration commands.
   - All subsequent `/heartbeat/` responses return `sync_action: "none"` (and omit `playlist_version`), so local and ADB settings are never overwritten unless you explicitly trigger a one-shot push in the device config modal.
3. **Device Owner**: Silent no-prompt APK installation requires FreeKiosk to be configured as Device Owner (`dpm set-device-owner com.freekiosk/.DeviceAdminReceiver`) and APKs to share the same release signing key when upgrading.

---

## Running Tests

```powershell
cd backend
go vet ./...
go test -v ./...
```
