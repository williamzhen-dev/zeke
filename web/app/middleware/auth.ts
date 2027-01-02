import type { Artist } from '~/composables/useApi'

export default defineNuxtRouteMiddleware(async () => {
  const artist = useState<Artist>('artist')
  try {
    artist.value = await useApi().me()
  }
  catch (error) {
    if (error instanceof ApiError && error.status === 401)
      return navigateTo('/login')
    throw error
  }
})
