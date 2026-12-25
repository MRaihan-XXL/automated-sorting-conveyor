let currentState = "on";
const serialEntries = [];
const serialEntryKeys = new Set();

function appendSerialLog(entry) {
  const key = `${entry.time}|${entry.message}`;
  if (serialEntryKeys.has(key)) return;

  serialEntryKeys.add(key);
  serialEntries.push(entry);
  if (serialEntries.length > 100) {
    const oldest = serialEntries.shift();
    serialEntryKeys.delete(`${oldest.time}|${oldest.message}`);
  }

  const container = document.getElementById("serialLogs");
  container.replaceChildren();
  if (serialEntries.length === 0) {
    const empty = document.createElement("p");
    empty.className = "text-slate-500";
    empty.textContent = "Belum ada log serial.";
    container.appendChild(empty);
  } else {
    for (const log of serialEntries) {
      const row = document.createElement("p");
      const time = document.createElement("span");
      time.className = "text-slate-500 mr-3";
      time.textContent = new Date(log.time).toLocaleTimeString("id-ID");
      row.append(time, document.createTextNode(log.message));
      container.appendChild(row);
    }
  }
  document.getElementById("serialCount").textContent =
    `${serialEntries.length} baris`;
  container.scrollTop = container.scrollHeight;
}

function updateDataUI(d) {
  document.getElementById("valMasuk").textContent = d.masuk ?? 0;
  document.getElementById("valNormal").textContent = d.normal ?? 0;
  document.getElementById("valReject").textContent = d.reject ?? 0;
  document.getElementById("valTinggi").textContent = (d.tinggi ?? 0).toFixed(1);
  document.getElementById("valLdr").textContent = d.ldr ?? 0;

  const hasilEl = document.getElementById("valHasil");
  const hasil = (d.hasil || "-").toLowerCase();
  hasilEl.textContent = hasil;
  hasilEl.className =
    "text-xl font-bold uppercase " +
    (hasil === "normal"
      ? "text-emerald-400"
      : hasil === "reject"
        ? "text-rose-400"
        : "text-slate-300");
}

function updateStatusUI(s) {
  currentState = s.state || "off";
  const badge = document.getElementById("statusBadge");
  badge.textContent = currentState;
  badge.className =
    "font-bold uppercase " +
    (currentState === "on" ? "text-emerald-400" : "text-rose-400");

  const mqttConnected = s.mqtt_connected === true;
  const mqttDot = document.getElementById("espMqttDot");
  const mqttText = document.getElementById("espMqttText");
  mqttDot.className =
    "h-3 w-3 rounded-full " +
    (mqttConnected ? "bg-emerald-500" : "bg-rose-500");
  mqttText.textContent = mqttConnected
    ? "ESP MQTT: Terhubung"
    : "ESP MQTT: Terputus";
  mqttText.className =
    "text-sm " + (mqttConnected ? "text-emerald-400" : "text-rose-400");
}

async function sendControl(state) {
  try {
    const response = await fetch("/api/control", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ state }),
    });
    if (response.status === 401) window.location.href = "/login";
  } catch (err) {
    console.error("Gagal mengirim perintah:", err);
  }
}

document.getElementById("logoutButton").addEventListener("click", async () => {
  await fetch("/api/logout", { method: "POST" });
  window.location.href = "/login";
});

// Ambil data awal
fetch("/api/state")
  .then((r) => {
    if (r.status === 401) {
      window.location.href = "/login";
      throw new Error("Belum login");
    }
    return r.json();
  })
  .then((res) => {
    if (res.data) updateDataUI(res.data);
    if (res.status) updateStatusUI(res.status);
    if (Array.isArray(res.serial)) res.serial.forEach(appendSerialLog);
  })
  .catch((err) => console.error(err));

// Dengarkan stream SSE dari Fiber v3
const evtSource = new EventSource("/events");
evtSource.onopen = () => {
  document.getElementById("connDot").className =
    "h-3 w-3 rounded-full bg-emerald-500";
  document.getElementById("connText").textContent = "Live (SSE Terhubung)";
};
evtSource.onerror = () => {
  document.getElementById("connDot").className =
    "h-3 w-3 rounded-full bg-rose-500";
  document.getElementById("connText").textContent =
    "Terputus, mencoba ulang...";
};
evtSource.addEventListener("data", (e) => updateDataUI(JSON.parse(e.data)));
evtSource.addEventListener("status", (e) => updateStatusUI(JSON.parse(e.data)));
evtSource.addEventListener("serial", (e) =>
  appendSerialLog(JSON.parse(e.data)),
);
