# 接口影响分析与路由权限导入任务文档

## 1. 文档信息

| 项目 | 内容 |
| --- | --- |
| 所属项目 | Zero DevOps Shell |
| 文档状态 | 实施中（当前进入阶段一） |
| 目标版本 | MVP |
| 后端技术 | Go、Gin、GORM、SQLite |
| 前端技术 | Vue 3、TypeScript、Ant Design Vue |
| 运行形态 | Go 单二进制 + 内嵌 Vue + Windows WebView2 |

## 2. 背景

前端在后端接口变更、下线或排查问题时，经常需要回答以下问题：

- 哪些项目使用了指定接口；
- 哪些页面、子组件、Hook 或 Store 调用了该接口；
- 页面对应哪些本地路由或远程动态路由；
- 页面或调用是否受角色、权限、功能开关等条件控制；
- 调用是否已经被注释；
- 某条关系来自静态代码、导入配置还是运行时观测。

现有项目已经具备本地文件/文件夹/ZIP 上传、安全解压、Go API、SQLite 持久化和 Vue 管理界面，可以在此基础上增加一个独立的“接口影响分析”模块。该能力属于开发者工具，应放入现有开发者页面，不在首页增加面向普通用户的独立入口。该模块不依赖 SSH 连接，也不改变现有发布和 Nginx 管理流程。

远程路由和权限目前无法通过统一的平台接口获取，原因包括：

- 不同平台的请求地址、Header 和响应结构不同；
- 有的平台登录后可以携带 Header 再请求菜单接口；
- 有的平台只在登录响应中返回路由与权限，无法再次请求；
- 登录用户权限不同，返回的数据范围也可能不同。

因此，MVP 必须同时支持在线获取和手工 JSON 导入，并通过简单通用的模板配置完成标准化。

## 3. 建设目标

### 3.1 核心目标

建立以下可追溯关系：

```text
接口
  -> API 方法/请求调用
  -> 组件、Hook、Store
  -> 页面
  -> 本地路由或导入的远程路由
  -> 权限、角色和条件
```

用户能够：

1. 输入 HTTP 方法和接口路径，查询所有使用位置；
2. 输入页面、组件或路由，查询其使用的接口；
3. 区分有效调用、条件调用和注释调用；
4. 导入独立路由接口响应或登录响应中的路由和权限；
5. 为不同平台保存简单通用的解析模板；
6. 预览导入结果，确认后生成快照；
7. 查看接口变更可能影响的项目、页面、路由和权限范围。

### 3.2 非目标

MVP 暂不包含：

- 自动登录第三方平台；
- 验证码、单点登录、扫码登录等认证流程；
- 执行用户编写的 JavaScript 转换脚本；
- 完整的 JavaScript/TypeScript 运行时控制流分析；
- 仅根据运行时未出现就判定代码无效；
- 自动修改业务项目源码；
- 自动提交 Git 或创建合并请求；
- 云端同步。数据仍保存在本机 SQLite。

## 4. 术语和核心规则

### 4.1 实体定义

- **分析项目**：被扫描的前端代码项目，不等同于当前系统中的 SSH 服务器。
- **页面**：被本地路由、远程路由直接引用，或被规则识别为页面入口的组件文件。
- **组件**：页面依赖的 Vue/React 组件、Hook、Store、Service 等代码单元。
- **接口**：由 HTTP 方法和标准化路径唯一标识，例如 `GET:/api/users/{id}`。
- **路由快照**：某次远程路由与权限导入后形成的不可变版本。
- **解析模板**：描述如何从平台 JSON 中找到路由列表、子节点、组件和权限字段的配置。
- **证据**：证明接口与代码或页面存在关系的来源和位置。

### 4.2 调用状态

| 状态 | 含义 | 默认计入有效使用 |
| --- | --- | --- |
| `active` | 正常可执行代码中的调用 | 是 |
| `conditional` | 受权限、角色、功能开关、环境或业务条件控制 | 是，单独标识 |
| `commented` | 调用或组件引用位于注释中 | 否，作为历史/潜在线索展示 |
| `unresolved` | 发现疑似调用，但无法解析最终接口路径 | 否，进入待处理列表 |

### 4.3 证据来源

| 来源 | 含义 |
| --- | --- |
| `static` | AST 或代码依赖分析发现 |
| `comment` | 注释区间或注释模板扫描发现 |
| `local_route` | 本地路由文件解析发现 |
| `remote_import` | 在线获取或 JSON 导入发现 |
| `manual_mapping` | 用户人工建立页面与路由映射 |
| `runtime` | 后续运行时采集发现，非 MVP 必需 |

### 4.4 重要判断规则

- 路由不是页面的唯一来源；没有路由的页面/组件关系仍需保留。
- 权限隐藏不等于页面不存在；权限只作为关系属性，不用于过滤扫描结果。
- 注释代码必须单独展示，不能与有效调用混合计数。
- 运行时未观察到不等于没有使用。
- 登录响应可能只代表当前角色可见范围，必须记录采集范围。
- 人工确认过的映射优先级最高，后续扫描或导入不得静默覆盖。

## 5. 总体方案

```text
项目源码/ZIP/文件夹
        |
        v
静态扫描器 + 注释扫描器 ------> 页面、组件、API、依赖关系
                                      |
在线请求/登录响应 JSON/路由 JSON      |
        |                             |
        v                             v
通用解析模板 ------------------> 标准路由、权限、角色
                                      |
                                      v
                               页面与路由关联
                                      |
                                      v
                         SQLite + 查询/影响分析界面
```

### 5.1 与当前项目的集成方式

- Go 后端继续负责 API、任务编排、SQLite、文件安全和快照事务。
- Vue 前端在现有开发者页面中增加“接口影响分析”功能区，不在零技术发布首页增加入口。
- 用户通过管理员认证后可直接进入开发者页面，不再要求提前连接服务器。
- 开发者页面顶部提供服务器状态及“连接服务器”“切换服务器”“断开连接”按钮；只有 Nginx、服务器文件等功能真正使用时才要求连接。
- 源码上传可复用现有分片式逐文件上传、安全相对路径校验和 ZIP 安全解压规则，但必须使用独立的分析上传会话，不能绑定 `ServerID`。
- TypeScript/Vue AST 扫描建议使用 Node 扫描器实现，由 Go 启动并读取 JSON 输出。
- 扫描器构建成单个 JS 文件并随 Go 资源内嵌；Windows 优先复用项目已有便携 Node 运行时，其他平台优先使用系统 Node。
- 扫描完成后仅持久化结构化关系和必要代码片段，不持久化完整源码；临时目录沿用现有清理机制。

## 6. 功能需求

### 6.1 分析项目管理

每个分析项目包含：

- 项目名称，必填；
- 项目标识，唯一，例如 `admin-web`；
- 技术栈：Vue、React、通用 TypeScript/JavaScript；
- API 目录候选，例如 `src/api`、`src/services`；
- 页面目录候选，例如 `src/views`、`src/pages`；
- 路由文件候选，例如 `src/router/**/*.ts`；
- 请求方法/对象候选，例如 `request`、`axios`、`fetch`；
- 路径别名，例如 `@ -> src`；
- 默认路由解析模板；
- 创建时间、更新时间和最后扫描时间。

