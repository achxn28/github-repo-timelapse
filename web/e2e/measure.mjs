// Measure rendered commit state in a production build backed by a fresh SQLite DB.
import { performance } from "node:perf_hooks";
import { setTimeout as delay } from "node:timers/promises";
import { chromium } from "@playwright/test";

const origin = process.env.TIMELAPSE_BENCH_URL ?? "http://127.0.0.1:3183";
const repos = ["octocat/hello-world", "rust-lang/mdBook"];
const browser = await chromium.launch();

const median = (items) => {
  const values = [...items].sort((a, b) => a - b);
  const middle = Math.floor(values.length / 2);
  return values.length % 2 ? values[middle] : (values[middle - 1] + values[middle]) / 2;
};
const ms = (value) => Math.round(value * 10) / 10;

async function painted(page) {
  await page.locator('.visualization[aria-busy="false"]').waitFor({ timeout: 90_000 });
  await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))));
}

async function open(page, repo) {
  await page.goto(origin);
  await page.getByRole("textbox", { name: "Public GitHub repository" }).fill(repo);
  const start = performance.now();
  await page.getByRole("button", { name: "Analyze repository", exact: true }).click();
  await painted(page);
  return performance.now() - start;
}

async function seek(page, slider, key) {
  const start = performance.now();
  await slider.press(key);
  await painted(page);
  return performance.now() - start;
}

try {
  for (const repo of repos) {
    const coldPage = await browser.newPage({ viewport: { width: 1440, height: 900 } });
    const coldLoad = await open(coldPage, repo);
    await coldPage.close();

    const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
    const savedLoad = await open(page, repo);
    const slider = page.getByRole("slider", { name: "Commit timeline" });
    const commitCount = Number(await slider.getAttribute("max"));
    const seekCold = await seek(page, slider, "Home");
    const cachedSeeks = [];
    for (const key of ["End", "Home", "End", "Home"]) cachedSeeks.push(await seek(page, slider, key));
    await page.getByRole("combobox", { name: "Speed" }).selectOption("4");
    const sampleCount = Math.min(6, commitCount - 1);
    const sample = page.evaluate((limit) => new Promise((resolve, reject) => {
      const range = document.querySelector('input[aria-label="Commit timeline"]');
      const start = performance.now();
      let previous = start;
      let commit = Number(range.value);
      const intervals = [];
      let longestFrame = 0;
      let previousFrame = start;
      function step(now) {
        if (now - start > 15000) return reject(new Error("playback measurement timed out"));
        longestFrame = Math.max(longestFrame, now - previousFrame);
        previousFrame = now;
        const current = Number(range.value);
        if (current !== commit && document.querySelector('.visualization[aria-busy="false"]')) {
          intervals.push(now - previous);
          previous = now;
          commit = current;
        }
        if (intervals.length === limit) resolve({ intervals, longestFrame });
        else requestAnimationFrame(step);
      }
      requestAnimationFrame(step);
    }), sampleCount);
    await page.getByRole("button", { name: "Play", exact: true }).click();
    const { intervals, longestFrame } = await sample;
    console.log(JSON.stringify({
      repo, commitCount, coldLoad: ms(coldLoad), savedLoad: ms(savedLoad), firstSeek: ms(seekCold),
      cachedSeekMedian: ms(median(cachedSeeks)), playbackFrameMedian: ms(median(intervals)),
      longestAnimationFrame: ms(longestFrame), playbackSamples: sampleCount,
    }));
    await page.close();
    // Keep cases independent of the API's global submission budget.
    if (repo === repos[0]) await delay(5200);
  }
} finally {
  await browser.close();
}
