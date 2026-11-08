"use strict";

function parseDeepLink(raw) {
  if (typeof raw !== "string" || raw.trim() === "") return null;
  if (raw.includes("..") || raw.includes("\\")) return null;
  let parsed;
  try {
    parsed = new URL(raw.trim());
  } catch {
    return null;
  }
  if (parsed.protocol !== "hotpotato:") return null;
  const path = `${parsed.hostname}${parsed.pathname}`.replace(/\/+/g, "/");
  if (!/^w\/[A-Za-z0-9._-]+(\/issues\/[0-9a-fA-F-]+)?$/.test(path)) {
    return null;
  }
  return `/w/${path.slice(2)}`;
}

function isSafeExternal(url) {
  try {
    const parsed = new URL(url);
    return parsed.protocol === "https:" || parsed.protocol === "http:";
  } catch {
    return false;
  }
}

module.exports = { parseDeepLink, isSafeExternal };
