const $ = (selector) => document.querySelector(selector);
const number = new Intl.NumberFormat("en-SA");
let agents = [];
let currentUser = null;

$("#current-date").textContent = new Intl.DateTimeFormat("en-SA", {
  weekday: "long", day: "numeric", month: "long", year: "numeric", timeZone: "Asia/Riyadh"
}).format(new Date());

async function json(url, options) {
  const response = await fetch(url, options);
  const body = await response.json();
  if (!response.ok) { const error = new Error(body.error || "Request failed"); error.status = response.status; throw error; }
  return body;
}

function pct(value) { return `${(value * 100).toFixed(1)}%`; }

function agentIcon(domain) {
  const paths = {
    Healthcare: '<path d="M12 21s-7-4.5-7-10a4 4 0 0 1 7-2.6A4 4 0 0 1 19 11c0 5.5-7 10-7 10Z"/><path d="M9 13h6M12 10v6"/>',
    Government: '<path d="m3 10 9-6 9 6M5 10h14M6 10v8m4-8v8m4-8v8m4-8v8M3 21h18"/>',
    Enterprise: '<rect x="4" y="3" width="16" height="18" rx="2"/><path d="M8 7h2m4 0h2M8 11h2m4 0h2M8 15h2m4 0h2M10 21v-3h4v3"/>',
    "Financial Services": '<rect x="3" y="5" width="18" height="14" rx="2"/><path d="M3 10h18M7 15h3"/>'
  };
  return `<svg class="icon-svg" viewBox="0 0 24 24" aria-hidden="true">${paths[domain] || paths.Enterprise}</svg>`;
}

async function load() {
  const [overview, fleet, traces, integrations, deployments, observability] = await Promise.all([
    json("/api/v1/overview"), json("/api/v1/agents"), json("/api/v1/traces"), json("/api/v1/integrations"), json("/api/v1/deployments"), json("/api/v1/observability")
  ]);
  agents = fleet;
  $("#agents").textContent = overview.agents;
  $("#healthy").textContent = `${overview.healthy_agents} healthy · ${overview.open_incidents} needs attention`;
  $("#requests").textContent = number.format(overview.requests_24h);
  $("#cost").textContent = `SAR ${number.format(overview.estimated_cost_sar_24h)}`;
  $("#gates").textContent = `${overview.eval_gates_passed} / ${overview.agents}`;
  $("#agent-rows").innerHTML = fleet.map((a) => `
    <tr><td><div class="agent"><span class="avatar">${agentIcon(a.domain)}</span><span><b>${a.name}</b><small>${a.domain} · v${a.version}</small></span></div></td>
    <td>${a.environment}</td><td><span class="policy">${a.classification} · ${a.residency}</span></td>
    <td class="${a.eval_score >= a.eval_threshold ? "gate-pass" : "gate-fail"}">${pct(a.eval_score)} / ${pct(a.eval_threshold)}</td>
    <td>${number.format(a.p95_ms)} ms</td><td>${number.format(a.requests_24h)}</td><td><span class="status ${a.status}">${a.status}</span></td></tr>`).join("");
  $("#route-agent").innerHTML = fleet.map((a) => `<option value="${a.id}">${a.name} · ${a.classification}</option>`).join("");
  renderTraces(traces);
  const connected = Object.values(integrations).filter((item) => item.healthy).length;
  $("#integration-status").textContent = `${connected} / ${Object.keys(integrations).length} live`;
  $("#slo-status").textContent = `${(observability.availability * 100).toFixed(2)}% · SLO ${observability.slo_met ? "met" : "at risk"}`;
  renderDeployments(deployments);
}

function renderTraces(traces) {
  $("#trace-list").innerHTML = traces.length ? traces.slice(0, 5).map((t) => `
    <div class="trace ${t.allowed ? "" : "denied"}"><span class="dot"></span><span><b>${t.agent_id} → ${t.allowed ? t.provider_name : "Denied"}</b><small>${t.reason}</small></span><time>${new Date(t.created_at).toLocaleTimeString([], {hour:"2-digit",minute:"2-digit"})}</time></div>`).join("") : '<p class="muted">Use the router to create a trace.</p>';
}

function renderDeployments(items) {
  const canApprove = ["release_manager", "platform_admin"].includes(currentUser?.role);
  $("#approval-list").innerHTML = items.length ? items.slice(0, 5).map((item) => `<div class="approval"><span><b>${item.agent_id} · ${item.version}</b><small>${item.change_ticket} · requested by ${item.requested_by || "system"}</small></span><span class="state">${item.status.replaceAll("_", " ")}</span>${item.status === "pending_approval" && canApprove ? `<button data-approve="${item.id}">Approve</button>` : ""}</div>`).join("") : '<p class="muted">No deployment requests.</p>';
}

