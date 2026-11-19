// Three acceptance variants on the existing Issue detail route, switchable via ?prototype=acceptance&variant=A|B|C.
(function () {
  var params = new URLSearchParams(location.search);
  if (params.get("prototype") !== "acceptance") return;

  var variants = [
    { id: "A", name: "双轨工作台" },
    { id: "B", name: "三步验收向导" },
    { id: "C", name: "证据清单" },
  ];
  var current = params.get("variant") || "A";
  if (!variants.some(function (item) { return item.id === current; })) current = "A";
  var handoffDecision = "pending";
  var codeDecision = "pending";
  var wizardStep = 1;

  document.body.classList.add("acceptance-prototype-mode");
  var host = document.createElement("div");
  host.id = "acceptance-prototype";
  host.className = "acceptance-prototype";
  document.querySelector(".turn-brief").insertAdjacentElement("afterend", host);

  var switcher = document.createElement("nav");
  switcher.className = "ap-switcher";
  switcher.setAttribute("aria-label", "可配置验收原型方案");
  document.body.appendChild(switcher);

  function badge(decision, kind) {
    var accepted = decision === "accepted";
    return '<span class="badge ' + (accepted ? "leaf" : "butter") + '">' +
      (accepted ? "已接受" : kind === "handoff" ? "等待交接验收" : "等待代码验收") + "</span>";
  }

  function liveState() {
    var handoffAccepted = handoffDecision === "accepted";
    var codeAccepted = codeDecision === "accepted";
    return '<div class="ap-live-state" aria-live="polite" aria-label="当前完整验收状态">' +
      '<div class="ap-live-item"><span>交接</span><strong class="' + (handoffAccepted ? "accepted" : "pending") + '">' + (handoffAccepted ? "已接受" : "待验收") + "</strong></div>" +
      '<div class="ap-live-item"><span>代码</span><strong class="' + (codeAccepted ? "accepted" : "pending") + '">' + (codeAccepted ? "已接受" : "待验收") + "</strong></div>" +
      '<div class="ap-live-item"><span>第 4 棒</span><strong class="' + (handoffAccepted ? "accepted" : "pending") + '">' + (handoffAccepted ? "已激活" : "未激活") + "</strong></div>" +
      '<div class="ap-live-item"><span>主分支</span><strong>未变更 · 未合并</strong></div>' +
      "</div>";
  }

  function policy() {
    return '<div class="ap-policy"><strong>发布接力 v3 · 本棒验收规则</strong><span>2 项必交产物 · 4 项必过检查 · 管理者审核</span></div>';
  }

  function heading(variant, title, copy) {
    return '<div class="ap-heading"><div><p class="ap-eyebrow">可配置验收 · 方案 ' + variant + '</p><h2>' + title + "</h2><p>" + copy + "</p></div>" + policy() + "</div>";
  }

  function machineChecks() {
    var checks = [
      ["pnpm typecheck", "21.4s · exit 0"],
      ["pnpm test", "48.7s · 31 passed · exit 0"],
      ["git diff --check", "0.8s · exit 0"],
      ["pnpm smoke --env preview", "6m 42s · 12/12 · exit 0"],
    ];
    return '<div class="ap-check-list">' + checks.map(function (check) {
      return '<div class="ap-check-row"><span class="ap-check-name">' + check[0] + '</span><span class="ap-check-meta">daemon 实际执行 · ' + check[1] + '</span><span class="ap-check-result">必过 · 通过</span></div>';
    }).join("") + "</div>";
  }

  function selfChecks() {
    return '<blockquote><p>“12 项冒烟检查全部通过，结果符合预期。”</p><cite>模型自述 · 与左侧机检结论相互印证</cite></blockquote>' +
      '<blockquote><p>“页面操作顺手，发布体验应该没有问题。”</p><cite>模型主观判断 · 没有机器证据 · 非必过项</cite></blockquote>' +
      '<div class="ap-authority-note">模型自检只是交接说明的一部分。它不会覆盖 daemon 的退出码，也不会替人按下“接受”。</div>';
  }

  function artifacts() {
    return '<div class="ap-artifact-list">' +
      '<div class="ap-artifact"><span class="ap-file-mark">MD</span><div><strong>artifacts/smoke-report.md</strong><span>必交 · 18.4 KB · 文件存在 · SHA-256 已核对</span></div></div>' +
      '<div class="ap-artifact"><span class="ap-file-mark">LOG</span><div><strong>artifacts/rollback-dry-run.log</strong><span>必交 · 6.2 KB · 文件存在 · SHA-256 已核对</span></div></div>' +
      "</div>";
  }

  function decisions() {
    var handoffAccepted = handoffDecision === "accepted";
    var codeAccepted = codeDecision === "accepted";
    return '<div class="ap-decision-grid">' +
      '<article class="ap-decision handoff ' + (handoffAccepted ? "accepted" : "") + '">' +
        '<div class="ap-decision-head"><h3>1 · 接受交接</h3>' + badge(handoffDecision, "handoff") + "</div>" +
        "<p>确认这一棒的交付物、证据和下一棒说明足够继续使用。</p>" +
        '<p class="ap-consequence">' + (handoffAccepted ? "陈默已接受 · 第 3 棒完成 · 第 4 棒已激活" : "接受后：第 3 棒完成，第 4 棒立即激活") + "</p>" +
        "<p>不合并代码、不创建 PR，也不要求你先接受代码。</p>" +
        '<div class="ap-decision-actions"><button class="btn btn-primary" type="button" data-ap-action="accept-handoff" ' + (handoffAccepted ? "disabled" : "") + ">" + (handoffAccepted ? "交接已接受" : "接受交接并激活下一棒") + "</button></div>" +
      "</article>" +
      '<article class="ap-decision code ' + (codeAccepted ? "accepted" : "") + '">' +
        '<div class="ap-decision-head"><h3>2 · 接受代码</h3>' + badge(codeDecision, "code") + "</div>" +
        "<p>确认当前 14 个文件的 Diff 可以进入主分支，关注的是代码本身。</p>" +
        '<p class="ap-consequence">' + (codeAccepted ? "陈默已接受代码 · 分支仍未合并" : "接受后：只标记代码可合并，仍由你创建 PR 或合并") + "</p>" +
        "<p>不会代替交接验收，也不会单独推进接力路线。</p>" +
        '<div class="ap-decision-actions"><button class="btn btn-secondary" type="button" data-ap-action="diff">查看 Diff</button><button class="btn btn-secondary" type="button" data-ap-action="accept-code" ' + (codeAccepted ? "disabled" : "") + ">" + (codeAccepted ? "代码已接受" : "接受代码") + "</button></div>" +
      "</article>" +
      '</div><p class="ap-decision-note">规则在任务创建时从模板写入本棒；模型不能临时删掉必交项或把失败检查改成通过。</p>';
  }

  function renderDual() {
    return '<section class="ap-shell ap-dual">' +
      heading("A", "先核实证据，再做两个独立决定", "机器证明“实际发生了什么”，人决定“能不能交给下一棒”和“代码能不能进入主分支”。这是两条不同的责任线。") +
      liveState() +
      '<div class="ap-evidence-grid"><section class="ap-machine"><div class="ap-section-title"><h3>平台机器检查</h3><span>4 / 4 通过 · 必过</span></div>' + machineChecks() + '</section>' +
      '<aside class="ap-self"><div class="ap-section-title"><h3>模型自检</h3><span>仅供参考</span></div>' + selfChecks() + "</aside></div>" +
      '<section class="ap-artifacts"><div class="ap-section-title"><h3>必交产物</h3><span>2 / 2 已核验 · 不是模型说存在就算</span></div>' + artifacts() + "</section>" +
      decisions() + "</section>";
  }

  function wizardBody() {
    if (wizardStep === 1) {
      return '<p class="ap-wizard-intro"><strong>第 1 步：先确认这一棒到底交付了什么</strong>产物清单来自模板。daemon 在运行目录中检查文件是否存在并计算哈希，模型只负责声明，不能自报通过。</p>' + artifacts() +
        '<div class="ap-authority-note">如果必交文件缺失，这一棒会保持“部分完成”，不能接受交接；但你可以查看已有产物并选择退回修正。</div>';
    }
    if (wizardStep === 2) {
      return '<p class="ap-wizard-intro"><strong>第 2 步：分清“模型说通过”和“平台真的跑过”</strong>只有 daemon 实际执行的命令才进入机器结论。模型自检保留为参考，不混在一起计算通过率。</p>' +
        '<div class="ap-evidence-grid"><section class="ap-machine"><div class="ap-section-title"><h3>平台机器检查</h3><span>4 / 4 通过</span></div>' + machineChecks() + '</section><aside class="ap-self"><div class="ap-section-title"><h3>模型自检</h3><span>无决策权</span></div>' + selfChecks() + "</aside></div>";
    }
    return '<p class="ap-wizard-intro"><strong>第 3 步：分别做交接和代码决定</strong>你可以只接受交接，让第 4 棒先继续；也可以只接受代码，但仍让路线停在当前审核状态。</p>' + decisions();
  }

  function renderWizard() {
    var steps = ["确认交付物", "核对检查来源", "做两个决定"];
    return '<section class="ap-shell ap-wizard">' +
      heading("B", "用三步完成验收，不把结论塞给一张摘要", "适合第一次接触接力验收的人：先看产物，再看检查来源，最后才出现两个决定。") +
      liveState() +
      '<div class="ap-stepper" aria-label="验收步骤">' + steps.map(function (label, index) {
        var step = index + 1;
        return '<button class="ap-step" type="button" data-ap-action="wizard-step" data-step="' + step + '" aria-current="' + (wizardStep === step ? "step" : "false") + '"><span>' + step + "</span><strong>" + label + "</strong></button>";
      }).join("") + "</div>" +
      '<div class="ap-wizard-body">' + wizardBody() + "</div>" +
      '<div class="ap-wizard-footer"><span class="ap-footer-state">当前：交接 ' + (handoffDecision === "accepted" ? "已接受" : "待验收") + " · 代码 " + (codeDecision === "accepted" ? "已接受" : "待验收") + " · 主分支未变更</span>" +
      '<button class="btn btn-secondary" type="button" data-ap-action="wizard-prev" ' + (wizardStep === 1 ? "disabled" : "") + ">上一步</button>" +
      (wizardStep < 3 ? '<button class="btn btn-primary" type="button" data-ap-action="wizard-next">下一步</button>' : '<button class="btn btn-secondary" type="button" data-ap-action="wizard-step" data-step="1">回到交付物</button>') +
      "</div></section>";
  }

  function ledgerDecisions() {
    var handoffAccepted = handoffDecision === "accepted";
    var codeAccepted = codeDecision === "accepted";
    return '<section class="ap-ledger-decisions" aria-label="两个独立验收决定">' +
      '<div class="ap-ledger-decision"><h3>接受交接<span>' + (handoffAccepted ? "已接受 · 下一棒已激活" : "待验收 · 控制路线") + '</span></h3><p>责任从第 3 棒转移到第 4 棒。接受的是交付和下一棒上下文，不是代码合并。</p><button class="btn btn-primary" type="button" data-ap-action="accept-handoff" ' + (handoffAccepted ? "disabled" : "") + ">" + (handoffAccepted ? "交接已接受" : "接受交接") + "</button></div>" +
      '<div class="ap-ledger-decision"><h3>接受代码<span>' + (codeAccepted ? "已接受 · 等待 PR/合并" : "待验收 · 控制代码") + '</span></h3><p>确认 Diff 可以进入主分支。平台仍不自动合并，也不会因为这一步推进接力路线。</p><button class="btn btn-secondary" type="button" data-ap-action="accept-code" ' + (codeAccepted ? "disabled" : "") + ">" + (codeAccepted ? "代码已接受" : "接受代码") + "</button></div>" +
      "</section>";
  }

  function renderLedger() {
    var rows = [
      ["artifacts/smoke-report.md", "daemon · 文件与 SHA-256", "必交 · 已核验"],
      ["artifacts/rollback-dry-run.log", "daemon · 文件与 SHA-256", "必交 · 已核验"],
      ["pnpm typecheck", "daemon · 21.4s · exit 0", "必过 · 通过"],
      ["pnpm test", "daemon · 48.7s · exit 0", "必过 · 通过"],
      ["git diff --check", "daemon · 0.8s · exit 0", "必过 · 通过"],
      ["pnpm smoke --env preview", "daemon · 6m 42s · exit 0", "必过 · 通过"],
    ];
    return '<section class="ap-shell ap-ledger">' +
      heading("C", "一张证据清单，看清每个按钮到底负责什么", "适合审核人快速扫读：所有机器证据平铺，模型自述折叠，最后只剩两行明确的责任决定。") +
      '<div class="ap-equation"><div><span>什么时候进入下一棒？</span><strong>接受交接 → 第 4 棒激活</strong></div><div><span>什么时候代码进入主分支？</span><strong>接受代码 → 再创建 PR 或人工合并</strong></div></div>' +
      liveState() +
      '<div class="ap-ledger-table" role="table" aria-label="机器验收证据"><div class="ap-ledger-row header" role="row"><span>证据</span><span>来源与结果</span><span>验收结论</span></div>' +
      rows.map(function (row) {
        return '<div class="ap-ledger-row" role="row"><strong>' + row[0] + "</strong><span>" + row[1] + '</span><span class="ap-ledger-pass">' + row[2] + "</span></div>";
      }).join("") + "</div>" +
      '<details class="ap-self-ledger"><summary>模型自述 2 条 · 不计入机器通过率</summary><p>“12 项冒烟检查全部通过”——与机器结果相互印证。</p><p>“页面操作顺手”——主观判断，没有机器证据，也不是本棒必过项。</p></details>' +
      ledgerDecisions() + "</section>";
  }

  function syncRoute() {
    var accepted = handoffDecision === "accepted";
    var route3 = document.querySelector('[data-route="3"]');
    var route4 = document.querySelector('[data-route="4"]');
    route3.className = accepted ? "route-item done" : "route-item active";
    route3.querySelector("[data-route-badge]").className = "badge " + (accepted ? "leaf" : "butter");
    route3.querySelector("[data-route-badge]").textContent = accepted ? "已交接" : "待审核";
    route3.querySelector("[data-route-note]").textContent = accepted ? "交接已接受" : "等待你验收";
    route4.className = accepted ? "route-item active" : "route-item";
    route4.querySelector("[data-route-badge-4]").className = "badge " + (accepted ? "butter" : "muted");
    route4.querySelector("[data-route-badge-4]").textContent = accepted ? "待处理" : "未开始";
    route4.querySelector("[data-route-note-4]").textContent = accepted ? "已激活 · 等待陈默" : "尚未开始";
    var turnState = document.querySelector("[data-turn-state]");
    turnState.className = "badge " + (accepted ? "leaf" : "butter");
    turnState.textContent = accepted ? "交接已接受" : "待审核";
  }

  function render() {
    if (current === "B") host.innerHTML = renderWizard();
    else if (current === "C") host.innerHTML = renderLedger();
    else host.innerHTML = renderDual();
    var item = variants.find(function (entry) { return entry.id === current; });
    switcher.innerHTML = '<button type="button" data-ap-variant="prev" aria-label="上一个方案">←</button><span class="ap-switcher-label"><small>可配置验收原型</small><strong>' + item.id + " · " + item.name + '</strong></span><button type="button" data-ap-variant="next" aria-label="下一个方案">→</button><button class="ap-reset" type="button" data-ap-action="reset">重置状态</button>';
    syncRoute();
  }

  function setVariant(next) {
    current = next;
    var url = new URL(location.href);
    url.searchParams.set("prototype", "acceptance");
    url.searchParams.set("variant", current);
    history.replaceState(null, "", url);
    render();
  }

  function cycle(direction) {
    var index = variants.findIndex(function (item) { return item.id === current; });
    var next = (index + direction + variants.length) % variants.length;
    setVariant(variants[next].id);
  }

  document.addEventListener("click", function (event) {
    var variantButton = event.target.closest("[data-ap-variant]");
    if (variantButton) {
      cycle(variantButton.getAttribute("data-ap-variant") === "next" ? 1 : -1);
      return;
    }
    var button = event.target.closest("[data-ap-action]");
    if (!button) return;
    var action = button.getAttribute("data-ap-action");
    if (action === "accept-handoff") handoffDecision = "accepted";
    if (action === "accept-code") codeDecision = "accepted";
    if (action === "reset") {
      handoffDecision = "pending";
      codeDecision = "pending";
      wizardStep = 1;
    }
    if (action === "wizard-step") wizardStep = Number(button.getAttribute("data-step"));
    if (action === "wizard-prev") wizardStep = Math.max(1, wizardStep - 1);
    if (action === "wizard-next") wizardStep = Math.min(3, wizardStep + 1);
    if (action === "diff") {
      var diffTab = document.querySelector('[data-tab="diff"]');
      diffTab.click();
      document.querySelector(".tabs-card").scrollIntoView({ behavior: "smooth", block: "start" });
      return;
    }
    render();
  });

  document.addEventListener("keydown", function (event) {
    if (event.target.closest("input, textarea, select, [contenteditable]")) return;
    if (event.key === "ArrowLeft") cycle(-1);
    if (event.key === "ArrowRight") cycle(1);
  });

  render();
})();
