import { test, expect } from '@playwright/test'
import { login, PM, authHeaders, unwrap, wrappedErr } from './helpers'

// JWT authentication component (internal/auth): the login response is a signed
// HS256 token registered in sys_auth_tokens. These specs exercise the browser
// side of that contract against the real single-binary server.
interface AuthClaims {
  iss: string
  sub: string
  iat: number
  exp: number
  jti: string
  uid: number
  adm?: boolean
  grp?: string[]
  act?: string[]
  prj?: number[]
}

function decodeClaims(token: string): AuthClaims {
  const parts = token.split('.')
  if (parts.length !== 3) throw new Error(`not a JWT: ${parts.length} segments`)
  return JSON.parse(Buffer.from(parts[1], 'base64url').toString('utf8')) as AuthClaims
}

test.describe('JWT 登录与 claims', () => {
  test('登录颁发带 exp 与权限快照的 JWT', async ({ page }) => {
    await login(page, PM)
    const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
    expect(token).toBeTruthy()
    const claims = decodeClaims(token!)
    expect(claims.iss).toBe('sentia')
    expect(claims.jti).toBeTruthy()
    expect(claims.uid).toBeGreaterThan(0)
    expect(claims.exp).toBeGreaterThan(Math.floor(Date.now() / 1000))
    expect(claims.iat).toBeLessThanOrEqual(Math.floor(Date.now() / 1000))
    // Permission snapshot is carried but is not the authorization authority.
    expect(Array.isArray(claims.grp)).toBeTruthy()
    expect(Array.isArray(claims.act)).toBeTruthy()
    expect(claims.act!.length).toBeGreaterThan(0)
    expect(Array.isArray(claims.prj)).toBeTruthy()
  })

  test('JWT 可直接作为 Bearer 凭据访问 /api', async ({ page }) => {
    await login(page, PM)
    const res = await page.request.get('/api/auth/me', { headers: await authHeaders(page) })
    expect(res.status()).toBe(200)
    const me = await unwrap(res)
    expect(me.user.email).toBe(PM.email)
    expect(Array.isArray(me.granted_actions)).toBeTruthy()
  })
})

test.describe('无效与过期凭据', () => {
  test('篡改后的 token 返回 AUTH_TOKEN_INVALID', async ({ page }) => {
    await login(page, PM)
    const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
    const res = await page.request.get('/api/menus', {
      headers: { Authorization: `Bearer ${token}x` },
    })
    expect(res.status()).toBe(401)
    expect((await res.json()).code).toBe('AUTH_TOKEN_INVALID')
  })

  test('注入无效 token 刷新后被 401 拦截并跳回登录', async ({ page }) => {
    await page.goto('/login')
    await page.evaluate(() => localStorage.setItem('sentia_token', 'not-a-jwt'))
    await page.goto('/')
    await expect(page).toHaveURL(/\/login$/)
    expect(await page.evaluate(() => localStorage.getItem('sentia_token'))).toBeNull()
  })

  test('后端 AUTH_TOKEN_EXPIRED 触发清凭据与登录跳转', async ({ page }) => {
    // /auth/me is part of fetchMe right after a successful login; a 401 there
    // must clear the token and redirect, without an error toast (401 is silent).
    await page.route('**/api/auth/me', (route) =>
      route.fulfill({
        status: 401,
        contentType: 'application/json',
        body: JSON.stringify(wrappedErr('AUTH_TOKEN_EXPIRED', 'session token expired')),
      }),
    )
    await page.goto('/login')
    await page.getByPlaceholder('邮箱').fill(PM.email)
    await page.getByPlaceholder('密码').fill(PM.password)
    await page.getByRole('button', { name: '登录' }).click()
    await expect(page).toHaveURL(/\/login$/)
    expect(await page.evaluate(() => localStorage.getItem('sentia_token'))).toBeNull()
    await expect(page.locator('.toast-item')).toHaveCount(0)
  })
})

test.describe('登出撤销', () => {
  test('UI 登出后旧 JWT 不再被接受', async ({ page }) => {
    await login(page, PM)
    const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
    await page.locator('aside').getByRole('button', { name: '退出' }).click()
    await expect(page).toHaveURL(/\/login$/)
    expect(await page.evaluate(() => localStorage.getItem('sentia_token'))).toBeNull()

    // The live-token row is gone: replaying the same signed JWT is refused.
    const res = await page.request.get('/api/menus', {
      headers: { Authorization: `Bearer ${token}` },
    })
    expect(res.status()).toBe(401)
    expect((await res.json()).code).toBe('AUTH_TOKEN_INVALID')
  })
})
