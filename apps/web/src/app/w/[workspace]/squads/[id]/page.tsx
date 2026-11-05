"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useSquads } from "@/lib/hooks/platform";
import { SquadEditor } from "@/components/squads/squad-editor";
import { buttonPrimaryClass, buttonSecondaryClass } from "@/components/ui/form";

export default function EditSquadPage() {
  const params = useParams<{ workspace: string; id: string }>();
  const slug = params.workspace;
  const squads = useSquads(slug);
  const squad = squads.data?.squads.find((item) => item.id === params.id);

  if (squads.isPending) {
    return (
      <div aria-busy="true" className="hp-rise">
        <div className="h-4 w-32 animate-pulse rounded bg-paper-deep" />
        <div className="mt-4 h-11 w-1/3 animate-pulse rounded bg-paper-deep" />
        <div className="mt-6 h-[190px] animate-pulse rounded-[18px] bg-paper-raised" />
        <div className="mt-4 h-[330px] animate-pulse rounded-[18px] bg-paper-raised" />
      </div>
    );
  }

  if (!squad) {
    return (
      <div className="mx-auto max-w-md py-16 text-center">
        <h1 className="font-display text-2xl font-semibold">
          找不到这个小队。
        </h1>
        <p className="mt-2 text-ink-muted">
          它可能已经被删除，或者你不在这个工作区。
        </p>
        <div className="mt-5 flex items-center justify-center gap-2">
          <Link href={`/w/${slug}/squads`} className={buttonPrimaryClass}>
            返回小队列表
          </Link>
          <button
            type="button"
            onClick={() => squads.refetch()}
            className={buttonSecondaryClass}
          >
            重新加载
          </button>
        </div>
      </div>
    );
  }

  return <SquadEditor key={squad.id} slug={slug} squad={squad} />;
}
