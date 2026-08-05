import {projectConfig} from './project.config'
import {PROJECT_GITHUB_URL} from './links'

export type ProfileIconKey =
  | 'book-open'
  | 'globe'
  | 'message-square'
  | 'github'
  | 'mail'
  | 'external-link'

export interface ProfileChannelConfig {
  name: string
  description: string
  detail: string
  href?: string
  icon?: ProfileIconKey
}

export interface AuthorProfileConfig {
  name: string
  initial: string
  title: string
  bio: string
  location: string
  joinDate: string
  email: string
  website: string
  github: string
  skills: string[]
  channels: ProfileChannelConfig[]
}

export interface ProjectProfileActionConfig {
  label: string
  href: string
  icon: ProfileIconKey
}

export interface ProjectProfileConfig {
  name: string
  introBadge: string
  introText: string
  techStack: string[]
  description: string
  actions: ProjectProfileActionConfig[]
}

export interface RemoteAuthorSourceConfig {
  authorURL: string
  timeoutMs: number
}

export interface ProfilePageLocalConfig {
  remoteAuthor: RemoteAuthorSourceConfig
  defaultAuthor: AuthorProfileConfig
  project: ProjectProfileConfig
}

export const profilePageConfig: ProfilePageLocalConfig = {
  remoteAuthor: {
    // 留空时直接使用本地默认资料；需要远程作者页时再替换为真实地址。
    // https://static.antblack.de/profile/author.json
    // https://raw.githubusercontent.com/<user>/<repo>/main/author.json
    authorURL: '',
    timeoutMs: 1000,
  },
  defaultAuthor: {
    name: 'Lemon-指纹浏览器',
    initial: 'L',
    title: '全栈开发工程师',
    bio: '步履不停，热爱不止',
    location: '中国',
    joinDate: '2017',
    email: 'lemon@lemon.vin',
    website: 'https://browser.lemon.vin',
    github: 'https://github.com/lemon-casino',
    skills: ['Java', 'Vue','React', 'TypeScript', 'Node.js', 'Go','Docker'],
    channels: [
      {
        name: 'Browser',
        description: '指纹浏览器',
        detail: 'browser.lemon.vin',
        href: 'https://browser.lemon.vin',
        icon: 'book-open',
      },{
        name: 'Monitor',
        description: '监控面板',
        detail: 'install.lemon.vin',
        href: 'https://install.lemon.vin',
        icon: 'globe',
      },
      {
        name: 'Nodes',
        description: '售卖系统',
        detail: 'teamnode.lemon.vin',
        href: 'https://teamnode.lemon.vin',
        icon: 'globe',
      }  ,
      {
        name: 'Mail',
        description: '邮箱系统',
        detail: 'mail.lemon.vin',
        href: 'https://mail.lemon.vin',
        icon: 'mail',
      }
    ],
  },
  project: {
    name: projectConfig.name,
    introBadge: projectConfig.name,
    introText: '是一个面向多账号隔离、代理绑定和资源流转管理的桌面浏览器软件',
    techStack: ['Wails', 'React', 'TypeScript'],
    description: '项目当前聚焦浏览器实例隔离、代理池配置、浏览器内核管理、标签检索和快捷启动等核心能力，适合跨境电商、社媒运营、本地测试以及需要统一管理浏览器环境的团队场景。',
    actions: [
      {
        label: '下载发布版',
        href: PROJECT_GITHUB_URL,
        icon: 'globe',
      },
    ],
  },
}

export default profilePageConfig
