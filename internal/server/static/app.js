let currentPath = "";

const entryList = document.getElementById("entry-list");
const currentPathEl = document.getElementById("current-path");
const btnUp = document.getElementById("btn-up");

const statusMsg = document.getElementById("status-msg");
let loadSeq = 0;

// 브라우저가 뒤로가기/새로고침 시 이전 스크롤을 복원하지 않도록 직접 관리
if ("scrollRestoration" in history) history.scrollRestoration = "manual";

function pathFromUrl() {
    return new URLSearchParams(location.search).get("path") || "";
}

function urlForPath(path) {
    return path ? `?path=${encodeURIComponent(path).replace(/%2F/g, "/")}` : location.pathname;
}

// push: true면 히스토리에 새 항목 추가, false면 추가하지 않음(popstate/초기 로드)
async function loadEntries(path, push = true) {
    const seq = ++loadSeq;
    let entries;
    try {
        const res = await fetch(`/api/entries?path=${encodeURIComponent(path)}`);
        if (!res.ok) throw new Error(res.status);
        entries = await res.json();
    } catch (e) {
        if (seq !== loadSeq) return;
        entryList.innerHTML = "";
        statusMsg.textContent = "목록을 불러오지 못했습니다.";
        statusMsg.className = "status is-error";
        statusMsg.hidden = false;
        return;
    }
    if (seq !== loadSeq) return;
    statusMsg.hidden = true;
    const changed = path !== currentPath;
    currentPath = path;
    if (push && changed) history.pushState({ path }, "", urlForPath(path));
    renderBreadcrumb();
    btnUp.disabled = currentPath === "";
    renderEntries(entries);
    resetScroll();
}

function resetScroll() {
    window.scrollTo(0, 0);
    document.documentElement.scrollTop = 0;
    document.body.scrollTop = 0;
    entryList.scrollTop = 0;
    entryList.parentElement.scrollTop = 0;
}

function renderBreadcrumb() {
    currentPathEl.textContent = "";
    const parts = currentPath ? currentPath.split("/") : [];
    const addCurrent = (label) => {
        const span = document.createElement("span");
        span.className = "crumb is-current";
        span.textContent = label;
        span.setAttribute("aria-current", "page");
        currentPathEl.append(span);
    };
    if (parts.length === 0) {
        addCurrent("MyGo");
        return;
    }
    parts.forEach((name, i) => {
        if (i === parts.length - 1) {
            addCurrent(name);
            return;
        }
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "crumb";
        btn.textContent = name;
        const path = parts.slice(0, i + 1).join("/");
        btn.addEventListener("click", () => loadEntries(path));
        currentPathEl.append(btn);
        const sep = document.createElement("span");
        sep.className = "crumb-sep";
        sep.textContent = ">";
        sep.setAttribute("aria-hidden", "true");
        currentPathEl.append(sep);
    });
    currentPathEl.scrollLeft = currentPathEl.scrollWidth;
}

btnUp.addEventListener("click", () => loadEntries(""));

window.addEventListener("popstate", (e) => {
    loadEntries(e.state && typeof e.state.path === "string" ? e.state.path : pathFromUrl(), false);
});

// ---------- 파일 종류별 아이콘 (인라인 SVG, 28x28) ----------
const FILE_KIND_BY_EXT = {
    pdf: "pdf",
    epub: "epub",
    txt: "text", md: "text", doc: "text", docx: "text",
    png: "image", jpg: "image", jpeg: "image", gif: "image", webp: "image", svg: "image",
    mp4: "video", mov: "video", avi: "video", mkv: "video", webm: "video",
    mp3: "audio", wav: "audio", flac: "audio", m4a: "audio",
    zip: "archive", rar: "archive",
};

// 모서리가 접힌 문서 모양 바탕 (currentColor로 채움)
const DOC_BASE = '<path fill="currentColor" d="M6 2h11l7 7v16a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1V3a1 1 0 0 1 1-1z"/>' +
    '<path fill="#fff" fill-opacity=".4" d="M17 2l7 7h-6a1 1 0 0 1-1-1z"/>';
const FRAME_BASE = '<rect x="3" y="5" width="22" height="18" rx="3" fill="currentColor"/>';

