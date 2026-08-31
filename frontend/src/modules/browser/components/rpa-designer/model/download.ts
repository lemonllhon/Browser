export function downloadJsonFile(fileName: string, value: unknown) {
  downloadTextFile(fileName, JSON.stringify(value, null, 2), 'application/json;charset=utf-8')
}

export function downloadTextFile(fileName: string, data: string, contentType: string) {
  const blob = new Blob([data], { type: contentType })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = fileName
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}

export function sanitizeFileSegment(value: string): string {
  return value.replace(/[\\/:*?"<>|]+/g, '-').slice(0, 80) || 'log'
}
