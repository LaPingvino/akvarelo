// SignScore playground: engine picker, gloss editor, WASM signer,
// dictionary lookup, and the gaps panel (signer baiting -- the missing
// things are the point). All validation/rendering happens in the Go
// core compiled to WASM (signEvaluate/signFrame); this file only
// moves data around and refuses to fake anything the core rejects.
"use strict";

const $ = (id) => document.getElementById(id);

// Per-engine wiring: demo sentence, render lexicon (schematic poses
// the rig can animate; "" = built-in demo lexicon of placeholder
// movements), lookup lexicon (the signscore dictionary for this
// language), and the named missing things for the gaps panel.
const CONFIG = {
  ase: {
    demo: "# lang: asl\nHELLO IX(b) [? HOW IX(b) ] || [rs:b FINE NAME-SIGN-B^hs:v NAME IX(s) ] || NAME-SIGN-A^hs:thumb || [? IX(b) DEAF ] || IX(s) DEAF YES || [rs:b NICE MEET IX(s) ] || GOODBYE IX(b)",
    render: "lexicon-render/asl-schematic.json", lookup: "lexicon/signscore-asl.json",
    gaps: [
      "Conversation-1 name signs: whose names NAME-SIGN-A and NAME-SIGN-B are is unresolved",
      "Manual alphabet letters M and N are near-identical on the rig",
      "Palm orientation is not encoded yet — same handshape, different palm, different sign",
    ],
  },
  bfi: {
    demo: "# lang: bsl\nrh:HELLO IX(b) [? IX(a) GIVE(a>b)^arc^toward BOOK~ ] | THANK-YOU",
    render: "", lookup: "lexicon/signscore-bsl.json",
    gaps: [
      "The BSL lexicon is empty — every BSL entry is missing until a signer authors it",
      "Two-handed manual alphabet: not codified (a different mechanism; not faked one-handed)",
      "BSL SignBank forms are linked, never copied — its terms are non-commercial",
    ],
  },
  lpsl: {
    demo: "# lang: lpsl\nSOWELI NI(a) PAN NI(b) MOKU",
    render: "lexicon-render/lukapona.json", lookup: "lexicon/signscore-lukapona.json",
    gaps: [
      "143 documented entries, none signer-validated yet",
      "Only 10 entries have schematic poses so far — the other 133 are dictionary-only",
      "Per-sign videos are linked, not copied (media licences vary per file)",
    ],
  },
  sgnu: {
    demo: "# lang: sgnu\nMI LERNAS LINGVON",
    render: "lexicon-render/signuno.json", lookup: "lexicon/signscore-signuno.json",
    gaps: [
      "Handshape letters l, g and S are undocumented in the checked sources — uncodified",
      "Only the documented subset of the Signuno dictionary is in",
      "Signuno itself states no licence — entries are worked from the GPL-2.0 learning site, credited",
    ],
  },
  dse: {
    demo: "# lang: ngt\nHELLO IX(b) [? IX(a) GIVE(a>b) ] | THANK-YOU",
    render: "", lookup: "lexicon/signscore-ngt.json",
    gaps: ["One documented entry (NOT) — the rest of the NGT dictionary is missing here"],
  },
  psr: {
    demo: "# lang: lgp\nHELLO IX(b) THANK-YOU",
    render: "", lookup: "lexicon/signscore-lgp.json",
    gaps: ["Three documented entries — LGP sources are ask-first, so growth is slow on purpose"],
  },
  bzs: {
    demo: "# lang: libras\nHELLO IX(b) THANK-YOU",
    render: "", lookup: "lexicon/signscore-libras.json",
    gaps: ["Four documented entries — most of Libras is missing here"],
  },
  sfb: {
    demo: "# lang: lsfb\nHELLO IX(b) THANK-YOU",
    render: "", lookup: "lexicon/signscore-lsfb.json",
    gaps: [
      "The LSFB lexicon is empty — signer authorship pending",
      "Lex-LSFB / Corpus LSFB are CC BY-NC-SA — credited, never bulk-imported",
    ],
  },
  ils: {
    demo: "# lang: ils\nHELLO IX(b) THANK-YOU",
    render: "", lookup: "",
    gaps: ["No dictionary shipped for International Sign yet — engine frame only"],
  },
};

let engines = [], engine = null, renderLexText = "", lookupLex = null;
let evalResult = null, elapsed = 0, playing = false, lastFrame = 0;