const FILE_ICON_SVG = {
    pdf: DOC_BASE +
        '<text x="14.5" y="20.5" text-anchor="middle" font-family="Arial,Helvetica,sans-serif" font-size="7.5" font-weight="700" fill="#fff">PDF</text>',
    epub: '<path fill="currentColor" d="M7 3h14a2 2 0 0 1 2 2v18a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z"/>' +
        '<path fill="#fff" fill-opacity=".45" d="M5 5a2 2 0 0 1 2-2h2v22H7a2 2 0 0 1-2-2z"/>' +
        '<path fill="#fff" d="M14 3h6v10l-3-2.2L14 13z"/>',
    text: DOC_BASE +
        '<path stroke="#fff" stroke-width="1.8" stroke-linecap="round" d="M9.5 13.5h9M9.5 17h9M9.5 20.5h6"/>',
    image: FRAME_BASE +
        '<circle cx="9.5" cy="10.5" r="2" fill="#fff"/>' +
        '<path fill="#fff" d="M5 21l5.5-5.5 3.5 3.5 4-5 5 7z"/>',
    video: FRAME_BASE +
        '<path fill="#fff" d="M11.5 9.5v9l7.5-4.5z"/>',
    audio: FRAME_BASE +
        '<circle cx="11" cy="18" r="2.2" fill="#fff"/><circle cx="18" cy="16.5" r="2.2" fill="#fff"/>' +
        '<path fill="none" stroke="#fff" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" d="M13.2 18V9l7 -1.5v9"/>',
    archive: DOC_BASE +
        '<path fill="#fff" d="M13 3h2v2h-2zM15 5h2v2h-2zM13 7h2v2h-2zM15 9h2v2h-2z"/>' +
        '<rect x="12.2" y="13" width="4.6" height="6" rx="1.2" fill="none" stroke="#fff" stroke-width="1.6"/>',
};

function getFileKind(name) {
    const dot = name.lastIndexOf(".");
    if (dot <= 0 || dot === name.length - 1) return "";
    return FILE_KIND_BY_EXT[name.slice(dot + 1).toLowerCase()] || "";
}

// 아이콘 요소를 반환한다. 종류를 모르면 기존 CSS 기본 아이콘을 쓴다.
function createIcon(entry) {
    const icon = document.createElement("span");
    icon.setAttribute("aria-hidden", "true");
    if (entry.is_dir) {
        icon.className = "icon icon-dir";
        return icon;
    }
    const kind = getFileKind(entry.name);
    if (!kind) {
        icon.className = "icon icon-file";
        return icon;
    }
    icon.className = `icon icon-svg icon-${kind}`;
    // SVG 문자열은 위의 고정 상수이며 사용자 입력이 섞이지 않는다.
    icon.innerHTML = `<svg viewBox="0 0 28 28" width="28" height="28" focusable="false">${FILE_ICON_SVG[kind]}</svg>`;
    return icon;
}

function formatModTime(iso) {
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return "";
    const pad = (n) => String(n).padStart(2, "0");
    const year = d.getFullYear() === new Date().getFullYear() ? "" : `${d.getFullYear()}년 `;
    return `${year}${d.getMonth() + 1}월 ${d.getDate()}일 ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function formatSize(bytes) {
    if (!Number.isFinite(bytes) || bytes < 0) return "";
    const units = ["B", "KB", "MB", "GB", "TB"];
    let value = bytes;
    let i = 0;
    while (value >= 1024 && i < units.length - 1) {
        value /= 1024;
        i++;
    }
    const text = i === 0 || value >= 10 ? Math.round(value) : value.toFixed(1);
    return `${text} ${units[i]}`;
}

function buildInfo(entry) {
    const info = document.createElement("span");
    info.className = "info";

    const name = document.createElement("span");
    name.className = "name";
    name.textContent = entry.name;
    info.append(name);

    const meta = document.createElement("span");
    meta.className = "meta";
    const time = document.createElement("span");
    time.className = "meta-time";
    time.textContent = formatModTime(entry.mod_time);
    meta.append(time);
    if (!entry.is_dir) {
        const size = document.createElement("span");
        size.className = "meta-size";
        size.textContent = formatSize(entry.size);
        meta.append(size);
    }
    info.append(meta);
    return info;
}

function renderEntries(entries) {
    entryList.innerHTML = "";
    for (const entry of entries) {
        const itemPath = currentPath ? `${currentPath}/${entry.name}` : entry.name;
        const li = document.createElement("li");
        const icon = createIcon(entry);
        if (entry.is_dir) {
            const btn = document.createElement("button");
            btn.className = "entry is-dir";
            btn.type = "button";
            btn.addEventListener("click", () => loadEntries(itemPath));
            btn.append(icon, buildInfo(entry));
            li.append(btn);
        } else {
            const a = document.createElement("a");
            a.className = "entry is-file";
            a.href = `/api/files?path=${encodeURIComponent(itemPath)}`;
            a.download = entry.name;
            a.append(icon, buildInfo(entry));
            li.append(a);
        }
        entryList.append(li);
    }
}

const initialPath = pathFromUrl();
history.replaceState({ path: initialPath }, "", location.href);
currentPath = null;
loadEntries(initialPath, false);