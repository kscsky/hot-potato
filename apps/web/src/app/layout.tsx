import type { Metadata } from "next";
import { QueryProvider } from "@/components/providers/query-provider";
import "@fontsource-variable/fraunces";
import "@fontsource-variable/dm-sans";
import "@fontsource-variable/work-sans";
import "@fontsource/ibm-plex-mono/400.css";
import "@fontsource/ibm-plex-mono/500.css";
import "./globals.css";

export const metadata: Metadata = {
  title: {
    default: "Hot Potato — 接住再走，别让它掉。",
    template: "%s · Hot Potato",
  },
  description: "人与 AI 智能体的接力工作台。",
};

export default function RootLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="zh-CN">
      <body>
        <QueryProvider>{children}</QueryProvider>
      </body>
    </html>
  );
}
