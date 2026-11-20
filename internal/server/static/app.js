let currentPath = "";

const entryList = document.getElementById("entry-list");
const currentPathEl = document.getElementById("current-path");
const btnUp = document.getElementById("btn-up");

const statusMsg = document.getElementById("status-msg");
let loadSeq = 0;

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

function renderEntries(entries) {
    entryList.innerHTML = "";
    for (const entry of entries) {
        const itemPath = currentPath ? `${currentPath}/${entry.name}` : entry.name;
        const li = document.createElement("li");
        if (entry.is_dir) {
            const btn = document.createElement("button");
            btn.className = "entry is-dir";
            btn.type = "button"
            btn.addEventListener("click", () => {
                loadEntries(itemPath)
            })
            li.append(btn);

            const icon = document.createElement("span");
            icon.className = "icon icon-dir";
            icon.ariaHidden = true;
            btn.append(icon);

            const text = document.createElement("span");
            text.className = "name";
            text.textContent = entry.name;
            btn.append(text);
        } else {
            const a = document.createElement("a");
            a.className = "entry is-file";
            a.href = `/api/files?path=${encodeURIComponent(itemPath)}`;
            a.download = entry.name;
            li.append(a);

            const icon = document.createElement("span");
            icon.className = "icon icon-file";
            icon.ariaHidden = true;
            a.append(icon);

            const text = document.createElement("span");
            text.className = "name";
            text.textContent = entry.name;
            a.append(text);
        }
        entryList.append(li);
    }
}

const initialPath = pathFromUrl();
history.replaceState({ path: initialPath }, "", location.href);
currentPath = null;
loadEntries(initialPath, false);