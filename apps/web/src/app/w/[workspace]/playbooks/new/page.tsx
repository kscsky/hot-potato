"use client";

import { useParams } from "next/navigation";
import { PlaybookEditor } from "@/components/playbooks/playbook-editor";

export default function NewPlaybookPage() {
  const params = useParams<{ workspace: string }>();
  return <PlaybookEditor slug={params.workspace} playbook={null} />;
}
