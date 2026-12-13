/** Build ui/dist and set CK_TEST_BINARY before running this browser regression.
 * Uses a disposable backend/database/profile and fixture model metadata; sends no model messages.
 */
import assert from "node:assert/strict";
import { mkdirSync } from "node:fs";
import path from "node:path";
import { createTestEnvironment } from "./ui-test-environment.mjs";
import { launchBrowser, delay } from "./ui-browser.mjs";

const codexModels = ["gpt-6.1-sol", "gpt-6-sol", "gpt-6-luna", "gpt-5.4"];
const names = ["first", "second", "third", "fourth"];
const config = {
  contextWindowTokens: 480000,
  compactLimitTokens: 450000,
  source: "model_catalog",
  hasCodex: true,
  hasClaudeCode: true,
  hasPi: true,
  hasDevin: true,
  hasAgy: true,
  supportsAgyWebSession: true,
  agyDefaultModel: "gemini-first",
  agyDefaultReasoningEffort: "high",
  agyModels: ["gemini-first", "gemini-second"].map((model) => ({
    model,
    displayName: model,
    defaultReasoningEffort: "high",
    supportedReasoningEfforts: ["low", "high"],
    effortAdjustable: true,
  })),
  supportsWebSession: true,
  supportsPiWebSession: true,
  piRpcCompatible: true,
  supportsDevinWebSession: true,
  supportsGoalMode: false,
  webSessionMinCodexVersion: "0.1.0",
  goalModeMinCodexVersion: "0.1.0",
  models: codexModels.map((model) => ({
    model,
    displayName: model,
    defaultReasoningEffort: "high",
    supportedReasoningEfforts: ["low", "high"],
  })),
  piModels: [
    ...names,
    ...Array.from({ length: 400 }, (_, i) => `extra-${i}`),
  ].map((id) => ({
    provider: id === "fourth" ? "other-fixture" : "fixture",
    id,
    name: `Fixture ${id}`,
    reasoning: true,
    input: ["text"],
    contextWindow: 480000,
    maxTokens: 64000,
  })),
  devinModels: names.map((model) => ({
    model,
    displayName: `Fixture ${model}`,
    family: model,
    description: "Fixture model",
    defaultReasoningEffort: "high",
    supportedReasoningEfforts: ["high"],
  })),
};

