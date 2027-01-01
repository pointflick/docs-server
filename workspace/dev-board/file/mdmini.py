"""Minimal, dependency-free Markdown -> HTML renderer (stdlib only).

Covers what the swept pilOt docs use: headings, paragraphs, fenced code,
tables, lists, blockquotes, hr, inline code/bold/italic/links/images.
HTML in the source is escaped (use ?raw=1 for the original).
Link/image targets go through `resolve(kind, target, doc_dir)` if given;
it returns a replacement URL or None to keep the target as-is.
`{% link <doc> [#anchor] [label…] %}` section-ring directives go through
`section_fn(target) -> (href, title)` if given (see server.resolve_section).
`{% status <level> %}` renders a status pill from the fixed STATUS_LEVELS
vocabulary (no resolver needed); unknown levels render a visible warning.
`{% details Title %} ... {% enddetails %}` renders a collapsible section;
its body is rendered recursively (tables, images, headings, code, diagrams,
nested sections, etc.).
"""
import html
import re

STATUS_LEVELS = {
    "guarded": ("Guarded",
                "a mechanism in the flow enforces the invariant"),
    "caveats": ("Guarded with caveats",
                "guarded by design, but relies on a stated deployment or operational condition"),
    "partial": ("Partially guarded",
                "part is guarded; the rest is open or only bounded"),
    "accepted": ("Accepted risk",
                "not prevented, consciously accepted within a stated lifetime or blast radius"),
    "unguarded": ("Unguarded",
                "no mechanism in the current flow prevents it"),
    "design": ("Unguarded by design",
               "outside the trust model — host/root or physical compromise"),
}

_HEADING = re.compile(r"^(#{1,6})\s+(.*?)\s*#*\s*$")
_FENCE = re.compile(r"^([`~]{3,})(.*)$")
_TABLE_SEP = re.compile(r"^\s*\|?[\s:|-]+\|?\s*$")
_UL = re.compile(r"^(\s*)[-*+]\s+(.*)$")
_OL = re.compile(r"^(\s*)\d+[.)]\s+(.*)$")
_ITEM = re.compile(r"^(\s*)([-*+]|\d+[.)])\s+(.*)$")
_DETAILS_OPEN = re.compile(r"^\s*\{%\s*details(?:\s+(.*?))?\s*%\}\s*$", re.I)
_DETAILS_CLOSE = re.compile(r"^\s*\{%\s*enddetails\s*%\}\s*$", re.I)


def _expand(line):
    return line.expandtabs(4)


def _indent_of(s):
    return len(s) - len(s.lstrip(" "))


def _is_list_line(line):
    return bool(_ITEM.match(_expand(line)))


def _parse_list_block(blines, pos, indent, inline):
    """Parse items at `indent` (with deeper indents as nested lists and
    non-marker lines as continuation text). Returns (items, next_pos,
    ordered_flag). Items are dicts: markers 'ol'/'ul', paragraphs (lists of
    line lists) and nested child list HTML strings."""
    items, ordered = [], None
    pending_blank = False

    def new_item(kind, text):
        items.append({"kind": kind, "paras": [[text]], "children": []})

    while pos < len(blines):
        raw = blines[pos]
        if not raw.strip():
            pos += 1
            pending_blank = True
            continue
        m = _ITEM.match(_expand(raw))
        ind = _indent_of(_expand(raw))
        if m:
            kind = "ol" if m.group(2)[0].isdigit() else "ul"
            if ind == indent:
                if ordered is None:
                    ordered = kind
                if kind != ordered:
                    break  # marker type switches at this level: separate list
                new_item(kind, m.group(3).strip())
                pending_blank = False
                pos += 1
                continue
            if ind > indent:
                if not items:
                    break
                child_html, pos = _parse_list_block(blines, pos, ind, inline)
                items[-1]["children"].append(child_html)
                pending_blank = False
                continue
            break  # ind < indent: belongs to an outer list
        # continuation text line (non-marker)
        if not items:
            break
        text = raw.strip()
        if pending_blank:
            items[-1]["paras"].append([text])
        else:
            items[-1]["paras"][-1].append(text)
        pending_blank = False
        pos += 1

    parts = []
    for it in items:
        paras = [" ".join(p) for p in it["paras"] if p]
        inner = inline(paras[0]) if paras else ""
        for extra in paras[1:]:
            inner += f"<p>{inline(extra)}</p>"
        inner += "".join(it["children"])
        parts.append(f"<li>{inner}</li>")
    tag = "ol" if ordered == "ol" else "ul"
    html_out = f"<{tag}>" + "".join(parts) + f"</{tag}>"
    return html_out, pos


