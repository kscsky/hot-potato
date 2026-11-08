export type IssueTarget = { slug: string; issueId: string };

export function issueTargetFromURL(value: unknown): IssueTarget | null {
  if (typeof value !== "string" || value.trim() === "") return null;
  let path = value.trim();
  if (/^https?:\/\//i.test(path)) {
    try {
      path = new URL(path).pathname;
    } catch {
      return null;
    }
  }
  const match = path.match(/\/w\/([A-Za-z0-9._-]+)\/issues\/([0-9a-fA-F-]+)$/);
  if (!match) return null;
  return { slug: match[1], issueId: match[2] };
}
