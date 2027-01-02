/** Tracks an API action started by the user: whether it is running and why it failed. */
export function useSubmit() {
  const pending = ref(false)
  const error = ref('')

  async function submit(action: () => Promise<unknown>) {
    pending.value = true
    error.value = ''
    try {
      await action()
    }
    catch (failure) {
      if (!(failure instanceof ApiError))
        throw failure
      error.value = failure.message
    }
    finally {
      pending.value = false
    }
  }

  return { pending, error, submit }
}
