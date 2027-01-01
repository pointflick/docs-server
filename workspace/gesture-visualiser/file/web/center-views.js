// Center visualisation views: the region in the middle of the layout that
// normally shows the 3D ring. Views are registered in a registry and the
// tab bar is generated from it, so adding a new representation is a single
// register() call — no changes to the tab UI, detection dispatch, or the
// render loop.
//
// View definition contract:
//   {
//     id:    string,              // stable id, persisted in uiState
//     label: string,              // tab label
//     create(host) -> handle,     // build DOM under host; handle may be null
//                                 //   for views that own existing DOM (ring)
//     handle = {
//       element?,                 // root element to show/hide (optional)
//       onShow?, onHide?,         // visibility lifecycle
//       onGesture?(gesture, event), // fired detection (gesture = slug)
//       destroy?(),
//     }
//   }
//
// Only the ACTIVE view receives gestures. The ring view is special: its
// "element" is the existing Three.js viewport, shown/hidden by the app.

export const CENTER_DIRECTIONS = Object.freeze(['left', 'right', 'up', 'down']);

export function clampThreshold(v) {
  const n = Number(v);
  return Number.isFinite(n) ? Math.min(0.99, Math.max(0.5, n)) : 0.9;
}

// Directional prefix of a gesture slug/name: "left", "left-loop",
// "Right Swipe", "up2"? -> null (token must match exactly). Slugs are the
// canonical input (event.gesture); names are a fallback.
export function gestureDirection(slugOrName) {
  const first = String(slugOrName || '').toLowerCase().split(/[^a-z]+/).filter(Boolean)[0];
  return CENTER_DIRECTIONS.includes(first) ? first : null;
}

export function wrapIndex(v, size) {
  const n = Math.trunc(size) || 1;
  return ((Math.trunc(v) % n) + n) % n;
}

// Wrappable grid-cursor state (device-selection view). Coordinates are
// 0-based; move() wraps at every edge.
export function createGridCursor(cols = 8, rows = 8, col = Math.floor(cols / 2), row = Math.floor(rows / 2)) {
  const state = {
    cols: Math.max(1, Math.trunc(cols) || 1),
    rows: Math.max(1, Math.trunc(rows) || 1),
    col: 0,
    row: 0,
  };
  state.col = wrapIndex(col, state.cols);
  state.row = wrapIndex(row, state.rows);
  state.index = () => state.row * state.cols + state.col;
  state.set = (c, r) => {
    const nc = wrapIndex(c, state.cols);
    const nr = wrapIndex(r, state.rows);
    const changed = nc !== state.col || nr !== state.row;
    state.col = nc;
    state.row = nr;
    return changed;
  };
  state.move = (dir) => {
    switch (dir) {
      case 'left': return state.set(state.col - 1, state.row);
      case 'right': return state.set(state.col + 1, state.row);
      case 'up': return state.set(state.col, state.row - 1);
      case 'down': return state.set(state.col, state.row + 1);
      default: return false;
    }
  };
  state.reset = () => state.set(Math.floor(state.cols / 2), Math.floor(state.rows / 2));
  return state;
}

export class CenterViewRegistry {
  constructor() {
    this.views = new Map(); // id -> def
    this.handles = new Map(); // id -> handle (created lazily on first show)
    this.activeId = null;
    this.listeners = new Set();
  }

  register(def) {
    if (!def || !def.id || !def.label || typeof def.create !== 'function') {
      throw new Error('center view def needs id, label and create(host)');
    }
    this.views.set(def.id, def);
    return def;
  }

  list() { return [...this.views.values()]; }
  has(id) { return this.views.has(id); }
  get(id) { return this.views.get(id) || null; }

  onChange(fn) {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  }

  handleFor(id, host) {
    if (!this.handles.has(id)) {
      const def = this.get(id);
      this.handles.set(id, def ? def.create(host) || {} : {});
    }
    return this.handles.get(id);
  }

  // Returns false for unknown ids (caller keeps the current view).
  setActive(id, host) {
    if (!this.views.has(id) || id === this.activeId) return id === this.activeId;
    const prev = this.activeId ? this.handleFor(this.activeId, host) : null;
    if (prev) {
      prev.onHide?.();
      if (prev.element) prev.element.hidden = true;
    }
    this.activeId = id;
    const handle = this.handleFor(id, host);
    if (handle.element) handle.element.hidden = false;
    handle.onShow?.();
    for (const fn of this.listeners) fn(id);
    return true;
  }

