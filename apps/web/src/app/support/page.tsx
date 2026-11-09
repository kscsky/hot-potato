import type { Metadata } from "next";
import { SupportContent } from "./support-content";

export const metadata: Metadata = {
  title: "支持",
};

export default function SupportPage() {
  return <SupportContent />;
}
