/* Interactive knowledge-library mock. All operations stay in the page; no network requests. */
(function () {
  "use strict";

  var entries = {
    boss: {
      title: "BOSS 直聘采集：匿名接口已全部失效",
      kind: "踩坑记录",
      status: "draft",
      body: "结论：当前匿名采集路径已经不可用，不要继续消耗运行时间重试同一组接口。\n\n实测证据：joblist API 返回 code 37；job_detail 只返回登录壳页；移动端搜索强制登录。本机 IP 触发风控后，短期内不应自动化重拉。\n\n可行路径：在用户明确授权后，使用已登录浏览器与正常网络环境运行采集。登录态、验证码或扫码接管必须由用户完成，平台不绕过访问控制。",
      source: "HP-142 简历定制与岗位采集 · 第 1 棒",
      sourceMeta: "由小序从验收通过的交接单提炼 · 12 分钟前 · 原始证据与运行日志可回溯",
      citations: [["HP-149 采集路径复核", "预检引用 · 8 分钟前"], ["HP-151 新岗位采集", "尚未发布，不参与引用"]],
      index: [["发布状态", "待发布 · 尚未进入索引"], ["任务可见性", "发布后才会注入"], ["提炼者", "小序（Claude）"]]
    },
    "order-draft": {
      title: "订单模块的状态机约束",
      kind: "领域约定",
      status: "draft",
      body: "订单状态只允许 pending → paid → shipped → done 流转；售后单从 shipped 派生，不回写主单状态。\n\n库存扣减在 paid 时发生。取消在 paid 之前只释放预占库存，不触发额外回补。\n\n发布提醒：本条与已发布的「订单状态机约定」语义相似度为 0.86。请核对库存扣减口径，合并重复内容后再发布。",
      source: "HP-138 订单售后联动 · 第 1 棒",
      sourceMeta: "由小序从验收通过的交接单提炼 · 2 小时前 · 关联订单状态机实现与测试",
      citations: [["HP-138 订单售后联动", "来源任务 · 第 1 棒"], ["订单状态机约定", "相似知识 · 相似度 0.86"]],
      index: [["发布状态", "待发布 · 尚未进入索引"], ["相似知识检查", "1 条待核对"], ["提炼者", "小序（Claude）"]]
    },
    rollback: {
      title: "发布必须附带回滚步骤",
      kind: "发布规范",
      status: "published",
      body: "每次发布到生产环境前，必须先在交接单里写明可执行的回滚步骤、回滚后的验证方式和负责人；没有回滚步骤的发布不予验收。\n\n回滚步骤必须具体到命令、配置或版本，不接受「必要时回滚」这类不可执行描述。数据库变更需要单独说明前后向兼容性与数据恢复边界。\n\n发布后先验证核心链路，再宣布完成；出现异常时优先止损，不在故障窗口内叠加未经审查的新变更。",
      source: "HP-142 发布接力 v3 · 第 2 棒",
      sourceMeta: "陈默整理并发布 · 昨天 16:40 · 已同步生成 BGE-M3 向量索引",
      citations: [["HP-149 支付服务发布", "预检引用 · 今天 10:24"], ["HP-146 订单接口接力", "正式执行引用 · 昨天"], ["HP-142 发布接力 v3", "来源任务 · 第 2 棒"]],
      index: [["发布状态", "已发布 · 可被任务引用"], ["向量模型", "BGE-M3 · 1024 维"], ["索引状态", "已索引 · 昨天 16:40"], ["累计引用", "8 次"]]
    },
    handoff: {
      title: "交接摘要的书写规范",
      kind: "协作规范",
      status: "published",
      body: "交付摘要只写结论和证据，不复述执行过程。先回答这一棒交付了什么，再列出可以打开、验证或复跑的交付物。\n\n风险按「影响 + 触发条件」书写；下一棒说明只保留可执行动作。多个分支必须与实际分支数量一致，不拆分连续句子充当分支。\n\n未决问题只保留需要人拍板的事项，并说明不回答会阻塞什么。",
      source: "HP-129 交接规范整理 · 第 3 棒",
      sourceMeta: "小序提炼，陈默发布 · 5 天前 · 当前版本 v4",
      citations: [["HP-152 简历交付改版", "正式执行引用 · 今天"], ["HP-150 订单交接", "预检引用 · 昨天"], ["HP-129 交接规范整理", "来源任务 · 第 3 棒"]],
      index: [["发布状态", "已发布 · 可被任务引用"], ["向量模型", "BGE-M3 · 1024 维"], ["索引状态", "已索引"], ["累计引用", "34 次"]]
    },
    incident: {
      title: "线上故障处理纪律",
      kind: "故障处理",
      status: "published",
      body: "先止损再定位：回滚优先于修复。故障窗口内所有变更都要留下交接记录，恢复后补齐时间线和后续预防动作。\n\n不在根因未明时连续尝试高风险写操作。需要用户接管的鉴权、支付或生产数据操作，必须明确暂停并说明恢复条件。\n\n故障解除后，把可复用经验沉淀为草稿，由人审核发布。",
      source: "手动创建 · 陈默",
      sourceMeta: "根据两次线上故障复盘整理 · 1 周前 · 当前版本 v2",
      citations: [["HP-149 支付服务发布", "预检引用 · 今天"], ["HP-133 网关 502 复盘", "来源复盘 · 1 周前"]],
      index: [["发布状态", "已发布 · 可被任务引用"], ["向量模型", "BGE-M3 · 1024 维"], ["索引状态", "已索引"], ["累计引用", "5 次"]]
    },
    legacy: {
      title: "旧版 BOSS 直聘 Cookie 采集流程",
      kind: "踩坑记录",
      status: "archived",
      body: "归档原因：此流程依赖已经失效的匿名接口，不再适用于当前任务。\n\n条目仅保留用于历史追溯，不参与关键词检索、语义召回或任务上下文注入。新草稿「BOSS 直聘采集：匿名接口已全部失效」记录了替代结论。",
      source: "HP-086 旧岗位采集流程",
      sourceMeta: "陈默归档 · 2 周前 · 历史来源与引用保留",
      citations: [["HP-086 旧岗位采集流程", "来源任务 · 已归档"], ["HP-142 简历定制与岗位采集", "新结论来源"]],
      index: [["发布状态", "已归档 · 不参与检索"], ["向量索引", "已移除"], ["历史引用", "保留可追溯"]]
    }
  };

  var providerDefaults = {
    aliyun: {
      base: "https://dashscope.aliyuncs.com/compatible-mode/v1",
      model: "BGE-M3",
      dims: "1024",
      models: [["BGE-M3", "适合中文与多语言知识检索", "1024"], ["text-embedding-v4", "阿里百炼通用文本向量模型", "1024"]]
    },
    openai: {
      base: "https://api.openai.com/v1",
      model: "text-embedding-3-small",
      dims: "1536",
      models: [["text-embedding-3-small", "通用文本向量模型", "1536"], ["text-embedding-3-large", "更高维度的文本向量模型", "3072"]]
    },
    custom: {
      base: "https://llm.example.com/v1",
      model: "BGE-M3",
      dims: "1024",
      models: [["BGE-M3", "自建 OpenAI 兼容向量服务", "1024"], ["custom-embedding", "由兼容接口返回的模型", "1536"]]
    }
  };

  var currentEntryId = null;
  var editingEntryId = null;
  var lastTrigger = null;
  var dialogTrigger = null;
  var dialogAction = null;
  var toastTimer = null;
  var activeProvider = "aliyun";

  function one(selector, root) { return (root || document).querySelector(selector); }
  function all(selector, root) { return Array.prototype.slice.call((root || document).querySelectorAll(selector)); }
  function icon(id) {
    var svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("class", "kb4-icon");
    svg.setAttribute("aria-hidden", "true");
    var use = document.createElementNS("http://www.w3.org/2000/svg", "use");
    use.setAttribute("href", "#kb4-i-" + id);
    svg.appendChild(use);
    return svg;
  }
  function statusLabel(status) { return status === "draft" ? "待发布" : status === "archived" ? "已归档" : "已发布"; }
  function showToast(message) {
    var toast = one("#kb4-toast");
    clearTimeout(toastTimer);
    toast.textContent = message;
    toast.hidden = false;
    toastTimer = setTimeout(function () { toast.hidden = true; }, 3600);
  }
  function closeDrawers(restoreFocus) {
    all("#kb4-detail-root, #kb4-edit-root").forEach(function (root) { root.hidden = true; });
    if (one("#kb4-dialog-root").hidden) document.body.style.overflow = "";
    if (restoreFocus && lastTrigger && document.contains(lastTrigger)) lastTrigger.focus();
  }
  function openDrawer(root, trigger) {
    closeDrawers(false);
    lastTrigger = trigger || document.activeElement;
    root.hidden = false;
    document.body.style.overflow = "hidden";
    var target = one("input, textarea, button", root);
    if (target) target.focus();
  }
  function addTag(parent, text, className) {
    var tag = document.createElement("span");
    tag.className = "kb4-tag " + className;
    tag.textContent = text;
    parent.appendChild(tag);
    return tag;
  }
  function fillKeyValues(root, rows) {
    root.textContent = "";
    rows.forEach(function (row) {
      var line = document.createElement("div");
      var label = document.createElement("span");
      var value = document.createElement("strong");
      label.textContent = row[0];
      value.textContent = row[1];
      line.append(label, value);
      root.appendChild(line);
    });
  }
  function openEntry(id, trigger) {
    var entry = entries[id];
    if (!entry) return;
    currentEntryId = id;
    one("#kb4-detail-tags").textContent = "";
    addTag(one("#kb4-detail-tags"), entry.kind, "kind");
    addTag(one("#kb4-detail-tags"), statusLabel(entry.status), entry.status);
    one("#kb4-detail-title").textContent = entry.title;
    one("#kb4-detail-body").textContent = entry.body;
    one("#kb4-detail-source").textContent = entry.source;
    one("#kb4-detail-source-meta").textContent = entry.sourceMeta;
    one("#kb4-detail-conflict").hidden = id !== "order-draft" || entry.status !== "draft";
    var citations = one("#kb4-detail-citations");
    citations.textContent = "";
    entry.citations.forEach(function (citation) {
      var row = document.createElement("div");
      row.className = "kb4-citation";
      var link = document.createElement("a");
      link.href = "issue-deposit.html";
      link.textContent = citation[0];
      var meta = document.createElement("span");
      meta.textContent = citation[1];
      row.append(link, meta);
      citations.appendChild(row);
    });
    fillKeyValues(one("#kb4-detail-index"), entry.index);
    one("#kb4-detail-publish").hidden = entry.status !== "draft";
    one("#kb4-detail-archive").hidden = entry.status === "archived";
    openDrawer(one("#kb4-detail-root"), trigger);
  }
  function openEditor(id, trigger) {
    editingEntryId = id;
    var returnTrigger = one("#kb4-detail-root").hidden ? trigger : lastTrigger;
    var entry = id ? entries[id] : null;
    one("#kb4-edit-title").textContent = entry ? "编辑知识" : "新建知识";
    one("#kb4-entry-title").value = entry ? entry.title : "";
    one("#kb4-entry-kind").value = entry ? entry.kind : "协作规范";
    one("#kb4-entry-body").value = entry ? entry.body : "";
    one("#kb4-edit-source").textContent = entry ? entry.source : "手动创建";
    one("#kb4-edit-source-meta").textContent = entry ? entry.sourceMeta : "作者 陈默 · 来源会随知识一起保留";
    openDrawer(one("#kb4-edit-root"), returnTrigger);
  }
  function syncEntryDom(id) {
    var entry = entries[id];
    all('[data-entry-id="' + id + '"]').forEach(function (article) {
      article.dataset.status = entry.status;
      var title = one(".kb4-entry-title", article);
      if (title) title.textContent = entry.title;
      var excerpt = one(".kb4-entry-excerpt", article);
      if (excerpt) excerpt.textContent = entry.body.split("\n")[0];
      all(".kb4-tag.draft, .kb4-tag.published, .kb4-tag.archived", article).forEach(function (tag) { tag.remove(); });
      var top = one(".kb4-entry-top", article);
      if (top) top.insertBefore(addTag(top, statusLabel(entry.status), entry.status), one(".kb4-entry-ops", top));
      all('[data-publish="' + id + '"]', article).forEach(function (button) { button.hidden = entry.status !== "draft"; });
      var conflict = one(".kb4-conflict", article);
      if (conflict) conflict.hidden = entry.status !== "draft";
    });
  }
  function publishEntry(id) {
    if (!entries[id]) return;
    entries[id].status = "published";
    entries[id].index[0][1] = "已发布 · 等待索引同步";
    syncEntryDom(id);
    showToast("“" + entries[id].title + "”已发布。索引同步后进入后续任务上下文。");
  }
  function applyFilter(filter) {
    var view = one('[data-view="library"]');
    all("[data-filter]", view).forEach(function (button) { button.setAttribute("aria-selected", String(button.dataset.filter === filter)); });
    var visible = 0;
    all("[data-entry]", view).forEach(function (article) {
      var show = filter === "all" || article.dataset.status === filter;
      article.hidden = !show;
      if (show) visible += 1;
    });
    var labels = { all: "最近更新", draft: "待发布草稿", published: "已发布知识", archived: "已归档知识" };
    var totals = { all: 23, draft: 2, published: 20, archived: 1 };
    one("[data-list-title]", view).textContent = labels[filter];
    one("[data-list-count]", view).textContent = "显示 " + visible + " 条示例 · 共 " + totals[filter] + " 条";
  }
  function openConfirm(title, copy, confirmText, action, trigger) {
    dialogTrigger = trigger || document.activeElement;
    dialogAction = action;
    one("#kb4-dialog-title").textContent = title;
    one("#kb4-dialog-copy").textContent = copy;
    one("#kb4-dialog-confirm").textContent = confirmText;
    one("#kb4-dialog-root").hidden = false;
    document.body.style.overflow = "hidden";
    one("#kb4-dialog-confirm").focus();
  }
  function closeConfirm(restoreFocus) {
    one("#kb4-dialog-root").hidden = true;
    dialogAction = null;
    if (one("#kb4-detail-root").hidden && one("#kb4-edit-root").hidden) document.body.style.overflow = "";
    if (restoreFocus && dialogTrigger && document.contains(dialogTrigger)) dialogTrigger.focus();
  }
  function go(state) {
    closeConfirm(false);
    closeDrawers(false);
    document.body.style.overflow = "";
    window.HP_applyState(state);
    window.scrollTo({ top: 0, behavior: "instant" });
  }
  function showReindex(kind) {
    var content = kind === "current" ? {
      subtitle: "正在为当前 BGE-M3 重新生成索引，现有检索与任务继续运行。",
      noticeTitle: "正在重建当前模型索引，不影响现有任务。",
      noticeCopy: "完成并校验后原子替换当前索引；如果失败，继续使用原有索引，不留下半套数据。",
      model: "BGE-M3",
      modelMeta: "1024 维 · 正在重新处理 20 条已发布知识",
      details: [["当前步骤", "生成向量并写入替换索引"], ["正在处理", "交接摘要的书写规范"], ["失败", "0"], ["当前在线检索", "BGE-M3 · 现有索引"]],
      finalTitle: "原子替换当前索引",
      finalCopy: "知识库、任务预检与正式执行继续使用 BGE-M3，替换完成后采用最新索引。",
      isolationTitle: "当前模型索引重建",
      isolation: [["模型", "BGE-M3 · 1024 维"], ["索引策略", "校验完成后替换"], ["向量混用", "禁止"], ["任务影响", "无中断"]]
    } : {
      subtitle: "正在为新模型建立独立索引，当前检索仍使用旧配置。",
      noticeTitle: "正在为新模型重建索引，不影响现有任务。",
      noticeCopy: "完成并校验后才会切换模型；如果失败，继续使用旧模型，不留下半套索引。",
      model: "OpenAI text-embedding-3-small",
      modelMeta: "1536 维 · 正在处理已发布知识",
      details: [["当前步骤", "生成向量并写入新语料"], ["正在处理", "交接摘要的书写规范"], ["失败", "0"], ["当前在线检索", "仍使用 BGE-M3"]],
      finalTitle: "原子切换到新模型",
      finalCopy: "知识库、任务预检与正式执行一起切换，旧配置保留可回退。",
      isolationTitle: "新旧语料隔离",
      isolation: [["旧模型", "BGE-M3 · 1024 维"], ["新模型", "1536 维"], ["混合存储", "禁止"], ["任务影响", "无中断"]]
    };
    go("reindex");
    one("#kb4-reindex-subtitle").textContent = content.subtitle;
    one("#kb4-reindex-notice-title").textContent = content.noticeTitle;
    one("#kb4-reindex-notice-copy").textContent = content.noticeCopy;
    one("#kb4-reindex-model").textContent = content.model;
    one("#kb4-reindex-model-meta").textContent = content.modelMeta;
    fillKeyValues(one("#kb4-reindex-details"), content.details);
    one("#kb4-reindex-final-title").textContent = content.finalTitle;
    one("#kb4-reindex-final-copy").textContent = content.finalCopy;
    one("#kb4-reindex-isolation-title").textContent = content.isolationTitle;
    fillKeyValues(one("#kb4-reindex-isolation"), content.isolation);
  }
  function resetValidation() {
    one("#kb4-match").hidden = true;
    one("#kb4-save-config").disabled = true;
    one("#kb4-test-status").textContent = "";
  }
  function renderMatchModels() {
    var container = one(".kb4-match-models");
    container.textContent = "";
    providerDefaults[activeProvider].models.forEach(function (model) {
      var button = document.createElement("button");
      button.className = "kb4-match-model";
      button.type = "button";
      button.dataset.selectModel = model[0];
      button.dataset.dims = model[2];
      var text = document.createElement("span");
      var code = document.createElement("code");
      code.textContent = model[0];
      var description = document.createElement("p");
      description.textContent = model[1];
      text.append(code, description);
      var dims = document.createElement("span");
      dims.className = "kb4-dims";
      dims.textContent = model[2] + " 维";
      button.append(text, dims);
      container.appendChild(button);
    });
  }
  function testConfiguration() {
    var key = one("#kb4-api-key").value.trim();
    var base = one("#kb4-base-url").value.trim();
    var model = one("#kb4-model").value.trim();
    if (!key || !base || !model) {
      one("#kb4-test-status").textContent = "请先填写 API Key、Base URL 和模型";
      return;
    }
    var button = one("#kb4-test-config");
    button.disabled = true;
    one("#kb4-test-status").textContent = "正在验证连接与维度…";
    setTimeout(function () {
      renderMatchModels();
      one("#kb4-match").hidden = false;
      one("#kb4-save-config").disabled = false;
      one("#kb4-test-status").textContent = "连接已验证";
      button.disabled = false;
    }, 550);
  }

  document.addEventListener("click", function (event) {
    var target = event.target.closest("button");
    if (!target) return;
    if (target.dataset.go) go(target.dataset.go);
    if (target.hasAttribute("data-new-entry")) openEditor(null, target);
    if (target.dataset.openEntry) openEntry(target.dataset.openEntry, target);
    if (target.dataset.editEntry) openEditor(target.dataset.editEntry, target);
    if (target.hasAttribute("data-close-panel")) closeDrawers(true);
    if (target.hasAttribute("data-dialog-cancel")) closeConfirm(true);
    if (target.dataset.filter) applyFilter(target.dataset.filter);
    if (target.dataset.publish) {
      if (target.dataset.publish === "order-draft") {
        openEntry("order-draft", target);
        showToast("这条草稿有相似知识，请先核对正文与来源再发布。");
      } else publishEntry(target.dataset.publish);
    }
    if (target.dataset.searchMode) {
      all("[data-search-mode]", target.parentElement).forEach(function (button) { button.setAttribute("aria-pressed", String(button === target)); });
      var mode = target.dataset.searchMode;
      var descriptions = {
        hybrid: "命中 2 条 · 语义向量与 PostgreSQL 关键词结果经 RRF 合并 · 0.18 秒",
        semantic: "命中 2 条 · BGE-M3 语义向量召回 · 0.15 秒",
        keyword: "命中 1 条 · PostgreSQL 关键词检索 · 0.06 秒"
      };
      var description = one("[data-search-description]");
      if (description) description.textContent = descriptions[mode];
      var semanticOnly = one('[data-view="search"] [data-entry-id="incident"]');
      if (semanticOnly) semanticOnly.hidden = mode === "keyword";
    }
    if (target.dataset.provider) {
      activeProvider = target.dataset.provider;
      all("[data-provider]").forEach(function (button) { button.setAttribute("aria-pressed", String(button === target)); });
      var defaults = providerDefaults[activeProvider];
      one("#kb4-base-url").value = defaults.base;
      one("#kb4-model").value = defaults.model;
      one("#kb4-dimensions").value = defaults.dims;
      resetValidation();
    }
    if (target.dataset.selectModel) {
      one("#kb4-model").value = target.dataset.selectModel;
      one("#kb4-dimensions").value = target.dataset.dims;
      one("#kb4-test-status").textContent = "已选择 " + target.dataset.selectModel + " · " + target.dataset.dims + " 维";
    }
    if (target.hasAttribute("data-test-connection")) showToast("连接正常：BGE-M3 可用，返回向量维度 1024。模拟测试未发起网络请求。");
    if (target.hasAttribute("data-start-reindex")) {
      openConfirm("重建当前模型索引？", "将重新计算 20 条已发布知识的 BGE-M3 向量。期间现有检索和任务继续运行，完成校验后再原子替换索引。", "开始重建", function () { showReindex("current"); }, target);
    }
    if (target.dataset.activateProfile) {
      openConfirm("启用新模型并重建索引？", "将使用“" + target.dataset.activateProfile + "”为 20 条已发布知识生成独立向量索引。完成并校验前继续使用 BGE-M3，任务不会中断。", "开始重建并启用", function () { showReindex("new"); }, target);
    }
    if (target.dataset.deleteProfile) {
      openConfirm("删除模型配置？", "将删除“" + target.dataset.deleteProfile + "”的服务端配置和密钥。知识正文不会删除；此配置尚未启用，不影响正在使用的 BGE-M3。", "删除配置与密钥", function () {
        var row = target.closest(".kb4-profile-row");
        if (row) row.remove();
        showToast("模型配置与密钥已删除（仅模拟）。当前 BGE-M3 不受影响。");
      }, target);
    }
  });

  one("#kb4-detail-edit").addEventListener("click", function () { openEditor(currentEntryId, this); });
  one("#kb4-detail-publish").addEventListener("click", function () {
    publishEntry(currentEntryId);
    closeDrawers(true);
  });
  one("#kb4-detail-archive").addEventListener("click", function () {
    var id = currentEntryId;
    openConfirm("归档这条知识？", "归档后，“" + entries[id].title + "”会从检索结果与后续任务上下文中移除。正文、来源和历史引用保留，不会删除原始任务。", "归档知识", function () {
      entries[id].status = "archived";
      entries[id].index[0][1] = "已归档 · 不参与检索";
      syncEntryDom(id);
      closeDrawers(false);
      showToast("知识已归档（仅模拟）。历史来源与引用仍可追溯。");
    }, this);
  });
  one("#kb4-dialog-confirm").addEventListener("click", function () {
    var action = dialogAction;
    closeConfirm(false);
    if (action) action();
  });

  all("[data-search-form]").forEach(function (form) {
    form.addEventListener("submit", function (event) {
      event.preventDefault();
      var query = one('input[name="query"]', form).value.trim() || "发布后出问题怎么回退";
      var currentView = form.closest("[data-view]").dataset.view;
      if (currentView === "unconfigured" || currentView === "degraded") {
        var matches = 0;
        all(".kb4-entry", form.closest("[data-view]")).forEach(function (article) {
          var match = article.textContent.toLowerCase().indexOf(query.toLowerCase()) !== -1;
          article.hidden = !match;
          if (match) matches += 1;
        });
        showToast(matches ? "关键词检索到 " + matches + " 条示例知识。" : "当前示例中没有匹配“" + query + "”的知识。" );
        return;
      }
      go("search");
      var searchView = one('[data-view="search"]');
      one('input[name="query"]', searchView).value = query;
      one(".kb4-list-heading strong", searchView).textContent = "“" + query + "”";
    });
  });

  one("#kb4-test-config").addEventListener("click", testConfiguration);
  all("#kb4-api-key, #kb4-base-url, #kb4-model").forEach(function (input) { input.addEventListener("input", resetValidation); });
  one("#kb4-dimensions").addEventListener("change", resetValidation);
  one("#kb4-config-form").addEventListener("submit", function (event) {
    event.preventDefault();
    if (one("#kb4-save-config").disabled) return;
    showToast("模型配置已保存（仅模拟）。下一步将独立重建索引，完成后再切换。");
    setTimeout(function () { go("settings"); }, 700);
  });
  one("#kb4-entry-form").addEventListener("submit", function (event) {
    event.preventDefault();
    var title = one("#kb4-entry-title").value.trim();
    var body = one("#kb4-entry-body").value.trim();
    if (!title || !body) return;
    if (editingEntryId) {
      entries[editingEntryId].title = title;
      entries[editingEntryId].kind = one("#kb4-entry-kind").value;
      entries[editingEntryId].body = body;
      entries[editingEntryId].status = "published";
      syncEntryDom(editingEntryId);
    }
    closeDrawers(true);
    showToast(editingEntryId ? "知识已更新并发布，变更条目将重新索引（仅模拟）。" : "新知识已发布，正在加入索引（仅模拟）。");
  });
  one("#kb4-save-draft").addEventListener("click", function () {
    if (!one("#kb4-entry-title").value.trim() || !one("#kb4-entry-body").value.trim()) {
      showToast("请先填写标题和正文，再保存草稿。");
      return;
    }
    closeDrawers(true);
    showToast("草稿已保存（仅模拟），不会进入检索或任务上下文。");
  });

  document.addEventListener("keydown", function (event) {
    var dialog = one("#kb4-dialog-root");
    var detail = one("#kb4-detail-root");
    var edit = one("#kb4-edit-root");
    var activeRoot = !dialog.hidden ? dialog : !edit.hidden ? edit : !detail.hidden ? detail : null;
    if (event.key === "Escape") {
      if (!dialog.hidden) closeConfirm(true);
      else if (activeRoot) closeDrawers(true);
      return;
    }
    if (event.key !== "Tab" || !activeRoot) return;
    var focusable = all('button:not([disabled]):not([hidden]), input:not([disabled]), textarea:not([disabled]), select:not([disabled]), a[href]', activeRoot).filter(function (node) { return node.offsetParent !== null; });
    if (!focusable.length) return;
    var first = focusable[0];
    var last = focusable[focusable.length - 1];
    if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last.focus(); }
    else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus(); }
  });

  applyFilter("all");
})();
