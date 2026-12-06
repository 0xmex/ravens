// Runs Muninn's WebAssembly build under Node on log files, the way the web page does (files as Blob streams), and
// prints the report: one file gives the session report, several give the comparison. With --findings first it prints
// the findings.json of one session instead.
// Usage: node tools/web-check.mjs [--findings [--limits <intervals>,<hitches>]] <wasm_exec.js> <muninn.wasm> <console.log> [<console.log> ...]
import { readFile } from "node:fs/promises";
import { openAsBlob } from "node:fs";
import { pathToFileURL } from "node:url";

const argv = process.argv.slice(2);
const findings = argv[0] === "--findings";
if (findings) argv.shift();
let limits; // --limits <intervals>,<hitches> after --findings
if (argv[0] === "--limits") {
  const [intervals, hitches] = argv[1].split(",").map(Number);
  limits = { intervals, hitches };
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
let out;
if (findings) out = (await (limits ? muninn.analyse(sessions[0], limits) : muninn.analyse(sessions[0]))).findings;
else out = sessions.length === 1 ? await muninn.report(sessions[0]) : await muninn.compare(sessions);
process.stdout.write(out);
process.exit(0);
