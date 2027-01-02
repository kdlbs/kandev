package backendapp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strings"

	"github.com/kandev/kandev/internal/i18n"
	"github.com/kandev/kandev/internal/startup"
)

// writeStartupPage renders the self-contained HTML startup page
// (AC-PLATFORM-STARTUP-PROGRESS-003.1) directly from the in-process
// reporter snapshot. It embeds no bundle: markup, styling, and the polling
// script that keeps the page live all live in startupPageTemplate. The
// caller (newBootstrapHandler) has already decided the request qualifies
// per AC-003.3.
func writeStartupPage(w http.ResponseWriter, r *http.Request, snap startup.Snapshot) {
	locale := i18n.FromRequest(r)
	view := buildStartupPageView(locale, snap)

	var buf bytes.Buffer
	if err := startupPageTemplate.Execute(&buf, view); err != nil {
		writeBootstrapJSON(w, http.StatusServiceUnavailable, map[string]any{
			statusKey:       startingStatus,
			serviceFieldKey: kandevName,
		})
		return
	}

	// AC-PLATFORM-STARTUP-PROGRESS-003.12: no-store so no intermediary keeps
	// serving this page after startup completes. Status stays 503 throughout,
	// matching every other bootstrap-handler branch.
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = w.Write(buf.Bytes())
}

// startupStepView is the rendered form of one StepSnapshot, resolved for a
// single locale so the template stays free of measure-branching logic.
type startupStepView struct {
	Label          string
	Progress       string
	ETA            string
	HasETA         bool
	HasBar         bool
	PercentDoneStr string
	Stalled        bool
	StalledText    string
	Elapsed        string
}

// startupPageView is the html/template data for startupPageTemplate.
type startupPageView struct {
	Locale       string
	Title        string
	PhaseLabel   string
	Elapsed      string
	HasStep      bool
	Step         startupStepView
	Timings      []startupTimingView
	TimingsTitle string
	DataJSON     template.JS
}

type startupTimingView struct{ Label, Duration, State string }

func buildStartupPageView(locale string, snap startup.Snapshot) startupPageView {
	view := startupPageView{
		Locale:     locale,
		Title:      i18n.T(locale, "startup.page.title"),
		PhaseLabel: i18n.T(locale, "startup.phase."+string(snap.Phase)),
		Elapsed:    formatElapsed(locale, snap.ElapsedMS),
	}
	if snap.Step != nil {
		view.HasStep = true
		view.Step = buildStepView(locale, snap.Step)
	}
	view.TimingsTitle = i18n.T(locale, "startup.page.timings")
	for _, step := range snap.CompletedSteps {
		state := ""
		if !step.Completed {
			state = i18n.T(locale, "startup.page.interrupted")
		}
		view.Timings = append(view.Timings, startupTimingView{Label: i18n.T(locale, step.LabelKey), Duration: formatTimingDuration(locale, step.ElapsedMS), State: state})
	}
	view.DataJSON = marshalStartupData(locale, snap)
	return view
}

func buildStepView(locale string, step *startup.StepSnapshot) startupStepView {
	view := startupStepView{Label: i18n.T(locale, step.LabelKey), Elapsed: formatElapsed(locale, step.ElapsedMS)}
	switch step.Measure {
	case startup.MeasureOpaque:
		view.Progress = i18n.T(locale, "startup.page.progressUnavailable")
	case startup.MeasureCounting:
		view.Progress = countingProgressText(locale, step)
	case startup.MeasureCounted:
		applyCountedProgress(locale, step, &view)
	}
	if step.Stalled && step.SinceAdvanceMS != nil {
		view.Stalled = true
		view.StalledText = i18n.Tf(locale, "startup.page.stalled", map[string]any{tfVarDuration: formatDuration(locale, *step.SinceAdvanceMS)})
	}
	return view
}

// Tf variable names, factored out because the i18n placeholder names
// ("{{count}}", "{{total}}", ...) that the catalog strings interpolate
// against must match these literals exactly.
const (
	tfVarCount    = "count"
	tfVarTotal    = "total"
	tfVarDone     = "done"
	tfVarUnit     = "unit"
	tfVarDuration = "duration"
	tfVarSize     = "size"
)

