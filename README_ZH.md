# Zero DevOps Shell

一个以单二进制文件运行的 Nginx 服务器与部署管理工具。在 Windows 上双击可执行文件后，程序会在独立的原生 WebView2 窗口中打开内嵌的可视化界面，不会启动浏览器或显示控制台窗口。Go 进程内嵌 Vue 用户界面，使用 SQLite 存储服务器元数据，通过 AES-256-GCM 加密 SSH 密码，并在内存中维护 SSH/SFTP 会话。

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

SSH 账户需要具备 SFTP 访问权限，并有权读取 Nginx 文件、写入 `/etc/nginx/conf.d` 和部署根目录，以及重新加载 Nginx。部署支持 ZIP、单个静态文件或完整本地文件夹，并安全保留相对目录结构。文件夹使用分阶段上传会话，因此每个嵌套文件都能显示精确到字节的内联进度；“仅上传子文件/文件夹”选项用于控制是否移除或保留所选的顶层文件夹。ZIP 构建还需要安装 `unzip`、Node.js 和 npm。远程构建器支持系统 Node.js 和 `~/.nvm`；存在 `package-lock.json` 时会使用 `npm ci`，并识别 `dist`、`build`、`out` 和 `.output/public` 输出目录。界面还会实时显示远程上传、解压、构建和发布阶段。生产环境中应使用通过 `sudo` 规则严格限制权限的部署账户，而不是使用不受限制的 root 权限。

### ZIP 上传与部署流程

1. 界面首先校验所选服务或端口以及目标根目录。上传文件夹时，文件会先进入应用服务本地的临时上传会话；普通 ZIP 文件则随部署请求以 multipart 表单发送。
2. API 在远程服务器创建唯一的临时工作目录：`/tmp/zero-devops-<服务器ID>-<Unix纳秒时间戳>`。
3. 每个构建产物的路径都会先进行规范化，拒绝绝对路径和包含 `..` 的目录穿越路径，然后通过 SFTP 按安全的相对路径传输到该工作目录。遇到的第一个 `.zip` 文件会被选作构建归档包。
4. 系统执行 `unzip -q -o`，将归档包解压至 `<工作目录>/source`。
5. 构建器在 `source` 下查找不位于 `node_modules` 中的第一个 `package.json`。如果找到，则加载系统 Node/npm 或 SSH 用户的 `~/.nvm`；存在 `package-lock.json` 时执行 `npm ci`，否则执行 `npm install`，随后运行 `npm run build`。构建完成后，按 `dist`、`build`、`out`、`.output/public` 的顺序选择第一个存在的输出目录。如果没有找到 `package.json`，则直接将解压后的 `source` 目录作为输出。
6. 发布阶段会使用顶层 `find ... -exec rm -rf` 清空所选 Nginx 根目录，再通过 `cp -a` 将最终输出目录中的内容复制到该根目录。
7. 在**新建服务**模式下，API 会写入 `/etc/nginx/conf.d/zero-devops-<端口>.conf`，执行 `nginx -t`，并重新加载 Nginx。在**替换构建产物**模式下，不会修改 Nginx 配置。
8. 无论操作成功还是失败，请求结束时都会删除远程临时工作目录。

**替换构建产物**的最终上传目标，正是所选 Nginx `server` 块中当前生效的 `root` 指令路径，例如 `/var/www/app`。在替换模式下，后端不会信任界面提交的根目录字段，而是重新扫描 Nginx，并根据提交的配置文件路径和配置块索引再次解析实际根目录。`/tmp/zero-devops-*` 仅用于临时传输和构建，并不是最终发布目录。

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
