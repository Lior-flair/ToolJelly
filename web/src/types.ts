export interface Server {
  nginxMode?: string
  nginxContainer?: string
  connected?: boolean
  environment: string
  note: string
  lastConnected?: string
  id: number
  name: string
  ip: string
  port: number
  username: string
  createdAt: string
}

export interface NginxBlock {
  hostPort?: number
  container?: string
  readOnly?: boolean
  file: string
  index: number
  listenPort: number
  rootPath: string
  hasProxy: boolean
  proxyLocation?: string
  proxyPass?: string
  proxyLocations?: ProxyLocation[]
  raw: string
  htmlProject: boolean
  projectTitle?: string
  titlePath?: string
}

export interface ProxyLocation {
  location: string
  proxyPass: string
  raw: string
}

export interface NginxConfigFile {
  readOnly?: boolean
  path: string
  content: string
}