$("#route-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const form = new FormData(event.currentTarget);
  const result = $("#route-result");
  const payload = {agent_id: form.get("agent_id"), capability: "chat", require_saudi: form.get("require_saudi") === "on", max_cost_sar_per_1k: Number(form.get("max_cost_sar_per_1k"))};
  try {
    const decision = await json("/api/v1/routes", {method:"POST", headers:{"Content-Type":"application/json"}, body:JSON.stringify(payload)});
    result.className = "result";
    result.innerHTML = `<b>${decision.provider_name}</b><br>${decision.region} · SAR ${decision.cost_sar_per_1k}/1K<br><small>${decision.reason} · ${decision.trace_id}</small>`;
  } catch (error) {
    result.className = "result denied";
    result.innerHTML = `<b>Route denied</b><br>${error.message}`;
  }
  renderTraces(await json("/api/v1/traces"));
});

$("#refresh").addEventListener("click", load);

document.querySelectorAll("[data-role]").forEach((button) => button.addEventListener("click", async () => {
  currentUser = await json("/api/auth/demo", {method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({role:button.dataset.role})});
  $("#login-screen").hidden = true; $("#current-user").textContent = `${currentUser.name} · ${currentUser.role.replaceAll("_", " ")}`;
  await load();
}));

$("#logout").addEventListener("click", async () => {
  await json("/api/auth/logout", {method:"POST"}); currentUser = null; $("#login-screen").hidden = false;
});

$("#request-deployment").addEventListener("click", async (event) => {
  const button = event.currentTarget; button.disabled = true;
  try { await json("/api/v1/deployments", {method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({agent_id:"nizam",version:"1.9.1",environment:"production",change_ticket:`CHG-${Date.now().toString().slice(-6)}`})}); await load(); }
  catch (error) { alert(error.message); }
  button.disabled = false;
});

$("#approval-list").addEventListener("click", async (event) => {
  const button = event.target.closest("[data-approve]"); if (!button) return;
  button.disabled = true;
  try { await json(`/api/v1/deployments/${button.dataset.approve}/approve`, {method:"POST"}); await load(); }
  catch (error) { alert(error.message); button.disabled = false; }
});

$("#test-nizam").addEventListener("click", async (event) => {
  const button = event.currentTarget, output = $("#nizam-result");
  button.disabled = true; output.className = "proof-result"; output.textContent = "Searching the live index…";
  try {
    const result = await json("/api/v1/integrations/nizam/search", {method:"POST", headers:{"Content-Type":"application/json"}, body:JSON.stringify({question:"كم مدة الإجازة السنوية للعامل؟", law:"labor"})});
    const first = result.results?.[0];
    output.className = "proof-result good";
    output.textContent = `${result.results?.length || 0} sources · ${result.adapter_ms} ms · Top result: ${first?.title || "article found"}`;
  } catch (error) { output.className = "proof-result bad"; output.textContent = error.message; }
  button.disabled = false;
});

$("#test-miyar").addEventListener("click", async (event) => {
  const button = event.currentTarget, output = $("#miyar-result");
  button.disabled = true; output.className = "proof-result"; output.textContent = "Running five live cases; this can take a minute…";
  try {
    const result = await json("/api/v1/evaluations/miyar", {method:"POST", headers:{"Content-Type":"application/json"}, body:JSON.stringify({agent_id:"nizam",suite:"nizam",cases:["law-01","law-02","law-03","law-04","law-05"],judge:false})});
    output.className = `proof-result ${result.gate === "passed" ? "good" : "bad"}`;
    output.textContent = `${result.passed}/${result.total} passed · Gate ${result.gate} · Evidence ${result.id}`;
    await load();
  } catch (error) { output.className = "proof-result bad"; output.textContent = error.message; }
  button.disabled = false;
});

async function boot() {
  const config = await json("/api/auth/config"); $("#sso-login").hidden = !config.oidc; document.querySelector(".role-buttons").hidden = !config.demo;
  try { currentUser = await json("/api/auth/me"); $("#current-user").textContent = `${currentUser.name} · ${currentUser.role.replaceAll("_", " ")}`; await load(); }
  catch (error) { if (error.status === 401) $("#login-screen").hidden = false; else $("#healthy").textContent = error.message; }
}
boot();
