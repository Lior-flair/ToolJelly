# Zero DevOps Shell

一个以单二进制文件运行的 Nginx 服务器与部署管理工具。在 Windows 上双击可执行文件后，程序会在独立的原生 WebView2 窗口中打开内嵌的可视化界面，不会启动浏览器或显示控制台窗口。Go 进程内嵌 Vue 用户界面，使用 SQLite 存储服务器元数据，通过 AES-256-GCM 加密 SSH 密码，并在内存中维护 SSH/SFTP 会话。

面向产品和非技术人员的完整操作说明：[INSTRUCTION_MANUAL.md](INSTRUCTION_MANUAL.md)。

## 项目结构

```text
cmd/server/                 可执行程序入口与内嵌前端
internal/
  api/                      HTTP 处理器与部署流程
  crypto/                   AES-256-GCM 密钥与凭据处理
  db/                       SQLite/GORM 初始化
  model/                    持久化模型与安全响应模型
  nginx/                    可识别花括号层级的 server 块解析器
  sshmanager/               并发 SSH 会话与 SFTP 上传
  frontend/                 供 Go 内嵌的生产环境前端副本
web/
  src/components/           服务器、Nginx 与部署界面
  dist/                     Go 内嵌的生产环境前端
scripts/                    跨平台生产构建脚本
```

## 实施计划

1. 初始化 SQLite，并在首次启动时创建一个本地 32 字节主密钥。密钥文件和数据库存放在 `ZDS_DATA_DIR` 下。
2. 服务器表中只保存 AES-GCM 密文；API 响应模型会有意排除凭据。
3. 首次运行时创建管理员密码。SQLite 仅保存其 bcrypt 哈希。将该密码输入为“管理员令牌”后，系统会签发一个仅用于“源文件”页签的短期内存令牌；连接服务器及执行普通操作不需要登录整个系统。SSH 凭据仅在建立连接时解密。
4. 发现 Nginx 当前生效的完整 include 配置图，解析花括号正确配对的 `server {}` 块，并提供端口、根目录和反向代理元数据。系统会通过 `<root>/index.html` 或 `try_files` 中的 HTML 回退文件识别 HTML 服务，并允许在服务列表中编辑其 `<title>`。
5. 配置编辑仅限所选的 `root` 指令，并在重新加载前执行 `nginx -t`。
6. 校验新服务端口和目标路径，通过 SFTP 上传文件；可选择在远程解压并构建 Node 项目，然后原子替换根目录内容，最后生成并校验 Nginx 服务配置文件。
7. 先编译 Vue，再将 `web/dist` 嵌入 Go 可执行程序。

每次成功扫描及建立连接后，解析出的 Nginx 服务都会同步到 SQLite。仅当解析内容发生变化时才更新已有记录，并自动插入新增服务、删除远程已不存在的配置块。

## 构建与运行

前置要求：Go 1.23+、Node.js 20+ 和 npm。

### 本地热更新开发

Windows 开发启动器会保持与生产版本一致的架构：原生 WebView2 窗口、Go API、SQLite 和 Vue 界面。Vue 从 Vite 加载并即时热更新；Air 会监听 Go 文件，在后端发生变化时重新构建并启动 GUI 开发程序。开发数据独立保存在 `data-dev/` 下。

```powershell
.\scripts\dev.ps1
```

首次运行会通过 `go run` 下载锁定版本的 Air 监听器。按 `Ctrl+C` 可停止两个监听进程。Vite 日志位于 `tmp/` 下。

### 独立 Windows 可执行文件

专用发布脚本会执行干净的 npm 安装、构建 Vue、刷新内嵌资源、运行 Go 测试，并编译不显示控制台的 GUI 可执行文件：

```powershell
.\scripts\build-exe.ps1
.\bin\zero-devops-shell.exe
```

`scripts/build.ps1` 保留为兼容入口。Linux/macOS：

```sh
chmod +x scripts/build.sh
./scripts/build.sh
./bin/zero-devops-shell
```

