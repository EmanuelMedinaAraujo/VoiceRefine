// Loads hook.cjs into the running T3 Code server. The server's Node opens its debugger on localhost
// when it gets SIGUSR1; this connects, loads the hook, and closes the debugger again.
// Run it with t3code/attach. Exits 0 when the hook is in, also when it already was.
import { readFileSync, readlinkSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const SIGUSR1 = 10;
const pid = Number(process.argv[2]);
const hook = path.join(path.dirname(fileURLToPath(import.meta.url)), "hook.cjs");
const debuggerUrl = "http://127.0.0.1:9229/json/list";

function fail(message) {
  console.error("voicerefine: " + message);
  process.exit(1);
}

// SIGUSR1 ends a process that does not handle it, so be sure this is the server and that it does.
if (!Number.isInteger(pid) || pid <= 1) fail("no T3 Code server is running");
const args = readFileSync(`/proc/${pid}/cmdline`, "utf8").split("\0");
if (!args.some((arg) => /\/apps\/server\/dist\/bin\.mjs$/.test(arg))) fail(`process ${pid} is not T3 Code's server`);
const caught = BigInt("0x" + /SigCgt:\s*([0-9a-f]+)/.exec(readFileSync(`/proc/${pid}/status`, "utf8"))[1]);
if (!((caught >> BigInt(SIGUSR1 - 1)) & 1n)) fail("T3 Code's server no longer opens its debugger; its dictations are not saved");

const targets = async () => {
  try {
    return await (await fetch(debuggerUrl, { signal: AbortSignal.timeout(500) })).json();
  } catch {
    return null;
  }
};
if (await targets()) fail("another program's debugger is open on port 9229; trying again later");
process.kill(pid, "SIGUSR1");
let target;
for (let i = 0; i < 50 && !target; i++) {
  await new Promise((resolve) => setTimeout(resolve, 100));
  target = (await targets())?.[0];
}
if (!target) fail("T3 Code's server did not open its debugger");

const socket = new WebSocket(target.webSocketDebuggerUrl);
await new Promise((resolve, reject) => {
  socket.onopen = resolve;
  socket.onerror = () => reject(new Error("cannot connect to the debugger"));
});
// The debugger closes itself shortly after this connection ends; closing it waits for that.
const expression = `(() => {
  if (process.pid !== ${pid}) return "other process";
  setTimeout(() => process.getBuiltinModule("node:inspector").close(), 500);
  const key = Symbol.for("voicerefine.t3code.clips");
  if (globalThis[key]) return "already in";
  const { createRequire } = process.getBuiltinModule("node:module");
  const require = createRequire(${JSON.stringify(hook)});
  delete require.cache[${JSON.stringify(hook)}]; // an older hook may have been loaded from the same path
  require(${JSON.stringify(hook)}).install();
  globalThis[key] = true;
  return "loaded";
})()`;
const reply = await new Promise((resolve, reject) => {
  setTimeout(() => reject(new Error("the debugger did not answer")), 5000).unref();
  socket.onmessage = (event) => resolve(JSON.parse(event.data));
  socket.send(JSON.stringify({ id: 1, method: "Runtime.evaluate", params: { expression, returnByValue: true } }));
}).finally(() => socket.close());
const result = reply.result?.result?.value;
if (result !== "loaded" && result !== "already in")
  fail(reply.result?.exceptionDetails?.exception?.description ?? result ?? "the hook did not load");
console.log(`voicerefine: ${result}, T3 Code's server is process ${pid} (${readlinkSync(`/proc/${pid}/exe`)})`);
