'use strict';
const { roles, entries, workflows, matrix } = JSON.parse(document.querySelector('#guide-data').textContent);
const decisions = { keep: 'Keep', update: 'Update', review: 'Review', retire: 'Retire' };
const priorities = { normal: 'Normal', high: 'High', later: 'Later' };
const storageKey = 'weevcrafts-role-guide-plan-v1';
const ui = name => document.getElementById(name);
const entryMap = new Map(entries.map(item => [item[0], item]));
const state = { role: 'all', view: 'features', flow: 0, editing: null };
let opener;

function html(value) {
  return String(value ?? '').replace(/[&<>"']/g, mark => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[mark]);
}

function validateItem(value) {
  if (typeof value?.id !== 'string' || typeof value.notes !== 'string' || value.notes.length > 2000 ||
      !Object.hasOwn(priorities, value.priority)) return null;
  const fields = { kind: value.kind, id: value.id, priority: value.priority, notes: value.notes };
  if (value.kind === 'decision' && entryMap.has(value.id) && Object.hasOwn(decisions, value.decision)) {
    return { ...fields, decision: value.decision };
  }
  if (value.kind === 'idea' && /^idea-[a-z0-9-]{3,80}$/.test(value.id) && Object.hasOwn(roles, value.role) &&
      typeof value.title === 'string' && value.title.trim() && value.title.length <= 120) {
    return { ...fields, title: value.title.trim(), role: value.role };
  }
  return null;
}

function loadPlan() {
  try {
    const raw = JSON.parse(localStorage.getItem(storageKey) || '[]');
    return new Map(raw.map(validateItem).filter(Boolean).map(item => [item.id, item]));
  } catch {
    return new Map();
  }
}

const plan = loadPlan();

function announce(text) { ui('feedback').textContent = text; }
function savePlan(message) {
  try {
    localStorage.setItem(storageKey, JSON.stringify([...plan.values()]));
    announce(message);
  } catch {
    announce(message + ' Browser storage is unavailable. Export the plan to keep a copy.');
  }
}
function options(values) {
  return Object.entries(values).map(([value, label]) => '<option value="' + html(value) + '">' + html(label) + '</option>').join('');
}
function routeFor(route, role) {
  return route.replace('{office}', role === 'super' ? '/super-admin' : '/admin')
    .replace('{fulfillment}', role === 'super' ? '/super-admin/fulfillment?tab=operations' : '/admin/fulfillment');
}
function routeLinks(entry) {
  const chosen = state.role === 'all' ? entry[1].split(',') : [state.role];
  const unique = new Set();
  const routes = [];
  for (const role of chosen) {
    const route = routeFor(entry[5], role);
    if (unique.has(route)) continue;
    unique.add(route);
    routes.push({ route, label: roles[role][0] });
  }
  return routes.map(({route, label}) => '<a class="link-btn" href="' + html(route) +
    '" target="_blank" rel="noopener">Open ' + (routes.length === 1 ? 'in preview' : html(label) + ' preview') +
    '<span aria-hidden="true">↗</span></a>').join('');
}

function renderRole() {
  document.querySelectorAll('[data-role]').forEach(button => {
    button.setAttribute('aria-pressed', String(button.dataset.role === state.role));
  });
  const selected = roles[state.role];
  ui('role-brief').innerHTML = selected
    ? '<p><strong>' + html(selected[1]) + '</strong></p><p>' + html(selected[3]) + '</p><a href="' +
      html(selected[2]) + '" target="_blank" rel="noopener">Open workspace ↗</a>'
    : '<p>Five roles share the work from shopping through delivery and support.</p><p>Choose a role to see its workspace and permissions.</p>';
}

function displayRow(entry, item) {
  const idea = item?.kind === 'idea';
  const id = idea ? item.id : entry[0];
  const roleNames = (idea ? [item.role] : entry[1].split(',')).map(role => roles[role][0]).join(' · ');
  const title = idea ? item.title : entry[3];
  const decision = idea ? 'Add' : decisions[item?.decision];
  const label = decision || (entry[6] ? 'Conditional' : 'Existing');
  const tone = idea ? 'idea' : item?.decision || (entry[6] ? 'condition' : 'existing');
  const conditions = !idea && entry[6] ? '<p><span class="tag condition">Requirements</span><br>' + html(entry[6]) + '</p>' : '';
  const note = item?.notes ? '<p class="note">' + html(item.notes) + '</p>' : '';
  const planR = item ? '<p><strong>Priority</strong> · ' + html(priorities[item.priority]) + '</p>' : '';
  const path = idea ? '' : '<p><small>Route · <code>' + html(routeFor(entry[5], state.role === 'all' ? entry[1].split(',')[0] : state.role)) + '</code></small></p>';
  return '<details class="feature" id="feature-' + html(id) + '"><summary><span class="feature-title"><strong>' +
    html(title) + '</strong><small>' + html(roleNames) + '</small></span><span class="tag ' +
    html(tone) + '">' + html(label) + '</span></summary><div class="feature-body">' +
    (idea ? '' : '<p>' + html(entry[4]) + '</p>') + conditions + note + planR + path +
    '<div class="action-row">' + (idea ? '' : routeLinks(entry)) + '<button data-edit="' + html(id) + '">' +
    (idea ? 'Edit idea' : item ? 'Edit plan' : 'Plan changes') + '</button></div></div></details>';
}

function renderFeatures() {
  const planned = state.view === 'plan';
  const areaControl = ui('area');
  const key = ui('query').value.trim().toLowerCase();
  const visibleForRole = item => state.role === 'all' || item[1].split(',').includes(state.role);
  const eligible = planned
    ? [...plan.values()].map(item => [entryMap.get(item.id), item]).filter(([entry, item]) =>
      entry ? visibleForRole(entry) : state.role === 'all' || item.role === state.role)
    : entries.filter(visibleForRole).map(entry => [entry, plan.get(entry[0])]);
  const areaName = ([entry]) => entry ? entry[2] : 'Feature ideas';
  const available = [...new Set(eligible.map(areaName))].sort((a, b) => a.localeCompare(b));
  const selectedArea = available.includes(areaControl.value) ? areaControl.value : '';
  areaControl.innerHTML = '<option value="">All areas</option>' + available.map(area => '<option>' + html(area) + '</option>').join('');
  areaControl.value = selectedArea;
  const rows = eligible.filter(([entry, item]) => {
    if (selectedArea && areaName([entry]) !== selectedArea) return false;
    if (!key) return true;
    const searchable = [entry?.[2], entry?.[3], entry?.[4], entry?.[5], entry?.[6], item?.title, item?.notes];
    const rowRoles = entry ? entry[1].split(',') : [item.role];
    return [...searchable, ...rowRoles.map(role => roles[role][0])].join(' ').toLowerCase().includes(key);
  });
  const grouped = new Map();
  for (const row of rows) {
    const area = areaName(row);
    if (!grouped.has(area)) grouped.set(area, []);
    grouped.get(area).push(row);
  }
  const openRows = new Set([...ui('features').querySelectorAll('details[open]')].map(el => el.id));
  ui('features').innerHTML = grouped.size
    ? [...grouped].map(([name, group]) => '<section class="area"><h2>' + html(name) + '</h2>' +
        group.map(([entry, item]) => displayRow(entry, item)).join('') + '</section>').join('')
    : '<p class="empty">' + (planned && plan.size === 0
      ? 'Your plan is empty. Open a feature to plan a change or add an idea.'
      : 'No matches. Try clearing the search or choosing another role.') + '</p>';
  for (const id of openRows) {
    const el = ui(id);
    if (el) el.open = true;
  }
  ui('planned-help').hidden = !planned;
  ui('scope-note').textContent = planned ? '' : 'Select a feature to see details and plan a change.';
  ui('result-count').textContent = rows.length + (planned ? (rows.length === 1 ? ' planned item' : ' planned items') :
    (rows.length === 1 ? ' feature' : ' features'));
  ui('export-plan').disabled = plan.size === 0;
}

function renderCompare() {
  ui('compare-panel').innerHTML = '<h2 id="compare-title">Permissions at a glance</h2><p>Compare the scope of common actions. Open a feature for its specific conditions.</p>' +
    '<div class="compare" role="region" aria-labelledby="compare-title" tabindex="0"><table><thead><tr><th scope="col">Action</th>' +
    Object.values(roles).map(role => '<th scope="col">' + html(role[0]) + '</th>').join('') + '</tr></thead><tbody>' +
    matrix.map(row => '<tr><th scope="row">' + html(row[0]) + '</th>' +
      row.slice(1).map(value => '<td>' + html(value) + '</td>').join('') + '</tr>').join('') +
    '</tbody></table></div>';
}

function renderFlow() {
  ui('flow-nav').querySelectorAll('button').forEach((button, index) => button.setAttribute('aria-pressed', String(index === state.flow)));
  const [,steps] = workflows[state.flow];
  ui('flow-detail').innerHTML = '<ol class="timeline">' + steps.map(([role, title, desc, id], index) =>
    '<li><span class="step-number" aria-hidden="true">' + (index + 1) + '</span><div><h3>' + html(title) +
    '</h3><small>' + html(roles[role][0]) + '</small><p>' + html(desc) +
    '</p><button class="text-btn" data-flow-feature="' + html(id) + '" data-flow-role="' + html(role) + '">View feature<span class="sr-only"> · ' +
    html(title) + '</span></button></div></li>').join('') + '</ol>';
}

function changeView(view, reset = true) {
  state.view = view;
  if (reset) {
    ui('query').value = '';
    ui('area').value = '';
  }
  document.querySelectorAll('[data-view]').forEach(button => button.setAttribute('aria-pressed', String(button.dataset.view === view)));
  ui('feature-panel').hidden = view !== 'features' && view !== 'plan';
  ui('compare-panel').hidden = view !== 'compare';
  ui('flow-panel').hidden = view !== 'flows';
  if (view === 'compare') renderCompare();
  else if (view === 'flows') renderFlow();
  else renderFeatures();
}

function startEditor(id, trigger) {
  const item = plan.get(id);
  const entry = entryMap.get(id);
  const creatingIdea = !entry && !item;
  const idea = !entry;
  state.editing = { id, idea };
  opener = trigger;
  const form = ui('editor-form');
  form.reset();
  ui('title-field').hidden = !idea;
  ui('role-field').hidden = !idea;
  ui('decision-field').hidden = idea;
  ui('remove-plan').hidden = !item;
  ui('editor-title').textContent = idea ? creatingIdea ? 'Add a feature idea' : 'Edit feature idea' : 'Plan a change';
  ui('editor-context').textContent = idea
    ? 'Add a proposed feature to the role you want to improve.'
    : entry[3] + ' · ' + entry[1].split(',').map(key => roles[key][0]).join(', ');
  form.elements.title.required = idea;
  form.elements.title.value = item?.title || '';
  form.elements.role.value = item?.role || (state.role === 'all' ? 'customer' : state.role);
  form.elements.decision.value = item?.decision || 'update';
  form.elements.priority.value = item?.priority || 'normal';
  form.elements.notes.value = item?.notes || '';
  ui('save-plan').textContent = idea ? 'Save idea' : 'Save plan';
  ui('editor').showModal();
  (idea ? form.elements.title : form.elements.decision).focus();
}

const editor = ui('editor');
ui('editor-form').elements.role.innerHTML = options(Object.fromEntries(Object.entries(roles).map(([key, role]) => [key, role[0]])));
ui('editor-form').elements.decision.innerHTML = options(decisions);
ui('cancel-editor').addEventListener('click', () => editor.close());
editor.addEventListener('close', () => {
  if (opener?.isConnected) opener.focus();
});
ui('editor-form').addEventListener('submit', event => {
  event.preventDefault();
  const { id, idea } = state.editing;
  const data = Object.fromEntries(new FormData(event.currentTarget));
  const item = validateItem(idea
    ? { kind: 'idea', id: id || 'idea-' + crypto.randomUUID(), role: data.role, title: data.title, priority: data.priority, notes: data.notes.trim() }
    : { kind: 'decision', id, decision: data.decision, priority: data.priority, notes: data.notes.trim() });
  if (!item) {
    const title = event.currentTarget.elements.title;
    title.setCustomValidity('Enter a feature name.');
    title.reportValidity();
    title.addEventListener('input', () => title.setCustomValidity(''), { once: true });
    return;
  }
  plan.set(item.id, item);
  editor.close();
  if (idea && !id) {
    state.role = 'all';
    renderRole();
    changeView('plan');
  } else {
    renderFeatures();
  }
  savePlan(idea ? 'Feature idea saved.' : 'Plan saved.');
  const row = ui('feature-' + item.id);
  if (row) row.querySelector('summary').focus({ preventScroll: true });
  else ui('add-idea').focus();
});
ui('remove-plan').addEventListener('click', () => {
  plan.delete(state.editing.id);
  editor.close();
  renderFeatures();
  savePlan('Removed from the plan.');
  ui('add-idea').focus();
});
ui('add-idea').addEventListener('click', event => startEditor(null, event.currentTarget));
ui('export-plan').addEventListener('click', () => {
  const blob = new Blob([JSON.stringify({ version: 1, items: [...plan.values()] }, null, 2)], { type: 'application/json' });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = 'weevcrafts-feature-plan.json';
  document.body.append(anchor);
  anchor.click();
  anchor.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1500);
});
ui('import-trigger').addEventListener('click', () => ui('import-plan').click());
ui('import-plan').addEventListener('change', async event => {
  const file = event.target.files[0];
  event.target.value = '';
  if (!file) return;
  try {
    if (file.size > 1024 * 1024) throw new Error('Large plan');
    const parsed = JSON.parse(await file.text());
    if (parsed.version !== 1 || !Array.isArray(parsed.items) || parsed.items.length > 500) throw new Error('Unknown plan');
    const values = parsed.items.map(validateItem);
    if (values.some(item => !item)) throw new Error('Invalid item');
    for (const item of values) plan.set(item.id, item);
    state.role = 'all';
    renderRole();
    changeView('plan');
    savePlan(values.length + (values.length === 1 ? ' item imported.' : ' items imported.'));
  } catch {
    announce('Could not import this plan. Choose a JSON file exported from the guide.');
  }
});
ui('role-nav').innerHTML = '<button data-role="all">All roles</button>' +
  Object.entries(roles).map(([key, role]) => '<button data-role="' + key + '">' + html(role[0]) + '</button>').join('');
ui('flow-nav').innerHTML = workflows.map(([label], i) => '<button data-flow="' + i + '">' + html(label) + '</button>').join('');
ui('role-nav').addEventListener('click', event => {
  const button = event.target.closest('[data-role]');
  if (!button) return;
  state.role = button.dataset.role;
  renderRole();
  changeView(state.view === 'plan' ? 'plan' : 'features');
});
document.querySelector('.views').addEventListener('click', event => {
  const button = event.target.closest('[data-view]');
  if (!button) return;
  if (button.dataset.view === 'plan') {
    state.role = 'all';
    renderRole();
  }
  changeView(button.dataset.view);
});
ui('flow-nav').addEventListener('click', event => {
  const button = event.target.closest('[data-flow]');
  if (!button) return;
  state.flow = Number(button.dataset.flow);
  renderFlow();
});
ui('flow-detail').addEventListener('click', event => {
  const button = event.target.closest('[data-flow-feature]');
  if (!button) return;
  state.role = button.dataset.flowRole;
  renderRole();
  changeView('features');
  const row = ui('feature-' + button.dataset.flowFeature);
  if (row) {
    row.open = true;
    row.querySelector('summary').focus();
  }
});
ui('features').addEventListener('click', event => {
  const button = event.target.closest('[data-edit]');
  if (button) startEditor(button.dataset.edit, button);
});
ui('query').addEventListener('input', renderFeatures);
ui('area').addEventListener('change', renderFeatures);
ui('clear').addEventListener('click', () => {
  ui('query').value = '';
  ui('area').value = '';
  renderFeatures();
  ui('query').focus();
});
renderRole();
renderFeatures();