支持新增、编辑、删除和查看项目。删除项目属于破坏性操作，界面必须二次确认；删除时清理该项目的扫描结果、快照和人工映射。

### 6.2 源码导入与扫描

支持以下源码输入：

- ZIP；
- 完整项目文件夹；
- 多文件选择。

扫描范围默认包括：

- `.vue`；
- `.ts`、`.tsx`；
- `.js`、`.jsx`；
- `package.json`；
- `tsconfig.json`；
- Vite/Webpack 路径别名配置。

默认忽略：

- `node_modules`；
- `dist`、`build`、`out`；
- `.git`；
- 覆盖率、缓存和临时目录；
- 超过配置上限的单个文件。

扫描流程：

1. 创建分析上传会话；
2. 上传文件或 ZIP；
3. 校验路径穿越、数量、总大小和单文件大小；
4. ZIP 在隔离临时目录解压；
5. 识别项目根目录和技术栈；
6. 解析 API 定义和直接请求调用；
7. 解析 import/export、组件、Hook、Store 和 Service 依赖；
8. 解析本地路由；
9. 解析条件表达式；
10. 扫描注释中的调用和组件引用；
11. 生成扫描预览；
12. 在事务内替换该项目当前代码快照；
13. 删除临时源码目录。

### 6.3 接口识别和标准化

至少识别：

```ts
request.get('/api/users')
request({ method: 'POST', url: '/api/users' })
axios.delete(`/api/users/${id}`)
fetch('/api/config')
userApi.getList()
```

接口标识规则：

```text
大写 HTTP 方法 + 冒号 + 标准化路径
GET:/api/users/{id}
```

路径标准化要求：

- 移除域名、查询参数和 hash；
- 合并重复 `/`；
- 确保以 `/` 开头；
- 将模板变量标准化为 `{变量名}`；
- 可选配置 API 前缀；
- 无法确定方法时使用 `UNKNOWN`，并进入待确认状态；
- 纯动态路径保留原表达式并标记 `unresolved`。

### 6.4 页面和组件依赖

页面识别优先级：

1. 本地路由直接引用的组件；
2. 远程路由的 `componentKey` 能匹配的组件；
3. 配置的页面目录中的入口文件；
4. 用户人工标记的页面。

依赖链必须允许一对多：

```text
UserPage.vue
  -> UserTable.vue
  -> useUserList.ts
  -> userApi.getList
  -> GET /api/users
```

一个公共组件可能被多个页面引用，因此同一接口可以对应多个页面。查询结果需要展示最短可解释依赖链，并允许展开查看其他链路。

### 6.5 条件和权限识别

静态扫描尝试识别：

- `if`、三元表达式和逻辑短路；
- Vue 的 `v-if`；
- React 条件渲染；
- 常见权限函数，例如 `hasPermission`、`hasRole`；
- 常见功能开关和环境变量。

MVP 不判断条件最终真假，只保存：

- 条件类型：`permission`、`role`、`feature_flag`、`environment`、`business`、`unknown`；
- 原始条件表达式；
- 文件和行号；
- 条件作用于接口调用还是组件引用。

### 6.6 注释扫描

普通 AST 会忽略注释，因此需增加单独的注释扫描：

- JS/TS 行注释和块注释；
- Vue 模板注释；
- 注释中的接口路径；
- 注释中的已知 API 方法；
- 注释中的组件标签和路由配置。

注释结果必须标记为 `commented` 和较低置信度。默认查询展示但不计入有效使用数量，用户可通过筛选隐藏。

### 6.7 路由与权限数据来源

系统提供三种来源：

#### A. 在线请求

适用于登录后可以携带 Header 请求独立菜单/路由接口的平台。

输入：

- 请求地址；
- 请求方法：GET 或 POST；
- Header JSON；
- Body JSON，可选；
- 解析模板。

处理方式：由 Go 后端发起请求，浏览器不直接访问目标平台。

#### B. 登录响应 JSON

适用于路由和权限只随登录接口返回的平台。

输入：

- 完整登录响应 JSON；
- 解析模板；
- 数据范围：全量或当前角色可见；
- 角色说明，可选。

系统只提取路由、权限和角色，不保存 Token、Cookie、用户密码等字段。

#### C. 路由/权限响应 JSON

适用于用户手工请求独立接口后复制响应的场景。

输入：

- 路由或菜单响应 JSON；
- 解析模板；
- 数据范围和角色说明。

三种来源获得原始 JSON 后，必须共用同一套模板解析、预览、标准化、快照和页面关联流程。

## 7. 简单通用解析模板

### 7.1 设计原则

- 只做字段路径映射，不执行用户代码；
- 同一模板同时支持登录响应和独立路由响应；
- 支持树形菜单递归；
- 支持字段候选列表，以兼容同一平台的小版本差异；
- 支持独立的全局权限和角色数组；
- 保存前必须使用样例 JSON 预览验证；
- 一个项目可保存多个模板，并指定默认模板。

### 7.2 路径语法

MVP 使用简单点路径，不实现完整 JSONPath：

```text
data.menus
data.user.roles
result.routes
```

规则：

- `.` 表示对象层级；
- 根节点数组使用空字符串 `""`；
- 路由树的递归通过 `childrenFields` 配置，不在路径中使用通配符；
- 字段不存在时尝试候选字段中的下一项；
- 路径指向的值类型不符合要求时返回明确错误。

### 7.3 模板结构

```json
{
  "name": "通用后台登录响应",
  "scene": "login_response",
  "routeListPath": "data.menus",
  "globalPermissionPaths": ["data.permissions", "data.user.permissions"],
  "rolePaths": ["data.user.roles", "data.roles"],
  "fields": {
    "routeId": ["id", "routeId", "menuId"],
    "name": ["name", "title", "meta.title"],
    "path": ["path", "url", "routePath"],
    "component": ["component", "componentPath", "view"],
    "permissions": ["permissions", "permission", "perms", "meta.permission"],
    "enabled": ["enabled", "visible", "status"],
    "redirect": ["redirect"],
    "children": ["children", "routes", "items"]
  },
  "permissionSeparator": ",",
  "enabledValues": [true, 1, "1", "enabled", "normal"],
  "disabledValues": [false, 0, "0", "disabled"],
  "defaults": {
    "enabled": true
  }
}
```

### 7.4 模板字段说明

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `name` | 是 | 模板名称 |
| `scene` | 是 | `online_response`、`login_response` 或 `route_response` |
| `routeListPath` | 是 | 路由数组所在点路径；根数组填写空字符串 |
| `globalPermissionPaths` | 否 | 全局权限数组候选路径 |
| `rolePaths` | 否 | 当前响应角色数组候选路径 |
| `fields.routeId` | 否 | 路由稳定 ID 候选字段 |
| `fields.name` | 否 | 菜单/路由名称候选字段 |
| `fields.path` | 是 | 路由地址候选字段 |
| `fields.component` | 否 | 页面组件标识候选字段 |
| `fields.permissions` | 否 | 节点权限候选字段，可为字符串或数组 |
| `fields.enabled` | 否 | 启用状态候选字段 |
| `fields.redirect` | 否 | 重定向字段 |
| `fields.children` | 是 | 子节点候选字段 |
| `permissionSeparator` | 否 | 权限字符串分隔符，默认逗号 |
| `enabledValues` | 否 | 视为启用的值 |
| `disabledValues` | 否 | 视为禁用的值 |
| `defaults.enabled` | 否 | 无状态字段时的默认值 |

