"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { usePlaybooks } from "@/lib/hooks/platform";
import { PlaybookEditor } from "@/components/playbooks/playbook-editor";
import { buttonPrimaryClass, buttonSecondaryClass } from "@/components/ui/form";

export default function EditPlaybookPage() {
  const params = useParams<{ workspace: string; id: string }>();
  const slug = params.workspace;
  const playbooks = usePlaybooks(slug);
  const playbook = playbooks.data?.playbooks.find(
    (item) => item.id === params.id,
  );

  if (playbooks.isPending) {
    return (
      <div aria-busy="true" className="hp-rise">
        <div className="h-4 w-36 animate-pulse rounded bg-paper-deep" />
        <div className="mt-4 h-11 w-1/3 animate-pulse rounded bg-paper-deep" />
        <div className="mt-6 h-[300px] animate-pulse rounded-[18px] bg-paper-raised" />
        <div className="mt-4 h-[380px] animate-pulse rounded-[18px] bg-paper-raised" />
      </div>
    );
  }

  if (!playbook) {
    return (
      <div className="mx-auto max-w-md py-16 text-center">
        <h1 className="font-display text-2xl font-semibold">
          找不到这个模板。
        </h1>
        <p className="mt-2 text-ink-muted">
          它可能已经被删除，或者你不在这个工作区。
        </p>
        <div className="mt-5 flex items-center justify-center gap-2">
          <Link href={`/w/${slug}/playbooks`} className={buttonPrimaryClass}>
            返回模板列表
          </Link>
          <button
            type="button"
            onClick={() => playbooks.refetch()}
            className={buttonSecondaryClass}
          >
            重新加载
          </button>
        </div>
      </div>
    );
  }

  return <PlaybookEditor key={playbook.id} slug={slug} playbook={playbook} />;
}