let env;
let browser;
const errors = [];
const passed = [];
try {
  env = await createTestEnvironment({ sessionCount: 1 });
  browser = await launchBrowser();
  const page = await browser.cdp.page();
  browser.cdp.on("Runtime.exceptionThrown", (event, sid) => {
    if (sid === page.sessionId) {
      errors.push(
        event.exceptionDetails.exception?.description ||
          event.exceptionDetails.text,
      );
    }
  });
  await page.viewport(1440, 900);
  await page.command("Page.addScriptToEvaluateOnNewDocument", {
    source: `(() => {
      localStorage.setItem('codekanban-web-session-pi-frequent-models', JSON.stringify(['fixture/first']));
      localStorage.setItem('codekanban-web-session-codex-recent-models', JSON.stringify(['__codex_selection__:' + JSON.stringify(['gpt-6.1-sol', 'high'])]));
      localStorage.setItem('codekanban-web-session-devin-frequent-models', JSON.stringify(['first']));
      const fetchOriginal = window.fetch;
      window.fetch = function(input, init) {
        const url = String(input instanceof Request ? input.url : input);
        if (url.includes('/web-sessions/runtime-config')) {
          return Promise.resolve(new Response(${JSON.stringify(JSON.stringify({ item: config }))}, {headers:{'Content-Type':'application/json'}}));
        }
        return fetchOriginal.call(this, input, init);
      };
    })();`,
  });
  const menuVisible =
    "document.querySelector('.model-picker-panel')?.checkVisibility()";
  const searchInput = ".model-picker-panel .model-picker-search-header input";
  const normalize = (text) => text.replace(/[^a-z0-9]/gi, "").toLowerCase();
  let activeSessionId;
  async function openMenu() {
    const point = await page.evaluate(`(() => {
      const rect = document.querySelector('.model-picker-trigger').getBoundingClientRect();
      return { x: rect.x + rect.width / 2, y: rect.y + rect.height / 2 };
    })()`);
    await page.command("Input.dispatchMouseEvent", {
      type: "mouseMoved",
      ...point,
    });
    await delay(50);
    assert.equal(
      await page.evaluate("Boolean(" + menuVisible + ")"),
      false,
      "Hover must not open the picker",
    );
    await page.click(".model-picker-trigger");
    await page.wait(menuVisible);
    await page.wait(
      "document.querySelector('.model-picker-panel').offsetWidth > 400",
    );
  }
  async function verifySearchDismissal(
    agent,
    query,
    { composing = false, blurOnly = false, lateCompositionEnd = false } = {},
  ) {
    await openMenu();
    await page.click(searchInput);
    if (composing) {
      await page.evaluate(
        `document.querySelector(${JSON.stringify(searchInput)}).dispatchEvent(new CompositionEvent('compositionstart', {bubbles:true}))`,
      );
    }
    await page.command("Input.insertText", { text: query });
    await page.command("Input.dispatchMouseEvent", {
      type: "mouseMoved",
      x: 700,
      y: 300,
    });
    await delay(450);
    assert.equal(
      await page.evaluate(`Boolean(${menuVisible})`),
      true,
      "The search must stay open while typing even if the pointer leaves",
    );
    if (blurOnly) {
      // Moving focus within the picker must not cancel an explicit selection.
      await page.evaluate(
        `document.querySelector(${JSON.stringify(searchInput)}).blur()`,
      );
    } else {
      await page.click("[contenteditable=true]");
    }
    if (lateCompositionEnd) {
      await page.evaluate(
        `document.querySelector(${JSON.stringify(searchInput)}).dispatchEvent(new CompositionEvent('compositionend', {bubbles:true}))`,
      );
      await delay(50);
    }
    assert.equal(
      await page.evaluate(
        `document.activeElement === document.querySelector(${JSON.stringify(searchInput)})`,
      ),
      false,
      "Ending composition after blur must not steal focus back to the search",
    );
    if (blurOnly) {
      assert.equal(await page.evaluate("Boolean(" + menuVisible + ")"), true);
      await page.click(".model-picker-trigger");
    }
    await page.wait("!(" + menuVisible + ")", 2500);
    await openMenu();
    assert.equal(
      await page.evaluate(
        `document.querySelector(${JSON.stringify(searchInput)}).value`,
      ),
      "",
      "Dismissal must clear the previous query before reopening",
    );
    await page.click("[contenteditable=true]");
    await page.wait(`!(${menuVisible})`, 2500);
    const name = `${agent}: ${composing ? "unfinished IME" : "search"} / ${blurOnly ? "blur without pointer movement" : "outside click"}${lateCompositionEnd ? " / delayed compositionend" : ""}`;
    passed.push(name);
    console.log("PASS", name);
  }
  async function selectOption(
    agent,
    label,
    { query, composing = false, recent = false } = {},
  ) {
    await openMenu();
    if (query) {
      await page.click(searchInput);
      await page.command("Input.insertText", { text: query });
      await delay(100);
    }
    if (composing) {
      // A row can be selected before compositionend arrives, then move into Recently Used.
      await page.evaluate(
        `document.querySelector(${JSON.stringify(searchInput)}).dispatchEvent(new CompositionEvent('compositionstart', {bubbles:true}))`,
      );
    }
    const optionPoint = () =>
      page.evaluate(`(() => {
      const option = [...document.querySelectorAll('.model-picker-panel .model-picker-model-item')].find(e =>
        e.innerText.replace(/[^a-z0-9]/gi, '').toLowerCase().includes(${JSON.stringify(normalize(label))}) &&
        (!${recent} || e.querySelector('.model-picker-remove-btn'))
      );
      if (!option) throw Error('Missing option: ' + ${JSON.stringify(label)});
      option.scrollIntoView({block:'nearest', behavior:'instant'});
      const r = option.getBoundingClientRect();
      return {x:r.x+40,y:r.y+r.height/2};
    })()`);
    let point = await optionPoint();
    await page.command("Input.dispatchMouseEvent", {
      type: "mouseMoved",
      ...point,
    });
    await delay(150);
    point = await optionPoint();
    await page.command("Input.dispatchMouseEvent", {
      type: "mousePressed",
      button: "left",
      clickCount: 1,
      ...point,
    });
    await page.command("Input.dispatchMouseEvent", {
      type: "mouseReleased",
      button: "left",
      clickCount: 1,
      ...point,
    });
    try {
      if (!recent) {
        const effort =
          ".model-picker-effort-item:is(.is-selected, .is-suggested)";
        await page.wait(
          "document.querySelector(" + JSON.stringify(effort) + ")",
        );
        await page.click(effort);
      }
      await page.wait(`!(${menuVisible})`, 2500);
    } catch (error) {
      console.log(
        "failed selection",
        agent,
        label,
        point,
        await page.evaluate(`(() => {
        const menu=document.querySelector('.model-picker-panel');
        const hit=document.elementFromPoint(${point.x},${point.y});
        return {selected:document.querySelector('.model-select')?.innerText,menu:menu?.innerText,hit:hit?.outerHTML,errors:${JSON.stringify(errors)}};
      })()`),
      );
      const dir = path.join(env.root, "output/model-picker-regression");
      mkdirSync(dir, { recursive: true });
      await page.screenshot(path.join(dir, `${agent}-failure.png`));
      throw error;
    }
    const selected = await page.evaluate(
      "document.querySelector('.model-select').innerText",
    );
    assert.ok(
      selected.trim(),
      "The selection must remain visible after dismissal",
    );
    // No navigation/reload between selections: the same selector must remain usable.
    await page.command("Input.dispatchMouseEvent", {
      type: "mouseMoved",
      x: 700,
      y: 300,
    });
    await delay(400);
    assert.equal(await page.evaluate(`Boolean(${menuVisible})`), false);
    const { items } = await env.request(
      `/projects/${env.project.id}/web-sessions`,
    );
    const expectedModel =
      agent === "pi"
        ? `${label === "fourth" ? "other-fixture" : "fixture"}/${label}`
        : agent === "claude"
          ? label.toLowerCase()
          : label;
    assert.equal(
      items.find((session) => session.id === activeSessionId)?.model,
      expectedModel,
    );
    const name = `${agent}: ${label}${query ? " / search" : ""}${composing ? " / unfinished composition" : ""}${recent ? " / recently used" : ""}`;
    passed.push(name);
    console.log("PASS", name);
  }

  for (const agent of ["pi", "codex", "devin", "claude"]) {
    const initialModel =
      agent === "pi"
        ? "fixture/first"
        : agent === "codex"
          ? codexModels[0]
          : agent === "claude"
            ? "sonnet"
            : "first";
    const { item: session } = await env.request(
      `/projects/${env.project.id}/web-sessions`,
      {
        worktreeId: env.worktree.id,
        agent,
        claudeRuntime: "",
        model: initialModel,
        reasoningEffort: "high",
        workflowMode: "default",
        permissionLevel: "standard",
        autoRetryEnabled: false,
        codexFastMode: false,
        title: `${agent} model selector regression`,
      },
    );
    activeSessionId = session.id;
    await page.navigate(
      `${env.origin}/#/project/${env.project.id}?tab=web&webSessionId=${session.id}`,
    );
    await page.wait(
      "document.querySelector('.model-select') && document.querySelector('[contenteditable=true]')",
      40000,
    );
    await delay(300);
    if (agent === "claude") {
      await selectOption(agent, "Opus");
      await selectOption(agent, "Haiku");
    } else {
      const labels = agent === "codex" ? codexModels : names;
      await selectOption(agent, labels[1]);
      await selectOption(agent, labels[2], { query: labels[2] });
      await selectOption(agent, labels[3], {
        query: labels[3],
        composing: true,
      });
      await selectOption(agent, labels[0], { recent: true });
      await openMenu();
      await page.click(searchInput);
      await page.evaluate(
        `document.querySelector(${JSON.stringify(searchInput)}).dispatchEvent(new CompositionEvent('compositionstart', {bubbles:true}))`,
      );
      await page.command("Input.dispatchMouseEvent", {
        type: "mouseMoved",
        x: 700,
        y: 300,
      });
      await delay(450);
      assert.equal(
        await page.evaluate(`Boolean(${menuVisible})`),
        true,
        "Typing must keep the catalog open",
      );
      await page.evaluate(`(() => {
        const input = document.querySelector(${JSON.stringify(searchInput)});
        input.dispatchEvent(new KeyboardEvent('keydown', {key:'Escape',bubbles:true,isComposing:true}));
      })()`);
      assert.equal(
        await page.evaluate(`Boolean(${menuVisible})`),
        true,
        "IME cancellation must not dismiss the catalog",
      );
      await page.evaluate(`(() => {
        const input = document.querySelector(${JSON.stringify(searchInput)});
        input.dispatchEvent(new CompositionEvent('compositionend', {bubbles:true}));
        input.dispatchEvent(new KeyboardEvent('keydown', {key:'Escape',bubbles:true}));
      })()`);
      await page.wait(`!(${menuVisible})`, 2500);
      passed.push(`${agent}: composition protection and Escape dismissal`);
      console.log("PASS", passed.at(-1));
      await verifySearchDismissal(agent, labels[1], { blurOnly: true });
      await verifySearchDismissal(agent, labels[1], { composing: true });
      await verifySearchDismissal(agent, labels[1], {
        composing: true,
        blurOnly: true,
        lateCompositionEnd: true,
      });
    }
    await openMenu();
    await page.click("[contenteditable=true]");
    await page.command("Input.dispatchMouseEvent", {
      type: "mouseMoved",
      x: 700,
      y: 300,
    });
    await page.wait(`!(${menuVisible})`, 2500);
    passed.push(`${agent}: outside click after reopening`);
    console.log("PASS", passed.at(-1));
  }
  // Restore a saved draft with a non-default model, effort and auto-compact threshold.
  const savedDraft = {
    id: "draft_agy_fixture",
    projectId: env.project.id,
    worktreeId: env.worktree.id,
    agent: "agy",
    model: "gemini-second",
    reasoningEffort: "low",
    contextWindowSetting: 500000,
  };
  await page.command("Page.addScriptToEvaluateOnNewDocument", {
    source: `localStorage.setItem('workspace-web-session-draft-tabs', JSON.stringify(${JSON.stringify({ [env.project.id]: [savedDraft] })}));
      window.fixtureDraftLoaded = true;`,
  });
  await page.command("Page.reload");
  await page.wait(
    "window.fixtureDraftLoaded && document.querySelector('.desktop-header-icon-button')",
  );
  await page.click(".desktop-header-icon-button");
  await page.wait(
    "document.querySelector('.model-picker-trigger')?.textContent.includes('gemini-second')",
  );
  await page.wait(
    "document.querySelector('.model-picker-trigger-effort')?.textContent.trim() === 'Low'",
  );
  await page.click(".composer-settings-trigger");
  await page.wait(
    "document.querySelector('.context-window-setting .n-select')?.textContent.includes('500K')",
  );
  passed.push("agy: restore draft model, effort and auto-compact threshold");
  console.log("PASS", passed.at(-1));
  assert.deepEqual(
    errors,
    [],
    "The browser must not report uncaught exceptions",
  );
  console.log(JSON.stringify({ checks: passed.length, errors }, null, 2));
} finally {
  if (browser) await browser.close();
  if (env) await env.close();
}
