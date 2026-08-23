# Zero DevOps Shell

A single-binary Nginx server and deployment manager. On Windows, double-clicking the executable opens its embedded visual UI in a dedicated native WebView2 window without opening a browser or console window. The Go process embeds the Vue UI, stores server metadata in SQLite, encrypts SSH passwords with AES-256-GCM, and maintains SSH/SFTP sessions in memory.

Product-oriented Chinese instructions: [INSTRUCTION_MANUAL.md](INSTRUCTION_MANUAL.md).

## Project structure

```text
cmd/server/                 executable and embedded frontend
internal/
  api/                      HTTP handlers and deployment workflow
  crypto/                   AES-256-GCM key and credential handling
  db/                       SQLite/GORM initialization
  model/                    persistence and safe response models
  nginx/                    brace-aware server-block parser
  sshmanager/               concurrent SSH sessions and SFTP uploads
  frontend/                 copy of the production UI embedded by Go
web/
  src/components/           server, Nginx, and deployment screens
  dist/                     production UI embedded by Go
scripts/                    cross-platform production builds
```

## Implementation plan

1. Bootstrap SQLite and create a local 32-byte master key on first start. The key file and database live under `ZDS_DATA_DIR`.
2. Store only AES-GCM ciphertext in the server table; API response models intentionally omit credentials.
3. On first run, create an administrator password. Only its bcrypt hash is stored in SQLite. Entering that password as the Admin Token issues a short-lived, in-memory token scoped to the Source Files tab; connecting and ordinary operations do not require a system login. SSH credentials are decrypted only while opening a connection.
4. Discover the active Nginx include graph, parse balanced `server {}` blocks, and expose port/root/proxy metadata. HTML services are identified from `<root>/index.html` or an HTML `try_files` fallback, and their `<title>` can be edited from the service list.
5. Restrict configuration edits to the selected `root` directive. Run `nginx -t` before reload.
6. Validate new service ports and destination paths, upload via SFTP, optionally unzip/build Node projects remotely, atomically replace root contents, then generate and validate the Nginx server file.
7. Compile Vue first and embed `web/dist` into the Go executable.

Parsed Nginx services are synchronized into SQLite after every successful scan and connection. Existing records are updated only when their parsed content changes; new and removed remote blocks are inserted or deleted locally.

## Build and run

Prerequisites: Go 1.23+, Node.js 20+, and npm.

### Local development with hot reload

The Windows development launcher keeps the production architecture: a native WebView2 window, the Go API, SQLite, and the Vue UI. Vue is loaded from Vite for instant HMR; Air watches Go files, rebuilds the GUI development executable, and restarts it after backend changes. Development data is isolated under `data-dev/`.

```powershell
.\scripts\dev.ps1
```

The first run downloads the pinned Air watcher through `go run`. Press `Ctrl+C` to stop both watchers. Vite output is written under `tmp/`.

### Standalone Windows executable

The dedicated distribution script performs a clean npm install, builds Vue, refreshes the embedded assets, runs Go tests, and compiles the console-free GUI executable:

```powershell
.\scripts\build-exe.ps1
.\bin\zero-devops-shell.exe
```

`scripts/build.ps1` remains as a compatibility alias. Linux/macOS:

```sh
chmod +x scripts/build.sh
./scripts/build.sh
./bin/zero-devops-shell
```

On Windows, double-click `bin/zero-devops-shell.exe`; its dedicated application window opens automatically. Windows 10/11 normally includes the required Microsoft Edge WebView2 runtime. Application data defaults to the stable user configuration directory `%AppData%/Zero-DevOps-Shell`; set `ZDS_DATA_DIR` only when an explicit location is required. Startup failures are written to `startup.log` in that directory and displayed in a Windows error dialog. On first run, create the local administrator password in the sidebar; no PowerShell environment variable is required. Exported spreadsheets contain an `EncryptedPassword` column so they can be imported back into the same installation without exposing plaintext. Imports also accept a write-only plaintext `Password` fourth column for newly prepared workbooks.

## Remote host requirements