async function fetchText(url) {
  const r = await fetch(url);
  if (!r.ok) throw new Error(url + ": " + r.status);
  return r.text();
}

function showMessages(res) {
  const box = $("messages");
  box.innerHTML = "";
  if (!res) return;
  if (!res.ok) {
    const d = document.createElement("div");
    d.className = "error";
    d.textContent = res.error;
    box.appendChild(d);
    return;
  }
  for (const w of res.warnings || []) {
    const d = document.createElement("div");
    d.className = "warning";
    d.textContent = "⚠ " + w;
    box.appendChild(d);
  }
}

function evaluate() {
  const text = $("text").value;
  let res;
  try {
    res = JSON.parse(window.signEvaluate(text, renderLexText));
  } catch (e) {
    res = { ok: false, error: String(e) };
  }
  evalResult = res.ok ? res : null;
  showMessages(res);
  elapsed = 0;
  draw();
  updateTransport();
}

function draw() {
  if (!evalResult) { $("stage").innerHTML = ""; $("caption").textContent = ""; return; }
  const t = Math.min(elapsed, Math.max(0, evalResult.duration - 0.001));
  let res;
  try {
    res = JSON.parse(window.signFrame($("text").value, renderLexText, t, $("hints").checked));
  } catch (e) {
    res = { ok: false, error: String(e) };
  }
  if (res.ok) {
    $("stage").innerHTML = res.svg;
    const seg = (evalResult.segments || []).find((s) => t >= s.start && t < s.start + s.dur);
    $("caption").textContent = seg ? (seg.letter ? "FS · " + seg.letter : seg.gloss) : "";
  }
  updateTransport();
}

function updateTransport() {
  $("transport").textContent = evalResult
    ? elapsed.toFixed(2) + "s / " + evalResult.duration.toFixed(2) + "s · " +
      (evalResult.segments || []).length + " segments · " + evalResult.acronym +
      " engine (" + evalResult.status + ")"
    : "not evaluated";
}

function tick(ts) {
  if (!playing || !evalResult) return;
  if (lastFrame) {
    elapsed += (ts - lastFrame) / 1000;
    if (elapsed >= evalResult.duration) { elapsed = evalResult.duration; playing = false; $("play").textContent = "▶ Play"; }
    draw();
  }
  lastFrame = ts;
  if (playing) requestAnimationFrame(tick);
}

// ---- dictionary -------------------------------------------------

function entryBadges(e) {
  const out = [];
  if (e.placeholder) out.push('<span class="badge warn">placeholder form</span>');
  out.push(e.validated ? '<span class="badge ok">signer-validated</span>' : '<span class="badge warn">not validated</span>');
  if (e.confidence) out.push('<span class="badge info">confidence: ' + e.confidence + "</span>");
  return out.join(" ");
}

function renderDict() {
  const list = $("dictlist"), detail = $("dictdetail");
  list.innerHTML = ""; detail.innerHTML = "";
  if (!lookupLex) {
    $("dictstatus").textContent = "No dictionary shipped for this language yet — that gap is listed on the left.";
    return;
  }
  const entries = lookupLex.entries || {};
  const keys = Object.keys(entries).sort();
  if (keys.length === 0) {
    $("dictstatus").innerHTML = "This dictionary is <strong>deliberately empty</strong>: " +
      (lookupLex.note || "entries await signer authorship.");
    return;
  }
  $("dictstatus").textContent = keys.length + " documented entries · " +
    keys.filter((k) => entries[k].validated).length + " signer-validated · " +
    keys.filter((k) => entries[k].placeholder).length + " placeholder forms";
  const q = $("dictsearch").value.trim().toUpperCase();
  for (const k of keys) {
    if (q && !k.includes(q)) continue;
    const b = document.createElement("button");
    b.textContent = k;
    b.onclick = () => showEntry(k, entries[k]);
    list.appendChild(b);
  }
}

function showEntry(gloss, e) {
  const fields = [
    ["Handshape", typeof e.handshape === "string" ? e.handshape : (e.handshape ? JSON.stringify(e.handshape) : "")],
    ["Full form", e.full_form || e.form || ""],
    ["Source", e.source || ""],
    ["Note", e.note || ""],
    ["Variants", (e.variants || []).join(", ")],
    ["Poses", e.poses ? e.poses.length + " schematic keyframes (in the render lexicon)" : "none — dictionary-only entry"],
  ];
  $("dictdetail").innerHTML = "<h3 style='margin:4px 0'>" + gloss + "</h3>" + entryBadges(e) +
    fields.filter(([, v]) => v).map(([k, v]) => "<dt>" + k + "</dt><dd>" + v + "</dd>").join("");
}

