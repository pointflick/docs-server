// Regression test for UI.kindCheckbox toggle semantics (util.js).
// Run: node --test internal/adminui/kindcheckbox.test.mjs
// (also executed by kindcheckbox_regression_test.go under `go test`).
//
// Bug history: a manual label-click toggle handler double-toggled when the
// click landed directly on the checkbox (native activation flips it first,
// then the handler flipped it back), so kinds could not be unchecked.
// The helper must toggle exactly once per click: native activation when the
// input itself is the target, explicit toggle + preventDefault otherwise
// (label text / icon clicks, where native label forwarding is unreliable
// for SVG children in some browsers).
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

class FakeEl {
  constructor(tag) {
    this.tagName = tag.toUpperCase();
    this.children = [];
    this.listeners = {};
    this.dataset = {};
    this.checked = false;
    this.value = "";
    this.className = "";
    this.textContent = "";
    this.innerHTML = "";
  }
  appendChild(c) { this.children.push(c); return c; }
  addEventListener(t, f) { (this.listeners[t] ??= []).push(f); }
  dispatchClick(target) {
    const ev = { target, defaultPrevented: false, preventDefault() { this.defaultPrevented = true; } };
    for (const f of this.listeners.click || []) f(ev);
    return ev;
  }
}

// Minimal browser click simulation: a click on the input itself toggles it
// natively (pre-activation) before bubbling to the label; a click anywhere
// else in the label forwards to the input only when not prevented.
function browserClick(label, target) {
  const inp = label.children[0];
  if (target === inp) inp.checked = !inp.checked; // native pre-activation
  const ev = label.dispatchClick(target);
  if (target !== inp && !ev.defaultPrevented) inp.checked = !inp.checked; // label forwarding
}

globalThis.window = globalThis;
globalThis.document = {
  createElement: t => new FakeEl(t),
  createTextNode: t => ({ textContent: t }),
  getElementById: () => null,
};
globalThis.sessionStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
window.Icons = { iconSpan: () => "" };

const utilPath = path.join(path.dirname(fileURLToPath(import.meta.url)), "ui", "js", "util.js");
(0, eval)(fs.readFileSync(utilPath, "utf8"));
const { kindCheckbox } = window.UI;

test("clicking label text toggles exactly once", () => {
  const lab = kindCheckbox("ring", true);
  const inp = lab.children[0];
  const textSpan = lab.children[2];
  browserClick(lab, textSpan);
  assert.equal(inp.checked, false);
  browserClick(lab, textSpan);
  assert.equal(inp.checked, true);
});

test("clicking the icon toggles exactly once", () => {
  const lab = kindCheckbox("device", false);
  const inp = lab.children[0];
  const iconSpan = lab.children[1];
  browserClick(lab, iconSpan);
  assert.equal(inp.checked, true);
  browserClick(lab, iconSpan);
  assert.equal(inp.checked, false);
});

test("clicking the checkbox itself toggles exactly once (no double toggle)", () => {
  const lab = kindCheckbox("edge", true);
  const inp = lab.children[0];
  browserClick(lab, inp);
  assert.equal(inp.checked, false);
  browserClick(lab, inp);
  assert.equal(inp.checked, true);
});

test("clicking the label element itself toggles exactly once", () => {
  const lab = kindCheckbox("rx", true);
  const inp = lab.children[0];
  browserClick(lab, lab);
  assert.equal(inp.checked, false);
});
