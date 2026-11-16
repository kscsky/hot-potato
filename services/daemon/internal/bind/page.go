package bind

// pageHTML 是绑定页的全部内容：自包含（无外部依赖，离线可用），
// 数据全部来自本服务的 /api/* 接口。
const pageHTML = `<!doctype html>
<html lang="zh-CN">
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>Hot Potato daemon · 本地位置绑定</title>
    <style>
      :root {
        --paper: #f4f1ec; --paper-raised: #fbfaf7; --paper-deep: #e9e5de;
        --ink: #173b42; --ink-muted: #5f7377; --line: #ddd7ce;
        --ember: #c2542c; --ember-strong: #a4442c; --teal-soft: #d9ebe6;
        --leaf: #2f6b34; --leaf-soft: #e3efe0; --danger-soft: #f6e3e0;
      }
      * { box-sizing: border-box; }
      body { margin: 0; background: var(--paper); color: var(--ink);
        font-family: "Segoe UI", "PingFang SC", "Microsoft YaHei", system-ui, sans-serif; }
      .daemon-page { max-width: 920px; margin: 0 auto; padding: 28px 20px 64px; }
      .daemon-top { display: flex; align-items: center; gap: 12px; }
      .daemon-title { font-size: 20px; font-weight: 700; letter-spacing: -0.02em; }
      .daemon-scope { margin-left: auto; display: flex; align-items: center; gap: 8px;
        font-size: 12px; color: var(--ink-muted); }
      .local-only { font-size: 11px; padding: 3px 9px; border-radius: 999px;
        background: var(--paper-deep); color: var(--ink-muted);
        font-family: ui-monospace, Consolas, monospace; }
      .section-head { display: flex; align-items: baseline; justify-content: space-between; gap: 12px; }
      .section-title { font-size: 16px; font-weight: 700; margin: 0; }
      .section-link { font-size: 12px; color: var(--ink-muted); }
      .repo-row { display: flex; align-items: flex-start; gap: 12px; padding: 14px 16px;
        border: 1px solid var(--line); border-radius: 14px; background: var(--paper-raised); }
      .repo-row + .repo-row { margin-top: 10px; }
      .repo-mark { width: 36px; height: 36px; border-radius: 10px; display: grid;
        place-items: center; background: var(--teal-soft); color: var(--ember-strong);
        font-weight: 700; font-size: 14px; flex: none; }
      .repo-mark.dir { background: var(--paper-deep); color: var(--ink-muted); }
      .repo-main { min-width: 0; flex: 1; }
      .repo-name { font-size: 14px; font-weight: 600; display: flex; align-items: center;
        gap: 8px; flex-wrap: wrap; margin: 0; }
      .repo-sub { font-size: 12px; color: var(--ink-muted); margin: 3px 0 0; }
      .repo-path { font-family: ui-monospace, Consolas, monospace; font-size: 12px;
        background: var(--paper-deep); border-radius: 8px; padding: 4px 8px;
        margin-top: 8px; display: inline-block; word-break: break-all; }
      .pill { font-size: 11px; padding: 3px 9px; border-radius: 999px; font-weight: 600; }
      .pill.on { background: var(--leaf-soft); color: var(--leaf); }
      .pill.off { background: var(--danger-soft); color: var(--ember-strong); }
      .badge { font-size: 11px; padding: 2px 8px; border-radius: 999px;
        background: var(--paper-deep); color: var(--ink-muted); font-weight: 500; }
      .type-badge { font-size: 11px; padding: 2px 9px; border-radius: 999px; font-weight: 600; }
      .type-badge.git { background: var(--teal-soft); color: var(--ember-strong); }
      .type-badge.dir { background: #efe9dc; color: #7a5b23; }
      .btn { border: none; border-radius: 10px; cursor: pointer; font-weight: 600;
        font-size: 13px; padding: 9px 16px; }
      .btn-primary { background: var(--ember); color: #fff; }
      .btn-primary:disabled { opacity: 0.5; cursor: default; }
      .btn-secondary { background: var(--paper-deep); color: var(--ink); }
      .btn-ghost { background: none; color: var(--ink-muted); }
      .btn-ghost:hover { background: var(--paper-deep); }
      .btn-sm { padding: 6px 12px; font-size: 12px; }
      .binder { margin-top: 10px; border: 1.5px solid var(--ember); border-radius: 14px;
        background: #fff; padding: 16px; }
      .binder-head { display: flex; align-items: baseline; gap: 8px; flex-wrap: wrap; }
      .binder-title { font-size: 13px; font-weight: 700; }
      .binder-sub { font-size: 12px; color: var(--ink-muted); }
      .candidate { display: flex; gap: 10px; align-items: flex-start; padding: 11px 13px;
        border: 1.5px solid var(--line); border-radius: 11px; cursor: pointer; background: #fff; }
      .candidate + .candidate { margin-top: 8px; }
      .candidate.selected { border-color: var(--ink); }
      .candidate input { margin-top: 3px; }
      .candidate-path { font-family: ui-monospace, Consolas, monospace; font-size: 12.5px;
        font-weight: 600; word-break: break-all; }
      .candidate-meta { font-size: 12px; color: var(--ink-muted); margin-top: 2px; }
      .candidate .match { font-size: 11px; padding: 2px 8px; border-radius: 999px;
        background: var(--teal-soft); color: var(--ember-strong); font-weight: 600; }
      .candidate .nogit-tag { font-size: 11px; padding: 2px 8px; border-radius: 999px;
        background: var(--danger-soft); color: var(--ember-strong); font-weight: 600; }
      .crumbs { display: flex; align-items: center; gap: 4px; flex-wrap: wrap;
        font-size: 12.5px; font-family: ui-monospace, Consolas, monospace; }
      .crumbs button { border: none; background: none; color: var(--ember-strong);
        font: inherit; cursor: pointer; padding: 2px 4px; border-radius: 6px; }
      .crumbs button:hover { background: var(--teal-soft); }
      .crumbs .sep { color: var(--ink-muted); }
      .dir-row { display: flex; align-items: center; gap: 10px; width: 100%;
        text-align: left; border: none; background: none; padding: 9px 11px;
        border-radius: 9px; cursor: pointer; font-size: 13px; color: var(--ink); }
      .dir-row:hover { background: var(--paper-deep); }
      .dir-row .git-badge { margin-left: auto; font-size: 11px; padding: 2px 8px;
        border-radius: 999px; background: var(--leaf-soft); color: var(--leaf); font-weight: 600; }
      .dir-icon { width: 16px; height: 16px; color: var(--ink-muted); flex: none; }
      .binder-actions { display: flex; align-items: center; gap: 8px; margin-top: 14px; flex-wrap: wrap; }
      .binder-note { font-size: 12px; color: var(--ink-muted); margin: 10px 0 0; line-height: 1.6; }
      .binder-note.error { color: var(--ember-strong); }
      .fork { margin-top: 12px; border: 1.5px solid #d8b356; border-radius: 12px;
        background: #fdf8ec; padding: 14px; }
      .fork-head { display: flex; align-items: baseline; gap: 8px; flex-wrap: wrap; }
      .fork-title { font-size: 13px; font-weight: 700; color: #6b5316; }
      .fork-option { display: flex; gap: 10px; align-items: flex-start; padding: 11px 13px;
        border: 1.5px solid var(--line); border-radius: 11px; cursor: pointer;
        background: #fff; margin-top: 8px; }
      .fork-option.selected { border-color: var(--ink); }
      .fork-option input { margin-top: 3px; }
      .fork-option-title { font-size: 13px; font-weight: 600; display: flex;
        align-items: center; gap: 8px; flex-wrap: wrap; }
      .fork-option-desc { font-size: 12px; color: var(--ink-muted); margin-top: 3px; line-height: 1.6; }
      .fork-caps { display: flex; gap: 6px; flex-wrap: wrap; margin-top: 7px; }
      .cap { font-size: 11px; padding: 2px 8px; border-radius: 999px; font-weight: 600; }
      .cap.gain { background: var(--leaf-soft); color: var(--leaf); }
      .cap.lose { background: var(--danger-soft); color: var(--ember-strong); }
      .cap.neutral { background: var(--paper-deep); color: var(--ink-muted); }
      .empty { padding: 18px; text-align: center; color: var(--ink-muted); font-size: 13px;
        border: 1px dashed var(--line); border-radius: 14px; background: var(--paper-raised); }
      .toast { position: fixed; left: 50%; bottom: 28px; transform: translateX(-50%) translateY(20px);
        background: #153034; color: #e6f4f0; font-size: 13px; padding: 11px 18px;
        border-radius: 12px; opacity: 0; transition: all 0.25s ease; pointer-events: none;
        box-shadow: 0 10px 30px rgba(10, 30, 34, 0.25); }
      .toast.show { opacity: 1; transform: translateX(-50%) translateY(0); }
      .foot-note { margin-top: 26px; font-size: 12px; color: var(--ink-muted);
        line-height: 1.7; border-top: 1px solid var(--line); padding-top: 14px; }
      .foot-note code { font-family: ui-monospace, Consolas, monospace;
        background: var(--paper-deep); border-radius: 6px; padding: 1px 6px; }
    </style>
  </head>
  <body>
    <div class="daemon-page">
      <header class="daemon-top">
        <span class="daemon-title">本地位置绑定</span>
        <div class="daemon-scope">
          <span class="local-only" id="addr"></span>
          <span class="pill on">daemon 本地服务</span>
        </div>
      </header>

      <p style="margin-top: 14px; font-size: 13px; color: var(--ink-muted); line-height: 1.7; max-width: 680px">
        服务端登记两种位置：<strong>Git 仓库</strong>（有 worktree 隔离、diff、占用排队）和
        <strong>工作目录</strong>（任意文件夹，直接执行）。本地路径都由这台 daemon 显式绑定，web 端不会、也无法选择你磁盘上的目录。
      </p>
      <p id="server-error" class="binder-note error" hidden></p>

      <section style="margin-top: 22px">
        <div class="section-head">
          <h2 class="section-title">待绑定 <span style="color: var(--ink-muted); font-weight: 500" id="pending-count">…</span></h2>
          <span class="section-link">来自服务端登记</span>
        </div>
        <div id="pending-list" style="margin-top: 12px"></div>
      </section>

      <section style="margin-top: 30px">
        <div class="section-head">
          <h2 class="section-title">已绑定 <span style="color: var(--ink-muted); font-weight: 500" id="bound-count">…</span></h2>
          <span class="section-link">写入 daemon 配置，随心跳上报</span>
        </div>
        <div id="bound-list" style="margin-top: 12px"></div>
      </section>

      <p class="foot-note">
        这个页面由本机 daemon 提供，只监听 <code>127.0.0.1</code>，局域网与公网都访问不到。
        绑定关系写入 daemon 本地配置，路径随心跳上报给服务端用于展示；不绑定的目录，服务端永远看不到。
        「工作目录」类型由绑定流程显式同步到服务端，不做 git 校验。
      </p>
    </div>

    <div class="toast" id="toast"></div>

    <script>
      (function () {
        var pendingList = document.getElementById("pending-list");
        var boundList = document.getElementById("bound-list");
        var pendingCount = document.getElementById("pending-count");
        var boundCount = document.getElementById("bound-count");
        var toast = document.getElementById("toast");
        document.getElementById("addr").textContent = location.origin;
        var scanCache = null;
        var toastTimer = null;

        function esc(value) {
          return String(value == null ? "" : value)
            .replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;")
            .replace(/"/g, "&quot;");
        }
        function showToast(message) {
          toast.textContent = message;
          toast.classList.add("show");
          if (toastTimer) { window.clearTimeout(toastTimer); }
          toastTimer = window.setTimeout(function () { toast.classList.remove("show"); }, 3400);
        }
        function relTime(unix) {
          if (!unix) { return "无提交记录"; }
          var diff = Date.now() / 1000 - unix;
          if (diff < 90) { return "刚刚有提交"; }
          if (diff < 3600) { return Math.round(diff / 60) + " 分钟前有提交"; }
          if (diff < 86400) { return Math.round(diff / 3600) + " 小时前有提交"; }
          return Math.round(diff / 86400) + " 天前有提交";
        }
        function repoMeta(git) {
          if (!git || !git.path) { return "无法读取 git 信息"; }
          var parts = [];
          if (git.branch) { parts.push(git.branch); }
          parts.push(relTime(git.last_commit_unix));
          parts.push(git.dirty > 0 ? git.dirty + " 个未提交改动" : "干净工作区");
          return parts.join(" · ");
        }
        function typeBadge(kind) {
          return kind === "workdir"
            ? '<span class="type-badge dir">工作目录</span>'
            : '<span class="type-badge git">Git 仓库</span>';
        }
        function api(path, options) {
          return fetch(path, options).then(function (res) {
            return res.json().then(function (body) {
              if (!res.ok) { throw new Error(body.error || ("请求失败 " + res.status)); }
              return body;
            });
          });
        }
        function post(path, payload) {
          return api(path, {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify(payload),
          });
        }

        function loadState() {
          return api("/api/state").then(function (state) {
            renderBound(state.bound || []);
            renderPending(state.pending || []);
            var serverError = document.getElementById("server-error");
            if (state.server_error) {
              serverError.hidden = false;
              serverError.textContent = "暂时连不上服务端，待绑定列表可能不完整（" + state.server_error + "）。";
            } else {
              serverError.hidden = true;
            }
          }).catch(function (err) {
            pendingList.innerHTML = '<div class="empty">加载失败：' + esc(err.message) + "</div>";
          });
        }

        function renderBound(bound) {
          boundCount.textContent = String(bound.length);
          if (bound.length === 0) {
            boundList.innerHTML = '<div class="empty">还没有绑定任何位置。</div>';
            return;
          }
          boundList.innerHTML = bound.map(function (item) {
            var isWorkdir = item.kind === "workdir";
            var hasGit = item.git && item.git.path;
            return '<div class="repo-row">' +
              '<div class="repo-mark' + (isWorkdir ? " dir" : "") + '">' + esc((item.name || "?").slice(0, 2).toUpperCase()) + "</div>" +
              '<div class="repo-main">' +
                '<p class="repo-name">' + esc(item.name) + " " + typeBadge(item.kind) +
                  (isWorkdir
                    ? ' <span class="pill on">可执行</span>'
                    : (hasGit ? ' <span class="pill on">git ✓</span>' : ' <span class="pill off">路径不可用</span>')) +
                "</p>" +
                '<span class="repo-path">' + esc(item.path) + "</span>" +
                '<p class="repo-sub">' +
                  (isWorkdir ? "直接执行 · 无隔离 / diff / 排队" : esc(repoMeta(item.git))) +
                "</p>" +
              "</div>" +
              '<button class="btn btn-ghost btn-sm" type="button" data-unbind="' + esc(item.id) + '">解绑</button>' +
            "</div>";
          }).join("");
          boundList.querySelectorAll("[data-unbind]").forEach(function (button) {
            button.addEventListener("click", function () {
              var id = button.getAttribute("data-unbind");
              button.disabled = true;
              post("/api/unbind", { repository_id: id }).then(function () {
                showToast("已解绑，随下一次心跳上报。");
                loadState();
              }).catch(function (err) {
                button.disabled = false;
                showToast("解绑失败：" + err.message);
              });
            });
          });
        }

        function renderPending(pending) {
          pendingCount.textContent = String(pending.length);
          if (pending.length === 0) {
            pendingList.innerHTML = '<div class="empty">服务端登记的位置都已绑定。</div>';
            return;
          }
          pendingList.innerHTML = "";
          pending.forEach(function (repo) {
            var isWorkdir = repo.kind === "workdir";
            var row = document.createElement("div");
            row.className = "repo-row";
            row.innerHTML =
              '<div class="repo-mark' + (isWorkdir ? " dir" : "") + '">' + esc((repo.name || "?").slice(0, 2).toUpperCase()) + "</div>" +
              '<div class="repo-main">' +
                '<p class="repo-name">' + esc(repo.name) + " " + typeBadge(repo.kind) +
                  (isWorkdir ? "" :
                    ' <span class="badge">' + esc(repo.mode || "worktree") + "</span>" +
                    ' <span class="badge">' + esc(repo.default_branch || "main") + "</span>") +
                "</p>" +
                '<p class="repo-sub">' +
                  (isWorkdir
                    ? "已在 web 端登记 · 直接执行，不做隔离和 diff"
                    : "已在 web 端登记 · 还没有任何 daemon 为它提供本地路径") +
                "</p>" +
                '<div class="binder" hidden>' +
                  '<div class="binder-head">' +
                    '<span class="binder-title">为 ' + esc(repo.name) + " 选择本机目录</span>" +
                    '<span class="binder-sub">' +
                      (isWorkdir ? "任意目录都可以，不要求 git" : "git 仓库优先；普通目录也可以，见下方选项") +
                    "</span>" +
                  "</div>" +
                  '<div data-candidates style="margin-top: 12px"></div>' +
                  '<div data-browser hidden style="margin-top: 12px">' +
                    '<div class="crumbs" data-crumbs></div>' +
                    '<div data-dir-list style="margin-top: 8px; border: 1px solid var(--line); border-radius: 11px; padding: 4px; max-height: 220px; overflow: auto"></div>' +
                    '<div class="binder-actions" style="margin-top: 10px">' +
                      '<button class="btn btn-secondary btn-sm" type="button" data-back-candidates>← 返回候选列表</button>' +
                      '<button class="btn btn-secondary btn-sm" type="button" data-pick-dir>选择当前目录</button>' +
                    "</div>" +
                  "</div>" +
                  '<div class="fork" data-fork hidden>' +
                    '<div class="fork-head"><span class="fork-title" data-fork-title></span></div>' +
                    '<label class="fork-option selected">' +
                      '<input type="radio" name="fork-choice" value="workdir" checked />' +
                      '<span style="flex: 1; min-width: 0">' +
                        '<span class="fork-option-title">作为工作目录绑定 <span class="cap neutral">推荐用于非代码任务</span></span>' +
                        '<span class="fork-option-desc" style="display: block">类型改为「工作目录」，运行直接在这个目录里执行。适合写文档、跑脚本、处理素材这类不需要版本管理的活。</span>' +
                        '<span class="fork-caps">' +
                          '<span class="cap lose">无 worktree 隔离</span>' +
                          '<span class="cap lose">无 diff</span>' +
                          '<span class="cap lose">不占用、不排队</span>' +
                        "</span>" +
                      "</span>" +
                    "</label>" +
                    '<label class="fork-option">' +
                      '<input type="radio" name="fork-choice" value="gitinit" />' +
                      '<span style="flex: 1; min-width: 0">' +
                        '<span class="fork-option-title">初始化 git 后绑定为仓库</span>' +
                        '<span class="fork-option-desc" style="display: block">daemon 执行 git init 并创建首个空提交，然后按完整仓库能力绑定。</span>' +
                        '<span class="fork-caps">' +
                          '<span class="cap gain">worktree 隔离</span>' +
                          '<span class="cap gain">diff</span>' +
                          '<span class="cap gain">占用 / 排队</span>' +
                        "</span>" +
                      "</span>" +
                    "</label>" +
                    '<div class="binder-actions" style="margin-top: 10px">' +
                      '<button class="btn btn-ghost btn-sm" type="button" data-fork-repick>换个目录</button>' +
                    "</div>" +
                  "</div>" +
                  '<div class="binder-actions">' +
                    '<button class="btn btn-primary" type="button" data-confirm>绑定 ' + esc(repo.name) + "</button>" +
                    '<button class="btn btn-secondary" type="button" data-cancel>取消</button>' +
                  "</div>" +
                  '<p class="binder-note" data-note>' +
                    (isWorkdir
                      ? "工作目录没有隔离和变更追踪：运行直接读写这个目录，请确认交给智能体操作的文件可以接受改动。"
                      : "绑定后 daemon 会按所选类型验证能力，结果随下一次心跳上报；类型变更会同步到 web 端。") +
                  "</p>" +
                "</div>" +
              "</div>" +
              '<button class="btn btn-primary btn-sm" type="button" data-open>绑定本地目录</button>';
            pendingList.appendChild(row);
            wireBinder(row, repo);
          });
        }

        function wireBinder(row, repo) {
          var isWorkdirRepo = repo.kind === "workdir";
          var binder = row.querySelector(".binder");
          var openButton = row.querySelector("[data-open]");
          var candidates = row.querySelector("[data-candidates]");
          var browserBox = row.querySelector("[data-browser]");
          var crumbs = row.querySelector("[data-crumbs]");
          var dirList = row.querySelector("[data-dir-list]");
          var note = row.querySelector("[data-note]");
          var fork = row.querySelector("[data-fork]");
          var confirmButton = row.querySelector("[data-confirm]");
          var currentDir = "";
          var currentDirIsGit = false;
          var customPath = "";
          var customIsGit = false;

          function selectedIsGit() {
            if (customPath) { return customIsGit; }
            // 扫描候选全部是 git 仓库
            return !!row.querySelector('input[name="bind-path"]:checked');
          }

          function syncFork() {
            if (isWorkdirRepo) {
              fork.hidden = true;
              confirmButton.textContent = "绑定 " + repo.name;
              return;
            }
            var isGit = selectedIsGit();
            fork.hidden = isGit;
            if (isGit) {
              confirmButton.textContent = "绑定 " + repo.name;
              return;
            }
            var choice = fork.querySelector('input[name="fork-choice"]:checked').value;
            confirmButton.textContent = choice === "gitinit"
              ? "初始化 git 并绑定 " + repo.name
              : "作为工作目录绑定 " + repo.name;
          }

          fork.querySelectorAll('input[name="fork-choice"]').forEach(function (radio) {
            radio.addEventListener("change", function () {
              fork.querySelectorAll(".fork-option").forEach(function (item) {
                item.classList.toggle("selected", item.contains(radio));
              });
              syncFork();
            });
          });
          fork.querySelector("[data-fork-repick]").addEventListener("click", function () {
            candidates.hidden = true;
            browserBox.hidden = false;
            enterDir("");
          });

          openButton.addEventListener("click", function () {
            binder.hidden = false;
            openButton.hidden = true;
            loadCandidates();
          });
          row.querySelector("[data-cancel]").addEventListener("click", function () {
            binder.hidden = true;
            openButton.hidden = false;
          });

          function loadCandidates() {
            candidates.innerHTML = '<p class="binder-note">正在扫描本机 git 仓库…</p>';
            var done = scanCache
              ? Promise.resolve(scanCache)
              : api("/api/scan").then(function (body) {
                  scanCache = body.repos || [];
                  return scanCache;
                });
            done.then(function (repos) {
              var lowerName = (repo.name || "").toLowerCase();
              repos.sort(function (a, b) {
                var aMatch = a.path.toLowerCase().split(/[\\/]/).pop() === lowerName ? 0 : 1;
                var bMatch = b.path.toLowerCase().split(/[\\/]/).pop() === lowerName ? 0 : 1;
                return aMatch - bMatch;
              });
              renderCandidates(repos.slice(0, 6));
            }).catch(function (err) {
              candidates.innerHTML = '<p class="binder-note error">扫描失败：' + esc(err.message) + "</p>" + browseButton();
              wireBrowse();
            });
          }

          function browseButton() {
            return '<button class="btn btn-ghost btn-sm" type="button" data-browse style="margin-top: 10px">浏览其他目录…</button>';
          }

          function renderCandidates(repos) {
            customPath = "";
            customIsGit = false;
            var lowerName = (repo.name || "").toLowerCase();
            var html = repos.map(function (item, index) {
              var matched = item.path.toLowerCase().split(/[\\/]/).pop() === lowerName;
              return '<label class="candidate' + (index === 0 ? " selected" : "") + '">' +
                '<input type="radio" name="bind-path" value="' + esc(item.path) + '"' + (index === 0 ? " checked" : "") + " />" +
                '<span style="flex: 1; min-width: 0">' +
                  '<span class="candidate-path">' + esc(item.path) + "</span>" +
                  '<span class="candidate-meta" style="display: block">' + esc(repoMeta(item)) +
                    (matched ? ' <span class="match">同名匹配</span>' : "") +
                  "</span>" +
                "</span>" +
              "</label>";
            }).join("");
            if (repos.length === 0) {
              html = '<p class="binder-note">没有扫描到 git 仓库，可以手动浏览目录' +
                (isWorkdirRepo ? "（工作目录可以是任意文件夹）" : "") + "。</p>";
            }
            candidates.innerHTML = html + browseButton();
            candidates.querySelectorAll(".candidate").forEach(function (rowEl) {
              rowEl.addEventListener("change", function () {
                candidates.querySelectorAll(".candidate").forEach(function (item) {
                  item.classList.toggle("selected", item === rowEl);
                });
                customPath = "";
                customIsGit = false;
                syncFork();
              });
            });
            wireBrowse();
            syncFork();
          }

          function wireBrowse() {
            var button = candidates.querySelector("[data-browse]");
            if (!button) { return; }
            button.addEventListener("click", function () {
              candidates.hidden = true;
              browserBox.hidden = false;
              enterDir("");
            });
          }

          function enterDir(dir) {
            currentDir = dir;
            dirList.innerHTML = '<p class="binder-note" style="padding: 8px">读取中…</p>';
            api("/api/browse?dir=" + encodeURIComponent(dir)).then(function (body) {
              currentDirIsGit = !!body.is_git;
              renderCrumbs(body.dir || "");
              var entries = body.entries || [];
              dirList.innerHTML = entries.map(function (entry) {
                return '<button class="dir-row" type="button" data-enter="' + esc(entry.path) + '">' +
                  '<svg class="dir-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg>' +
                  esc(entry.name) +
                  (entry.is_git ? '<span class="git-badge">.git</span>' : "") +
                "</button>";
              }).join("") || '<p class="binder-note" style="padding: 8px">这个目录下没有子目录。</p>';
              dirList.querySelectorAll("[data-enter]").forEach(function (button) {
                button.addEventListener("click", function () {
                  enterDir(button.getAttribute("data-enter"));
                });
              });
            }).catch(function (err) {
              dirList.innerHTML = '<p class="binder-note error" style="padding: 8px">' + esc(err.message) + "</p>";
            });
          }

          function renderCrumbs(dir) {
            if (!dir) {
              crumbs.innerHTML = "<span>选择起点</span>";
              return;
            }
            var sep = dir.indexOf("\\") >= 0 ? "\\" : "/";
            var parts = dir.split(sep).filter(Boolean);
            var html = "";
            var acc = "";
            if (sep === "\\") {
              var drive = parts.shift();
              acc = drive + "\\";
              html = '<button type="button" data-crumb="' + esc(acc) + '">' + esc(drive + "\\") + "</button>";
            }
            parts.forEach(function (part) {
              acc = acc ? (acc.endsWith(sep) ? acc + part : acc + sep + part) : sep + part;
              html += '<span class="sep">›</span><button type="button" data-crumb="' + esc(acc) + '">' + esc(part) + "</button>";
            });
            crumbs.innerHTML = html;
            crumbs.querySelectorAll("[data-crumb]").forEach(function (button) {
              button.addEventListener("click", function () {
                enterDir(button.getAttribute("data-crumb"));
              });
            });
          }

          row.querySelector("[data-back-candidates]").addEventListener("click", function () {
            browserBox.hidden = true;
            candidates.hidden = false;
          });

          row.querySelector("[data-pick-dir]").addEventListener("click", function () {
            if (!currentDir) { return; }
            customPath = currentDir;
            customIsGit = currentDirIsGit;
            browserBox.hidden = true;
            candidates.hidden = false;
            candidates.innerHTML =
              '<label class="candidate selected">' +
                '<input type="radio" name="bind-path" value="' + esc(customPath) + '" checked />' +
                '<span style="flex: 1; min-width: 0">' +
                  '<span class="candidate-path">' + esc(customPath) + "</span>" +
                  '<span class="candidate-meta" style="display: block">手动选择的目录' +
                    (!customIsGit && !isWorkdirRepo ? ' <span class="nogit-tag">无 .git</span>' : "") +
                  "</span>" +
                "</span>" +
              "</label>" + browseButton();
            wireBrowse();
            note.classList.remove("error");
            note.textContent = isWorkdirRepo
              ? "已选择 " + customPath + "，确认后直接绑定。"
              : "已选择 " + customPath + "。";
            syncFork();
          });

          confirmButton.addEventListener("click", function () {
            var picked = row.querySelector('input[name="bind-path"]:checked');
            var path = picked ? picked.value : "";
            if (!path) {
              note.classList.add("error");
              note.textContent = "请先选择一个目录。";
              return;
            }
            var payload = { repository_id: repo.id, path: path };
            if (isWorkdirRepo) {
              payload.kind = "workdir";
            } else if (!selectedIsGit()) {
              var choice = fork.querySelector('input[name="fork-choice"]:checked').value;
              if (choice === "gitinit") {
                payload.kind = "git";
                payload.git_init = true;
              } else {
                payload.kind = "workdir";
              }
            }
            confirmButton.disabled = true;
            note.classList.remove("error");
            note.textContent = "绑定中…";
            post("/api/bind", payload).then(function () {
              showToast("已绑定 " + repo.name + " → " + path + "，随下一次心跳上报。");
              loadState();
            }).catch(function (err) {
              confirmButton.disabled = false;
              note.classList.add("error");
              note.textContent = "绑定失败：" + err.message;
            });
          });
        }

        loadState();
      })();
    </script>
  </body>
</html>
`