### 7.5 标准化输出

所有模板统一输出：

```json
{
  "routes": [
    {
      "externalId": "101",
      "parentExternalId": null,
      "name": "用户管理",
      "path": "/system/users",
      "componentKey": "system/user/index",
      "permissions": ["system:user:list"],
      "enabled": true,
      "redirect": "",
      "rawNodeIndex": 0
    }
  ],
  "globalPermissions": ["system:user:list", "system:user:add"],
  "roles": ["admin"],
  "warnings": []
}
```

`rawNodeIndex` 仅用于本次预览中定位原节点，不要求保存原始响应。

### 7.6 模板配置页面

页面由三部分组成：

1. 左侧：样例 JSON 输入；
2. 中间：模板字段表单；
3. 右侧：标准路由、权限、角色预览和警告。

必须提供：

- 从常用字段生成默认模板；
- 测试解析；
- 展开树形路由预览；
- 标识未解析的节点和字段；
- 保存模板；
- 复制模板；
- 删除非使用中的模板；
- 导入/导出模板 JSON。

### 7.7 模板匹配失败与新增引导

用户提交在线响应、登录响应 JSON 或路由/权限响应 JSON 时，系统应先尝试项目默认模板，再依次尝试该项目和全局可用模板。模板匹配结果分为：

- **匹配成功**：能够找到路由列表，且至少解析出一条包含路由地址的有效记录；
- **部分匹配**：能够找到列表，但存在较多必需字段缺失，允许预览并提示调整模板；
- **无匹配模板**：列表路径不存在、目标不是数组，或所有记录均无法解析路由地址。

当没有任何模板匹配时，不得只显示笼统的“解析失败”，必须展示明确提示：

```text
未找到适用于当前 JSON 结构的解析模板，请新增模板后继续。
```

提示区域提供以下操作：

- **新增模板**：进入模板配置页面，并自动带入当前 JSON 作为样例；
- **选择其他模板**：返回模板列表手工选择；
- **取消导入**：清除本次敏感输入并退出。

新增模板时应尽量根据当前 JSON 自动建议：

- 可能的路由数组路径；
- `children`、`path`、`component`、`permission` 等常见字段；
- 登录响应中可能的全局权限和角色路径。

自动建议只负责预填，用户仍需通过标准化预览确认后才能保存。模板保存成功后返回原导入流程，自动选中新模板并重新解析，无需用户再次粘贴 JSON。当前 JSON 只能保存在本次前端会话或短期内存导入会话中，不得为了新增模板而持久化原始登录响应。

### 7.8 从 TypeScript 实体生成模板建议

模板配置页面应支持粘贴 TypeScript 类型定义，自动生成解析模板建议，降低用户手工识别 JSON 路径和字段映射的成本。

支持输入：

- `interface` 类型；
- `type` 对象类型和联合类型；
- 普通实体类的属性声明；
- 数组、可选属性、泛型响应包装和嵌套对象；
- 同一段代码中的多个关联类型定义。

用户操作流程：

1. 点击“从 TypeScript 生成”；
2. 粘贴实体或响应类型代码；
3. 选择根响应类型，例如 `LoginResponse`；
4. 系统在本地解析 TypeScript AST，不执行输入代码；
5. 系统推断路由列表、子路由、路由地址、名称、组件、权限、角色等字段；
6. 展示推断结果、置信度、候选项和无法确定的字段；
7. 用户确认后将建议填入表格化模板配置；
8. 用户仍可手工修改，并使用真实响应 JSON 预览验证后保存。

建议推断内容包括：

| 模板配置 | 常见 TypeScript 字段候选 |
|---|---|
| 路由列表路径 | `menus`、`routes`、`menuList`、`routeList` 及其嵌套路径 |
| 子路由字段 | `children`、`routes`、`items` |
| 路由 ID | `id`、`routeId`、`menuId`、`key` |
| 显示名称 | `name`、`title`、`label`、`meta.title` |
| 路由地址 | `path`、`url`、`routePath` |
| 页面组件 | `component`、`componentPath`、`view` |
| 权限字段 | `permission`、`permissions`、`perms`、`authority` |
| 启用状态 | `enabled`、`visible`、`hidden`、`status` |
| 全局权限 | `permissions`、`authorities`、`permissionCodes` |
| 角色路径 | `roles`、`user.roles`、`roleCodes` |

同一字段可能具有不同业务含义，例如 `code` 既可能是权限码，也可能是菜单编码。因此 TypeScript 解析结果只能作为模板建议，不得未经用户确认直接保存或用于生成生效快照。存在多个合理候选时应展示选择项，不应静默采用低置信度结果。

安全要求：

- 只解析 AST，不编译、不执行、不动态加载代码；
- 不执行装饰器、静态初始化器或导入语句；
- 限制输入长度、类型数量和递归深度；
- TypeScript 原文默认只保留在当前前端会话，不写入数据库；
- 错误信息不得包含与问题无关的完整源码。

验收标准：给定包含响应包装类型和递归菜单类型的 TypeScript 定义，系统能够识别根类型并生成表格化模板建议；存在歧义时明确要求用户确认；确认后能够使用真实 JSON 完成预览，但不会自动保存模板或快照。

## 8. 导入预览、快照与合并

### 8.1 导入预览

确认前展示：

- 解析出的路由数；
- 有组件标识的路由数；
- 权限数量；
- 角色数量；
- 无路径节点；
- 无法识别的启用状态；
- 重复路由；
- 与当前快照相比的新增、修改和删除数量。

严重解析错误不得保存；普通警告允许用户确认后继续。

### 8.2 快照

每次确认导入生成不可变快照，包含：

- 分析项目；
- 来源类型；
- 模板版本；
- 数据范围：`full` 或 `role_scoped`；
- 角色说明；
- 路由和权限标准化结果；
- 导入时间；
- 是否为当前生效版本；
- 内容摘要哈希。

解析失败不能影响当前生效快照。只有用户确认后才切换当前版本。

### 8.3 多角色合并

当登录响应只包含当前角色可见数据时，允许为同一项目导入多个角色快照，并生成“角色并集视图”。

去重优先级：

1. `externalId`；
2. `componentKey + path`；
3. `path`。

合并后保留每条路由和权限的 `observedRoles`，不能把角色范围数据标记为全量。

## 9. 页面与路由关联

关联优先级：

1. 人工映射；
2. 项目配置中的显式映射；
3. 规范化后的 `componentKey` 与源码文件路径精确匹配；
4. 去除 `index` 和扩展名后匹配；
5. 组件名称匹配；
6. 路径推断；
7. 暂未关联。

规范化示例：

```text
@/views/system/user/index.vue
/src/views/system/user/index.vue
system/user/index
```

可归一为项目内组件键：

```text
system/user/index
```

每条关联保存：

- 页面 ID；
- 路由 ID；
- 关联方式；
- 置信度；
- 是否人工确认；
- 创建和更新时间。

提供“待关联”页面，用户可搜索源码页面并建立人工映射。

## 10. 数据模型

建议在 `internal/model/analysis.go` 中增加以下 GORM 模型。字段名称可在实现时按 Go 规范微调。