// ---- gaps panel ---------------------------------------------------

function renderGaps() {
  const cfg = CONFIG[engine.code] || { gaps: [] };
  let documented = 0, validated = 0, empty = 0;
  // Counters cover the shipped lookup lexica of all engines, loaded lazily:
  // the current engine's numbers are exact; the totals line uses them too.
  if (lookupLex) {
    const es = Object.values(lookupLex.entries || {});
    documented = es.length;
    validated = es.filter((e) => e.validated).length;
    if (documented === 0) empty = 1;
  }
  const alpha = engine.manual_alphabet ? Object.keys(engine.manual_alphabet).length : 0;
  const charset = (engine.fingerspelling_charset || "").length;
  $("counters").innerHTML =
    "<span><b>" + documented + "</b><br>documented entries (" + engine.acronym + ")</span>" +
    "<span><b>" + validated + "</b><br>signer-validated</span>" +
    "<span><b>" + alpha + "/" + (charset || "–") + "</b><br>alphabet letters codified</span>" +
    "<span><b>" + (engine.fingerspelling_hands || "?") + "</b><br>fingerspelling hand(s)</span>";
  $("gaplist").innerHTML = cfg.gaps.map((g) => "<li>" + g + "</li>").join("") +
    "<li>Scope semantics for every engine are <em>schematic-unvalidated</em> until a signer or grammar source codifies them</li>";
}

// ---- engine switching ----------------------------------------------

async function selectEngine(code) {
  engine = engines.find((e) => e.code === code);
  const cfg = CONFIG[code] || { demo: "", render: "", lookup: "", gaps: [] };
  $("enginestatus").innerHTML =
    "<strong>" + engine.acronym + "</strong> · " + engine.name +
    " · gloss language: " + engine.gloss_language +
    " · fingerspelling: " + (engine.fingerspelling_hands || "?") + "-handed" +
    (engine.name_sign_convention ? " · name signs: " + engine.name_sign_convention : "") +
    "<br><span class='badge warn'>engine status: " + engine.status + "</span>" +
    (engine.manual_alphabet && Object.keys(engine.manual_alphabet).length
      ? " <span class='badge info'>manual alphabet codified</span>"
      : " <span class='badge warn'>no manual alphabet codified</span>");
  $("text").value = cfg.demo;
  renderLexText = cfg.render ? await fetchText(cfg.render) : "";
  lookupLex = null;
  if (cfg.lookup) {
    try { lookupLex = JSON.parse(await fetchText(cfg.lookup)); } catch (e) { lookupLex = null; }
  }
  playing = false; $("play").textContent = "▶ Play";
  renderDict();
  renderGaps();
  evaluate();
}

async function boot() {
  const go = new Go();
  const result = await WebAssembly.instantiateStreaming(fetch("sign.wasm"), go.importObject);
  go.run(result.instance);
  engines = JSON.parse(window.signEngines()).engines.filter((e) => e.code !== "und" && e.code !== "demo");
  const sel = $("engine");
  for (const e of engines) {
    const o = document.createElement("option");
    o.value = e.code;
    o.textContent = e.acronym + " — " + e.name;
    sel.appendChild(o);
  }
  sel.onchange = () => selectEngine(sel.value);
  $("text").addEventListener("input", () => { playing = false; $("play").textContent = "▶ Play"; evaluate(); });
  $("hints").addEventListener("change", draw);
  $("dictsearch").addEventListener("input", renderDict);
  $("play").onclick = () => {
    if (!evalResult) return;
    playing = !playing;
    if (elapsed >= evalResult.duration) elapsed = 0;
    lastFrame = 0;
    $("play").textContent = playing ? "⏸ Pause" : "▶ Play";
    if (playing) requestAnimationFrame(tick);
  };
  $("back").onclick = () => { elapsed = Math.max(0, elapsed - 1 / 24); draw(); };
  $("fwd").onclick = () => { elapsed = Math.min(evalResult ? evalResult.duration : 0, elapsed + 1 / 24); draw(); };
  sel.value = "lpsl";
  await selectEngine("lpsl");
}

boot().catch((e) => {
  $("messages").innerHTML = "<div class='error'>failed to start: " + e + "</div>";
});