The SSH account needs SFTP access and permission to read Nginx files, write the active wildcard `include` directory discovered from `nginx -T`, write deployment roots, and reload Nginx. New website configuration is written beside its template when that directory is covered by an active include pattern; other active include directories are used as fallbacks. The remote host does **not** need Node.js, npm, NVM, unzip, or any build software. ZIP extraction and npm builds run only in an isolated Windows temporary task directory. The application uses a valid local system Node.js/npm first; otherwise it extracts the portable Node.js runtime bundled in the executable into that same task directory. npm cache, prefix, TEMP, source, runtime, and output all remain under the task directory and are removed together after deployment.

### ZIP upload and deployment workflow

1. Every selected file, including a ZIP, is uploaded into a unique local `%TEMP%\zero-devops-upload-*` task directory with byte-level progress.
2. ZIP entries are validated against path traversal, file-count, and extracted-size limits, then extracted under `<task>/local-source`.
3. The builder finds the first `package.json` outside `node_modules`. Without one, the ZIP is treated as pre-built static content.
4. With `package.json`, the application first validates local system `node` and npm. If unavailable, it extracts its bundled official portable Node.js runtime under `<task>/runtime/node`; it never runs an installer or changes system PATH or the registry.
5. npm receives task-local cache, prefix, TEMP, and TMP paths. It runs `npm ci` when a lockfile exists (otherwise `npm install`), then `npm run build`.
6. The first existing output directory in `dist`, `build`, `out`, `.output/public` is selected. Only files from this final output are transferred to the remote server.
7. Final files are SFTP-uploaded to `/tmp/zero-devops-<server-id>-<unix-nanoseconds>`, then published into the verified Nginx root. The remote temporary directory never contains source ZIPs, Node.js, npm, NVM, `node_modules`, or project source.
8. In **New service** mode, the API writes the Nginx configuration, checks it, and reloads. In **Replace Build Artifacts** mode, it performs no Nginx check, reload, restart, or configuration update.
9. The local task directory and remote final-artifact staging directory are removed when the request ends.

The final destination for **Replace Build Artifacts** is exactly the active `root` directive of the selected Nginx server block (for example, `/var/www/app`). The user-supplied root field is not trusted: the backend rescans Nginx and resolves it from the selected source file and block index. `/tmp/zero-devops-*` contains only final static files during transfer and is deleted afterward.

The Windows desktop application connects directly to its embedded localhost server, so no reverse proxy buffers uploads. If the HTTP application is deliberately exposed behind Nginx, disable request and response buffering for deployment routes so upload and streamed SFTP progress remain live:

```nginx
location /api/ {
    proxy_pass http://127.0.0.1:8080;
    proxy_request_buffering off;
    proxy_buffering off;
}
```

## API summary

- `GET /api/servers`, `GET /api/servers/export`: read-only inventory
- `POST /api/servers`, `POST /api/servers/import`, `DELETE /api/servers/:id`: administration
- `POST|DELETE /api/servers/:id/connect`: SSH session lifecycle
- `GET /api/servers/:id/nginx`: parsed configuration
- `GET|PUT /api/servers/:id/nginx/files`: administrator-token-protected source browser/editor
- `PUT /api/servers/:id/nginx/title`: update the detected HTML entry file's title
- `PUT /api/servers/:id/nginx/root`: root-only configuration change
- `POST /api/servers/:id/nginx/check`: validate and issue a short-lived config-bound reload token
- `POST /api/servers/:id/nginx/reload`: reload only with a valid successful-check token
- `POST /api/servers/:id/deploy/validate`, `POST /api/servers/:id/deploy`: deployment

Only the Source Files read/write endpoints require the scoped token sent in `X-Admin-Token`. The password is checked against the configured bcrypt hash to issue that token and is never stored in browser storage. Connect and the other operational endpoints do not require a full application login.

## Security notes

Host-key verification is intentionally marked for configuration before exposing this tool beyond a trusted network; the initial scaffold accepts SSH host keys for zero-friction onboarding. Put the HTTP service behind TLS, protect `data/master.key` and the SQLite database, choose a strong administrator password, and add SSH host-key pinning before internet-facing use. Remote command arguments are shell-quoted and Nginx paths are constrained, but deployment inherently grants powerful filesystem access.
