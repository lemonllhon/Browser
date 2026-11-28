import { expect, test } from '@playwright/test'

const states = ['unconfigured', 'context', 'clarification', 'generating', 'patch', 'validation-failure', 'stale', 'applying', 'applied', 'cancelled'] as const
const viewports = [
  { width: 1360, height: 900 },
  { width: 1100, height: 720 },
  { width: 1600, height: 1000 },
]

for (const viewport of viewports) {
  test(`assistant viewport ${viewport.width}x${viewport.height}`, async ({ page }, testInfo) => {
    await page.setViewportSize(viewport)
    await page.goto('/?rpaAssistantFixture=1&assistantState=patch')
	await generate(page)
    await expect(page.locator('[data-rpa-assistant-dock="true"]')).toBeVisible()
    await expect(page.getByTestId('fixture-canvas').getByText('Extract title', { exact: true })).toBeVisible()
    await expect(page.getByRole('button', { name: '让 AI 调试' })).toBeVisible()
    const dock = await page.locator('[data-rpa-assistant-dock="true"]').boundingBox()
    expect(dock).not.toBeNull()
    if (viewport.width >= 1280) expect(dock!.width).toBeGreaterThanOrEqual(380)
    if (viewport.width >= 1280) expect(dock!.width).toBeLessThanOrEqual(420)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
    await expect(page.locator('[data-rpa-assistant-ghost-layer="true"]')).toHaveCount(0)
    const screenshot = await page.screenshot({ path: testInfo.outputPath(`assistant-${viewport.width}x${viewport.height}.png`) })
    expect(new Set(screenshot).size).toBeGreaterThan(16)
  })
}

for (const state of states) {
  test(`assistant state ${state}`, async ({ page }) => {
    await page.setViewportSize({ width: 1360, height: 900 })
    await page.goto(`/?rpaAssistantFixture=1&assistantState=${state}`)
	if (state !== 'unconfigured') await generate(page)
    if (state === 'applying') {
      await expect(page.locator('[data-rpa-assistant-ghost-layer="true"]')).toBeVisible()
      expect(await page.locator('[data-rpa-assistant-ghost-layer="true"]').evaluate(element => getComputedStyle(element).pointerEvents)).toBe('none')
    }
    if (state === 'applied' || state === 'patch') {
      await expect(page.getByRole('button', { name: '让 AI 调试' })).toBeVisible()
      await expect(page.getByTestId('fixture-canvas').getByText('Extract title', { exact: true })).toHaveCount(1)
    }
    if (state === 'cancelled') {
      await expect(page.getByRole('button', { name: 'Cancel' })).toBeVisible()
      const started = Date.now()
      await page.getByRole('button', { name: 'Cancel' }).click()
      await expect(page.getByText('Cancelled')).toBeVisible()
      expect(Date.now() - started).toBeLessThanOrEqual(250)
      await expect(page.getByRole('button', { name: 'Apply draft' })).toHaveCount(0)
    }
    await expect(page.locator('[data-rpa-assistant-dock="true"]')).toBeVisible()
  })
}

async function generate(page: import('@playwright/test').Page) {
	await page.getByRole('button', { name: 'Create' }).click()
	await page.getByRole('button', { name: 'Generate' }).click()
}
