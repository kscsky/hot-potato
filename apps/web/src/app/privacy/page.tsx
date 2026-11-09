import type { Metadata } from "next";
import { LegalShell } from "@/components/legal/legal-shell";

export const metadata: Metadata = {
  title: "隐私政策",
};

export default function PrivacyPage() {
  return (
    <LegalShell
      title="隐私政策。"
      subtitle="说明 Hot Potato 收集哪些数据、为什么收集、保存多久，以及你可以怎么处理它们。"
      updatedAt="2026-11-04"
    >
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          发布方式
        </h2>
        <p className="mt-2">
          Hot Potato 以 Apache-2.0 许可发布，仓库维护者不运营公共托管服务。
          实际运行该实例的部署者才是数据控制者；本页中的“我们/本服务”指部署者。
        </p>
      </section>
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          我们收集的数据
        </h2>
        <p className="mt-2">
          账号资料（邮箱、显示名称、密码哈希）、工作区与成员关系、Issue
          与交接内容、 运行日志、Runtime 元数据（名称、版本、在线时间、token
          前缀）以及必要的安全日志。 我们不保存明文密码或 Runtime token。
        </p>
      </section>
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">用途</h2>
        <p className="mt-2">
          提供登录、隔离工作区、接力执行、人工审核、运行排障和安全审计。不会把内容用于
          广告投放或出售给第三方。
        </p>
      </section>
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          保留期限
        </h2>
        <p className="mt-2">
          运行日志默认保留 30
          天，可通过部署配置调整；账号与业务数据保留到你删除账号或
          管理员删除工作区。备份按运维策略短期保留。演示环境的数据可能被定期重置。
        </p>
      </section>
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          第三方处理
        </h2>
        <p className="mt-2">
          邮件通过部署方配置的 SMTP 服务发送；若启用错误追踪，只发送错误类型、
          request_id、路由模板和状态码，不发送请求正文、header 或
          token。除此之外， 自部署实例不会默认向第三方发送业务数据。
        </p>
      </section>
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          你的权利
        </h2>
        <p className="mt-2">
          账号设置页可以导出个人数据、删除账号；工作区管理员可以管理成员和邀请。
          无法登录时，请联系页面底部或支持页展示的管理员邮箱。
        </p>
      </section>
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          演示环境
        </h2>
        <p className="mt-2">
          演示数据可能被定期清理，请不要在公开演示环境输入真实密钥、个人信息或生产数据。
        </p>
      </section>
    </LegalShell>
  );
}
