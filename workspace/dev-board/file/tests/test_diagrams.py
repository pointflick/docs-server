import base64
import sys
import unittest
import urllib.parse
import xml.etree.ElementTree as ET
import zlib
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))
import diagrams  # noqa: E402
import mdmini    # noqa: E402

SEQ = """sequenceDiagram
participant R as ring
participant C as control-plane
participant X as rx
R->>C: eph_pub + ring_id
C-->>R: (payload, iss_sig)
loop every lease
  C->>R: (lease_id, nonce, device1, action)
  R-->>C: sig over nonce+device+action
end
X->>C: (8byteID, device1, action)
Note over R,C: mutual verification
"""

STATE = """stateDiagram-v2
[*] --> NoLease
NoLease --> LeaseMinted: iss_sig valid
LeaseMinted --> Active: proof_sig ok
Active --> Active: sign challenge
Active --> Expired: exp reached
Expired --> NoLease: re-mint
Active --> [*]: revoked
"""

FLOW = """flowchart LR
  A[IR frame received] --> B{counter in window?}
  B -->|yes| C[resolve lease]
  B -->|no| D[drop frame]
  C --> E[challenge ring over BLE]
  E --> F{signature valid?}
  F -->|yes| G[execute on device]
  F -->|no| D
  G --> H((done))
"""

DOT = """digraph {
  rankdir=LR;
  rx [label="rx (ESP32)"];
  cp [label="control-plane"];
  dev [label="device"];
  rx -> cp [label="report id"];
  cp -> dev [label="verified action"];
  cp -> rx [label="status"];
}
"""

DRAWIO = """<mxfile host="doc-server">
<diagram name="t">
<mxGraphModel><root>
<mxCell id="0"/>
<mxCell id="1" parent="0"/>
<mxCell id="a" value="ring" vertex="1" parent="1"><mxGeometry x="40" y="40" width="140" height="48" as="geometry"/></mxCell>
<mxCell id="b" value="control-plane" vertex="1" parent="1"><mxGeometry x="320" y="40" width="180" height="48" as="geometry"/></mxCell>
<mxCell id="e1" value="eph_pub" edge="1" parent="1" source="a" target="b"><mxGeometry relative="1" as="geometry"/></mxCell>
</root></mxGraphModel></diagram></mxfile>
"""

DRAWIO_OVERLAP = """<mxGraphModel><root>
<mxCell id="a" value="alpha node" vertex="1"><mxGeometry x="0" y="0" width="160" height="50" as="geometry"/></mxCell>
<mxCell id="b" value="beta node" vertex="1"><mxGeometry x="80" y="20" width="160" height="50" as="geometry"/></mxCell>
</root></mxGraphModel>"""


def overlaps(boxes, labels):
    node_bad = [(a["id"], b["id"]) for i, a in enumerate(boxes)
                for b in boxes[i + 1:] if diagrams._intersects(a, b, -1)]
    lab_node = [(l["text"], b["id"]) for l in labels for b in boxes
                if diagrams._intersects(l, b, 0)]
    lab_lab = [(a["text"], b["text"]) for i, a in enumerate(labels)
               for b in labels[i + 1:] if diagrams._intersects(a, b, 0)]
    return node_bad, lab_node, lab_lab


