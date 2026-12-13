import { test, expect, type Page } from '@playwright/test'
import { AxeBuilder } from '@axe-core/playwright'
import { createServer } from 'node:http'
import { readFile } from 'node:fs/promises'
import { extract } from '../src/domain'
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true }).first()
const ai = {
  method: '图生视频',
  basis: '作者声明',
  detail: '作者说明用可灵把原创建筑插画生成了连续镜头',
}
const dialog = (page: Page) => page.getByRole('dialog')
test.beforeEach(async ({ page }) => {
  await page.goto('/')
  await expect(page.getByRole('article').first()).toBeVisible()
})

test('independent art, original destinations, combined tags, sort and deep link', async ({ page }) => {
  await expect(page.locator('video,iframe')).toHaveCount(0)
  await button(page, '加载更多').click()
  const cards = page.getByRole('article')
  await expect(cards).toHaveCount(32)
  const media = await cards.evaluateAll((items) =>
    items.map((el) => {
      let a = el.querySelector('a')!
      return {
        url: a.href,
        target: a.target,
        rel: a.rel,
        src: el.querySelector('img')!.getAttribute('src'),
      }
    }),
  )
  expect(new Set(media.map((m) => m.src)).size).toBe(32)
  await cards.locator('img').evaluateAll((images) =>
    Promise.all(
      images.map((el) => {
        const img = el as HTMLImageElement
        img.loading = 'eager'
        return img.decode()
      }),
    ),
  )
  await expect(cards.locator('img[title="原视频封面"]')).toHaveCount(9)
  await expect(cards.locator('img[title="根据作品资料生成的示意封面"]')).toHaveCount(23)
  for (const m of media) {
    expect(m.target).toBe('_blank')
    expect(m.rel).toContain('noreferrer')
    expect(m.src).toMatch(/^\.\/api\/clips\/[a-f0-9]{20}\/cover\/[a-f0-9]{20}$/)
    expect(new URL(m.url).protocol).toBe('https:')
  }
  await button(page, '筛选').click()
  await button(page, 'Vibe Coding').click()
  await button(page, '生活常识').click()
  await button(page, '完成').click()
  await button(page, '精选推荐').click()
  await button(page, '点赞最多').click()
  await expect(cards).toHaveCount(1)
  await expect(cards.first()).toContainText('3.4万')
  await expect(cards.first()).toContainText('为什么还会堵车')
  await page.reload()
  await expect(cards).toHaveCount(1)
  await button(page, '清空条件').click()
  await page.keyboard.press('/')
  await expect(page.getByRole('textbox', { name: '搜索灵感' })).toBeFocused()
  await page.keyboard.type('vibe')
  await expect(cards).toHaveCount(13)
  await button(page, '全部平台').click()
  await button(page, 'X').click()
  await button(page, '小红书').click()
  await page.keyboard.press('Escape')
  await expect(cards).toHaveCount(4)
  await button(page, '清空条件').click()
  await page.getByRole('textbox', { name: '搜索灵感' }).fill('完全没有的标签')
  await expect(page.getByText('没有匹配的灵感')).toBeVisible()
  await button(page, '清空筛选').click()
  await expect(cards.first()).toBeVisible()
})
test('save and remove persist through reload', async ({ page }) => {
  await page
    .getByRole('button', { name: /^收藏「/ })
    .first()
    .click()
  await expect(page.getByRole('status')).toContainText('已加入')
  await page.reload()
  await button(page, '我的收藏').click()
  await expect(page.getByRole('article')).toHaveCount(1)
  await page.getByRole('button', { name: /取消收藏/ }).click()
  await expect(page.getByText('还没有收藏')).toBeVisible()
  await page.reload()
  await button(page, '我的收藏').click()
  await expect(page.getByRole('article')).toHaveCount(0)
})
test('offline fallback, edit, clipboard, skill download and focus return', async ({ page }) => {
  const launch = button(page, '一键仿写')
  await launch.click()
  await expect(dialog(page).getByRole('alert')).toContainText('基础方案')
  await page.locator('#topic').fill('一场关于雨滴的实验')
  await page.getByLabel('时长').selectOption('60')
  await page.getByLabel('画幅').selectOption({ label: '16:9 横屏' })
  await expect(page.locator('#prompt')).toHaveValue(/一场关于雨滴的实验[\s\S]*60 秒，16:9 横屏/)
  await button(page, '复制提示词').click()
  await expect(button(page, '已复制')).toBeVisible()
  expect(await page.evaluate(() => navigator.clipboard.readText())).toContain('一场关于雨滴的实验')
  const file = page.waitForEvent('download')
  await button(page, 'SKILL.md').click()
  const d = await file
  expect(d.suggestedFilename()).toBe('SKILL.md')
  expect(await readFile(await d.path(), 'utf8')).toContain('name: framepick-director')
  await page.getByLabel('使用工具').selectOption({ label: '通用 AI' })
  await expect(page.locator('#prompt')).toHaveValue(/分镜表/)
  await page.keyboard.press('Escape')
  await expect(dialog(page)).toHaveCount(0)
  await expect(launch).toBeFocused()
})
test('a late analysis never overwrites an edited prompt', async ({ page }) => {
  let resolve!: () => void
  const wait = new Promise<void>((r) => (resolve = r))
  await page.route('**/analyze', async (route) => {
    await wait
    await route.fulfill({
      json: {
        model: 'test',
        frames: 0,
        hook: '模拟创作建议',
        visual: '由近及远',
        edit: '连续跳切',
        sound: '环境声',
        idea: '台灯的旅程',
      },
    })
  })
  await button(page, '一键仿写').click()
  const editor = page.locator('#prompt')
  await editor.fill('我的原创提案')
  resolve()
  await expect(page.getByText('查看 AI 拆解')).toBeVisible()
  await expect(editor).toHaveValue('我的原创提案')
  await button(page, '恢复生成内容').click()
  await expect(editor).toHaveValue(/模拟创作建议/)
})
test('share text, add, duplicate, edit, delete and batch', async ({ page }) => {
  expect(extract('书房整理 http://xhslink.com/o/AbCdEFg 复制后打开小红书').title).toBe('书房整理')
  const url = 'https://v.douyin.com/TestShare_82/'
  await button(page, '收录链接').click()
  await page.getByLabel('作品链接').fill('AI 城市一镜到底 ' + url + ' 复制此链接')
  await expect(page.getByLabel('作品标题')).toHaveValue('AI 城市一镜到底')
  await button(page, '收录并仿写').click()
  await expect(page.getByLabel('AI 创作方式')).toHaveValue('')
  await page.getByLabel('AI 创作方式').selectOption({ label: ai.method })
  await page.getByLabel('核验依据').selectOption({ label: ai.basis })
  await page.getByLabel('AI 生成了什么').fill('普通实拍，只用 AI 生成字幕')
  await button(page, '收录并仿写').click()
  await expect(dialog(page).getByRole('alert')).toContainText('未能确认')
  await page.getByLabel('AI 生成了什么').fill(ai.detail)
  await button(page, '收录并仿写').click()
  await expect(dialog(page)).toContainText(ai.detail)
  await expect(page.getByRole('dialog', { name: '一键仿写' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('article')).toHaveCount(1)
  await button(page, '收录链接').click()
  await page.getByLabel('作品链接').fill(url)
  await expect(dialog(page).getByText(/已收录 · AI 城市/)).toBeVisible()
  await button(page, '关闭').click()
  await button(page, '编辑收录').click()
  await page.getByLabel('作品标题').fill('新标题')
  await button(page, '保存修改').click()
  await expect(page.getByRole('article')).toContainText('新标题')
  await button(page, '编辑收录').click()
  await button(page, '删除收录').click()
  await button(page, '确认删除').click()
  await expect(page.getByRole('article')).toHaveCount(0)
  await button(page, '收录链接').click()
  await button(page, '批量导入').click()
  await page.locator('input[type=file]').setInputFiles({
    name: 'clips.json',
    mimeType: 'application/json',
    buffer: Buffer.from(
      JSON.stringify([
        { url, ai, title: '去山间旅行' },
        { url, ai, title: '重复' },
      ]),
    ),
  })
  await button(page, '确认导入').click()
  await expect(page.getByRole('article')).toHaveCount(1)
  await button(page, '编辑收录').click()
  await button(page, '删除收录').click()
  await button(page, '确认删除').click()
  await expect(page.getByRole('article')).toHaveCount(0)
})
test('responsive views and popovers fit', async ({ page }) => {
  for (const width of [
    320, 360, 375, 390, 420, 421, 460, 461, 600, 601, 710, 711, 768, 940, 941, 1149, 1150, 1280, 1440,
    1920,
  ]) {
    await page.setViewportSize({ width, height: 820 })
    const check = async () => {
      const problems = await page.evaluate(() => {
        const list = [
          ...document.querySelectorAll(
            'article, [class*="tools"], [class*="topline"], [class*="header"], dialog, [class*="footer"], [class*="cardBottom"]',
          ),
        ] as HTMLElement[]
        return [document.documentElement, ...list]
          .filter((el) => el.clientWidth && el.scrollWidth > el.clientWidth + 1)
          .map((el) => [el.className, el.scrollWidth, el.clientWidth])
      })
      expect(problems, 'viewport ' + width).toEqual([])
    }
    await check()
    if (width === 320 || width === 375 || width === 768 || width === 1280) {
      await button(page, '列表视图').click()
      await check()
      await button(page, '网格视图').click()
      await button(page, '一键仿写').click()
      await check()
      await button(page, '关闭').click()
      await button(page, '筛选').click()
      const bounds = await button(page, '完成').boundingBox()
      expect(bounds!.x).toBeGreaterThanOrEqual(0)
      expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(width)
      await page.keyboard.press('Escape')
    }
  }
})
test('axe accessibility of library, studio and collection dialog', async ({ page }) => {
  for (const name of ['', '一键仿写', '收录链接', '数据与模型']) {
    if (name) await button(page, name).click()
    await page.evaluate(async () => {
      await Promise.allSettled(
        document
          .getAnimations()
          .filter((a) => a.effect?.getTiming().iterations !== Infinity)
          .map((a) => a.finished),
      )
    })
    const report = await new AxeBuilder({ page })
      .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'])
      .analyze()
    const issues = report.violations.map((v) => [
      v.id,
      v.nodes[0]?.html.slice(0, 120),
      v.nodes[0]?.failureSummary,
    ])
    expect.soft(issues, name || '首页').toEqual([])
    if (name) await page.keyboard.press('Escape')
  }
})
test('collect with AI and paste reviewed JSON', async ({ page }) => {
  await button(page, '收录链接').click()
  await button(page, '批量导入').click()
  await page.getByText('用联网 AI 搜集作品').click()
  await page.getByLabel('搜集主题').fill('城市街头舞蹈')
  await button(page, '复制检索指令').click()
  await expect(button(page, '已复制检索指令')).toBeVisible()
  expect(await page.evaluate(() => navigator.clipboard.readText())).toContain('城市街头舞蹈')
  expect(await page.evaluate(() => navigator.clipboard.readText())).toContain('ai.detail')
  await page
    .getByLabel('粘贴 JSON 数组')
    .fill('[{"url":"https://x.com/test/status/1234567","title":"#AI 生成教程"}]')
  await expect(dialog(page).getByRole('alert')).toContainText('缺少 AI 创作依据')
  await expect(button(page, '确认导入')).toBeDisabled()
  await page.getByLabel('粘贴 JSON 数组').fill('oops')
  await expect(dialog(page).getByRole('alert')).toBeVisible()
  await page.getByLabel('粘贴 JSON 数组').fill(
    JSON.stringify([
      {
        url: 'https://x.com/i/status/209328823401',
        title: '凤凰城的舞步',
        ai,
        tags: ['街头舞蹈'],
        likes: 128,
      },
    ]),
  )
  await button(page, '确认导入').click()
  await expect(page.getByRole('dialog', { name: '一键仿写' })).toContainText('凤凰城的舞步')
  await page.keyboard.press('Escape')
  await button(page, '编辑收录').click()
  await button(page, '删除收录').click()
  await button(page, '确认删除').click()
  await expect(page.getByRole('article')).toHaveCount(0)
})
test('visual analysis requires permission and only uses temporary images', async ({ page }) => {
  await button(page, '一键仿写').click()
  await page.getByText('分析本地视频', { exact: true }).click()
  await expect(page.locator('input[type=file]')).toBeDisabled()
  await page.getByLabel('我有权分析该素材').check()
  await expect(page.locator('input[type=file]')).toBeEnabled()
  await expect(page.getByLabel(/记住这次拆解/)).not.toBeChecked()
})
test('failed load and retry, and unusable reference response', async ({ page }) => {
  await page.route(
    '**/api/library',
    (route) => route.fulfill({ status: 503, json: { error: '暂时无法读取测试库' } }),
    { times: 1 },
  )
  await page.reload()
  await button(page, '重新加载').click()
  await button(page, '收录链接').click()
  await page.getByLabel('作品链接').fill('https://example.org/1234')
  await expect(dialog(page).getByRole('alert')).toContainText('单条作品链接')
  await page.getByLabel('作品链接').fill('https://www.douyin.com/video/7414441916886011172')
  await button(page, '打开已有作品').click()
  await expect(page.getByRole('dialog', { name: '一键仿写' })).toContainText('山海经')
})

test('topic-specific shots are optional and stale drafts never override a change', async ({ page }) => {
  let finish!: () => void
  const later = new Promise<void>((r) => (finish = r))
  let calls = 0
  const shots = [0, 3, 10, 17, 25, 30]
    .slice(1)
    .map((end, i) => ({ start: [0, 3, 10, 17, 25][i], end, action: '节奏测试' + (i + 1) }))
  await page.route('**/storyboard', async (route) => {
    calls++
    if (calls === 2) await later
    if (calls === 3) await route.fulfill({ status: 503, json: { error: '模型正忙' } })
    else await route.fulfill({ json: { model: 'test', shots } })
  })
  await button(page, '一键仿写').click()
  const editor = page.locator('#prompt')
  const topic = page.getByLabel('新选题')
  await topic.fill('按节拍摇摆的果冻')
  const write = button(page, '按选题生成分镜')
  await write.click()
  await expect(page.getByLabel('分镜草案').getByRole('listitem')).toHaveCount(5)
  await expect(editor).toHaveValue(/0–3 秒  "节奏测试1"[\s\S]+25–30 秒  "节奏测试5"/)
  await page.getByLabel('第 3 镜').fill('让果冻落在下一拍')
  await expect(editor).toHaveValue(/10–17 秒  "让果冻落在下一拍"/)
  await page.getByLabel('使用工具').selectOption({ label: '通用 AI' })
  await expect(editor).toHaveValue(/让果冻落在下一拍[\s\S]+节奏测试5[\s\S]+分镜表/)
  await button(page, '移除分镜').click()
  await expect(editor).not.toHaveValue(/节奏测试/)
  await write.click()
  await expect(button(page, '正在写分镜 · 停止')).toBeVisible()
  await topic.fill('落在树叶上的雨滴')
  finish()
  await expect(editor).toHaveValue(/落在树叶上的雨滴/)
  await expect(editor).not.toHaveValue(/节奏测试/)
  await write.click()
  await expect(page.getByText(/模型正忙，原提示词已保留/)).toBeVisible()
  await expect(editor).toHaveValue(/落在树叶上的雨滴/)
  await write.click()
  await expect(editor).toHaveValue(/节奏测试/)
  await page.getByLabel('时长').selectOption('45')
  await expect(editor).not.toHaveValue(/节奏测试/)
  await expect(editor).toHaveValue(/45 秒/)
})

test('AI methods persist in links and tailor the prompt to each production process', async ({
  page,
}) => {
  await button(page, '一键仿写').click()
  const record = dialog(page).getByRole('link', { name: '制作记录' })
  await expect(record).toHaveAttribute('href', 'https://www.macaudata.mo/showbook?bno=j770002')
  await expect(record).toHaveAttribute('rel', /noreferrer/)
  await expect(record).toHaveAttribute('target', '_blank')
  await page.keyboard.press('Escape')
  for (const [method, count, term] of [
    ['图生视频', 3, /图生视频运动指令/],
    ['视频生成', 15, /文生视频提示词/],
    ['音乐生成', 1, /原创音乐生成提示词/],
    ['代码动画', 13, /可编程的图形和图层/],
  ] as const) {
    await button(page, '筛选').click()
    await button(page, method).click()
    await button(page, '完成').click()
    await expect(page.getByRole('article')).toHaveCount(count)
    expect(new URL(page.url()).searchParams.get('method')).toBe(method)
    await page.reload()
    await expect(page.getByRole('article')).toHaveCount(count)
    await button(page, '一键仿写').click()
    await expect(dialog(page)).toContainText(method)
    await expect(page.locator('#prompt')).toHaveValue(term)
    if (method === '图生视频') {
      await expect(dialog(page)).toContainText('作者声明')
      await expect(dialog(page)).toContainText('Midjourney')
    }
    await page.keyboard.press('Escape')
    await button(page, '清空条件').click()
  }
})

test('unverified feed links need an explicit review before they can be remixed', async ({ page }) => {
  const url = 'https://v.douyin.com/TestPending_22/'
  const title = 'AI 创作的城市剪影'
  const feeds = [
    { url, title, tags: ['AI 生成'] },
    { url: 'https://x.com/test/status/234234234', title: '普通实拍' },
  ]
  const feed = createServer((_req, res) => {
    res.setHeader('Content-Type', 'application/json')
    res.end(JSON.stringify(feeds))
  })
  await new Promise<void>((resolve, reject) =>
    feed.once('error', reject).listen(18788, '127.0.0.1', resolve),
  )
  try {
    await button(page, '数据与模型').click()
    await button(page, '立即同步').click()
    await expect(dialog(page)).toContainText('已更新 0 条，新增 2 条待核验')
    await page.getByText('待核验链接 · 2 条').click()
    await expect(dialog(page).getByRole('link', { name: new RegExp(title) })).toHaveAttribute(
      'href',
      url,
    )
    await dialog(page)
      .getByRole('link', { name: /普通实拍/ })
      .locator('..')
      .getByRole('button', { name: '忽略' })
      .click()
    await expect(dialog(page)).toContainText('待核验链接 · 1 条')
    await button(page, '立即同步').click()
    await expect(dialog(page).getByText(/已更新 0 条$/)).toBeVisible()
    await expect(dialog(page)).toContainText('待核验链接 · 1 条')
    expect(await (await page.request.get('/api/library')).text()).not.toContain(title)
    await button(page, '核验收录').click()
    await expect(page.getByLabel('作品链接')).toBeDisabled()
    await expect(page.getByLabel('作品链接')).toHaveValue(url)
    await expect(page.getByLabel('作品标题')).toHaveValue(title)
    await expect(page.getByLabel('AI 创作方式')).toHaveValue('')
    await expect(page.getByLabel('核验依据')).toHaveValue('')
    await expect(page.getByLabel('AI 生成了什么')).toHaveValue('')
    await page.getByLabel('AI 创作方式').selectOption({ label: ai.method })
    await page.getByLabel('核验依据').selectOption({ label: ai.basis })
    await page.getByLabel('AI 生成了什么').fill(ai.detail)
    await button(page, '收录并仿写').click()
    await expect(dialog(page)).toContainText(ai.detail)
    await expect(page.locator('#prompt')).toHaveValue(/图生视频运动指令/)
    expect(await (await page.request.get('/api/candidates')).json()).toEqual([])
    await page.keyboard.press('Escape')
    await button(page, '编辑收录').click()
    await button(page, '删除收录').click()
    await button(page, '确认删除').click()
    await expect(page.getByRole('article')).toHaveCount(0)
  } finally {
    feed.close()
  }
})

test('natural language examples find Vibe knowledge videos and their subtopics', async ({ page }) => {
  const search = page.getByRole('textbox', { name: '搜索灵感' })
  const cards = page.getByRole('article')
  for (const [phrase, n] of [
    ['Vibe 生成知识视频', 9],
    ['vibe生成的 IT 类知识视频', 3],
    ['Vibe Coding 生活常识类知识', 3],
  ] as const) {
    await search.fill(phrase)
    await expect(cards).toHaveCount(n)
    await expect(cards.filter({ hasText: '知识科普' })).toHaveCount(n)
  }
  await search.fill('Midjourney')
  await expect(cards).toHaveCount(5)
})

test('share an app, copy a build prompt, bookmark, edit and remove it', async ({ page }) => {
  await button(page, 'AI 应用').click()
  await expect(page).toHaveURL(/kind=app/)
  await page.reload()
  await expect(page.getByRole('article').filter({ hasText: 'Cursor' })).toHaveCount(1)
  await button(page, '收录链接').click()
  const sheet = dialog(page)
  await sheet.getByLabel('应用名称').fill('明月画板')
  await sheet.getByLabel('应用官网').fill('https://moon.example.org/?utm_source=demo')
  await sheet.getByLabel('这个应用能做什么').fill('输入关键词，自动生成手绘风格的信息图。')
  await sheet.getByLabel('用途分类').selectOption({ label: '图像设计' })
  await sheet.getByRole('checkbox').check()
  await button(page, '收录应用').click()
  const card = page.getByRole('article').filter({ hasText: '明月画板' })
  await expect(card.getByRole('link')).toHaveAttribute('href', 'https://moon.example.org')
  await card.getByRole('button', { name: '收藏「明月画板」' }).click()
  await expect(card.getByRole('button', { name: '取消收藏「明月画板」' })).toBeVisible()
  await button(page, '查看用法').click()
  await sheet.getByLabel('我想做的应用').fill('纸雕动画工具')
  await button(page, '复制提示词').click()
  await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toContain('纸雕动画工具')
  await page.keyboard.press('Escape')
  await card.getByRole('button', { name: '编辑收录' }).click()
  await sheet.getByLabel('应用名称').fill('明月画板二')
  await button(page, '保存修改').click()
  await expect(card).toContainText('明月画板二')
  await card.getByRole('button', { name: '编辑收录' }).click()
  await button(page, '删除收录').click()
  await button(page, '确认删除').click()
  await expect(card).toHaveCount(0)
})

test('publish custom AI text without a URL and copy it on mobile', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 })
  await button(page, '自定义').click()
  await button(page, '收录链接').click()
  const sheet = dialog(page)
  await sheet.getByLabel('作品名称').fill('剧本分镜模板')
  await sheet.getByLabel('内容简介').fill('使用模型生成的分镜创作工作流')
  await sheet.getByLabel('内容分类').selectOption({ label: '工作流' })
  await sheet.getByRole('checkbox').check()
  await button(page, '收录内容').click()
  await expect(sheet).toContainText('请填写作品链接或粘贴正文')
  const body = '第一步，读取我的场景说明。\n第二步，用三组镜头描写人物。'
  await sheet.getByLabel('正文（可直接粘贴）').fill(body)
  await button(page, '收录内容').click()
  await expect(page.getByRole('article').first()).toContainText('剧本分镜模板')
  await expect(page.getByRole('article').first().locator('a')).toHaveCount(0)
  await button(page, '查看内容').click()
  await button(page, '复制正文').click()
  await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toEqual(body)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(375)
  await page.keyboard.press('Escape')
  await button(page, '编辑收录').click()
  await button(page, '删除收录').click()
  await button(page, '确认删除').click()
  await expect(page.getByRole('article')).toHaveCount(0)
})

