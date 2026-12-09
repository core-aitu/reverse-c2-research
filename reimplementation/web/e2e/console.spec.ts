import { expect, test } from "@playwright/test";

const username = process.env.SPECTER_ADMIN_USERNAME ?? "admin";
const password = process.env.SPECTER_ADMIN_PASSWORD;

test("administrator can inspect the operator console without creating beacon tasks", async ({ page }) => {
  test.skip(!password, "SPECTER_ADMIN_PASSWORD is required for the live-stack test");
  const browserMessages: string[] = [];
  page.on("console", (entry) => browserMessages.push(entry.text()));

  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Specter", exact: true })).toBeVisible();
  await page.getByLabel("Username").fill(username);
  await page.getByLabel("Password").fill(password!);
  await page.getByRole("button", { name: "Sign in" }).click();

  await expect(page.getByRole("heading", { name: "Listeners", level: 1 })).toBeVisible();
  await expect(page.getByText("isolated / linux", { exact: true })).toHaveCount(0);
  await expect(page.locator("nav button")).toHaveCount(10);
  for (const name of ["Listeners", "Certificates", "Implants", "Sessions", "Events", "Home", "Docs", "Index", "Users", "Settings"]) {
    await expect(page.getByRole("button", { name, exact: true }).first()).toBeVisible();
  }
  for (const name of ["Payload Pipelines", "Scripts", "Wordlists", "Modules", "Workflows", "WinRM Sessions", "Tunnels", "Profiles", "Functions", "Network Map", "Files", "Updates"]) {
    await expect(page.getByRole("button", { name, exact: true })).toHaveCount(0);
  }

  await page.getByRole("button", { name: "Sessions", exact: true }).first().click();
  await expect(page.getByRole("heading", { name: "Sessions", exact: true, level: 1 })).toBeVisible();
  await expect(page.getByTestId("real-beacons")).toBeVisible();
  await expect(page.getByTestId("real-beacons")).not.toContainText("Real agent plane");
  const commandConsole = page.getByTestId("command-console");
  if (await commandConsole.count()) {
    await expect(commandConsole.getByLabel("Executor")).toBeVisible();
    await expect(commandConsole.getByRole("textbox", { name: /Command|Executable/ })).toBeVisible();
    await expect(commandConsole.getByRole("button", { name: "Send", exact: true })).toBeVisible();
    await expect(commandConsole).not.toContainText("ui-health-check");
  }

  await page.getByRole("button", { name: "Events" }).click();
  await expect(page.getByRole("heading", { name: "Events", level: 1 })).toBeVisible();
  await expect(page.locator(".event-metrics")).toBeVisible();
  await expect(page.getByLabel("Show routine heartbeats and result receipts")).not.toBeChecked();
  await expect(page.getByRole("button", { name: "Emit fixture-live-window" })).toHaveCount(0);
  expect(browserMessages.join("\n")).not.toContain("ui-health-check");

  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByRole("heading", { name: "Specter", exact: true })).toBeVisible();
});

