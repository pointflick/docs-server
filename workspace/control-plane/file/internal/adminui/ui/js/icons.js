"use strict";
/* Shared inline SVG icon set (24x24, stroke=currentColor, fill=none unless
   a path says otherwise). Keys:
   - workload kinds: ring/rx/edge/device/phone (see KINDS below)
   - catalog device types: fan/light/aircon/tv/speaker/monitor/rx/edge/ring/device
     (keys match internal/admin/device_types.go Icons)
   - chrome: dashboard/workloads/playground/sim/security/server/gauge/flame/
     chart/cpu/memory/stack/shield/phone used by tabs + dashboard cards. */
(function () {
  const PATHS = {
    // --- workload kinds -------------------------------------------------
    ring: '<circle cx="12" cy="13.5" r="7.5"/><rect x="9.3" y="2.8" width="5.4" height="4.4" rx="1.2"/><path d="M12 10.2v.01M12 16.8v.01"/>',
    rx: '<path d="M4.8 8.2a11 11 0 0 1 14.4 0M7.6 11.8a6.8 6.8 0 0 1 8.8 0"/><rect x="3.5" y="15" width="17" height="6" rx="2"/><circle cx="12" cy="18" r="1.1" fill="currentColor" stroke="none"/>',
    edge: '<rect x="7" y="7" width="10" height="10" rx="2"/><path d="M12 2.5v3M12 18.5v3M2.5 12h3M18.5 12h3M9.7 12h4.6"/>',
    device: '<rect x="4" y="4" width="16" height="16" rx="3"/><path d="M9 12h6M12 9v.01"/>',
    phone: '<rect x="7" y="2.8" width="10" height="18.4" rx="2.4"/><path d="M11 18.2h2"/>',
    // --- catalog device types ------------------------------------------
    fan: '<circle cx="12" cy="12" r="2"/><path d="M12 10c-1-4 1-6 3-6 1 3-1 5-3 6zM14 12c4 1 6 3 6 5-3 1-5-1-6-5zM10 12c-4-1-6-3-6-5 3-1 5 1 6 5zM10 14c1 4-1 6-3 6-1-3 1-5 3-6z"/>',
    light: '<path d="M9 18h6M10 21h4M12 3a6 6 0 0 0-4 10c.8.7 1 1.5 1 3h6c0-1.5.2-2.3 1-3a6 6 0 0 0-4-10z"/>',
    aircon: '<rect x="3" y="5" width="18" height="7" rx="2"/><path d="M7 15c0 2-1 2-1 4M12 15c0 2-1 2-1 4M17 15c0 2-1 2-1 4"/>',
    tv: '<rect x="3" y="5" width="18" height="12" rx="2"/><path d="M9 21h6M12 17v4"/>',
    speaker: '<rect x="6" y="3" width="12" height="18" rx="2"/><circle cx="12" cy="14" r="3.5"/><circle cx="12" cy="7" r="1"/>',
    monitor: '<rect x="4" y="4" width="16" height="11" rx="2"/><path d="M9 19h6M12 15v4"/>',
    // --- chrome / dashboard --------------------------------------------
    dashboard: '<path d="M4 15a8 8 0 1 1 16 0"/><path d="M12 15l4.2-4.2"/><path d="M2.5 19.5h19"/>',
    gauge: '<path d="M4 15a8 8 0 1 1 16 0"/><path d="M12 15l4.2-4.2"/><path d="M2.5 19.5h19"/>',
    workloads: '<rect x="4" y="4" width="7" height="7" rx="1.6"/><rect x="13" y="4" width="7" height="7" rx="1.6"/><rect x="4" y="13" width="7" height="7" rx="1.6"/><rect x="13" y="13" width="7" height="7" rx="1.6"/>',
    playground: '<path d="M12 3l8 4.5v9L12 21l-8-4.5v-9L12 3z"/><path d="M12 12l8-4.5M12 12v9M12 12L4 7.5"/>',
    sim: '<path d="M9.5 3h5M10.5 3v5.5L5 18a2 2 0 0 0 1.8 3h10.4A2 2 0 0 0 19 18l-5.5-9.5V3"/><path d="M8 15h8"/>',
    security: '<path d="M12 3l8 3v6c0 4.5-3.5 7.6-8 9-4.5-1.4-8-4.5-8-9V6l8-3z"/><path d="M9 11.8l2.2 2.2 4-4.2"/>',
    server: '<rect x="3" y="4" width="18" height="6.8" rx="2"/><rect x="3" y="13.2" width="18" height="6.8" rx="2"/><path d="M6.8 7.4h.01M6.8 16.6h.01"/>',
    cpu: '<rect x="6.5" y="6.5" width="11" height="11" rx="2"/><rect x="9.8" y="9.8" width="4.4" height="4.4" rx="1"/><path d="M12 2.5v4M12 17.5v4M2.5 12h4M17.5 12h4M5 5l2 2M17 17l2 2M19 5l-2 2M7 17l-2 2"/>',
    memory: '<rect x="3" y="8" width="18" height="8.5" rx="2"/><path d="M7 8V5.5M11 8V5.5M15 8V5.5M19 8V5.5M7 16.5v2.5M11 16.5v2.5M15 16.5v2.5M19 16.5v2.5M10.5 12.2h3"/>',
    stack: '<path d="M12 3l9 4.8-9 4.8-9-4.8L12 3z"/><path d="M3.5 12.8L12 17.3l8.5-4.5M3.5 17L12 21.5 20.5 17"/>',
    chart: '<path d="M4 3.5v16.5h16.5"/><path d="M7.5 14.5l3.8-3.8 3 3 4.7-5.7"/>',
    flame: '<path d="M12 3c.9 2.8-2.2 4.3-2.2 6.8a4.2 4.2 0 0 0 8.4 0c0-1-.4-2-1-2.9 2.1 1.6 3.3 3.7 3.3 6.3a8.5 8.5 0 1 1-17 0c0-4.2 3-6.2 5-8.2.5 1.6 1.5 2.7 3 3.1C11.2 6.4 11.6 4.7 12 3z"/>',
    activity: '<path d="M3 12h4l2.5-6 4 12L16 12h5"/>',
    clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3.5 2"/>',
    key: '<circle cx="8" cy="15.5" r="4.3"/><path d="M11.2 12.3L19 4.5M15.8 6.2l2.7 2.7M13.4 8.6l2.2 2.2"/>',
    panelLeft: '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M9.5 4v16"/>',
    panelRight: '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M14.5 4v16"/>',
    pencil: '<path d="M4 20l4.5-1L20 7.5a2.1 2.1 0 0 0-3-3L5.5 16 4 20z"/><path d="M13.5 6.5l3 3"/>',
    chevron: '<path d="M9 5l7 7-7 7"/>'
  };
  const KINDS = {
    ring: { icon: "ring", label: "Ring" },
    rx: { icon: "rx", label: "Rx receiver" },
    edge: { icon: "edge", label: "Edge relay" },
    device: { icon: "device", label: "Device" },
    phone: { icon: "phone", label: "Phone" }
  };
  function resolve(name) {
    if (PATHS[name]) return name;
    if (KINDS[name]) return KINDS[name].icon;
    return "device";
  }
  function svg(name, cls) {
    const r = resolve(name);
    return `<svg class="${cls || ""}" viewBox="0 0 24 24" aria-hidden="true" focusable="false">${PATHS[r]}</svg>`;
  }
  function iconSpan(name, title) {
    const r = resolve(name);
    const t = title || KINDS[name]?.label || name;
    return `<span class="ic ic-${r}" title="${t}" aria-label="${t}">${svg(r)}</span>`;
  }
  /* Icon for a workload/sim-node record: catalog device_type wins, then kind. */
  function forWorkload(w) {
    const name = (w && (w.device_type || w.kind)) || "device";
    return iconSpan(name, w && w.device_type ? name : (name in KINDS ? KINDS[name].label : name));
  }
  /* Fill every static <span data-icon="name"> under root (tabs, headings). */
  function decorate(root) {
    (root || document).querySelectorAll("[data-icon]").forEach(el => {
      el.innerHTML = svg(el.getAttribute("data-icon"));
    });
  }
  window.Icons = { paths: PATHS, kinds: KINDS, svg, iconSpan, forWorkload, decorate, resolve };
  window.icon = svg;
})();