class DiagramTest(unittest.TestCase):
    def check(self, src, hint, expect_type):
        svg, meta = diagrams.render_diagram(src, hint, "t")
        ET.fromstring(svg)  # well-formed XML
        self.assertEqual(meta["type"], expect_type, meta)
        self.assertEqual(meta["warnings"], [], meta)
        self.assertEqual(overlaps(meta["boxes"], meta["labels"]), ([], [], []),
                         (meta["boxes"], meta["labels"]))
        return svg, meta

    def test_sequence(self):
        svg, meta = self.check(SEQ, "mermaid", "sequenceDiagram")
        self.assertEqual(meta["nodes"], 3)
        self.assertEqual(meta["edges"], 5)
        self.assertIn("seq-msg", svg)
        self.assertIn("seq-group", svg)

    def test_state_with_self_loop_and_back_edge(self):
        svg, meta = self.check(STATE, "mermaid", "state")
        self.assertGreaterEqual(meta["edges"], 6)
        self.assertIn("◉", svg)

    def test_flowchart_lr_and_td(self):
        self.check(FLOW, "mermaid", "flowchart")
        self.check(FLOW.replace("LR", "TD"), "mermaid", "flowchart")

    def test_dot(self):
        self.check(DOT, "dot", "dot")

    def test_block_beta_grid(self):
        src = ('%%{init: {"block": {"padding": 0}}}%%\nblock-beta\n  columns 3\n'
               '  space:1 A["ANT1"]:1 B["COIL1"]:1\n'
               '  C["U5"]:2 space:1\n'
               '  classDef occ fill:#1b3556,stroke:#6fa8ff,color:#e6efff\n'
               '  class A,B occ\n')
        svg, meta = diagrams.render_diagram(src, "mermaid", "b")
        self.assertEqual(meta["type"], "block-beta", meta)
        self.assertEqual(meta["warnings"], [], meta)
        self.assertEqual(meta["nodes"], 3)
        self.assertEqual(overlaps(meta["boxes"], meta["labels"]), ([], [], []))
        self.assertIn("ANT1", svg)

    def test_drawio_plain_and_positions_preserved(self):
        svg, meta = self.check(DRAWIO, "drawio", "drawio")
        self.assertEqual(meta["nodes"], 2)
        xs = {b["id"]: b["x"] for b in meta["boxes"]}
        self.assertLess(xs["a"], xs["b"])

    def test_drawio_compressed_roundtrip(self):
        model = ("<mxGraphModel><root>"
                 '<mxCell id="a" value="one" vertex="1">'
                 '<mxGeometry x="0" y="0" width="100" height="40" as="geometry"/></mxCell>'
                 '<mxCell id="b" value="two" vertex="1">'
                 '<mxGeometry x="220" y="0" width="100" height="40" as="geometry"/></mxCell>'
                 '<mxCell id="e" value="goes" edge="1" source="a" target="b">'
                 '<mxGeometry relative="1" as="geometry"/></mxCell>'
                 "</root></mxGraphModel>")
        comp = zlib.compressobj(9, zlib.DEFLATED, -15)
        payload = base64.b64encode(comp.compress(model.encode()) + comp.flush()).decode()
        payload = urllib.parse.quote(payload, safe="")  # draw.io URL-encodes
        src = f'<mxfile><diagram name="c">{html_escape(payload)}</diagram></mxfile>'
        svg, meta = diagrams.render_diagram(src, "drawio", "c")
        self.assertEqual(meta["nodes"], 2, meta)
        self.assertEqual(meta["warnings"], [], meta)

    def test_drawio_overlap_is_flagged(self):
        svg, meta = diagrams.render_diagram(DRAWIO_OVERLAP, "drawio", "o")
        self.assertTrue(any("overlap" in w for w in meta["warnings"]), meta)
        self.assertIn("overlap", svg)

    def test_unsupported_mermaid_falls_back_without_crashing(self):
        svg, meta = diagrams.render_diagram("gantt\ntitle X\nsection S\nTask :a1, 2026-01-01, 1d",
                                            "mermaid", "g")
        self.assertTrue(meta["warnings"])
        ET.fromstring(svg)

    def test_flowchart_labels_inline_and_lanes_clean(self):
        import math
        src = ('flowchart LR\n'
               '  ring["ring"] -.->|"BLE sig"| edge["edge grid"]\n'
               '  ring -->|"IR: rolling id<br/>(point at rx)"| rx["rx"]\n'
               '  rx -->|"HTTPS report<br/>(id, device, action)"| cp["control-plane"]\n'
               '  cp -->|"HTTPS challenge<br/>(lease_id, nonce, device, action)"| edge\n'
               '  edge -->|"BLE"| ring\n'
               '  edge -.->|"HTTPS sig"| cp\n'
               '  cp -->|"authorized action only"| dev["device1"]\n')
        svg, meta = self.check(src, "mermaid", "flowchart")
        # multi-line + quoted labels are parsed: no literal <br/> or quotes
        self.assertNotIn("&lt;br", svg)
        self.assertNotIn("&quot;", svg)
        self.assertIn("(lease_id, nonce,", svg)
        g, direction = diagrams._parse_flowchart(src.splitlines())
        boxes, labels, paths, W, H, warn = diagrams._layered_layout(g, direction)
        self.assertEqual(warn, [])
        by_edge = {p["step"]: p for p in paths}
        for lab in labels:
            p = by_edge[lab["edge"]]
            cx, cy = lab["x"] + lab["w"] / 2, lab["y"] + lab["h"] / 2
            best = 1e9
            for a, b in zip(p["pts"], p["pts"][1:]):
                dx, dy = b[0] - a[0], b[1] - a[1]
                l2 = dx * dx + dy * dy
                t = 0 if not l2 else max(0, min(1, ((cx - a[0]) * dx + (cy - a[1]) * dy) / l2))
                best = min(best, math.hypot(cx - (a[0] + t * dx), cy - (a[1] + t * dy)))
            self.assertLess(best, 2.0, (lab["text"], best, p["pts"]))
        # no edge segment crosses a node that is not its own endpoint
        def seg_hits(a, b, box, shrink=4):
            x0, y0, x1, y1 = box["x"] + shrink, box["y"] + shrink, \
                box["x"] + box["w"] - shrink, box["y"] + box["h"] - shrink
            n = max(2, int(math.hypot(b[0] - a[0], b[1] - a[1]) / 3))
            for k in range(1, n):
                t = k / n
                x, y = a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t
                if x0 < x < x1 and y0 < y < y1:
                    return True
            return False
        for p in paths:
            for a, b in zip(p["pts"], p["pts"][1:]):
                for nid, box in boxes.items():
                    if nid in (p["src"], p["dst"]):
                        continue
                    self.assertFalse(seg_hits(a, b, box),
                                     (p["src"], p["dst"], nid, a, b))

    def test_state_cycle_layering_no_long_start_line(self):
        g, direction = diagrams._parse_state(STATE.splitlines())
        boxes, labels, paths, W, H, warn = diagrams._layered_layout(g, direction)
        self.assertEqual(warn, [])
        start, nolease, active = boxes["__start__"], boxes["NoLease"], boxes["Active"]
        # initial pseudostate sits right before NoLease (cycle did not push it away)
        self.assertGreater(nolease["x"], start["x"])
        self.assertLess(nolease["x"] - (start["x"] + start["w"]), 200)
        # the self-loop label is inline on the loop's top segment
        loop = next(p for p in paths if p["src"] == "Active" and p["dst"] == "Active")
        lab = next(l for l in labels if l["text"] == "sign challenge")
        self.assertAlmostEqual(lab["y"] + lab["h"] / 2, loop["pts"][1][1], delta=1.5)
        # overall canvas stays compact (no super-long line blowout)
        self.assertLess(W, 1400)

    def test_mdmini_renders_diagram_fences(self):
        def dfn(source, hint, title=""):
            return diagrams.render_diagram(source, hint, title)[0]
        html_out, _ = mdmini.render(
            "# T\n\n```mermaid\n" + FLOW + "```\n\n```drawio\n" + DRAWIO + "```\n",
            diagram_fn=dfn)
        self.assertIn('class="diagram-svg"', html_out)
        self.assertEqual(html_out.count("<figure"), 2)
        self.assertIn("data-diagram", html_out)
        self.assertNotIn("<pre><code class=\"lang-mermaid\"", html_out)

    def test_mdmini_section_ring_directives(self):
        def section_fn(target):
            known = {
                "03-enrollment": ("/doc/software-03-enrollment", "Enrollment"),
                "09-control-plane-api#security-invariants":
                    ("/doc/control-plane-docs-12-security-invariants#security-invariants",
                     "Security invariants § Security invariants"),
            }
            return known.get(target)
        html_out, _ = mdmini.render(
            "See {% link 03-enrollment %} and {% link 09-control-plane-api#security-invariants %}.\n\n"
            "`{% link 03-enrollment %}` in code stays literal.\n\n"
            "{% link nope-missing %}\n",
            section_fn=section_fn)
        self.assertIn('class="section-link"', html_out)
        self.assertIn('href="/doc/software-03-enrollment"', html_out)
        self.assertIn('href="/doc/control-plane-docs-12-security-invariants#security-invariants"', html_out)
        # inside a code span the directive is not expanded
        self.assertIn("<code>{% link 03-enrollment %}</code>", html_out)
        # unresolved target -> visible missing chip, no crash
        self.assertIn("section-link missing", html_out)
        self.assertIn("nope-missing", html_out)
        # without a resolver the directive is left as literal text
        plain, _ = mdmini.render("{% link 03-enrollment %}\n")
        self.assertNotIn("section-link", plain)

    def test_mdmini_status_directives(self):
        html_out, _ = mdmini.render(
            "- **Status:** {% status partial %} — mixed.\n\n"
            "| stage | overall |\n|---|---|\n"
            "| 1 | {% status guarded %} |\n"
            "| 2 | {% status caveats %} |\n"
            "| 3 | {% status accepted %} |\n"
            "| 4 | {% status unguarded %} |\n"
            "| 5 | {% status design %} |\n\n"
            "`{% status guarded %}` in code stays literal.\n\n"
            "{% status bogus %}\n")
        for level, label in (("guarded", "Guarded"),
                             ("caveats", "Guarded with caveats"),
                             ("partial", "Partially guarded"),
                             ("accepted", "Accepted risk"),
                             ("unguarded", "Unguarded"),
                             ("design", "Unguarded by design")):
            self.assertIn(f'class="status status-{level}"', html_out)
            self.assertIn(f'>{label}</span>', html_out)
        # rendered inside a list item and inside a table cell
        self.assertIn("<li><strong>Status:</strong> <span class=\"status status-partial\"", html_out)
        self.assertIn('<td><span class="status status-guarded"', html_out)
        # inside a code span the directive is not expanded
        self.assertIn("<code>{% status guarded %}</code>", html_out)
        # unknown level -> visible warning pill, no crash
        self.assertIn("status-unknown", html_out)
        self.assertIn("bogus", html_out)

    def test_mdmini_details_component(self):
        md = ("Before\n\n"
              "{% details Full **breakdown** %}\n"
              "### Inside heading\n\n"
              "| A | B |\n|---|---|\n| 1 | 2 |\n\n"
              "![pic](pic.png)\n\n"
              "{% details Nested section %}\n"
              "- item one\n"
              "- item two\n"
              "{% enddetails %}\n"
              "{% enddetails %}\n\n"
              "After\n")
        html_out, headings = mdmini.render(md)
        self.assertEqual(html_out.count('<details class="md-expand">'), 2)
        self.assertIn('class="md-expand-ico"', html_out)
        self.assertIn('M10 6L8.59 7.41 13.17 12', html_out)
        self.assertIn("</span>Full <strong>breakdown</strong></summary>", html_out)
        self.assertIn("</span>Nested section</summary>", html_out)
        self.assertIn('<h3 id="inside-heading">', html_out)
        self.assertIn("<table><thead><tr><th>A</th><th>B</th></tr></thead>", html_out)
        self.assertIn('<img alt="pic" src="pic.png">', html_out)
        self.assertIn("<li>item one</li>", html_out)
        self.assertIn("<p>Before</p>", html_out)
        self.assertIn("<p>After</p>", html_out)
        self.assertTrue(any(h["text"] == "Inside heading" for h in headings))
        # directives stay literal inside a code span/fence
        literal, _ = mdmini.render("`{% details nope %}`\n")
        self.assertIn("<code>{% details nope %}</code>", literal)

    def test_mdmini_link_hover_title(self):
        def resolve(kind, target, doc_dir):
            return "/doc/x-doc" if target.endswith(".md") else None
        html_out, _ = mdmini.render(
            "See [the doc](x-doc.md) and https://example.com/a now.\n",
            resolve=resolve)
        self.assertIn('<a href="/doc/x-doc" title="/doc/x-doc">the doc</a>', html_out)
        self.assertIn('<a href="https://example.com/a" title="https://example.com/a">', html_out)

    def test_diagram_theme_classes(self):
        # light-mode CSS recolours via classes (CSS beats presentation attrs)
        svg, meta = diagrams.render_diagram(FLOW, "mermaid", "t")
        for cls in ("diag-bg", "diag-grid", "diag-arrow", "edge-line", "edge-label-bg"):
            self.assertIn(f'class="{cls}"', svg)

    def test_mdmini_ordered_list_numbering_with_nested_content(self):
        md = ("1. **First item**: continues on the next\n"
              "   indented line.\n"
              "2. **Second item**:\n"
              "   - nested bullet a\n"
              "   - nested bullet b\n"
              "3. **Third item**:\n"
              "   - nested c\n")
        html_out, _ = mdmini.render(md)
        self.assertEqual(html_out.count("<ol>"), 1)   # one list -> 1, 2, 3
        self.assertEqual(html_out.count("</ol>"), 1)
        self.assertEqual(html_out.count("<ul>"), 2)   # nested bullets per item
        self.assertIn("<li><strong>First item</strong>: continues on the next indented line.</li>", html_out)
        self.assertIn("<li><strong>Third item</strong>:<ul><li>nested c</li></ul></li>", html_out)
        # a blank line inside a numbered list keeps numbering (loose list)
        loose, _ = mdmini.render("1. a\n2. b\n\n3. c\n")
        self.assertEqual(loose.count("<ol>"), 1)
        self.assertEqual(loose.count("<li>"), 3)
        # a separate ordered list (after a paragraph) starts its own <ol>
        html2, _ = mdmini.render("1. a\n2. b\n\nText between.\n\n1. c\n")
        self.assertEqual(html2.count("<ol>"), 2)
        self.assertIn("<li>c</li>", html2)


def html_escape(s):
    return s.replace("&", "&amp;amp;").replace("<", "&lt;").replace(">", "&gt;")


if __name__ == "__main__":
    unittest.main()