### 10.1 AnalysisProject

- `ID`
- `Name`
- `Key`，唯一索引
- `Stack`
- `ScanConfigJSON`
- `DefaultTemplateID`
- `CreatedAt`
- `UpdatedAt`
- `LastScannedAt`

### 10.2 AnalysisScan

- `ID`
- `ProjectID`
- `SourceName`
- `SourceType`
- `Status`
- `CommitRef`，可选
- `FileCount`
- `WarningCount`
- `ErrorMessage`
- `ContentSHA`
- `CreatedAt`
- `CompletedAt`

### 10.3 SourceFile

- `ID`
- `ScanID`
- `ProjectID`
- `Path`
- `Kind`
- `ContentSHA`
- `IsPageCandidate`

不保存完整源码正文。

### 10.4 CodeSymbol

- `ID`
- `ScanID`
- `FileID`
- `Name`
- `Kind`：page、component、hook、store、service、api_method
- `ExportName`
- `Line`

### 10.5 CodeDependency

- `ID`
- `ScanID`
- `FromSymbolID`
- `ToSymbolID`
- `Kind`
- `Status`
- `ConditionJSON`

### 10.6 APIEndpoint

- `ID`
- `ProjectID`
- `Method`
- `NormalizedPath`
- `DisplayPath`
- `CreatedAt`
- 唯一索引：`ProjectID + Method + NormalizedPath`

### 10.7 APIUsage

- `ID`
- `ScanID`
- `EndpointID`
- `SymbolID`
- `FileID`
- `Line`
- `Column`
- `Status`
- `EvidenceSource`
- `RawExpression`
- `ConditionJSON`
- `Confidence`

### 10.8 RouteParseTemplate

- `ID`
- `ProjectID`，允许为空表示全局模板
- `Name`
- `Scene`
- `ConfigJSON`
- `Version`
- `CreatedAt`
- `UpdatedAt`

### 10.9 RouteSnapshot

- `ID`
- `ProjectID`
- `TemplateID`
- `SourceType`
- `Scope`
- `RoleLabel`
- `ContentSHA`
- `RouteCount`
- `PermissionCount`
- `IsCurrent`
- `CreatedAt`

### 10.10 ImportedRoute

- `ID`
- `SnapshotID`
- `ExternalID`
- `ParentExternalID`
- `Name`
- `Path`
- `ComponentKey`
- `Enabled`
- `Redirect`
- `ObservedRolesJSON`
- 组合索引：`SnapshotID + ExternalID`、`SnapshotID + Path`

### 10.11 RoutePermission

- `ID`
- `SnapshotID`
- `RouteID`，全局权限允许为空
- `Code`
- `ObservedRolesJSON`

### 10.12 PageRouteMapping

- `ID`
- `ProjectID`
- `PageSymbolID`
- `RouteID`
- `MatchType`
- `Confidence`
- `ManuallyConfirmed`
- `CreatedAt`
- `UpdatedAt`

数据库初始化在 `internal/db/db.go` 的 `AutoMigrate` 中注册新模型。涉及切换当前快照和替换当前扫描结果时必须使用事务。

## 11. 后端模块与 API

### 11.1 建议目录

```text
internal/
  model/analysis.go
  analysis/
    scanner.go
    normalizer.go
    route_parser.go
    route_matcher.go
    query.go
  api/
    analysis_projects.go
    analysis_scans.go
    analysis_templates.go
    analysis_imports.go
    analysis_queries.go
scanner/
  src/
  package.json
  build.mjs
```

### 11.2 项目 API

```text
GET    /api/analysis/projects
POST   /api/analysis/projects
GET    /api/analysis/projects/:id
PUT    /api/analysis/projects/:id
DELETE /api/analysis/projects/:id
```

### 11.3 扫描 API

```text
POST /api/analysis/projects/:id/scans/uploads
POST /api/analysis/projects/:id/scans/uploads/:uploadId/files
POST /api/analysis/projects/:id/scans
GET  /api/analysis/projects/:id/scans
GET  /api/analysis/scans/:scanId
```

扫描 API 建议使用现有部署任务类似的 NDJSON 进度流，阶段包括：

```text
upload -> extract -> discover -> parse -> link -> persist -> cleanup
```

### 11.4 模板 API

```text
GET    /api/analysis/templates?projectId=:id
POST   /api/analysis/templates/preview
POST   /api/analysis/templates
PUT    /api/analysis/templates/:id
DELETE /api/analysis/templates/:id
POST   /api/analysis/templates/import
GET    /api/analysis/templates/:id/export
```

模板预览接口请求示例：

```json
{
  "config": {},
  "sample": {},
  "sampleRetention": "discard"
}
```

响应为标准化结果和警告，不回传敏感字段。

### 11.5 路由导入 API

```text
POST /api/analysis/projects/:id/route-imports/fetch
POST /api/analysis/projects/:id/route-imports/preview
POST /api/analysis/projects/:id/route-imports/commit
GET  /api/analysis/projects/:id/route-snapshots
POST /api/analysis/projects/:id/route-snapshots/:snapshotId/activate
DELETE /api/analysis/projects/:id/route-snapshots/:snapshotId
```

在线获取请求示例：

```json
{
  "url": "https://example.internal/api/menu",
  "method": "GET",
  "headers": {
    "Authorization": "Bearer ***",
    "X-Tenant-Id": "1001"
  },
  "body": null,
  "templateId": 12
}
```

Header 仅用于当次请求，不写入数据库、日志或错误响应。

### 11.6 查询 API

```text
GET /api/analysis/apis?projectId=&method=&path=&status=
GET /api/analysis/apis/:id/usages
GET /api/analysis/pages?projectId=&query=
GET /api/analysis/pages/:id/apis
GET /api/analysis/routes?projectId=&query=&linked=
GET /api/analysis/routes/:id/pages
GET /api/analysis/unresolved?projectId=&type=
POST /api/analysis/page-route-mappings
DELETE /api/analysis/page-route-mappings/:id
```

接口使用查询至少返回：

- 项目；
- HTTP 方法和标准路径；
- 页面和组件；
- 完整依赖链；
- 本地/远程路由；
- 权限和角色范围；
- 调用状态；
- 证据来源；
- 文件和行号；
- 置信度；
- 扫描/快照时间。

## 12. 前端页面

### 12.1 入口

保留 `web/src/App.vue` 首页现有“开发者模式/开发者配置”入口，接口影响分析放入开发者页面内部。进入流程调整为：

```text
首页
  -> 管理员认证
  -> 开发者工作台（无需连接服务器）
       |- 接口影响分析（无需服务器）
       |- Nginx 服务配置（使用时要求连接）
       `- Nginx 源文件（使用时要求连接）
