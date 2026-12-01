import assert from "node:assert/strict";
import test from "node:test";
import { CommitStateCache } from "../app/commit-state-cache.mjs";

test("evicts the least recently accessed commit", async () => {
  const requests = [];
  const cache = new CommitStateCache(async (index) => {
    requests.push(index);
    return { index };
  }, 2);
  await cache.load(1);
  await cache.load(2);
  assert.equal(cache.get(1).index, 1);
  await cache.load(3);
  assert.equal(cache.get(2), undefined);
  await cache.load(1);
  assert.deepEqual(requests, [1, 2, 3]);
});

test("foreground selection shares the prefetched request", async () => {
  let requests = 0;
  const cache = new CommitStateCache(async (index) => {
    requests++;
    return { index };
  }, 2);
  const prefetch = cache.load(1);
  cache.cancelExcept(1);
  assert.ok(cache.hasPending(1));
  assert.equal(cache.load(1), prefetch);
  assert.equal((await prefetch).index, 1);
  assert.equal((await cache.load(1)).index, 1);
  assert.equal(requests, 1);
});

test("an aborted request cannot replace a newer result", async () => {
  const calls = [];
  const cache = new CommitStateCache((index, signal) => new Promise((resolve) => {
    calls.push({ index, signal, resolve });
  }), 2);
  const stale = cache.load(1);
  const staleResult = assert.rejects(stale, { name: "AbortError" });
  await Promise.resolve();
  cache.cancelExcept(2);
  const fresh = cache.load(1);
  await Promise.resolve();
  assert.equal(calls.length, 2);
  assert.ok(calls[0].signal.aborted);
  calls[0].resolve("stale");
  await staleResult;
  assert.ok(cache.hasPending(1));
  calls[1].resolve("fresh");
  assert.equal(await fresh, "fresh");
  assert.equal(cache.get(1), "fresh");
});

test("failed prefetch can be retried and a new analysis clears all state", async () => {
  let failures = 1;
  const cache = new CommitStateCache(async (index) => {
    if (failures-- > 0) throw Error("fetch failed");
    return { index };
  }, 2);
  await assert.rejects(cache.load(1), /fetch failed/);
  assert.equal((await cache.load(1)).index, 1);
  const pending = cache.load(2);
  const result = assert.rejects(pending, { name: "AbortError" });
  cache.clear();
  await result;
  assert.equal(cache.get(1), undefined);
});
