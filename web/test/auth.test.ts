import { mockNuxtImport, mountSuspended, registerEndpoint } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import { readBody, setResponseStatus } from 'h3'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import ForgotPassword from '~/pages/forgot-password.vue'
import Login from '~/pages/login.vue'
import SetPassword from '~/pages/set-password.vue'

const { navigate } = vi.hoisted(() => ({
  navigate: vi.fn(),
}))
mockNuxtImport('navigateTo', () => navigate)

const requests = vi.fn()
let failure: { status: number, detail: string } | undefined

for (const path of ['login', 'password', 'password-reset']) {
  registerEndpoint(`/api/v1/auth/${path}`, {
    method: 'POST',
    handler: async (event) => {
      requests(path, await readBody(event))
      if (!failure)
        return {}
      setResponseStatus(event, failure.status)
      return { detail: failure.detail }
    },
  })
}

async function fill(wrapper: Awaited<ReturnType<typeof mountSuspended>>, ...values: string[]) {
  for (const [index, input] of wrapper.findAll('input').entries())
    await input.setValue(values[index])
  await wrapper.find('form').trigger('submit')
  await flushPromises()
}

describe('authentication pages', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    failure = undefined
  })

  it('shows field errors and sends nothing for an empty login', async () => {
    const page = await mountSuspended(Login)

    await fill(page, '', '')

    expect(page.text()).toContain('Enter your email')
    expect(page.text()).toContain('Enter your password')
    const email = page.find('input[type="email"]')
    expect(email.attributes('aria-invalid')).toBe('true')
    expect(page.find(`#${email.attributes('aria-describedby')}`).text()).toBe('Enter your email')
    expect(requests).not.toHaveBeenCalled()
  })

  it('goes to the dashboard after logging in', async () => {
    const page = await mountSuspended(Login)

    await fill(page, 'ann@example.com', 'a long passphrase')

    expect(requests).toHaveBeenCalledWith('login', { email: 'ann@example.com', password: 'a long passphrase' })
    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith('/dashboard'))
  })

  it('shows why a login was refused and stays put', async () => {
    failure = { status: 401, detail: 'invalid email or password' }
    const page = await mountSuspended(Login)

    await fill(page, 'ann@example.com', 'wrong')

    await vi.waitFor(() => expect(page.find('[role="alert"]').text()).toBe('invalid email or password'))
    expect(navigate).not.toHaveBeenCalled()
  })

  it('confirms a reset request without saying whether the account exists', async () => {
    const page = await mountSuspended(ForgotPassword)

    await fill(page, ' ann@example.com ')

    expect(requests).toHaveBeenCalledWith('password-reset', { email: 'ann@example.com' })
    await vi.waitFor(() => expect(page.find('[role="status"]').text()).toContain('If that address has an account'))
  })

  it('explains a link with no token', async () => {
    const page = await mountSuspended(SetPassword, { route: '/set-password' })

    expect(page.text()).toContain('This link is incomplete')
    expect(page.find('form').exists()).toBe(false)
  })

  it('refuses a short password without calling the API', async () => {
    const page = await mountSuspended(SetPassword, { route: '/set-password#token=abc' })

    await fill(page, 'too short')

    expect(page.text()).toContain('Use at least 15 characters')
    expect(requests).not.toHaveBeenCalled()
  })

  it('sends the token from the link and reports a rejected password', async () => {
    failure = { status: 422, detail: 'this password has appeared in a data breach' }
    const page = await mountSuspended(SetPassword, { route: '/set-password#token=abc' })

    await fill(page, 'a long passphrase')

    expect(requests).toHaveBeenCalledWith('password', { token: 'abc', password: 'a long passphrase' })
    await vi.waitFor(() => expect(page.find('[role="alert"]').text()).toContain('data breach'))
    expect(page.find('form').exists()).toBe(true)
  })
})
