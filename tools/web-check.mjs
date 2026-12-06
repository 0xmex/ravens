// Runs Muninn's WebAssembly build under Node on log files, the way the web page does (files as Blob streams), and
// prints the report: one file gives the session report, several give the comparison. With --findings first it prints
// the findings.json of one session instead. --addons <folder> passes the folder's files like the page's mod folder
// picker (paths start with the folder's name).
// Usage: node tools/web-check.mjs [--addons <folder>] [--findings [--limits <intervals>,<hitches>[,<messages>]]]
//        <wasm_exec.js> <muninn.wasm> <console.log> [<console.log> ...]
import { readFile, readdir } from "node:fs/promises";
import path from "node:path";
import { openAsBlob } from "node:fs";
import { pathToFileURL } from "node:url";

const argv = process.argv.slice(2);
let addons = null; // --addons <folder>
if (argv[0] === "--addons") {
  addons = argv[1];
  argv.splice(0, 2);
}
const findings = argv[0] === "--findings";
if (findings) argv.shift();
let limits = {}; // --limits <intervals>,<hitches>[,<messages>] after --findings
if (argv[0] === "--limits") {
  const [intervals, hitches, messages] = argv[1].split(",").map(Number);
  limits = { intervals, hitches };
  if (messages !== undefined) limits.messages = messages;
  argv.splice(0, 2);
}
const [execJs, wasmPath, ...logs] = argv;
if (!execJs || !wasmPath || logs.length === 0) {
  console.error("usage: node tools/web-check.mjs <wasm_exec.js> <muninn.wasm> <console.log> [...]");
  process.exit(2);
}
await import(pathToFileURL(execJs).href); // defines globalThis.Go
const go = new Go();
const { instance } = await WebAssembly.instantiate(await readFile(wasmPath), go.importObject);
go.run(instance); // returns when the page would close; the API is set synchronously before select{}
const sessions = await Promise.all(logs.map(async (p) => ({ name: p, file: await openAsBlob(p) })));
const mods = [];
if (addons) {
  const base = path.dirname(path.resolve(addons));
  for (const e of await readdir(addons, { recursive: true, withFileTypes: true })) {
    if (!e.isFile()) continue;
    const full = path.join(e.parentPath, e.name);
    mods.push({ path: path.relative(base, full).split(path.sep).join("/"), file: await openAsBlob(full) });
  }
}
let out;
if (sessions.length > 1) {
  const result = await muninn.compare(sessions);
  out = findings ? result.findings : result.report;
}
else {
  const result = await muninn.analyse(sessions[0], limits, mods);
  out = findings ? result.findings : result.report;
}
process.stdout.write(out);
process.exit(0);
