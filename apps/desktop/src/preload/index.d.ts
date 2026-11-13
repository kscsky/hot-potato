import type { HotpotatoDesktopApi } from "./index";

declare global {
  interface Window {
    hotpotatoDesktop: HotpotatoDesktopApi;
  }
}

export {};
