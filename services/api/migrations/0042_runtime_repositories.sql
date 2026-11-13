-- daemon 通过心跳上报的「运行时 → 仓库本地路径」映射。
-- 路径只由 daemon 显式绑定并上报，服务端不猜测目录。
CREATE TABLE IF NOT EXISTS runtime_repositories (
    runtime_id    uuid NOT NULL REFERENCES runtimes(id) ON DELETE CASCADE,
    repository_id uuid NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
    path          text NOT NULL,
    reported_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (runtime_id, repository_id)
);

CREATE INDEX IF NOT EXISTS runtime_repositories_repository_idx
    ON runtime_repositories (repository_id);
