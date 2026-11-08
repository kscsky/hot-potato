"use strict";

const { spawn } = require("node:child_process");
const path = require("node:path");

const electron = require("electron");
const child = spawn(electron, [path.resolve(__dirname, "..")], {
  stdio: "inherit",
  windowsHide: false,
});
child.on("exit", (code) => process.exit(code ?? 0));
