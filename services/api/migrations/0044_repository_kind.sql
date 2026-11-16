-- 位置类型：git = 完整仓库能力（worktree 隔离 / diff / 占用排队）；
-- workdir = 任意本地目录，直接执行，不做 git 校验。
ALTER TABLE repositories
    ADD COLUMN IF NOT EXISTS kind text NOT NULL DEFAULT 'git'
    CHECK (kind IN ('git', 'workdir'));
