// Smoke-test frontend logic: show backend/DB health and reference data.
// Vanilla JS, no dependencies — served as a static file by the backend.
(async function () {
  const healthEl = document.getElementById("health");
  const rolesEl = document.getElementById("roles");
  const currencyEl = document.getElementById("currency");

  // Health / DB connectivity
  try {
    const res = await fetch("/api/health");
    const data = await res.json();
    const dbUp = data.database === "up";
    healthEl.textContent = dbUp
      ? `ทำงานปกติ — ฐานข้อมูลพร้อม (roles ที่ seed: ${data.roles_seeded})`
      : "ฐานข้อมูลยังไม่พร้อม";
    healthEl.className = "status " + (dbUp ? "up" : "down");
  } catch (err) {
    healthEl.textContent = "เชื่อมต่อแบ็กเอนด์ไม่ได้";
    healthEl.className = "status down";
  }

  // Reference data (roles + currency)
  try {
    const res = await fetch("/api/meta");
    const meta = await res.json();
    currencyEl.textContent = meta.currency;
    rolesEl.innerHTML = "";
    for (const role of meta.roles) {
      const li = document.createElement("li");
      const name = document.createElement("span");
      name.textContent = role.name_th;
      const code = document.createElement("code");
      code.textContent = role.code;
      li.append(name, code);
      rolesEl.appendChild(li);
    }
  } catch (err) {
    currencyEl.textContent = "—";
  }
})();
