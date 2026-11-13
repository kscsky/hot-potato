import { contextBridge, ipcRenderer } from "electron";
import type { BindResult, DesktopState, SaveConfigPatch } from "../shared/types";

const api = {
  getState: (): Promise<DesktopState> => ipcRenderer.invoke("desktop:get-state"),
  saveConfig: (patch: SaveConfigPatch): Promise<DesktopState> => ipcRenderer.invoke("desktop:save-config", patch),
  startDaemon: (): Promise<DesktopState> => ipcRenderer.invoke("desktop:start-daemon"),
  stopDaemon: (): Promise<DesktopState> => ipcRenderer.invoke("desktop:stop-daemon"),
  restartDaemon: (): Promise<DesktopState> => ipcRenderer.invoke("desktop:restart-daemon"),
  pickDirectory: (): Promise<string | null> => ipcRenderer.invoke("desktop:pick-directory"),
  bindRepo: (id: string, path: string): Promise<BindResult> => ipcRenderer.invoke("desktop:bind-repo", { id, path }),
  unbindRepo: (id: string): Promise<BindResult> => ipcRenderer.invoke("desktop:unbind-repo", { id }),
  openMain: (): Promise<void> => ipcRenderer.invoke("desktop:open-main"),
  onStateChanged: (callback: (state: DesktopState) => void): (() => void) => {
    const listener = (_event: Electron.IpcRendererEvent, state: DesktopState): void => callback(state);
    ipcRenderer.on("desktop:state-changed", listener);
    return () => ipcRenderer.removeListener("desktop:state-changed", listener);
  },
};

export type HotpotatoDesktopApi = typeof api;

contextBridge.exposeInMainWorld("hotpotatoDesktop", api);