```

当前 `openDeveloperConsole()` 会在没有 `selectedServer` 时阻止进入，并且 `DeveloperConsole.vue` 的 `server` 属性为必填。实施时需要解除这一耦合：

- `App.vue` 完成管理员认证后可直接打开开发者工作台；
- 开发者工作台接收可选的 `server`，或拆分为不依赖服务器的工作台外壳与依赖服务器的 Nginx 子模块；
- 未连接时仍可使用项目、模板、路由导入和接口查询；
- 用户点击 Nginx 相关功能时，如果未连接则在当前页面内打开服务器连接抽屉；
- 连接成功后保持当前开发者页面和当前功能，不跳回首页；
- 切换或断开服务器前继续执行现有未保存修改检查。

写操作继续复用现有管理员令牌保护。开发者工作台内顶部连接操作复用 `ServerManager.vue`，避免实现第二套服务器管理逻辑。

### 12.2 开发者页面顶部服务器操作

顶部固定展示：

- 当前服务器名称、IP 和连接状态；
- 未连接时显示主要按钮“连接服务器”；
- 已连接时显示“切换服务器”和次要操作“断开连接”；
- 接口影响分析页面中连接状态仅作提示，不阻塞操作；
- Nginx 页面未连接时展示空状态和“连接服务器”按钮，不发起任何 `/servers/:id/...` 请求。

验收时必须覆盖从未连接状态进入开发者页面、完成接口分析、再连接服务器使用 Nginx 功能的完整流程。

### 12.3 页面结构

建议新增：

```text
web/src/components/analysis/
  AnalysisHome.vue
  ProjectList.vue
  ProjectEditor.vue
  SourceScanWizard.vue
  APIExplorer.vue
  APIUsageDetail.vue
  RouteImportWizard.vue
  TemplateEditor.vue
  RouteSnapshotList.vue
  UnresolvedMappings.vue
```

### 12.4 核心交互

#### 接口查询页

- 项目筛选；
- HTTP 方法筛选；
- 接口路径模糊/精确搜索；
- 有效、条件、注释、未解析筛选；
- 展示页面、路由、权限、文件行号和证据；
- 支持复制接口标识和源码路径。

#### 路由导入向导

步骤：

1. 选择数据来源；
2. 填写在线请求或粘贴 JSON；
3. 自动匹配或手工选择模板；没有匹配模板时提示新增，并携带当前 JSON 进入模板配置；
4. 预览解析结果；
5. 查看与当前版本差异；
6. 确认生成快照；
7. 查看页面关联结果。

数据来源明确显示：

```text
在线请求 | 登录响应 JSON | 路由/权限响应 JSON
```

#### 待处理页

分类展示：

- 动态接口路径无法解析；
- 远程路由无法关联页面；
- 页面未关联任何路由；
- 模板字段解析警告；
- 重复路由；
- 注释调用。

## 13. Windows 打包程序启动可靠性

### 13.1 当前问题

`bin` 目录中的无控制台 `.exe` 存在双击后打不开、且用户看不到错误原因的问题。当前代码存在以下已知风险点：

- `internal/config/config.go` 默认固定监听 `127.0.0.1:8080`；
- `cmd/server/main.go` 在 `net.Listen` 失败时调用 `log.Fatal`；
- Windows 发布版本不显示控制台，端口占用、数据目录权限、SQLite、密钥或 WebView2 初始化错误均可能无可见反馈；
- 当前“listening”日志写在 `net.Listen` 之前，可能产生误导；
- 默认数据目录为相对路径 `./data`，双击启动时实际工作目录需要验证。

端口占用是高概率原因，但实施时必须先复现并确认，不直接把所有启动失败归因于端口。

### 13.2 排查任务

- 使用 PowerShell 启动 `.exe` 并记录退出码；
- 检查 8080 端口占用，并在占用/未占用两种情况下复现；
- 检查 `data`、`master.key` 和 SQLite 的创建权限与实际路径；
- 检查内嵌前端文件能否读取；
- 检查 WebView2 Runtime 缺失时的行为；
- 检查连续启动两个实例时的行为；
- 检查构建脚本生成的 `.exe`、图标资源和前端资源是否一致；
- 将最终根因、复现步骤和修复结果记录到任务或提交说明中。

### 13.3 目标修复方案

- 未显式设置 `ZDS_ADDRESS` 时默认绑定 `127.0.0.1:0`，由操作系统选择可用端口；
- 通过 `listener.Addr()` 获取真实端口后再生成 WebView URL；
- 如果用户显式设置了 `ZDS_ADDRESS`，绑定失败时不静默切换端口，而是清楚提示配置地址和错误原因；
- 将“listening”日志移动到 `net.Listen` 成功之后；
- 启动阶段建立滚动或受限大小的本地日志文件，至少记录版本、时间、启动阶段和脱敏错误；
- 启动失败时通过 Windows 原生错误对话框展示简明原因和日志路径；
- WebView2 不可用时明确提示安装/修复运行时，而不是直接退出；
- 数据目录改为稳定的用户可写目录，或把最终解析出的绝对路径写入日志；开发模式仍允许 `ZDS_DATA_DIR` 覆盖；
- 只有监听成功、数据库和静态资源初始化成功后才创建桌面窗口；
- 正常退出时关闭 HTTP Server 和数据库相关资源。

### 13.4 启动验收

- 8080 被占用时，默认配置的 `.exe` 仍能正常打开；
- 显式配置一个被占用端口时，用户能看到明确错误和日志位置；
- 数据目录不可写、数据库打不开、静态资源缺失和 WebView2 不可用时均有可见提示；
- 双击启动无需打开控制台；
- 日志不包含管理员密码、SSH 密码、Header、Cookie 或 Token；
- 发布构建完成后执行一次 Windows 启动冒烟测试。

## 14. UI 字体与尺寸标准化

### 14.1 当前问题

`web/src/style.css` 中存在大量 `8px`、`9px`、`10px` 和 `11px` 文本，开发者页面、说明文字、路径、状态和日志在 1280×800 窗口以及 Windows 高 DPI 缩放下可读性不足。新增接口分析页面不能继续复制这些零散字号。

### 14.2 字体层级

在全局 CSS 和 Ant Design Vue 主题中建立统一排版 Token：

```text
--font-xs:   12px  辅助说明、标签、时间
--font-sm:   14px  默认正文、表单、按钮、表格
--font-md:   16px  强调正文、小标题
--font-lg:   20px  区块标题
--font-xl:   28px  页面标题
--font-hero: 40px  首页主标题，可响应式调整
```

规则：

- 功能性文本最小为 `12px`；
- 默认正文、表单标签、输入内容、按钮和表格使用 `14px`；
- 代码、路径和日志默认使用 `13px` 等宽字体；
- 正文行高不低于 `1.5`，长说明建议 `1.6`；
- 不再为单个组件随意新增 8–11px 字号；
- 仅无阅读价值的装饰字符可以小于 12px，且不能承载状态或操作含义；
- 中文和英文混排使用现有 `Inter, PingFang SC, Microsoft YaHei` 字体栈；
- 字重、颜色和字号共同表达层级，不能仅依赖低对比度颜色。

### 14.3 控件与布局标准

- Ant Design Vue 全局基础字号设置为 `14px`；
- 输入框、选择器和普通按钮高度不低于 `40px`，主要操作建议 `44px`；
- 图标按钮可点击区域不小于 `40×40px`；
- 表格行、列表项和卡片间距使用统一 spacing token；
- 表单错误、帮助信息和状态文本不得小于 `12px`；
- 开发者顶部服务器操作、模板编辑器和接口查询页遵循同一套密度；
- 代码编辑器可以使用紧凑布局，但字号不得低于 `13px`；
- 重要内容在 1280×800 下不能依赖横向滚动才能阅读；
- 支持 Windows 100%、125% 和 150% 显示缩放。

### 14.4 改造范围

- 在 `web/src/style.css` 增加排版、行高、控件高度和间距 Token；
- 在 `web/src/App.vue` 的 Ant Design 主题中统一 `fontSize` 和相关控件 Token；
- 清理现有页面中所有低于 12px 的功能性文本；
- 统一首页、发布向导、服务器抽屉、管理员认证、开发者页面和代码编辑器；
- 新增接口影响分析页面直接使用 Token，不写散落的硬编码字号；
- 对过长路径和日志使用换行、Tooltip 或展开方式，不能通过缩小字号容纳。

### 14.5 UI 验收

- 全局不存在低于 12px 的功能性文本；
- 表单、按钮、表格和正文视觉层级一致；
- 1280×800、1920×1080 以及 125%/150% Windows 缩放下核心流程可正常使用；
- 中文文字无裁切，按钮标签不拥挤；
- 开发者页面和接口分析页面长时间阅读无明显吃力；
- 颜色对比、焦点状态和键盘操作不因字号改造退化。

## 15. ZIP 解压、自动构建性能与任务终端

### 15.1 当前问题

新建网站和更新网站上传 ZIP 后，经常长时间停留在“安全解压”或“自动构建”，用户无法判断任务仍在运行、正在下载依赖、处理大量文件，还是已经卡死。

根据当前实现，主要可观测性问题包括：

- `extractZIPSecurely()` 只在整个解压开始和结束时报告状态，没有文件数、字节数或当前文件进度；
- `runCommand()` 使用 `CombinedOutput()`，`npm ci/install` 和 `npm run build` 完成前不会把 stdout/stderr 推送到前端；
- 前端“查看任务详情”默认折叠，且只显示后端阶段摘要，不是实时命令输出；
- 当前总进度主要按阶段数量平均计算，无法准确反映大 ZIP 和长时间 npm 安装；
- npm cache、prefix 和临时目录都位于单次任务目录，任务结束即删除，重复部署可能无法有效复用依赖下载缓存；
- ZIP 中即使已经包含构建产物，只要识别到 `package.json`，当前流程仍可能进入自动安装和构建。

实施时需要分别测量上传、ZIP 打开、校验、解压、项目识别、Node 准备、npm 安装、npm 构建、产物收集和远程传输耗时，确认性能瓶颈，不能只通过增加动画掩盖慢任务。

### 15.2 后端流式任务事件

扩展现有 NDJSON 进度流，统一支持以下事件：

```json
{"type":"stage","stage":"unzip","status":"running","message":"正在安全解压"}
{"type":"progress","stage":"unzip","current":320,"total":1200,"unit":"files","loadedBytes":10485760,"totalBytes":52428800,"path":"src/app.ts"}
{"type":"command_start","stage":"build","command":"npm ci --no-audit --no-fund","cwd":"project","startedAt":"..."}
{"type":"command_output","stage":"build","stream":"stdout","text":"added 420 packages..."}
{"type":"heartbeat","stage":"build","elapsedSeconds":45,"message":"命令仍在运行，等待新的输出"}
{"type":"command_exit","stage":"build","exitCode":0,"elapsedSeconds":83}
{"type":"stage","stage":"build","status":"done","message":"构建完成"}
```

事件要求：

- `unzip` 同时报告文件数和已解压字节数，按时间节流，避免每个小文件都刷新 UI；
- `npm ci/install`、`npm run build` 使用 stdout/stderr pipe 增量读取，不再依赖 `CombinedOutput()` 才返回；
- stdout 和 stderr 保留来源标记，但按接收顺序在终端展示；
- 命令长时间没有输出时，每 5–10 秒发送 heartbeat，显示已运行时间；
- 所有阶段记录开始时间、结束时间和耗时；
- 单条日志限制长度，超长内容分块；
- 服务端保留有上限的环形日志，避免构建输出耗尽内存；
- 客户端断开、窗口关闭或任务取消时，能够终止本地子进程树并清理临时目录；
- 错误事件包含退出码、失败阶段和最后一段脱敏输出。

### 15.3 CMD 风格任务详情 UI

新建和更新共用的部署进度页增加一个默认展开、持续可见的 CMD 风格任务终端，不再把任务信息只放在折叠面板中。

建议布局：

```text
正在自动构建                         已运行 01:23
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

