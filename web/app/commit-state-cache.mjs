/**
 * Stores immutable commit states for one analysis and shares requests between
 * playback prefetch and foreground selection.
 * @template T
 */
export class CommitStateCache {
  /** @type {Map<number, T>} */
  #states = new Map();
  /** @type {Map<number, { controller: AbortController, result: Promise<T> }>} */
  #pending = new Map();

  /**
   * @param {(index: number, signal: AbortSignal) => Promise<T>} fetchState
   * @param {number} capacity
   */
  constructor(fetchState, capacity) {
    this.fetchState = fetchState;
    this.capacity = capacity;
  }

  /** @param {number} index */
  get(index) {
    const state = this.#states.get(index);
    if (state !== undefined) {
      this.#states.delete(index);
      this.#states.set(index, state);
    }
    return state;
  }

  /** @param {number} index */
  hasPending(index) {
    return this.#pending.has(index);
  }

  /** @param {number} index */
  load(index) {
    const cached = this.get(index);
    if (cached !== undefined) return Promise.resolve(cached);

    const pending = this.#pending.get(index);
    if (pending) return pending.result;

    const controller = new AbortController();
    const { signal } = controller;
    const result = Promise.resolve().then(() => {
      signal.throwIfAborted();
      return this.fetchState(index, signal);
    }).then((state) => {
      signal.throwIfAborted();
      if (this.#states.size >= this.capacity) {
        const oldest = this.#states.keys().next().value;
        if (oldest !== undefined) this.#states.delete(oldest);
      }
      this.#states.set(index, state);
      return state;
    }).finally(() => {
      if (this.#pending.get(index)?.controller === controller) this.#pending.delete(index);
    });
    this.#pending.set(index, { controller, result });
    return result;
  }

  /** @param {number} [keep] */
  cancelExcept(keep) {
    for (const [index, request] of this.#pending) {
      if (index === keep) continue;
      this.#pending.delete(index);
      request.controller.abort();
    }
  }

  clear() {
    this.cancelExcept();
    this.#states.clear();
  }
}
