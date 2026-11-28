import { expect, test } from '@playwright/test'

const cases = [
  { state: 'repair', width: 1360, height: 900, selector: '[data-rpa-repair-view="true"]' },
  { state: 'sessions', width: 1100, height: 720, selector: '[data-rpa-assistant-sessions="true"]' },
  { state: 'applying', width: 1280, height: 720, selector: '[data-rpa-assistant-dock="true"]' },
  { state: 'applying', width: 1600, height: 1000, selector: '[data-rpa-assistant-ghost-layer="true"]' },
  { state: 'settings', width: 900, height: 560, selector: '[aria-labelledby="ai-provider-policy"]' },
] as const

for (const item of cases) {
  test(`repair release ${item.state} ${item.width}x${item.height}`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width: item.width, height: item.height })
    await page.goto(`/?rpaAssistantFixture=1&assistantState=${item.state}`)
	if (item.state === 'applying') {
	  await page.getByRole('button', { name: 'Create' }).click()
	  await page.getByRole('button', { name: 'Generate' }).click()
	}
    const surface = page.locator(item.selector)
    await expect(surface).toBeVisible()
    await surface.scrollIntoViewIfNeeded()
    const box = await surface.boundingBox()
    expect(box).not.toBeNull()
    expect(box!.x).toBeGreaterThanOrEqual(0)
    expect(box!.y).toBeGreaterThanOrEqual(0)
    expect(box!.x + box!.width).toBeLessThanOrEqual(item.width + 1)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
	await expectNoClippedCommands(page)
	await expect(page.locator('body')).not.toContainText(/fixture-secret-canary|authorization:\s*bearer|api_key/i)
    const screenshot = await page.screenshot({ path: testInfo.outputPath(`${item.state}-${item.width}x${item.height}.png`), fullPage: false })
    expect(new Set(screenshot).size).toBeGreaterThan(16)
    if (item.state === 'applying') {
      await expect(page.locator('[data-testid="fixture-canvas"]')).toBeVisible()
      const ghost = page.locator('[data-rpa-assistant-ghost-layer="true"]')
      await expect(ghost).toBeVisible()
      expect(await ghost.evaluate(element => element.getBoundingClientRect().width * element.getBoundingClientRect().height)).toBeGreaterThan(0)
      const canvas = page.locator('[data-testid="fixture-canvas"]')
      await expect(canvas).toContainText('Start')
      await expect(canvas).toContainText('Extract title')
      const canvasScreenshot = await canvas.screenshot()
      expect(new Set(canvasScreenshot).size).toBeGreaterThan(16)
      const dock = page.locator('[data-rpa-assistant-dock="true"]')
      if (await dock.isVisible()) expect(await elementsOverlap(canvas, dock)).toBe(false)
    }
    if (item.state === 'repair') {
      await expect(page.getByRole('button', { name: '完整重跑' })).toBeVisible()
      await expect(page.getByRole('button', { name: '从安全 checkpoint 继续' })).toBeVisible()
    }
    if (item.state === 'sessions') await expect(page.getByText('Repair controlled fixture')).toBeVisible()
    if (item.state === 'settings') await expect(page.getByRole('button', { name: '清除助手历史' })).toBeVisible()
  })
}

async function expectNoClippedCommands(page: import('@playwright/test').Page) {
  const clipped = await page.locator('button, [role="button"]').evaluateAll(elements => elements.filter(element => {
    const html = element as HTMLElement
    if (getComputedStyle(html).display === 'none') return false
    return html.scrollWidth > html.clientWidth + 1 || html.scrollHeight > html.clientHeight + 1
  }).map(element => (element as HTMLElement).innerText || element.getAttribute('aria-label') || 'unnamed'))
  expect(clipped).toEqual([])
}

async function elementsOverlap(left: import('@playwright/test').Locator, right: import('@playwright/test').Locator) {
  const leftBox = await left.boundingBox()
  const rightBox = await right.boundingBox()
  if (!leftBox || !rightBox) return true
  return leftBox.x < rightBox.x + rightBox.width && leftBox.x + leftBox.width > rightBox.x
    && leftBox.y < rightBox.y + rightBox.height && leftBox.y + leftBox.height > rightBox.y
}
