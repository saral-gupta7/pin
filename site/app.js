// pin site: install card, table of contents, and a replay of the TUI printed on paper.
(() => {
  const $ = (s) => document.querySelector(s);
  const reduce = matchMedia("(prefers-reduced-motion: reduce)").matches;
  const esc = (s) => s.replace(/&/g, "&amp;").replace(/</g, "&lt;");

  // ---- install ------------------------------------------------------------------
  const cmd = $("#cmd"), copy = $("#copy");
  document.querySelectorAll(".way button").forEach((b) => {
    b.addEventListener("click", () => {
      document.querySelectorAll(".way button").forEach((x) => x.setAttribute("aria-pressed", x === b));
      cmd.textContent = b.dataset.cmd;
    });
  });
  copy.addEventListener("click", async () => {
    try { await navigator.clipboard.writeText(cmd.textContent); } catch (_) { /* ignore */ }
    copy.textContent = "copied";
    copy.classList.add("done");
    setTimeout(() => { copy.textContent = "copy"; copy.classList.remove("done"); }, 1600);
  });

  // ---- contents -----------------------------------------------------------------
  const OPS = [
    ["merge", "join PDFs into one, in the order you pick", "join, in order"],
    ["split", "break into single pages, chunks, or at page numbers", "pages, chunks, or at a page"],
    ["pages", "keep, remove or reorder pages", "keep, remove, reorder"],
    ["rotate", "turn pages 90° or 180°", "the sideways scan"],
    ["compress", "smaller files · lossless tidy or image downsampling", "lighter, for email"],
    ["lock", "add a password (AES-256)", "a password, AES-256"],
    ["unlock", "remove a password you know", "the password, removed"],
    ["watermark", "a quiet DRAFT or CONFIDENTIAL across pages", "DRAFT, quietly"],
    ["number", "page numbers in a corner or centred", "page 1 of 12"],
    ["images", "photos and scans → one PDF", "photos and scans, bound"],
    ["render", "pages → PNG / JPG, or pull out embedded images", "pages, as pictures"],
    ["layout", "2-up, 4-up or a fold-and-staple booklet", "2-up, 4-up, booklet"],
    ["info", "pages, paper size, metadata", "what's inside"],
  ];
  const ROMAN = ["i", "ii", "iii", "iv", "v", "vi", "vii", "viii", "ix", "x", "xi", "xii", "xiii"];
  $("#toc").innerHTML = OPS.map(([n, , what], i) =>
    `<li><span class="toc-n">${ROMAN[i]}.</span><span class="toc-name">${n}</span><span class="toc-dots"></span><span class="toc-what">${esc(what)}</span></li>`).join("");

  // ---- reveal -------------------------------------------------------------------
  const io = new IntersectionObserver((es) => es.forEach((e) => {
    if (e.isIntersecting) { e.target.classList.add("in"); io.unobserve(e.target); }
  }), { threshold: 0.12 });
  document.querySelectorAll(".install, .contents, .notes, .colophon").forEach((el) => { el.classList.add("reveal"); io.observe(el); });

  // ---- replay -------------------------------------------------------------------
  const W = 66, H = 18;
  const screen = $("#screen"), caption = $("#caption");
  const seg = (cls, text) => ({ cls, text });
  const len = (segs) => segs.reduce((n, s) => n + [...s.text].length, 0);
  const pad = (s, n) => s + " ".repeat(Math.max(0, n - [...s].length));
  const padL = (s, n) => " ".repeat(Math.max(0, n - [...s].length)) + s;
  const render = (lines) => {
    const out = [];
    for (let i = 0; i < H; i++) {
      const l = lines[i] || [];
      out.push(l.map((s) => s.cls ? `<span class="${s.cls}">${esc(s.text)}</span>` : esc(s.text)).join(""));
    }
    screen.innerHTML = out.join("\n");
  };
  const header = (op) => {
    const left = [seg("c-a", "●"), seg("", " "), seg("c-b", "pin")];
    if (op) left.push(seg("c-x", "  /  "), seg("c-m", op));
    const right = [seg("c-x", "pdfcpu v0.16.4"), seg("", " "), seg("c-ok", "✓")];
    return [...left, seg("", " ".repeat(Math.max(2, W - len(left) - len(right)))), ...right];
  };
  const help = (...pairs) => {
    const out = [];
    for (let i = 0; i < pairs.length; i += 2) {
      if (i) out.push(seg("c-x", "  ·  "));
      out.push(seg("c-f", pairs[i]), seg("c-x", " " + pairs[i + 1]));
    }
    return out;
  };
  const box = (content) => [
    [seg("box", "╭" + "─".repeat(W - 2) + "╮")],
    ...content.map((c) => [seg("box", "│ "), ...c, seg("", " ".repeat(Math.max(0, W - 4 - len(c)))), seg("box", " │")]),
    [seg("box", "╰" + "─".repeat(W - 2) + "╯")],
  ];
  const cmdLines = (argv) => {
    const words = argv.map((a, i) => [i === 0 ? "c-a" : a.startsWith("-") ? "c-m" : "c-f", a]);
    const lines = [[]]; let w = 0;
    for (const [cls, t] of words) {
      if (w && w + 1 + t.length > W - 4) { lines.push([]); w = 0; }
      if (w) { lines[lines.length - 1].push(seg("", " ")); w++; }
      lines[lines.length - 1].push(seg(cls, t)); w += t.length;
    }
    return lines;
  };
  const fill = (lines, footer) => { while (lines.length < H - 1) lines.push([]); lines[H - 1] = footer; return lines; };

  const home = (cursor, file) => {
    const l = [header(), []];
    if (file) l.push([seg("c-a", "▍ "), seg("c-b", file[0]), seg("c-x", "  " + file[1])], []);
    l.push([seg("c-b", "what are we doing today?")], []);
    const show = file ? OPS.slice(0, 10) : OPS.slice(0, 12);
    show.forEach(([n, d], i) => l.push(i === cursor
      ? [seg("c-a", "▸ "), seg("c-b", pad(n, 11)), seg("c-m", " " + d.slice(0, 48))]
      : [seg("", "  "), seg("c-f", pad(n, 11)), seg("c-x", " " + d.slice(0, 48))]));
    return fill(l, help("↑↓", "move", "type", "filter", "enter", "select", "q", "quit"));
  };

  const FILES = [["q3-report.pdf", "2.4 MB"], ["appendix.pdf", "640 KB"], ["invoice-0412.pdf", "88 KB"], ["scan-receipts.pdf", "3.1 MB"], ["thesis-final.pdf", "6.2 MB"]];
  const PREVIEW = [
    [["pages", "24"], ["paper", "A4 portrait"], ["size", "2.4 MB"], ["title", "Q3 report"]],
    [["pages", "7"], ["paper", "A4 portrait"], ["size", "640 KB"], ["title", "Appendix"]],
  ];
  const picker = (cursor, marks) => {
    const l = [header("merge"), [], [seg("c-b", "pick the PDFs to merge, in order"), seg("c-x", "  ~/docs")]];
    l.push([seg("c-m", `${marks.length} marked`), seg("c-x", marks.length < 2 ? " · need at least 2" : " · enter on a marked file to continue")], []);
    const side = PREVIEW[Math.min(cursor, 1)];
    FILES.forEach(([n, s], i) => {
      const m = marks.indexOf(i);
      const mark = m >= 0 ? seg("c-mk", String(m + 1) + " ") : seg("", "  ");
      const row = i === cursor
        ? [seg("c-a", "▸"), mark, seg("c-b", pad(n, 20)), seg("c-m", padL(s, 8))]
        : [seg("", " "), mark, seg("c-f", pad(n, 20)), seg("c-x", padL(s, 8))];
      row.push(seg("", "    "));
      if (i === 0) row.push(seg("c-a", "preview"));
      else if (side[i - 1]) row.push(seg("c-x", pad(side[i - 1][0], 7)), seg("c-f", side[i - 1][1]));
      l.push(row);
    });
    return fill(l, help("space", "mark", "enter", "mark · done", "←", "up a folder", "esc", "back"));
  };

  const formMerge = (onRun) => {
    const l = [header("merge"), [], [seg("c-b", "q3-report.pdf + appendix.pdf")], [],
      [seg(onRun ? "" : "c-a", onRun ? "  " : "▸ "), seg(onRun ? "c-m" : "c-f", pad("output", 14)), seg("c-x", "q3-report-merged.pdf")], [],
      [onRun ? seg("c-btn", "  run ▸  ") : seg("c-m", "[run ▸]"), seg("c-i", onRun ? "   enter to start" : "   leave empty for an automatic name")], [],
      ...box(cmdLines(["pdfcpu", "merge", "q3-report-merged.pdf", "q3-report.pdf", "appendix.pdf"]))];
    return fill(l, help("↑↓", "move", "←→", "change", "enter", "next / run", "esc", "back"));
  };

  const formNumber = (stage) => {
    const style = ["1", "1 / 12", "page 1", "page 1 of 12"];
    const sel = stage >= 1 ? 3 : 0;
    const choice = (opts, val, on) => opts.flatMap((o, i) => [...(i ? [seg("", "  ")] : []),
      ...(i === val ? (on ? [seg("c-a", "● "), seg("c-b", o)] : [seg("c-f", "● " + o)]) : [seg("c-x", "○ " + o)])]);
    const row = (k, v, on) => [seg(on ? "c-a" : "", on ? "▸ " : "  "), seg(on ? "c-f" : "c-m", pad(k, 14)), ...v];
    const pagesVal = stage >= 2 ? "2-" : "all";
    const l = [header("number"), [], [seg("c-b", "q3-report-merged.pdf"), seg("c-x", "  31 pages · A4 portrait · 2.9 MB")], [],
      row("style", choice(style, sel, stage <= 1), stage <= 1),
      row("where", choice(["bottom centre", "bottom right", "top right"], 0, false), false),
      row("pages", [seg(stage === 2 ? "c-b" : "c-f", pagesVal)], stage === 2),
      row("output", [seg("c-x", "q3-report-merged-numbered.pdf")], false), [],
      [stage === 3 ? seg("c-btn", "  run ▸  ") : seg("c-m", "[run ▸]"), seg("c-i", stage === 2 ? "   e.g. 2- to skip a cover page" : "")], [],
      ...box(cmdLines(["pdfcpu", "stamp", "add", "-p", pagesVal === "all" ? "1-" : pagesVal, "-mode", "text", "--", style[sel] === "page 1 of 12" ? "'page %p of %P'" : "%p", "'pos:bc, points:9'", "q3-report-merged.pdf", "…-numbered.pdf"]))];
    return fill(l, help("↑↓", "move", "←→", "change", "enter", "next / run", "esc", "back"));
  };

  const done = (op, saved, size, result, argv) => fill([header(op), [], [seg("c-ok", "✓ done"), seg("c-x", " in 38ms")], [],
    [seg("c-x", "saved   "), seg("c-b", saved)],
    [seg("c-x", "size    "), seg("c-f", size[0]), seg("c-x", " → "), seg("c-b", size[1])],
    [seg("c-x", "result  "), seg("c-f", result)], [],
    ...box(cmdLines(argv))], help("o", "open", "n", "next op", "c", "copy cmd", "r", "again", "q", "quit"));

  const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
  const say = (s) => {
    caption.classList.add("out");
    setTimeout(() => { caption.textContent = s; caption.classList.remove("out"); }, 300);
  };

  async function loop() {
    const merged = done("merge", "~/docs/q3-report-merged.pdf", ["3.0 MB", "2.9 MB"], "31 pages · A4 portrait · 2.9 MB",
      ["pdfcpu", "merge", "q3-report-merged.pdf", "q3-report.pdf", "appendix.pdf"]);
    if (reduce) { render(merged); return; }
    for (;;) {
      say("Pick a job. Or just start typing.");
      render(home(0)); await sleep(1700);
      say("Mark the files with space, in the order you want.");
      render(picker(0, [])); await sleep(900);
      render(picker(0, [0])); await sleep(700);
      render(picker(1, [0])); await sleep(700);
      render(picker(1, [0, 1])); await sleep(1300);
      say("The command is written for you, as you choose.");
      render(formMerge(false)); await sleep(1500);
      render(formMerge(true)); await sleep(1200);
      say("Done in a blink. The originals stay put.");
      render(merged); await sleep(2600);
      say("Then press n, and number the pages.");
      render(home(8, ["q3-report-merged.pdf", "31 pages · A4 portrait · 2.9 MB"])); await sleep(1500);
      render(formNumber(0)); await sleep(900);
      render(formNumber(1)); await sleep(1100);
      say("Skip the cover with 2-. The rest is quiet.");
      render(formNumber(2)); await sleep(1500);
      render(formNumber(3)); await sleep(1100);
      say("page 1 of 31, at the bottom of every page.");
      render(done("number", "~/docs/q3-report-merged-numbered.pdf", ["2.9 MB", "2.9 MB"], "31 pages · A4 portrait · 2.9 MB",
        ["pdfcpu", "stamp", "add", "-p", "2-", "-mode", "text", "--", "'page %p of %P'", "'pos:bc'", "q3-report-merged.pdf", "…-numbered.pdf"]));
      await sleep(3400);
    }
  }
  render(home(0));
  const so = new IntersectionObserver((es) => { if (es[0].isIntersecting) { so.disconnect(); loop(); } });
  so.observe(screen);
})();
