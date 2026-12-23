// Run with: node --test t3code/hook.test.mjs
// T3_RUNTIME can name T3 Code's own program, to test attaching on the Node it ships.
import assert from "node:assert/strict";
import { execFile, spawn } from "node:child_process";
import { globSync, mkdirSync, mkdtempSync, readFileSync, rmSync, statSync, writeFileSync } from "node:fs";
import http from "node:http";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import path from "node:path";
import { after, test } from "node:test";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";
import { gzipSync } from "node:zlib";

const here = path.dirname(fileURLToPath(import.meta.url));
const root = mkdtempSync(path.join(tmpdir(), "voicerefine-test-"));
after(() => rmSync(root, { recursive: true, force: true }));
process.env.VOICEREFINE_DATA = path.join(root, "data");
const runtime = process.env.T3_RUNTIME ?? process.execPath;
const clips = () => globSync("**/info.txt", { cwd: process.env.VOICEREFINE_DATA }).sort();
const folders = () => globSync("*/*/*/rec*", { cwd: process.env.VOICEREFINE_DATA });
const until = async (done) => {
  for (let i = 0; i < 100 && !done(); i++) await new Promise((resolve) => setTimeout(resolve, 50));
};

function wav(seconds) {
  const data = Buffer.alloc(32000 * seconds, 7);
  const head = Buffer.alloc(44);
  head.write("RIFF"); head.writeUInt32LE(36 + data.length, 4); head.write("WAVEfmt ", 8);
  head.writeUInt32LE(16, 16); head.writeUInt16LE(1, 20); head.writeUInt16LE(1, 22);
  head.writeUInt32LE(16000, 24); head.writeUInt32LE(32000, 28); head.writeUInt16LE(2, 32); head.writeUInt16LE(16, 34);
  head.write("data", 36); head.writeUInt32LE(data.length, 40);
  return Buffer.concat([head, data]);
}

test("saves the audio and the text, and leaves the answer alone", async () => {
  let status = 200;
  const server = http.createServer((request, response) => {
    request.resume().on("end", () => {
      response.writeHead(status, { "content-type": "application/json", "content-encoding": "gzip" });
      response.end(gzipSync(JSON.stringify({ language_code: "eng", text: "Um, grüß dich – hello." })));
    });
  });
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  const origin = `http://127.0.0.1:${server.address().port}`;
  const send = (pathname, bytes, type) => {
    const form = new FormData();
    form.set("model_id", "scribe_v3");
    form.set("file", new File([bytes], "dictation.wav", { type }));
    return fetch(origin + pathname, { method: "POST", body: form }).then((response) => response.json());
  };
  await send("/v1/speech-to-text", wav(1), "audio/wav"); // before the hook: fetch is already in use
  createRequire(import.meta.url)("./hook.cjs").install({ origin });

  const answer = await send("/v1/speech-to-text", wav(3), "audio/wav");
  assert.equal(answer.text, "Um, grüß dich – hello.");
  await until(() => clips().length);
  const dir = path.join(process.env.VOICEREFINE_DATA, path.dirname(clips()[0]));
  assert.equal(readFileSync(path.join(dir, "transcribed.txt"), "utf8"), "Um, grüß dich – hello.");
  assert.deepEqual(readFileSync(path.join(dir, "audio.wav")), wav(3));
  const info = readFileSync(path.join(dir, "info.txt"), "utf8");
  for (const line of ["status: untouched", "length_s: 3.000", "language: en", "engine: elevenlabs", "model: scribe_v3", "trigger: t3code"])
    assert.ok(info.includes(line + "\n"), `${line} missing in\n${info}`);

  assert.match(info, /^time: \d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}[+-]\d\d:\d\d$/m);
  const time = /^time: (.*)$/m.exec(info)[1];
  assert.ok(Math.abs(Date.now() - 3000 - Date.parse(time)) < 5000, `${time} is not when the dictation started`);
  assert.equal(path.dirname(clips()[0]), path.join(...time.slice(0, 10).split("-"), "rec001"));
  assert.equal(statSync(path.join(dir, "audio.wav")).mode & 0o777, 0o600);

  await send("/v1/text-to-speech", wav(1), "audio/wav");
  await send("/v1/speech-to-text", wav(1), "audio/mp4");
  await send("/v1/speech-to-text", Buffer.from("not audio"), "audio/wav");
  status = 401;
  await send("/v1/speech-to-text", wav(1), "audio/wav");
  await new Promise((resolve) => setTimeout(resolve, 300));
  assert.equal(folders().length, 1, "only the successful WAV dictation is saved");

  // The next ones count on from the highest number, also when two finish together.
  status = 200;
  mkdirSync(path.join(path.dirname(dir), "rec007"));
  await Promise.all([send("/v1/speech-to-text", wav(1), "audio/wav"), send("/v1/speech-to-text", wav(1), "audio/wav")]);
  await until(() => clips().length === 3);
  assert.deepEqual(clips().map((clip) => path.basename(path.dirname(clip))), ["rec001", "rec008", "rec009"]);
  server.close();
});

test("attaches to a running server once and closes its debugger", async (t) => {
  const busy = await fetch("http://127.0.0.1:9229/json/list").then(() => true, () => false);
  if (busy) return t.skip("port 9229 is in use");
  const main = path.join(root, "apps/server/dist/bin.mjs");
  mkdirSync(path.dirname(main), { recursive: true });
  writeFileSync(main, `import dc from "node:diagnostics_channel";
    setInterval(() => console.log(dc.hasSubscribers("undici:request:create")), 100);`);
  const env = { ...process.env, ELECTRON_RUN_AS_NODE: "1" };
  const server = spawn(runtime, [main], { env });
  let output = "";
  server.stdout.on("data", (chunk) => (output += chunk));
  try {
    await until(() => output.includes("false"));
    const attach = () => promisify(execFile)(runtime, [path.join(here, "attach.mjs"), String(server.pid)], { env });
    assert.match((await attach()).stdout, /loaded/);
    await until(() => output.includes("true"));
    assert.ok(output.includes("true"), "the hook does not listen");
    await new Promise((resolve) => setTimeout(resolve, 1000));
    await assert.rejects(fetch("http://127.0.0.1:9229/json/list"), "the debugger is still open");
    assert.match((await attach()).stdout, /already in/);
    assert.equal(server.exitCode, null);
    await assert.rejects(promisify(execFile)(runtime, [path.join(here, "attach.mjs"), String(process.pid)], { env }), /is not T3 Code's server/);
  } finally {
    server.kill();
  }
});