func countingProgressText(locale string, step *startup.StepSnapshot) string {
	done := stepDone(step)
	if step.Unit == startup.UnitBytes {
		return i18n.Tf(locale, "startup.page.countingBytes", map[string]any{tfVarSize: startup.FormatBytes(done)})
	}
	unit := i18n.Tf(locale, "startup.unit."+string(step.Unit), map[string]any{tfVarCount: done})
	return i18n.Tf(locale, "startup.page.countingProgress", map[string]any{tfVarDone: done, tfVarUnit: unit})
}

func applyCountedProgress(locale string, step *startup.StepSnapshot, view *startupStepView) {
	done, total := stepDone(step), stepTotal(step)
	if step.Unit == startup.UnitBytes {
		view.Progress = i18n.Tf(locale, "startup.page.countedBytes", map[string]any{
			tfVarDone: startup.FormatBytes(done), tfVarTotal: startup.FormatBytes(total),
		})
	} else {
		unit := i18n.Tf(locale, "startup.unit."+string(step.Unit), map[string]any{tfVarCount: total})
		view.Progress = i18n.Tf(locale, "startup.page.countedProgress", map[string]any{
			tfVarDone: done, tfVarTotal: total, tfVarUnit: unit,
		})
	}
	if total > 0 {
		view.HasBar = true
		view.PercentDoneStr = fmt.Sprintf("%.2f", percentDone(done, total))
	}
	if step.ETAMS != nil {
		view.HasETA = true
		view.ETA = i18n.Tf(locale, "startup.page.eta", map[string]any{tfVarDuration: formatDuration(locale, *step.ETAMS)})
	}
}

func stepDone(step *startup.StepSnapshot) int64 {
	if step.Done == nil {
		return 0
	}
	return *step.Done
}

func stepTotal(step *startup.StepSnapshot) int64 {
	if step.Total == nil {
		return 0
	}
	return *step.Total
}

func percentDone(done, total int64) float64 {
	pct := float64(done) / float64(total) * 100
	switch {
	case pct < 0:
		return 0
	case pct > 100:
		return 100
	default:
		return pct
	}
}

// formatDuration mirrors startup.EstimateComponents's rounding rule
// (AC-PLATFORM-STARTUP-PROGRESS-003.10): whole seconds rounded up with a
// floor of one second at or below 60000 ms, whole minutes rounded up above
// that. The embedded poll script (startupPageScript) re-implements the same
// rule in JavaScript for subsequent reads, since the page has no bundle to
// share Go code with.
func formatDuration(locale string, ms int64) string {
	value, minutes := startup.EstimateComponents(ms)
	key := "startup.duration.seconds"
	if minutes {
		key = "startup.duration.minutes"
	}
	return i18n.Tf(locale, key, map[string]any{tfVarCount: value})
}

func formatElapsed(locale string, ms int64) string {
	return i18n.Tf(locale, "startup.page.elapsed", map[string]any{tfVarDuration: formatDuration(locale, ms)})
}

func formatTimingDuration(locale string, ms int64) string {
	if ms < 1000 {
		return i18n.Tf(locale, "startup.duration.milliseconds", map[string]any{tfVarCount: ms})
	}
	return formatDuration(locale, ms)
}