def _collect_list(lines, i):
    """Collect lines of one list block starting at item line i: items at any
    indent, indented continuations, and blank lines that stay inside the list
    (followed by another item or by deeper-indented text)."""
    n = len(lines)
    base = _indent_of(_expand(lines[i]))
    block = []
    while i < n:
        raw = lines[i]
        if not raw.strip():
            j = i + 1
            while j < n and not lines[j].strip():
                j += 1
            if j >= n:
                break
            nxt = lines[j]
            if _is_list_line(nxt) and _indent_of(_expand(nxt)) >= base:
                block.append("")
                i += 1
                continue
            if _indent_of(_expand(nxt)) > base and not _FENCE.match(nxt.strip()) \
                    and not _HEADING.match(nxt):
                block.append("")
                i += 1
                continue
            break
        if _is_list_line(raw):
            block.append(raw)
            i += 1
            continue
        ind = _indent_of(_expand(raw))
        if ind > base:
            # indented continuation or nested block text
            block.append(raw)
            i += 1
            continue
        # unindented non-item line: lazy continuation only if it is not a
        # new block construct and directly follows an item (no blank line)
        if block and block[-1].strip() and not _HEADING.match(raw) \
                and not _FENCE.match(raw.strip()) and not raw.lstrip().startswith(">"):
            block.append(raw)
            i += 1
            continue
        break
    return block, i


def slugify(text, seen):
    s = re.sub(r"[^a-z0-9]+", "-", text.lower()).strip("-") or "section"
    base, n = s, 1
    while s in seen:
        n += 1
        s = f"{base}-{n}"
    seen.add(s)
    return s


