import { describe, expect, it } from "vitest";
import { deriveSlug } from "./slug";

describe("deriveSlug", () => {
  it("normalizes names into stable slugs", () => {
    expect(deriveSlug("Spud Lab")).toBe("spud-lab");
    expect(deriveSlug("  Release Q3 / Report ")).toBe("release-q3-report");
    expect(deriveSlug("---")).toBe("workspace");
  });
});
