import {
  ArrowLeft, ArrowLeftRight, Bell, Blocks, Bot, Braces, Clipboard as ClipboardIcon,
  Code2, Cookie, Database, Download, Eraser, Eye, FileText, FileUp, GitBranch,
  Globe2, History, Keyboard, Link2, Mail, Smartphone, MessageSquare, MousePointer2, Package,
  Play, Power, Repeat2, RotateCw, ScrollText, SlidersHorizontal, Sparkles, Square,
  Table2, Timer, Trash2, UploadCloud, Variable, Workflow, X, Scissors, type LucideIcon,
} from 'lucide-react'
import type { RpaNodeIconKey } from './nodeViewRegistry'

const icons: Record<string, LucideIcon> = {
  'text-split': Scissors,
  trigger: Play, 'execute-workflow': Workflow, delay: Timer, 'export-data': Download,
  webhook: Link2, 'blocks-group': Blocks, 'block-package': Package, clipboard: ClipboardIcon,
  email: Mail, 'sms-verification': Smartphone, 'random-generator': Sparkles, 'wait-connections': ArrowLeftRight,
  notification: Bell, note: MessageSquare, 'workflow-state': SlidersHorizontal,
  'parameter-prompt': Sparkles, 'active-tab': Square, 'new-tab': Globe2,
  'switch-tab': ArrowLeftRight, 'new-window': Square, 'go-back': ArrowLeft,
  'forward-page': History, 'close-tab': X, 'take-screenshot': Square,
  'browser-event': Bell, 'handle-dialog': MessageSquare, 'handle-download': FileUp,
  'reload-tab': RotateCw, 'tab-url': Link2, cookie: Cookie, 'reset-browser-data': Eraser,
  'event-click': MousePointer2, 'get-text': FileText, 'element-scroll': ScrollText,
  link: Link2, 'attribute-value': Braces, forms: Keyboard, 'javascript-code': Code2,
  'trigger-event': Sparkles, 'switch-to': Blocks, 'upload-file': UploadCloud,
  'hover-element': MousePointer2, 'save-assets': Download, 'press-key': Keyboard,
  'create-element': Code2, 'repeat-task': Repeat2, conditions: GitBranch,
  'element-exists': Eye, 'while-loop': RotateCw, 'loop-data': Table2,
  'loop-elements': Repeat2, 'loop-breakpoint': Power, 'insert-data': Database,
  'delete-data': Trash2, 'log-data': FileText, 'slice-variable': Variable,
  'increase-variable': Variable, 'regex-variable': Braces, 'data-mapping': GitBranch,
  'sort-data': Table2, 'ai-agent': Bot,
}

export function rpaNodeIcon(iconKey: RpaNodeIconKey): LucideIcon {
  return icons[iconKey] || Blocks
}