任务步骤               CMD · 任务详情
✓ 读取本地文件          C:\task\project> npm ci --no-audit --no-fund
✓ 安全解压              npm warn ...
● 自动构建              added 420 packages in 52s
○ 传输到服务器          C:\task\project> npm run build
○ 替换网站文件          > vite build
                        transforming (320) src/...
```

终端必须支持：

- 展示当前阶段、当前命令、工作目录的安全显示名和已运行时间；
- 实时追加 stdout、stderr、系统消息和 heartbeat；
- 不向用户展示本机临时目录完整路径中的敏感信息，可使用 `<任务目录>` 替代；
- 默认自动滚动到最新输出，用户向上滚动后暂停自动滚动并提供“回到最新”；
- 一键复制任务详情；
- stdout、warning、stderr 和系统消息有可辨识但不过度依赖颜色的样式；
- 使用第 14 节字体标准，终端字体不小于 13px；
- 日志区建议高度 260–360px，可调整或全屏查看；
- 任务失败时自动定位最后一段错误，并保留“返回修改”和“复制错误信息”；
- 任务成功后仍可查看完整任务详情和各阶段耗时。

对于无法计算精确百分比的 npm 阶段，界面应使用不确定进度状态、当前输出和持续时间，不显示虚假的固定百分比。安全解压、上传和远程传输仍使用真实字节进度。

### 15.4 性能优化任务

- 为 ZIP 校验与解压增加分阶段计时和文件/字节统计；
- 检查超大文件数量、杀毒软件扫描和慢磁盘对解压的影响；
- 解压使用合理缓冲区，并限制事件推送频率；
- 将可复用 npm 下载缓存放到稳定的数据缓存目录，任务目录仍保持隔离；
- 为持久 npm cache 设置大小上限、清理策略和“清理缓存”入口；
- 保留 npm prefix、`node_modules`、源码和输出在任务临时目录中，不能因缓存优化破坏隔离；
- 部署前显示识别结果：源码项目、已构建静态产物或无法识别；
- 默认继续自动识别，同时允许在高级选项中选择“自动构建源码”或“直接发布已有构建产物”；
- 如果 ZIP 已包含可用的 `dist/build/out/.output/public`，在不需要重新构建时允许直接选取产物；
- npm 网络慢时显示当前 registry、重试状态和网络错误，但对可能包含凭据的 URL 脱敏；
- 为依赖安装和构建设置可配置的合理超时，超时后明确提示，而不是无限等待；
- 记录各阶段耗时，供后续判断是否需要进一步优化。

### 15.5 部署任务验收

- 安全解压期间至少每 1 秒有一次进度或 heartbeat，不再长时间无反馈；
- npm 安装和构建输出能够实时显示，不需要等命令结束；
- 进度页默认可见 CMD 风格任务详情，适用于新建和更新两种模式；
- npm 60 秒无输出时仍显示命令正在运行及已运行时间；
- 大 ZIP 的文件数、字节数、当前阶段和耗时可见；
- 失败时能看到退出码和最后的有效错误输出；
- 任务完成后可以复制完整脱敏日志；
- 关闭或取消任务后不会遗留 Node/npm 子进程和本地临时目录；
- 第二次构建相同依赖项目时能复用下载缓存，并能够观察到耗时改善；
- 直接发布已有构建产物时不会误执行 npm 安装和构建。

## 16. 安全要求

### 16.1 Header 和登录响应

- `Authorization`、`Cookie`、`Set-Cookie`、Token 类 Header 不持久化；
- Gin 请求日志不得记录导入请求体；
- 错误信息必须脱敏；
- 原始登录响应默认不保存；
- 预览只显示标准化后的路由、权限和角色；
- Token、refresh token、手机号、邮箱等常见字段必须从预览日志中剔除；
- 页面离开或导入结束后清空 Header 和原始 JSON。

### 16.2 在线请求 SSRF 防护

- 只允许 `http` 和 `https`；
- 禁止 URL 中包含用户名和密码；
- 配置项目级允许域名/主机白名单；
- 禁止非白名单重定向；
- 限制 DNS 解析后目标地址；
- 设置连接和整体超时；
- 限制响应体大小；
- 默认拒绝文件协议和其他协议；
- Header 名称和值限制长度和数量。

对于需要访问内网地址的平台，必须由用户在项目白名单中明确配置，不应默认允许任意内网目标。

### 16.3 源码安全

- 沿用 ZIP 路径穿越、文件数和解压大小限制；
- 分析扫描不得执行被扫描项目的 npm 脚本；
- 不运行 `npm install`；
- 不加载项目插件；
- 扫描器只读源码；
- 任务结束删除临时目录；
- 数据库不保存完整源码，只保存关系、哈希、路径、行号和受长度限制的表达式。

## 17. 实施阶段与任务拆分

### 阶段零：开发者工作台与基础体验修复（P0）

- [x] 解除进入开发者页面对 `selectedServer` 的强制依赖；
- [x] 将开发者页面改为工作台外壳，接口分析模块无需服务器；
- [x] 在开发者页面顶部增加连接、切换和断开服务器操作；
- [x] Nginx 功能按需检查连接并展示连接引导；
- [x] 排查 `bin` 目录 `.exe` 无法打开的实际根因；
- [x] 默认使用系统分配的本地可用端口；
- [x] 增加启动日志和 Windows 可见错误对话框；
- [x] 验证稳定的数据目录和 WebView2 错误提示；
- [x] 建立全局字体、行高、控件高度和间距 Token；
- [x] 清理现有低于 12px 的功能性文字并完成高 DPI 验收。

交付结果：用户无需连接服务器即可进入开发者工作台；打包程序启动失败可诊断；现有和新增页面使用统一、可读的 UI 标准。

### 阶段零-B：部署过程可观测性与性能（P0）

- [ ] 为 ZIP 校验和解压增加文件数、字节数、当前文件和耗时事件；
- [ ] 将 npm 命令改为 stdout/stderr 流式读取；
- [ ] 增加构建 heartbeat、命令退出码和阶段耗时；
- [ ] 定义统一 NDJSON 任务事件结构；
- [ ] 在部署进度页实现默认展开的 CMD 风格任务终端；
- [ ] 支持自动滚动暂停、回到最新、复制日志和错误定位；
- [ ] 增加任务取消后的 Windows 子进程树终止和临时目录清理；
- [ ] 建立有上限、可清理的持久 npm 下载缓存；
- [ ] 增加“自动构建源码/直接发布已有产物”识别与高级选项；
- [ ] 分别测试大 ZIP、海量小文件、慢 npm 网络、构建失败和窗口关闭场景。

交付结果：新建和更新任务在解压、安装和构建期间持续提供真实反馈，用户可以通过 CMD 任务详情判断当前工作、耗时和失败原因。

### 阶段一：数据模型和手工 JSON 导入（P0）

- [x] 新增分析项目、模板、快照、路由和权限模型（映射模型随源码关联阶段补充）；
- [x] 注册 GORM AutoMigrate；
- [x] 实现简单点路径读取器和候选字段读取器；
- [x] 实现树形路由递归标准化；
- [x] 实现权限字符串/数组标准化；
- [ ] 实现模板预览、保存、复制、导入和导出；
- [x] 实现从 TypeScript `interface`、`type` 和实体类生成表格化模板建议（首版）；
- [ ] 展示 TypeScript 字段推断置信度、歧义候选和待确认项；
- [ ] 实现项目默认模板、项目模板和全局模板的顺序匹配；
- [x] 无匹配模板时明确提示新增，并在当前会话保留 JSON；
- [ ] 新模板保存后返回导入流程并自动重新解析；
- [x] 实现“登录响应 JSON”和“路由响应 JSON”导入；
- [ ] 实现快照预览、确认、激活和差异统计；
- [x] 实现项目管理、模板配置和路由导入基础页面；
- [x] 确保不保存登录 Token 和原始响应。

交付结果：不依赖任何远程请求，用户可以粘贴 JSON，通过模板得到标准路由和权限快照。

### 阶段二：在线 Header 请求（P0）

- [ ] 实现项目级目标主机白名单；
- [ ] 实现 GET/POST、Header JSON 和可选 Body JSON；
- [ ] 增加请求超时、响应大小、重定向和协议限制；
- [ ] 跳过敏感请求体日志；
- [ ] 在线响应复用模板预览和快照流程；
- [ ] 验证 Header 不进入数据库、日志和错误信息。

交付结果：登录后可再次请求路由接口的平台可以通过 Header 在线获取。

### 阶段三：源码静态扫描（P0）

- [ ] 新建独立分析上传会话；
- [ ] 复用安全文件路径和 ZIP 解压逻辑；
- [ ] 搭建并打包 Node 扫描器；
- [ ] 识别 Vue/TS/JS 文件、别名和项目根目录；
- [ ] 解析请求调用、API 方法和 import/export；
- [ ] 构建组件、Hook、Store、Service 依赖图；
- [ ] 解析本地路由并识别页面；
- [ ] 标准化接口方法和路径；
- [ ] 保存扫描结果并清理源码；
- [ ] 实现扫描进度、错误和警告界面。

交付结果：可以从源码得到“接口 -> 代码单元 -> 页面 -> 本地路由”。

### 阶段四：远程路由关联、权限和注释（P0）

- [ ] 实现 `componentKey` 标准化；
- [ ] 自动关联导入路由和源码页面；
- [ ] 实现待关联列表和人工映射；
- [ ] 提取常见权限/角色/功能开关条件；
- [ ] 扫描 JS/TS/Vue 注释；
- [ ] 将注释调用和注释组件引用标记为 `commented`；
- [ ] 实现多角色快照并集视图；
- [ ] 确保人工映射不被自动任务覆盖。

交付结果：覆盖远程路由、权限隐藏、条件展示和注释代码场景。

### 阶段五：查询和影响分析（P0）

- [ ] 实现接口、页面和路由双向查询 API；
- [ ] 实现接口搜索页和使用详情；
- [ ] 展示最短依赖链；
- [ ] 支持有效、条件、注释和未解析筛选；
- [ ] 展示来源、置信度、文件行号和数据时间；
- [ ] 实现接口变更影响摘要；
- [ ] 完善空状态、错误状态和导入/扫描结果提示。

### 阶段六：后续增强（P1）

- [ ] Playwright/Cypress 运行时请求采集；
- [ ] Git commit 和源码平台链接；
- [ ] CI 扫描结果上传；
- [ ] 接口新增/删除差异报告；
- [ ] OpenAPI 接口目录同步；
- [ ] 负责人和通知机制；
- [ ] 更复杂的平台专用解析适配器。

## 18. 测试要求

### 18.1 Go 单元测试

- 点路径读取：对象、根数组、缺失字段和类型错误；
- 候选字段回退；
- 树形菜单递归；
- 权限字符串和数组；
- 启用状态映射；
- 重复路由去重；
- 快照事务和激活；
- 页面路由匹配优先级；
- 接口路径标准化；
- Header 和错误脱敏；
- SSRF 白名单、重定向、超时和响应体限制。
- ZIP 解压进度的文件数和字节数统计；
- 命令 stdout/stderr 分流、退出码和 heartbeat；
- 日志环形缓冲和敏感信息脱敏；
- 取消任务后的子进程终止和临时目录清理；
- npm 缓存路径、大小限制和清理策略。

### 18.2 扫描器测试样例

至少覆盖：

- Vue Options API 和 Composition API；
- Vue 模板中的注释组件；
- React TSX 条件渲染；
- API 方法二次封装；
- Hook/Store 间接调用；
- 动态 import 路由；
- 本地静态路由；
- 动态 URL；
- 被注释的接口调用；
- 同一公共组件被多个页面引用；
- `@` 和自定义 alias。

### 18.3 API 集成测试

- 项目 CRUD；
- 模板预览和保存；
- 登录响应导入；
- 路由响应导入；
- 在线请求成功和受限失败；
- 快照差异和激活；
- 上传、扫描、清理；
- 接口反查页面；
- 页面反查接口；
- 人工映射创建和删除；
- 管理员令牌校验。
- 部署 NDJSON 流包含解压进度、命令输出、heartbeat 和耗时；
- 新建与更新模式使用相同的任务事件协议；
- 构建失败能够返回退出码和脱敏的末尾日志；
- 客户端断开或取消任务后执行清理。

### 18.4 前端验收测试

- JSON 格式错误能定位；
- 模板路径错误有明确提示；
- 没有任何匹配模板时显示“新增模板”入口，而不是普通解析失败；
- 从导入流程新增模板后能够返回原流程，且无需再次粘贴 JSON；
- 未连接服务器时可以完成管理员认证并进入开发者工作台；
- 在开发者工作台顶部连接服务器后可以直接使用 Nginx 功能；
- 断开服务器不影响接口分析项目和查询状态；
- 默认端口场景、端口占用场景和启动错误提示通过 Windows 冒烟测试；
- 功能性文本不小于 12px，并通过 125% 和 150% 显示缩放检查；
- 新建和更新上传 ZIP 后，CMD 任务详情默认可见并实时追加输出；
- 安全解压显示文件/字节进度，自动构建显示当前命令和持续时间；
- 用户向上查看旧日志时不会被强制拉回底部；
- 失败时自动突出最后的错误内容，并能复制脱敏任务日志；
- 大 JSON 不阻塞页面；
- Header 输入默认密码样式或可切换显示；
- 页面离开后敏感输入清空；
- 扫描与导入过程有进度；
- 失败不会覆盖当前快照；
- 注释调用默认不计入有效数量；
- 无路由页面仍可通过接口查询找到。

## 19. MVP 验收标准

以下条件全部满足才视为 MVP 完成：

1. 无需连接服务器即可完成管理员认证并进入开发者工作台；
2. 开发者页面顶部可以连接、切换和断开服务器，接口分析功能不受连接状态限制；
3. 打包 `.exe` 在默认端口被占用时仍可打开，其他启动失败有可见错误和日志；
4. 全局功能性文本不小于 12px，并通过 Windows 高 DPI 验收；
5. 新建和更新的解压、安装及构建过程持续显示真实进度或 heartbeat；
6. 部署进度页默认展示 CMD 风格任务详情，并实时输出命令日志、耗时和失败原因；
7. 可以创建一个不依赖 SSH 服务器的分析项目；
8. 可以粘贴登录响应 JSON，通过通用模板解析路由、权限和角色；
9. 可以粘贴独立路由响应 JSON，并复用同一解析流程；
10. 可以携带临时 Header 由后端请求白名单内的路由接口；
11. Header、Token 和原始登录响应不会被持久化或输出到日志；
12. 可以保存、预览、复制、导入和导出简单通用模板；
13. 当现有模板均不匹配时，系统会提示新增模板，携带当前 JSON 进入配置，并在保存后返回继续导入；
14. 可以生成不可变路由快照，失败导入不影响当前版本；
15. 可以上传 Vue/TS/JS 项目并扫描接口和依赖关系；
16. 可以识别本地路由，也可以关联导入的远程路由；
17. 权限隐藏或条件渲染的页面仍会被收录并标记条件；
18. 注释中的调用或组件引用会作为 `commented` 单独展示；
19. 输入接口方法和路径能查到项目、页面、路由、权限、源码位置和证据；
20. 输入页面或路由能反查接口；
21. 无法关联的路由、页面和动态接口不会丢失，统一进入待处理列表；
22. 扫描后临时源码被清理，SQLite 不保存完整源码。

## 20. 实施注意事项和风险

### 20.1 单二进制与 Node 扫描器

AST 扫描使用 Node 最成熟，但当前产品强调单二进制。实现时需要把扫描器 bundle 和便携 Node 运行时的分发方式纳入构建脚本，确保发布版不要求用户额外安装依赖。不得在用户项目中执行 `npm install` 或任意脚本。

### 20.2 远程数据完整性

登录响应通常只代表当前账号或角色可见内容。界面和查询结果必须持续展示数据范围，不得将角色范围快照误称为全量。

### 20.3 静态分析准确率

动态路径、运行时注册组件、字符串拼接和跨包依赖可能无法完全解析。系统应提供证据和置信度，而不是给出绝对结论；无法解析的结果必须保留。

### 20.4 数据规模

依赖图和调用关系可能快速增长。SQLite 表需要针对项目、扫描、接口方法/路径、页面和路由路径建立索引；查询 API 必须分页，扫描结果替换应使用事务和批量插入。

### 20.5 与现有改动隔离

当前工作区的 `internal/api/nginx.go` 已存在未提交修改。实现本需求时应避免触碰或覆盖该文件中的现有改动，新增功能优先放在独立文件和独立模块中。

## 21. 推荐首个可演示切片

第一轮开发先完成以下闭环：

```text
双击启动 .exe（默认端口冲突时仍可启动）
  -> 管理员认证后进入开发者工作台（无需连接服务器）
  -> 创建分析项目
  -> 粘贴登录响应 JSON
  -> 使用通用模板预览并生成路由快照
  -> 上传一个 Vue 项目 ZIP/文件夹
  -> 扫描 API 方法和页面引用
  -> 按 componentKey 关联远程路由
  -> 输入接口路径查看页面、路由和权限
  -> 在开发者页面顶部连接服务器
  -> 使用现有 Nginx 开发者功能
```

首个切片暂时只要求 Vue 3 + TypeScript、统一 API 目录和常见动态路由结构。闭环验证通过后，再扩展 React、复杂调用链、多角色合并和注释组件传播。
