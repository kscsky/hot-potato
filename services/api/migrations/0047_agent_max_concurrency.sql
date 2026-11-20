ALTER TABLE agents
    ADD COLUMN IF NOT EXISTS max_concurrency integer NOT NULL DEFAULT 0;

COMMENT ON COLUMN agents.max_concurrency IS '单个智能体最大并发执行数；0 表示跟随工作区配额 max_agent_concurrency。';