test('AI apps show reviewed homepages or labeled individual AI artwork and brand marks', async ({
  page,
}) => {
  await button(page, 'AI 应用').click()
  await button(page, '加载更多').click()
  const cards = page.locator('article[data-kind=app]')
  await expect(cards).toHaveCount(31)
  const images = await cards.evaluateAll(async (items) =>
    Promise.all(
      items.map(async (card) => {
        const imgs = Array.from(card.querySelectorAll('img'))
        await Promise.all(
          imgs.map(async (img) => {
            img.loading = 'eager'
            await img.decode()
          }),
        )
        return imgs.map((i) => i.getAttribute('src'))
      }),
    ),
  )
  expect(new Set(images.map((pair) => pair[0])).size).toBe(31)
  expect(new Set(images.map((pair) => pair[1])).size).toBe(31)
  for (const pair of images) {
    expect(pair[0]).toMatch(/^\.\/api\/resources\/r[a-f0-9]+\/cover\/[0-9a-f]{20}$/)
    expect(pair[1]).toContain('./brands/')
  }
  await expect(cards.locator('img[alt$="官网首页截图"]')).toHaveCount(28)
  await expect(cards.locator('img[alt$="AI 功能插画"]')).toHaveCount(3)
  await expect(cards.getByText('AI 生成', { exact: true })).toHaveCount(3)
  await expect(cards.locator('img[src*="/art/"]')).toHaveCount(0)
  for (const width of [320, 390, 768, 1440]) {
    await page.setViewportSize({ width, height: 850 })
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width)
  }
  await cards.first().locator('button').first().click()
  await expect(dialog(page).locator('img')).toHaveCount(2)
  const fullSize = dialog(page).getByRole('link', { name: '查看官网截图原图（新标签页）' })
  await expect(fullSize).toHaveAttribute('href', images[0][0]!)
  const [view] = await Promise.all([page.waitForEvent('popup'), fullSize.click()])
  await expect(view.locator('img')).toBeVisible()
  await view.close()
  await page.keyboard.press('Escape')
  await cards.filter({ hasText: 'Gamma' }).locator('button').first().click()
  await expect(dialog(page).getByText('AI 生成', { exact: true })).toBeVisible()
  await expect(dialog(page).getByRole('link', { name: '查看官网截图原图（新标签页）' })).toHaveCount(0)
})
