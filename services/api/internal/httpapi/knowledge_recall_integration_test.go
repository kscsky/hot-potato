package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hotpotato/api/internal/config"
)

func TestKnowledgeFixedRecallEvaluation(t *testing.T) {
	aliases := [][]string{
		{"云杉", "灰度", "小流量", "版本发布"},
		{"回滚", "回退", "恢复稳定版", "恢复上一版"},
		{"订单", "未付款"},
		{"超时", "十几分钟", "关掉"},
		{"支付", "payment", "入账"},
		{"幂等", "重复回调", "webhook", "重发"},
		{"数据库", "database"},
		{"迁移", "migration"},
		{"前端", "页面"},
		{"无障碍", "accessibility", "读屏"},
		{"kubernetes", "hpa"},
		{"容量", "扩容", "余量"},
		{"jira", "neoyw-5262", "工单"},
		{"同步", "sync"},
		{"向量", "embedding", "pgvector"},
		{"索引重建", "重建向量", "reindex", "维度变化"},
		{"交接", "handoff", "hot potato", "交付前"},
		{"验收", "acceptance", "测试失败", "缺文件"},
		{"仓库", "worktree"},
		{"并发锁", "同时执行", "等待"},
		{"mcp", "clarify"},
		{"只读", "readonly"},
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		type item struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		}
		data := make([]item, 0, len(req.Input))
		for index, text := range req.Input {
			text = strings.ToLower(text)
			vector := make([]float32, 32)
			for concept, terms := range aliases {
				for _, term := range terms {
					if strings.Contains(text, term) {
						vector[concept] = 1
						break
					}
				}
			}
			data = append(data, item{Index: index, Embedding: vector})
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": data})
	}))
	defer provider.Close()

	env := newTestEnvWithConfig(t, func(cfg *config.Config) {
		cfg.EmbeddingEnabled = true
		cfg.EmbeddingBaseURL = provider.URL
		cfg.EmbeddingModel = "controlled-recall-v1"
		cfg.EmbeddingDimensions = 32
		cfg.EmbeddingTimeout = time.Second
	})
	client := env.client()
	client.register("knowledge-recall-evaluation@example.com")
	workspace := client.createWorkspace("Knowledge Recall Evaluation", "knowledge-recall-evaluation-space")

	documents := []struct{ title, body string }{
		{"云杉灰度发布", "首批小流量发布并观察错误率，异常时回滚并恢复稳定版。"},
		{"订单超时取消", "订单十几分钟未付款后超时关掉，库存随取消释放。"},
		{"支付重复回调", "payment webhook 重发必须幂等，重复回调不能重复入账。"},
		{"数据库在线迁移", "database migration 先扩展再回填，数据库迁移期间保持双读。"},
		{"前端读屏规范", "前端页面满足 accessibility，无障碍控件提供读屏名称。"},
		{"Kubernetes 容量规划", "Kubernetes HPA 扩容前检查容量余量与观察窗口。"},
		{"Jira 工单同步", "NEOYW-5262 通过 Jira sync 同步，工单保留外部编号。"},
		{"向量索引重建", "pgvector 维度变化后执行 reindex，重建向量索引再启用。"},
		{"交接验收规则", "handoff 交付前核对验收，缺文件或测试失败不得通过。"},
		{"仓库并发执行锁", "同一仓库 worktree 同时执行需要并发锁，后续任务等待。"},
		{"运行时心跳恢复", "runtime 心跳超时标记离线，恢复心跳后重新领取。"},
		{"MCP 预检工具边界", "MCP clarify 仅开放 readonly 只读工具。"},
		{"技能版本发布", "skill 版本发布前检查兼容性与回退方式。"},
		{"通知失败重试", "notification 邮件发送失败按间隔 retry。"},
		{"审计日志保留", "audit 操作日志按 retention 周期归档。"},
		{"移动端离线缓存", "mobile offline 时读取缓存，联网后再同步。"},
		{"权限角色继承", "permission role 继承不能越过工作区边界。"},
		{"搜索拼写容错", "search typo 容忍轻微拼写错误并保留原词。"},
		{"部署健康检查", "deploy 后执行 health check，失败停止后续流量。"},
		{"简历岗位匹配", "resume 与 JD 按事实匹配，不编造工作经历。"},
	}
	for _, document := range documents {
		client.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge", map[string]any{
			"title": document.title, "body": document.body, "published": true,
		}, client.csrf, nil, http.StatusCreated, nil)
	}
	queries := []struct{ query, wantTitle string }{
		{"服务先给小流量，异常时怎么恢复上一版？", "云杉灰度发布"},
		{"订单十几分钟未付款被关掉", "订单超时取消"},
		{"payment webhook 重发导致重复入账", "支付重复回调"},
		{"NEOYW-5262 的 Jira 工单如何 sync", "Jira 工单同步"},
		{"Hot Potato handoff 验收缺文件", "交接验收规则"},
		{"pgvector 重建向量索引维度变化", "向量索引重建"},
		{"worktree 同一仓库同时执行要等待", "仓库并发执行锁"},
		{"MCP clarify 只能调用 readonly 工具", "MCP 预检工具边界"},
		{"不要把测试失败当作通过，交付前要检查", "交接验收规则"},
		{"Kubernetes HPA 扩容前需要多少余量", "Kubernetes 容量规划"},
	}
	recallAtFive := 0.0
	reciprocalRank := 0.0
	for _, query := range queries {
		var response knowledgeResponse
		client.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge?query="+urlQuery(query.query)+"&mode=hybrid&limit=5",
			nil, "", nil, http.StatusOK, &response)
		rank := 0
		for index, entry := range response.Entries {
			if entry.Title == query.wantTitle {
				rank = index + 1
				break
			}
		}
		if rank > 0 {
			recallAtFive++
			reciprocalRank += 1 / float64(rank)
		} else {
			titles := make([]string, 0, len(response.Entries))
			for _, entry := range response.Entries {
				titles = append(titles, entry.Title)
			}
			t.Errorf("query %q did not recall %q at 5: %v", query.query, query.wantTitle, titles)
		}
	}
	recallAtFive /= float64(len(queries))
	reciprocalRank /= float64(len(queries))
	t.Logf(
		"controlled retrieval regression: documents=%d queries=%d Recall@5=%.3f MRR=%.3f (fake provider; not a real-model quality benchmark)",
		len(documents), len(queries), recallAtFive, reciprocalRank,
	)
	if recallAtFive < 0.9 || reciprocalRank < 0.9 {
		t.Fatalf("retrieval regression: Recall@5=%.3f MRR=%.3f", recallAtFive, reciprocalRank)
	}
}
