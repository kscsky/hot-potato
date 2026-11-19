// 成功待审核状态的「运行目录交付文件预览」原型：?prototype=deliverables&state=review
(function () {
  var params = new URLSearchParams(location.search);
  if (params.get("prototype") !== "deliverables") return;

  document.body.classList.add("deliverables-prototype-mode");

  var files = {
    midi: {
      path: "out/the_fact_you_left.mid",
      name: "the_fact_you_left.mid",
      kind: "binary",
      ext: "MID",
      size: "3.7 KB",
      bytes: "3,739 字节",
      updated: "11:36:52",
      sha: "sha256 8c1f…92d0",
      note: "标准 MIDI · 3 轨 · 5 marker · 实际时长约 3 分 34 秒",
      previewable: false,
    },
    score: {
      path: "out/score.json",
      name: "score.json",
      kind: "json",
      ext: "JSON",
      size: "18.6 KB",
      updated: "11:36:44",
      sha: "sha256 4ab0…17e2",
      note: "compose.py 输出的中间乐谱数据",
      previewable: true,
      content: JSON.stringify(
        {
          title: "你离开的事实",
          key: "D minor",
          meter: "4/4",
          bpm: [{ bar: 0, value: 68 }, { bar: 48, value: 66 }, { bar: 54, value: 62 }],
          program: 0,
          tracks: [
            { name: "右手", channel: 0, notes: 412 },
            { name: "左手", channel: 1, notes: 388 },
            { name: "内声部", channel: 2, notes: 156 },
          ],
          sections: [
            { id: "P0", name: "前奏", bars: "0–7" },
            { id: "P1", name: "主歌", bars: "8–23" },
            { id: "P2", name: "副歌", bars: "24–35" },
            { id: "P2'", name: "变奏副歌", bars: "36–47" },
            { id: "P3", name: "尾声", bars: "48–59" },
          ],
        },
        null,
        2
      ),
    },
    notes: {
      path: "docs/作曲说明.md",
      name: "作曲说明.md",
      kind: "markdown",
      ext: "MD",
      size: "4.2 KB",
      updated: "11:36:50",
      sha: "sha256 77c1…0a4f",
      note: "给人看的创作说明 · 与交接包口径一致",
      previewable: true,
      content: [
        "# 你离开的事实 · 作曲说明",
        "",
        "## 语义切口",
        "",
        "「事实既成、不可逆」。核心动机 **A4–F4–E4–D4** 全下行，全曲从 4 音剥蚀到单音 D。",
        "",
        "## 曲式",
        "",
        "- P0 前奏 b0–7：大留白，右手仅露半个动机",
        "- P1 主歌 b8–23：哀降低音线 D–C–B♭–A",
        "- P2 副歌 b24–35：b29 全曲高点 F5，当小节内立即回落",
        "- P3 尾声 b48–59：两步渐慢 66/62，安静落回 Dm(add9)",
        "",
        "## 已知限制",
        "",
        "> 本环境无法试听；纯 .mid 无踏板与 rubato，最终听感以真实钢琴为准。",
      ].join("\n"),
    },
    log: {
      path: "piano/verify_midi.log",
      name: "verify_midi.log",
      kind: "log",
      ext: "LOG",
      size: "2.1 KB",
      updated: "11:36:52",
      sha: "sha256 c053…8b11",
      note: "独立解析自检输出 · 模型自报，未经平台复跑",
      previewable: true,
      content: [
        "11:36:51 parse header · format=1 · tracks=3 · division=480",
        "11:36:51 parse track 右手 · 412 notes · ok",
        "11:36:51 parse track 左手 · 388 notes · ok",
        "11:36:51 parse track 内声部 · 156 notes · ok",
        "11:36:52 markers · 5 个段落标记齐全（P0/P1/P2/P2'/P3）",
        "11:36:52 tempo map · 3 个速度点（68/66/62 BPM）",
        "11:36:52 stuck-note scan · 无卡键 · 无孤儿 note-off",
        "11:36:52 duration · 214.5s ≈ 3'34\" · 在 2.5–3.5 分钟目标内",
        "11:36:52 result · PASS · 3,739 bytes",
      ].join("\n"),
    },
  };

  var order = ["midi", "score", "notes", "log"];
  var previewFile = "score";
  var previewMode = "preview";
  var archived = false;
  var toastTimer = null;
  var lastFocus = null;

  function esc(value) {
    return String(value).replace(/[&<>"']/g, function (char) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[char];
    });
  }

  // ---- 交接包内的交付文件区域 ----
  var handoff = document.getElementById("handoff");
  if (!handoff) return;
  var section = document.createElement("div");
  section.className = "handoff-section dp-section";
  var summarySection = handoff.querySelector(".handoff-section");
  summarySection.insertAdjacentElement("afterend", section);

  function renderSection() {
    section.innerHTML =
      '<div class="dp-head"><div class="dp-head-title"><p class="handoff-label">交付文件</p>' +
      '<span class="dp-count">' + order.length + ' 个</span>' +
      '<span class="badge butter">运行目录发现 · 未归档</span></div>' +
      '<button class="btn btn-sm btn-secondary" type="button" data-dp-action="archive-all">批准后归档为产物</button></div>' +
      '<p class="dp-boundary">daemon 上报相对路径与元数据，不展示宿主机绝对路径 · 文本预览限 256 KB，二进制仅下载</p>' +
      '<div class="dp-list">' +
      order
        .map(function (key) {
          var file = files[key];
          return (
            '<div class="dp-row"><span class="dp-file-mark ' + file.kind + '">' + file.ext + "</span>" +
            '<div class="dp-row-main"><strong>' + esc(file.path) + "</strong>" +
            "<span>" + esc(file.note) + " · " + file.size + " · " + file.sha + "</span></div>" +
            (file.previewable
              ? '<button class="dp-preview-button" type="button" data-dp-action="preview" data-file="' + key + '">预览</button>'
              : '<button class="dp-preview-button" type="button" data-dp-action="preview" data-file="' + key + '">查看</button>') +
            '<button class="dp-dl-button" type="button" data-dp-action="download" data-file="' + key + '" aria-label="下载 ' + esc(file.name) + '">↓</button></div>'
          );
        })
        .join("") +
      "</div>" +
      (archived
        ? '<p class="dp-archived-note">已加入归档清单（演示）：点「批准并交给陈默」后，这 4 个文件会成为 run_artifacts，出现在右侧「产物」里。</p>'
        : "");
  }

  // ---- 预览抽屉 ----
  var scrim = document.createElement("div");
  scrim.className = "dp-scrim";
  scrim.hidden = true;
  scrim.setAttribute("data-dp-action", "close");
  document.body.appendChild(scrim);

  var drawer = document.createElement("aside");
  drawer.className = "dp-drawer";
  drawer.hidden = true;
  drawer.setAttribute("role", "dialog");
  drawer.setAttribute("aria-modal", "true");
  drawer.setAttribute("aria-labelledby", "dp-drawer-title");
  document.body.appendChild(drawer);

  var toast = document.createElement("div");
  toast.className = "dp-toast";
  toast.hidden = true;
  toast.setAttribute("role", "status");
  document.body.appendChild(toast);

  function showToast(message) {
    window.clearTimeout(toastTimer);
    toast.textContent = message;
    toast.hidden = false;
    toastTimer = window.setTimeout(function () {
      toast.hidden = true;
    }, 3200);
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

  function renderPreviewBody(file) {
    if (!file.previewable) {
      return (
        '<div class="dp-binary-panel"><span class="dp-binary-mark">' + file.ext + "</span>" +
        "<h3>" + esc(file.name) + "</h3>" +
        '<dl class="dp-binary-meta"><div><dt>大小</dt><dd>' + file.bytes + "</dd></div>" +
        "<div><dt>哈希</dt><dd>" + file.sha + "</dd></div>" +
        "<div><dt>结构</dt><dd>3 轨 · 5 marker · 3 个 tempo 点</dd></div>" +
        "<div><dt>时长</dt><dd>约 3 分 34 秒（独立解析自检）</dd></div></dl>" +
        '<p class="dp-binary-note">当前不支持音频预览。可以下载后用本地播放器试听；自检日志见 verify_midi.log。</p></div>'
      );
    }
    if (previewMode === "raw") {
      return '<pre class="dp-preview-raw">' + esc(file.content) + "</pre>";
    }
    if (file.kind === "log") {
      return (
        "<div>" +
        file.content
          .split("\n")
          .map(function (line) {
            var match = line.match(/^(\d{2}:\d{2}:\d{2})\s(.*)$/);
            return '<div class="dp-log-row"><time>' + esc(match ? match[1] : "—") + "</time><code>" + esc(match ? match[2] : line) + "</code></div>";
          })
          .join("") +
        '</div><p class="dp-preview-note">日志视图按时间分行；「原始内容」保留未加工的完整文本。</p>'
      );
    }
    if (file.kind === "json") {
      return (
        '<div class="dp-json-strip"><span>5 个顶层键</span><span>3 轨 · 956 音符</span><span>5 个段落</span></div>' +
        '<pre class="dp-preview-raw pretty">' + esc(file.content) + "</pre>" +
        '<p class="dp-preview-note">预览已格式化；「原始内容」与运行目录中的字节完全一致。</p>'
      );
    }
    return '<div class="dp-markdown">' + renderMarkdown(file.content) + "</div>";
  }

  function renderDrawer() {
    var file = files[previewFile];
    drawer.innerHTML =
      '<div class="dp-drawer-head"><div class="dp-drawer-title"><span>运行目录 · 交付文件</span><h2 id="dp-drawer-title">' + esc(file.path) + '</h2></div>' +
      '<button class="dp-close" type="button" data-dp-action="close" aria-label="关闭预览">×</button></div>' +
      '<div class="dp-drawer-meta"><span>' + file.size + "</span><span>更新于 " + file.updated + "</span><span>" + file.sha + "</span><span>" + esc(file.note) + "</span></div>" +
      '<div class="dp-drawer-toolbar">' +
      (file.previewable
        ? '<button class="dp-view-tab" type="button" data-dp-action="mode" data-mode="preview" aria-selected="' + String(previewMode === "preview") + '">预览</button>' +
          '<button class="dp-view-tab" type="button" data-dp-action="mode" data-mode="raw" aria-selected="' + String(previewMode === "raw") + '">原始内容</button>'
        : '<span class="dp-view-hint">二进制文件不提供预览</span>') +
      '<button class="btn btn-sm btn-secondary" type="button" data-dp-action="download" data-file="' + previewFile + '">下载文件</button></div>' +
      '<div class="dp-drawer-content">' + renderPreviewBody(file) + "</div>" +
      '<div class="dp-drawer-foot">内容由智能体产出 · 平台只核对文件存在与哈希，不背书内容正确性</div>';
  }

  function openDrawer(key) {
    previewFile = key;
    previewMode = "preview";
    lastFocus = document.activeElement;
    renderDrawer();
    scrim.hidden = false;
    drawer.hidden = false;
    document.body.classList.add("dp-overlay-open");
    var close = drawer.querySelector(".dp-close");
    if (close) close.focus();
  }

  function closeDrawer() {
    scrim.hidden = true;
    drawer.hidden = true;
    document.body.classList.remove("dp-overlay-open");
    if (lastFocus && lastFocus.isConnected) lastFocus.focus();
  }

  function download(key) {
    var file = files[key];
    var blob = new Blob([file.previewable ? file.content : file.name + "（二进制占位，真实实现从 daemon 拉取）"], {
      type: "application/octet-stream",
    });
    var url = URL.createObjectURL(blob);
    var link = document.createElement("a");
    link.href = url;
    link.download = file.name;
    link.click();
    window.setTimeout(function () {
      URL.revokeObjectURL(url);
    }, 1000);
  }

  document.addEventListener("click", function (event) {
    var button = event.target.closest("[data-dp-action]");
    if (!button) return;
    var action = button.getAttribute("data-dp-action");
    if (action === "preview") openDrawer(button.getAttribute("data-file"));
    if (action === "close") closeDrawer();
    if (action === "mode") {
      previewMode = button.getAttribute("data-mode");
      renderDrawer();
      var tab = drawer.querySelector('[data-mode="' + previewMode + '"]');
      if (tab) tab.focus();
    }
    if (action === "download") download(button.getAttribute("data-file") || previewFile);
    if (action === "archive-all") {
      archived = true;
      renderSection();
      showToast("已加入归档清单（演示）。批准后写入 run_artifacts，不会在本页真实落库。");
    }
  });

  document.addEventListener("keydown", function (event) {
    if (event.key === "Escape" && !drawer.hidden) closeDrawer();
  });

  renderSection();
})();
