"use strict";

const { app, safeStorage } = require("electron");
const fs = require("node:fs");
const path = require("node:path");

function tokenPath() {
  return path.join(app.getPath("userData"), "daemon-token.bin");
}

function saveToken(token) {
  if (!safeStorage.isEncryptionAvailable()) {
    throw new Error("系统安全存储不可用，无法保存 daemon token。");
  }
  const encrypted = safeStorage.encryptString(String(token));
  const target = tokenPath();
  fs.mkdirSync(path.dirname(target), { recursive: true });
  fs.writeFileSync(target, encrypted, { mode: 0o600 });
}

function loadToken() {
  try {
    const raw = fs.readFileSync(tokenPath());
    return safeStorage.decryptString(raw);
  } catch {
    return "";
  }
}

function hasToken() {
  return loadToken() !== "";
}

function clearToken() {
  try {
    fs.rmSync(tokenPath(), { force: true });
  } catch {
    // A missing credential file is the desired end state.
  }
}

module.exports = { saveToken, loadToken, hasToken, clearToken };
