(function () {
  var params = new URLSearchParams(location.search);
  if (params.get("prototype") !== "intervention") return;

  var variants = [
    { id: "A", name: "就地接管" },
    { id: "B", name: "暂停工作台" },
    { id: "C", name: "人工处理栏" },
  ];
  var current = variants.some(function (item) { return item.id === params.get("variant"); }) ? params.get("variant") : "A";
  var runState = "waiting";
  var authState = "required";
  var diagnosticsOpen = true;
  var previewArtifact = "boss_run";
  var previewMode = "preview";
  var manualFile = "";
  var resumeTimer = null;
  var toastTimer = null;
  var lastFocus = null;

  var artifacts = {
    boss_run: {
      name: "tools/boss_run_01.log",
      kind: "log",
      ext: "LOG",
      size: "18.2 KB",
      updated: "11:42:09",
      note: "模型运行日志 · 保留原始报错",
      content: "11:37:01 启动 Agent CLI · adapter=deepseek\n11:38:12 HTTP joblist · status=200 · items=24 · duration=8.4s\n11:38:21 artifact.write · tools/joblist_partial.csv · rows=24\n11:39:06 job_detail batch · completed=8/24 · tokens=12480\n11:40:44 job_detail · code=38 · message=请登录后使用\n11:41:22 retry · code=38 · login_required\n11:41:56 job_detail · code=35 · message=IP异常\n11:42:09 platform.intervention · automatic_retry=paused · checkpoint=job_009\n11:42:09 platform.artifacts · preserved=4",
    },
    sweep: {
      name: "tools/run_sweep.log",
      kind: "log",
      ext: "LOG",
      size: "8.6 KB",
      updated: "11:41:56",
      note: "模型自报 · 未经平台复跑",
      content: "[model-report] code 37 → stoken / JS 闸 → code 38 请登录后使用\n[model-report] login shell page returned for job_detail\n[model-report] code 35 IP异常\n[platform] 以上错误链来自模型自报，未由平台复跑。\n[platform] 已停止自动重试；不会把绕过安全校验作为修复动作。",
    },
    csv: {
      name: "tools/joblist_partial.csv",
      kind: "csv",
      ext: "CSV",
      size: "12.4 KB",
      updated: "11:38:21",
      note: "24 条职位列表 · 文件已保留",
      content: "job_id,title,company,city,salary,status\n1001,Java 后端工程师,星河科技,杭州,25-40K,待读取正文\n1002,高级前端工程师,青禾网络,上海,30-45K,待读取正文\n1003,数据平台工程师,北辰数据,北京,35-50K,待读取正文\n1004,Go 开发工程师,山雾互联,深圳,28-42K,待读取正文\n1005,SRE 工程师,白榆云,远程,30-48K,待读取正文",
      rows: [
        ["1001", "Java 后端工程师", "星河科技", "杭州", "25-40K"],
        ["1002", "高级前端工程师", "青禾网络", "上海", "30-45K"],
        ["1003", "数据平台工程师", "北辰数据", "北京", "35-50K"],
        ["1004", "Go 开发工程师", "山雾互联", "深圳", "28-42K"],
        ["1005", "SRE 工程师", "白榆云", "远程", "30-48K"],
      ],
    },
    json: {
      name: "tools/jd_candidates.json",
      kind: "json",
      ext: "JSON",
      size: "21.7 KB",
      updated: "11:39:06",
      note: "8 份已读 JD · 结构化中间产物",
      content: JSON.stringify({
        checkpoint: "job_009",
        completed: 8,
        total: 24,
        candidates: [
          { job_id: "1001", title: "Java 后端工程师", skills: ["Java", "MySQL", "微服务"], jd_saved: true },
          { job_id: "1002", title: "高级前端工程师", skills: ["TypeScript", "React"], jd_saved: true },
          { job_id: "1003", title: "数据平台工程师", skills: ["Flink", "Kafka", "Java"], jd_saved: true },
        ],
      }, null, 2),
    },
  };

  document.body.classList.add("intervention-prototype-mode", "ip-variant-" + current);
  var host = document.createElement("div");
  host.id = "intervention-prototype";
  host.className = "intervention-prototype";
  document.querySelector(".turn-brief").insertAdjacentElement("afterend", host);

  var switcher = document.createElement("nav");
  switcher.className = "ip-switcher";
  switcher.setAttribute("aria-label", "人工介入原型方案");
  document.body.appendChild(switcher);

  var scrim = document.createElement("div");
  scrim.className = "ip-scrim";
  scrim.hidden = true;
  scrim.setAttribute("data-ip-action", "close-overlay");
  document.body.appendChild(scrim);

  var drawer = document.createElement("aside");
  drawer.className = "ip-preview-drawer";
  drawer.hidden = true;
  drawer.setAttribute("role", "dialog");
  drawer.setAttribute("aria-modal", "true");
  drawer.setAttribute("aria-labelledby", "ip-drawer-title");
  document.body.appendChild(drawer);

  var authModal = document.createElement("section");
  authModal.className = "ip-auth-modal";
  authModal.hidden = true;
  authModal.setAttribute("role", "dialog");
  authModal.setAttribute("aria-modal", "true");
  authModal.setAttribute("aria-labelledby", "ip-auth-title");
  document.body.appendChild(authModal);

  var toast = document.createElement("div");
  toast.className = "ip-toast";
  toast.hidden = true;
  toast.setAttribute("role", "status");
  document.body.appendChild(toast);

  function esc(value) {
    return String(value).replace(/[&<>"']/g, function (char) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[char];
    });
  }

  function icon(name) {
    var paths = {
      pause: '<path d="M8 5v14M16 5v14"/>',
      shield: '<path d="M12 3 5 6v5c0 4.6 2.9 8.1 7 10 4.1-1.9 7-5.4 7-10V6l-7-3Z"/><path d="m9 12 2 2 4-4"/>',
      checkpoint: '<path d="M20 13a8 8 0 1 1-2.3-5.7"/><path d="M20 4v6h-6"/><path d="m9 12 2 2 4-4"/>',
      check: '<path d="m5 12 4 4L19 6"/>',
    };
    return '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + (paths[name] || paths.checkpoint) + "</svg>";
  }

  function stateCopy() {
    if (runState === "resuming") return { issue: "正在断点续跑", run: "续跑中", auth: "授权已确认", tone: "running", title: "授权完成，正在接续执行", description: "连接器已返回授权结果。daemon 正在恢复第 9 条职位的读取，前面的 24 条列表和 8 份 JD 无需重做。" };
    if (runState === "running") return { issue: "运行中 · 已恢复", run: "后台运行中", auth: runState === "running" && authState === "not-needed" ? "人工文件已接收" : "授权有效", tone: "running", title: "已恢复执行，断点前的产物仍在", description: "已跳过完成的列表抓取和 8 份 JD，从第 9 条职位继续。你可以查看实时事件，也可以离开此页。" };
    if (runState === "manual") return { issue: "等待人工导入", run: "已暂停 · 等待文件", auth: "不再请求扫码", tone: "waiting", title: "改用人工导出继续", description: "不再请求 BOSS 直聘授权。上传你从官方渠道导出的 CSV 或 Excel，智能体会沿用现有产物继续整理。" };
    if (runState === "stopped") return { issue: "已终止", run: "已终止", auth: "未继续使用", tone: "stopped", title: "任务已终止，现场仍然保留", description: "不会继续请求接口。4 份产物、日志和断点记录仍可预览，便于排查或另建任务。" };
    return { issue: "等待你处理", run: "已暂停 · 等待你", auth: authState === "scanned" ? "已扫码 · 待确认" : authState === "waiting" ? "等待扫码" : "登录态失效", tone: "waiting", title: "BOSS 直聘需要重新登录", description: "这不是任务失败。自动重试已经暂停；完成官方授权后，从读取第 9 条 JD 的断点继续，已抓取内容不会丢失。" };
  }

  function syncBase() {
    var copy = stateCopy();
    document.querySelector(".issue-title").textContent = "采集 BOSS 直聘职位并整理 JD 正文";
    document.querySelector(".issue-header > .breadcrumbs").innerHTML = '<span>HP-142</span><span class="sep">·</span><span>来自模板「职位采集」v1</span>';
    document.getElementById("route-title").textContent = "执行路线";
    document.querySelector(".route-card .card-meta").textContent = "4 个阶段";
    document.querySelector(".turn-context > span:first-child").textContent = "阶段 3 / 共 4 个阶段";
    document.querySelector(".holder").innerHTML = '<span class="avatar sm agent">d</span>dhs <small>智能体 · 本机 · 在线</small>';
    document.querySelector(".holder-row > span:last-child").innerHTML = '已执行 <strong>14 分 26 秒</strong>';
    document.querySelector('[data-route="3"] .route-holder').innerHTML = '<span class="avatar sm agent">d</span>dhs <small>智能体</small>';
    document.querySelector(".issue-description").textContent = "抓取目标城市的职位列表，读取 JD 正文并整理技能要求。遇到登录或平台风控时先暂停，由人选择授权或其他合规来源。";
    document.querySelector(".issue-meta").innerHTML = '<span class="badge ' + (copy.tone === "running" ? "leaf" : copy.tone === "stopped" ? "danger" : "butter") + '" data-issue-status>' + copy.issue + '</span><span>陈默 创建</span><span class="sep">/</span><span>单棒任务</span><span class="sep">/</span><span>断点与产物已保留</span>';
    document.querySelector(".repo-strip").innerHTML = '<span><strong>BOSS 直聘</strong> · 官方连接器</span><span>授权范围：当前任务</span><span class="badge leaf">4 份产物已保留</span>';
    var titles = ["创建职位采集计划", "获取目标城市职位列表", "读取 JD 正文并提取要求", "整理岗位分析与交付"];
    document.querySelectorAll(".route-item").forEach(function (item, index) {
      item.querySelector(".route-title").textContent = titles[index];
      var badge = item.querySelector(".route-state .badge");
      var note = item.querySelector(".route-state span:last-child");
      if (index < 2) {
        item.className = "route-item done";
        badge.className = "badge leaf";
        badge.textContent = "已完成";
        note.textContent = index === 0 ? "计划已确认" : "24 条已保存";
      } else if (index === 2) {
        item.className = "route-item " + (runState === "stopped" ? "" : "active");
        badge.className = "badge " + (copy.tone === "running" ? "leaf" : copy.tone === "stopped" ? "danger" : "butter");
        badge.textContent = copy.issue;
        note.textContent = runState === "running" ? "9/24 · 正在继续" : "8/24 · 断点已保存";
      } else {
        item.className = "route-item";
        badge.className = "badge muted";
        badge.textContent = "未开始";
        note.textContent = "等待上一棒完成";
      }
    });
    document.querySelector('[data-field="turn-title"]').textContent = "读取职位详情并整理 JD 正文";
    document.querySelector(".turn-brief").textContent = "已抓取 24 条职位列表，读取第 9 条详情时登录态失效。平台暂停自动重试，已有文件和断点均已保留。";
    var turnBadge = document.querySelector("[data-turn-state]");
    turnBadge.className = "badge " + (copy.tone === "running" ? "leaf" : copy.tone === "stopped" ? "danger" : "butter");
    turnBadge.textContent = copy.issue;
    document.getElementById("turn-chips").innerHTML = '<span class="badge leaf">24 条列表</span><span class="badge">8 份 JD 已保存</span><span class="badge">断点 job_009</span>';
    document.querySelector('[data-field="run-label"]').className = "badge " + (copy.tone === "running" ? "leaf" : copy.tone === "stopped" ? "danger" : "butter");
    document.querySelector('[data-field="run-label"]').textContent = copy.issue;
    document.querySelector('[data-field="run-status"]').textContent = copy.run;
    document.querySelector('[data-field="run-duration"]').textContent = "14m 26s";
    document.querySelector('[data-field="run-sub"]').textContent = "run_boss_7f2a · checkpoint job_009";
    document.querySelector('[data-field="run-runtime"]').textContent = "本机 · 在线";
    document.querySelector('[data-field="run-sandbox"]').textContent = "宿主直接执行";
    document.querySelector('[data-field="run-lease"]').textContent = runState === "running" || runState === "resuming" ? "有效 · 自动续租" : "已挂起 · 不丢失";
    document.querySelector('[data-field="run-note"]').textContent = "已保留 4 份产物；续跑不会清空运行目录。";
    document.querySelector('[data-goto-tab="log"]').hidden = true;
  }

  function pauseSeal() {
    var copy = stateCopy();
    return '<div class="ip-pause-seal">' + icon(copy.tone === "running" ? "check" : "pause") + '<span>' + esc(copy.run) + '</span></div>';
  }

  function heading(variant, title, description) {
    var copy = stateCopy();
    return '<div class="ip-heading"><div><p class="ip-eyebrow">人工介入 · 方案 ' + variant + '</p><h2>' + esc(title || copy.title) + '</h2><p>' + esc(description || copy.description) + '</p></div>' + pauseSeal() + "</div>";
  }

  function liveState() {
    var copy = stateCopy();
    var progress = runState === "running" ? "24 条列表 · 9/24 JD" : "24 条列表 · 8/24 JD";
    var checkpoint = runState === "stopped" ? "已保留 · 未续跑" : runState === "resuming" || runState === "running" ? "已恢复 · job_009" : "已保存 · job_009";
    return '<div class="ip-live-state" aria-live="polite" aria-label="当前完整运行状态">' +
      '<div class="ip-live-item"><span>当前回合</span><strong><i class="ip-state-dot ' + (copy.tone === "running" ? "running" : copy.tone === "stopped" ? "stopped" : "") + '"></i>' + esc(copy.run) + '</strong></div>' +
      '<div class="ip-live-item"><span>授权 / 替代路径</span><strong>' + esc(copy.auth) + '</strong></div>' +
      '<div class="ip-live-item"><span>已完成进度</span><strong>' + progress + '</strong></div>' +
      '<div class="ip-live-item"><span>断点与文件</span><strong>' + checkpoint + ' · 4 份保留</strong></div>' +
      '</div>';
  }

  function checkpoint() {
    return '<section class="ip-panel"><div class="ip-panel-title"><h3>保留的执行现场</h3><span>daemon 确认</span></div><div class="ip-checkpoint"><div class="ip-checkpoint-head">' + icon("checkpoint") + '<span>续跑位置：第 9 条职位详情</span></div><p>职位列表已完成，前 8 份 JD 已写入文件。恢复时注入断点和已有文件清单，不重新抓取列表，也不清空目录。</p><div class="ip-checkpoint-path">joblist 24/24 <span>→</span> job_detail 8/24 <span>→</span> <strong>resume job_009</strong></div></div></section>';
  }

  function diagnostics() {
    return '<section class="ip-diagnostics"><button class="ip-diagnostic-toggle" type="button" data-ip-action="diagnostics" aria-expanded="' + String(diagnosticsOpen) + '"><span>为什么暂停？查看诊断与原始错误链</span><span>' + (diagnosticsOpen ? "收起 −" : "展开 +") + '</span></button>' + (diagnosticsOpen ? '<div class="ip-diagnostic-body"><div class="ip-error-chain"><strong>模型报告的抓取错误</strong><span>以下内容来自模型自报，平台只记录并暂停，没有复跑或背书。</span><code>code 37 → stoken / JS 闸 → code 38「请登录后使用」<br>job_detail HTML 返回登录壳页 → code 35「IP异常」</code></div><div class="ip-risk-note"><strong>二维码只解决登录，不解决 IP 风控。</strong> code 35 出现时应停止重试并检查官方平台限制；可改用人工导出或其他合规数据源。不要把绕过 stoken、JS 闸或风控当成产品修复动作。</div></div>' : "") + "</section>";
  }

  function authCard() {
    var copy = stateCopy();
    if (runState === "stopped") {
      return '<aside class="ip-panel ip-auth-card"><div class="ip-connector"><span class="ip-connector-mark">BOSS</span><div><strong>执行已终止</strong><span>产物与日志仍可查看</span></div></div><h3>不会继续请求接口</h3><p>本原型不会真的终止任务。重置后可重新体验授权和续跑流程。</p><div class="ip-actions"><button class="btn btn-secondary" type="button" data-ip-action="reset">重新开始演示</button></div></aside>';
    }
    if (runState === "manual") {
      return '<aside class="ip-panel ip-auth-card"><div class="ip-connector"><span class="ip-connector-mark">FILE</span><div><strong>人工导出</strong><span>合规替代路径</span></div><span class="badge butter">等待文件</span></div><h3>上传官方导出文件</h3><p>文件只用于当前任务；导入后仍从清洗和整理步骤继续，不覆盖之前的产物。</p><div class="ip-manual-box"><label for="ip-manual-input">选择 CSV 或 Excel 文件（原型只记录文件名）</label><input id="ip-manual-input" type="file" accept=".csv,.xlsx,.xls" data-ip-file /><div class="ip-manual-file">' + (manualFile ? esc(manualFile) : "尚未选择文件") + '</div></div><div class="ip-actions"><button class="btn btn-primary" type="button" data-ip-action="resume-manual" ' + (manualFile ? "" : "disabled") + '>使用文件并断点续跑</button></div><div class="ip-secondary-actions"><button class="ip-text-button" type="button" data-ip-action="back-auth">返回扫码授权</button><button class="ip-text-button danger" type="button" data-ip-action="stop">终止任务</button></div></aside>';
    }
    if (runState === "resuming" || runState === "running") {
      return '<aside class="ip-panel ip-auth-card success"><div class="ip-connector"><span class="ip-connector-mark">BOSS</span><div><strong>BOSS 直聘 · 官方连接器</strong><span>凭据不进入模型上下文</span></div><span class="badge leaf">已授权</span></div><h3>' + (runState === "resuming" ? "正在恢复执行" : "授权有效，后台继续运行") + '</h3><p>' + (runState === "resuming" ? "正在加载 job_009 断点和已有产物，不会从头抓取。" : "第 9 条职位已开始处理，新的事件会持续写入运行日志。") + '</p><div class="ip-auth-resume">断点：job_009<br>保留：24 条职位列表、8 份 JD、4 个文件</div><div class="ip-actions"><button class="btn ' + (runState === "running" ? "btn-secondary" : "btn-primary") + '" type="button" data-ip-action="show-logs" ' + (runState === "resuming" ? "disabled" : "") + '>' + (runState === "resuming" ? "正在断点续跑…" : "查看实时事件") + '</button></div><div class="ip-security-note">' + icon("shield") + '<span>授权只证明登录已恢复；如果再次出现 code 35，仍会暂停等待处理。</span></div></aside>';
    }
    return '<aside class="ip-panel ip-auth-card"><div class="ip-connector"><span class="ip-connector-mark">BOSS</span><div><strong>BOSS 直聘 · 官方连接器</strong><span>仅用于当前任务</span></div><span class="badge butter">需授权</span></div><h3>扫码恢复登录态</h3><p>通过官方连接器展示二维码，你扫码并在手机确认后，平台再通知智能体续跑。模型不会接触账号密码。</p><div class="ip-auth-resume">授权后：从第 9 条 JD 继续，不重新抓取列表。</div><div class="ip-actions"><button class="btn btn-primary" type="button" data-ip-action="open-auth">' + (authState === "scanned" ? "继续确认授权" : authState === "waiting" ? "继续扫码授权" : "扫码授权并继续") + '</button></div><div class="ip-secondary-actions"><button class="ip-text-button" type="button" data-ip-action="diagnostics">查看诊断</button><button class="ip-text-button" type="button" data-ip-action="manual">改用人工导出</button><button class="ip-text-button danger" type="button" data-ip-action="stop">终止任务</button></div><div class="ip-security-note">' + icon("shield") + '<span>真实实现应把凭据保存在连接器中，不写入日志、交接包或模型提示词。</span></div></aside>';
  }

  function progress() {
    var copy = stateCopy();
    var detailMeta = runState === "running" ? "9/24 · 已恢复读取" : runState === "resuming" ? "正在恢复 job_009" : runState === "stopped" ? "8/24 · 已终止" : "8/24 · 在第 9 条暂停";
    var detailClass = runState === "running" || runState === "resuming" ? "active" : runState === "stopped" ? "" : "paused";
    var steps = [
      { name: "职位列表", meta: "24 条 · 已保存", cls: "done", mark: "✓" },
      { name: "读取 JD 正文", meta: detailMeta, cls: detailClass, mark: runState === "stopped" ? "2" : runState === "running" || runState === "resuming" ? "↻" : "Ⅱ" },
      { name: "清洗与去重", meta: "等待 JD 读取完成", cls: "", mark: "3" },
      { name: "整理与交付", meta: "尚未开始", cls: "", mark: "4" },
    ];
    return '<section class="ip-panel ip-progress-panel"><div class="ip-panel-title"><h3>从断点继续，而不是从头再来</h3><span>' + esc(copy.issue) + '</span></div><div class="ip-progress">' + steps.map(function (step) {
      return '<div class="ip-progress-step ' + step.cls + '"><span class="ip-progress-index">' + step.mark + '</span><strong>' + step.name + '</strong><span>' + step.meta + '</span></div>';
    }).join("") + "</div></section>";
  }

  function artifactList() {
    return '<section class="ip-panel ip-artifacts-panel"><div class="ip-panel-title"><h3>已保留的产物与日志</h3><span>4 个文件 · 点击即可预览</span></div><div class="ip-artifact-list">' + Object.keys(artifacts).map(function (key) {
      var file = artifacts[key];
      return '<div class="ip-artifact"><span class="ip-file-mark">' + file.ext + '</span><div class="ip-artifact-copy"><strong>' + file.name + '</strong><span>' + file.note + ' · ' + file.size + '</span></div><button class="ip-preview-button" type="button" data-ip-action="preview" data-artifact="' + key + '" aria-label="预览 ' + file.name + '">预览</button></div>';
    }).join("") + '</div><p class="ip-preview-note">产物存在不等于内容正确；原始日志和模型自报会明确标记来源。</p></section>';
  }

  function logList() {
    var events = [
      ["11:37:01", "ok", "启动 Agent CLI", "DeepSeek · 本机运行时 · 宿主直接执行", "平台"],
      ["11:38:12", "ok", "获取职位列表", "HTTP joblist · 24 条 · 8.4s · 已写入 CSV", "模型自报"],
      ["11:39:06", "ok", "读取 JD 正文", "完成 8/24 · 12,480 tokens · 2m 14s", "模型自报"],
      ["11:41:22", "warn", "登录态检查失败", "code 38「请登录后使用」· 停止无意义重试", "模型自报"],
      ["11:42:09", "warn", "暂停并保存断点", "checkpoint=job_009 · 保留 4 份产物 · 等待人工介入", "平台"],
    ];
    if (runState === "resuming" || runState === "running") {
      events.push(["11:43:18", "ok", "官方连接器授权成功", "凭据未进入模型上下文 · 准备恢复执行", "平台"]);
      events.push(["11:43:20", "ok", "从 job_009 断点续跑", runState === "running" ? "第 9 条 JD 已开始读取 · 已完成产物未重跑" : "正在恢复运行目录和上下文", "平台"]);
    }
    if (runState === "stopped") events.push(["11:44:02", "warn", "用户终止任务", "不再发起接口请求；文件与日志继续保留", "平台"]);
    return '<section class="ip-panel ip-live-log"><div class="ip-panel-title"><h3>' + (runState === "running" ? "实时运行事件" : "执行时间线") + '</h3><span>工具 · 结果 · 耗时 · 来源</span></div><div class="ip-log-list">' + events.map(function (event) {
      return '<div class="ip-log-event"><time class="ip-log-time">' + event[0] + '</time><i class="ip-log-marker ' + event[1] + '"></i><div class="ip-log-copy"><strong>' + event[2] + '</strong><span>' + event[3] + '</span></div><span class="ip-log-source">' + event[4] + '</span></div>';
    }).join("") + "</div></section>";
  }

  function renderInline() {
    return '<section class="ip-shell ip-inline">' + heading("A") + liveState() + '<div class="ip-a-grid"><div>' + checkpoint() + diagnostics() + '</div>' + authCard() + '</div>' + progress() + artifactList() + logList() + '</section>';
  }

  function renderWorkbench() {
    return '<section class="ip-shell ip-workbench"><div class="ip-workbench-heading"><div class="ip-heading"><div><p class="ip-eyebrow">暂停工作台 · 方案 B</p><h2>' + esc(stateCopy().title) + '</h2><p>把注意力集中在“为什么停、如何恢复、从哪里继续”。任务证据在左，唯一需要人做的决定在右。</p></div><div class="ip-stage-strip"><span>第 3 步 / 共 4 步</span><strong>读取 JD 正文</strong><span>·</span><span>已暂停 02:18</span></div></div></div>' + liveState() + '<div class="ip-b-grid"><div class="ip-b-main"><section class="ip-b-intro"><span>RESUME POINT · job_009</span><h3>24 条职位已拿到，8 份正文已保存。</h3><p>这次授权只为继续第 9–24 条 JD 的读取。已完成的抓取、运行目录和历史日志都会原样保留。</p><div class="ip-b-stats"><div><strong>24 / 24</strong><span>职位列表</span></div><div><strong>8 / 24</strong><span>JD 正文</span></div><div><strong>4 份</strong><span>产物保留</span></div></div></section>' + diagnostics() + logList() + '</div><div class="ip-b-side">' + authCard() + '</div></div>' + progress() + artifactList() + '</section>';
  }

  function renderTriage() {
    var mobileAction = runState === "running" || runState === "resuming" ? '<button class="btn btn-secondary" type="button" data-ip-action="show-logs">查看事件</button>' : runState === "stopped" ? '<button class="btn btn-secondary" type="button" data-ip-action="reset">重置</button>' : runState === "manual" ? '<span>请在上方选择文件</span>' : '<button class="btn btn-primary" type="button" data-ip-action="open-auth">去授权</button>';
    return '<section class="ip-shell ip-triage"><div class="ip-triage-head"><div><p class="ip-eyebrow">人工处理台 · 方案 C</p><h2>先处理阻塞，再查看完整证据</h2></div><span class="ip-ticket-id">INTERVENTION / HP-142 / 001</span>' + pauseSeal() + '</div><div class="ip-c-grid"><div class="ip-c-evidence">' + logList() + diagnostics() + artifactList() + '</div><aside class="ip-c-rail"><div class="ip-c-rail-inner">' + authCard() + liveState() + checkpoint() + '</div></aside></div><div class="ip-c-mobilebar"><div><strong>' + esc(stateCopy().run) + '</strong><span>断点 job_009 · 4 份产物已保留</span></div>' + mobileAction + '</div></section>';
  }

  function renderSwitcher() {
    var item = variants.find(function (entry) { return entry.id === current; });
    switcher.innerHTML = '<button type="button" data-ip-variant="prev" aria-label="上一个方案">←</button><span class="ip-switcher-label"><small>人工介入原型</small><strong>' + item.id + ' · ' + item.name + '</strong></span><button type="button" data-ip-variant="next" aria-label="下一个方案">→</button><button class="ip-reset" type="button" data-ip-action="reset">重置演示</button>';
  }

  function qrGraphic() {
    var cells = "";
    function inFinder(x, y) {
      return (x < 8 && y < 8) || (x > 20 && y < 8) || (x < 8 && y > 20);
    }
    for (var y = 0; y < 29; y += 1) {
      for (var x = 0; x < 29; x += 1) {
        if (!inFinder(x, y) && (x * 17 + y * 31 + x * y * 7) % 11 < 5) {
          cells += '<rect x="' + (9 + x * 8) + '" y="' + (9 + y * 8) + '" width="8" height="8" rx="0.6"/>';
        }
      }
    }
    function finder(x, y) {
      return '<g transform="translate(' + (9 + x * 8) + ' ' + (9 + y * 8) + ')"><rect width="56" height="56" rx="3"/><rect x="8" y="8" width="40" height="40" rx="2" fill="#fff"/><rect x="16" y="16" width="24" height="24" rx="1"/></g>';
    }
    return '<svg viewBox="0 0 250 250" role="img" aria-label="不可扫描的二维码演示图形"><rect width="250" height="250" fill="#fff"/><g fill="#172b33">' + cells + finder(0, 0) + finder(22, 0) + finder(0, 22) + '</g></svg>';
  }

  function renderAuth() {
    var scanned = authState === "scanned";
    authModal.innerHTML = '<div class="ip-auth-modal-head"><div><p class="ip-eyebrow">官方连接器 · 交互演示</p><h2 id="ip-auth-title">' + (scanned ? "已检测到扫码" : "使用 BOSS 直聘 App 扫码") + '</h2><p>' + (scanned ? "请在手机上确认登录。演示环境没有请求真实账号，也不会建立真实授权。" : "真实实现中，这里应由官方连接器生成一次性二维码；当前图形仅为交互占位，不可扫描。") + '</p></div><button class="ip-close-button" type="button" data-ip-action="close-overlay" aria-label="关闭授权弹窗">×</button></div>' +
      (scanned ? '<div class="ip-scanned-mark">' + icon("check") + '</div>' : '<div class="ip-qr-wrap">' + qrGraphic() + '<span class="ip-qr-label">演示图形 · 不可扫描 · 不含账号信息</span></div>') +
      '<div class="ip-auth-steps"><span class="ip-auth-step done">1 · 打开二维码</span><span class="ip-auth-step ' + (scanned ? "done" : "active") + '">2 · 手机扫码</span><span class="ip-auth-step ' + (scanned ? "active" : "") + '">3 · 确认并续跑</span></div>' +
      '<div class="ip-modal-actions">' + (scanned ? '<button class="btn btn-primary" type="button" data-ip-action="authorize">模拟授权成功并断点续跑</button>' : '<button class="btn btn-primary" type="button" data-ip-action="scan">模拟已扫码</button>') + '<button class="btn btn-secondary" type="button" data-ip-action="close-overlay">稍后再处理，保持暂停</button></div>' +
      '<p class="ip-modal-foot">关闭弹窗不会取消任务或清空产物。真实授权成功后，平台只把“授权有效”的结果告知模型，不传递账号凭据。</p>';
  }

  function renderPreview() {
    var file = artifacts[previewArtifact];
    drawer.innerHTML = '<div class="ip-drawer-head"><div class="ip-drawer-title"><span>运行产物 · 安全预览</span><h2 id="ip-drawer-title"></h2></div><button class="ip-close-button" type="button" data-ip-action="close-overlay" aria-label="关闭附件预览">×</button></div><div class="ip-drawer-meta"><span>' + file.size + '</span><span>更新于 ' + file.updated + '</span><span>' + file.note + '</span></div><div class="ip-drawer-toolbar"><button class="ip-view-tab" type="button" data-ip-action="preview-mode" data-mode="preview" aria-selected="' + String(previewMode === "preview") + '">预览</button><button class="ip-view-tab" type="button" data-ip-action="preview-mode" data-mode="raw" aria-selected="' + String(previewMode === "raw") + '">原始内容</button><button class="btn btn-sm btn-secondary" type="button" data-ip-action="download">下载文件</button></div><div class="ip-drawer-content" id="ip-drawer-content"></div>';
    drawer.querySelector("#ip-drawer-title").textContent = file.name;
    var content = drawer.querySelector("#ip-drawer-content");
    if (previewMode === "raw") {
      var raw = document.createElement("pre");
      raw.className = "ip-preview-raw";
      raw.textContent = file.content;
      content.appendChild(raw);
      return;
    }
    if (file.kind === "csv") {
      var headers = ["ID", "职位", "公司", "城市", "薪资"];
      var tableHtml = '<div class="ip-preview-table-wrap"><table class="ip-preview-table"><thead><tr>' + headers.map(function (header) { return '<th scope="col">' + header + '</th>'; }).join("") + '</tr></thead><tbody>' + file.rows.map(function (row) {
        return '<tr>' + row.map(function (cell) { return '<td>' + esc(cell) + '</td>'; }).join("") + '</tr>';
      }).join("") + '</tbody></table></div><p class="ip-preview-note">预览显示前 5 条；完整文件共 24 条。可切换“原始内容”或下载后查看。</p>';
      content.innerHTML = tableHtml;
      return;
    }
    if (file.kind === "log") {
      content.innerHTML = '<div>' + file.content.split("\n").map(function (line) {
        var match = line.match(/^(\d{2}:\d{2}:\d{2})\s(.*)$/);
        return '<div class="ip-preview-log-row"><time>' + esc(match ? match[1] : "—") + '</time><code>' + esc(match ? match[2] : line) + '</code></div>';
      }).join("") + '</div><p class="ip-preview-note">长日志默认在独立抽屉中预览，不再把整段文本塞进交付摘要。</p>';
      return;
    }
    var pre = document.createElement("pre");
    pre.className = "ip-preview-raw";
    pre.textContent = file.content;
    content.appendChild(pre);
  }

  function render() {
    document.body.classList.remove("ip-variant-A", "ip-variant-B", "ip-variant-C");
    document.body.classList.add("ip-variant-" + current);
    if (current === "B") host.innerHTML = renderWorkbench();
    else if (current === "C") host.innerHTML = renderTriage();
    else host.innerHTML = renderInline();
    document.querySelectorAll("body > .ip-c-mobilebar").forEach(function (bar) { bar.remove(); });
    var mobileBar = host.querySelector(".ip-c-mobilebar");
    if (mobileBar) document.body.appendChild(mobileBar);
    renderSwitcher();
    renderAuth();
    syncBase();
  }

  function showToast(message) {
    window.clearTimeout(toastTimer);
    toast.textContent = message;
    toast.hidden = false;
    toastTimer = window.setTimeout(function () { toast.hidden = true; }, 3200);
  }

  function openOverlay(target) {
    lastFocus = document.activeElement;
    scrim.hidden = false;
    drawer.hidden = target !== "drawer";
    authModal.hidden = target !== "auth";
    document.body.classList.add("ip-overlay-open");
    var focusTarget = target === "drawer" ? drawer.querySelector(".ip-close-button") : authModal.querySelector(".ip-close-button");
    if (focusTarget) focusTarget.focus();
  }

  function closeOverlays() {
    scrim.hidden = true;
    drawer.hidden = true;
    authModal.hidden = true;
    document.body.classList.remove("ip-overlay-open");
    if (lastFocus && lastFocus.isConnected) lastFocus.focus();
  }

  function beginResume(source) {
    window.clearTimeout(resumeTimer);
    authState = source === "manual" ? "not-needed" : "authorized";
    runState = "resuming";
    closeOverlays();
    render();
    showToast(source === "manual" ? "文件已加入当前任务，正在恢复断点。" : "授权已确认，正在从 job_009 恢复执行。");
    resumeTimer = window.setTimeout(function () {
      if (runState !== "resuming") return;
      runState = "running";
      render();
      showToast("已恢复运行：保留 24 条列表与 8 份 JD，从第 9 条继续。");
    }, 1600);
  }

  function setVariant(next) {
    current = next;
    var url = new URL(location.href);
    url.searchParams.set("prototype", "intervention");
    url.searchParams.set("variant", current);
    url.searchParams.set("state", "running");
    history.replaceState(null, "", url);
    closeOverlays();
    render();
  }

  function cycle(direction) {
    var index = variants.findIndex(function (item) { return item.id === current; });
    setVariant(variants[(index + direction + variants.length) % variants.length].id);
  }

  function reset() {
    window.clearTimeout(resumeTimer);
    runState = "waiting";
    authState = "required";
    diagnosticsOpen = true;
    manualFile = "";
    closeOverlays();
    render();
    showToast("演示已重置到“等待人工介入”。");
  }

  document.addEventListener("click", function (event) {
    var variantButton = event.target.closest("[data-ip-variant]");
    if (variantButton) {
      cycle(variantButton.getAttribute("data-ip-variant") === "next" ? 1 : -1);
      return;
    }
    var button = event.target.closest("[data-ip-action]");
    if (!button) return;
    var action = button.getAttribute("data-ip-action");
    if (action === "close-overlay") closeOverlays();
    if (action === "reset") reset();
    if (action === "open-auth") {
      if (authState === "required") authState = "waiting";
      render();
      openOverlay("auth");
    }
    if (action === "scan") {
      authState = "scanned";
      render();
      var authorize = authModal.querySelector('[data-ip-action="authorize"]');
      if (authorize) authorize.focus();
    }
    if (action === "authorize") beginResume("auth");
    if (action === "diagnostics") {
      diagnosticsOpen = !diagnosticsOpen;
      render();
    }
    if (action === "show-logs") {
      diagnosticsOpen = true;
      render();
      var logs = host.querySelector(".ip-live-log");
      if (logs) logs.scrollIntoView({ behavior: "smooth", block: "center" });
    }
    if (action === "manual") {
      runState = "manual";
      closeOverlays();
      render();
    }
    if (action === "back-auth") {
      runState = "waiting";
      authState = "required";
      manualFile = "";
      render();
    }
    if (action === "resume-manual" && manualFile) beginResume("manual");
    if (action === "stop") {
      window.clearTimeout(resumeTimer);
      runState = "stopped";
      closeOverlays();
      render();
      showToast("任务已终止（演示）；产物与日志仍保留。");
    }
    if (action === "preview") {
      previewArtifact = button.getAttribute("data-artifact");
      previewMode = "preview";
      renderPreview();
      openOverlay("drawer");
    }
    if (action === "preview-mode") {
      previewMode = button.getAttribute("data-mode");
      renderPreview();
      var tab = drawer.querySelector('[data-mode="' + previewMode + '"]');
      if (tab) tab.focus();
    }
    if (action === "download") {
      var file = artifacts[previewArtifact];
      var blob = new Blob([file.content], { type: "text/plain;charset=utf-8" });
      var url = URL.createObjectURL(blob);
      var link = document.createElement("a");
      link.href = url;
      link.download = file.name.split("/").pop();
      link.click();
      window.setTimeout(function () { URL.revokeObjectURL(url); }, 1000);
      showToast("已生成演示文件下载。");
    }
  });

  document.addEventListener("change", function (event) {
    if (!event.target.matches("[data-ip-file]")) return;
    manualFile = event.target.files && event.target.files[0] ? event.target.files[0].name : "";
    render();
    var input = host.querySelector("[data-ip-file]");
    if (input) input.focus();
  });

  document.addEventListener("keydown", function (event) {
    if (event.key === "Escape" && !scrim.hidden) {
      closeOverlays();
      return;
    }
    if (!scrim.hidden || event.target.closest("input, textarea, select, [contenteditable]")) return;
    if (event.key === "ArrowLeft") cycle(-1);
    if (event.key === "ArrowRight") cycle(1);
  });

  render();
})();