在 Windows 上双击 `bin/zero-devops-shell.exe`，独立的应用程序窗口将自动打开。Windows 10/11 通常已包含所需的 Microsoft Edge WebView2 运行时。首次运行时直接在侧边栏创建本地管理员密码，无需设置 PowerShell 环境变量。导出的表格包含 `EncryptedPassword` 密文列，可在同一个安装实例中直接重新导入，且不会暴露明文密码。手动制作的新导入表格也可将第四列命名为 `Password` 并填写明文；密码会在导入时立即加密。

## 远程主机要求

SSH 账户需要具备 SFTP 访问权限，并有权读取 Nginx 文件、写入通过 `nginx -T` 发现的活动通配符 `include` 目录和部署根目录，以及重新加载 Nginx。新网站配置会优先写入模板所在且被活动 include 覆盖的目录，其他活动 include 目录作为回退。远程主机**不需要** Node.js、npm、NVM、unzip 或其他构建软件。ZIP 解压和 npm 构建只在 Windows 本机隔离的任务临时目录中执行。软件会优先使用有效的本机 Node.js/npm；如果不存在，则把 `.exe` 内置的便携 Node.js 解压到同一个任务目录。npm 缓存、prefix、TEMP、源码、运行时和输出都位于任务目录，部署结束后一起删除。

### ZIP 上传与部署流程

1. 所有选中文件（包括 ZIP）先上传到唯一的本机 `%TEMP%\zero-devops-upload-*` 任务目录，并显示字节级进度。
2. 校验 ZIP 路径穿越、文件数量和解压总大小后，将其解压到 `<任务目录>/local-source`。
3. 构建器查找不在 `node_modules` 中的第一个 `package.json`。没有找到时，将 ZIP 视为已经构建好的静态内容。
4. 找到 `package.json` 时，先验证本机系统 `node` 和 npm；不可用时，把软件内置的官方便携 Node.js 解压到 `<任务目录>/runtime/node`。不会运行安装器，也不会修改系统 PATH 或注册表。
5. npm 使用任务目录内的 cache、prefix、TEMP 和 TMP。存在 lock 文件时运行 `npm ci`，否则运行 `npm install`，随后执行 `npm run build`。
6. 按 `dist`、`build`、`out`、`.output/public` 顺序选择第一个输出目录。只有其中的最终文件会传到远程服务器。
7. 最终文件通过 SFTP 上传到 `/tmp/zero-devops-<服务器ID>-<Unix纳秒时间戳>`，再发布到已验证的 Nginx root。远程临时目录不会包含源码 ZIP、Node.js、npm、NVM、`node_modules` 或项目源码。
8. **新建服务**模式会写入 Nginx 配置、检查并重新加载；**替换构建产物**模式不会检查、重新加载、重启或修改 Nginx。
9. 请求结束时会删除本机任务目录和远程最终产物暂存目录。

**替换构建产物**的最终目标就是所选 Nginx `server` 块当前生效的 `root`，例如 `/var/www/app`。后端不会信任界面提交的 root，而会根据所选配置文件和块索引重新扫描解析。`/tmp/zero-devops-*` 仅暂存最终静态文件，随后删除。

Windows 桌面应用会直接连接其内嵌的本地服务，因此不存在反向代理缓冲。如果主动将 HTTP 应用部署在 Nginx 反向代理后，应针对部署接口关闭请求与响应缓冲，确保上传及 SFTP 流式进度保持实时：

```nginx
location /api/ {
    proxy_pass http://127.0.0.1:8080;
    proxy_request_buffering off;
    proxy_buffering off;
}
```

## API 概览

