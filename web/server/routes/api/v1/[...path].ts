/** Forwards the API through this origin, so the session cookie stays first-party. */
export default defineEventHandler((event) => {
  // The API rate-limits by caller, so append the address we saw.
  const forwardedFor = [
    getRequestHeader(event, 'x-forwarded-for'),
    event.node.req.socket.remoteAddress,
  ]
    .filter(Boolean)
    .join(', ')

  return proxyRequest(event, useRuntimeConfig(event).apiBase + event.path, {
    headers: { 'x-forwarded-for': forwardedFor },
    fetchOptions: { redirect: 'manual' },
  })
})
