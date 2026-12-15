<img src="assets/app.png" alt="ToolJelly" width="96" />

# ToolJelly

English · [简体中文](README_ZH.md)

ToolJelly is a Windows desktop app for publishing websites and managing Nginx over SSH. You can also analyze frontend code, transcribe media, convert translation files, and generate QR codes without connecting to a server.

**[Download the latest Windows x64 EXE](https://github.com/Lior-flair/ToolJelly/releases/latest/download/ToolJelly.exe)** · [Release notes and all downloads](https://github.com/Lior-flair/ToolJelly/releases/latest)

## Screenshots

![Light theme dashboard with website deployment and local tools](docs/images/workspace-en.png)

![Dark theme QR code editor with live preview and PNG export](docs/images/qr-preview-en.png)

## Websites and servers

| Feature | What you can do |
| --- | --- |
| Server management | Add and edit SSH connections. If authentication fails, enter and save updated credentials. |
| Website management | Connect to list Nginx sites, ports, and document roots. Create a site from scratch, update an existing site, or use its settings for a new one. |
| Deployment | Choose a ZIP archive, static files, or a project folder. Let the app detect the deployment mode, build locally, or publish existing build output over SFTP. |
| Developer mode | Edit site settings, manage reverse proxy paths and targets, and inspect or edit Nginx configuration files. |

**Updating a site clears the target directory before replacing its files.** Verify the server and directory and back up anything you need to keep. Source builds run project scripts, so only build trusted projects.

## Frontend source analysis

**Trace an API call.** Select a local project folder to start a read-only scan. Search for an endpoint such as `/vehicleInfo/exportReport` to see which pages call it, follow dependency chains, and locate source lines. You can also start from a page to find its API calls. Folder scans skip dependencies and build output, keep source files on your machine, and never run project scripts.

**Add dynamic routes and permissions.** If the server supplies the menu, paste a login or menu response as JSON or request it from an allowed host. Generate a template from the response, check the route, component, role, and permission mappings, then confirm the snapshot. This step is optional for source-only API queries.

**Reuse parsing templates.** Search the dropdown for an existing template or create one from an unmatched search term. Edit, copy, delete, import, export, or set a project default. You can also generate a draft from TypeScript types.

## Other local tools

| Tool | What you can do |
| --- | --- |
| Media transcription | Transcribe audio or video locally with Whisper and FFmpeg, then copy or download the text. On Windows x64, choose a directory to install the tools. Installation and the initial model download require internet access. |
| Localization | Export translation JSON to Excel or CSV. Import translated files as nested JSON or flat keys. |
| QR codes | Preview text or links as QR codes, adjust size, labels, and icons, and download a PNG. The app supports light and dark themes. |

## Further reading

- [Technical reference and build instructions](docs/TECHNICAL_REFERENCE.md)
- [User manual in Chinese](docs/INSTRUCTION_MANUAL.md)
- [API impact analysis design](docs/API_IMPACT_ANALYSIS_TASK.md) · [Media transcription](docs/MEDIA_TRANSCRIPTION.md)
- [Node.js runtime](docs/NODE_RUNTIME.txt) · [QR code upstream notes](docs/QRCODE_UPSTREAM.md)