  // Forward a fired detection to the active view (if it cares).
  dispatchGesture(gesture, event) {
    const handle = this.activeId ? this.handles.get(this.activeId) : null;
    if (handle && typeof handle.onGesture === 'function') {
      handle.onGesture(gesture, event);
      return true;
    }
    return false;
  }
}

// Device-selection view: a wrappable dot grid (5x5 by default) with one
// blinking dot under a top bar holding the instruction prompt and the
// scoring/training session controls. Directional gestures
// (left/right/up/down prefix) move it one cell; clicking a dot selects it
// directly. Options: {cols, rows, col, row, onPositionChange(cursor),
// sessionMode ('score'|'train'), onSessionMode, onRemoveLastSample}.
export function createDeviceSelectionView(options = {}) {
  const cols = options.cols ?? 5;
  const rows = options.rows ?? 5;
  const cursor = createGridCursor(cols, rows, options.col ?? Math.floor(cols / 2), options.row ?? Math.floor(rows / 2));
  let scoring = Boolean(options.scoring);
  let sessionModeChoice = options.sessionMode === 'train' ? 'train' : 'score';
  let dots = [];
  const fadeTimers = new Map(); // dot index -> timeout (previous-position fade)

  const clearFade = (i) => {
    const t = fadeTimers.get(i);
    if (t !== undefined) { clearTimeout(t); fadeTimers.delete(i); }
    dots[i]?.classList.remove('is-fading');
  };

  // Leave a fading ghost on the cell the dot just vacated.
  const markFade = (i) => {
    const d = dots[i];
    if (!d || i === cursor.index()) return;
    d.classList.add('is-fading');
    clearTimeout(fadeTimers.get(i));
    fadeTimers.set(i, setTimeout(() => clearFade(i), 800));
  };

  // Run a cursor change, fading the vacated cell and notifying the host.
  const applyMove = (fn) => {
    const prev = cursor.index();
    if (!fn()) return false;
    markFade(prev);
    render();
    options.onPositionChange?.(cursor);
    return true;
  };

  const render = () => {
    const idx = cursor.index();
    dots.forEach((d, i) => {
      const sel = i === idx;
      if (sel) clearFade(i);
      d.classList.toggle('is-selected', sel);
      d.setAttribute('aria-checked', sel ? 'true' : 'false');
      d.tabIndex = sel ? 0 : -1;
    });
  };

  return {
    id: 'device-selection',
    label: 'Directional interface',
    cursor,
    create(host) {
      const panel = document.createElement('div');
      panel.className = 'center-view-panel device-selection';
      panel.hidden = true;

      const stage = document.createElement('div');
      stage.className = 'device-stage';

      // Top bar (shown in scoring/training mode): instruction prompt plus
      // the session panel (status, score/harvest box, session controls),
      // laid out above the grid.
      const topBar = document.createElement('div');
      topBar.className = 'device-topbar';
      const ARROW_SVG = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4.5 12h14.5"/><path d="M13 6l6 6-6 6"/></svg>';
      const instrCaption = document.createElement('span');
      instrCaption.className = 'device-instruction-caption';
      instrCaption.textContent = 'INSTRUCTION';
      const instrIcon = document.createElement('div');
      instrIcon.className = 'device-instruction-icon';
      const instrArrow = document.createElement('span');
      instrArrow.className = 'device-instruction-arrow';
      instrArrow.innerHTML = ARROW_SVG;
      instrIcon.append(instrArrow);
      const instrHint = document.createElement('span');
      instrHint.className = 'device-instruction-hint';
      instrHint.textContent = 'Start session';
      const instrCard = document.createElement('div');
      instrCard.className = 'device-instruction is-idle';
      instrCard.append(instrCaption, instrIcon, instrHint);
      topBar.appendChild(instrCard);

      const grid = document.createElement('div');
      grid.className = 'device-grid';
      grid.setAttribute('role', 'radiogroup');
      grid.setAttribute('aria-label', `Device grid ${cols} by ${rows}`);
      grid.style.gridTemplateColumns = `repeat(${cols}, 1fr)`;
      dots = [];
      for (let r = 0; r < rows; r++) {
        for (let c = 0; c < cols; c++) {
          const dot = document.createElement('button');
          dot.type = 'button';
          dot.className = 'device-dot';
          dot.setAttribute('role', 'radio');
          dot.setAttribute('aria-label', `Device column ${c + 1}, row ${r + 1}`);
          dot.addEventListener('click', () => applyMove(() => cursor.set(c, r)));
          grid.appendChild(dot);
          dots.push(dot);
        }
      }
      stage.appendChild(grid);

      const sessionStateEl = document.createElement('div');
      sessionStateEl.className = 'device-scoring-state';
      const stateDot = document.createElement('span');
      stateDot.className = 'device-scoring-dot';
      const stateText = document.createElement('span');
      stateText.textContent = 'Idle';
      sessionStateEl.append(stateDot, stateText);

      const scoreBox = document.createElement('div');
      scoreBox.className = 'device-score-box';
      const scoreMain = document.createElement('div');
      scoreMain.className = 'device-score-main';
      const scoreCorrectEl = document.createElement('span');
      scoreCorrectEl.className = 'device-score-correct';
      scoreCorrectEl.textContent = '0';
      const scoreSep = document.createElement('span');
      scoreSep.className = 'device-score-sep';
      scoreSep.textContent = '/';
      const scoreTotalEl = document.createElement('span');
      scoreTotalEl.className = 'device-score-total';
      scoreTotalEl.textContent = '0';
      scoreMain.append(scoreCorrectEl, scoreSep, scoreTotalEl);
      const scoreCaption = document.createElement('div');
      scoreCaption.className = 'device-score-caption';
      scoreCaption.textContent = 'SCORE / TOTAL';
      const scoreSub = document.createElement('div');
      scoreSub.className = 'device-score-sub';
      scoreSub.textContent = 'No trials yet';
      scoreBox.append(scoreMain, scoreCaption, scoreSub);

      const btnRow = document.createElement('div');
      btnRow.className = 'device-session-btns';
      const startBtn = document.createElement('button');
      startBtn.type = 'button';
      startBtn.className = 'ml-mini-btn device-session-start';
      startBtn.textContent = 'Start session';
      const removeBtn = document.createElement('button');
      removeBtn.type = 'button';
      removeBtn.className = 'ml-mini-btn device-session-remove';
      removeBtn.textContent = '↩ Remove last & redo';
      removeBtn.title = 'Delete the last harvested sample and re-ask for that gesture';
      removeBtn.hidden = true;
      btnRow.append(startBtn, removeBtn);

      const lastResultEl = document.createElement('div');
      lastResultEl.className = 'device-scoring-last';
      const sessionInfoEl = document.createElement('div');
      sessionInfoEl.className = 'device-scoring-info';
      // Score box sits beside the stacked controls (mode + session buttons)
      // so the panel stays short and the grid keeps its margin.
      const controlsEl = document.createElement('div');
      controlsEl.className = 'device-session-controls';
      controlsEl.append(btnRow);
      // Recording-related text sits right of the Restart button in the same
      // row, so the button sizes to its label instead of stretching.
      btnRow.appendChild(sessionInfoEl);
      const scoringPanel = document.createElement('div');
      scoringPanel.className = 'device-scoring-panel';
      scoringPanel.append(sessionStateEl, scoreBox, controlsEl, lastResultEl);
      topBar.appendChild(scoringPanel);
      panel.append(topBar, stage);

      let sessionActive = false;
      let flashTimer = 0;
      startBtn.addEventListener('click', () => {
        if (sessionActive) options.onRestartSession?.();
        else options.onStartSession?.();
      });
      removeBtn.addEventListener('click', () => options.onRemoveLastSample?.());

      const toolbar = document.createElement('div');
      toolbar.className = 'device-toolbar';
      // Combined session-mode switch: Scoring | Training | Free. Scoring
      // counts prompt trials; Training harvests prompt-labelled segments
      // as training reps; Free is the plain directional interface (grid
      // only, no prompt/scoring consoles). Sessions start/stop with the
      // Detect toggle.
      const modeSwitch = document.createElement('div');
      modeSwitch.className = 'device-session-mode device-toolbar-mode';
      modeSwitch.title = 'Session mode: prompt directions and either score the model or harvest reps for training';
      const modeButtons = {};
      for (const [value, label] of [['score', 'Scoring'], ['train', 'Training'], ['free', 'Free']]) {
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'ml-mini-btn device-session-mode-btn';
        btn.dataset.mode = value;
        btn.textContent = label;
        btn.addEventListener('click', () => {
          if (options.onModeSelect) options.onModeSelect(value);
          else if (value === 'free') options.onScoringToggle?.(false);
          else { options.onSessionMode?.(value); options.onScoringToggle?.(true); }
        });
        modeButtons[value] = btn;
        modeSwitch.appendChild(btn);
      }
      toolbar.append(modeSwitch);
      panel.appendChild(toolbar);

      const syncScoringToggle = () => {
        panel.classList.toggle('is-scoring', scoring);
        const activeMode = scoring ? sessionModeChoice : 'free';
        for (const [value, btn] of Object.entries(modeButtons)) {
          btn.classList.toggle('active', value === activeMode);
        }
      };
      syncScoringToggle();

      const ARROW_ROT = { right: 0, down: 90, left: 180, up: -90 };
      host.appendChild(panel);
      render();

      return {
        element: panel,
        onGesture(gesture) {
          const dir = gestureDirection(gesture);
          if (!dir) return;
          applyMove(() => cursor.move(dir));
        },
        onHide() {
          options.onViewHide?.();
        },
        move(dir) {
          return applyMove(() => cursor.move(dir));
        },
        flashFeedback(ok) {
          panel.classList.remove('flash-ok', 'flash-bad');
          void panel.offsetWidth; // restart CSS animation
          panel.classList.add(ok ? 'flash-ok' : 'flash-bad');
          clearTimeout(flashTimer);
          flashTimer = setTimeout(() => panel.classList.remove('flash-ok', 'flash-bad'), 950);
        },
        setScoringEnabled(enabled) {
          scoring = Boolean(enabled);
          syncScoringToggle();
        },
        setInstruction(dir, hint) {
          const known = dir && Object.prototype.hasOwnProperty.call(ARROW_ROT, dir);
          instrArrow.style.transform = `rotate(${ARROW_ROT[known ? dir : 'right']}deg)`;
          instrHint.textContent = hint || (known ? 'Perform the gesture' : '');
          instrCard.classList.toggle('is-idle', !known);
        },
        setSessionState(st = {}) {
          sessionActive = Boolean(st.recording);
          startBtn.textContent = sessionActive ? 'Restart' : 'Start session';
          startBtn.classList.toggle('active', sessionActive);
          stateText.textContent = sessionActive ? 'Recording' : 'Idle';
          stateDot.classList.toggle('is-live', sessionActive);
          sessionModeChoice = st.mode === 'train' ? 'train' : 'score';
          syncScoringToggle();
          scoreCaption.textContent = st.scoreCaption || 'SCORE / TOTAL';
          removeBtn.hidden = !st.canUndo;
          removeBtn.disabled = !st.canUndo;
          const correct = Number(st.correct) || 0;
          const total = Number(st.trials) || 0;
          scoreCorrectEl.textContent = String(correct);
          scoreTotalEl.textContent = String(total);
          const acc = Number.isFinite(Number(st.accuracy)) && total > 0 ? Math.round(Number(st.accuracy) * 100) + '% acc' : '';
          const avg = Number.isFinite(Number(st.avgScore)) && total > 0 ? Math.round(Number(st.avgScore) * 100) + '% asked' : '';
          scoreSub.textContent = st.subText != null ? st.subText : (total > 0 ? [acc, avg].filter(Boolean).join(' \u00b7 ') : 'No trials yet');
          lastResultEl.textContent = st.lastText || '';
          lastResultEl.hidden = !st.lastText;
          lastResultEl.classList.toggle('is-ok', st.lastOk === true);
          lastResultEl.classList.toggle('is-miss', st.lastOk === false);
          sessionInfoEl.textContent = st.infoText || '';
          sessionInfoEl.hidden = !st.infoText;
        },
      };
    },
  };
}
