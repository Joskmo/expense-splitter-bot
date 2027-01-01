package widget

import "html/template"

var dashboardTemplate = template.Must(template.New("mini widget").Parse(`<!doctype html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<style>
:root{color-scheme:light dark;--bg:#edf7f6;--card:#fff;--ink:#152e30;--muted:#496466;--line:#cfe2df;--teal:#007c72;--share:#44838a}
@media(prefers-color-scheme:dark){:root{--bg:#102426;--card:#183134;--ink:#edf9f7;--muted:#acc9c8;--line:#35575a;--teal:#59d7c6;--share:#87b9bd}}
*{box-sizing:border-box}[hidden]{display:none!important}
body{margin:0;padding:14px;background:var(--bg);color:var(--ink);font:14px/1.45 system-ui,sans-serif}
main{max-width:38rem;margin:auto;padding:16px;background:var(--card);border:1px solid var(--line);border-radius:16px;overflow-wrap:anywhere}
h1{font-size:1.35rem;line-height:1.2;margin:.2rem 0 1rem}p{margin:.5rem 0}small,footer{color:var(--muted)}
nav{display:flex;flex-wrap:wrap;gap:6px;margin-bottom:12px}button{font:inherit;color:var(--ink);background:var(--card);border:1px solid var(--line);border-radius:100px;padding:5px 12px;cursor:pointer}
button[aria-pressed=true]{color:var(--teal);border-color:var(--teal);font-weight:650}button:focus-visible{outline:2px solid var(--teal);outline-offset:2px}
.hero{padding:9px 12px;border-left:3px solid var(--teal);border-radius:5px;background:var(--bg)}
.hero strong{display:block;color:var(--teal);font-size:1.35rem;font-variant-numeric:tabular-nums}
.row{display:flex;justify-content:space-between;align-items:baseline;gap:8px;flex-wrap:wrap}
progress{display:block;width:100%;height:7px;margin:2px 0 8px;accent-color:var(--teal)}progress.share{accent-color:var(--share)}
ul{list-style:none;padding:0;margin:0}li{padding:6px 0;border-bottom:1px solid var(--line)}
footer{margin-top:12px;font-size:.8rem}
</style>
</head>
<body><main>
<small>{{.Caption}}</small>
<h1><bdi>{{.Title}}</bdi></h1>
<nav id="toggle" hidden>
<button type="button" aria-controls="overview" aria-pressed="true">{{.Overview}}</button>
<button type="button" aria-controls="pending" aria-pressed="false">{{.Pending}}</button>
</nav>
<section id="overview" aria-label="{{.Overview}}">
<p class="hero"><small>{{.BalanceLabel}}</small><strong>{{.Balance}}</strong></p>
<p>{{.Total}}</p>
{{range $i, $bar := .Bars}}
<div class="row"><span>{{$bar.Label}}</span><strong>{{$bar.Amount}}</strong></div>
<progress{{if $i}} class="share"{{end}} aria-label="{{$bar.Label}}" value="{{$bar.Minor}}" max="{{$.BarMax}}"></progress>
{{end}}
</section>
<section id="pending" aria-label="{{.Pending}}">
{{if .Transfers}}<ul>{{range .Transfers}}
<li class="row"><span><small>{{.Direction}}</small> <bdi>{{.Name}}</bdi></span><strong>{{.Amount}}</strong></li>
{{end}}</ul>{{else}}<p>{{.Empty}}</p>{{end}}
{{if .More}}<p><small>{{.More}}</small></p>{{end}}
</section>
<footer><time datetime="{{.DateTime}}">{{.Timestamp}}</time></footer>
</main>
<script>
const toggle = document.getElementById('toggle');
const buttons = toggle.querySelectorAll('button');
function selectPanel(selected) {
  for (const button of buttons) {
    const active = button === selected;
    button.setAttribute('aria-pressed', String(active));
    document.getElementById(button.getAttribute('aria-controls')).hidden = !active;
  }
}
for (const button of buttons) button.addEventListener('click', () => selectPanel(button));
selectPanel(buttons[0]);
toggle.hidden = false;
</script>
</body></html>`))
