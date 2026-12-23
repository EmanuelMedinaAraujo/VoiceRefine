// Runs inside T3 Code's server; t3code/attach.mjs loads it there. Saves each ElevenLabs dictation,
// the audio T3 Code sends and the text that comes back, as a clip. It listens on Node's own
// diagnostics channels, so it sees the requests but cannot change or delay them.
"use strict";
const channel = require("node:diagnostics_channel");
const { mkdir, readdir, rm, writeFile } = require("node:fs/promises");
const os = require("node:os");
const path = require("node:path");
const zlib = require("node:zlib");

const LANGUAGES = { eng: "en", deu: "de", ger: "de" };
const DECODE = { gzip: zlib.gunzipSync, deflate: zlib.inflateSync, br: zlib.brotliDecompressSync, zstd: zlib.zstdDecompressSync };
const MAX_BYTES = 200 * 1024 * 1024;
const BYTES_PER_SECOND = 32000; // 16-bit mono at 16 kHz, the format of every clip

function encodingOf(headers) {
  for (let i = 0; i + 1 < headers.length; i += 2)
    if (String(headers[i]).toLowerCase() === "content-encoding") return String(headers[i + 1]).toLowerCase();
  return "";
}

// The length of a WAV file in seconds. Throws if it is not in the format of the clips.
function secondsOf(wav) {
  if (wav.toString("latin1", 0, 4) !== "RIFF" || wav.toString("latin1", 8, 12) !== "WAVE") throw new Error("not a WAV file");
  let known = false;
  for (let at = 12; at + 8 <= wav.length; ) {
    const id = wav.toString("latin1", at, at + 4);
    const size = wav.readUInt32LE(at + 4);
    const body = at + 8;
    if (id === "fmt ") {
      const [format, channels, rate, bits] = [wav.readUInt16LE(body), wav.readUInt16LE(body + 2), wav.readUInt32LE(body + 4), wav.readUInt16LE(body + 14)];
      if (format !== 1 || channels !== 1 || rate !== 16000 || bits !== 16)
        throw new Error(`need 16-bit mono at 16000 Hz, got format ${format}, ${channels} channel(s), ${rate} Hz, ${bits} bits`);
      known = true;
    } else if (id === "data") {
      const bytes = Math.min(size, wav.length - body);
      if (!known || bytes < 2) break;
      return bytes / BYTES_PER_SECOND;
    }
    at = body + size + (size % 2); // chunks are padded to an even length
  }
  throw new Error("WAV file without audio");
}

// 2026-12-22T16:55:59.834+01:00, in local time: the clip folders go by the local day.
function localTime(date) {
  const offset = -date.getTimezoneOffset();
  const two = (n) => String(Math.trunc(n)).padStart(2, "0");
  const zone = `${offset < 0 ? "-" : "+"}${two(Math.abs(offset) / 60)}:${two(Math.abs(offset) % 60)}`;
  return new Date(date.getTime() + offset * 60_000).toISOString().replace("Z", zone);
}

// Makes the folder for a new clip, for example 2026/12/22/rec007. Numbers count up through the day.
async function newClip(root, time) {
  const day = path.join(root, ...time.slice(0, 10).split("-"));
  await mkdir(day, { recursive: true, mode: 0o700 });
  const taken = (await readdir(day)).map((name) => Number(/^rec(\d{3,})$/.exec(name)?.[1] ?? 0));
  for (let next = Math.max(0, ...taken) + 1; ; next++) {
    const dir = path.join(day, `rec${String(next).padStart(3, "0")}`);
    try {
      await mkdir(dir, { mode: 0o700 });
      return dir;
    } catch (error) {
      if (error.code !== "EEXIST") throw error; // another dictation just took the number
    }
  }
}

async function save({ sent, received, encoding }, root) {
  const body = Buffer.concat(sent);
  // A multipart body starts with "--<boundary>\r\n".
  const boundary = body.subarray(2, body.indexOf("\r\n")).toString("latin1");
  const form = await new Response(body, { headers: { "content-type": `multipart/form-data; boundary=${boundary}` } }).formData();
  const file = form.get("file");
  if (!(file instanceof Blob) || file.type !== "audio/wav") return; // T3 Code's phone app can send m4a
  const reply = Buffer.concat(received);
  const { text, language_code: code } = JSON.parse((DECODE[encoding]?.(reply) ?? reply).toString("utf8"));
  if (typeof text !== "string" || !text.trim()) return;

  const audio = Buffer.from(await file.arrayBuffer());
  const seconds = secondsOf(audio);
  const time = localTime(new Date(Date.now() - seconds * 1000));
  const info = {
    status: "untouched",
    time,
    length_s: seconds.toFixed(3),
    language: LANGUAGES[code] ?? String(code || form.get("language_code") || "en"),
    engine: "elevenlabs",
    model: String(form.get("model_id") || "unknown"),
    trigger: "t3code",
  };
  const dir = await newClip(root, time);
  try {
    const write = (name, data) => writeFile(path.join(dir, name), data, { mode: 0o600 });
    await write("audio.wav", audio);
    await write("transcribed.txt", text);
    // Last, so a folder with an info.txt is always complete.
    await write("info.txt", Object.entries(info).map(([key, value]) => `${key}: ${value}\n`).join(""));
  } catch (error) {
    await rm(dir, { recursive: true, force: true });
    throw error;
  }
}

exports.install = function install({
  root = process.env.VOICEREFINE_DATA || path.join(os.homedir(), ".local/share/voicerefine"),
  origin = "https://api.elevenlabs.io",
  pathname = "/v1/speech-to-text",
} = {}) {
  const open = new WeakMap();
  const complain = (error) => console.error("voicerefine:", error?.message ?? error);
  const on = (name, handle) =>
    channel.subscribe(`undici:request:${name}`, (message) => {
      try {
        handle(message);
      } catch (error) {
        open.delete(message.request);
        complain(error);
      }
    });
  const keep = (message, list) => {
    const call = open.get(message.request);
    if (!call) return;
    call.bytes += message.chunk.length;
    if (call.bytes > MAX_BYTES) open.delete(message.request);
    else call[list].push(Buffer.from(message.chunk));
  };
  on("create", ({ request }) => {
    if (request.method === "POST" && String(request.origin) === origin && String(request.path).split("?")[0] === pathname)
      open.set(request, { sent: [], received: [], bytes: 0, ok: false, encoding: "" });
  });
  on("bodyChunkSent", (message) => keep(message, "sent"));
  on("headers", ({ request, response }) => {
    const call = open.get(request);
    if (!call) return;
    call.ok = response.statusCode >= 200 && response.statusCode < 300;
    call.encoding = encodingOf(response.headers);
  });
  on("bodyChunkReceived", (message) => keep(message, "received"));
  on("trailers", ({ request }) => {
    const call = open.get(request);
    open.delete(request);
    if (call?.ok) save(call, root).catch(complain);
  });
  on("error", ({ request }) => open.delete(request));
};
