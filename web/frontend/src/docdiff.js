// A document's revision read as the rendered document with its edits marked,
// as a reviewer reads tracked changes, rather than as lines of its source: a
// one-word edit to a paragraph Markdown wrote on one line is that word.

// Blocks compared as units. A list item holding a nested list is its own text
// alone; the nested items are units of their own.
const UNIT = "p,h1,h2,h3,h4,h5,h6,li,pre,tr,summary,dt,dd";
const NESTED = UNIT + ",ul,ol,table,blockquote,details,dl";
// Drawn from their text after this, so an edit inside one must not add to it.
const ATOMIC = ".math-tex";

function ownTextNodes(el) {
  const out = [];
  const walk = el.ownerDocument.createTreeWalker(el, NodeFilter.SHOW_TEXT);
  for (let n = walk.nextNode(); n; n = walk.nextNode()) if (n.parentElement.closest(UNIT) === el) out.push(n);
  return out;
}

function units(doc) {
  const out = [];
  for (const el of doc.body.querySelectorAll(UNIT)) {
    const text = ownTextNodes(el).map((n) => n.data).join("");
    const key = text.replace(/\s+/g, " ").trim();
    if (key) out.push({ el, text, key: el.localName + "\0" + key });
  }
  return out;
}

// align is the LCS alignment of a and b by eq: [i, j] pairs, -1 on the side
// an element is missing from.
function align(a, b, eq) {
  const n = a.length;
  const m = b.length;
  const dp = Array.from({ length: n + 1 }, () => new Uint32Array(m + 1));
  for (let i = n - 1; i >= 0; i--) for (let j = m - 1; j >= 0; j--) dp[i][j] = eq(a[i], b[j]) ? dp[i + 1][j + 1] + 1 : Math.max(dp[i + 1][j], dp[i][j + 1]);
  const out = [];
  let i = 0;
  let j = 0;
  while (i < n || j < m) {
    if (i < n && j < m && eq(a[i], b[j])) out.push([i++, j++]);
    else if (i < n && (j === m || dp[i + 1][j] >= dp[i][j + 1])) out.push([i++, -1]);
    else out.push([-1, j++]);
  }
  return out;
}

const tokens = (s) => s.match(/[\p{L}\p{N}_]+|\s+|./gsu) || [];
const MAX_TOKENS = 1500;

// wordOps is how b's text came from a's: [kind, text], kind "=", "-" or "+".
// A short run kept between two edits goes into both, so a reworded phrase
// reads as the old phrase struck and the new one, not word by word.
function wordOps(a, b) {
  const x = tokens(a);
  const y = tokens(b);
  if (x.length > MAX_TOKENS || y.length > MAX_TOKENS) return [["-", a], ["+", b]];
  const raw = align(x, y, (p, q) => p === q).map(([i, j]) => (i < 0 ? ["+", y[j]] : j < 0 ? ["-", x[i]] : ["=", x[i]]));
  const merged = [];
  for (const op of raw) {
    const last = merged[merged.length - 1];
    if (last && last[0] === op[0]) last[1] += op[1];
    else merged.push([...op]);
  }
  const out = [];
  let del = "";
  let ins = "";
  const flush = () => {
    if (del) out.push(["-", del]);
    if (ins) out.push(["+", ins]);
    del = ins = "";
  };
  merged.forEach(([k, s], i) => {
    const between = i > 0 && i < merged.length - 1 && (del || ins);
    if (k === "=" && between && /^\s*\S{0,3}\s*$/.test(s)) {
      del += s;
      ins += s;
    } else if (k === "=") {
      flush();
      out.push([k, s]);
    } else if (k === "-") del += s;
    else ins += s;
  });
  flush();
  return out;
}

function similarity(ops) {
  let same = 0;
  let all = 0;
  for (const [k, s] of ops) {
    const n = s.replace(/\s+/g, "").length;
    all += k === "=" ? 2 * n : n;
    if (k === "=") same += 2 * n;
  }
  return all ? same / all : 1;
}

// markWords marks ops on el, whose own text is the ops' "=" and "+" text:
// what was added wrapped in <ins>, what went in a <del> where it stood.
function markWords(el, ops) {
  const doc = el.ownerDocument;
  const nodes = ownTextNodes(el);
  let ni = 0;
  let off = 0;
  const atomic = (n) => n.parentElement.closest(ATOMIC);
  // The whitespace between a row's cells or a list's items: anything put
  // there the browser moves out of the table or list.
  const between = (n) => /^(tr|thead|tbody|tfoot|table|ul|ol|dl)$/.test(n.parentElement.localName);
  for (const [k, s] of ops) {
    if (k === "-") {
      if (!s.trim()) continue;
      if (nodes[ni] && off === nodes[ni].data.length && ni + 1 < nodes.length) {
        ni++;
        off = 0;
      }
      const n = nodes[ni];
      if (n && atomic(n)) {
        atomic(n).classList.add("md-ins-atomic");
        continue;
      }
      const del = doc.createElement("del");
      del.textContent = s;
      if (n && !between(n)) {
        if (off === 0) n.before(del);
        else if (off === n.data.length) n.after(del);
        else {
          nodes[ni] = n.splitText(off);
          off = 0;
          nodes[ni].before(del);
        }
        continue;
      }
      const later = nodes.slice(ni + 1).find((m) => !between(m));
      const earlier = nodes.slice(0, ni).findLast((m) => !between(m));
      if (later) later.before(del);
      else if (earlier) earlier.after(del);
      continue;
    }
    let left = s.length;
    const plain = k === "=" || !s.trim();
    while (left > 0 && ni < nodes.length) {
      let n = nodes[ni];
      const room = n.data.length - off;
      if (!room) {
        ni++;
        off = 0;
        continue;
      }
      const take = Math.min(room, left);
      left -= take;
      if (plain || between(n)) {
        off += take;
        continue;
      }
      const m = atomic(n);
      if (m) {
        m.classList.add("md-ins-atomic");
        off += take;
        continue;
      }
      if (off) {
        n = nodes[ni] = n.splitText(off);
        off = 0;
      }
      if (take < n.data.length) nodes.splice(ni + 1, 0, n.splitText(take));
      const ins = doc.createElement("ins");
      n.before(ins);
      ins.append(n);
      ni++;
    }
  }
}