def _inline(text, resolve=None, doc_dir="", section_fn=None):
    # code spans first: park them so later rules can't mangle contents
    codes = []

    def park(m):
        codes.append(f"<code>{html.escape(m.group(1))}</code>")
        return f"\x00{len(codes)-1}\x00"

    text = re.sub(r"`([^`]+)`", park, text)

    # {% link <doc> [#anchor] [label…] %} section-ring directive.
    # Parked like code spans so escaping/markup rules cannot mangle it.
    sections = []
    statuses = []

    def section_repl(m):
        inner = m.group(1).strip()
        words = inner.split(None, 1)
        if not words:
            return m.group(0)
        verb = words[0].lower()
        rest = words[1].strip() if len(words) > 1 else ""
        if verb == "status":
            level = rest.split(None, 1)[0].lower().strip("\"'") if rest else ""
            entry = STATUS_LEVELS.get(level)
            if entry:
                label, desc = entry
                chip = (f'<span class="status status-{level}" '
                        f'title="{html.escape(desc, quote=True)}">'
                        f'{html.escape(label)}</span>')
            else:
                chip = (f'<span class="status status-unknown" '
                        f'title="unknown status level: {html.escape(level, quote=True)}">'
                        f'⚠ status: {html.escape(level or "?")}</span>')
            statuses.append(chip)
            return f"\x02{len(statuses)-1}\x02"
        if verb in ("link", "see", "ref", "section", "goto"):
            if not rest:
                return m.group(0)
            parts = rest.split(None, 1)
            target = parts[0].strip("\"'")
            label = parts[1].strip().strip("\"'") if len(parts) > 1 else ""
        else:
            target = verb.strip("\"'")
            label = rest.strip().strip("\"'")
        if section_fn is None:
            return m.group(0)
        res = section_fn(target)
        if not res:
            chip = (f'<a class="section-link missing" href="#" '
                    f'title="section not found: {html.escape(target, quote=True)}">'
                    f'<span class="section-link-dot"></span>'
                    f'<span>{html.escape(label or target)}</span>'
                    f'<span class="section-link-arrow">⚠</span></a>')
        else:
            href, title = res
            chip = (f'<a class="section-link" href="{html.escape(href, quote=True)}" '
                    f'title="{html.escape(title, quote=True)}">'
                    f'<span class="section-link-dot"></span>'
                    f'<span>{html.escape(label or title)}</span>'
                    f'<span class="section-link-arrow">→</span></a>')
        sections.append(chip)
        return f"\x01{len(sections)-1}\x01"

    text = re.sub(r"\{%\s*(.*?)\s*%\}", section_repl, text)
    text = html.escape(text)

    def img(m):
        alt, src = m.group(1), m.group(2)
        url = resolve("image", src, doc_dir) if resolve else None
        return f'<img alt="{alt}" src="{html.escape(url or src, quote=True)}">'

    def link(m):
        label, href = m.group(1), m.group(2)
        url = resolve("link", href, doc_dir) if resolve else None
        dest = url or href
        # hover preview: the destination shows as the native tooltip
        return (f'<a href="{html.escape(dest, quote=True)}" '
                f'title="{html.escape(dest, quote=True)}">{label}</a>')

    text = re.sub(r"!\[([^\]]*)\]\(([^)\s]+)\)", img, text)
    text = re.sub(r"(?<![\w!])\[([^\]]+)\]\(([^)\s]+)\)", link, text)
    text = re.sub(r"\*\*([^*]+)\*\*", r"<strong>\1</strong>", text)
    text = re.sub(r"(?<![\w*])\*([^*\n]+)\*(?![\w*])", r"<em>\1</em>", text)
    text = re.sub(r"~~([^~]+)~~", r"<del>\1</del>", text)
    text = re.sub(r"https?://[^\s<]+", lambda m: (
        f'<a href="{m.group(0)}" title="{m.group(0)}">{m.group(0)}</a>'), text)
    text = re.sub("\x01(\\d+)\x01", lambda m: sections[int(m.group(1))], text)
    text = re.sub("\x02(\\d+)\x02", lambda m: statuses[int(m.group(1))], text)
    return re.sub("\x00(\\d+)\x00", lambda m: codes[int(m.group(1))], text)


def _cells(line):
    line = line.strip()
    if line.startswith("|"):
        line = line[1:]
    if line.endswith("|"):
        line = line[:-1]
    return [c.strip() for c in re.split(r"(?<!\\)\|", line)]


DIAGRAM_LANGS = {"mermaid", "drawio", "dot", "graphviz", "diagram"}


def figure_html(svg, lang, source="", warnings=None):
    warn = ""
    if warnings:
        items = "".join(f"<li>{html.escape(w)}</li>" for w in warnings)
        warn = f'<div class="diagram-warnings">⚠ layout warnings<ul>{items}</ul></div>'
    buttons = (
        '<div class="diagram-toolbar">'
        '<button type="button" data-act="prev" title="Previous step">⏮</button>'
        '<button type="button" data-act="play" title="Play/pause step animation">▶</button>'
        '<button type="button" data-act="next" title="Next step">⏭</button>'
        '<button type="button" data-act="zout" title="Zoom out">−</button>'
        '<button type="button" data-act="zin" title="Zoom in">+</button>'
        '<button type="button" data-act="fit" title="Fit to width">Fit</button>'
        '<button type="button" data-act="reset" title="Reset view (0)">Reset</button>'
        '<button type="button" data-act="full" title="Fullscreen">⛶</button>'
        '<button type="button" data-act="svg" title="Download SVG">SVG</button>'
        '<button type="button" data-act="png" title="Download PNG">PNG</button>'
        '<span class="diagram-hint">drag pan · wheel zoom · dbl-click reset · arrows move</span>'
        "</div>")
    srch = (f'<details class="diagram-source"><summary>source ({html.escape(lang)})</summary>'
            f"<pre>{html.escape(source)}</pre></details>") if source else ""
    return (f'<figure class="diagram" data-diagram="{html.escape(lang)}" tabindex="0">'
            f"{buttons}{warn}"
            f'<div class="diagram-viewport"><div class="diagram-canvas">{svg}</div></div>'
            f"{srch}</figure>")


