"use strict";
// Light until someone chooses dark, or auto, which follows the device. Runs before the page is drawn, so a chosen theme never flashes.
document.documentElement.classList.add("js");
try { const t = sessionStorage.getItem("harmattan-theme") || localStorage.getItem("harmattan-theme"); if (["light", "dark", "auto"].includes(t)) document.documentElement.dataset.theme = t; } catch { /* private window */ }
