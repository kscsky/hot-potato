"use strict";

const { contextBridge, ipcRenderer } = require("electron");

const api = {
  daemon: {
    status: () => ipcRenderer.invoke("daemon:status"),
    hasToken: () => ipcRenderer.invoke("daemon:has-token"),
    setToken: (token) => ipcRenderer.invoke("daemon:set-token", token),
    clearToken: () => ipcRenderer.invoke("daemon:clear-token"),
    start: () => ipcRenderer.invoke("daemon:start"),
    stop: () => ipcRenderer.invoke("daemon:stop"),
    restart: () => ipcRenderer.invoke("daemon:restart"),
    logs: (limit) => ipcRenderer.invoke("daemon:logs", limit),
    onLog: (callback) => {
      const listener = (_event, line) => callback(line);
      ipcRenderer.on("daemon:log", listener);
      return () => ipcRenderer.removeListener("daemon:log", listener);
    },
    onState: (callback) => {
      const listener = (_event, state) => callback(state);
      ipcRenderer.on("daemon:state", listener);
      return () => ipcRenderer.removeListener("daemon:state", listener);
    },
  },
  workspace: {
    open: (targetPath) => ipcRenderer.invoke("workspace:open", targetPath),
  },
  notifications: {
    test: () => ipcRenderer.invoke("notifications:test"),
  },
  onDeepLink: (callback) => {
    const listener = (_event, target) => callback(target);
    ipcRenderer.on("deep-link", listener);
    return () => ipcRenderer.removeListener("deep-link", listener);
  },
};

contextBridge.exposeInMainWorld("hotpotato", Object.freeze(api));
