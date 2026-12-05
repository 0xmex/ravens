// Runs Muninn's WebAssembly build under Node on log files, the way the web page does (files as Blob streams), and
// prints the report: one file gives the session report, several give the comparison.
// Usage: node tools/web-check.mjs <wasm_exec.js> <muninn.wasm> <console.log> [<console.log> ...]
import { readFile } from "node:fs/promises";
import { openAsBlob } from "node:fs";
import { pathToFileURL } from "node:url";

const [execJs, wasmPath, ...logs] = process.argv.slice(2);
if (!execJs || !wasmPath || logs.length === 0) {
  console.error("usage: node tools/web-check.mjs <wasm_exec.js> <muninn.wasm> <console.log> [...]");
  process.exit(2);
}
await import(pathToFileURL(execJs).href); // defines globalThis.Go
const go = new Go();
const { instance } = await WebAssembly.instantiate(await readFile(wasmPath), go.importObject);
go.run(instance); // returns when the page would close; the API is set synchronously before select{}
const sessions = await Promise.all(logs.map(async (p) => ({ name: p, file: await openAsBlob(p) })));
const out = sessions.length === 1 ? await muninn.report(sessions[0]) : await muninn.compare(sessions);
process.stdout.write(out);
process.exit(0);
