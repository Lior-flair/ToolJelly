<img src="assets/app.png" alt="ToolJelly" width="96" />

# 工具冻 · ToolJelly

[English](README.md) · 简体中文

工具冻（ToolJelly）是一款 Windows 桌面工具。连接服务器后，可以发布网站、管理 Nginx 配置。无需连接服务器，也可以分析前端源码、转写音视频、转换多语言文件和生成二维码。

**[下载最新稳定版（Windows x64 EXE）](https://github.com/Lior-flair/ToolJelly/releases/latest/download/ToolJelly.exe)** · [更新说明与全部下载文件](https://github.com/Lior-flair/ToolJelly/releases/latest)

## 软件截图

![亮色工作台，展示网站发布和本地工具入口](docs/images/workspace-zh.png)

![暗色二维码编辑界面，支持实时预览和导出 PNG](docs/images/qr-preview-zh.png)

## 网站与服务器

| 功能 | 可以做什么 |
| --- | --- |
| 服务器管理 | 添加和编辑 SSH 连接。登录失败时，可重新输入账号和密码并保存。 |
| 网站管理 | 连接后查看 Nginx 网站列表、监听端口和网站目录。直接新增网站，或选择已有网站进行更新或参考其配置新建。 |
| 网站发布 | 选择 ZIP、静态文件或项目目录。可自动识别发布方式、在本机构建源码，或直接通过 SFTP 发布已有产物。 |
| 开发者模式 | 调整网站配置，维护反向代理的路径和目标地址，查看并编辑 Nginx 配置文件。 |

**更新网站会清空目标网站目录并替换文件。** 发布前请核对服务器和目录，备份需要保留的文件。源码构建会执行项目脚本，请只构建可信项目。

## 前端源码分析

**查询接口影响范围**。在「源码静态扫描」中选择本机目录，确认后自动扫描。输入接口路径（如 `/vehicleInfo/exportReport`），即可查看调用页面、依赖链和源码行号。也可以从页面反查接口。目录扫描直接只读访问源码，跳过依赖和构建目录，不上传源码，也不执行项目脚本。

**补充动态路由和权限**。如果菜单由服务端下发，可在「数据来源」粘贴登录或菜单响应 JSON，或向白名单中的主机发起在线请求。点击「从 JSON 生成」，检查路由、组件、角色和权限的字段映射，确认后保存快照。仅查询源码中的接口调用时可跳过这一步。

**复用解析模板**。搜索并选择已有模板，找不到时可用搜索词新建。支持修改、复制、删除、导入、导出和设置项目默认模板，也可以从 TypeScript 类型生成草稿。

## 其他本地工具

| 工具 | 功能 |
| --- | --- |
| 音视频转文字 | 使用本机 Whisper 和 FFmpeg 转写音视频，复制或下载文本。Windows x64 可选择目录安装本机环境，安装依赖和首次下载模型需要联网。 |
| 多语言导入导出 | 扫描翻译 JSON，导出 Excel 或 CSV，翻译完成后再导入并生成嵌套或平铺的 JSON。 |
| 二维码预览 | 输入文本或链接，实时预览二维码，调整尺寸、文字和图标，下载 PNG。界面支持亮色和暗色主题。 |

## 更多资料

- [使用说明书](docs/INSTRUCTION_MANUAL.md)
- [技术参考与构建说明](docs/TECHNICAL_REFERENCE_ZH.md)
- [接口影响分析设计](docs/API_IMPACT_ANALYSIS_TASK.md) · [音视频转写说明](docs/MEDIA_TRANSCRIPTION.md)
- [Node.js 运行时](docs/NODE_RUNTIME.txt) · [二维码上游资料](docs/QRCODE_UPSTREAM.md)
