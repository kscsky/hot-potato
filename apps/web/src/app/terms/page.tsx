import type { Metadata } from "next";
import { LegalShell } from "@/components/legal/legal-shell";

export const metadata: Metadata = {
  title: "服务条款",
};

export default function TermsPage() {
  return (
    <LegalShell
      title="服务条款。"
      subtitle="使用 Hot Potato 前，请确认你理解服务的边界和你的责任。"
      updatedAt="2026-11-04"
    >
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          发布方式
        </h2>
        <p className="mt-2">
          Hot Potato 以 Apache-2.0
          许可开源发布，仅面向自部署，仓库维护者不运营公共托管
          服务。实际服务的运营者、可用性承诺和联系渠道由部署者负责。
        </p>
      </section>
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          服务内容
        </h2>
        <p className="mt-2">
          Hot Potato 提供人与 AI
          智能体按回合接力的工作区。智能体输出需要人工审核，
          执行结果取决于你配置的模型、CLI、Runtime 和网络环境。
        </p>
      </section>
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          账号与权限
        </h2>
        <p className="mt-2">
          你负责保管账号密码、Runtime token 和本机 daemon 配置。请勿共享 token；
          发现泄露时立即在运行时页面轮换或撤销。工作区管理员负责邀请和移除成员。
        </p>
      </section>
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          可接受使用
        </h2>
        <p className="mt-2">
          不得使用本服务实施违法活动、未经授权的入侵或凭据窃取、恶意破坏、骚扰、
          大规模垃圾信息，或绕过第三方模型和软件的使用条款。自部署者需自行确保
          Agent 的权限边界和合规性。
        </p>
      </section>
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          可用性与数据
        </h2>
        <p className="mt-2">
          当前按单实例发布，不承诺高可用。请按部署文档做好备份；演示环境的数据可能被
          重置。服务按“现状”提供，不对模型输出、第三方服务中断或数据丢失作明示担保。
        </p>
      </section>
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          终止与变更
        </h2>
        <p className="mt-2">
          你可以随时删除账号；管理员可以因违规或安全风险暂停或删除工作区。条款和功能
          可能更新，重大变更会在本页面标注日期。
        </p>
      </section>
    </LegalShell>
  );
}