// startupPageKeys lists every catalog key the page's initial render or its
// client-side re-poll can need. Keeping it explicit (rather than embedding
// the whole catalog) means the translations island carries only what this
// page uses.
func startupPageKeys(locale string) []string {
	keys := []string{
		"startup.page.title", "startup.page.waiting", "startup.page.lastKnown",
		"startup.page.timings", "startup.page.interrupted",
		"startup.page.progressUnavailable", "startup.page.countedProgress",
		"startup.page.countingProgress", "startup.page.countingBytes",
		"startup.page.countedBytes", "startup.page.elapsed", "startup.page.eta",
		"startup.page.stalled",
		"startup.phase.opening_database", "startup.phase.backing_up_database",
		"startup.phase.applying_migrations", "startup.phase.initializing_services",
		"startup.phase.recovering_sessions", "startup.phase.ready",
	}
	plurals := []string{"startup.duration.milliseconds", "startup.duration.seconds", "startup.duration.minutes"}
	for _, unit := range []startup.Unit{
		startup.UnitRows, startup.UnitMessages, startup.UnitTurns,
		startup.UnitSessions, startup.UnitBytes, startup.UnitStores,
	} {
		plurals = append(plurals, "startup.unit."+string(unit))
	}
	russian := i18n.Normalize(locale) == "ru"
	for _, base := range plurals {
		keys = append(keys, base+"_one", base+"_other")
		if russian {
			keys = append(keys, base+"_few", base+"_many")
		}
	}
	for _, spec := range startup.Registry() {
		keys = append(keys, spec.LabelKey)
	}
	return keys
}

func translationsFor(locale string) map[string]string {
	keys := startupPageKeys(locale)
	out := make(map[string]string, len(keys))
	for _, key := range keys {
		out[key] = i18n.T(locale, key)
	}
	return out
}

// marshalStartupData embeds the resolved translations plus the initial
// snapshot as a JSON island the poll script reads on load, so every
// subsequent /ready read can be rendered client-side without another
// server round trip for markup. The "</" escape defends against a
// catalog string that could otherwise prematurely close the script tag.
func marshalStartupData(locale string, snap startup.Snapshot) template.JS {
	payload := map[string]any{
		"translations": translationsFor(locale),
		"snapshot":     snap,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		encoded = []byte(`{"translations":{},"snapshot":null}`)
	}
	return template.JS(strings.ReplaceAll(string(encoded), "</", "<\\/")) //nolint:gosec // JSON-only, no HTML
}

var startupPageTemplate = template.Must(template.New("startup-page").Parse(startupPageTemplateSource))

const startupPageTemplateSource = `<!DOCTYPE html>
<html lang="{{.Locale}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>{{.Title}}</title>
<style>
  :root { color-scheme: light dark; }
  body {
    font-family: system-ui, -apple-system, "Segoe UI", sans-serif;
    display: flex; align-items: center; justify-content: center;
    height: 100dvh; margin: 0; padding: max(1.5rem, env(safe-area-inset-top)) max(1rem, env(safe-area-inset-right)) max(1.5rem, env(safe-area-inset-bottom)) max(1rem, env(safe-area-inset-left)); box-sizing: border-box; overflow: hidden;
    background: Canvas; color: CanvasText;
  }
  main { max-width: 26rem; width: 100%; max-height: 100%; display: flex; flex-direction: column; min-height: 0; text-align: center; }
 #startup-status,h1 { flex-shrink: 0; }
 #startup-timings { min-height: 0; overflow-y: auto; overscroll-behavior: contain; text-align: left; margin-top: 1rem; }
 #startup-timings h2 { font-size: 0.9rem; margin: 0 0 0.6rem; }
 #startup-timings dl { margin: 0; }
 .timing { display:flex; flex-wrap:wrap; justify-content:space-between; gap:0.2rem 0.75rem; margin:0.6rem 0; }
 .timing dt { overflow-wrap:anywhere; }
 .timing dd { margin:0; opacity:0.7; font-variant-numeric:tabular-nums; }
 .timing small { display:block; opacity:0.7; }
  h1 { font-size: 1.05rem; font-weight: 600; margin: 0 0 1rem; }
  p { margin: 0.35rem 0; opacity: 0.85; }
  .bar { height: 6px; border-radius: 3px; background: color-mix(in srgb, CanvasText 15%, transparent); overflow: hidden; margin-top: 1rem; }
  .bar > span { display: block; height: 100%; background: #6c9eff; transition: width 300ms ease; }
  @media (prefers-reduced-motion: reduce) { .bar > span { transition: none; } }
  .last-known { font-size: 0.8rem; opacity: 0.6; margin-top: 0.5rem; }
  .hidden { display: none; }
</style>
</head>
<body>
<main>
<h1>{{.Title}}</h1>
<div id="startup-status" role="status" aria-live="polite">
  <p id="startup-phase">{{.PhaseLabel}}</p>
  <p id="startup-elapsed">{{.Elapsed}}</p>
  <p id="startup-step-label" class="{{if not .HasStep}}hidden{{end}}">{{.Step.Label}}</p>
  <p id="startup-step-elapsed" class="{{if not .HasStep}}hidden{{end}}">{{.Step.Elapsed}}</p>
  <p id="startup-progress" class="{{if not .HasStep}}hidden{{end}}">{{.Step.Progress}}</p>
  <p id="startup-eta" class="{{if not .Step.HasETA}}hidden{{end}}">{{.Step.ETA}}</p>
  <div id="startup-bar" class="bar {{if not .Step.HasBar}}hidden{{end}}"><span id="startup-bar-fill" style="width:{{.Step.PercentDoneStr}}%"></span></div>
  <p id="startup-stalled" class="{{if not .Step.Stalled}}hidden{{end}}">{{.Step.StalledText}}</p>
  <p id="startup-last-known" class="last-known hidden"></p>
</div>
<section id="startup-timings" tabindex="0" class="{{if not .Timings}}hidden{{end}}" aria-label="{{.TimingsTitle}}">
 <h2>{{.TimingsTitle}}</h2>
 <dl id="startup-timing-list">{{range .Timings}}<div class="timing"><dt>{{.Label}}{{if .State}}<small>{{.State}}</small>{{end}}</dt><dd>{{.Duration}}</dd></div>{{end}}</dl>
</section>
</main>
<script id="startup-data" type="application/json">{{.DataJSON}}</script>
<script>` + startupPageScript + `</script>
</body>
</html>
`