// placeRemoved puts a removed block beside ref, before or after it, in a
// container it can stand in: a list item among list items, a row among rows,
// anything else outside both.
function placeRemoved(el, ref, before) {
  const doc = ref.ownerDocument;
  for (const n of el.querySelectorAll(NESTED)) n.remove();
  let node = el;
  if (el.localName === "summary" || el.localName === "dt" || el.localName === "dd") {
    node = doc.createElement("p");
    node.append(...el.childNodes);
  }
  const fits = (r) => (node.localName === "li" ? r.localName === "li" : node.localName === "tr" ? r.localName === "tr" : false);
  if (!fits(ref)) {
    if (node.localName === "li") {
      const list = doc.createElement(el.parentElement?.localName === "ol" ? "ol" : "ul");
      list.append(node);
      node = list;
    } else if (node.localName === "tr") {
      const table = doc.createElement("table");
      table.append(doc.createElement("tbody"));
      table.firstChild.append(node);
      node = table;
    }
    while (/^(li|tr|thead|tbody|tfoot)$/.test(ref.localName) || /^(ul|ol|table|thead|tbody|tfoot|tr)$/.test(ref.parentElement?.localName)) ref = ref.parentElement;
  }
  before ? ref.before(node) : ref.after(node);
  return node;
}

// redline is newHTML, the rendered later text, with what changed from oldHTML
// marked: blocks added or removed as data-chg="add" / "del", and a reworded
// block as "mod" with its words marked inside. Folded sections with a change
// are opened. It returns the HTML and how many blocks changed.
export function redline(oldHTML, newHTML) {
  const parse = (h) => new DOMParser().parseFromString(h, "text/html");
  const before = parse(oldHTML);
  const after = parse(newHTML);
  const a = units(before);
  const b = units(after);
  const pairs = align(a, b, (p, q) => p.key === q.key);
  const marked = [];
  const mark = (el, kind) => {
    el.dataset.chg = kind;
    marked.push(el);
  };

  for (let s = 0; s < pairs.length; ) {
    if (pairs[s][0] >= 0 && pairs[s][1] >= 0) {
      s++;
      continue;
    }
    let e = s;
    while (e < pairs.length && !(pairs[e][0] >= 0 && pairs[e][1] >= 0)) e++;
    const gone = pairs.slice(s, e).filter((p) => p[1] < 0).map((p) => a[p[0]]);
    const added = pairs.slice(s, e).filter((p) => p[0] < 0).map((p) => b[p[1]]);
    // Each added block takes, in order, the removed one it most reads as an edit of.
    let from = 0;
    const left = [];
    let unpaired = []; // added since the last edit, which what is removed after it goes before
    let edited = null;
    for (const nb of added) {
      let hit = -1;
      let ops = null;
      for (let k = from; k < gone.length && hit < 0; k++) {
        if (gone[k].el.localName !== nb.el.localName) continue;
        const o = wordOps(gone[k].text, nb.text);
        if (similarity(o) >= 0.4) {
          hit = k;
          ops = o;
        }
      }
      if (hit < 0) {
        mark(nb.el, "add");
        unpaired.push(nb.el);
        continue;
      }
      const spot = unpaired.length ? [unpaired[0], true] : edited ? [edited, false] : [nb.el, true];
      left.push(...gone.slice(from, hit).map((g) => [g, ...spot]));
      unpaired = [];
      edited = nb.el;
      from = hit + 1;
      mark(nb.el, "mod");
      if (!nb.el.querySelector("code.language-mermaid")) markWords(nb.el, ops);
    }
    // What is removed after the last edit follows it, in the order it stood.
    let tail = null;
    const next = pairs[e] ? b[pairs[e][1]].el : null;
    if (unpaired.length) tail = [unpaired[0], true];
    else if (edited) tail = [edited, false];
    else if (next) tail = [next, true];
    else if (s > 0) tail = [b[pairs[s - 1][1]].el, false];
    for (const g of gone.slice(from)) left.push([g, ...(tail || [null])]);
    const placed = new Map(); // what was last put after each block, the next one going after it
    for (const [g, ref, before] of left) {
      const el = g.el.cloneNode(true);
      el.removeAttribute("data-src");
      let at = before ? ref : placed.get(ref) || ref;
      // Out of a folded section or quote the removed block wasn't in.
      for (let d; at && (d = at.parentElement?.closest("details, blockquote")) && !g.el.closest(d.localName); ) at = d;
      let node;
      if (!at) after.body.append((node = el));
      else node = placeRemoved(el, at, before);
      if (!before) placed.set(ref, node);
      mark(node.matches(UNIT) ? node : node.querySelector(UNIT) || node, "del");
    }
    s = e;
  }

  for (const el of marked) for (let d = el.closest("details"); d; d = d.parentElement.closest("details")) d.setAttribute("open", "");
  return { html: after.body.innerHTML, count: marked.length };
}