- `GET /api/servers`、`GET /api/servers/export`：只读服务器清单
- `POST /api/servers`、`POST /api/servers/import`、`DELETE /api/servers/:id`：管理操作
- `POST|DELETE /api/servers/:id/connect`：SSH 会话生命周期管理
- `GET /api/servers/:id/nginx`：解析后的配置
- `GET|PUT /api/servers/:id/nginx/files`：受管理员令牌保护的源文件浏览与编辑
- `PUT /api/servers/:id/nginx/title`：修改检测到的 HTML 入口文件标题
- `PUT /api/servers/:id/nginx/root`：仅修改根目录配置
- `POST /api/servers/:id/nginx/check`：校验配置并签发与当前配置绑定的短期重新加载令牌
- `POST /api/servers/:id/nginx/reload`：仅在成功校验令牌有效时重新加载
- `POST /api/servers/:id/deploy/validate`、`POST /api/servers/:id/deploy`：部署操作

只有“源文件”读写接口需要通过 `X-Admin-Token` 发送作用域令牌。签发该令牌前，系统会将用户输入的密码与已配置的 bcrypt 哈希进行校验；管理员密码本身不会保存在浏览器存储中。连接服务器及其他操作接口不需要完整的应用登录。

## 安全说明

在将本工具部署到可信网络之外前，应配置 SSH 主机密钥校验；为实现零门槛上手，当前初始脚手架会接受 SSH 主机密钥。面向互联网使用前，请为 HTTP 服务配置 TLS、妥善保护 `data/master.key` 和 SQLite 数据库、选择强管理员密码，并增加 SSH 主机密钥固定校验。远程命令参数已经过 Shell 引号转义，Nginx 路径也受到限制，但部署操作本身仍会授予较高的文件系统访问权限。

### 多语言 Excel / CSV 导入导出

首页「页面工具」→「多语言导入导出」。

- **导出**：选择语言目录，按实际结构选择「语言文件」（如 `locales/en.json`）或「语言文件夹」（如 `locales/en/common.json`），设置源 JSON 是嵌套还是平铺，勾选语言并导出 `.xlsx` 或 UTF-8 CSV。表头为 `key,en,zh-CN,...`，语言名称来自 JSON 文件名或语言文件夹名。
- **嵌套 key**：`{"common":{"save":"Save"}}` 导出为 `common.save`。语言文件夹模式保留文件命名空间，例如 `en/common.json` 的 `save` 导出为 `common.save`。请选择直接包含语言文件夹的父目录。
- **导入**：选择 `.xlsx`、`.xlsm` 或 UTF-8 `.csv`，选择生成嵌套或平铺 key，点击「识别并生成 JSON」，然后按语言复制。Excel 读取第一个工作表，所有翻译按字符串保留，空白单元格生成空字符串，不修改项目源文件。
- 目前支持 JSON 字符串翻译，不支持 JS/TS 语言模块、数组、数字、布尔值或 null。重复语言名、重复 key、路径冲突及无效文件会显示错误；扫描有错误时需修正后再导出，避免遗漏翻译。嵌套源 JSON 的字段名不能包含点号，已有点号 key 请使用平铺模式。

功能校验：`node web/tests/localization.test.mjs`、`go test ./internal/api -run TestLocalization`。

## Windows 正式版与更新

从 [GitHub Releases](https://github.com/Lior-flair/Zero-DevOps-Shell/releases/latest) 下载 zero-devops-shell.exe，放在有写入权限的目录。首次使用自动更新需要手动下载 v1.0.0 或更高版本。

正式版启动时最多等待 6 秒检查最新稳定版。发现更高版本后先下载、核对 GitHub 提供的文件大小和 SHA-256，再替换并重启。下载超时为 3 分钟。失败时继续打开当前版本，详情见数据目录下的 startup.log。Windows 锁定旧文件时，程序目录可能保留 .zds-*.tmp.old 备份。设置环境变量 ZDS_DISABLE_UPDATE=1 可跳过检查。

发布新版时运行 ./scripts/build-exe.ps1 -Version v1.0.1（替换成目标版本），创建同名 Git 标签，将 bin/zero-devops-shell.exe 原名上传至该标签的 GitHub Release 并发布为最新稳定版。默认 dev 构建不检查更新。
