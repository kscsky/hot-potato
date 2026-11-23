// 交付物分级原型：?prototype=artifacts&state=review
// 真实案例：TESTadada 任务，模型申报 20 个交付物，其中 18 个是脚本/中间数据。
// 交付物 = 面向人的最终结果；过程文件留档可查，不参与验收。
// 视图：默认（过程文件折叠） · ?view=expanded（展开） · ?view=promote（人工提升一个为交付物）
(function () {
  var params = new URLSearchParams(location.search);
  if (params.get("prototype") !== "artifacts") return;

  var view = params.get("view") || "collapsed";

  var deliverables = [
    {
      key: "notes",
      path: "RECON_NOTES.md",
      ext: "MD",
      kind: "doc",
      note: "侦察结论 · 这次任务的答案本体",
      size: "12.4 KB",
      sha: "sha256 3f9a…c410",
      content: [
        "# 侦察结论",
        "",
        "## 问题",
        "",
        "候选人的公开足迹能否支撑「Agent 工程师」方向的初筛？",
        "",
        "## 结论",
        "",
        "可以。GitHub 4 个仓库与目标方向直接相关，最近 90 天有持续提交；BOSS 直聘匿名采集已失效，证据与绕开路径见 github_evidence.md。",
        "",
        "## 关键事实",
        "",
        "- hot-potato / quickwork：多智能体接力方向，commit 频率高",
        "- fretwright / utatane：早期工具项目，半年无更新",
        "- BOSS 接口 code 37/35，本机 IP 已被风控",
        "",
        "> 证据逐条留档在 github_evidence.md，可复核。",
      ].join("\n"),
    },
    {
      key: "evidence",
      path: "github_evidence.md",
      ext: "MD",
      kind: "doc",
      note: "证据整理 · 每条结论可回溯到来源",
      size: "8.1 KB",
      sha: "sha256 77bd…0e55",
      content: [
        "# GitHub 证据整理",
        "",
        "## 仓库",
        "",
        "- hot-potato：主项目，近 90 天 212 次提交",
        "- quickwork：同方向早期项目，已归档",
        "",
        "## 身份交叉验证",
        "",
        "- GitHub ID 与简历邮箱一致",
        "- 提交时区集中在 UTC+8 晚间",
        "",
        "> 原始 JSON 响应在过程文件中留档，此处只保留结论与引用。",
      ].join("\n"),
    },
  ];

  var processGroups = [
    {
      label: "脚本 · 6 个 · 采集用的工具，不是结果",
      files: [
        { path: "collect_github.py", ext: "PY", kind: "script", size: "4.2 KB", content: "import requests\n\n# 拉取 GitHub 仓库与提交记录\ndef collect(user):\n    ...\n" },
        { path: "collect_identities.py", ext: "PY", kind: "script", size: "2.8 KB", content: "# 交叉验证候选人身份\n..." },
        { path: "probe_network.py", ext: "PY", kind: "script", size: "1.9 KB", content: "# 探测网络出口与代理可用性\n..." },
        { path: "probe_boss2.py", ext: "PY", kind: "script", size: "3.1 KB", content: "# 第二轮 BOSS 接口探测\n..." },
        { path: "parse_serp2.py", ext: "PY", kind: "script", size: "2.2 KB", content: "# 解析搜索结果页\n..." },
        { path: "try_boss_chrome.py", ext: "PY", kind: "script", size: "3.6 KB", content: "# 尝试用浏览器绕过登录墙\n..." },
      ],
    },
    {
      label: "中间数据 · 12 个 · 结论的原料，已被证据文档引用",
      files: [
        { path: "candidate_source.txt", ext: "TXT", kind: "data", size: "6.4 KB", content: "候选人原始资料\n..." },
        { path: "probe_network_result.json", ext: "JSON", kind: "data", size: "1.1 KB", content: '{\n  "proxy": "ok",\n  "exit_ip": "..."\n}' },
        { path: "probe_boss2_result.json", ext: "JSON", kind: "data", size: "0.9 KB", content: '{\n  "code": 37,\n  "msg": "环境异常"\n}' },
        { path: "boss_chrome_result.json", ext: "JSON", kind: "data", size: "1.3 KB", content: '{\n  "code": 35,\n  "msg": "IP异常"\n}' },
        { path: "serp_extract.json", ext: "JSON", kind: "data", size: "5.7 KB", content: '{\n  "results": []\n}' },
        { path: "github_repos.json", ext: "JSON", kind: "data", size: "14.2 KB", content: '{\n  "repos": 4\n}' },
        { path: "github_commits.json", ext: "JSON", kind: "data", size: "22.8 KB", content: '{\n  "commits": 212\n}' },
        { path: "github_identities.json", ext: "JSON", kind: "data", size: "1.6 KB", content: '{\n  "match": true\n}' },
        { path: "readme_QuickWork.txt", ext: "TXT", kind: "data", size: "3.3 KB", content: "QuickWork README 快照\n..." },
        { path: "readme_hot-potato.txt", ext: "TXT", kind: "data", size: "4.0 KB", content: "hot-potato README 快照\n..." },
        { path: "readme_fretwright.txt", ext: "TXT", kind: "data", size: "1.2 KB", content: "fretwright README 快照\n..." },
        { path: "readme_utatane.txt", ext: "TXT", kind: "data", size: "0.8 KB", content: "utatane README 快照\n..." },
      ],
    },
  ];

  if (view === "promote") {
    var promoted = null;
    processGroups[1].files = processGroups[1].files.filter(function (file) {
      if (file.path === "github_repos.json") {
        promoted = file;
        return false;
      }
      return true;
    });
    if (promoted) {
      deliverables.push({
        key: "repos",
        path: promoted.path,
        ext: promoted.ext,
        kind: "data",
        note: "你手动提升为交付物 · 原始仓库数据",
        size: promoted.size,
        sha: "sha256 待补算",
        content: promoted.content,
        promoted: true,
      });
      processGroups[1].label = "中间数据 · 11 个 · 结论的原料，已被证据文档引用";
    }
  }

  var processCount = processGroups.reduce(function (sum, group) {
    return sum + group.files.length;
  }, 0);
  var declaredTotal = deliverables.length + processCount;

  function esc(value) {
    return String(value).replace(/[&<>"']/g, function (char) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[char];
    });
  }

  var handoff = document.getElementById("handoff");
  if (!handoff) return;
  var summarySection = handoff.querySelector(".handoff-section");
  var section = document.createElement("div");
  section.className = "handoff-section ax-section";
  summarySection.insertAdjacentElement("afterend", section);

  function renderDeliverableRow(file) {
    return (
      '<div class="ax-row is-deliverable">' +
      '<span class="ax-file-mark ' + file.kind + '">' + file.ext + "</span>" +
      '<div class="ax-row-main"><strong>' + esc(file.path) + "</strong>" +
      "<span>" + esc(file.note) + " · " + file.size + "</span></div>" +
      (file.promoted
        ? '<span class="ax-verified" style="color:#6b5518">人工提升</span>'
        : '<span class="ax-verified">已核验</span>') +
      '<div class="ax-row-actions">' +
      '<button class="ax-mini-btn" type="button" data-ax-action="preview" data-kind="deliverable" data-path="' + esc(file.path) + '">预览</button>' +
      "</div></div>"
    );
  }

  function renderProcessRow(file) {
    return (
      '<div class="ax-row is-process">' +
      '<span class="ax-file-mark ' + file.kind + '">' + file.ext + "</span>" +
      '<div class="ax-row-main"><strong>' + esc(file.path) + "</strong>" +
      "<span>" + file.size + " · 留档不验收</span></div>" +
      '<div class="ax-row-actions">' +
      '<button class="ax-mini-btn promote" type="button" data-ax-action="promote" data-path="' + esc(file.path) + '">提为交付物</button>' +
      '<button class="ax-mini-btn" type="button" data-ax-action="preview" data-kind="process" data-path="' + esc(file.path) + '">预览</button>' +
      "</div></div>"
    );
  }

  function renderSection() {
    section.innerHTML =
      '<div class="ax-head"><div class="ax-head-title">' +
      '<p class="handoff-label">交付物</p>' +
      '<span class="ax-count">' + deliverables.length + " 个</span>" +
      '<span class="badge butter">机器核验 ' + deliverables.filter(function (f) { return !f.promoted; }).length + "/" + deliverables.length + "</span>" +
      "</div></div>" +
      '<div class="ax-reclassify"><span class="ax-reclassify-mark">!</span><span><strong>模型申报了 ' + declaredTotal + ' 个交付物，其中 ' + processCount + " 个按规则自动归入过程文件。</strong>" +
      "交付物是给人看的最终结果；脚本、中间数据和日志是得出结论的过程，平台留档但不参与验收。</span></div>" +
      '<div class="ax-rule"><strong>什么算交付物：</strong>' +
      '<span class="ax-rule-yes">结论与报告、文档、最终数据、构建产物</span> 算；' +
      '<span class="ax-rule-no">脚本、中间 JSON、日志、缓存</span> 不算。' +
      "模型声明时按这个口径过滤，声明错了 daemon 也会按规则兜底归类。</div>" +
      '<div class="ax-list">' + deliverables.map(renderDeliverableRow).join("") + "</div>" +
      '<details class="ax-process"' + (view === "expanded" || view === "promote" ? " open" : "") + ">" +
      '<summary class="ax-process-head">' +
      '<svg class="ax-caret" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="m6 4 4 4-4 4"/></svg>' +
      '<span class="ax-process-title">过程文件 · ' + processCount + " 个</span>" +
      '<span class="ax-process-sub">全部留档可查，不影响验收</span>' +
      '<span class="ax-process-badge">脚本 ' + processGroups[0].files.length + " · 中间数据 " + processGroups[1].files.length + "</span>" +
      "</summary>" +
      '<div class="ax-process-body">' +
      processGroups
        .map(function (group) {
          return (
            '<p class="ax-group-label">' + esc(group.label) + "</p>" +
            '<div class="ax-group">' + group.files.map(renderProcessRow).join("") + "</div>"
          );
        })
        .join("") +
      "</div></details>" +
      '<p class="ax-footer-note">某个过程文件确实该验收？点行内「提为交付物」人工覆盖；' +
      "想从源头约束，在任务模板的 <code>必交产物</code> 里声明路径，模型就只会申报这些。</p>";
  }

  // ---- 预览抽屉 ----
  var scrim = document.createElement("div");
  scrim.className = "ax-scrim";
  scrim.hidden = true;
  scrim.setAttribute("data-ax-action", "close");
  document.body.appendChild(scrim);

  var drawer = document.createElement("aside");
  drawer.className = "ax-drawer";
  drawer.hidden = true;
  drawer.setAttribute("role", "dialog");
  drawer.setAttribute("aria-modal", "true");
  document.body.appendChild(drawer);

  var toast = document.createElement("div");
  toast.className = "ax-toast";
  toast.hidden = true;
  document.body.appendChild(toast);

  var toastTimer = null;
  function showToast(message) {
    window.clearTimeout(toastTimer);
    toast.textContent = message;
    toast.hidden = false;
    toastTimer = window.setTimeout(function () {
      toast.hidden = true;
    }, 3600);
  }

  function findFile(kind, path) {
    var pools = kind === "deliverable" ? [deliverables] : processGroups.map(function (g) { return g.files; });
    for (var i = 0; i < pools.length; i++) {
      for (var j = 0; j < pools[i].length; j++) {
        if (pools[i][j].path === path) return pools[i][j];
      }
    }
    return null;
  }

  function renderMarkdown(source) {
    var html = "";
    source.split("\n").forEach(function (line) {
      if (line.indexOf("# ") === 0) html += "<h3>" + esc(line.slice(2)) + "</h3>";
      else if (line.indexOf("## ") === 0) html += "<h4>" + esc(line.slice(3)) + "</h4>";
      else if (line.indexOf("- ") === 0) html += "<li>" + inline(line.slice(2)) + "</li>";
      else if (line.indexOf("> ") === 0) html += "<blockquote>" + inline(line.slice(2)) + "</blockquote>";
      else if (line.trim() === "") html += "";
      else html += "<p>" + inline(line) + "</p>";
    });
    return html;
    function inline(text) {
      return esc(text).replace(/\*\*(.+?)\*\*/g, "<strong>$1</strong>");
    }
  }

  function openDrawer(kind, path) {
    var file = findFile(kind, path);
    if (!file) return;
    var isMd = file.ext === "MD";
    drawer.innerHTML =
      '<div class="ax-drawer-head"><div class="ax-drawer-title"><span>' +
      (kind === "deliverable" ? "交付物" : "过程文件 · 留档") +
      "</span><h2>" + esc(file.path) + '</h2></div>' +
      '<button class="ax-close" type="button" data-ax-action="close" aria-label="关闭预览">×</button></div>' +
      '<div class="ax-drawer-meta"><span>' + file.size + "</span><span>" + (file.sha || "留档 · 未核验") + "</span></div>" +
      '<div class="ax-drawer-content">' +
      (isMd ? '<div class="ax-markdown">' + renderMarkdown(file.content) + "</div>" : '<pre class="ax-preview-raw">' + esc(file.content) + "</pre>") +
      "</div>" +
      '<div class="ax-drawer-foot">内容由智能体产出 · 平台只核对文件存在与哈希，不背书内容正确性</div>';
    scrim.hidden = false;
    drawer.hidden = false;
  }

  function closeDrawer() {
    scrim.hidden = true;
    drawer.hidden = true;
  }

  document.addEventListener("click", function (event) {
    var button = event.target.closest("[data-ax-action]");
    if (!button) return;
    var action = button.getAttribute("data-ax-action");
    if (action === "preview") openDrawer(button.getAttribute("data-kind"), button.getAttribute("data-path"));
    if (action === "close") closeDrawer();
    if (action === "promote") {
      showToast("已把「" + button.getAttribute("data-path") + "」提为交付物（演示）。真实实现会要求 daemon 补算哈希并计入验收。");
    }
  });

  document.addEventListener("keydown", function (event) {
    if (event.key === "Escape" && !drawer.hidden) closeDrawer();
  });

  renderSection();

  if (view === "promote") {
    window.setTimeout(function () {
      showToast("github_repos.json 已被你提为交付物，过程文件从 18 个变为 17 个（演示视图）。");
    }, 600);
  }
})();
