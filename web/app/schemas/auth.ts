import { z } from 'zod'

// The content security policy forbids eval, which Zod would otherwise probe for.
z.config({ jitless: true })

/** Keep in step with the password rule in the API, which counts code points. */
export const MIN_PASSWORD = 15
const MAX_PASSWORD = 128

export const loginSchema = z.object({
  email: z.string().trim().min(1, 'Enter your email'),
  password: z.string().min(1, 'Enter your password'),
})

export const forgotPasswordSchema = z.object({
  email: z.string().trim().pipe(z.email('Enter an email address')),
})

export const newPasswordSchema = z.object({
  password: z.string()
    .refine(value => [...value].length >= MIN_PASSWORD, `Use at least ${MIN_PASSWORD} characters`)
    .refine(value => [...value].length <= MAX_PASSWORD, `Use at most ${MAX_PASSWORD} characters`),
})
