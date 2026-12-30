// SignScore playground: engine picker, gloss editor, WASM signer,
// dictionary lookup, and the gaps panel (signer baiting -- the missing
// things are the point). All validation/rendering happens in the Go
// core compiled to WASM (signEvaluate/signFrame); this file only
// moves data around and refuses to fake anything the core rejects.
"use strict";

const $ = (id) => document.getElementById(id);
const esc = (v) => String(v).replace(/[&<>"']/g, (c) =>
  ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

// Per-engine wiring: demo sentence, render lexicon (schematic poses
// the rig can animate; "" = built-in demo lexicon of placeholder
// movements), lookup lexicon (the signscore dictionary for this
// language), and the named missing things for the gaps panel.
const CONFIG = {
  ase: {
    // Sample uses high-frequency documented signs only (ASL-LEX 2.0
    // frequency ratings); every token renders from the generated
    // ASL render lexicon. A Go test pins this against the dictionary.
    demo: "# lang: asl\nHELLO IX(b) | [? HOW IX(b) ] || IX(1) DEAF-1 YES | IX(1) WANT-2 LEARN | THANK-YOU",
    render: "lexicon-render/asl.json", lookup: "lexicon/signscore-asl.json",
    gaps: (ctx) => [
      ctx.documented + " documented entries (" + ctx.imported +
        " documented-from-database via ASL-LEX 2.0 import, Sehyr et al. 2021 / Caselli et al. 2017, CC BY-NC 4.0 adopted), " +
        ctx.validated + " signer-validated — schematic poses, none is a validated form",
      "Orientation (palm/finger direction) is not in ASL-LEX — poses use neutral orientation, flagged per entry",
      "Conversation-1 name signs: whose names NAME-SIGN-A and NAME-SIGN-B are is unresolved",
      "ASL-LEX reference videos are © ASL-LEX.org — linked, never copied",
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
    // Complete small language: every documented entry renders
    // schematically (generated poses, CC BY-SA dictionary text).
    demo: "# lang: lpsl\nSOWELI NI(a) PAN NI(b) MOKU | MI LUKA | SINA PONA | [? SINA LUKIN MUN ]",
    render: "lexicon-render/lukapona.json", lookup: "lexicon/signscore-lukapona.json",
    gaps: (ctx) => [
      ctx.documented + " documented entries, " + ctx.validated +
        " signer-validated — every documented entry renders schematically; none is a validated form",
      "Dictionary itself warns it may be misleading or lack nuance — entries are medium confidence",
      "JELO/SELI (handshape only), SOKO (empty row) and KU/PU (fingerspelled only) have no documented form — neutral placeholder poses, flagged",
      "Per-sign videos are linked, not copied (media licences vary per file); dictionary text CC BY-SA 3.0+",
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
    // Sample uses only documented Dutch glosses (plus IK/JIJ/IX
    // pointing): every token renders from the generated NGT render
    // lexicon. A Go test pins this against the dictionary.
    demo: "# lang: ngt\nHALLO JIJ | IK WILLEN LEREN | [wh JIJ NAAM WAT ] || NU OCHTEND | MORGEN WEEKEND | IX(a) GEVEN(a>1) | JA",
    render: "lexicon-render/ngt.json", lookup: "lexicon/signscore-ngt.json",
    gaps: (ctx) => [
      ctx.documented + " documented entries, " + ctx.validated +
        " signer-validated — every documented entry renders schematically; none is a validated form",
      "Fingerspelling #L (page not public) and #R (gloss does not exist) are not documented — L/R render only as borrowed French-tradition/ASL fallbacks, with a warning, until NGT evidence confirms",
      "VANDAAG and NACHT have no public production page yet; self-introduction pattern unattested",
      "Variant/citation forms are open for most entries — the signer shows one documented candidate, the dictionary keeps all of them",
      "Palm orientation is not encoded — #H/#N/#U differ by orientation the rig only partly shows",
    ],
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

let engines = [], engine = null, renderLexText = "", renderLex = null, lookupLex = null, selectedGloss = null;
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
  // Collapse the per-gloss placeholder warnings into one line: with
  // a real sample they would otherwise bury every other message.
  // The honesty stays; the wall of identical boxes goes.
  const warnings = res.warnings || [];
  const placeholder = warnings.filter((w) => w.endsWith(": placeholder movement"))
    .map((w) => w.slice(0, -": placeholder movement".length));
  const rest = warnings.filter((w) => !w.endsWith(": placeholder movement"));
  if (placeholder.length) {
    const d = document.createElement("div");
    d.className = "warning";
    d.textContent = "⚠ placeholder movement (not validated forms): " + placeholder.join(", ");
    box.appendChild(d);
  }
  for (const w of rest) {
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
// The dictionary shows EVERYTHING documented for an entry -- note,
// every candidate with its source, provenance, confidence -- not a
// summary. Ambiguity is data; hiding it in the UI would silently
// resolve it. All entry text is inserted via textContent/esc():
// dictionary data is never trusted as HTML.

function badge(text, cls) {
  const b = document.createElement("span");
  b.className = "badge " + cls;
  b.textContent = text;
  return b;
}

function entryBadges(e) {
  const out = [];
  if (e.placeholder) out.push(badge("placeholder form", "warn"));
  out.push(e.validated ? badge("signer-validated", "ok") : badge("not validated", "warn"));
  if (e.confidence) out.push(badge("confidence: " + e.confidence, "info"));
  return out;
}

// renderEntryFor: the schematic signer entry for a dictionary gloss,
// following the same resolution as the Go core (a pointing shorthand
// with its own entry wins, else the pointing gloss entry).
function renderEntryFor(gloss) {
  if (!renderLex || !renderLex.entries) return null;
  if (renderLex.entries[gloss]) return renderLex.entries[gloss];
  if (engine.pointing_shorthands && engine.pointing_shorthands[gloss]) {
    return renderLex.entries[engine.pointing_gloss] || null;
  }
  return null;
}

// tokenFor: the written token that loads this gloss into the editor.
// Dictionary glosses are already token-shaped (#H, 10, GAAN-NAAR);
// pointing entries get a locus so the point has somewhere to go.
function tokenFor(gloss) {
  if (gloss === engine.pointing_gloss) return gloss + "(2)";
  return gloss;
}

function showInSigner(gloss) {
  $("text").value = "# lang: " + engine.code + "\n" + tokenFor(gloss);
  evaluate();
  if (evalResult) {
    playing = true;
    lastFrame = 0;
    $("play").textContent = "⏸ Pause";
    requestAnimationFrame(tick);
  }
  $("stage").scrollIntoView({ block: "nearest", behavior: "smooth" });
}

function entrySearchText(gloss, e) {
  const parts = [gloss, e.note || "", e.source || "", e.provenance || "",
    e.full_form || "", (e.variants || []).join(" ")];
  for (const c of e.candidates || []) parts.push(c.form || "", c.source || "");
  return parts.join("\n").toUpperCase();
}

function renderDict() {
  const list = $("dictlist"), detail = $("dictdetail");
  list.innerHTML = ""; detail.innerHTML = ""; selectedGloss = null;
  if (!lookupLex) {
    $("dictstatus").textContent = "No dictionary shipped for this language yet — that gap is listed on the left.";
    return;
  }
  const entries = lookupLex.entries || {};
  const keys = Object.keys(entries).sort();
  if (keys.length === 0) {
    $("dictstatus").innerHTML = "This dictionary is <strong>deliberately empty</strong>: " +
      esc(lookupLex.note || "entries await signer authorship.");
    return;
  }
  const renderable = keys.filter((k) => renderEntryFor(k)).length;
  const fallbackRender = renderLex && renderLex.entries
    ? Object.keys(renderLex.entries).filter((k) =>
        renderLex.entries[k].fallback && !entries[k]).sort() : [];
  $("dictstatus").textContent = keys.length + " documented entries · " +
    keys.filter((k) => entries[k].validated).length + " signer-validated · " +
    keys.filter((k) => entries[k].placeholder).length + " placeholder forms · " +
    renderable + " renderable in the signer" +
    (fallbackRender.length
      ? " · " + fallbackRender.length + " borrowed fallback letters (" +
        fallbackRender.join("/") + ", not documented, not in this dictionary)"
      : "");
  const imported = keys.filter((k) => entries[k].asl_lex).length;
  if (imported) {
    $("dictstatus").textContent += " · " + imported +
      " documented-from-database (ASL-LEX 2.0, CC BY-NC 4.0 adopted; cite Sehyr et al. 2021 + Caselli et al. 2017)";
  }
  const q = $("dictsearch").value.trim().toUpperCase();
  let shown = 0, matched = 0;
  const CAP = 200; // keep the list usable at database scale (ASL: 2,730)
  for (const k of keys) {
    if (q && !entrySearchText(k, entries[k]).includes(q)) continue;
    matched++;
    if (shown >= CAP) continue;
    shown++;
    const b = document.createElement("button");
    b.textContent = k;
    b.dataset.gloss = k;
    b.setAttribute("aria-pressed", "false");
    b.setAttribute("aria-label", k + (entries[k].validated
      ? ", signer-validated" : ", not validated") +
      (renderEntryFor(k) ? ", renderable in signer" : ", dictionary only"));
    b.onclick = () => showEntry(k, entries[k]);
    list.appendChild(b);
  }
  if (matched > shown) {
    const d = document.createElement("div");
    d.className = "dictnone";
    d.textContent = "Showing first " + shown + " of " + matched +
      " matches — refine the search to narrow the list.";
    list.appendChild(d);
  }
  if (q && matched === 0) {
    const d = document.createElement("div");
    d.className = "dictnone";
    d.textContent = "No entry matches “" + $("dictsearch").value.trim() + "” in gloss, note, candidates or source.";
    list.appendChild(d);
  }
}

function detailField(dl, label, value) {
  if (value === undefined || value === null || value === "" ||
      (Array.isArray(value) && value.length === 0)) return;
  const dt = document.createElement("dt");
  dt.textContent = label;
  const dd = document.createElement("dd");
  dd.textContent = Array.isArray(value) ? value.join(", ") : String(value);
  dl.append(dt, dd);
}

function showEntry(gloss, e) {
  selectedGloss = gloss;
  for (const b of $("dictlist").querySelectorAll("button")) {
    const on = b.dataset.gloss === gloss;
    b.classList.toggle("selected", on);
    b.setAttribute("aria-pressed", on ? "true" : "false");
  }
  const box = $("dictdetail");
  box.innerHTML = "";
  const h = document.createElement("h3");
  h.textContent = gloss;
  box.appendChild(h);
  const badges = document.createElement("p");
  badges.className = "badges";
  for (const b of entryBadges(e)) badges.append(b, " ");
  box.appendChild(badges);

  const render = renderEntryFor(gloss);
  const showBtn = document.createElement("button");
  showBtn.className = "primary";
  showBtn.textContent = render ? "▶ Show in signer" : "▶ Try in signer (no render entry)";
  showBtn.onclick = () => showInSigner(gloss);
  box.appendChild(showBtn);

  const dl = document.createElement("dl");
  detailField(dl, "Render in signer", render
    ? "schematic display form available (" + (render.poses || []).length +
      " keyframes, placeholder: " + !!render.placeholder +
      ", validated: " + !!render.validated + ")"
    : "none — dictionary-only entry; the signer will refuse this gloss rather than invent a form");
  if (render) {
    detailField(dl, "Signer display form (full_form)", render.full_form);
    detailField(dl, "Signer derivation note", render.note);
    detailField(dl, "Signer variants", render.variants);
  }
  detailField(dl, "Note", e.note);
  detailField(dl, "Handshape", typeof e.handshape === "string"
    ? e.handshape : (e.handshape ? JSON.stringify(e.handshape) : ""));
  detailField(dl, "Full form", e.full_form || e.form);
  detailField(dl, "Variants", e.variants);
  detailField(dl, "Confidence", e.confidence);
  detailField(dl, "Placeholder", String(!!e.placeholder));
  detailField(dl, "Signer-validated", String(!!e.validated));
  detailField(dl, "Signer", e.signer);
  detailField(dl, "Provenance", e.provenance);
  detailField(dl, "Source", e.source);
  detailField(dl, "Poses in dictionary entry", e.poses
    ? e.poses.length + " schematic keyframes" : "");
  // Anything else the entry carries, shown rather than dropped.
  const known = new Set(["note", "handshape", "full_form", "form", "variants",
    "confidence", "placeholder", "validated", "signer", "provenance",
    "source", "poses", "candidates"]);
  for (const k of Object.keys(e).sort()) {
    if (!known.has(k)) {
      detailField(dl, k, typeof e[k] === "object" ? JSON.stringify(e[k]) : e[k]);
    }
  }
  box.appendChild(dl);

  if (e.candidates && e.candidates.length) {
    const ch = document.createElement("h4");
    ch.textContent = "Candidates (" + e.candidates.length +
      ") — ambiguity kept, not resolved";
    box.appendChild(ch);
    const ul = document.createElement("ul");
    ul.className = "candidates";
    for (const c of e.candidates) {
      const li = document.createElement("li");
      const form = document.createElement("div");
      form.textContent = c.form || "";
      li.appendChild(form);
      if (c.source) {
        const src = document.createElement("div");
        src.className = "candsource";
        src.textContent = "Source: " + c.source;
        li.appendChild(src);
      }
      ul.appendChild(li);
    }
    box.appendChild(ul);
  }
}

// alphabetCounts: documented vs borrowed-fallback letters. Fallback
// letters render (with an engine warning) but are never documented.
function alphabetCounts() {
  const alpha = engine.manual_alphabet || {};
  const letters = Object.keys(alpha);
  const fallback = letters.filter((l) => alpha[l].fallback);
  return { total: letters.length, fallback,
           documented: letters.length - fallback.length,
           charset: (engine.fingerspelling_charset || "").length };
}

// ---- gaps panel ---------------------------------------------------

function renderGaps() {
  const cfg = CONFIG[engine.code] || { gaps: [] };
  let documented = 0, validated = 0, empty = 0, imported = 0;
  // Counters cover the shipped lookup lexica of all engines, loaded lazily:
  // the current engine's numbers are exact; the totals line uses them too.
  if (lookupLex) {
    const es = Object.values(lookupLex.entries || {});
    documented = es.length;
    validated = es.filter((e) => e.validated).length;
    imported = es.filter((e) => e.asl_lex).length;
    if (documented === 0) empty = 1;
  }
  const ac = alphabetCounts();
  const alphaText = ac.fallback.length
    ? ac.documented + " documented + " + ac.fallback.length + " fallback / " +
      ac.total + " codified"
    : ac.total + "/" + (ac.charset || "–");
  $("counters").innerHTML =
    "<span><b>" + documented + "</b><br>documented entries (" + engine.acronym + ")</span>" +
    "<span><b>" + validated + "</b><br>signer-validated</span>" +
    "<span><b>" + alphaText + "</b><br>alphabet letters" +
      (ac.fallback.length ? " (fallback: " + ac.fallback.sort().join("/") +
        ", not documented)" : " codified") + "</span>" +
    "<span><b>" + (engine.fingerspelling_hands || "?") + "</b><br>fingerspelling hand(s)</span>";
  const gaps = typeof cfg.gaps === "function"
    ? cfg.gaps({ documented, validated, imported, engine }) : cfg.gaps;
  $("gaplist").innerHTML = gaps.map((g) => "<li>" + esc(g) + "</li>").join("") +
    "<li>Scope semantics for every engine are <em>schematic-unvalidated</em> until a signer or grammar source codifies them</li>";
}

// ---- engine switching ----------------------------------------------

async function selectEngine(code) {
  engine = engines.find((e) => e.code === code);
  const cfg = CONFIG[code] || { demo: "", render: "", lookup: "", gaps: [] };
  $("enginestatus").innerHTML =
    "<strong>" + esc(engine.acronym) + "</strong> · " + esc(engine.name) +
    " · gloss language: " + esc(engine.gloss_language) +
    " · fingerspelling: " + (engine.fingerspelling_hands || "?") + "-handed" +
    (engine.name_sign_convention ? " · name signs: " + engine.name_sign_convention : "") +
    "<br><span class='badge warn'>engine status: " + esc(engine.status) + "</span>" +
    (engine.manual_alphabet && Object.keys(engine.manual_alphabet).length
      ? " <span class='badge info'>manual alphabet: " +
        (alphabetCounts().fallback.length
          ? alphabetCounts().documented + " documented + " +
            alphabetCounts().fallback.length + " fallback / " +
            alphabetCounts().total + " codified letters"
          : alphabetCounts().total + "/" +
            (engine.fingerspelling_charset || "").length + " letters codified") +
        "</span>"
      : " <span class='badge warn'>no manual alphabet codified</span>");
  $("text").value = cfg.demo;
  renderLexText = cfg.render ? await fetchText(cfg.render) : "";
  renderLex = null;
  if (renderLexText) {
    try { renderLex = JSON.parse(renderLexText); } catch (e) { renderLex = null; }
  }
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
  // Deep link: #<engine-code> or #<engine-code>:<GLOSS> opens that
  // engine (and dictionary entry), e.g. #ase:WATER, #dse:GEVEN.
  const hash = decodeURIComponent(location.hash.replace(/^#/, ""));
  const [hashCode, hashGloss] = hash.split(":");
  const initial = engines.some((e) => e.code === hashCode) ? hashCode : "lpsl";
  sel.value = initial;
  await selectEngine(initial);
  if (hashGloss && lookupLex && lookupLex.entries[hashGloss]) {
    $("dictsearch").value = hashGloss;
    renderDict();
    showEntry(hashGloss, lookupLex.entries[hashGloss]);
  }
}

boot().catch((e) => {
  $("messages").innerHTML = "<div class='error'>failed to start: " + e + "</div>";
});
