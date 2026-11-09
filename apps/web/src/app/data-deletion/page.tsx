import type { Metadata } from "next";
import { LegalShell } from "@/components/legal/legal-shell";

export const metadata: Metadata = {
  title: "数据删除",
};

export default function DataDeletionPage() {
  return (
    <LegalShell
      title="数据删除说明。"
      subtitle="如何删除账号和业务数据，以及删除后哪些记录会保留。"
      updatedAt="2026-11-04"
    >
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          发布方式
        </h2>
        <p className="mt-2">
          Hot Potato
          仅面向自部署。数据保存在部署者控制的数据库中；删除请求应由该实例的
          运营者处理，仓库维护者无法访问你的实例数据。
        </p>
      </section>
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          自助删除账号
        </h2>
        <p className="mt-2">
          登录后打开「账号设置 →
          删除账号」，输入当前密码并手动输入「删除」确认。 删除后该账号所有
          session 立即失效。
        </p>
      </section>
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          工作区归属
        </h2>
        <p className="mt-2">
          你独占的工作区会随账号删除；有其他成员的工作区会转交给其中一位成员。
          工作区中的 Issue、交接和运行记录会保留给仍在工作区的成员。
        </p>
      </section>
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          删除与保留
        </h2>
        <p className="mt-2">
          账号资料、session、验证/重置
          token、成员关系和邀请会被删除。运行日志按部署
          配置的保留期清理；备份中的副本按备份保留策略自然过期。为安全审计和防止
          重复执行，已完成的运行记录可能保留， 但不会包含你的密码或 Runtime
          token。
        </p>
      </section>
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          删除工作区
        </h2>
        <p className="mt-2">
          工作区当前由管理员在部署侧删除；删除工作区会级联删除其中的
          Agent、Issue、 运行和邀请。删除前请先导出需要保留的数据。
        </p>
      </section>
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          无法登录时
        </h2>
        <p className="mt-2">
          请联系支持页展示的管理员邮箱，并提供账号邮箱和可验证的归属信息。
          我们不会在未验证身份的情况下删除账号。
        </p>
      </section>
    </LegalShell>
  );
}
