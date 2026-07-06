import { createI18n } from 'vue-i18n'

const messages = {
  en: {
    nav: {
      servers: 'Servers', nginx: 'Nginx', deploy: 'Deploy', selected: 'Connected', disconnect: 'Disconnect',
      adminPassword: 'Admin Token', createAdminPassword: 'First-run admin setup', enterPassword: 'Enter admin password as token',
      minimumPassword: 'At least 8 characters', createAdmin: 'Create administrator', logout: 'Clear token',
      checkingPassword: 'Validating token…', adminLoggedIn: 'Source Files unlocked', loginRequired: 'Token required for Source Files',
      setupRequired: 'Create an admin password to continue', passwordLength: 'Use at least 8 characters',
      adminCreated: 'Administrator password created', loginSuccess: 'Administrator login successful'
    },
    guide: {
      open: 'Getting started', dialogTitle: 'Welcome to Zero DevOps', previous: 'Back', next: 'Next', finish: 'Start using', skip: 'Skip guide',
      welcome: {
        title: 'Manage websites without memorizing commands',
        text: 'This application brings server websites, releases, and configuration checks into one visual workspace.',
        tip: 'Your first task is simply: add a server, connect it, then choose the website you want to manage.'
      },
      server: {
        title: 'Add the server that hosts your website',
        text: 'Open Servers and select Add server. Enter the address, connection port, username, and password supplied by your technical team.',
        tip: 'The saved connection password is encrypted. It is never displayed again or included as plain text in exports.'
      },
      connect: {
        title: 'Connect before managing a website',
        text: 'Click Connect beside a server. After the connection succeeds, the application automatically reads the website list.',
        tip: 'If connection fails, first confirm the address, account, password, and whether the server is reachable.'
      },
      services: {
        title: 'Identify websites from the service list',
        text: 'Each row shows the website port, file location, project title, and whether requests are forwarded to another application.',
        tip: 'Use the port or project title to locate the website. Configuration code is available when deeper inspection is needed.'
      },
      deploy: {
        title: 'Create a website or replace its files',
        text: 'New service creates a new website entry. Replace build only updates files for an existing website and does not change or restart its configuration.',
        tip: 'ZIP projects are built locally in a temporary folder. Only the final website files are sent to the server.'
      },
      admin: {
        title: 'Unlock advanced editing when needed',
        text: 'The administrator password only unlocks sensitive source-file editing. Everyday viewing, connection, and release work remain straightforward.',
        tip: 'Keep the password with the responsible owner. Do not share it in chat or documents.'
      },
      settings: {
        title: 'Language and help are always available',
        text: 'Switch between Chinese and English here. Use Getting started at any time to replay this tour.',
        tip: 'Your language and completed-guide preference are remembered on this computer.'
      },
      safety: {
        title: 'Check before applying configuration changes',
        text: 'After editing configuration, click Check. Reload Config is available only when the check succeeds.',
        tip: 'Replacing website files does not require a configuration check or reload.'
      }
    },
    common: { actions: 'Actions', cancel: 'Cancel', remove: 'Remove', loading: 'Loading', none: 'None', edit: 'Edit', save: 'Save' },
    server: {
      title: 'Servers', subtitle: 'Your Nginx hosts in one quiet place.', add: 'Add server', import: 'Import Excel', export: 'Export',
      ip: 'IP address', port: 'SSH port', user: 'Username', password: 'Password', connect: 'Connect', connected: 'SSH connected',
      disconnected: 'SSH disconnected', saved: 'Server saved', removed: 'Server removed', empty: 'No servers yet', confirmRemove: 'Remove {ip}?',
      connectedSynced: 'SSH connected; synchronized {count} Nginx services', syncFailed: 'configuration synchronization failed',
      importResult: 'Imported {imported}; skipped {skipped}', validRequired: 'Enter valid server details'
    },
    nginx: {
      title: 'Nginx services', subtitle: 'Live configuration discovered from {ip}.', newService: 'New service', port: 'Port',
      root: 'Root path', proxy: 'Reverse proxy', enabled: 'Enabled', config: 'Config code', editRoot: 'Edit root',
      empty: 'No server blocks found', editTitle: 'Edit root path', editWarning: 'Only the root directive will change. Configuration is tested before reload.',
      validateSave: 'Save root', updated: 'Root updated; run Check before reloading', serviceList: 'Service List', sourceFiles: 'Source Files',
      reset: 'Reset', save: 'Save', selectFile: 'Select a configuration file', fileSaved: 'Configuration saved; run Check before reloading',
      validationResult: 'Nginx command feedback', reloadBlocked: 'Not executed', check: 'Check', reloadConfig: 'Reload Config',
      checkPassed: 'Nginx configuration check passed', checkFailed: 'Nginx configuration check failed', reloadComplete: 'Nginx reloaded successfully',
      projectTitle: 'Project title', untitledProject: 'HTML project (no title)', editProjectTitle: 'Edit project title', titleUpdated: 'Project title updated'
    },
    deploy: {
      title: 'Deploy service', subtitle: 'Create an Nginx service or refresh its existing build.', operation: 'Operation',
      create: 'New service', replace: 'Replace build only', listenPort: 'Listen port', root: 'Existing root path',
      proxies: 'Reverse proxies', addRule: 'Add rule', artifacts: 'Build artifacts', drop: 'Drop a ZIP or static files here',
      zipHint: 'ZIP projects are extracted and built in an isolated local temporary workspace.', createDeploy: 'Create & deploy', replaceBuild: 'Replace build',
      zipAutoDeploy: 'ZIP will be automatically built and deployed.',
      createCompleteTitle: 'Service created', createCompleteMessage: 'The new service was created successfully.', returnToServices: 'View Nginx services',
      replaceComplete: 'Replaced successfully, please visit the site in your browser',
      orFolder: 'Or select an entire local folder', chooseFolder: 'Choose folder', folderSelected: '{count} folder files selected',
      subFilesOnly: 'Sub-files/Folders Only',
      progressTitle: 'Deployment progress', close: 'Close',
      localProgress: 'Local upload progress', remoteProgress: 'Remote SFTP transfer progress', localShort: 'Local', remoteShort: 'Remote',
      transferFailed: 'File transfer failed',
      stage: { upload: 'Upload to application', remote_upload: 'Transfer final output to remote server', unzip: 'Unzip locally', build: 'Local install & build', publish: 'Publish final files' },
      chooseFile: 'Choose at least one artifact', duplicatePort: 'This port is already configured', existingFiles: 'The root path contains files. Deployment will replace them.',
      existingTitle: 'Existing files', rootFile: 'Root path points to a file', complete: 'Deployment complete',
      preview: 'Latest scanned service', previewHint: 'Reference from the most recent Nginx scan', noPreview: 'No existing Nginx service was found.',
      proxyOn: 'Proxy enabled', proxyOff: 'No proxy', existingService: 'Existing service', selectExisting: 'Select a service to update',
      selectReference: 'Select a parsed Nginx service for reference',
      selectExistingRequired: 'Select an existing Nginx service before uploading artifacts'
    },
    language: 'Language'
  },
  zh: {
    nav: {
      servers: '服务器', nginx: 'Nginx 配置', deploy: '部署', selected: '已连接', disconnect: '断开连接',
      adminPassword: '管理员令牌', createAdminPassword: '首次管理员设置', enterPassword: '输入管理员密码作为令牌',
      minimumPassword: '至少 8 个字符', createAdmin: '创建管理员', logout: '清除令牌',
      checkingPassword: '正在验证令牌…', adminLoggedIn: '源文件已解锁', loginRequired: '查看源文件需要令牌',
      setupRequired: '请先创建管理员密码', passwordLength: '密码至少需要 8 个字符',
      adminCreated: '管理员密码已创建', loginSuccess: '管理员登录成功'
    },
    guide: {
      open: '新手引导', dialogTitle: '欢迎使用 Zero DevOps', previous: '上一步', next: '下一步', finish: '开始使用', skip: '跳过引导',
      welcome: {
        title: '不记命令，也能管理网站',
        text: '这个软件把服务器上的网站、版本发布和配置检查集中到了一个可视化工作台中。',
        tip: '最常用的流程只有三步：添加服务器、连接服务器、选择要管理的网站。'
      },
      server: {
        title: '先添加网站所在的服务器',
        text: '进入“服务器”，点击“添加服务器”，填写技术人员提供的服务器地址、连接端口、用户名和密码。',
        tip: '连接密码会加密保存，之后不会在界面或导出文件中以明文展示。'
      },
      connect: {
        title: '连接后才能管理网站',
        text: '点击服务器右侧的“连接”。连接成功后，软件会自动读取这台服务器上的网站列表。',
        tip: '连接失败时，请先确认服务器地址、账号、密码以及网络是否可访问。'
      },
      services: {
        title: '在服务列表中找到目标网站',
        text: '每一行会显示网站端口、文件位置、项目标题，以及请求是否转发给其他应用。',
        tip: '通常可以通过端口或项目标题找到目标网站，需要深入查看时再打开配置代码。'
      },
      deploy: {
        title: '新建网站或替换网站文件',
        text: '“新建服务”会创建一个新网站；“仅替换构建产物”只更新已有网站的文件，不修改也不重启网站配置。',
        tip: 'ZIP 项目只在本机临时目录中构建，服务器最终只会收到可以直接访问的网站文件。'
      },
      admin: {
        title: '需要时再解锁高级编辑',
        text: '管理员密码只用于解锁敏感的源文件编辑。日常查看、连接和发布操作仍然保持简单。',
        tip: '请由负责人保管管理员密码，不要在聊天或文档中传播。'
      },
      settings: {
        title: '随时切换语言和重新学习',
        text: '这里可以切换中文与英文。任何时候点击“新手引导”，都可以重新播放本次漫游。',
        tip: '语言和是否完成引导的设置会保存在当前电脑上。'
      },
      safety: {
        title: '配置变更先检查，再应用',
        text: '编辑配置后先点击“检查”。只有检查通过，“重新加载配置”按钮才可以使用。',
        tip: '仅替换网站文件时，不需要检查或重新加载配置。'
      }
    },
    common: { actions: '操作', cancel: '取消', remove: '删除', loading: '加载中', none: '无', edit: '编辑', save: '保存' },
    server: {
      title: '服务器', subtitle: '在一个简洁的界面中管理所有 Nginx 主机。', add: '添加服务器', import: '导入 Excel', export: '导出',
      ip: 'IP 地址', port: 'SSH 端口', user: '用户名', password: '密码', connect: '连接', connected: 'SSH 已连接',
      disconnected: 'SSH 已断开', saved: '服务器已保存', removed: '服务器已删除', empty: '暂无服务器', confirmRemove: '确定删除 {ip} 吗？',
      connectedSynced: 'SSH 已连接，已同步 {count} 个 Nginx 服务', syncFailed: '配置同步失败',
      importResult: '已导入 {imported} 条，跳过 {skipped} 条', validRequired: '请输入有效的服务器信息'
    },
    nginx: {
      title: 'Nginx 服务', subtitle: '从 {ip} 实时读取的配置。', newService: '新建服务', port: '端口',
      root: '根目录', proxy: '反向代理', enabled: '已启用', config: '配置代码', editRoot: '编辑根目录',
      empty: '未找到 server 配置块', editTitle: '编辑根目录', editWarning: '只会修改 root 指令，并在重新加载前校验配置。',
      validateSave: '保存根目录', updated: '根目录已更新，请先检查再重新加载', serviceList: '服务列表', sourceFiles: '源文件',
      reset: '重置', save: '保存', selectFile: '请选择配置文件', fileSaved: '配置已保存，请先检查再重新加载',
      validationResult: 'Nginx 命令反馈', reloadBlocked: '未执行', check: '检查', reloadConfig: '重新加载配置',
      checkPassed: 'Nginx 配置检查通过', checkFailed: 'Nginx 配置检查失败', reloadComplete: 'Nginx 已成功重新加载',
      projectTitle: '项目标题', untitledProject: 'HTML 项目（无标题）', editProjectTitle: '编辑项目标题', titleUpdated: '项目标题已更新'
    },
    deploy: {
      title: '部署服务', subtitle: '创建 Nginx 服务或更新已有构建产物。', operation: '操作类型',
      create: '新建服务', replace: '仅替换构建产物', listenPort: '监听端口', root: '现有根目录',
      proxies: '反向代理', addRule: '添加规则', artifacts: '构建产物', drop: '拖入 ZIP 或静态文件',
      zipHint: 'ZIP 项目会在隔离的本机临时目录中解压并构建。', createDeploy: '创建并部署', replaceBuild: '替换构建产物',
      zipAutoDeploy: 'ZIP 将自动构建并部署。',
      createCompleteTitle: '服务创建完成', createCompleteMessage: '新服务已成功创建。', returnToServices: '查看 Nginx 服务',
      replaceComplete: '替换成功，请在浏览器中访问站点',
      orFolder: '或选择整个本地文件夹', chooseFolder: '选择文件夹', folderSelected: '已选择文件夹中的 {count} 个文件',
      subFilesOnly: '仅上传子文件/文件夹',
      progressTitle: '部署进度', close: '关闭',
      localProgress: '本地上传进度', remoteProgress: '远程 SFTP 传输进度', localShort: '本地', remoteShort: '远程',
      transferFailed: '文件传输失败',
      stage: { upload: '上传到应用程序', remote_upload: '将最终产物传输到远程服务器', unzip: '本机解压', build: '本机安装依赖并构建', publish: '发布最终文件' },
      chooseFile: '请至少选择一个文件', duplicatePort: '该端口已被配置', existingFiles: '根目录中已有文件，部署将替换这些文件。',
      existingTitle: '已有文件', rootFile: '根目录指向了一个文件', complete: '部署完成',
      preview: '最近扫描的服务', previewHint: '来自最近一次 Nginx 扫描的参考信息', noPreview: '未找到已有的 Nginx 服务。',
      proxyOn: '已启用代理', proxyOff: '无代理', existingService: '已有服务', selectExisting: '请选择需要更新的服务',
      selectReference: '选择一个已解析的 Nginx 服务作为参考',
      selectExistingRequired: '上传构建产物前，请先选择一个已有的 Nginx 服务'
    },
    language: '语言'
  }
}

const saved = localStorage.getItem('locale')
export const i18n = createI18n({
  legacy: false,
  locale: saved || (navigator.language.toLowerCase().startsWith('zh') ? 'zh' : 'en'),
  fallbackLocale: 'en',
  messages,
})
