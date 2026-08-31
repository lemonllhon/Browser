async function resolveAndCommitUserPickBatch<TInput, TResolved>(
  inputs: TInput[],
  resolve: (input: TInput) => Promise<TResolved | null>,
  commit: (resolved: TResolved[]) => void,
): Promise<boolean> {
  if (inputs.length === 0) return false
  const resolved: TResolved[] = []
  for (const input of inputs) {
    const patch = await resolve(input)
    if (patch === null) return false
    resolved.push(patch)
  }
  commit(resolved)
  return true
}

export { resolveAndCommitUserPickBatch }
