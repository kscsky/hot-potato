"use client";

import { useParams } from "next/navigation";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import { useMe } from "@/lib/auth/use-me";
import { useStorageStatus } from "@/lib/hooks/platform-v2";
import { buttonPrimaryClass, FormError } from "@/components/ui/form";
import {
  Card,
  CardHead,
  CopyButton,
  ErrorState,
  LoadingBlock,
  PageHeader,
  PermissionNotice,
  Pill,
  StatCard,
} from "@/components/ui/platform";

function formatBytes(bytes: number) {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) {
    return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  }
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

export default function StorageSettingsPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";
  const storage = useStorageStatus(slug, Boolean(canManage));
  const [notice, setNotice] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function verify() {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/storage/verify`,
        {
          method: "POST",
        },
      );
      setNotice("存储读写校验通过。测试对象已经清理。");
      await storage.refetch();
    } catch (err) {
      setError(
        err instanceof ApiError
          ? err.message
          : "存储校验失败，请检查后端配置。",
      );
    } finally {
      setBusy(false);
    }
  }

  if (!canManage) {
    return (
      <div>
        <PageHeader
          title="产物放在哪儿。"
          backHref={`/w/${slug}/settings`}
          backLabel="工作区设置"
        />
        <PermissionNotice>
          存储状态和健康检查只对工作区所有者和管理员开放。
        </PermissionNotice>
      </div>
    );
  }

  if (storage.isPending) {
    return (
      <div>
        <PageHeader
          title="产物放在哪儿。"
          backHref={`/w/${slug}/settings`}
          backLabel="工作区设置"
        />
        <LoadingBlock rows={2} label="正在读取存储状态…" />
      </div>
    );
  }
  if (storage.isError) {
    return (
      <div>
        <PageHeader
          title="产物放在哪儿。"
          backHref={`/w/${slug}/settings`}
          backLabel="工作区设置"
        />
        <ErrorState error={storage.error} onRetry={() => storage.refetch()} />
      </div>
    );
  }

  const data = storage.data;

  return (
    <div className="hp-rise">
      <PageHeader
        title="产物放在哪儿。"
        subtitle="运行日志、diff、附件和导出都在对象存储里；这里只显示当前后端与健康状态。"
        backHref={`/w/${slug}/settings`}
        backLabel="工作区设置"
        actions={
          <button
            type="button"
            onClick={verify}
            disabled={busy}
            className={buttonPrimaryButtonOrSecondary(busy)}
          >
            {busy ? "校验中…" : "验证存储"}
          </button>
        }
      />

      {notice ? (
        <div className="mt-5 rounded-[12px] bg-success-soft px-4 py-3 text-sm text-leaf">
          {notice}
        </div>
      ) : null}
      {error ? <FormError>{error}</FormError> : null}

      <div className="mt-5 grid gap-3 sm:grid-cols-3">
        <StatCard
          label="后端"
          value={data.backend === "s3" ? "S3 对象存储" : "本地磁盘"}
          detail={data.healthy ? "健康检查通过" : "健康检查失败"}
          tone={data.healthy ? "ok" : "danger"}
        />
        <StatCard
          label="对象数量"
          value={data.object_count}
          detail="产物与附件"
        />
        <StatCard
          label="占用空间"
          value={formatBytes(data.total_bytes)}
          detail="当前工作区"
        />
      </div>

      <div className="mt-4 grid gap-4 lg:grid-cols-[minmax(0,1fr)_340px]">
        <Card>
          <CardHead
            title="当前后端"
            meta="STORAGE"
            actions={
              <Pill tone={data.healthy ? "ok" : "danger"}>
                {data.healthy ? "正常" : "异常"}
              </Pill>
            }
          />
          <dl className="mt-4 space-y-2.5 text-[13px]">
            <div className="flex items-center justify-between gap-3">
              <dt className="text-ink-muted">类型</dt>
              <dd className="font-semibold">{data.backend}</dd>
            </div>
            <div className="flex items-center justify-between gap-3">
              <dt className="text-ink-muted">健康</dt>
              <dd>{data.healthy ? "通过" : "失败"}</dd>
            </div>
            <div className="flex items-center justify-between gap-3">
              <dt className="text-ink-muted">对象数</dt>
              <dd>{data.object_count}</dd>
            </div>
            <div className="flex items-center justify-between gap-3">
              <dt className="text-ink-muted">总字节</dt>
              <dd>{data.total_bytes.toLocaleString()}</dd>
            </div>
          </dl>
          <div className="mt-4 rounded-[12px] bg-paper p-3 text-[12px] leading-relaxed text-ink-muted">
            存储后端由部署环境固定：`HP_STORAGE=local|s3`。页面不能热切换，迁移请使用运维脚本，避免对象在运行中被写到两个后端。
          </div>
        </Card>

        <Card>
          <CardHead title="切换到 S3" meta="OPS" />
          <p className="mt-2 text-[13px] leading-relaxed text-ink-muted">
            配置以下环境变量后重启 API。S3
            配置错误时服务会启动失败，不会静默回退到本地磁盘。
          </p>
          <div className="mt-3 space-y-2">
            <div className="flex items-center gap-2 rounded-[8px] bg-paper px-2.5 py-2 font-mono text-[11px]">
              <code className="min-w-0 flex-1 break-all">HP_STORAGE=s3</code>
              <CopyButton value="HP_STORAGE=s3" />
            </div>
            <div className="flex items-center gap-2 rounded-[8px] bg-paper px-2.5 py-2 font-mono text-[11px]">
              <code className="min-w-0 flex-1 break-all">HP_S3_BUCKET=…</code>
              <CopyButton value="HP_S3_BUCKET=" />
            </div>
            <div className="flex items-center gap-2 rounded-[8px] bg-paper px-2.5 py-2 font-mono text-[11px]">
              <code className="min-w-0 flex-1 break-all">HP_S3_REGION=…</code>
              <CopyButton value="HP_S3_REGION=" />
            </div>
          </div>
          <p className="mt-3 text-[12px] leading-relaxed text-ink-muted">
            迁移步骤见仓库内
            docs/execution/30-semantic-memory-and-s3.md；切换前先停写入任务。
          </p>
        </Card>
      </div>

      <Card className="mt-4">
        <CardHead title="保留策略" meta="RETENTION" />
        <div className="mt-3 grid gap-3 sm:grid-cols-2">
          <div className="rounded-[12px] bg-paper p-3.5">
            <p className="text-[12px] font-semibold">运行日志</p>
            <p className="mt-1 text-[22px] font-display font-medium">
              {data.retention_days} 天
            </p>
            <p className="mt-1 text-[12px] text-ink-muted">
              过期日志会被后台清理任务删除，交接包不受影响。
            </p>
          </div>
          <div className="rounded-[12px] bg-paper p-3.5">
            <p className="text-[12px] font-semibold">交接包与产物</p>
            <p className="mt-1 text-[22px] font-display font-medium">永久</p>
            <p className="mt-1 text-[12px] text-ink-muted">
              删除工作区才会一并删除；归档任务仍会保留。
            </p>
          </div>
        </div>
      </Card>
    </div>
  );
}

function buttonPrimaryButtonOrSecondary(busy: boolean) {
  return busy
    ? "inline-flex min-h-[42px] items-center justify-center rounded-[10px] bg-paper-deep px-4 py-2.5 text-sm font-semibold opacity-60"
    : buttonPrimaryClass;
}