test("administrator manages implant profiles and builds from the context menu", async ({ page, request }) => {
  test.skip(!password, "SPECTER_ADMIN_PASSWORD is required for the live-stack test");
  const name = `pw-${Date.now()}`;
  try {
    await page.goto("/");
    await page.getByLabel("Username").fill(username);
    await page.getByLabel("Password").fill(password!);
    await page.getByRole("button", { name: "Sign in" }).click();
    await page.getByRole("button", { name: "Implants", exact: true }).click();
    await expect(page.getByTestId("implant-profiles")).toBeVisible();
    await expect(page.getByText(/Payload pipeline|release selector|development template|7\.0\.0-lab · Windows x64 EXE/i)).toHaveCount(0);
    await expect(page.locator(".row-menu")).toHaveCount(0);

    await page.getByRole("button", { name: "Create implant" }).click();
    const dialog = page.getByRole("dialog");
    await dialog.getByLabel("Name").fill(name);
    const listeners = dialog.getByLabel("Callback listener");
    const options = await listeners.locator("option").count();
    test.skip(options < 2, "an online listener is required");
    await listeners.selectOption({ index: 1 });
    await dialog.getByLabel("Interval (seconds)").fill("5");
    await dialog.getByLabel("Jitter (seconds)").fill("2");
    await dialog.getByRole("button", { name: "Save profile" }).click();

    const row = page.getByRole("row").filter({ hasText: name });
    await expect(row).toBeVisible();
    await row.click({ button: "right" });
    const buildAction = page.getByRole("menuitem", { name: /Build.*Windows x64 EXE/ });
    await expect(buildAction).toBeVisible();
    const download = page.waitForEvent("download");
    await buildAction.click();
    await download;
    await expect(page.getByTestId("implant-build-history").getByText("ready", { exact: true })).toBeVisible();
    await expect(page.getByTestId("implant-build-history").getByText("Windows x64 EXE", { exact: true })).toBeVisible();

    await row.click({ button: "right" });
    await page.getByRole("menuitem", { name: "Edit" }).click();
    await expect(dialog.getByLabel("Name")).toHaveValue(name);
    await dialog.getByRole("button", { name: "Save profile" }).click();

    page.once("dialog", confirmation => confirmation.accept());
    await row.click({ button: "right" });
    await page.getByRole("menuitem", { name: "Delete" }).click();
    await expect(row).toHaveCount(0);

    await page.getByRole("button", { name: "Sessions", exact: true }).first().click();
    const sessionTab = page.locator(".session-tabs button", { hasText: name });
    await expect(sessionTab).toBeVisible();
    await sessionTab.click();
    page.once("dialog", confirmation => confirmation.accept());
    await page.getByRole("button", { name: "Delete session", exact: true }).click();
    await expect(sessionTab).toHaveCount(0);
  } finally {
    const login = await request.post("/api/Accounts/authenticate", { data: { username, password } });
    if (login.ok()) {
      const admin = await login.json() as { jwtToken: string };
      const headers = { Authorization: `Bearer ${admin.jwtToken}` };
      const profiles = await request.get("/api/implants", { headers });
      if (profiles.ok()) {
        for (const profile of await profiles.json() as Array<{ id: string; name: string }>) {
          if (profile.name === name) await request.delete(`/api/implants/${encodeURIComponent(profile.id)}`, { headers });
        }
      }
      const sessions = await request.get("/api/gateway/sessions", { headers });
      if (sessions.ok()) {
        for (const session of await sessions.json() as Array<{ id: string; name: string }>) {
          if (session.name === name) await request.delete(`/api/gateway/sessions/${encodeURIComponent(session.id)}`, { headers });
        }
      }
    }
  }
});

test("viewer sees implant profiles and history without management actions", async ({ page, request }) => {
  test.skip(!password, "SPECTER_ADMIN_PASSWORD is required for the live-stack test");
  const viewer = `viewer-${Date.now()}`;
  const viewerPassword = "Viewer-Test-2026!";
  const login = await request.post("/api/Accounts/authenticate", { data: { username, password } });
  expect(login.ok()).toBeTruthy();
  const admin = await login.json() as { jwtToken: string };
  const authorization = { Authorization: `Bearer ${admin.jwtToken}` };
  const created = await request.post("/api/Accounts", {
    headers: authorization, data: { username: viewer, password: viewerPassword, enabled: true, roles: ["viewer"] },
  });
  expect(created.ok()).toBeTruthy();
  try {
    await page.goto("/");
    await page.getByLabel("Username").fill(viewer);
    await page.getByLabel("Password").fill(viewerPassword);
    await page.getByRole("button", { name: "Sign in" }).click();
    await page.getByRole("button", { name: "Implants", exact: true }).click();
    await expect(page.getByTestId("implant-profiles")).toBeVisible();
    await expect(page.getByRole("button", { name: "Create implant" })).toHaveCount(0);
    await expect(page.locator(".row-menu")).toHaveCount(0);
    await expect(page.getByRole("button", { name: /Build EXE|Edit|Delete/ })).toHaveCount(0);
    await expect(page.getByRole("menuitem", { name: /Build|Edit|Delete/ })).toHaveCount(0);
  } finally {
    await request.delete(`/api/Accounts/${encodeURIComponent(viewer)}`, { headers: authorization });
  }
});
