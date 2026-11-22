"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useRepository } from "@/lib/hooks/platform-v2";
import { useRepositories, useRepositoryStatus } from "@/lib/hooks/platform";
import { formatDateTime } from "@/lib/issues";
import {
  buttonGhostClass,
  buttonPrimaryClass,
  buttonSecondaryClass,
} from "@/components/ui/form";
import {
  Card,
  CardHead,
  ErrorState,
  LoadingBlock,
  PageHeader,
  Pill,
} from "@/components/ui/platform";

export default function RepositoryDetailPage() {
  const params = useParams<{ workspace: string; id: string }>();
  const slug = params.workspace;
  const repositoryId = params.id;
  const repository = useRepository(slug, repositoryId);
  const status = useRepositoryStatus(slug, repositoryId);
  const repositories = useRepositories(slug);

  if (repository.isPending) {
    return (
      <div>
        <PageHeader title="正在读取仓库。" />
        <LoadingBlock rows={3} />
      </div>
    );
  }
  if (repository.isError) {
    return (
      <div>
        <PageHeader title="仓库暂时没接上。" />
        <ErrorState
          error={repository.error}
          onRetry={() => repository.refetch()}
        />
      </div>
    );
  }

  const data = repository.data;
  const isWorkdir = data.kind === "workdir";
  const runtimeList = status.data?.runtimes ?? [];
  const worktreeReady = runtimeList.some(
    (runtime) => runtime.online && runtime.worktree,
  );
  const gitReady = runtimeList.some((runtime) => runtime.online && runtime.git);
  const anyOnline = runtimeList.some((runtime) => runtime.online);

  return (
    <div className="hp-rise">
      <PageHeader
        title={`${data.name}。`}
        subtitle={
          isWorkdir
            ? "工作目录 · 直接执行"
            : `${data.provider} · ${data.default_branch} · ${
                data.execution_mode === "worktree" ? "worktree" : "直接模式"
              }`
        }
        backHref={`/w/${slug}/repositories`}
        backLabel="仓库"
        actions={
          <>
            <Link
              href={`/w/${slug}/repositories`}
              className={buttonSecondaryClass}
            >
              仓库列表
            </Link>
            {!isWorkdir ? (
              <a
                href={data.remote_url || "#"}
                target="_blank"
                rel="noreferrer"
                className={buttonGhostClass}
              >
                打开远端 ↗
              </a>
            ) : null}
          </>
        }
      />

      <div className="mt-5 grid gap-4 lg:grid-cols-[minmax(0,1fr)_340px]">
        <div className="space-y-4">
          <Card>
            <CardHead
              title={isWorkdir ? "工作目录状态" : "仓库状态"}
              meta={isWorkdir ? "WORKDIR" : "REPOSITORY"}
              actions={
                <Pill tone={(isWorkdir ? anyOnline : gitReady) ? "ok" : "warn"}>
                  {isWorkdir
                    ? anyOnline
                      ? "有在线运行时可用"
                      : "没有在线运行时"
                    : gitReady
                      ? "有在线运行时可用"
                      : "没有可用 git 运行时"}
                </Pill>
              }
            />
            <dl className="mt-4 grid gap-3 text-[13px] sm:grid-cols-2">
              {isWorkdir ? (
                <div>
                  <dt className="text-ink-muted">类型</dt>
                  <dd className="mt-1 font-semibold">
                    工作目录 · 无隔离 / diff / 排队
                  </dd>
                </div>
              ) : (
                <>
                  <div>
                    <dt className="text-ink-muted">远端地址</dt>
                    <dd className="mt-1 break-all font-mono text-[12px]">
                      {data.remote_url || "未配置"}
                    </dd>
                  </div>
                  <div>
                    <dt className="text-ink-muted">默认分支</dt>
                    <dd className="mt-1 font-semibold">
                      {data.default_branch}
                    </dd>
                  </div>
                  <div>
                    <dt className="text-ink-muted">执行模式</dt>
                    <dd className="mt-1">{data.execution_mode}</dd>
                  </div>
                </>
              )}
              <div>
                <dt className="text-ink-muted">登记时间</dt>
                <dd className="mt-1">{formatDateTime(data.created_at)}</dd>
              </div>
            </dl>
          </Card>

          <Card>
            <CardHead title="本地路径映射" meta="DAEMON" />
            <p className="mt-2 text-[13px] leading-relaxed text-ink-muted">
              服务端只保存逻辑仓库；本地路径由 daemon
              显式绑定并随心跳上报，浏览器无法访问本机目录。
            </p>
            {runtimeList.some((runtime) => runtime.path) ? (
              <ul className="mt-3 space-y-2">
                {runtimeList
                  .filter((runtime) => runtime.path)
                  .map((runtime) => (
                    <li
                      key={runtime.id}
                      className="rounded-[10px] bg-paper px-3 py-2.5 text-[12px]"
                    >
                      <span className="font-semibold">{runtime.name}</span>
                      <span className="ml-2 rounded bg-paper-deep px-1.5 py-0.5 font-mono text-[11px]">
                        {runtime.path}
                      </span>
                      {runtime.reported_at ? (
                        <span className="ml-2 text-ink-muted">
                          上报于 {formatDateTime(runtime.reported_at)}
                        </span>
                      ) : null}
                    </li>
                  ))}
              </ul>
            ) : (
              <p className="mt-3 text-[12px] text-ink-muted">
                还没有 daemon 上报本地路径。
              </p>
            )}
            <div className="mt-3 flex flex-wrap items-center gap-2">
              <a
                href="http://127.0.0.1:18765"
                target="_blank"
                rel="noreferrer"
                className={buttonSecondaryClass}
              >
                打开本地绑定页面
              </a>
              <span className="text-[12px] text-ink-muted">
                绑定页面要在运行 daemon
                的那台机器上打开；绑定后立即生效，无需重启 daemon。
              </span>
            </div>
          </Card>

          <Card>
            <CardHead title="运行时能力" meta="CAPABILITIES" />
            {runtimeList.length === 0 ? (
              <p className="mt-2 text-[13px] text-ink-muted">
                还没有运行时声明仓库能力。
              </p>
            ) : (
              <div className="mt-3 space-y-2">
                {runtimeList.map((runtime) => (
                  <div
                    key={runtime.id}
                    className="flex flex-wrap items-center justify-between gap-2 rounded-[10px] bg-paper px-3 py-2.5 text-[13px]"
                  >
                    <span className="font-semibold">{runtime.name}</span>
                    <div className="flex flex-wrap gap-1.5">
                      <Pill tone={runtime.online ? "ok" : "danger"}>
                        {runtime.online ? "在线" : "离线"}
                      </Pill>
                      {!isWorkdir ? (
                        <>
                          <Pill tone={runtime.git ? "ok" : "warn"}>
                            {runtime.git ? "git" : "无 git"}
                          </Pill>
                          <Pill tone={runtime.worktree ? "ok" : "warn"}>
                            {runtime.worktree ? "worktree" : "无 worktree"}
                          </Pill>
                        </>
                      ) : null}
                    </div>
                  </div>
                ))}
              </div>
            )}
            {!isWorkdir &&
            data.execution_mode === "worktree" &&
            !worktreeReady ? (
              <div className="mt-3 rounded-[10px] bg-warning-soft p-3 text-[12px] text-warning-ink">
                worktree 模式需要至少一台在线运行时声明 worktree
                能力。否则任务会停在 repository_unsupported。
              </div>
            ) : null}
          </Card>
        </div>

        <aside className="space-y-4">
          {!isWorkdir ? (
            <Card>
              <CardHead title="Pull Request" />
              <p className="mt-2 text-[13px] leading-relaxed text-ink-muted">
                PR 和任务绑定。在任务详情页可以创建、查看并同步检查状态。
              </p>
              <Link
                href={`/w/${slug}/issues`}
                className={`${buttonPrimaryClass} mt-3`}
              >
                去任务里查看 PR
              </Link>
            </Card>
          ) : null}
          <Card>
            <CardHead title="关联项目" />
            <p className="mt-2 text-[13px] text-ink-muted">
              项目可以把这个仓库设为默认仓库；新建任务会自动带入。
            </p>
            <Link
              href={`/w/${slug}/projects`}
              className="mt-3 inline-flex text-[13px] font-semibold text-ember-strong"
            >
              查看项目 →
            </Link>
          </Card>
          <Card>
            <CardHead title="快速检查" />
            <dl className="mt-2 space-y-2 text-[12px]">
              <div className="flex items-center justify-between gap-2">
                <dt className="text-ink-muted">在线运行时</dt>
                <dd>
                  {runtimeList.filter((runtime) => runtime.online).length}
                </dd>
              </div>
              <div className="flex items-center justify-between gap-2">
                <dt className="text-ink-muted">总运行时</dt>
                <dd>{runtimeList.length}</dd>
              </div>
              <div className="flex items-center justify-between gap-2">
                <dt className="text-ink-muted">工作区仓库</dt>
                <dd>{repositories.data?.repositories.length ?? "—"}</dd>
              </div>
            </dl>
          </Card>
        </aside>
      </div>
    </div>
  );
}
