"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { API_BASE_URL } from "@/lib/api/client";
import type { Statusz } from "@/lib/api/types";
import { PotatoMark } from "@/components/brand/potato-mark";

export default function StatusPage() {
  const [status, setStatus] = useState<Statusz | null>(null);
  const [error, setError] = useState(false);

  useEffect(() => {
    let cancelled = false;
    async function load() {
      try {
        const response = await fetch(`${API_BASE_URL}/statusz`, {
          cache: "no-store",
        });
        const body = (await response.json()) as Statusz;
        if (!cancelled) {
          setStatus(body);
          setError(false);
        }
      } catch {
        if (!cancelled) {
          setError(true);
        }
      }
    }
    load();
    const timer = window.setInterval(load, 15000);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, []);

  const ok = status?.status === "ok";

  return (
    <div className="min-h-dvh">
      <header className="border-b border-line bg-paper-raised">
        <div className="mx-auto flex w-full max-w-4xl items-center justify-between px-5 py-4 sm:px-8">
          <Link
            href="/"
            className="flex items-center gap-2"
            aria-label="Hot Potato 首页"
          >
            <PotatoMark className="h-7 w-7" />
            <span className="font-display text-lg font-semibold">
              Hot Potato
            </span>
          </Link>
          <Link
            href="/support"
            className="text-sm font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
          >
            支持
          </Link>
        </div>
      </header>

      <main className="mx-auto w-full max-w-3xl px-5 py-10 sm:px-8">
        <p className="font-mono text-[11px] uppercase tracking-[0.16em] text-potato">
          每 15 秒刷新
        </p>
        <h1 className="mt-2 font-display text-3xl font-semibold tracking-tight">
          服务状态
        </h1>
        <p className="mt-2 leading-relaxed text-ink-muted">
          公开状态端点只展示版本、数据库、队列和运行时数量，不包含用户数据。
        </p>

        {error ? (
          <p className="mt-8 rounded-lg border border-ember/40 bg-ember/5 p-4 text-sm text-danger">
            状态端点暂时不可达。
          </p>
        ) : !status ? (
          <p className="mt-8 text-sm text-ink-muted">正在读取状态…</p>
        ) : (
          <div className="mt-8 space-y-4">
            <div
              className={`rounded-lg border p-5 ${
                ok ? "border-leaf/40 bg-leaf/10" : "border-ember/40 bg-ember/5"
              }`}
            >
              <p className="font-display text-xl font-semibold text-ink">
                {ok ? "运行正常" : "部分不可用"}
              </p>
              <p className="mt-1 text-sm text-ink-muted">
                Release {status.release || "—"} · 数据库{" "}
                {status.database === "ok" ? "正常" : "不可用"}
              </p>
            </div>
            <dl className="grid gap-4 sm:grid-cols-2">
              <StatusCard label="排队运行" value={status.queue.queued} />
              <StatusCard label="运行中" value={status.queue.running} />
              <StatusCard label="在线运行时" value={status.runtimes.online} />
              <StatusCard label="运行时总数" value={status.runtimes.total} />
            </dl>
            <p className="font-mono text-xs text-ink-muted">
              启动时间：{new Date(status.started_at).toLocaleString("zh-CN")}
            </p>
          </div>
        )}
      </main>

      <footer className="border-t border-line">
        <div className="mx-auto flex w-full max-w-4xl flex-wrap gap-x-5 gap-y-2 px-5 py-6 text-sm text-ink-muted sm:px-8">
          <Link href="/privacy" className="hover:text-ink">
            隐私政策
          </Link>
          <Link href="/terms" className="hover:text-ink">
            服务条款
          </Link>
          <Link href="/data-deletion" className="hover:text-ink">
            数据删除
          </Link>
          <Link href="/support" className="hover:text-ink">
            支持
          </Link>
        </div>
      </footer>
    </div>
  );
}

function StatusCard({ label, value }: { label: string; value: number }) {
  return (
    <div className="rounded-lg border border-line bg-paper-raised p-5">
      <dt className="text-sm text-ink-muted">{label}</dt>
      <dd className="mt-1 font-display text-3xl font-semibold">{value}</dd>
    </div>
  );
}
