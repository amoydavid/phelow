// 壳页面的非正常态（docs/plan.md §5）。状态由壳主进程驱动：
//   __phelowSetState(kind, payload)   —— 经 mygo 的 Page().Eval 调用
//   ?state=…&reason=… 查询参数        —— 壳导航回本地页面时带上（远端页面上 eval 不可达）
// 启动步骤 D3 后是两步（不复制了）：准备启动（1/2 步）→ 连接服务（2/2 步）。
// 按钮做三件事，走 phelow-action:// 自定义 scheme，由壳的 OnWillNavigate 拦截执行（mygo 版
// 不用 IPC 桥——Pi 页面和壳封面共用同一个 webview，桥面越小越干净）：
//   phelow-action://retry              重试/再启动
//   phelow-action://open_log           开壳自己的日志
//   phelow-action://open_applications  开「应用程序」文件夹（运行位置不对时的出口）
"use strict";

const panes = ["startup", "failed", "stopped", "probe", "moveneeded", "update"];

function show(kind) {
	for (const k of panes) {
		const el = document.getElementById(`pane-${k}`);
		if (el) el.hidden = k !== kind;
	}
}

const STEPS = [
	{ label: "准备启动", index: 1 },
	{ label: "连接服务", index: 2 },
];

function renderStep(step, detail) {
	const el = document.getElementById("startup-step");
	if (!el) return;
	const i = Math.max(0, Math.min(1, (step | 0) - 1));
	const s = STEPS[i];
	let text = `${s.label}（${s.index}/2 步）`;
	if (detail) text += `… ${detail}`;
	el.textContent = text;
	const dots = document.querySelectorAll("#startup-dots .dot");
	dots.forEach((d, at) => {
		d.classList.toggle("is-done", at < i);
		d.classList.toggle("is-current", at === i);
	});
}

window.__phelowSetState = function (kind, payload) {
	payload = payload || {};
	switch (kind) {
		case "probe":
			show("probe");
			break;
		case "step":
			show("startup");
			renderStep(payload.step, payload.detail);
			break;
		case "failed":
			show("failed");
			document.getElementById("fail-reason").textContent = payload.reason || "原因未记录（看日志）";
			break;
		case "stopped":
			show("stopped");
			break;
		case "moveneeded":
			show("moveneeded");
			document.getElementById("move-reason").textContent =
				payload.reason === "quarantine"
					? "系统对这个位置的 app 还没放行；把它拖进「应用程序」文件夹后再打开。"
					: "Phelow 正在从只读位置运行，就地启动不了；把它拖进「应用程序」文件夹后再打开。";
			break;
		case "update":
			show("update");
			{
				const pct = Math.max(0, Math.min(100, Math.round((payload.pct || 0) * 100)));
				const fill = document.getElementById("update-fill");
				if (fill) fill.style.width = pct + "%";
				const label = document.getElementById("update-pct");
				if (label) label.textContent = pct + "%";
			}
			break;
		default:
			break;
	}
};

function call(name) {
	location.href = `phelow-action://${name}`;
}

document.getElementById("btn-retry").addEventListener("click", () => call("retry"));
document.getElementById("btn-log").addEventListener("click", () => call("open_log"));
document.getElementById("btn-start").addEventListener("click", () => call("retry"));
document.getElementById("btn-applications").addEventListener("click", () => call("open_applications"));

// 从查询参数恢复状态（壳从远端页面导航回来时用）
const q = new URLSearchParams(window.location.search);
if (q.get("state") === "failed") {
	window.__phelowSetState("failed", { reason: q.get("reason") || "" });
} else if (q.get("state") === "stopped") {
	window.__phelowSetState("stopped");
} else {
	window.__phelowSetState("probe");
}
