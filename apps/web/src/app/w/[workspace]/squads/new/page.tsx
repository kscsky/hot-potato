"use client";

import { useParams } from "next/navigation";
import { SquadEditor } from "@/components/squads/squad-editor";

export default function NewSquadPage() {
  const params = useParams<{ workspace: string }>();
  return <SquadEditor slug={params.workspace} squad={null} />;
}
