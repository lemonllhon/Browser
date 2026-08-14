// 代理池三个主列表共用卡片剩余空间；表格只在这个动态视口内滚动。
// min-h-0 允许 flex 子项真正收缩，窗口高度变化时由外层卡片重新分配高度。
export const PROXY_POOL_TABLE_VIEWPORT_CLASS = 'min-h-0 min-w-0 flex-1 overscroll-contain [overflow-anchor:none] [scrollbar-gutter:stable]'
