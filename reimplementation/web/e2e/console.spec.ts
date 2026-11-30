import { expect, test } from "@playwright/test";

const username = process.env.SPECTER_ADMIN_USERNAME ?? "admin";
const password = process.env.SPECTER_ADMIN_PASSWORD;

test("administrator can inspect the operator console without creating beacon tasks", async ({ page }) => {
  test.skip(!password, "SPECTER_ADMIN_PASSWORD is required for the live-stack test");
  const browserMessages: string[] = [];
  page.on("console", (entry) => browserMessages.push(entry.text()));

  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Specter Research Console" })).toBeVisible();
  await page.getByLabel("Username").fill(username);
  await page.getByLabel("Password").fill(password!);
  await page.getByRole("button", { name: "Sign in" }).click();

  await expect(page.getByRole("heading", { name: "Listeners" })).toBeVisible();
  await expect(page.locator("nav button")).toHaveCount(23);
  for (const name of ["Listeners", "Certificates", "Implants", "Payload Pipelines", "Sessions", "Scripts", "Wordlists", "Modules", "Workflows", "Events", "WinRM Sessions", "Tunnels", "Profiles", "Functions", "Home", "Docs", "Index", "Network Map", "Files", "Users", "Updates", "Settings"]) {
    await expect(page.getByRole("button", { name, exact: true }).first()).toBeVisible();
  }

  await page.getByRole("button", { name: "Sessions", exact: true }).first().click();
  await expect(page.getByTestId("real-beacons")).toContainText("Beacon sessions");
  const commandConsole = page.getByTestId("command-console");
  if (await commandConsole.count()) {
    await expect(commandConsole.getByLabel("Executor")).toBeVisible();
    await expect(commandConsole.getByRole("textbox", { name: /Command|Executable/ })).toBeVisible();
    await expect(commandConsole.getByRole("button", { name: "Send", exact: true })).toBeVisible();
    await expect(commandConsole).not.toContainText("ui-health-check");
  }

  await page.getByRole("button", { name: "Events" }).click();
  await expect(page.getByRole("heading", { name: "Events" }).last()).toBeVisible();
  await expect(page.locator(".event-metrics")).toBeVisible();
  await expect(page.getByLabel("Show routine heartbeats and result receipts")).not.toBeChecked();
  await expect(page.getByRole("button", { name: "Emit fixture-live-window" })).toHaveCount(0);
  expect(browserMessages.join("\n")).not.toContain("ui-health-check");

  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByRole("heading", { name: "Specter Research Console" })).toBeVisible();
});
