(function () {
  "use strict";

  var validStates = ["library", "publish", "indexing", "published", "publish-error", "search", "settings"];
  var publishStates = ["publish", "indexing", "published", "publish-error"];
  var currentState = "library";
  var persistedState = "draft";
  var lastTrigger = null;
  var publishTimer = null;
  var saveTimer = null;
  var toastTimer = null;

  function one(selector, root) { return (root || document).querySelector(selector); }
  function all(selector, root) { return Array.prototype.slice.call((root || document).querySelectorAll(selector)); }
  function showToast(message) {
    var toast = one("#kb5-toast");
    clearTimeout(toastTimer);
    toast.textContent = message;
    toast.hidden = false;
    toastTimer = setTimeout(function () { toast.hidden = true; }, 3600);
  }
  function updateUrl(state) {
    var url = new URL(location.href);
    url.searchParams.delete("state");
    url.searchParams.delete("view");
    if (state === "search" || state === "settings") url.searchParams.set("view", state);
    else if (state !== "library") url.searchParams.set("state", state);
    history.replaceState(null, "", url);
  }
  function syncLibrary() {
    var entry = one("#cloud-entry");
    var status = one("[data-cloud-status]", entry);
    var index = one("[data-cloud-index]", entry);
    var published = persistedState === "published" || persistedState === "error";
    var complete = persistedState === "published";
    entry.dataset.status = published ? "published" : "draft";
    status.textContent = published ? "已发布" : "待发布";
    status.className = "kb4-tag " + (published ? "published" : "draft");
    index.textContent = complete ? "索引可用 · 1024 维" : persistedState === "error" ? "索引失败 · 对任务不可见" : "未进入索引";
    index.className = "kb5-soft-status" + (complete ? " indexed" : "");
    one("[data-cloud-draft]").hidden = published;
    one("[data-cloud-proof]").hidden = !complete;
    one("[data-model-published]").textContent = published ? "21 条" : "20 条";
    one("[data-model-indexed]").textContent = complete ? "21 / 21" : "20 / 20";
    one("[data-model-drafts]").textContent = published ? "0 条" : "1 条 · 隔离";
    var primary = one(".kb4-entry-ops .publish", entry);
    primary.textContent = published ? "查看发布记录" : "预览并发布";
    primary.dataset.go = complete ? "published" : persistedState === "error" ? "publish-error" : "publish";
    all('[data-filter]').forEach(function (button) {
      if (button.getAttribute("aria-selected") === "true") applyFilter(button.dataset.filter);
    });
  }
  function setStep(name, state, text) {
    var step = one('[data-step="' + name + '"]');
    step.classList.remove("is-active", "is-complete", "is-error");
    if (state !== "pending") step.classList.add("is-" + state);
    one(".kb5-step-state", step).textContent = text;
  }
  function setFormDisabled(disabled) {
    all("#kb5-entry-title, #kb5-entry-kind, #kb5-entry-body").forEach(function (field) { field.disabled = disabled; });
  }
  function renderPublish(state) {
    var isPublish = state === "publish";
    var isIndexing = state === "indexing";
    var isPublished = state === "published";
    var isError = state === "publish-error";
    setFormDisabled(!isPublish);
    one("#kb5-index-success").hidden = !isPublished;
    one("#kb5-index-error").hidden = !isError;
    one("#kb5-before-publish").hidden = isPublished;
    one("#kb5-after-publish").hidden = !isPublished;
    one("#kb5-confirm-publish").hidden = !isPublish;
    one("#kb5-retry-publish").hidden = !isError;
    one("#kb5-finish-publish").hidden = !isPublished;
    one("#kb5-search-published").hidden = !isPublished;
    one("#kb5-save-draft").hidden = isIndexing || isPublished;
    one("#kb5-save-draft").textContent = isError ? "稍后处理" : "保存草稿";
    one("#kb5-publish-footnote").textContent = isPublished ? "正文、分块、向量维度与来源均已留证。" : isError ? "正文仍在；重试只生成索引，不重复创建知识。" : isIndexing ? "正在处理，请勿重复提交。" : "正文和来源会在发布失败时保留。";
    ["save", "chunk", "embed", "verify"].forEach(function (name) { setStep(name, "pending", "待执行"); });
    var tag = one("#kb5-index-tag");
    tag.className = "kb4-tag";
    if (isPublish) {
      one("#kb5-publish-subtitle").textContent = "先确认正文与来源，再发布并生成向量。";
      one("#kb5-index-heading").textContent = "发布后的索引路径";
      one("#kb5-index-copy").textContent = "发布会保存正文、建立分块，并调用当前工作区配置的向量模型。";
      tag.textContent = "等待发布";
    } else if (isIndexing) {
      one("#kb5-publish-subtitle").textContent = "发布版本已保存，正在建立可检索的向量索引。";
      one("#kb5-index-heading").textContent = "正在生成向量索引";
      one("#kb5-index-copy").textContent = "当前只处理这条知识，不影响已有知识的搜索和任务。";
      tag.textContent = "索引中";
      tag.classList.add("draft");
      setStep("save", "complete", "版本 v1");
      setStep("chunk", "complete", "1 / 1");
      setStep("embed", "active", "正在调用");
    } else if (isPublished) {
      one("#kb5-publish-subtitle").textContent = "正文与索引都已完成，可随时回看这份发布凭证。";
      one("#kb5-index-heading").textContent = "发布与索引已完成";
      one("#kb5-index-copy").textContent = "只有检索相关度达标的任务才会带入这条知识。";
      tag.textContent = "检索可用";
      tag.classList.add("published");
      setStep("save", "complete", "版本 v1");
      setStep("chunk", "complete", "1 / 1");
      setStep("embed", "complete", "1 个向量");
      setStep("verify", "complete", "实测 1024 维");
    } else if (isError) {
      one("#kb5-publish-subtitle").textContent = "发布版本和正文已保存，只有向量索引需要重试。";
      one("#kb5-index-heading").textContent = "索引未完成，正文仍保留";
      one("#kb5-index-copy").textContent = "失败条目不会进入检索，也不会被任务当作已索引知识使用。";
      tag.textContent = "索引失败";
      tag.classList.add("archived");
      setStep("save", "complete", "版本 v1");
      setStep("chunk", "complete", "1 / 1");
      setStep("embed", "error", "请求超时");
    }
  }
  function applyState(state, options) {
    options = options || {};
    if (validStates.indexOf(state) === -1) state = "library";
    clearTimeout(publishTimer);
    var root = one("#kb5-publish-root");
    var wasClosed = root.hidden;
    currentState = state;
    if (state === "published") persistedState = "published";
    if (state === "publish-error") persistedState = "error";
    if (state === "indexing") persistedState = "published";
    var view = state === "search" || state === "settings" ? state : "library";
    all("[data-kb5-view]").forEach(function (section) { section.hidden = section.dataset.kb5View !== view; });
    all("[data-kb5-state]").forEach(function (chip) { chip.setAttribute("aria-pressed", String(chip.dataset.kb5State === state)); });
    root.hidden = publishStates.indexOf(state) === -1;
    document.body.style.overflow = root.hidden ? "" : "hidden";
    if (!root.hidden) {
      renderPublish(state);
      if (wasClosed) {
        lastTrigger = document.activeElement;
        setTimeout(function () { one(state === "publish" ? "#kb5-entry-title" : ".kb4-close", root).focus(); }, 0);
      }
    } else if (!wasClosed && lastTrigger && document.contains(lastTrigger)) {
      lastTrigger.focus();
    }
    syncLibrary();
    updateUrl(state);
    if (!options.keepScroll) window.scrollTo({ top: 0, behavior: "instant" });
    if (state === "indexing" && options.autoComplete !== false) {
      publishTimer = setTimeout(function () { applyState("published", { keepScroll: true }); }, 1100);
    }
  }
  function applyFilter(filter) {
    var visible = 0;
    all('[data-kb5-view="library"] [data-entry]').forEach(function (entry) {
      var show = filter === "all" ? entry.dataset.status !== "archived" : entry.dataset.status === filter;
      entry.hidden = !show;
      if (show) visible += 1;
    });
    all("[data-filter]").forEach(function (button) { button.setAttribute("aria-selected", String(button.dataset.filter === filter)); });
    one("[data-kb5-list-count]").textContent = visible + " 条示例 · 正文与索引状态分开显示";
  }
  function startPublish() {
    applyState("indexing", { autoComplete: true, keepScroll: true });
  }

  document.addEventListener("click", function (event) {
    if (event.target.closest("[data-close-drawer]")) {
      document.body.classList.remove("drawer-open");
      var drawerToggle = one("[data-drawer-toggle]");
      if (drawerToggle) drawerToggle.setAttribute("aria-expanded", "false");
      return;
    }
    var button = event.target.closest("button");
    if (!button) return;
    if (button.dataset.go) applyState(button.dataset.go);
    if (button.hasAttribute("data-close-publish")) applyState("library");
    if (button.dataset.filter) applyFilter(button.dataset.filter);
    if (button.dataset.kb5State) {
      applyState(button.dataset.kb5State, { autoComplete: false });
      if (window.matchMedia("(max-width: 600px)").matches) {
        one(".demo-bar").classList.remove("open");
        one("[data-demo-toggle]").setAttribute("aria-expanded", "false");
      }
    }
    if (button.dataset.traceTab) {
      all("[data-trace-tab]").forEach(function (tab) { tab.setAttribute("aria-selected", String(tab === button)); });
      all("[data-trace-panel]").forEach(function (panel) { panel.hidden = panel.dataset.tracePanel !== button.dataset.traceTab; });
    }
    if (button.hasAttribute("data-test-model")) {
      button.disabled = true;
      button.textContent = "正在测试…";
      setTimeout(function () {
        button.disabled = false;
        button.textContent = "重新测试连接";
        showToast("连接正常（模拟）：text-embedding-v4 实际返回 1024 维，与当前索引一致。");
      }, 600);
    }
    if (button.hasAttribute("data-reindex")) {
      button.disabled = true;
      button.textContent = "正在校验索引…";
      setTimeout(function () {
        button.disabled = false;
        button.textContent = "重建已发布知识索引";
        showToast("重建将使用独立语料（模拟）；校验完成前继续使用当前 1024 维索引。");
      }, 600);
    }
    if (button.hasAttribute("data-demo-hide")) document.body.classList.add("demo-hidden");
    if (button.hasAttribute("data-demo-toggle")) {
      var open = one(".demo-bar").classList.toggle("open");
      button.setAttribute("aria-expanded", String(open));
    }
    if (button.hasAttribute("data-drawer-toggle")) {
      var drawerOpen = document.body.classList.toggle("drawer-open");
      button.setAttribute("aria-expanded", String(drawerOpen));
    }
    if (button.hasAttribute("data-close-drawer")) {
      document.body.classList.remove("drawer-open");
      var toggle = one("[data-drawer-toggle]");
      if (toggle) toggle.setAttribute("aria-expanded", "false");
    }
  });

  all("[data-kb5-search]").forEach(function (form) {
    form.addEventListener("submit", function (event) {
      event.preventDefault();
      applyState("search");
    });
  });
  one("#kb5-publish-form").addEventListener("submit", function (event) {
    event.preventDefault();
    if (currentState !== "publish") return;
    var title = one("#kb5-entry-title").value.trim();
    var body = one("#kb5-entry-body").value.trim();
    if (!title || !body) return;
    one("#kb5-publish-title").textContent = title;
    one("#cloud-entry .kb4-entry-title").textContent = title;
    one("#cloud-entry .kb4-entry-excerpt").textContent = body.split("\n").filter(function (line) { return line.trim(); }).slice(1, 3).join(" ");
    startPublish();
  });
  one("#kb5-save-draft").addEventListener("click", function () {
    if (currentState === "publish-error") {
      applyState("library");
      showToast("发布版本与正文已保留；可以从知识列表重新打开并重试索引。");
      return;
    }
    persistedState = "draft";
    applyState("library");
    showToast("草稿已保存（仅模拟），不会进入索引或任务上下文。");
  });
  one("#kb5-retry-publish").addEventListener("click", startPublish);
  one("#kb5-finish-publish").addEventListener("click", function () {
    applyState("library");
    showToast("发布完成：1 个正文分块已生成 1024 维向量（模拟）。");
  });
  all("#kb5-entry-title, #kb5-entry-body").forEach(function (field) {
    field.addEventListener("input", function () {
      clearTimeout(saveTimer);
      one("#kb5-save-state span:last-child").textContent = "正在保存更改…";
      saveTimer = setTimeout(function () {
        one("#kb5-save-state span:last-child").textContent = "所有更改已保存到本地草稿 · 关闭或重试都不会清空正文";
      }, 350);
    });
  });
  document.addEventListener("keydown", function (event) {
    if (event.key !== "Escape") return;
    if (!one("#kb5-publish-root").hidden) applyState("library");
    document.body.classList.remove("drawer-open");
  });

  var params = new URLSearchParams(location.search);
  var initialState = params.get("view") || params.get("state") || "library";
  applyState(initialState, { autoComplete: false, keepScroll: true });
})();
