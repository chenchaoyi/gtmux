// Owner-only read-only HQ Machine diagnostics renderer shared between the Web UI
// and Node unit tests. Read-only by design: never triggers process termination.
(function (root, factory) {
  if (typeof module === 'object' && module.exports) {
    module.exports = factory();
  } else {
    root.GtmuxHQMachine = factory();
  }
})(typeof globalThis !== 'undefined' ? globalThis : this, function () {
  'use strict';

  var SVG_NS = 'http://www.w3.org/2000/svg';

  function t(zh, en, cn) {
    return zh ? cn : en;
  }

  function makeEl(doc, tag, cls, text) {
    var node = doc.createElement(tag);
    if (cls) node.className = cls;
    if (text != null) node.textContent = String(text);
    return node;
  }

  function makeSvgEl(doc, tag, attrs) {
    var node = typeof doc.createElementNS === 'function'
      ? doc.createElementNS(SVG_NS, tag)
      : doc.createElement(tag);
    if (attrs) {
      Object.keys(attrs).forEach(function (k) {
        node.setAttribute(k, String(attrs[k]));
      });
    }
    return node;
  }

  function formatMem(mb) {
    var safe = Math.max(0, Math.round(Number(mb) || 0));
    if (safe >= 1024) return (safe / 1024).toFixed(1) + ' GB';
    return safe + ' MB';
  }

  function buildSparklinePoints(values, width, height) {
    if (!Array.isArray(values) || values.length < 2) return '';
    var w = width || 96;
    var h = height || 20;
    var pad = 2;
    var min = values[0];
    var max = values[0];
    for (var i = 1; i < values.length; i++) {
      if (values[i] < min) min = values[i];
      if (values[i] > max) max = values[i];
    }
    var span = max - min;
    var stepX = (w - pad * 2) / (values.length - 1);
    var pts = [];
    for (var j = 0; j < values.length; j++) {
      var x = pad + j * stepX;
      var norm = span > 0 ? (values[j] - min) / span : 0.5;
      var y = h - pad - norm * (h - pad * 2);
      pts.push(x.toFixed(1) + ',' + y.toFixed(1));
    }
    return pts.join(' ');
  }

  function buildMachineSummary(machine, zh) {
    if (!machine) return {tone: 'ok', text: t(zh, 'No host readings yet', '暂未采集到本机资源数据')};
    var issues = [];
    var tone = 'ok';
    function bump(next) {
      if (next === 'red' || tone === 'ok') tone = next;
    }

    if (machine.mem_tier === 'critical') {
      issues.push(zh ? '内存告急（剩 ' + (machine.mem_free_pct || 0) + '%）' : 'Memory critical (' + (machine.mem_free_pct || 0) + '% free)');
      bump('red');
    } else if (machine.mem_tier === 'warn') {
      issues.push(zh ? '内存偏紧（剩 ' + (machine.mem_free_pct || 0) + '%）' : 'Memory tight (' + (machine.mem_free_pct || 0) + '% free)');
      bump('amber');
    }

    if (machine.warn_key === 'disk-critical' || (machine.disk_use_pct || 0) >= 95) {
      var freeCrit = machine.disk_free_gb != null ? machine.disk_free_gb + ' GB' : '';
      issues.push(zh ? '磁盘告急' + (freeCrit ? '（剩 ' + freeCrit + '）' : '') : 'Disk critical' + (freeCrit ? ' (' + freeCrit + ' free)' : ''));
      bump('red');
    } else if (machine.warn_key === 'disk-low' || (machine.disk_use_pct || 0) >= 90) {
      var freeLow = machine.disk_free_gb != null ? machine.disk_free_gb + ' GB' : '';
      issues.push(zh ? '磁盘快满' + (freeLow ? '（剩 ' + freeLow + '）' : '') : 'Disk low' + (freeLow ? ' (' + freeLow + ' free)' : ''));
      bump('amber');
    }

    if (machine.warn_key === 'load-high' || (machine.load_ratio || 0) >= 2.0) {
      var lr = machine.load_ratio != null ? Number(machine.load_ratio).toFixed(1) + '×' : '';
      issues.push(zh ? '负载偏高' + (lr ? '（' + lr + '）' : '') : 'High load' + (lr ? ' (' + lr + ')' : ''));
      bump('amber');
    }

    var bat = machine.battery;
    if (
      machine.warn_key === 'battery-critical' ||
      machine.warn_key === 'battery-low' ||
      (bat && bat.present && !bat.on_ac && bat.percent != null && bat.percent <= 20)
    ) {
      var pct = bat && bat.percent != null ? bat.percent : 0;
      var red = machine.warn_key === 'battery-critical' || pct <= 10;
      issues.push(zh ? '电量' + (red ? '告急' : '偏低') + '（' + pct + '%）' : 'Battery ' + (red ? 'critical' : 'low') + ' (' + pct + '%)');
      bump(red ? 'red' : 'amber');
    }

    if (issues.length > 0) {
      return {tone: tone, text: issues.join(' · ')};
    }
    return {tone: 'ok', text: t(zh, 'All host metrics normal', '机器各项指标正常')};
  }

  function buildMachineCards(machine, history, zh) {
    if (!machine) return [];
    var samples = Array.isArray(history) ? history : [];
    var cards = [];

    if (machine.mem_free_pct != null) {
      var memTone = machine.mem_tier === 'critical' ? 'red' : machine.mem_tier === 'warn' ? 'amber' : 'ok';
      var memTierLabel = machine.mem_tier === 'critical'
        ? t(zh, 'critical', '告急')
        : machine.mem_tier === 'warn'
          ? t(zh, 'tight', '偏紧')
          : t(zh, 'normal', '正常');
      cards.push({
        id: 'memory',
        label: t(zh, 'Memory', '内存'),
        value: machine.mem_free_pct + '%',
        detail: t(zh, 'free · ' + memTierLabel, '空闲 · ' + memTierLabel),
        tone: memTone,
        trend: samples.map(function (s) { return Number(s.mem_free_pct) || 0; }),
      });
    }

    if (machine.disk_free_gb != null || machine.disk_use_pct != null) {
      var diskTone = machine.warn_key === 'disk-critical' || (machine.disk_use_pct || 0) >= 95
        ? 'red'
        : machine.warn_key === 'disk-low' || (machine.disk_use_pct || 0) >= 90
          ? 'amber'
          : 'ok';
      cards.push({
        id: 'disk',
        label: t(zh, 'Disk', '磁盘'),
        value: machine.disk_free_gb != null ? machine.disk_free_gb + ' GB' : (machine.disk_use_pct || 0) + '%',
        detail: machine.disk_use_pct != null
          ? (zh ? '可用 · 已用 ' + machine.disk_use_pct + '%' : 'free · ' + machine.disk_use_pct + '% used')
          : t(zh, 'free', '可用'),
        tone: diskTone,
        trend: samples.map(function (s) { return Number(s.disk_use_pct) || 0; }),
      });
    }

    if (machine.load_ratio != null) {
      var loadTone = machine.warn_key === 'load-high' || machine.load_ratio >= 2.0 ? 'amber' : 'ok';
      cards.push({
        id: 'load',
        label: t(zh, 'Load', '负载'),
        value: Number(machine.load_ratio).toFixed(2) + '×',
        detail: machine.ncpu ? (zh ? machine.ncpu + ' 核' : machine.ncpu + ' cores') : '',
        tone: loadTone,
        trend: samples.map(function (s) { return Number(s.load_ratio) || 0; }),
      });
    }

    var bat = machine.battery;
    if (bat && bat.present && bat.percent != null) {
      var batTone = machine.warn_key === 'battery-critical' || (!bat.on_ac && bat.percent <= 10)
        ? 'red'
        : machine.warn_key === 'battery-low' || (!bat.on_ac && bat.percent <= 20)
          ? 'amber'
          : 'ok';
      var batDetail = bat.on_ac
        ? t(zh, 'on AC', '已接电源')
        : (bat.time_left ? (zh ? '剩余 ' + bat.time_left : bat.time_left + ' left') : t(zh, 'on battery', '电池供电'));
      cards.push({
        id: 'battery',
        label: t(zh, 'Battery', '电池'),
        value: bat.percent + '%',
        detail: batDetail,
        tone: batTone,
        trend: [],
      });
    }

    return cards;
  }

  function buildMachineTable(resource, agents, sortBy, ascending, zh) {
    var map = resource && resource.agents ? resource.agents : null;
    if (!map) {
      return {activeRows: [], idleShellRows: [], totalRSSMB: 0, formattedTotalRSS: '0 MB', totalCPU: 0};
    }
    var byPane = Object.create(null);
    if (Array.isArray(agents)) {
      agents.forEach(function (a) {
        if (a && a.pane_id) byPane[a.pane_id] = a;
      });
    }
    var keys = Object.keys(map);
    var totalRSSMB = 0;
    var totalCPU = 0;
    keys.forEach(function (pane) {
      var u = map[pane] || {};
      totalRSSMB += Math.max(0, Number(u.rss_mb) || 0);
      totalCPU += Math.max(0, Number(u.cpu) || 0);
    });

    var rows = keys.map(function (pane) {
      var u = map[pane] || {};
      var meta = byPane[pane];
      var rssMB = Math.max(0, Math.round(Number(u.rss_mb) || 0));
      var cpu = Math.max(0, Number(u.cpu) || 0);
      var procs = Math.max(0, Math.round(Number(u.procs) || 0));
      var topCmd = String(u.top_cmd || '').trim();
      var topRSSMB = Math.max(0, Math.round(Number(u.top_rss_mb) || 0));
      var title = String((meta && (meta.title || meta.project || meta.session || meta.loc)) || pane).trim() || pane;
      var subParts = [pane];
      if (meta && meta.agent) subParts.push(meta.agent);

      var procSummary = '';
      if (procs > 1) {
        var countText = zh ? procs + ' 个进程' : procs + ' procs';
        if (topCmd && topRSSMB > 0) procSummary = countText + ' · ' + topCmd + ' ' + formatMem(topRSSMB);
        else if (topCmd) procSummary = countText + ' · ' + topCmd;
        else procSummary = countText;
      } else if (topCmd) {
        procSummary = topCmd;
      }

      var isIdleShell = rssMB === 0 && cpu < 0.1 && !(meta && meta.agent);
      return {
        pane: pane,
        title: title,
        subtitle: subParts.join(' · '),
        agent: (meta && meta.agent) || '',
        rssMB: rssMB,
        formattedRSS: formatMem(rssMB),
        cpu: cpu,
        procs: procs,
        topCmd: topCmd,
        topRSSMB: topRSSMB,
        procSummary: procSummary,
        rssShare: totalRSSMB > 0 ? rssMB / totalRSSMB : 0,
        cpuShare: totalCPU > 0 ? cpu / totalCPU : 0,
        isIdleShell: isIdleShell,
      };
    });

    var key = sortBy || 'rss';
    var dir = ascending ? 1 : -1;
    rows.sort(function (a, b) {
      var cmp = 0;
      if (key === 'cpu') {
        cmp = a.cpu - b.cpu;
        if (cmp === 0) cmp = a.rssMB - b.rssMB;
      } else if (key === 'pane') {
        cmp = a.title.localeCompare(b.title);
      } else {
        cmp = a.rssMB - b.rssMB;
        if (cmp === 0) cmp = a.cpu - b.cpu;
      }
      if (cmp !== 0) return cmp * dir;
      return a.pane.localeCompare(b.pane);
    });

    return {
      activeRows: rows.filter(function (r) { return !r.isIdleShell; }),
      idleShellRows: rows.filter(function (r) { return r.isIdleShell; }),
      totalRSSMB: totalRSSMB,
      formattedTotalRSS: formatMem(totalRSSMB),
      totalCPU: totalCPU,
    };
  }

  function buildMachineOrphans(orphans, zh) {
    if (!Array.isArray(orphans) || orphans.length === 0) return [];
    return orphans.map(function (o) {
      var rawHint = String(o.hint || '').trim();
      var match = rawHint.match(/`([^`]+)`/);
      var command = match ? match[1].trim() : 'kill ' + o.pid;
      var kindLabel;
      var description;
      if (o.kind === 'agent') {
        kindLabel = t(zh, 'Orphan agent', '孤儿 Agent');
        description = t(
          zh,
          'Detached from tmux and still holding memory. Run in terminal to clean up:',
          '该 Agent 进程已脱离 tmux 会话，仍在后台占用内存，可在终端执行以下命令清理：'
        );
      } else if (o.kind === 'build') {
        kindLabel = t(zh, 'Orphan build', '孤儿构建');
        description = t(
          zh,
          'Detached build or test runner still running in the background. Run in terminal to clean up:',
          '该构建/测试进程已失去父终端，仍在后台驻留，可在终端执行以下命令清理：'
        );
      } else {
        kindLabel = t(zh, 'Orphan process', '孤儿进程');
        description = t(
          zh,
          'Detached background process outside tmux. Run in terminal to clean up:',
          '该后台进程已脱离 tmux 会话，可在终端执行以下命令清理：'
        );
      }
      return {
        pid: o.pid,
        rssMB: Math.max(0, Math.round(Number(o.rss_mb) || 0)),
        formattedRSS: formatMem(o.rss_mb),
        comm: String(o.comm || ''),
        kindLabel: kindLabel,
        description: description,
        command: command,
      };
    });
  }

  function extractResource(payload) {
    if (!payload || typeof payload !== 'object') return null;
    if (payload.resource && typeof payload.resource === 'object') return payload.resource;
    if (payload.machine || payload.agents || payload.orphans || payload.history) return payload;
    return null;
  }

  function renderMachineView(doc, payload, opts) {
    opts = opts || {};
    var zh = !!opts.zh;
    var sortBy = opts.sortBy || 'rss';
    var ascending = !!opts.ascending;
    var showIdle = !!opts.showIdle;
    var resource = extractResource(payload);

    var root = makeEl(doc, 'div', 'hq-machine-view');
    root.setAttribute('data-testid', 'hq-machine-view');

    var toolbar = makeEl(doc, 'div', 'hq-hub-toolbar');
    var summary = buildMachineSummary(resource && resource.machine, zh);
    var banner = makeEl(doc, 'span', 'hq-machine-banner is-' + summary.tone, summary.text);
    banner.setAttribute('data-testid', 'hq-machine-summary');
    toolbar.appendChild(banner);

    if (typeof opts.onRefresh === 'function') {
      var refresh = makeEl(doc, 'button', 'dialog-secondary hq-hub-refresh', t(zh, 'Refresh', '刷新'));
      refresh.type = 'button';
      refresh.setAttribute('data-testid', 'hq-machine-refresh');
      refresh.onclick = opts.onRefresh;
      toolbar.appendChild(refresh);
    }
    root.appendChild(toolbar);

    if (!resource || (!resource.machine && !resource.agents && !(resource.orphans && resource.orphans.length))) {
      root.appendChild(makeEl(doc, 'p', 'hq-matters-empty', t(zh, 'Host resource diagnostics are unavailable on this server.', '此服务器暂未上报本机资源诊断数据。')));
      return root;
    }

    var cards = buildMachineCards(resource.machine, resource.history, zh);
    if (cards.length > 0) {
      var grid = makeEl(doc, 'div', 'hq-machine-kpis');
      grid.setAttribute('data-testid', 'hq-machine-kpis');
      cards.forEach(function (card) {
        var box = makeEl(doc, 'section', 'hq-machine-kpi is-' + card.tone);
        box.setAttribute('data-testid', 'hq-machine-card-' + card.id);
        box.appendChild(makeEl(doc, 'div', 'hq-machine-kpi-label', card.label));
        box.appendChild(makeEl(doc, 'div', 'hq-machine-kpi-value', card.value));
        if (card.detail) box.appendChild(makeEl(doc, 'div', 'hq-machine-kpi-detail', card.detail));
        var pts = buildSparklinePoints(card.trend, 96, 20);
        if (pts) {
          var svg = makeSvgEl(doc, 'svg', {
            class: 'hq-machine-sparkline',
            viewBox: '0 0 96 20',
            width: '96',
            height: '20',
            'aria-hidden': 'true',
            'data-testid': 'hq-machine-sparkline-' + card.id,
          });
          var poly = makeSvgEl(doc, 'polyline', {
            fill: 'none',
            stroke: 'currentColor',
            'stroke-width': '1.6',
            'stroke-linecap': 'round',
            'stroke-linejoin': 'round',
            points: pts,
          });
          svg.appendChild(poly);
          box.appendChild(svg);
        }
        grid.appendChild(box);
      });
      root.appendChild(grid);
    }

    var table = buildMachineTable(resource, opts.agents || [], sortBy, ascending, zh);
    if (table.activeRows.length > 0 || table.idleShellRows.length > 0) {
      var procSec = makeEl(doc, 'section', 'hq-matters-group hq-machine-section');
      procSec.setAttribute('data-testid', 'hq-machine-processes');

      var procHead = makeEl(doc, 'div', 'hq-machine-sec-head');
      var titleWrap = makeEl(doc, 'div', 'hq-machine-sec-titles');
      titleWrap.appendChild(makeEl(doc, 'h4', 'hq-matters-group-title', t(zh, 'Session processes', '会话进程')));
      titleWrap.appendChild(makeEl(
        doc,
        'span',
        'hq-hub-meta',
        zh
          ? '合计 ' + table.formattedTotalRSS + ' · CPU ' + table.totalCPU.toFixed(0) + '%'
          : 'Total ' + table.formattedTotalRSS + ' · CPU ' + table.totalCPU.toFixed(0) + '%'
      ));
      procHead.appendChild(titleWrap);

      var sortChips = makeEl(doc, 'div', 'hq-hub-chips');
      [
        ['rss', t(zh, 'Memory', '内存')],
        ['cpu', 'CPU'],
        ['pane', t(zh, 'Session', '会话')],
      ].forEach(function (pair) {
        var active = sortBy === pair[0];
        var chip = makeEl(doc, 'button', 'hq-hub-chip' + (active ? ' is-active' : ''), pair[1]);
        chip.type = 'button';
        chip.setAttribute('data-testid', 'hq-machine-sort-' + pair[0]);
        chip.onclick = function () {
          if (typeof opts.onSortChange === 'function') {
            var nextAsc = active ? !ascending : pair[0] === 'pane';
            opts.onSortChange(pair[0], nextAsc);
          }
        };
        sortChips.appendChild(chip);
      });
      procHead.appendChild(sortChips);
      procSec.appendChild(procHead);

      var list = makeEl(doc, 'div', 'hq-machine-proc-list');
      table.activeRows.forEach(function (row) {
        var btn = makeEl(doc, 'button', 'hq-machine-proc-row');
        btn.type = 'button';
        btn.setAttribute('data-testid', 'hq-machine-row-' + row.pane);
        btn.onclick = function () {
          if (typeof opts.onFocusPane === 'function') opts.onFocusPane(row.pane);
        };

        var main = makeEl(doc, 'div', 'hq-machine-proc-main');
        main.appendChild(makeEl(doc, 'div', 'hq-machine-proc-title', row.title));
        main.appendChild(makeEl(doc, 'div', 'hq-machine-proc-sub', row.subtitle));
        if (row.procSummary) {
          main.appendChild(makeEl(doc, 'div', 'hq-machine-proc-drilldown', row.procSummary));
        }
        btn.appendChild(main);

        var metrics = makeEl(doc, 'div', 'hq-machine-proc-metrics');
        metrics.appendChild(makeEl(doc, 'span', 'hq-machine-proc-rss', row.formattedRSS));
        metrics.appendChild(makeEl(doc, 'span', 'hq-machine-proc-cpu', row.cpu.toFixed(0) + '%'));
        btn.appendChild(metrics);
        list.appendChild(btn);
      });
      procSec.appendChild(list);

      if (table.idleShellRows.length > 0) {
        var idleBtn = makeEl(
          doc,
          'button',
          'hq-hub-chip hq-machine-idle-toggle',
          showIdle
            ? t(zh, 'Hide idle shells', '收起空闲终端')
            : (zh
              ? table.idleShellRows.length + ' 个空闲终端（0 MB）'
              : table.idleShellRows.length + ' idle shell(s) (0 MB)')
        );
        idleBtn.type = 'button';
        idleBtn.setAttribute('data-testid', 'hq-machine-idle-toggle');
        idleBtn.onclick = function () {
          if (typeof opts.onToggleIdle === 'function') opts.onToggleIdle(!showIdle);
        };
        procSec.appendChild(idleBtn);

        if (showIdle) {
          var idleList = makeEl(doc, 'div', 'hq-machine-idle-list');
          table.idleShellRows.forEach(function (row) {
            var item = makeEl(doc, 'div', 'hq-machine-idle-row');
            item.setAttribute('data-testid', 'hq-machine-idle-' + row.pane);
            item.appendChild(makeEl(doc, 'span', 'hq-machine-proc-sub', row.title + ' · ' + row.pane));
            item.appendChild(makeEl(doc, 'span', 'hq-machine-proc-cpu', row.formattedRSS));
            idleList.appendChild(item);
          });
          procSec.appendChild(idleList);
        }
      }
      root.appendChild(procSec);
    }

    var orphans = buildMachineOrphans(resource.orphans, zh);
    if (orphans.length > 0) {
      var orphanSec = makeEl(doc, 'section', 'hq-matters-group hq-machine-section');
      orphanSec.setAttribute('data-testid', 'hq-machine-orphans');
      orphanSec.appendChild(makeEl(
        doc,
        'h4',
        'hq-matters-group-title',
        zh ? '孤儿进程（' + orphans.length + '）' : 'Orphan processes (' + orphans.length + ')'
      ));
      orphans.forEach(function (o) {
        var card = makeEl(doc, 'div', 'hq-machine-orphan-card');
        card.setAttribute('data-testid', 'hq-machine-orphan-' + o.pid);

        var head = makeEl(doc, 'div', 'hq-machine-orphan-head');
        var info = makeEl(doc, 'div', 'hq-machine-proc-main');
        info.appendChild(makeEl(doc, 'div', 'hq-machine-proc-title', o.comm));
        info.appendChild(makeEl(doc, 'div', 'hq-machine-proc-sub', o.kindLabel + ' · PID ' + o.pid + ' · ' + o.formattedRSS));
        head.appendChild(info);

        var copyBtn = makeEl(
          doc,
          'button',
          'dialog-secondary hq-machine-copy-btn',
          opts.copiedPid === o.pid ? t(zh, 'Copied', '已复制') : t(zh, 'Copy', '复制')
        );
        copyBtn.type = 'button';
        copyBtn.setAttribute('data-testid', 'hq-machine-orphan-copy-' + o.pid);
        copyBtn.onclick = function () {
          if (typeof opts.onCopyCommand === 'function') opts.onCopyCommand(o.command, o.pid);
        };
        head.appendChild(copyBtn);
        card.appendChild(head);

        card.appendChild(makeEl(doc, 'p', 'hq-machine-orphan-desc', o.description));
        card.appendChild(makeEl(doc, 'code', 'hq-machine-orphan-cmd', o.command));
        orphanSec.appendChild(card);
      });
      root.appendChild(orphanSec);
    }

    return root;
  }

  return {
    formatMem: formatMem,
    buildSparklinePoints: buildSparklinePoints,
    buildMachineSummary: buildMachineSummary,
    buildMachineCards: buildMachineCards,
    buildMachineTable: buildMachineTable,
    buildMachineOrphans: buildMachineOrphans,
    renderMachineView: renderMachineView,
  };
});
