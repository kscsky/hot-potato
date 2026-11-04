import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import React, { type AnchorHTMLAttributes, type ReactNode } from "react";
import { afterEach, vi } from "vitest";

vi.mock("next/link", () => ({
  default: React.forwardRef<
    HTMLAnchorElement,
    {
      href: string | { pathname?: string };
      children: ReactNode;
    } & Omit<AnchorHTMLAttributes<HTMLAnchorElement>, "href">
  >(function MockLink({ href, children, ...rest }, ref) {
    const target = typeof href === "string" ? href : (href?.pathname ?? "#");
    return React.createElement("a", { ref, href: target, ...rest }, children);
  }),
}));

afterEach(() => {
  cleanup();
});