def render(text, resolve=None, doc_dir="", diagram_fn=None, section_fn=None):
    """Return (html_body, headings[{level,text,anchor}]).

    diagram_fn(source, lang) -> svg str or (svg, meta) handles fenced
    mermaid/drawio/dot blocks; without it they render as plain code.
    `{% details Title %} ... {% enddetails %}` renders a collapsible block
    whose body supports the full markdown component set recursively.
    """
    out, headings, seen = [], [], set()
    _render_lines(text.splitlines(), resolve, doc_dir, diagram_fn, section_fn,
                  out, headings, seen)
    return "\n".join(out), headings


def _render_lines(lines, resolve, doc_dir, diagram_fn, section_fn, out, headings, seen):
    """Render one line sequence into out, sharing heading state/anchors."""
    i, n = 0, len(lines)

    def inline(s):
        return _inline(s, resolve, doc_dir, section_fn)

    while i < n:
        line = lines[i]

        m = _DETAILS_OPEN.match(line)
        if m:
            depth, j, buf = 1, i + 1, []
            while j < n:
                s = lines[j].strip()
                if _DETAILS_OPEN.match(lines[j]):
                    depth += 1
                elif _DETAILS_CLOSE.match(lines[j]):
                    depth -= 1
                    if depth == 0:
                        break
                buf.append(lines[j])
                j += 1
            title = (m.group(1) or "").strip()
            if len(title) >= 2 and title[0] == title[-1] and title[0] in "\"'":
                title = title[1:-1]
            inner = []
            _render_lines(buf, resolve, doc_dir, diagram_fn, section_fn,
                          inner, headings, seen)
            chevron = (
                '<span class="md-expand-ico" aria-hidden="true">'
                '<svg viewBox="0 0 24 24" width="16" height="16" fill="currentColor">'
                '<path d="M10 6L8.59 7.41 13.17 12l-4.58 4.59L10 18l6-6z"/>'
                "</svg></span>")
            out.append(
                f'<details class="md-expand"><summary>{chevron}{inline(title or "Details")}'
                f'</summary><div class="md-expand-body">{"".join(inner)}</div></details>')
            i = j + 1 if j < n else n
            continue
        if _DETAILS_CLOSE.match(line):
            i += 1
            continue

        m = _FENCE.match(line.strip())
        if m:
            fence = m.group(1)
            buf = []
            i += 1
            while i < n and not lines[i].strip().startswith(fence):
                buf.append(lines[i])
                i += 1
            i += 1
            lang_raw = m.group(2).strip().split()[0] if m.group(2).strip() else ""
            lang = html.escape(lang_raw)
            src_text = chr(10).join(buf)
            if diagram_fn is not None and lang_raw.lower() in DIAGRAM_LANGS:
                try:
                    res = diagram_fn(src_text, lang_raw.lower())
                    svg, meta = res if isinstance(res, tuple) else (res, {})
                    out.append(figure_html(svg, lang_raw.lower(), src_text,
                                           (meta or {}).get("warnings")))
                except Exception as e:  # a diagram must never break the page
                    out.append(figure_html(
                        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 640 60">'
                        f'<text x="12" y="36" fill="#ff9a9a" font-size="13">'
                        f'{html.escape(str(e))}</text></svg>',
                        lang_raw.lower(), src_text, [str(e)]))
            else:
                out.append(f'<pre><code class="lang-{lang}">'
                           f'{html.escape(src_text)}</code></pre>')
            continue

        m = _HEADING.match(line)
        if m:
            level, txt = len(m.group(1)), m.group(2)
            plain = re.sub(r"\[([^\]]+)\]\([^)]*\)", r"\1", txt).replace("*", "").replace("`", "")
            anchor = slugify(plain, seen)
            headings.append({"level": level, "text": plain, "anchor": anchor})
            if level >= 2:
                # subsection header copy-link button (same anchors as the
                # "On this page" minimap); click copies the absolute URL#anchor
                ic = ('<svg viewBox="0 0 24 24" width="14" height="14" fill="none" '
                      'stroke="currentColor" stroke-width="2" stroke-linecap="round" '
                      'stroke-linejoin="round" aria-hidden="true">'
                      '<path d="M10 13a5 5 0 0 0 7.07 0l2.51-2.51a5 5 0 0 0-7.07-7.07L11 5"/>'
                      '<path d="M14 11a5 5 0 0 0-7.07 0L4.42 13.51a5 5 0 0 0 7.07 7.07L13 19"/></svg>')
                out.append(f'<h{level} id="{anchor}">{inline(txt)}'
                           f'<a class="hlink" href="#{anchor}" data-copy-link="{anchor}" '
                           f'title="Copy section link" aria-label="Copy section link">{ic}</a></h{level}>')
            else:
                out.append(f'<h{level} id="{anchor}">{inline(txt)}</h{level}>')
            i += 1
            continue

        if re.match(r"^\s*([-*_])(\s*\1){2,}\s*$", line):
            out.append("<hr>")
            i += 1
            continue

        if line.lstrip().startswith(">"):
            buf = []
            while i < n and lines[i].lstrip().startswith(">"):
                buf.append(re.sub(r"^\s*>\s?", "", lines[i]))
                i += 1
            out.append(f"<blockquote><p>{inline(' '.join(buf))}</p></blockquote>")
            continue

        # table: header row followed by separator row
        if "|" in line and i + 1 < n and _TABLE_SEP.match(lines[i + 1]) and "-" in lines[i + 1]:
            rows = [_cells(line)]
            i += 2
            while i < n and "|" in lines[i] and lines[i].strip():
                rows.append(_cells(lines[i]))
                i += 1
            ncol = len(rows[0])
            head = "".join(f"<th>{inline(c)}</th>" for c in rows[0][:ncol])
            body = "".join(
                "<tr>" + "".join(
                    f"<td>{inline(c)}</td>" for c in (r + [""] * ncol)[:ncol]) + "</tr>"
                for r in rows[1:])
            out.append(f"<table><thead><tr>{head}</tr></thead><tbody>{body}</tbody></table>")
            continue

        if _is_list_line(line):
            base = _indent_of(_expand(line))
            block, i = _collect_list(lines, i)
            # unify markers inside the block at the outer level: any deeper
            # ordered/ul nesting is handled recursively by _parse_list_block
            html_list, _ = _parse_list_block(block, 0, base, inline)
            out.append(html_list)
            continue

        if not line.strip():
            i += 1
            continue

        buf = [line.strip()]
        i += 1
        while i < n and lines[i].strip() and not _HEADING.match(lines[i]) \
                and not _FENCE.match(lines[i].strip()) and not _UL.match(lines[i]) \
                and not _OL.match(lines[i]) and not lines[i].lstrip().startswith(">") \
                and not _DETAILS_OPEN.match(lines[i]) and not _DETAILS_CLOSE.match(lines[i]):
            if "|" in lines[i] and i + 1 < n and _TABLE_SEP.match(lines[i + 1]):
                break
            buf.append(lines[i].strip())
            i += 1
        out.append(f"<p>{inline(' '.join(buf))}</p>")
