import { expect, test, type Page } from "@playwright/test";

const repository = "example/timelapse-fixture";

async function submit(page: Page, name: string) {
  await page.getByRole("textbox", { name: "Public GitHub repository" }).fill(name);
  await page.getByRole("button", { name: "Analyze repository", exact: true }).click();
}

test("plays a submitted history, seeks rapidly, and opens a tree branch", async ({ page }) => {
  await page.goto("/");
  await submit(page, repository);
  const map = page.getByRole("region", { name: "File treemap" });
  const slider = page.getByRole("slider", { name: "Commit timeline" });
  await expect(map.getByText(/2 files ·/)).toBeVisible();
  await expect(slider).toHaveValue("12");

  await page.getByRole("button", { name: "Restart", exact: true }).click();
  await expect(map.getByText("2 files · 140 B")).toBeVisible();
  await page.getByRole("combobox", { name: "Speed" }).selectOption("4");
  await page.getByRole("button", { name: "Play", exact: true }).click();
  await expect(map.getByText("2 files · 240 B")).toBeVisible();
  await page.getByRole("button", { name: "Pause", exact: true }).click();
  await expect(page.getByRole("button", { name: "Play", exact: true })).toBeVisible();

  await slider.press("Home");
  await slider.press("End");
  await slider.press("Home");
  await slider.press("ArrowRight");
  await slider.press("ArrowRight");
  await expect(slider).toHaveValue("3");
  await expect(map.getByText("2 files · 340 B")).toBeVisible();

  await page.getByRole("button", { name: "Tree", exact: true }).click();
  const tree = page.getByRole("region", { name: "Repository tree", exact: true });
  await expect(tree.getByRole("img")).toBeVisible();
  await tree.getByRole("button", { name: "Open src in treemap" }).click();
  await expect(map.getByRole("navigation", { name: "Repository path" })
    .getByRole("button", { name: "src", exact: true })).toBeVisible();
  await expect(slider).toHaveValue("3");
  await page.getByRole("complementary", { name: "Inspector" }).getByRole("button", { name: /main\.go/ }).click();
  await expect(page.getByRole("complementary", { name: "Inspector" }).getByText("src/main.go")).toBeVisible();
});

test("reports a failed analysis and reopens a saved repository", async ({ page }) => {
  await page.goto("/");
  await submit(page, "example/missing-repository");
  await expect(page.getByRole("alert").filter({ hasText: /Analysis failed while cloning/ })).toBeVisible();
  await page.getByRole("region", { name: "Recently analyzed" })
    .getByRole("button", { name: /example\/timelapse-fixture/ }).click();
  await expect(page.getByRole("heading", { name: repository, exact: true })).toBeVisible();
  await expect(page.getByRole("slider", { name: "Commit timeline" })).toHaveValue("12");
});