// startupPageScript keeps the page live after the initial server render.
// It polls /ready on the AC-PLATFORM-STARTUP-PROGRESS-003.2 cadence — one
// request in flight, abandoned after 5000 ms, any tick skipped while one is
// outstanding — and never gives up while the page is open. It reloads once
// the polled snapshot itself reports the ready phase (not merely a
// successful HTTP status, since AC-PLATFORM-STARTUP-PROGRESS-002.3 allows a
// post-startup degraded response that still carries a ready snapshot).
const startupPageScript = `
(function () {
  "use strict";
  var POLL_MS = 1000;
  var TIMEOUT_MS = 5000;
  var dataEl = document.getElementById("startup-data");
  var data = JSON.parse(dataEl.textContent);
  var t = data.translations;
  var inFlight = false;

  var phases = {
    opening_database: true,
    backing_up_database: true,
    applying_migrations: true,
    initializing_services: true,
    recovering_sessions: true,
    ready: true
  };
  var measures = { opaque: true, counting: true, counted: true };
  var units = { rows: true, messages: true, turns: true, sessions: true, bytes: true, stores: true };

  function nonNegativeInteger(value) {
    return typeof value === "number" && isFinite(value) && value >= 0 && Math.floor(value) === value;
  }

  function nonNegativeNumber(value) {
    return typeof value === "number" && isFinite(value) && value >= 0;
  }

  function validStartupStep(step) {
    if (!step || typeof step !== "object" ||
        typeof step.id !== "string" || !step.id ||
        typeof step.label_key !== "string" || !step.label_key ||
        !measures[step.measure] || !units[step.unit] ||
        !nonNegativeInteger(step.elapsed_ms) || typeof step.stalled !== "boolean") {
      return false;
    }
    for (var i = 0; i < ["done", "total", "eta_ms", "since_advance_ms"].length; i++) {
      var key = ["done", "total", "eta_ms", "since_advance_ms"][i];
      if (step[key] !== undefined && !nonNegativeInteger(step[key])) return false;
    }
    return step.rate_per_second === undefined || nonNegativeNumber(step.rate_per_second);
  }

  function validStartupSnapshot(snapshot) {
    if (!snapshot || typeof snapshot !== "object" || !phases[snapshot.phase] ||
        !nonNegativeInteger(snapshot.boot) || !nonNegativeInteger(snapshot.seq) ||
        !nonNegativeInteger(snapshot.elapsed_ms) || !nonNegativeInteger(snapshot.phase_elapsed_ms)) {
      return false;
    }
    return snapshot.step === undefined || validStartupStep(snapshot.step);
  }

  function el(id) { return document.getElementById(id); }
  function setText(id, text) { var e = el(id); if (e) e.textContent = text || ""; }
  function toggle(id, show) { var e = el(id); if (e) e.classList.toggle("hidden", !show); }

  function interpolate(message, vars) {
    if (!message) return "";
    return message.replace(/\{\{(\w+)\}\}/g, function (_, name) {
      return Object.prototype.hasOwnProperty.call(vars, name) ? vars[name] : "";
    });
  }

  var russianPlurals = document.documentElement.lang === "ru" ? new Intl.PluralRules("ru") : null;
  function pluralLookup(base, count) {
    var category = russianPlurals ? russianPlurals.select(count) : (count === 1 ? "one" : "other");
    var key = base + "_" + category;
    return t[key] || t[base] || "";
  }

  function ceilDiv(numerator, denominator) {
    if (numerator <= 0) return 0;
    return Math.floor((numerator + denominator - 1) / denominator);
  }

  function estimateComponents(ms) {
    if (ms <= 60000) {
      var seconds = ceilDiv(ms, 1000);
      if (seconds < 1) seconds = 1;
      return { value: seconds, minutes: false };
    }
    return { value: ceilDiv(ms, 60000), minutes: true };
  }

  function durationLabel(ms) {
    var c = estimateComponents(ms);
    var key = c.minutes ? "startup.duration.minutes" : "startup.duration.seconds";
    return interpolate(pluralLookup(key, c.value), { count: c.value });
  }

  function unitLabel(unit, count) {
    return pluralLookup("startup.unit." + unit, count);
  }

  var byteUnitSymbols = ["B", "KB", "MB", "GB", "TB"];

  // Mirrors startup.FormatBytes: the largest 1024-based unit wins before
  // rounding, B stays whole, and TB caps the scale. toFixed is the shared web
  // policy; rounding by hand (for example Math.floor(value * 10 + 0.5) / 10)
  // can land a value just below a midpoint on it and disagree with formatBytes.
  function formatBytes(bytes) {
    if (!(bytes > 0)) return "0 B";
    var unit = 0;
    var value = bytes;
    while (unit < byteUnitSymbols.length - 1 && value >= 1024) {
      value = value / 1024;
      unit += 1;
    }
    if (unit === 0) return bytes + " B";
    return value.toFixed(1) + " " + byteUnitSymbols[unit];
  }

  function progressText(step) {
    if (step.measure === "opaque") return t["startup.page.progressUnavailable"];
    if (step.measure === "counting") {
      var done = step.done || 0;
      if (step.unit === "bytes") {
        return interpolate(t["startup.page.countingBytes"], { size: formatBytes(done) });
      }
      return interpolate(t["startup.page.countingProgress"], { done: done, unit: unitLabel(step.unit, done) });
    }
    var counted = step.done || 0;
    var total = step.total || 0;
    if (step.unit === "bytes") {
      return interpolate(t["startup.page.countedBytes"], { done: formatBytes(counted), total: formatBytes(total) });
    }
    return interpolate(t["startup.page.countedProgress"], { done: counted, total: total, unit: unitLabel(step.unit, total) });
  }

  function renderStep(step) {
    toggle("startup-step-label", !!step);
    toggle("startup-step-elapsed", !!step);
    toggle("startup-progress", !!step);
    toggle("startup-eta", false);
    toggle("startup-bar", false);
    toggle("startup-stalled", false);
    if (!step) return;
    setText("startup-step-label", t[step.label_key]);
    setText("startup-step-elapsed",interpolate(t["startup.page.elapsed"],{duration:durationLabel(step.elapsed_ms)}));
    setText("startup-progress", progressText(step));
    if (step.measure === "counted" && step.eta_ms != null) {
      setText("startup-eta", interpolate(t["startup.page.eta"], { duration: durationLabel(step.eta_ms) }));
      toggle("startup-eta", true);
    }
    if (step.measure === "counted" && step.total) {
      var pct = Math.max(0, Math.min(100, (step.done || 0) / step.total * 100));
      var fill = el("startup-bar-fill");
      if (fill) fill.style.width = pct + "%";
      toggle("startup-bar", true);
    }
    if (step.stalled && step.since_advance_ms != null) {
      setText("startup-stalled", interpolate(t["startup.page.stalled"], { duration: durationLabel(step.since_advance_ms) }));
      toggle("startup-stalled", true);
    }
  }

  function validTiming(step) {
    return step && typeof step.id === "string" && step.id.length > 0 && typeof step.label_key === "string" && step.label_key.indexOf("startup.step.") === 0 &&
      nonNegativeInteger(step.activation_seq) && step.activation_seq > 0 && phases[step.phase] && nonNegativeInteger(step.elapsed_ms) && typeof step.completed === "boolean";
  }
  function renderTimings(history) {
    var valid = Array.isArray(history) && history.length <= 32 && history.every(validTiming);
    var list = el("startup-timing-list");
    if (!list) return;
    list.replaceChildren();
    toggle("startup-timings",valid && history.length > 0);
    if (!valid) return;
    history.forEach(function(step) {
      var row = document.createElement("div"); row.className="timing";
      var label=document.createElement("dt"); label.textContent=t[step.label_key] || "";
      if (!step.completed) { var state=document.createElement("small");state.textContent=t["startup.page.interrupted"];label.appendChild(state); }
      var duration=document.createElement("dd");duration.textContent=step.elapsed_ms < 1000 ? interpolate(pluralLookup("startup.duration.milliseconds",step.elapsed_ms),{count:step.elapsed_ms}) : durationLabel(step.elapsed_ms);
      row.append(label,duration);list.appendChild(row);
    });
  }

  function render(snapshot) {
    setText("startup-phase", t["startup.phase." + snapshot.phase]);
    setText("startup-elapsed", interpolate(t["startup.page.elapsed"], { duration: durationLabel(snapshot.elapsed_ms) }));
    renderStep(snapshot.step || null);
    renderTimings(snapshot.completed_steps);
  }

  function markLastKnown(isLastKnown) {
    setText("startup-last-known", isLastKnown ? t["startup.page.lastKnown"] : "");
    toggle("startup-last-known", isLastKnown);
  }

  function handleBody(ok, body) {
    var snapshot = body && body.startup;
    if (!validStartupSnapshot(snapshot)) {
      // AC-PLATFORM-STARTUP-PROGRESS-002.6: no parseable snapshot means the
      // status code is authoritative.
      if (ok) { window.location.reload(); return; }
      markLastKnown(true);
      return;
    }
    markLastKnown(false);
    if (snapshot.phase === "ready") { window.location.reload(); return; }
    render(snapshot);
  }

  function poll() {
    if (inFlight) return;
    inFlight = true;
    var controller = ("AbortController" in window) ? new AbortController() : null;
    var timeoutId = controller ? setTimeout(function () { controller.abort(); }, TIMEOUT_MS) : null;
    fetch("/ready", { cache: "no-store", signal: controller ? controller.signal : undefined })
      .then(function (res) {
        return res
          .json()
          .then(function (body) { return { ok: res.ok, body: body }; })
          .catch(function () { return { ok: res.ok, body: null }; });
      })
      .then(function (result) {
        if (timeoutId) clearTimeout(timeoutId);
        inFlight = false;
        handleBody(result.ok, result.body);
      })
      .catch(function () {
        if (timeoutId) clearTimeout(timeoutId);
        inFlight = false;
        markLastKnown(true);
      });
  }

  setInterval(poll, POLL_MS);
})();
`
