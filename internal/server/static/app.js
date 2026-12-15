// ---------- 테마 (라이트/다크) ----------
const THEME_KEY = "mygo-theme";
const THEME_ICONS = {
    // 현재 다크 → 라이트로 전환하는 버튼에는 해, 현재 라이트 → 다크로 전환하는 버튼에는 달
    sun: '<circle cx="12" cy="12" r="4"/><path d="M12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6l1.4 1.4M17 17l1.4 1.4M5.6 18.4 7 17M17 7l1.4-1.4"/>',
    moon: '<path d="M20 14.5A8 8 0 1 1 9.5 4a6.5 6.5 0 0 0 10.5 10.5z"/>',
};
const darkQuery = window.matchMedia("(prefers-color-scheme: dark)");

function storedTheme() {
    try {
        const v = localStorage.getItem(THEME_KEY);
        return v === "dark" || v === "light" ? v : "";
    } catch (e) {
        return "";
    }
}

function activeTheme() {
    return document.documentElement.dataset.theme || (darkQuery.matches ? "dark" : "light");
}

function renderThemeButtons() {
    const dark = activeTheme() === "dark";
    document.querySelectorAll(".theme-toggle").forEach((btn) => {
        const label = dark ? "밝게 보기" : "어둡게 보기";
        btn.querySelector(".theme-label").textContent = label;
        btn.title = label; // 아이콘만 보이는 PC 헤더 버튼용 툴팁/접근성 이름
        btn.setAttribute("aria-label", label);
        btn.querySelector(".theme-icon").innerHTML = dark ? THEME_ICONS.sun : THEME_ICONS.moon;
    });
}

function setTheme(theme, save) {
    document.documentElement.dataset.theme = theme;
    if (save) {
        try { localStorage.setItem(THEME_KEY, theme); } catch (e) { /* 저장 불가 환경은 무시 */ }
    }
    renderThemeButtons();
}

// 저장된 값이 없으면 시스템 설정을 따르고, 시스템 설정이 바뀌면 함께 바뀐다.
if (storedTheme()) document.documentElement.dataset.theme = storedTheme();
else delete document.documentElement.dataset.theme;
renderThemeButtons();
darkQuery.addEventListener?.("change", () => {
    if (!storedTheme()) {
        delete document.documentElement.dataset.theme;
        renderThemeButtons();
    }
});
document.querySelectorAll(".theme-toggle").forEach((btn) => {
    btn.addEventListener("click", () => {
        setTheme(activeTheme() === "dark" ? "light" : "dark", true);
        closeMenu();
        closeListMenu();
    });
});

// ---------- 보호된 API 호출 ----------
// 세션이 만료되면 보호된 API는 401을 준다. 탐색기 코드는 이 래퍼로 호출하고,
// 401이면 즉시 로그인 화면으로 돌아간다(handleUnauthorized는 아래 인증 섹션에 있다).
class UnauthorizedError extends Error {
    constructor() {
        super("unauthorized");
        this.name = "UnauthorizedError";
    }
}

async function apiFetch(url, options) {
    const res = await fetch(url, { credentials: "same-origin", ...options });
    if (res.status === 401) {
        handleUnauthorized();
        throw new UnauthorizedError();
    }
    return res;
}

let currentPath = "";
const entryList = document.getElementById("entry-list");
const currentPathEl = document.getElementById("current-path");
const btnUp = document.getElementById("btn-up");

const statusMsg = document.getElementById("status-msg");
let loadSeq = 0;
let currentEntries = [];

// 브라우저가 뒤로가기/새로고침 시 이전 스크롤을 복원하지 않도록 직접 관리
if ("scrollRestoration" in history) history.scrollRestoration = "manual";

function pathFromUrl() {
    return new URLSearchParams(location.search).get("path") || "";
}

function fileFromUrl() {
    return new URLSearchParams(location.search).get("file") || "";
}

function queryFromUrl() {
    return (new URLSearchParams(location.search).get("q") || "").trim();
}

// file은 루트 기준 상대 경로(entry.path), query는 검색어다.
function urlForPath(path, file = "", query = "") {
    const q = [];
    if (path) q.push(`path=${encodeURIComponent(path).replace(/%2F/g, "/")}`);
    if (query) q.push(`q=${encodeURIComponent(query)}`);
    if (file) q.push(`file=${encodeURIComponent(file).replace(/%2F/g, "/")}`);
    return q.length ? `?${q.join("&")}` : location.pathname;
}

// 항목의 루트 기준 상대 경로. 응답의 entry.path를 그대로 쓰고, 없을 때만 현재 폴더 기준으로 만든다.
function entryPath(entry) {
    if (entry.path) return entry.path;
    return currentPath ? `${currentPath}/${entry.name}` : entry.name;
}

function parentPathOf(p) {
    const i = p.lastIndexOf("/");
    return i === -1 ? "" : p.slice(0, i);
}

// push: true면 히스토리에 새 항목 추가, false면 추가하지 않음(popstate/초기 로드)
// ---------- 정렬 (백엔드가 정렬한 순서를 그대로 렌더링한다) ----------
const SORT_KEYS = ["name", "mod_time"];
const ORDER_KEYS = ["asc", "desc"];
const sortBar = document.getElementById("sort-bar");
const sortOrderBtn = document.getElementById("sort-order");

function storedChoice(key, allowed, fallback) {
    let v = "";
    try { v = localStorage.getItem(key) || ""; } catch (e) { /* 무시 */ }
    return allowed.includes(v) ? v : fallback;
}

let sortBy = storedChoice("mygo-sort", SORT_KEYS, "name");
let sortOrder = storedChoice("mygo-order", ORDER_KEYS, "asc");

function renderSortControls() {
    sortBar.querySelectorAll(".sort-opt").forEach((b) => {
        b.setAttribute("aria-pressed", String(b.dataset.sort === sortBy));
    });
    const asc = sortOrder === "asc";
    document.getElementById("sort-order-arrow").textContent = asc ? "↑" : "↓";
    document.getElementById("sort-order-text").textContent = asc ? "오름차순" : "내림차순";
    sortOrderBtn.setAttribute("aria-label", asc ? "오름차순 (누르면 내림차순)" : "내림차순 (누르면 오름차순)");
}

function applySort(nextSort, nextOrder) {
    if (nextSort === sortBy && nextOrder === sortOrder) return;
    sortBy = nextSort;
    sortOrder = nextOrder;
    try {
        localStorage.setItem("mygo-sort", sortBy);
        localStorage.setItem("mygo-order", sortOrder);
    } catch (e) { /* 저장 불가 환경은 무시 */ }
    renderSortControls();
    loadEntries(currentPath, false, currentQuery); // 같은 폴더(검색어 유지)를 새 정렬로 다시 요청한다.
}

sortBar.querySelectorAll(".sort-opt").forEach((b) => {
    b.addEventListener("click", () => applySort(b.dataset.sort, sortOrder));
});
sortOrderBtn.addEventListener("click", () => applySort(sortBy, sortOrder === "asc" ? "desc" : "asc"));
renderSortControls();

const MAX_SEARCH_RESULTS = 200; // 백엔드 maxSearchResults와 같은 값
const searchNotice = document.getElementById("search-notice");
const searchProgress = document.getElementById("search-progress");
let currentQuery = "";
let listCtrl = null;
// 일반 탐색으로 불러온 현재 폴더 전체 목록. 1단 로컬 필터링과 검색어 삭제 시 즉시 복원에 쓴다.
let folderCache = null; // { path, sort, order, entries }
// 서버(하위 폴더 포함) 검색 결과를 기다리는 중인지
let searchPending = false;

function cachedFolder() {
    const c = folderCache;
    return c && c.path === currentPath && c.sort === sortBy && c.order === sortOrder ? c : null;
}

// 화면 목록을 덮어쓰지 않고 작은 배지로만 "하위 폴더 검색 중"을 표시한다.
function setSearchPending(on) {
    searchPending = on;
    searchProgress.hidden = !on;
}

// 진행 중인 목록 요청을 취소하고, 늦게 도착하는 응답도 무시되게 한다.
function cancelListRequest() {
    loadSeq++;
    if (listCtrl) listCtrl.abort();
    listCtrl = null;
}

// 요청 없이 목록을 바로 그린다(1단 로컬 필터링/캐시 복원).
function showEntries(entries) {
    currentEntries = entries;
    selectedKeys.clear();
    renderEntries(entries);
    updateSelectUi();
    renderListStatus();
    resetScroll();
}

// q가 비어 있으면 path의 직계 목록, 있으면 path 하위 재귀 검색 결과를 불러온다.
// push: true면 주소를 갱신한다(폴더가 바뀌면 pushState, 검색어만 바뀌면 replaceState).
// 성공하면 true, 실패하거나 더 새 요청에 밀려 취소되면 false를 반환한다.
async function loadEntries(path, push = true, q = "") {
    const seq = ++loadSeq;
    // 탐색(홈/경로/폴더/뒤로가기)으로 시작된 요청인지 이 요청에만 묶어 둔다. 취소돼도 다른 요청에 새지 않는다.
    const forceSync = forceSearchSync;
    forceSearchSync = false;
    if (listCtrl) listCtrl.abort(); // 진행 중인 이전 요청은 취소한다(백엔드 r.Context()도 취소된다).
    const ctrl = new AbortController();
    listCtrl = ctrl;
    // 검색은 기존 목록(1단 결과 등)을 그대로 둔 채 배지로만 진행 상태를 보여준다.
    setSearchPending(!!q);
    let entries;
    try {
        const params = new URLSearchParams({ path, sort: sortBy, order: sortOrder });
        if (q) params.set("q", q);
        const res = await apiFetch(`/api/entries?${params}`, { signal: ctrl.signal });
        if (!res.ok) throw new Error(res.status);
        entries = await res.json();
    } catch (e) {
        if (e.name === "AbortError" || ctrl.signal.aborted || seq !== loadSeq) return false;
        if (e.name === "UnauthorizedError") return false; // 로그인 화면으로 이미 전환됨
        setSearchPending(false);
        entryList.innerHTML = "";
        searchNotice.hidden = true;
        statusMsg.textContent = q ? "검색하지 못했습니다." : "목록을 불러오지 못했습니다.";
        statusMsg.className = "status is-error";
        statusMsg.hidden = false;
        return false;
    } finally {
        if (listCtrl === ctrl) listCtrl = null;
    }
    if (seq !== loadSeq) return false;
    if (!Array.isArray(entries)) entries = [];
    setSearchPending(false);
    if (!q) folderCache = { path, sort: sortBy, order: sortOrder, entries };
    const changed = path !== currentPath;
    const qChanged = q !== currentQuery;
    if (changed) setSelectMode(false); // 폴더가 바뀌면 선택 모드를 끝낸다.
    if (changed && !q) setSearchOpen(false); // 검색 없이 다른 폴더로 이동하면 하단 검색 바를 닫는다.
    currentPath = path;
    currentQuery = q;
    if (push && changed) history.pushState({ path, q }, "", urlForPath(path, "", q));
    else if (push && qChanged) history.replaceState({ path, q }, "", urlForPath(path, "", q));
    syncSearchInput(forceSync);
    renderBreadcrumb();
    btnUp.disabled = currentPath === "" && !currentQuery;
    currentEntries = entries;
    selectedKeys.clear();
    renderEntries(entries);
    updateSelectUi();
    renderListStatus();
    resetScroll();
    return true;
}

function renderListStatus() {
    const n = currentEntries.length;
    searchNotice.hidden = !(currentQuery && n >= MAX_SEARCH_RESULTS);
    searchNotice.textContent = `상위 ${MAX_SEARCH_RESULTS}개 결과만 표시됩니다.`;
    // 서버 결과를 기다리는 동안에는 "결과 없음"을 띄우지 않는다(하위 폴더에서 나올 수 있다).
    if (currentQuery && n === 0 && !searchPending) {
        statusMsg.textContent = `'${currentQuery}'에 대한 검색 결과가 없습니다.`;
        statusMsg.className = "status";
        statusMsg.hidden = false;
    } else {
        statusMsg.hidden = true;
    }
}

// ---------- 검색 입력 (하단 검색 바) ----------
const searchForm = document.getElementById("search-form");
const searchInput = document.getElementById("search-input");
const searchClear = document.getElementById("search-clear");
const searchToggle = document.getElementById("search-toggle");
const SEARCH_DEBOUNCE_MS = 300;
let searchTimer = null;
let searchOpen = false;

// 헤더 돋보기: 바가 열려 있거나 검색어가 적용 중이면 활성 표시
function renderSearchToggle() {
    searchToggle.setAttribute("aria-expanded", String(searchOpen));
    searchToggle.classList.toggle("is-active", searchOpen || !!currentQuery);
}

// 바 오른쪽 버튼: 글자가 있으면 지우기(×), 비어 있으면 닫기(접기)
function renderSearchClear() {
    const hasText = searchInput.value !== "";
    searchClear.classList.toggle("has-text", hasText);
    searchClear.setAttribute("aria-label", hasText ? "검색어 지우기" : "검색 닫기");
}

function setSearchOpen(open, focus = false) {
    if (searchOpen !== open) {
        searchOpen = open;
        searchForm.hidden = !open;
        document.documentElement.classList.toggle("search-open", open);
        if (!open && document.activeElement === searchInput) searchInput.blur();
        renderSearchToggle();
        updateKeyboardOffset();
    }
    // 모바일에서 키보드가 뜨려면 사용자 동작(클릭) 안에서 바로 focus()해야 한다.
    if (open && focus) searchInput.focus({ preventScroll: true });
}

// 주소/탐색으로 검색어가 바뀌었을 때 입력창을 맞춘다. 입력 중인 앞뒤 공백은 건드리지 않는다.
// 다음 loadEntries 한 번에만 적용: 입력창 포커스와 관계없이 값을 검색어에 맞춘다.
let forceSearchSync = false;

function syncSearchInput(force = false) {
    // 입력창에 포커스가 있으면 값은 사용자 것이다. 서버 응답 때 덮어쓰면 IME 조합(한글, 한자 변환)이 끊긴다.
    // 값은 탐색(뒤로가기, 폴더 이동, /?q= 진입)으로 검색어가 바뀌었을 때만 맞춘다.
    // 단, 홈/경로/폴더 이동과 뒤로가기는 사용자가 직접 고른 탐색이므로 포커스가 남아 있어도 맞춘다.
    const sync = force || document.activeElement !== searchInput;
    if (sync && searchInput.value.trim() !== currentQuery) searchInput.value = currentQuery;
    // /?q= 직접 진입이나 뒤로가기로 검색 상태가 복원되면 바도 함께 연다.
    if (currentQuery) setSearchOpen(true);
    renderSearchClear();
    renderSearchToggle();
}

function normalizeForSearch(s) {
    return s.normalize("NFC").toLowerCase();
}

// 1단: 캐시된 현재 폴더 목록에서 이름으로 바로 거른다(0ms, 요청 없음).
function applyLocalFilter(q) {
    currentQuery = q;
    history.replaceState({ path: currentPath, q }, "", urlForPath(currentPath, "", q));
    btnUp.disabled = false;
    renderSearchToggle();
    setSearchPending(true); // 곧 2단 서버 검색이 이어진다
    const cache = cachedFolder();
    if (cache) {
        const nq = normalizeForSearch(q);
        showEntries(cache.entries.filter((e) => normalizeForSearch(e.name).includes(nq)));
    } else {
        renderListStatus(); // 캐시가 없으면(예: /?q= 직접 진입) 기존 목록을 둔 채 서버 결과를 기다린다.
    }
}

// 검색어를 모두 지웠을 때: 서버 요청 없이 캐시된 폴더 목록으로 즉시 복원한다.
function restoreFolder() {
    cancelListRequest();
    setSearchPending(false);
    const cache = cachedFolder();
    if (!cache) {
        loadEntries(currentPath, true, "");
        return;
    }
    currentQuery = "";
    history.replaceState({ path: currentPath, q: "" }, "", urlForPath(currentPath));
    btnUp.disabled = currentPath === "";
    renderSearchToggle();
    showEntries(cache.entries);
}

// 입력값을 1단(즉시)과 2단(디바운스 후 서버)으로 반영한다. immediate면 서버 검색을 바로 보낸다.
function runSearch(immediate = false) {
    clearTimeout(searchTimer);
    searchTimer = null;
    const q = searchInput.value.trim();
    if (!q) {
        if (currentQuery || searchPending) restoreFolder();
        return;
    }
    if (q !== currentQuery) applyLocalFilter(q);
    else if (!searchPending && !immediate) return; // 앞뒤 공백만 바뀐 경우
    const start = () => {
        searchTimer = null;
        loadEntries(currentPath, true, q);
    };
    if (immediate) start();
    else searchTimer = setTimeout(start, SEARCH_DEBOUNCE_MS);
}

function clearSearch() {
    searchInput.value = "";
    renderSearchClear();
    runSearch();
}

// 글자가 있으면 먼저 지우고, 비어 있으면 바를 닫는다(× 두 번 = 지우고 닫기).
function clearOrCloseSearch() {
    if (searchInput.value !== "") {
        clearSearch();
        searchInput.focus({ preventScroll: true });
    } else {
        clearSearch(); // 공백만 있던 검색어가 적용돼 있으면 정리
        setSearchOpen(false);
    }
}

searchToggle.addEventListener("click", () => {
    // 닫을 때 검색어는 그대로 둔다(결과 유지, 돋보기는 활성 표시).
    if (searchOpen) setSearchOpen(false);
    else setSearchOpen(true, true);
});
// 모바일 키보드는 영어도 자동완성 때문에 조합 상태로 입력되므로, 조합 중에도 실시간 검색을 그대로 돌린다.
searchInput.addEventListener("input", () => {
    renderSearchClear();
    runSearch(); // 1단은 즉시, 2단은 300ms 뒤
});
let imeEnter = false; // IME 확정용 Enter가 폼 제출(즉시 검색 + blur)로 이어지지 않게 표시
searchForm.addEventListener("submit", (e) => {
    e.preventDefault();
    if (imeEnter) return; // 변환 확정 Enter는 검색 제출이 아니다
    if (searchTimer) runSearch(true); // Enter는 디바운스를 기다리지 않고 바로 서버 검색
    searchInput.blur(); // 모바일 키보드를 내린다
});
searchInput.addEventListener("keydown", (e) => {
    // 조합 중 키는 IME가 처리한다(확정 Enter, 변환 취소 Esc).
    const imeKey = e.isComposing || e.keyCode === 229;
    if (e.key === "Enter" && imeKey) {
        imeEnter = true;
        setTimeout(() => { imeEnter = false; }, 0);
        return;
    }
    if (e.key === "Escape" && !imeKey) {
        e.preventDefault();
        clearOrCloseSearch();
    }
});
searchClear.addEventListener("click", clearOrCloseSearch);

// ---------- 가상 키보드 대응 ----------
// Android Chrome/삼성 인터넷은 viewport의 interactive-widget=resizes-content로 화면이 줄어든다.
// 이를 지원하지 않는 브라우저(iOS Safari 등)는 visualViewport로 키보드 높이만큼 바를 올린다.
function updateKeyboardOffset() {
    const vv = window.visualViewport;
    let offset = 0;
    if (vv && searchOpen) offset = Math.max(0, Math.round(window.innerHeight - vv.height - vv.offsetTop));
    document.documentElement.style.setProperty("--kb-offset", `${offset}px`);
    document.documentElement.classList.toggle("kb-open", offset > 0);
}
if (window.visualViewport) {
    window.visualViewport.addEventListener("resize", updateKeyboardOffset);
    window.visualViewport.addEventListener("scroll", updateKeyboardOffset);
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
        btn.addEventListener("click", () => navigateTo(path));
        currentPathEl.append(btn);
        const sep = document.createElement("span");
        sep.className = "crumb-sep";
        sep.textContent = ">";
        sep.setAttribute("aria-hidden", "true");
        currentPathEl.append(sep);
    });
    scrollBreadcrumbToEnd();
}
// 현재 위치(맨 오른쪽)가 항상 보이게 한다. 레이아웃이 확정된 다음 프레임에서도 한 번 더 맞춘다.
function scrollBreadcrumbToEnd() {
    currentPathEl.scrollLeft = currentPathEl.scrollWidth;
    requestAnimationFrame(() => { currentPathEl.scrollLeft = currentPathEl.scrollWidth; });
}
// PC 마우스 휠(세로)을 가로 스크롤로 바꾼다. 실제로 가로로 움직일 때만 기본 동작을 막는다.
currentPathEl.addEventListener("wheel", (e) => {
    if (e.ctrlKey || e.deltaX !== 0 || e.deltaY === 0) return; // 확대/가로 입력(트랙패드)은 그대로 둔다
    const el = currentPathEl;
    if (el.scrollWidth <= el.clientWidth) return;
    const before = el.scrollLeft;
    el.scrollLeft += e.deltaY;
    if (el.scrollLeft !== before) e.preventDefault();
}, { passive: false });

// 경로/홈/폴더 이동은 q 없이 호출하므로 검색어가 초기화된다.
function navigateTo(path) {
    clearTimeout(searchTimer);
    forceSearchSync = true;
    loadEntries(path);
}

btnUp.addEventListener("click", () => navigateTo(""));

window.addEventListener("popstate", async (e) => {
    if (authState !== "ok") return; // 로그인 화면에서는 탐색하지 않는다(로그인 후 주소 기준으로 다시 불러온다)
    clearTimeout(searchTimer);
    forceSearchSync = true;
    const state = e.state || {};
    await applyLocation(pathFromUrl(), fileFromUrl(), queryFromUrl());
    forceSearchSync = false; // 목록을 다시 불러오지 않은 경우에도 다음 요청으로 새지 않게 한다.
    // 검색 결과에서 폴더로 들어갔다가 돌아온 경우, 떠날 때의 스크롤 위치를 복원한다.
    if (typeof state.scrollY === "number" && !isViewerOpen() && state.q === currentQuery) {
        window.scrollTo(0, state.scrollY);
    }
});

// ---------- 검색 결과 → 부모 폴더에서 파일 위치 보여주기 ----------
function prefersReducedMotion() {
    return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

async function revealInFolder(filePath) {
    clearTimeout(searchTimer);
    const parent = parentPathOf(filePath); // 루트 파일이면 ""
    // 뒤로가기로 돌아올 검색 화면의 스크롤 위치를 현재 히스토리 항목에 남긴다.
    history.replaceState({ ...(history.state || {}), path: currentPath, q: currentQuery, scrollY: window.scrollY },
        "", location.href);
    // 부모가 검색 범위 폴더와 같아도 히스토리 항목을 새로 쌓아야 뒤로가기로 검색 결과에 돌아온다.
    forceSearchSync = true;
    if (!(await loadEntries(parent, false, ""))) return;
    history.pushState({ path: parent, q: "" }, "", urlForPath(parent));
    const li = Array.from(entryList.children).find((el) => el.dataset.key === filePath);
    if (!li) return;
    // 렌더링과 이름 말줄임 계산이 끝난 다음 프레임에 스크롤한다.
    requestAnimationFrame(() => {
        // block: "center"는 목록 맨 위/아래 항목이면 브라우저가 스크롤 가능한 범위에서 자연스럽게 멈춘다.
        li.scrollIntoView({ behavior: prefersReducedMotion() ? "auto" : "smooth", block: "center" });
        li.classList.remove("is-highlighted");
        void li.offsetWidth; // 같은 항목을 다시 강조할 때 애니메이션을 처음부터 재생한다.
        li.classList.add("is-highlighted");
        li.addEventListener("animationend", () => li.classList.remove("is-highlighted"), { once: true });
        const row = li.querySelector(".entry");
        if (row && document.activeElement !== searchInput) row.focus({ preventScroll: true });
    });
}

async function applyLocation(path, file, q = "") {
    if (!file) closeViewer();
    if (path !== currentPath || q !== currentQuery) {
        await loadEntries(path, false, q);
        if (path !== currentPath || q !== currentQuery) return;
    }
    if (file) {
        if (!openViewer(file, false)) closeViewer();
    }
}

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
    name.dataset.full = entry.name; // 중간 말줄임/토스트용 전체 이름
    info.append(name);
    if (currentQuery) {
        // 검색 결과: 같은 이름을 구분할 수 있게 부모 경로를 보조 텍스트로 붙인다.
        const parent = parentPathOf(entryPath(entry)) || "MyGo";
        const sub = document.createElement("span");
        sub.className = "sub-path";
        sub.textContent = parent;
        sub.dataset.full = parent;
        info.append(sub);
    }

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

const DOWNLOAD_SVG = '<svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" ' +
    'stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">' +
    '<path d="M12 4v11"/><path d="M7 10.5l5 5 5-5"/><path d="M5 20h14"/></svg>';

// ---------- 중간 말줄임 ----------
const ELLIPSIS = "...";
let measureCtx = null;

function middleEllipsis(full, maxWidth, measure) {
    if (measure(full) <= maxWidth) return full;
    const dot = full.lastIndexOf(".");
    const extLen = dot > 0 ? full.length - dot : 0; // 점 포함 확장자 길이
    const chars = Array.from(full);
    const fits = (n) => {
        const tail = Math.min(n - 1, Math.max(extLen + 3, Math.round(n * 0.4)));
        const head = n - tail;
        return chars.slice(0, head).join("") + ELLIPSIS + chars.slice(chars.length - tail).join("");
    };
    let lo = 2, hi = chars.length - 1, best = fits(2);
    while (lo <= hi) {
        const mid = (lo + hi) >> 1;
        const s = fits(mid);
        if (measure(s) <= maxWidth) {
            best = s;
            lo = mid + 1;
        } else {
            hi = mid - 1;
        }
    }
    return best;
}

// 각 이름 칸의 실제 너비에 맞춰 다시 계산한다. 읽기와 쓰기를 분리해 레이아웃 재계산을 줄인다.
function fitNames() {
    const els = Array.from(entryList.querySelectorAll(".name[data-full], .sub-path[data-full]"));
    if (els.length === 0) return;
    const widths = els.map((el) => el.clientWidth);
    if (!widths.some((w) => w > 0)) return; // 목록이 숨겨진 상태(뷰어 문서 모드)
    if (!measureCtx) measureCtx = document.createElement("canvas").getContext("2d");
    const fonts = new Map(); // 이름과 부모 경로는 글자 크기가 달라 클래스별로 잰다.
    const measure = (s) => measureCtx.measureText(s).width;
    els.forEach((el, i) => {
        if (widths[i] <= 0) return;
        const cls = el.className;
        if (!fonts.has(cls)) {
            const cs = getComputedStyle(el);
            fonts.set(cls, `${cs.fontStyle} ${cs.fontWeight} ${cs.fontSize} ${cs.fontFamily}`);
        }
        measureCtx.font = fonts.get(cls);
        const next = middleEllipsis(el.dataset.full, widths[i] - 2, measure);
        if (el.textContent !== next) el.textContent = next;
    });
}

let fitQueued = false;
function scheduleFit() {
    if (fitQueued) return;
    fitQueued = true;
    requestAnimationFrame(() => {
        fitQueued = false;
        fitNames();
    });
}

if ("ResizeObserver" in window) new ResizeObserver(scheduleFit).observe(entryList);
window.addEventListener("resize", scheduleFit);

// ---------- 길게 누르기: 전체 이름 토스트 ----------
const toastEl = document.getElementById("toast");
const LONG_PRESS_MS = 500;
const LONG_PRESS_MOVE = 10;
let toastTimer = null;
let lpTimer = null;
let lpStart = null;
let lpFired = false;
let lastTouchAt = 0;

function showToast(message) {
    toastEl.textContent = message;
    toastEl.hidden = false;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { toastEl.hidden = true; }, 2500);
}

function cancelLongPress() {
    clearTimeout(lpTimer);
    lpTimer = null;
}

// ---------- 선택 모드: 꾹 누르고 드래그하는 범위 선택 ----------
const RANGE_PRESS_MS = 400;
const RANGE_EDGE = 50;      // 상/하단 자동 스크롤 감지 영역(px)
const RANGE_MAX_SPEED = 16; // 프레임당 최대 스크롤(px)
let rangeDrag = null;

function liIndex(li) {
    return Array.prototype.indexOf.call(entryList.children, li);
}

function clamp(v, lo, hi) {
    return Math.min(Math.max(v, lo), hi);
}

// 시작 항목의 반전 상태(state)를 anchor~current 범위에 적용한다. 범위 밖은 드래그 시작 전 상태로 되돌린다.
function applyRange(current) {
    const d = rangeDrag;
    const lo = Math.min(d.anchor, current);
    const hi = Math.max(d.anchor, current);
    const from = d.lo === -1 ? lo : Math.min(lo, d.lo);
    const to = d.lo === -1 ? hi : Math.max(hi, d.hi);
    const items = entryList.children;
    for (let i = from; i <= to; i++) {
        const li = items[i];
        if (!li || !li.dataset.key) continue;
        const name = li.dataset.key;
        const want = i >= lo && i <= hi ? d.state : d.baseline.has(name);
        if (want) selectedKeys.add(name);
        else selectedKeys.delete(name);
        applySelectedState(li, name);
    }
    d.lo = lo;
    d.hi = hi;
    d.current = current;
    updateSelectUi();
}

// 손가락 아래 항목의 인덱스. 툴바/액션 바 위로 벗어나면 목록 영역 안쪽으로 보정해서 찾는다.
function rangeIndexAtPoint() {
    const d = rangeDrag;
    const top = selectBar.getBoundingClientRect().bottom;
    const bottom = actionBar.getBoundingClientRect().top;
    const rect = entryList.getBoundingClientRect();
    const x = clamp(d.x, rect.left + 1, rect.right - 1);
    const y = clamp(d.y, top + 1, bottom - 1);
    const el = document.elementFromPoint(x, y);
    const li = el && el.closest ? el.closest("#entry-list > li") : null;
    return li ? liIndex(li) : -1;
}

function updateRangeAtPoint() {
    const idx = rangeIndexAtPoint();
    if (idx !== -1 && idx !== rangeDrag.current) applyRange(idx);
}

function rangeTick() {
    const d = rangeDrag;
    if (!d) return;
    const top = selectBar.getBoundingClientRect().bottom;
    const bottom = actionBar.getBoundingClientRect().top;
    let speed = 0;
    if (d.y < top + RANGE_EDGE) {
        speed = -RANGE_MAX_SPEED * Math.min(1, (top + RANGE_EDGE - d.y) / RANGE_EDGE);
    } else if (d.y > bottom - RANGE_EDGE) {
        speed = RANGE_MAX_SPEED * Math.min(1, (d.y - (bottom - RANGE_EDGE)) / RANGE_EDGE);
    }
    if (speed) {
        const step = Math.sign(speed) * Math.max(1, Math.round(Math.abs(speed)));
        window.scrollBy(0, step);
        updateRangeAtPoint(); // 스크롤로 손가락 아래 항목이 바뀐다
    }
    d.raf = requestAnimationFrame(rangeTick);
}

function startRangeDrag(li, point) {
    const name = li.dataset.key;
    rangeDrag = {
        anchor: liIndex(li),
        state: !selectedKeys.has(name),
        baseline: new Set(selectedKeys),
        lo: -1, hi: -1, current: -1,
        x: point.x, y: point.y, raf: 0, li,
    };
    li.classList.add("is-drag-anchor");
    entryList.classList.add("is-range-dragging");
    applyRange(rangeDrag.anchor);
    if (navigator.vibrate) {
        try { navigator.vibrate(20); } catch (err) { /* 무시 */ }
    }
    rangeDrag.raf = requestAnimationFrame(rangeTick);
}

// 선택 결과와 선택 모드는 그대로 두고 드래그 상태만 끝낸다.
function endRangeDrag() {
    if (!rangeDrag) return;
    cancelAnimationFrame(rangeDrag.raf);
    rangeDrag.li.classList.remove("is-drag-anchor");
    entryList.classList.remove("is-range-dragging");
    rangeDrag = null;
}

entryList.addEventListener("touchstart", (e) => {
    lastTouchAt = Date.now();
    lpFired = false;
    cancelLongPress();
    if (rangeDrag || e.touches.length !== 1) return;
    const row = e.target.closest(".entry");
    if (!row) return;
    const t = e.touches[0];
    lpStart = { x: t.clientX, y: t.clientY };
    const li = row.closest("li");
    const ranged = selectMode && li && li.dataset.key; // 선택 모드의 파일 행
    lpTimer = setTimeout(() => {
        lpTimer = null;
        lpFired = true; // 손을 뗄 때 따라오는 click을 막는다
        if (ranged) {
            startRangeDrag(li, lpStart);
            return;
        }
        const nameEl = row.querySelector(".name");
        showToast(nameEl ? nameEl.dataset.full : "");
        if (navigator.vibrate) {
            try { navigator.vibrate(10); } catch (err) { /* 무시 */ }
        }
    }, ranged ? RANGE_PRESS_MS : LONG_PRESS_MS);
}, { passive: true });

// 범위 선택 중에는 preventDefault로 화면 스크롤을 막아야 하므로 passive: false.
entryList.addEventListener("touchmove", (e) => {
    const t = e.touches[0];
    if (rangeDrag) {
        e.preventDefault();
        rangeDrag.x = t.clientX;
        rangeDrag.y = t.clientY;
        updateRangeAtPoint();
        return;
    }
    if (!lpTimer || !lpStart) return;
    // 꾹 누르기 전에 움직이면(스크롤/스와이프) 취소한다.
    if (Math.abs(t.clientX - lpStart.x) > LONG_PRESS_MOVE || Math.abs(t.clientY - lpStart.y) > LONG_PRESS_MOVE) {
        cancelLongPress();
    }
}, { passive: false });

function endLongPress() {
    cancelLongPress();
    endRangeDrag();
    // 길게 누른 뒤 손을 뗄 때 따라오는 click(열기/선택)을 한 번 막는다.
    if (lpFired) setTimeout(() => { lpFired = false; }, 700);
}
entryList.addEventListener("touchend", endLongPress);
entryList.addEventListener("touchcancel", endLongPress);
window.addEventListener("scroll", cancelLongPress, { passive: true });

// 캡처 단계에서 가로채 행의 click 핸들러가 실행되지 않게 한다.
entryList.addEventListener("click", (e) => {
    if (!lpFired) return;
    lpFired = false;
    e.preventDefault();
    e.stopPropagation();
}, true);

// 길게 누를 때 브라우저의 링크 컨텍스트 메뉴/드래그 미리보기가 뜨지 않게 한다.
// 일반 모드의 마우스 우클릭과 링크 드래그는 그대로 둔다.
function blockNativeGesture(e) {
    if (selectMode || Date.now() - lastTouchAt < 1500) e.preventDefault();
}
entryList.addEventListener("contextmenu", blockNativeGesture);
entryList.addEventListener("dragstart", blockNativeGesture);

// 선택 모드에서는 파일 행의 href를 떼어 브라우저가 링크 드래그 UI를 띄우지 못하게 한다.
function setRowLink(row, enabled) {
    if (row.classList.contains("is-dir")) {
        // 폴더 행(button)은 링크가 없으므로 선택 모드 동안 체크박스 역할만 알린다.
        if (enabled) row.removeAttribute("role");
        else row.setAttribute("role", "checkbox");
        return;
    }
    if (enabled) {
        if (row.dataset.href) {
            row.setAttribute("href", row.dataset.href);
            delete row.dataset.href;
        }
        row.removeAttribute("role");
    } else {
        const href = row.getAttribute("href");
        if (href !== null) {
            row.dataset.href = href;
            row.removeAttribute("href");
        }
        row.setAttribute("role", "checkbox");
    }
}

function syncRowLinks() {
    entryList.querySelectorAll(".entry.is-file, .entry.is-dir").forEach((row) => setRowLink(row, !selectMode));
}

// ---------- 파일 선택 모드 ----------
const selectBar = document.getElementById("select-bar");
const selectCount = document.getElementById("select-count");
const selectAllBtn = document.getElementById("select-all");
const selectCancelBtn = document.getElementById("select-cancel");
const actionBar = document.getElementById("action-bar");
const actionDownload = document.getElementById("action-download");
const listMenuBtn = document.getElementById("list-menu-btn");
const listMenu = document.getElementById("list-menu");
const listSelectBtn = document.getElementById("list-select");
const mainBar = document.getElementById("main-bar");

let selectMode = false;
const selectedKeys = new Set();

function createCheck() {
    const box = document.createElement("span");
    box.className = "check";
    box.setAttribute("aria-hidden", "true");
    return box;
}

function applySelectedState(li, name) {
    const on = selectedKeys.has(name);
    li.classList.toggle("is-selected", on);
    const row = li.querySelector(".entry");
    if (row) row.setAttribute("aria-checked", String(on));
}

// 선택 가능한 항목: 파일과 폴더 모두
function selectableEntries() {
    return currentEntries;
}
function updateSelectUi() {
    const total = selectableEntries().length;
    const n = selectedKeys.size;
    selectCount.textContent = `${n}개 선택됨`;
    selectAllBtn.textContent = total > 0 && n === total ? "전체 해제" : "전체 선택";
    selectAllBtn.disabled = total === 0;
    actionDownload.disabled = n === 0;
    actionDownload.querySelector("span").textContent = n ? `다운로드 (${n})` : "다운로드";
}

function toggleSelected(name, li) {
    if (selectedKeys.has(name)) selectedKeys.delete(name);
    else selectedKeys.add(name);
    applySelectedState(li, name);
    updateSelectUi();
}

function setSelectMode(on) {
    if (selectMode === on) return;
    selectMode = on;
    selectedKeys.clear();
    document.documentElement.classList.toggle("select-mode", on);
    endRangeDrag();
    syncRowLinks();
    selectBar.hidden = !on;
    actionBar.hidden = !on;
    mainBar.hidden = on;
    closeListMenu();
    entryList.querySelectorAll("li[data-key]").forEach((li) => applySelectedState(li, li.dataset.key));
    entryList.classList.toggle("is-selecting", on);
    updateSelectUi();
    scheduleFit();
}

function closeListMenu() {
    listMenu.hidden = true;
    listMenuBtn.setAttribute("aria-expanded", "false");
}

listMenuBtn.addEventListener("click", (e) => {
    e.stopPropagation();
    const open = listMenu.hidden;
    listMenu.hidden = !open;
    listMenuBtn.setAttribute("aria-expanded", String(open));
});
document.addEventListener("click", (e) => {
    if (!listMenu.hidden && !e.target.closest("#list-menu")) closeListMenu();
});
listSelectBtn.addEventListener("click", () => setSelectMode(true));
document.getElementById("hdr-select").addEventListener("click", () => setSelectMode(true));
selectCancelBtn.addEventListener("click", () => setSelectMode(false));
selectAllBtn.addEventListener("click", () => {
    const items = selectableEntries();
    const all = items.length > 0 && selectedKeys.size === items.length;
    selectedKeys.clear();
    if (!all) items.forEach((f) => selectedKeys.add(entryPath(f)));
    entryList.querySelectorAll("li[data-key]").forEach((li) => applySelectedState(li, li.dataset.key));
    updateSelectUi();
});

// ---------- 다운로드 ----------
// 파일 1개: GET /api/files 로 그대로 받는다.
function downloadFile(path, name) {
    const a = document.createElement("a");
    a.href = `/api/files?path=${encodeURIComponent(path)}`;
    a.download = name;
    a.hidden = true;
    document.body.append(a);
    a.click();
    a.remove();
}

// 그 외(2개 이상, 또는 폴더 포함): POST /api/download-zip 으로 서버가 ZIP을 스트리밍한다.
// fetch + Blob은 쓰지 않는다. 대용량 ZIP을 메모리에 모으게 되고(OOM), await 뒤에는
// 모바일 브라우저가 사용자 동작으로 보지 않아 다운로드를 막는다. 네이티브 폼 전송은
// 브라우저가 응답을 바로 다운로드 관리자로 넘긴다.
function downloadZip(paths) {
    const form = document.createElement("form");
    form.method = "POST";
    form.action = "/api/download-zip";
    form.style.display = "none";
    for (const p of paths) {
        const input = document.createElement("input");
        input.type = "hidden";
        input.name = "paths";
        input.value = p;
        form.append(input);
    }
    document.body.appendChild(form);
    form.submit();
    form.remove();
}

// 클릭 핸들러 안에서 동기적으로 호출해야 한다(사용자 동작 유지).
function downloadFiles(items) {
    if (items.length === 0) return;
    if (items.length === 1 && !items[0].is_dir) downloadFile(items[0].path, items[0].name);
    else downloadZip(items.map((it) => it.path));
}

actionDownload.addEventListener("click", () => {
    if (selectedKeys.size === 0) return;
    if (authState !== "ok") return;
    // 화면 순서대로 선택 항목을 모은 뒤 선택 모드를 끝낸다.
    const items = selectableEntries()
        .filter((e) => selectedKeys.has(entryPath(e)))
        .map((e) => ({ name: e.name, path: entryPath(e), is_dir: e.is_dir }));
    downloadFiles(items);
    setSelectMode(false);
});

function renderEntries(entries) {
    // 목록을 갈아끼워도 검색창 포커스(와 IME 조합)는 그대로 둔다.
    const keepSearchFocus = document.activeElement === searchInput;
    renderEntriesInner(entries);
    if (keepSearchFocus && document.activeElement !== searchInput) searchInput.focus({ preventScroll: true });
}

function renderEntriesInner(entries) {
    entryList.innerHTML = "";
    entryList.classList.toggle("is-selecting", selectMode);
    for (const entry of entries) {
        const itemPath = entryPath(entry);
        const li = document.createElement("li");
        const icon = createIcon(entry);
        if (entry.is_dir) {
            const btn = document.createElement("button");
            btn.className = "entry is-dir";
            btn.title = currentQuery ? itemPath : entry.name;
            btn.type = "button";
            btn.addEventListener("click", () => {
                // 선택 모드에서는 하위 폴더로 이동하지 않고 선택을 토글한다.
                if (selectMode) {
                    toggleSelected(itemPath, li);
                    return;
                }
                navigateTo(itemPath); // 검색 결과의 폴더도 검색어를 비우고 해당 폴더로 이동한다.
            });
            btn.append(createCheck(), icon, buildInfo(entry));
            li.append(btn);
            li.dataset.key = itemPath;
            applySelectedState(li, itemPath);
        } else {
            const open = document.createElement("a");
            open.className = "entry is-file";
            open.title = currentQuery ? itemPath : entry.name;
            open.href = fileUrl(entry, true);
            // 같은 탭의 뷰어로 연다. 수정키/가운데 클릭은 브라우저 기본 동작에 맡긴다.
            open.addEventListener("click", (e) => {
                if (selectMode) {
                    e.preventDefault();
                    toggleSelected(itemPath, li);
                    return;
                }
                if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
                e.preventDefault();
                // 검색 결과의 파일은 뷰어 대신 파일이 들어 있는 폴더로 이동해 위치를 보여준다.
                if (currentQuery) revealInFolder(itemPath);
                else openViewer(itemPath, true);
            });
            open.append(createCheck(), icon, buildInfo(entry));
            li.append(open);
            li.dataset.key = itemPath;
            applySelectedState(li, itemPath);
        }
        entryList.append(li);
    }
    if (selectMode) syncRowLinks();
    fitNames();
}

const viewer = document.getElementById("viewer");
const viewerSlides = document.getElementById("viewer-slides");
const viewerStage = document.getElementById("viewer-stage");
const viewerName = document.getElementById("viewer-name");
const viewerCount = document.getElementById("viewer-count");
const viewerDownload = document.getElementById("viewer-download");
const viewerPrev = document.getElementById("viewer-prev");
const viewerNext = document.getElementById("viewer-next");

// 브라우저가 직접 보여줄 수 있는 형식만 뷰어 대상이다.
const PREVIEW_KIND_BY_EXT = {
    png: "image", jpg: "image", jpeg: "image", gif: "image", webp: "image", svg: "image",
    mp4: "video", mov: "video", avi: "video", mkv: "video", webm: "video",
    // doc/docx는 텍스트 아이콘이지만 브라우저가 렌더링하지 못해 미리보기 대상에서 뺀다.
    txt: "text", md: "text",
};

function previewKind(name) {
    const dot = name.lastIndexOf(".");
    if (dot <= 0 || dot === name.length - 1) return "";
    return PREVIEW_KIND_BY_EXT[name.slice(dot + 1).toLowerCase()] || "";
}

const viewerClose = document.getElementById("viewer-close");
const viewerMenu = document.getElementById("viewer-menu");
const viewerMenuBtn = document.getElementById("viewer-menu-btn");
const viewerModeBtn = document.getElementById("viewer-mode");
const viewerModeLabel = document.getElementById("viewer-mode-label");
const viewerSpreadBtn = document.getElementById("viewer-spread");
const viewerSpreadLabel = document.getElementById("viewer-spread-label");
const viewerSpreadIcon = document.getElementById("viewer-spread-icon");
const SPREAD_ICON_TWO = '<rect x="3" y="5" width="8" height="14" rx="1.5"/><rect x="13" y="5" width="8" height="14" rx="1.5"/>';
const SPREAD_ICON_ONE = '<rect x="7" y="4" width="10" height="16" rx="1.5"/>';
const viewerRtlBtn = document.getElementById("viewer-rtl");

function loadPref(key, fallback) {
    try {
        return localStorage.getItem(key) || fallback;
    } catch (e) {
        return fallback;
    }
}

function savePref(key, value) {
    try {
        localStorage.setItem(key, value);
    } catch (e) { /* 저장 불가 환경은 무시 */ }
}

let viewerItems = [];
let listScrollY = 0; // 뷰어를 열 때의 목록 스크롤 위치(닫을 때 복원)
let viewerIndex = -1;
let viewerSlide = null;
// "horizontal": 한 장(또는 두 장)씩 넘김, "vertical": 이미지를 세로로 이어서 스크롤
let viewerMode = loadPref("viewer.mode", "horizontal") === "vertical" ? "vertical" : "horizontal";
let viewerSpread = loadPref("viewer.spread", "0") === "1";
// 2장씩 보기에서 오른쪽→왼쪽으로 읽기
let viewerRtl = loadPref("viewer.rtl", "0") === "1";

// 파일명을 좌우로 밀 때 파일 넘김 스와이프가 반응하지 않도록 터치 전파를 막는다.
["touchstart", "touchmove", "touchend"].forEach((type) => {
    viewerName.addEventListener(type, (e) => e.stopPropagation(), { passive: true });
});

function isViewerOpen() {
    return !viewer.hidden;
}

function isVerticalActive() {
    return !!viewerSlide && viewerSlide.classList.contains("is-vertical");
}

// ---------- 상단 툴바 표시 상태 (유일한 진입점) ----------
// 탭 토글, 전체화면 진입/해제, 슬라이드 전환 모두 이 상태를 거친다.
// 동영상도 같은 상태를 쓴다. 커스텀 플레이어의 하단 컨트롤과 중앙 버튼은 applyToolbar()가 함께 맞춘다.
let toolbarHidden = false;

function applyToolbar() {
    const hide = toolbarHidden;
    viewer.classList.toggle("is-chrome-hidden", hide);
    if (viewerSlide && viewerSlide._player) viewerSlide._player.setChromeHidden(hide);
    const bar = viewer.querySelector(".viewer-bar");
    if (bar) bar.setAttribute("aria-hidden", String(hide));
    if (hide) closeMenu();
}

function setToolbarVisible(visible) {
    toolbarHidden = !visible;
    applyToolbar();
}

function isVideoActive() {
    return !!viewerSlide && viewerSlide.classList.contains("is-video");
}

function slideDuration() {
    return window.matchMedia("(prefers-reduced-motion: reduce)").matches ? 0 : 220;
}

function fileUrl(entry, inline) {
    return `/api/files?path=${encodeURIComponent(entryPath(entry))}${inline ? "&inline=true" : ""}`;
}

// ---------- 페이지 계산 (가로 보기: 2장씩 보기 포함) ----------
function isImageAt(i) {
    return i >= 0 && i < viewerItems.length && previewKind(viewerItems[i].name) === "image";
}

function spreadOn() {
    return viewerSpread && viewerMode === "horizontal";
}

// 좌우반전(RTL)은 가로 보기 + 2장씩 보기가 켜져 있을 때만 적용된다.
function rtlActive() {
    return viewerRtl && spreadOn();
}

// 화면의 왼쪽/오른쪽 동작을 이동 방향(+1 다음, -1 이전)으로 바꾼다.
// 좌우반전(RTL)은 2장의 배치 순서만 바꾸므로 이동 방향에는 영향을 주지 않는다.
function logicalFor(side) {
    return side === "right" ? 1 : -1;
}

function neighborIndex(logical) {
    return logical > 0 ? nextIndex(viewerIndex) : prevIndex(viewerIndex);
}

function pageSize(i) {
    return spreadOn() && isImageAt(i) && isImageAt(i + 1) ? 2 : 1;
}

function nextIndex(i) {
    const n = i + pageSize(i);
    return n < viewerItems.length ? n : -1;
}

function prevIndex(i) {
    if (i <= 0) return -1;
    if (spreadOn() && isImageAt(i - 1) && isImageAt(i - 2)) return i - 2;
    return i - 1;
}

// ---------- 슬라이드 생성 ----------
// 미리보기를 제공하지 않는 파일: 안내 문구와 가운데 다운로드 버튼
function renderFallback(slide, entry, message = "이 파일은 미리보기가 제공되지 않습니다.") {
    slide.textContent = "";
    slide.className = "slide is-fallback";
    const msg = document.createElement("p");
    msg.className = "slide-msg";
    msg.textContent = message;
    const dl = document.createElement("a");
    dl.className = "slide-download";
    dl.href = fileUrl(entry, false);
    dl.download = entry.name;
    dl.innerHTML = DOWNLOAD_SVG + "<span>다운로드</span>";
    slide.append(msg, dl);
}

// ---------- 커스텀 비디오 플레이어 ----------
// innerHTML은 아래 고정 SVG 상수에만 쓴다. 파일명·시간·배속 등 동적 텍스트는 textContent로만 넣는다.
function vpSvg(inner, size = 22) {
    return `<svg viewBox="0 0 24 24" width="${size}" height="${size}" fill="none" stroke="currentColor" ` +
        'stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">' +
        inner + "</svg>";
}
const VP_ICON = {
    play: vpSvg('<path d="M7 4.5v15l12-7.5z" fill="currentColor"/>'),
    playBig: vpSvg('<path d="M7 4.5v15l12-7.5z" fill="currentColor"/>', 32),
    pauseBig: vpSvg('<rect x="6" y="4.5" width="4" height="15" rx="1" fill="currentColor"/>' +
        '<rect x="14" y="4.5" width="4" height="15" rx="1" fill="currentColor"/>', 32),
    pause: vpSvg('<rect x="6" y="4.5" width="4" height="15" rx="1" fill="currentColor"/>' +
        '<rect x="14" y="4.5" width="4" height="15" rx="1" fill="currentColor"/>'),
    volume: vpSvg('<path d="M4 9.5v5h4l5 4v-13l-5 4z" fill="currentColor"/>' +
        '<path d="M16.5 8.5a5 5 0 010 7"/><path d="M19 6a8.5 8.5 0 010 12"/>'),
    mute: vpSvg('<path d="M4 9.5v5h4l5 4v-13l-5 4z" fill="currentColor"/><path d="M17 9.5l5 5"/><path d="M22 9.5l-5 5"/>'),
    fsEnter: vpSvg('<path d="M4 9V4h5"/><path d="M20 9V4h-5"/><path d="M4 15v5h5"/><path d="M20 15v5h-5"/>'),
    fsExit: vpSvg('<path d="M9 4v5H4"/><path d="M15 4v5h5"/><path d="M9 20v-5H4"/><path d="M15 20v-5h5"/>'),
};
const VP_SPEEDS = [0.5, 0.75, 1, 1.25, 1.5, 2];
const VP_HIDE_MS = 2500;
const VP_DOUBLE_TAP_MS = 300;
const VP_STATE_FLASH_MS = 550; // 중앙 재생/일시정지 피드백 애니메이션 길이(CSS와 맞춘다)
const VP_MOVE_MIN_PX = 10; // 마우스가 이만큼 움직여야 UI를 다시 보인다.
const VP_KEY = { volume: "viewer.video.volume", muted: "viewer.video.muted", rate: "viewer.video.rate" };

function vpClamp(n, lo, hi) {
    return Math.min(hi, Math.max(lo, n));
}

function vpFormat(sec, withHours) {
    const s = Number.isFinite(sec) && sec > 0 ? Math.floor(sec) : 0;
    const p = (n) => String(n).padStart(2, "0");
    const h = Math.floor(s / 3600);
    const m = Math.floor((s % 3600) / 60);
    return withHours ? `${p(h)}:${p(m)}:${p(s % 60)}` : `${p(m)}:${p(s % 60)}`;
}

function vpEl(tag, className) {
    const el = document.createElement(tag);
    if (className) el.className = className;
    return el;
}

function vpButton(className, label) {
    const b = vpEl("button", "vp-btn " + className);
    b.type = "button";
    b.setAttribute("aria-label", label);
    b.title = label;
    return b;
}

// 반환값: { root, dispose, togglePlay, seekBy, changeVolume, toggleMute, toggleFullscreen, cycleSpeed }
// onFail: 재생할 수 없을 때 한 번만 호출된다(호출 전에 플레이어 자원은 모두 정리된다).
function createVideoPlayer(entry, onFail) {
    const ac = new AbortController();
    const sig = { signal: ac.signal };
    const timers = { hide: 0, tap: 0, hint: 0, left: 0, right: 0, state: 0 };
    let disposed = false;
    let failed = false;
    // 재생을 시작했거나 시크바로 탐색한 적이 있는지. 슬라이드마다 새 플레이어가 만들어지므로 false로 시작한다.
    // false인 동안 좌우 방향키는 탐색 대신 이전/다음 파일 이동에 쓴다.
    let hasStartedPlayback = false;
    let isIdle = false; // 하단 컨트롤/중앙 버튼이 숨겨진 상태(상단바와 같은 toolbarHidden을 따른다)
    let autoHidden = false; // 자동 숨김으로 숨겼는지(사용자가 직접 숨긴 것과 구분)
    let speedOpen = false;
    let dragging = false;
    let dragTime = 0;
    let hoverControls = false;
    let hoverBar = false;
    let pointerType = "mouse";
    let lastTap = { t: 0, zone: "" };

    // ----- DOM -----
    const root = vpEl("div", "vplayer is-paused is-loading");
    root.tabIndex = -1;
    const video = vpEl("video", "vp-video");
    video.preload = "metadata";
    video.playsInline = true;
    video.setAttribute("playsinline", "");
    video.controls = false;

    const spinner = vpEl("div", "vp-spinner");
    // 재생/일시정지가 바뀔 때만 잠깐 보였다 사라지는 피드백 전용 오버레이(클릭 불가).
    const bigPlay = vpEl("div", "vp-bigplay");
    bigPlay.setAttribute("aria-hidden", "true");
    const rippleL = vpEl("div", "vp-ripple vp-ripple-left");
    const rippleR = vpEl("div", "vp-ripple vp-ripple-right");
    const hint = vpEl("div", "vp-hint");
    hint.setAttribute("aria-live", "polite");

    const controls = vpEl("div", "video-controls");
    const seek = vpEl("div", "vp-seek");
    seek.tabIndex = 0;
    seek.setAttribute("role", "slider");
    seek.setAttribute("aria-label", "재생 위치");
    seek.setAttribute("aria-valuemin", "0");
    seek.setAttribute("aria-valuenow", "0");
    const track = vpEl("div", "vp-track");
    const buffered = vpEl("div", "vp-buffered");
    const progress = vpEl("div", "vp-progress");
    const thumb = vpEl("div", "vp-thumb");
    const tip = vpEl("div", "vp-tip");
    tip.hidden = true;
    track.append(buffered, progress, thumb);
    seek.append(track, tip);

    const row = vpEl("div", "vp-row");
    const playBtn = vpButton("vp-play", "재생");
    const timeEl = vpEl("span", "vp-time");
    const spacer = vpEl("span", "vp-spacer");
    const muteBtn = vpButton("vp-mute", "음소거");
    const volume = vpEl("input", "vp-volume");
    volume.type = "range";
    volume.min = "0";
    volume.max = "1";
    volume.step = "0.05";
    volume.setAttribute("aria-label", "볼륨");
    const speedWrap = vpEl("div", "vp-speed-wrap");
    const speedBtn = vpButton("vp-speed", "재생 속도");
    speedBtn.setAttribute("aria-haspopup", "menu");
    speedBtn.setAttribute("aria-expanded", "false");
    const speedMenu = vpEl("div", "vp-speed-menu");
    speedMenu.setAttribute("role", "menu");
    speedMenu.hidden = true;
    const speedItems = VP_SPEEDS.map((rate) => {
        const el = vpEl("button", "vp-speed-item");
        el.type = "button";
        el.setAttribute("role", "menuitemradio");
        el.setAttribute("aria-checked", "false");
        const mark = vpEl("span", "vp-speed-check");
        mark.setAttribute("aria-hidden", "true");
        const label = vpEl("span", "vp-speed-label");
        label.textContent = `${rate}x`;
        el.append(mark, label);
        speedMenu.append(el);
        return { rate, el };
    });
    speedWrap.append(speedBtn, speedMenu);
    const fsBtn = vpButton("vp-fs", "전체화면");
    fsBtn.hidden = !(fullscreenSupported() || typeof video.webkitEnterFullscreen === "function");
    row.append(playBtn, timeEl, spacer, muteBtn, volume, speedWrap, fsBtn);
    controls.append(seek, row);
    root.append(video, spinner, bigPlay, rippleL, rippleR, hint, controls);

    // ----- 저장된 설정 복원 -----
    const savedVol = parseFloat(loadPref(VP_KEY.volume, "1"));
    video.volume = Number.isFinite(savedVol) ? vpClamp(savedVol, 0, 1) : 1;
    video.muted = loadPref(VP_KEY.muted, "0") === "1";
    const savedRate = parseFloat(loadPref(VP_KEY.rate, "1"));
    const initialRate = VP_SPEEDS.includes(savedRate) ? savedRate : 1;
    video.defaultPlaybackRate = initialRate;
    video.playbackRate = initialRate;

    // ----- 표시 갱신 -----
    // applyToolbar()가 호출한다. 상단바와 같은 상태로 하단 컨트롤/중앙 버튼을 맞추고 자동 숨김 타이머를 다시 건다.
    function setChromeHidden(hidden) {
        if (disposed) return;
        isIdle = hidden;
        root.classList.toggle("is-idle", hidden);
        clearTimeout(timers.hide);
        timers.hide = 0;
        if (hidden) closeSpeedMenu();
        else if (!video.paused && !video.ended) timers.hide = setTimeout(maybeHide, VP_HIDE_MS);
    }

    // 사용자가 화면을 눌러 상단바/하단 컨트롤을 토글한다. 재생 상태는 바꾸지 않는다.
    function toggleChromeUi() {
        autoHidden = false;
        toggleChrome();
    }

    // 영상 프레임 비율에 맞춰 래퍼 크기를 정한다(CSS의 --vp-ratio).
    function updateRatio() {
        if (video.videoWidth > 0 && video.videoHeight > 0) {
            root.style.setProperty("--vp-ratio", String(video.videoWidth / video.videoHeight));
        }
    }

    function maybeHide() {
        timers.hide = 0;
        if (video.paused || video.ended) return;
        if (dragging || hoverControls || hoverBar || speedOpen || !viewerMenu.hidden) {
            timers.hide = setTimeout(maybeHide, VP_HIDE_MS);
            return;
        }
        autoHidden = true;
        setToolbarVisible(false);
    }

    function showControls() {
        if (disposed) return;
        autoHidden = false;
        setToolbarVisible(true); // applyToolbar → setChromeHidden(false)가 자동 숨김 타이머를 다시 건다.
    }

    function useHours() {
        return Number.isFinite(video.duration) && video.duration >= 3600;
    }

    function updateTime() {
        const dur = Number.isFinite(video.duration) ? video.duration : 0;
        const cur = dragging ? dragTime : video.currentTime;
        const ratio = dur > 0 ? vpClamp(cur / dur, 0, 1) : 0;
        const h = useHours();
        timeEl.textContent = `${vpFormat(cur, h)} / ${vpFormat(dur, h)}`;
        progress.style.width = `${ratio * 100}%`;
        thumb.style.left = `${ratio * 100}%`;
        seek.setAttribute("aria-valuemax", String(Math.floor(dur)));
        seek.setAttribute("aria-valuenow", String(Math.floor(cur)));
        seek.setAttribute("aria-valuetext", vpFormat(cur, h));
    }

    function renderBuffered() {
        const dur = video.duration;
        const ranges = video.buffered;
        const n = Number.isFinite(dur) && dur > 0 ? ranges.length : 0;
        while (buffered.childElementCount < n) buffered.append(vpEl("div", "vp-buf"));
        while (buffered.childElementCount > n) buffered.lastElementChild.remove();
        for (let i = 0; i < n; i++) {
            const seg = buffered.children[i];
            const start = vpClamp(ranges.start(i) / dur, 0, 1);
            const end = vpClamp(ranges.end(i) / dur, 0, 1);
            seg.style.left = `${start * 100}%`;
            seg.style.width = `${Math.max(0, end - start) * 100}%`;
        }
    }

    function updatePlayUi() {
        const playing = !video.paused && !video.ended;
        root.classList.toggle("is-playing", playing);
        root.classList.toggle("is-paused", !playing);
        playBtn.innerHTML = playing ? VP_ICON.pause : VP_ICON.play;
        const label = playing ? "일시정지" : "재생";
        playBtn.setAttribute("aria-label", label);
        playBtn.title = label;
    }

    function updateVolumeUi() {
        const silent = video.muted || video.volume === 0;
        const v = silent ? 0 : video.volume;
        muteBtn.innerHTML = silent ? VP_ICON.mute : VP_ICON.volume;
        const label = silent ? "음소거 해제" : "음소거";
        muteBtn.setAttribute("aria-label", label);
        muteBtn.title = label;
        volume.value = String(v);
        volume.style.setProperty("--vp-fill", `${v * 100}%`);
    }

    function updateSpeedUi() {
        speedBtn.textContent = `${video.playbackRate}x`;
        speedItems.forEach(({ rate, el }) => {
            const active = rate === video.playbackRate;
            el.setAttribute("aria-checked", String(active));
            el.classList.toggle("is-active", active);
        });
    }

    function updateFsUi() {
        const on = isFullscreen();
        fsBtn.innerHTML = on ? VP_ICON.fsExit : VP_ICON.fsEnter;
        const label = on ? "전체화면 해제" : "전체화면";
        fsBtn.setAttribute("aria-label", label);
        fsBtn.title = label;
    }

    function flashHint(text) {
        hint.textContent = text;
        hint.classList.add("show");
        clearTimeout(timers.hint);
        timers.hint = setTimeout(() => hint.classList.remove("show"), 900);
    }

    // 전환된 상태(재생 중이면 재생 아이콘, 멈추면 일시정지 아이콘)를 중앙에 한 번 보여 준다.
    // 연속 호출 시에는 클래스를 지우고 리플로우 후 다시 붙여 처음부터 재생한다.
    function flashPlayState(playing) {
        bigPlay.innerHTML = playing ? VP_ICON.playBig : VP_ICON.pauseBig;
        bigPlay.classList.remove("show");
        void bigPlay.offsetWidth;
        bigPlay.classList.add("show");
        clearTimeout(timers.state);
        timers.state = setTimeout(() => bigPlay.classList.remove("show"), VP_STATE_FLASH_MS);
    }

    function flashRipple(side, text) {
        const el = side === "left" ? rippleL : rippleR;
        el.textContent = text;
        el.classList.remove("show");
        void el.offsetWidth; // 같은 애니메이션을 다시 재생하기 위한 리플로우
        el.classList.add("show");
        clearTimeout(timers[side]);
        timers[side] = setTimeout(() => el.classList.remove("show"), 600);
    }

    // ----- 동작 -----
    function fail() {
        if (failed || disposed) return;
        failed = true;
        dispose();
        onFail();
    }

    function togglePlay() {
        if (video.paused || video.ended) {
            const p = video.play();
            if (p && p.catch) {
                p.catch((err) => {
                    // 중단/자동재생 차단은 실패가 아니다. 그 외(지원 안 함 등)만 폴백으로 넘긴다.
                    if (err && err.name !== "AbortError" && err.name !== "NotAllowedError") fail();
                });
            }
        } else {
            video.pause();
        }
        showControls();
    }

    function seekTo(time) {
        const dur = video.duration;
        if (!(dur > 0)) return;
        video.currentTime = vpClamp(time, 0, dur);
        updateTime();
    }

    function seekBy(sec) {
        if (!(video.duration > 0)) return false;
        seekTo(video.currentTime + sec);
        showControls();
        return true;
    }

    function changeVolume(delta) {
        const cur = video.muted ? 0 : video.volume;
        const v = vpClamp(Math.round((cur + delta) * 20) / 20, 0, 1);
        video.volume = v;
        video.muted = v === 0;
        flashHint(`볼륨 ${Math.round(v * 100)}%`);
        showControls();
    }

    function toggleMute() {
        if (video.muted || video.volume === 0) {
            video.muted = false;
            if (video.volume === 0) video.volume = 0.5;
        } else {
            video.muted = true;
        }
        flashHint(video.muted ? "음소거" : `볼륨 ${Math.round(video.volume * 100)}%`);
        showControls();
    }

    function cycleSpeed() {
        const i = VP_SPEEDS.indexOf(video.playbackRate);
        const next = VP_SPEEDS[(i + 1) % VP_SPEEDS.length];
        video.playbackRate = next;
        flashHint(`${next}x`);
        showControls();
    }

    function toggleFs() {
        if (fullscreenSupported()) toggleFullscreen();
        else if (typeof video.webkitEnterFullscreen === "function") {
            try { video.webkitEnterFullscreen(); } catch (e) { /* 거부: 무시 */ }
        }
        showControls();
    }

    // ----- 시크바 -----
    function seekRatio(e) {
        const r = seek.getBoundingClientRect();
        return r.width > 0 ? vpClamp((e.clientX - r.left) / r.width, 0, 1) : 0;
    }

    function showTip(e) {
        const dur = video.duration;
        if (!(dur > 0)) { tip.hidden = true; return; }
        const ratio = seekRatio(e);
        tip.hidden = false;
        tip.textContent = vpFormat(ratio * dur, useHours());
        const width = seek.getBoundingClientRect().width;
        const half = tip.offsetWidth / 2;
        tip.style.left = `${vpClamp(ratio * width, half, Math.max(half, width - half))}px`;
    }

    seek.addEventListener("pointerdown", (e) => {
        if (!(video.duration > 0) || (e.pointerType === "mouse" && e.button !== 0)) return;
        dragging = true;
        dragTime = seekRatio(e) * video.duration;
        seek.classList.add("is-dragging");
        try { seek.setPointerCapture(e.pointerId); } catch (err) { /* 무시 */ }
        showTip(e);
        updateTime();
        showControls();
        e.preventDefault();
    }, sig);
    seek.addEventListener("pointermove", (e) => {
        if (dragging) {
            dragTime = seekRatio(e) * video.duration;
            updateTime();
            showTip(e);
        } else if (e.pointerType === "mouse") {
            showTip(e);
        }
    }, sig);
    const endSeek = (e, commit) => {
        if (!dragging) return;
        dragging = false;
        seek.classList.remove("is-dragging");
        if (commit) seekTo(dragTime);
        else updateTime();
        if (e.pointerType !== "mouse") tip.hidden = true;
        showControls();
    };
    seek.addEventListener("pointerup", (e) => endSeek(e, true), sig);
    seek.addEventListener("pointercancel", (e) => endSeek(e, false), sig);
    seek.addEventListener("pointerleave", () => { if (!dragging) tip.hidden = true; }, sig);

    // ----- 컨트롤 버튼 -----
    playBtn.addEventListener("click", togglePlay, sig);
    muteBtn.addEventListener("click", toggleMute, sig);
    // 컨트롤 바/중앙 버튼 클릭은 부모(영상 화면 토글, 스테이지 핸들러)로 전파하지 않는다.
    // 전파를 끊기 전에, 전파에 기대던 "바깥 클릭 시 메뉴 닫기"를 직접 처리한다.
    const guardClick = (e) => {
        if (speedOpen && !e.target.closest(".vp-speed-wrap")) closeSpeedMenu();
        if (!viewerMenu.hidden) closeMenu();
        e.stopPropagation();
    };
    controls.addEventListener("click", guardClick, sig);

    // ----- 배속 선택 팝업 -----
    function openSpeedMenu() {
        speedMenu.hidden = false;
        speedOpen = true;
        speedBtn.setAttribute("aria-expanded", "true");
        const active = speedItems.find((it) => it.rate === video.playbackRate);
        if (active) active.el.focus({ preventScroll: true });
        showControls();
    }
    function closeSpeedMenu() {
        if (!speedOpen) return false;
        speedMenu.hidden = true;
        speedOpen = false;
        speedBtn.setAttribute("aria-expanded", "false");
        return true;
    }
    speedBtn.addEventListener("click", () => {
        if (speedOpen) closeSpeedMenu();
        else openSpeedMenu();
    }, sig);
    speedItems.forEach(({ rate, el }) => {
        el.addEventListener("click", () => {
            video.playbackRate = rate; // ratechange에서 라벨/체크 표시/저장을 갱신한다.
            closeSpeedMenu();
            speedBtn.focus({ preventScroll: true });
            showControls();
        }, sig);
    });
    speedMenu.addEventListener("keydown", (e) => {
        if (e.key !== "ArrowUp" && e.key !== "ArrowDown") return;
        const els = speedItems.map((it) => it.el);
        const i = els.indexOf(document.activeElement);
        const next = e.key === "ArrowDown" ? (i + 1) % els.length : (i - 1 + els.length) % els.length;
        els[next].focus({ preventScroll: true });
        e.preventDefault();
        e.stopPropagation();
    }, sig);
    // 팝업 바깥을 누르면 닫는다. 화면 탭 처리(root click)는 메뉴가 열려 있으면 건너뛰므로 UI 토글은 일어나지 않는다.
    document.addEventListener("click", (e) => {
        if (speedOpen && !e.target.closest(".vp-speed-wrap")) closeSpeedMenu();
    }, sig);
    fsBtn.addEventListener("click", toggleFs, sig);
    volume.addEventListener("input", () => {
        const v = vpClamp(Number(volume.value), 0, 1);
        video.volume = v;
        video.muted = v === 0;
        showControls();
    }, sig);
    controls.addEventListener("pointerenter", (e) => { hoverControls = e.pointerType === "mouse"; }, sig);
    controls.addEventListener("pointerleave", () => { hoverControls = false; showControls(); }, sig);
    controls.addEventListener("focusin", showControls, sig);

    // 상단바 위에 마우스가 있는 동안에는 숨기지 않는다.
    const bar = viewer.querySelector(".viewer-bar");
    if (bar) {
        bar.addEventListener("pointerenter", (e) => { hoverBar = e.pointerType === "mouse"; showControls(); }, sig);
        bar.addEventListener("pointerleave", () => { hoverBar = false; showControls(); }, sig);
        bar.addEventListener("pointerdown", showControls, sig);
    }

    // ----- 화면 클릭/탭, 더블탭 -----
    // 누르는 순간에는 UI를 건드리지 않는다(탭은 click에서 토글하므로 여기서 보이면 토글과 상쇄된다).
    viewerStage.addEventListener("pointerdown", (e) => {
        pointerType = e.pointerType || "mouse";
    }, sig);
    // 마우스가 미세하게 흔들릴 때마다 UI가 다시 뜨지 않도록, 마지막으로 반응한 좌표에서 10px 이상 움직였을 때만 반응한다.
    let lastMoveX = null;
    let lastMoveY = 0;
    viewerStage.addEventListener("pointermove", (e) => {
        if (e.pointerType !== "mouse" && e.pointerType !== "pen") return;
        if (lastMoveX !== null && Math.hypot(e.clientX - lastMoveX, e.clientY - lastMoveY) < VP_MOVE_MIN_PX) return;
        lastMoveX = e.clientX;
        lastMoveY = e.clientY;
        showControls();
    }, sig);

    function touchTap(e) {
        const rect = root.getBoundingClientRect(); // 영상 프레임 기준 좌 30% / 우 30%
        const x = rect.width > 0 ? (e.clientX - rect.left) / rect.width : 0.5;
        const zone = x < 0.3 ? "left" : x > 0.7 ? "right" : "mid";
        const now = performance.now();
        if (zone !== "mid" && now - lastTap.t < VP_DOUBLE_TAP_MS && lastTap.zone === zone) {
            clearTimeout(timers.tap);
            timers.tap = 0;
            lastTap = { t: now, zone }; // 연속 탭이면 계속 이동한다.
            const sec = zone === "left" ? -10 : 10;
            if (seekBy(sec)) flashRipple(zone, `${sec > 0 ? "+" : "-"}10초`);
            return;
        }
        // 대기 중이던 이전 단일 탭이 있으면 먼저 처리한다.
        if (timers.tap) {
            clearTimeout(timers.tap);
            timers.tap = 0;
            togglePlay();
        }
        if (zone === "mid") {
            // 가운데는 더블탭 탐색이 없으므로 기다리지 않고 바로 토글한다.
            lastTap = { t: 0, zone: "" };
            togglePlay();
            return;
        }
        lastTap = { t: now, zone };
        // 좌/우 영역은 더블탭일 수 있으므로 단일 탭은 잠시 기다렸다가 재생/일시정지로 처리한다.
        timers.tap = setTimeout(() => { timers.tap = 0; togglePlay(); }, VP_DOUBLE_TAP_MS);
    }

    // 스테이지(.viewer-stage)의 빈 곳 클릭/탭. 컨트롤 바, 좌우 이동 버튼, 링크는 스테이지 click 핸들러가 이미 걸러서 넘긴다.
    //  - 영상 프레임(.vplayer) 위: 재생/일시정지(터치는 좌우 30% 더블탭이 ∓10초)
    //  - 프레임 바깥 검은 여백: 재생 상태는 두고 상단바/하단 컨트롤/이동 버튼만 토글
    function onStageClick(e) {
        if (disposed) return;
        if (e.target.closest(".video-controls")) return;
        if (speedOpen || !viewerMenu.hidden) return; // 메뉴 바깥 클릭은 메뉴만 닫는다.
        if (!e.target.closest(".vplayer")) {
            toggleChromeUi();
        } else if (pointerType === "touch") {
            touchTap(e);
        } else {
            togglePlay();
        }
    }

    // ----- 비디오 이벤트 -----
    const on = (type, fn) => video.addEventListener(type, fn, sig);
    on("loadstart", () => root.classList.add("is-loading"));
    on("loadedmetadata", () => {
        root.classList.remove("is-loading");
        video.playbackRate = video.defaultPlaybackRate;
        updateRatio();
        updateTime();
        renderBuffered();
    });
    on("durationchange", updateTime);
    on("resize", updateRatio);
    on("waiting", () => root.classList.add("is-loading"));
    on("seeking", () => root.classList.add("is-loading"));
    ["canplay", "playing", "seeked", "loadeddata"].forEach((type) =>
        on(type, () => root.classList.remove("is-loading")));
    on("timeupdate", () => { if (!dragging) updateTime(); renderBuffered(); });
    on("progress", renderBuffered);
    on("seeking", () => { hasStartedPlayback = true; });
    on("play", () => { hasStartedPlayback = true; updatePlayUi(); flashPlayState(true); showControls(); });
    on("pause", () => {
        updatePlayUi();
        if (!video.ended) flashPlayState(false); // 끝까지 재생되어 멈춘 경우는 피드백을 생략한다.
        showControls();
    });
    on("ended", () => { updatePlayUi(); showControls(); });
    on("volumechange", () => {
        updateVolumeUi();
        savePref(VP_KEY.volume, String(video.volume));
        savePref(VP_KEY.muted, video.muted ? "1" : "0");
    });
    on("ratechange", () => {
        updateSpeedUi();
        if (VP_SPEEDS.includes(video.playbackRate)) savePref(VP_KEY.rate, String(video.playbackRate));
    });
    on("error", fail);
    // 앱의 fullscreenchange 핸들러가 먼저 UI를 숨기므로, 전환 직후에는 컨트롤을 다시 보여 준다(이후 자동 숨김).
    const onFsChange = () => { updateFsUi(); showControls(); };
    document.addEventListener("fullscreenchange", onFsChange, sig);
    document.addEventListener("webkitfullscreenchange", onFsChange, sig);

    function dispose() {
        if (disposed) return;
        disposed = true;
        ac.abort(); // 이 플레이어가 등록한 모든 리스너 제거
        Object.keys(timers).forEach((k) => clearTimeout(timers[k]));
        try { video.pause(); } catch (e) { /* 무시 */ }
        video.removeAttribute("src");
        try { video.load(); } catch (e) { /* 무시 */ }
        // 자동 숨김으로 숨겼던 상단바는 다음 슬라이드를 위해 되돌린다.
        if (autoHidden) {
            autoHidden = false;
            setToolbarVisible(true);
        }
    }

    updatePlayUi();
    updateVolumeUi();
    updateSpeedUi();
    updateFsUi();
    updateTime();
    video.src = fileUrl(entry, true);

    return {
        root,
        dispose,
        togglePlay,
        seekBy,
        changeVolume,
        toggleMute,
        cycleSpeed,
        toggleFullscreen: toggleFs,
        setChromeHidden,
        closeSpeedMenu,
        onStageClick,
        hasStarted: () => hasStartedPlayback,
        flashHint,
    };
}

// 비디오가 활성일 때만 처리하는 키보드 단축키. 처리했으면 true.
function isTypingTarget(el) {
    return !!el && (el.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName));
}

function handleVideoKey(e) {
    const p = viewerSlide && viewerSlide._player;
    if (!p) return false;
    if (e.ctrlKey || e.metaKey || e.altKey) return false;
    // 입력 요소(볼륨 슬라이더 등)에 포커스가 있으면 그 요소가 키를 쓰도록 두고, 파일 이동도 하지 않는다.
    if (isTypingTarget(e.target)) return true;
    // 배속 팝업 항목에서는 Space/Enter가 항목 선택이므로 단축키를 쓰지 않는다(파일 이동도 막는다).
    if (e.target.closest && e.target.closest(".vp-speed-menu")) return true;
    if (e.target.closest && e.target.closest("#viewer-menu")) return false;
    switch (e.key) {
    case " ":
    case "k":
    case "K":
        if (!e.repeat) p.togglePlay();
        break;
    case "ArrowLeft":
        // 아직 재생/탐색한 적이 없으면 다른 뷰어처럼 이전 파일로 이동하도록 넘긴다.
        if (!p.hasStarted()) return false;
        if (p.seekBy(-5)) p.flashHint("-5초");
        break;
    case "ArrowRight":
        if (!p.hasStarted()) return false;
        if (p.seekBy(5)) p.flashHint("+5초");
        break;
    case "ArrowUp":
        p.changeVolume(0.1);
        break;
    case "ArrowDown":
        p.changeVolume(-0.1);
        break;
    case "m":
    case "M":
        if (!e.repeat) p.toggleMute();
        break;
    case "f":
    case "F":
        if (!e.repeat) p.toggleFullscreen();
        break;
    case "c":
    case "C":
        if (!e.repeat) p.cycleSpeed();
        break;
    default:
        return false;
    }
    e.preventDefault();
    return true;
}

function makeImage(entry, onError) {
    const img = document.createElement("img");
    img.alt = entry.name;
    img.draggable = false;
    img.addEventListener("error", onError);
    img.src = fileUrl(entry, true);
    return img;
}

function createVerticalSlide() {
    const slide = document.createElement("div");
    slide.className = "slide is-vertical";
    slide.tabIndex = -1;
    viewerItems.forEach((entry, i) => {
        if (previewKind(entry.name) !== "image") return;
        const page = document.createElement("div");
        page.className = "vpage";
        page.dataset.index = String(i);
        const img = document.createElement("img");
        img.alt = entry.name;
        img.draggable = false;
        img.loading = "lazy";
        img.decoding = "async";
        img.addEventListener("load", () => {
            // 현재 위치보다 위쪽 페이지의 높이가 바뀌면 화면이 밀리지 않도록 보정한다.
            const before = page.offsetHeight;
            page.classList.add("loaded");
            const delta = page.offsetHeight - before;
            if (delta && page.offsetTop < slide.scrollTop) slide.scrollTop += delta;
        });
        img.addEventListener("error", () => {
            page.classList.add("loaded", "is-error");
            page.textContent = `${entry.name} 파일을 불러오지 못했습니다.`;
            verifyAuth();
        });
        img.src = fileUrl(entry, true);
        page.append(img);
        slide.append(page);
    });
    // 화면 중앙선(높이 0의 띠)과 만나는 이미지를 현재 이미지로 본다.
    if ("IntersectionObserver" in window) {
        const io = new IntersectionObserver((entries) => {
            if (slide !== viewerSlide) return;
            for (const en of entries) {
                if (!en.isIntersecting) continue;
                const idx = Number(en.target.dataset.index);
                if (idx === viewerIndex) continue;
                viewerIndex = idx;
                updateViewerInfo();
                syncLocation();
            }
        }, { root: slide, rootMargin: "-50% 0px -50% 0px", threshold: 0 });
        slide.querySelectorAll(".vpage").forEach((p) => io.observe(p));
        slide._io = io;
    }
    return slide;
}

// ---------- 텍스트 미리보기 (fetch) ----------
const TEXT_PREVIEW_MAX = 2 * 1024 * 1024; // 2MB 초과 시 요청하지 않는다.
const TEXT_TOO_LARGE = "파일 크기가 너무 커서 미리보기를 제공하지 않습니다.";

function loadTextSlide(slide, entry) {
    slide.classList.add("is-text");
    // 크기를 먼저 확인해 큰 파일은 요청 자체를 하지 않는다.
    if (!(entry.size <= TEXT_PREVIEW_MAX)) {
        renderFallback(slide, entry, TEXT_TOO_LARGE);
        return;
    }
    const status = document.createElement("p");
    status.className = "slide-msg";
    status.textContent = "불러오는 중...";
    slide.append(status);

    const ctrl = new AbortController();
    slide._abort = ctrl; // disposeSlide()가 슬라이드 전환/닫기 때 중단한다.
    (async () => {
        try {
            const res = await apiFetch(fileUrl(entry, true), { signal: ctrl.signal });
            if (!res.ok) throw new Error(String(res.status));
            // 목록 이후 파일이 커졌을 수 있으므로 응답 헤더로 한 번 더 확인한다.
            const len = Number(res.headers.get("Content-Length"));
            if (len > TEXT_PREVIEW_MAX) {
                ctrl.abort();
                if (slide === viewerSlide) renderFallback(slide, entry, TEXT_TOO_LARGE);
                return;
            }
            const text = await res.text();
            // 늦게 도착한 응답이 현재 화면을 덮어쓰지 않게 한다.
            if (ctrl.signal.aborted || slide !== viewerSlide) return;
            const pre = document.createElement("pre");
            pre.className = "text-view";
            pre.textContent = text;
            slide.textContent = "";
            slide.append(pre);
        } catch (e) {
            if (e.name === "AbortError" || ctrl.signal.aborted) return; // 중단된 요청은 조용히 무시
            if (e.name === "UnauthorizedError") return; // 로그인 화면으로 이미 전환됨
            if (slide !== viewerSlide) return;
            renderFallback(slide, entry);
        } finally {
            if (slide._abort === ctrl) slide._abort = null;
        }
    })();
}

function createSlide(entry, index) {
    const slide = document.createElement("div");
    slide.className = "slide";
    const kind = previewKind(entry.name);
    if (!kind) {
        renderFallback(slide, entry);
        return slide;
    }
    // <img>/<video>는 응답 코드를 알 수 없으므로, 실패하면 세션이 만료됐는지 확인한다.
    const fail = () => {
        renderFallback(slide, entry);
        verifyAuth();
    };
    if (kind === "image") {
        if (viewerMode === "vertical") return createVerticalSlide();
        slide.append(makeImage(entry, fail));
        if (pageSize(index) === 2) {
            slide.classList.add("is-spread");
            if (rtlActive()) slide.classList.add("is-rtl");
            slide.append(makeImage(viewerItems[index + 1], fail));
        }
        return slide;
    }
    if (kind === "text") {
        loadTextSlide(slide, entry);
        return slide;
    }
    if (kind === "video") {
        slide.classList.add("is-video");
        const player = createVideoPlayer(entry, () => {
            fail();
            // 폴백으로 바뀌면 동영상 전용 상태를 되돌린다.
            if (slide === viewerSlide) {
                viewer.classList.remove("is-video");
                applyToolbar();
            }
        });
        slide._player = player;
        slide.append(player.root);
        return slide;
    }
    renderFallback(slide, entry);
    return slide;
}

function disposeSlide(slide) {
    if (slide && slide._player) {
        slide._player.dispose(); // 재생 정지, 타이머/리스너 정리
        slide._player = null;
    }
    if (slide && slide._abort) {
        slide._abort.abort();
        slide._abort = null;
    }
    if (slide && slide._io) {
        slide._io.disconnect();
        slide._io = null;
    }
}

function syncLocation() {
    const name = viewerItems[viewerIndex].name;
    // 슬라이드 이동은 히스토리를 쌓지 않는다. 뒤로가기 한 번이면 뷰어가 닫힌다.
    const file = entryPath(viewerItems[viewerIndex]);
    history.replaceState({ ...history.state, path: currentPath, q: currentQuery, file }, "",
        urlForPath(currentPath, file, currentQuery));
}

function updateViewerInfo() {
    const i = viewerIndex;
    const vertical = isVerticalActive();
    const size = vertical ? 1 : pageSize(i);
    const names = viewerItems.slice(i, i + size).map((e) => e.name);
    const nameText = names.join(" · ");
    if (viewerName.textContent !== nameText) {
        viewerName.textContent = nameText;
        viewerName.scrollLeft = 0;
    }
    if (vertical) {
        // 세로 보기는 이미지만 이어 붙이므로 이미지 기준으로 번호와 전체 개수를 센다.
        const images = viewerItems.filter((e) => previewKind(e.name) === "image");
        const pos = images.indexOf(viewerItems[i]) + 1;
        viewerCount.textContent = `${pos} / ${images.length}`;
    } else {
        viewerCount.textContent = size === 2
            ? `${i + 1}-${i + 2} / ${viewerItems.length}`
            : `${i + 1} / ${viewerItems.length}`;
    }
    const cur = viewerItems[i];
    viewerDownload.href = fileUrl(cur, false);
    viewerDownload.download = cur.name;
    // 왼쪽 버튼/오른쪽 버튼이 가리키는 논리 방향은 RTL이면 서로 바뀐다.
    const leftLogical = logicalFor("left");
    const rightLogical = logicalFor("right");
    viewerPrev.disabled = neighborIndex(leftLogical) === -1;
    viewerNext.disabled = neighborIndex(rightLogical) === -1;
    viewerPrev.setAttribute("aria-label", leftLogical > 0 ? "다음 파일" : "이전 파일");
    viewerNext.setAttribute("aria-label", rightLogical > 0 ? "다음 파일" : "이전 파일");

    const isImage = previewKind(cur.name) === "image";
    viewerModeBtn.disabled = !isImage;
    viewerModeLabel.textContent = viewerMode === "vertical" ? "가로로 보기" : "세로로 보기";
    viewerSpreadBtn.hidden = viewerMode === "vertical";
    viewerSpreadBtn.disabled = !isImage;
    // 체크 표시 대신 누르면 바뀔 보기 방식을 글자와 아이콘으로 보여준다.
    viewerSpreadLabel.textContent = viewerSpread ? "1장씩 보기" : "2장씩 보기";
    viewerSpreadIcon.innerHTML = viewerSpread ? SPREAD_ICON_ONE : SPREAD_ICON_TWO;
    viewerRtlBtn.hidden = !spreadOn();
    viewerRtlBtn.disabled = !isImage;
    viewerRtlBtn.setAttribute("aria-checked", String(viewerRtl));
}

// dir: 0이면 즉시 표시, 1이면 다음(오른쪽에서 들어옴), -1이면 이전
function showSlide(index, dir) {
    const entry = viewerItems[index];
    const old = viewerSlide;
    for (const s of viewerSlides.querySelectorAll(".slide")) {
        if (s !== old) {
            disposeSlide(s);
            s.remove();
        }
    }
    disposeSlide(old);
    const slide = createSlide(entry, index);
    viewerSlides.append(slide);
    viewerSlide = slide;
    viewerIndex = index;
    viewer.classList.toggle("is-vertical", slide.classList.contains("is-vertical"));
    // 가로 보기: 문서 자체를 스크롤시켜 모바일 브라우저 주소창이 숨겨지게 한다(CSS는 터치 기기에서만 적용).
    document.documentElement.classList.toggle("viewer-doc", !slide.classList.contains("is-vertical"));

    // 동영상: 탭 영역 오버레이를 쓰지 않으므로 상단바는 항상 보여 둔다.
    const isVideo = slide.classList.contains("is-video");
    viewer.classList.toggle("is-video", isVideo);
    applyToolbar();

    const vdir = dir;
    const duration = slideDuration();
    if (old) {
        old.querySelectorAll("video, audio").forEach((m) => m.pause());
        if (vdir && duration) {
            const from = old.style.transform || "translateX(0px)";
            slide.animate(
                [{ transform: `translateX(${vdir * 100}%)` }, { transform: "translateX(0)" }],
                { duration, easing: "ease-out" }
            );
            old.animate(
                [{ transform: from }, { transform: `translateX(${-vdir * 100}%)` }],
                { duration, easing: "ease-out", fill: "forwards" }
            ).onfinish = () => old.remove();
        } else {
            old.remove();
        }
    }

    if (isVerticalActive()) {
        const target = slide.querySelector(`.vpage[data-index="${index}"]`);
        const pad = parseFloat(getComputedStyle(slide).paddingTop) || 0;
        if (target) slide.scrollTop = target.offsetTop - pad;
    }
    updateViewerInfo();
}

// push: true면 히스토리에 뷰어 항목을 추가한다(뒤로가기로 닫힘).
// key: 루트 기준 상대 경로(entry.path). 예전 주소(이름만 있는 file=)는 이름으로 한 번 더 찾는다.
function openViewer(key, push) {
    const items = currentEntries.filter((e) => !e.is_dir);
    let index = items.findIndex((e) => entryPath(e) === key);
    if (index === -1) index = items.findIndex((e) => e.name === key);
    if (index === -1) return false;
    viewerItems = items;
    const wasOpen = isViewerOpen();
    if (!wasOpen) {
        listScrollY = window.scrollY;
        // 전체화면 중에 뷰어를 열면 툴바는 숨긴 채 시작한다.
        toolbarHidden = isFullscreen();
    }
    viewer.hidden = false;
    document.documentElement.classList.add("viewer-open");
    showSlide(index, 0);
    if (push && !wasOpen) {
        const file = entryPath(items[index]);
        history.pushState({ path: currentPath, q: currentQuery, file, pushed: true }, "",
            urlForPath(currentPath, file, currentQuery));
    }
    viewerClose.focus({ preventScroll: true });
    return true;
}

function hideViewer() {
    closeMenu();
    viewer.hidden = true;
    disposeSlide(viewerSlide);
    toolbarHidden = false;
    viewer.classList.remove("is-chrome-hidden", "is-vertical", "is-video");
    document.documentElement.classList.remove("viewer-open", "viewer-doc");
    window.scrollTo(0, listScrollY);
    viewerSlides.textContent = "";
    viewerSlide = null;
    viewerItems = [];
    viewerIndex = -1;
}

function closeViewer() {
    if (isViewerOpen()) hideViewer();
}

// 사용자가 닫기 버튼/ESC로 닫을 때: 우리가 쌓은 히스토리면 뒤로가기, 아니면 URL만 정리
function requestCloseViewer() {
    if (history.state && history.state.pushed) {
        history.back();
    } else {
        hideViewer();
        history.replaceState({ path: currentPath, q: currentQuery }, "", urlForPath(currentPath, "", currentQuery));
    }
}

function goViewer(delta) {
    if (isVerticalActive()) return false;
    const next = delta > 0 ? nextIndex(viewerIndex) : prevIndex(viewerIndex);
    if (next === -1) return false;
    showSlide(next, delta);
    syncLocation();
    return true;
}

// ---------- 옵션 메뉴 ----------
function closeMenu() {
    viewerMenu.hidden = true;
    viewerMenuBtn.setAttribute("aria-expanded", "false");
}

function toggleMenu() {
    const open = viewerMenu.hidden;
    viewerMenu.hidden = !open;
    viewerMenuBtn.setAttribute("aria-expanded", String(open));
}

viewerMenuBtn.addEventListener("click", toggleMenu);
viewerDownload.addEventListener("click", closeMenu);
viewerModeBtn.addEventListener("click", () => {
    viewerMode = viewerMode === "vertical" ? "horizontal" : "vertical";
    savePref("viewer.mode", viewerMode);
    closeMenu();
    showSlide(viewerIndex, 0);
});
viewerRtlBtn.addEventListener("click", () => {
    viewerRtl = !viewerRtl;
    savePref("viewer.rtl", viewerRtl ? "1" : "0");
    closeMenu();
    showSlide(viewerIndex, 0);
});
viewerSpreadBtn.addEventListener("click", () => {
    viewerSpread = !viewerSpread;
    savePref("viewer.spread", viewerSpread ? "1" : "0");
    closeMenu();
    showSlide(viewerIndex, 0);
});
// 메뉴 바깥을 누르면 닫는다.
viewer.addEventListener("click", (e) => {
    if (!viewerMenu.hidden && !e.target.closest("#viewer-menu, #viewer-menu-btn")) closeMenu();
});

// ---------- 전체화면 ----------
const viewerFullscreenBtn = document.getElementById("viewer-fullscreen");
const fsRoot = document.documentElement;

function fullscreenSupported() {
    return !!((document.fullscreenEnabled && fsRoot.requestFullscreen) ||
        (document.webkitFullscreenEnabled && fsRoot.webkitRequestFullscreen));
}

function isFullscreen() {
    return !!(document.fullscreenElement || document.webkitFullscreenElement);
}

function toggleFullscreen() {
    try {
        let p;
        if (isFullscreen()) {
            p = (document.exitFullscreen || document.webkitExitFullscreen).call(document);
        } else {
            // 진입 대상(documentElement)과 isFullscreen()의 판정 기준(document.fullscreenElement)이 같은 요소다.
            p = (fsRoot.requestFullscreen || fsRoot.webkitRequestFullscreen).call(fsRoot);
        }
        // fullscreenchange가 오지 않는 환경을 대비해 Promise 완료 시점에도 상태를 반영한다.
        if (p && p.then) p.then(syncFullscreen, () => {});
    } catch (e) { /* 미지원/거부: 조용히 무시 */ }
}

function syncFullscreen() {
    const on = isFullscreen();
    viewerFullscreenBtn.setAttribute("aria-checked", String(on));
    closeMenu();
    // 진입하면 숨김, 해제하면 표시. 같은 함수를 탭 토글도 쓴다.
    setToolbarVisible(!on);
}

if (fullscreenSupported()) {
    viewerFullscreenBtn.hidden = false;
    viewerFullscreenBtn.addEventListener("click", () => {
        closeMenu();
        toggleFullscreen();
    });
    document.addEventListener("fullscreenchange", syncFullscreen);
    document.addEventListener("webkitfullscreenchange", syncFullscreen);
    // 전체화면 전환 중 크기가 바뀌어도 툴바 상태는 저장된 값으로만 다시 적용한다.
    window.addEventListener("resize", () => { if (isViewerOpen()) applyToolbar(); });
}

function toggleChrome() {
    setToolbarVisible(toolbarHidden);
}

viewerClose.addEventListener("click", requestCloseViewer);
viewerPrev.addEventListener("click", () => goViewer(logicalFor("left")));
viewerNext.addEventListener("click", () => goViewer(logicalFor("right")));

document.addEventListener("keydown", (e) => {
    if (!isViewerOpen()) return;
    if (e.key === "Escape") {
        // 배속 팝업이 열려 있으면 그것만 닫는다.
        if (viewerSlide && viewerSlide._player && viewerSlide._player.closeSpeedMenu()) return;
        if (!viewerMenu.hidden) closeMenu();
        else requestCloseViewer();
        return;
    }
    // 동영상이 활성이면 좌우 방향키는 파일 이동보다 탐색을 우선한다.
    if (isVideoActive() && handleVideoKey(e)) return;
    if (e.key === "ArrowLeft") goViewer(logicalFor("left"));
    else if (e.key === "ArrowRight") goViewer(logicalFor("right"));
});
// 포커스된 버튼에서 Space를 뗄 때 click이 발생해 닫기 등이 실행되지 않게 한다.
document.addEventListener("keyup", (e) => {
    if (e.key !== " " || !isViewerOpen() || !isVideoActive()) return;
    if (isTypingTarget(e.target) || (e.target.closest && e.target.closest("#viewer-menu, .vp-speed-menu"))) return;
    e.preventDefault();
});

// ---------- 스와이프 ----------
let drag = null;

viewerStage.addEventListener("touchstart", (e) => {
    drag = null;
    if (e.touches.length !== 1 || !viewerSlide || isVerticalActive()) return;
    const t = e.touches[0];
    // 오디오/비디오 컨트롤(재생바 등)을 만질 때는 슬라이드하지 않는다.
    if (e.target.closest("audio")) return;
    // 커스텀 비디오 컨트롤(시크바 등)을 만질 때는 슬라이드하지 않는다.
    if (e.target.closest(".video-controls")) return;
    drag = { x: t.clientX, y: t.clientY, dx: 0, active: false };
}, { passive: true });

viewerStage.addEventListener("touchmove", (e) => {
    if (!drag) return;
    if (e.touches.length !== 1) { endDrag(false); return; }
    const t = e.touches[0];
    const dx = t.clientX - drag.x;
    const dy = t.clientY - drag.y;
    if (!drag.active) {
        if (Math.abs(dx) < 8 && Math.abs(dy) < 8) return;
        if (Math.abs(dx) <= Math.abs(dy) * 1.2) { drag = null; return; }
        drag.active = true;
    }
    // 오른쪽으로 끌면 왼쪽 페이지, 왼쪽으로 끌면 오른쪽 페이지로 간다.
    const atEdge = neighborIndex(logicalFor(dx > 0 ? "left" : "right")) === -1;
    drag.dx = atEdge ? dx * 0.3 : dx;
    viewerSlide.style.transform = `translateX(${drag.dx}px)`;
}, { passive: true });

function endDrag(allowCommit) {
    if (!drag) return;
    const { dx, active } = drag;
    drag = null;
    if (!active) return;
    const threshold = Math.min(80, viewerStage.clientWidth * 0.2);
    if (allowCommit && Math.abs(dx) > threshold && goViewer(logicalFor(dx < 0 ? "right" : "left"))) return;
    const slide = viewerSlide;
    const d = slideDuration();
    if (d) slide.animate([{ transform: `translateX(${dx}px)` }, { transform: "translateX(0)" }], { duration: 150, easing: "ease-out" });
    slide.style.transform = "";
}

viewerStage.addEventListener("touchend", () => endDrag(true));
viewerStage.addEventListener("touchcancel", () => endDrag(false));

// ---------- 탭: 좌 30% 이전 / 우 30% 다음 / 가운데 40% 상단바 표시·숨김 ----------
// 스와이프 후에는 click이 발생하지 않으므로 탭만 여기로 들어온다.
viewerStage.addEventListener("click", (e) => {
    if (e.target.closest("button, a, audio, .video-controls")) return;
    // 동영상은 좌/중/우 탭 영역을 쓰지 않고 커스텀 플레이어가 처리한다(검은 여백 포함 스테이지 전체).
    if (isVideoActive()) {
        if (!viewerMenu.hidden) {
            closeMenu();
            return;
        }
        viewerSlide._player.onStageClick(e);
        return;
    }
    if (!viewerMenu.hidden) {
        closeMenu();
        return;
    }
    const rect = viewerStage.getBoundingClientRect();
    const ratio = (e.clientX - rect.left) / rect.width;
    // 세로 보기에서는 좌우 이동이 없으므로 어디를 눌러도 상단바를 토글한다.
    if (!isVerticalActive() && ratio < 0.3) goViewer(logicalFor("left"));
    else if (!isVerticalActive() && ratio > 0.7) goViewer(logicalFor("right"));
    else toggleChrome();
});

// ---------- 인증 (세션) ----------
// 페이지를 열면 먼저 GET /api/auth/status로 상태를 확인하고,
// 미설정 → 비밀번호 설정 / 미로그인 → 로그인 / 로그인됨 → 탐색기 순으로 분기한다.
const authScreen = document.getElementById("auth-screen");
const authPanels = {
    pending: document.getElementById("auth-pending"),
    offline: document.getElementById("auth-offline"),
    setup: document.getElementById("setup-form"),
    login: document.getElementById("login-form"),
};
const setupForm = authPanels.setup;
const loginForm = authPanels.login;
const pwModal = document.getElementById("pw-modal");
const pwForm = document.getElementById("pw-form");
const PW_MIN_CHARS = 8;
const PW_MAX_BYTES = 72; // bcrypt 한도

let authState = "pending"; // "pending" | "ok" | "locked"
let authCheck = null; // 진행 중인 verifyAuth (중복 확인 방지)

const textEncoder = new TextEncoder();

function checkPassword(pw) {
    const bytes = textEncoder.encode(pw).length;
    return { len: pw.length >= PW_MIN_CHARS, bytes: bytes <= PW_MAX_BYTES, byteCount: bytes };
}

function passwordProblem(pw) {
    const r = checkPassword(pw);
    if (!r.len) return `비밀번호는 ${PW_MIN_CHARS}자 이상이어야 합니다.`;
    if (!r.bytes) return "비밀번호가 너무 깁니다. 조금 짧게 정해 주세요.";
    return "";
}

// ---------- 비밀번호 표시/숨김 토글 ----------
const EYE_ICON = '<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2" ' +
    'stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
    '<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/></svg>';
const EYE_OFF_ICON = '<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2" ' +
    'stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
    '<path d="M10.6 5.1A10.4 10.4 0 0 1 12 5c6.5 0 10 7 10 7a17.4 17.4 0 0 1-3.2 4.2"/>' +
    '<path d="M6.6 6.6A17.4 17.4 0 0 0 2 12s3.5 7 10 7a10 10 0 0 0 5.4-1.6"/>' +
    '<path d="M9.9 9.9a3 3 0 0 0 4.2 4.2"/><path d="M3 3l18 18"/></svg>';

function setPasswordVisible(btn, visible) {
    const input = document.getElementById(btn.getAttribute("aria-controls"));
    if (input) input.type = visible ? "text" : "password";
    btn.setAttribute("aria-pressed", String(visible));
    btn.setAttribute("aria-label", visible ? "비밀번호 숨기기" : "비밀번호 표시");
    // 가려진 상태 = 눈 열림 아이콘(누르면 표시), 보이는 상태 = 눈 가림 아이콘(누르면 숨김)
    btn.innerHTML = visible ? EYE_OFF_ICON : EYE_ICON;
}

// 화면 전환이나 모달을 닫을 때 모든 입력창을 다시 password로 돌린다.
function resetPasswordVisibility(root) {
    root.querySelectorAll(".pw-toggle").forEach((btn) => setPasswordVisible(btn, false));
}

document.querySelectorAll(".pw-toggle").forEach((btn) => {
    setPasswordVisible(btn, false);
    btn.addEventListener("click", () => setPasswordVisible(btn, btn.getAttribute("aria-pressed") !== "true"));
});

// ---------- 실시간 비밀번호 조건 검증 ----------
// 새 비밀번호 체크리스트, 확인 일치 문구, 제출 버튼 활성화를 입력할 때마다 갱신한다.
const PW_RULE_FORMS = [
    { form: setupForm, pw: "setup-password", confirm: "setup-confirm" },
    { form: pwForm, pw: "pw-new", confirm: "pw-confirm", current: "pw-current" },
];

function ruleFormOf(form) {
    return PW_RULE_FORMS.find((cfg) => cfg.form === form) || null;
}

// 입력창 테두리 색으로 상태를 보여준다. state: "" (중립) | "ok" | "bad"
function setInputState(input, state) {
    input.classList.toggle("is-ok", state === "ok");
    input.classList.toggle("is-bad", state === "bad");
}

function updatePasswordRules(cfg) {
    const pwInput = document.getElementById(cfg.pw);
    const confirmInput = document.getElementById(cfg.confirm);
    const pw = pwInput.value;
    const confirm = confirmInput.value;
    const r = checkPassword(pw);
    const started = pw.length > 0;
    const rulesOk = r.len && r.bytes;
    // 체크리스트는 입력을 시작한 뒤, 아직 충족하지 못한 조건이 있을 때만 보인다.
    const list = cfg.form.querySelector(`.pw-rules[data-for="${cfg.pw}"]`);
    list.hidden = !started || rulesOk;
    for (const li of list.querySelectorAll("li[data-rule]")) {
        const ok = r[li.dataset.rule];
        li.classList.toggle("is-ok", ok);
        li.classList.toggle("is-bad", !ok);
    }
    list.querySelector(".pw-bytes").textContent = `${r.byteCount} / ${PW_MAX_BYTES} bytes`;
    setInputState(pwInput, started ? (rulesOk ? "ok" : "bad") : "");

    const match = cfg.form.querySelector(".pw-match");
    const matches = pw === confirm;
    setInputState(confirmInput, pw && confirm ? (matches ? "ok" : "bad") : "");
    // 두 칸이 모두 입력됐는데 다를 때만 안내한다(일치하면 초록 테두리로 충분하다).
    if (pw && confirm && !matches) {
        match.textContent = "비밀번호가 일치하지 않습니다";
        match.className = "pw-match is-bad";
        match.hidden = false;
    } else {
        match.hidden = true;
    }

    const currentOk = !cfg.current || document.getElementById(cfg.current).value !== "";
    const valid = r.len && r.bytes && confirm !== "" && matches && currentOk;
    // 요청 중에는 setFormBusy가 버튼을 잠그고, 끝나면 다시 이 함수로 상태를 맞춘다.
    if (cfg.form.getAttribute("aria-busy") !== "true") {
        cfg.form.querySelector(".auth-submit").disabled = !valid;
    }
}

PW_RULE_FORMS.forEach((cfg) => {
    cfg.form.addEventListener("input", () => updatePasswordRules(cfg));
    updatePasswordRules(cfg); // 처음에는 제출 버튼이 비활성
});

function setFormError(form, message) {
    const el = form.querySelector(".auth-error");
    el.textContent = message;
    el.hidden = !message;
}

function setFormBusy(form, busy) {
    form.querySelectorAll("button").forEach((b) => { b.disabled = busy; });
    form.setAttribute("aria-busy", String(busy));
    // 요청이 끝나면 제출 버튼은 조건 충족 여부에 따라 다시 정한다.
    const cfg = !busy && ruleFormOf(form);
    if (cfg) updatePasswordRules(cfg);
}
function resetForm(form) {
    form.reset();
    resetPasswordVisibility(form);
    setFormError(form, "");
    setFormBusy(form, false);
    const notice = form.querySelector(".auth-notice");
    if (notice) notice.hidden = true;
}

async function postJson(url, body) {
    return fetch(url, {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: body === undefined ? undefined : JSON.stringify(body),
    });
}

async function fetchAuthStatus() {
    const res = await fetch("/api/auth/status", { credentials: "same-origin", cache: "no-store" });
    if (!res.ok) throw new Error(String(res.status));
    return res.json();
}

// 탐색기 화면과 상태를 모두 비운다(로그아웃/세션 만료).
function lockApp() {
    authState = "locked";
    document.documentElement.classList.remove("auth-ok");
    cancelListRequest();
    clearTimeout(searchTimer);
    searchTimer = null;
    closeViewer();
    setSelectMode(false);
    closeListMenu();
    closeMenu();
    closePasswordModal();
    setSearchOpen(false);
    setSearchPending(false);
    searchInput.value = "";
    entryList.innerHTML = "";
    currentEntries = [];
    folderCache = null;
    selectedKeys.clear();
    currentPath = null;
    currentQuery = "";
    statusMsg.hidden = true;
    searchNotice.hidden = true;
}

function showAuthScreen(mode, notice = "") {
    if (authState === "ok") lockApp();
    else authState = mode === "pending" ? "pending" : "locked";
    document.documentElement.classList.remove("auth-ok", "auth-pending");
    authScreen.hidden = false;
    // 화면 전환 시 이전 입력값과 오류를 지운다.
    resetForm(setupForm);
    resetForm(loginForm);
    for (const [key, panel] of Object.entries(authPanels)) panel.hidden = key !== mode;
    if (mode === "login" && notice) {
        const el = loginForm.querySelector(".auth-notice");
        el.textContent = notice;
        el.hidden = false;
    }
    const first = authPanels[mode].querySelector("input:not([hidden])");
    if (first) first.focus({ preventScroll: true });
}

// 로그인 성공 후 주소(?path=&q=&file=)를 기준으로 탐색기를 처음부터 불러온다.
function enterApp() {
    authState = "ok";
    authScreen.hidden = true;
    resetForm(setupForm);
    resetForm(loginForm);
    document.documentElement.classList.remove("auth-pending");
    document.documentElement.classList.add("auth-ok");
    const path = pathFromUrl();
    const file = fileFromUrl();
    const q = queryFromUrl();
    history.replaceState({ path, q, file }, "", location.href);
    currentPath = null;
    loadEntries(path, false, q).then(() => {
        if (file && currentPath === path) openViewer(file, false);
    });
}

async function refreshAuth(notice = "") {
    let st;
    try {
        st = await fetchAuthStatus();
    } catch (e) {
        showAuthScreen("offline");
        return;
    }
    if (!st.initialized) showAuthScreen("setup");
    else if (!st.authenticated) showAuthScreen("login", notice);
    else enterApp();
}

// 보호된 API가 401을 주면 탐색기를 닫고 상태를 다시 확인해 맞는 화면을 보여준다.
function handleUnauthorized() {
    if (authState !== "ok") return;
    lockApp();
    refreshAuth("세션이 만료되었습니다. 다시 로그인해 주세요.");
}

// 응답 코드를 직접 볼 수 없는 요청(<img>, <video>, 다운로드) 뒤에 세션이 살아 있는지 확인한다.
function verifyAuth() {
    if (authState !== "ok" || authCheck) return authCheck;
    authCheck = fetchAuthStatus()
        .then((st) => {
            if (!st.initialized || !st.authenticated) handleUnauthorized();
        })
        .catch(() => { /* 네트워크 오류는 세션 만료로 보지 않는다 */ })
        .finally(() => { authCheck = null; });
    return authCheck;
}

// 다운로드 링크(<a download>)는 401이어도 페이지가 알 수 없으므로 잠시 뒤 세션을 확인한다.
document.addEventListener("click", (e) => {
    if (authState === "ok" && e.target.closest && e.target.closest("a[download]")) {
        setTimeout(verifyAuth, 1500);
    }
}, true);
// 다른 앱에 갔다가 돌아왔을 때 세션이 끝났으면 바로 로그인 화면으로 보낸다.
document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") verifyAuth();
});

document.getElementById("auth-retry").addEventListener("click", () => {
    showAuthScreen("pending");
    refreshAuth();
});

setupForm.addEventListener("submit", async (e) => {
    e.preventDefault();
    const pw = document.getElementById("setup-password").value;
    const confirm = document.getElementById("setup-confirm").value;
    const problem = passwordProblem(pw) || (pw !== confirm ? "두 비밀번호가 일치하지 않습니다." : "");
    if (problem) {
        setFormError(setupForm, problem);
        return;
    }
    setFormError(setupForm, "");
    setFormBusy(setupForm, true);
    try {
        const res = await postJson("/api/setup", { password: pw });
        if (res.status === 204) {
            enterApp();
        } else if (res.status === 409) {
            await refreshAuth("비밀번호가 이미 설정되어 있습니다. 로그인해 주세요.");
        } else if (res.status === 400) {
            setFormError(setupForm, "사용할 수 없는 비밀번호입니다. 8자 이상, 너무 길지 않게 정해 주세요.");
        } else {
            setFormError(setupForm, "설정하지 못했습니다. 잠시 후 다시 시도해 주세요.");
        }
    } catch (err) {
        setFormError(setupForm, "서버에 연결하지 못했습니다.");
    } finally {
        setFormBusy(setupForm, false);
    }
});

loginForm.addEventListener("submit", async (e) => {
    e.preventDefault(); // Enter 키 제출도 여기로 들어온다
    const input = document.getElementById("login-password");
    if (!input.value) {
        setFormError(loginForm, "비밀번호를 입력해 주세요.");
        return;
    }
    setFormError(loginForm, "");
    setFormBusy(loginForm, true);
    try {
        const res = await postJson("/api/login", { password: input.value });
        if (res.status === 204) {
            enterApp();
        } else if (res.status === 401) {
            setFormError(loginForm, "비밀번호가 올바르지 않습니다.");
            input.value = "";
            input.focus();
        } else if (res.status === 409) {
            await refreshAuth(); // 아직 비밀번호가 없다 → 설정 화면
        } else {
            setFormError(loginForm, "로그인하지 못했습니다. 잠시 후 다시 시도해 주세요.");
        }
    } catch (err) {
        setFormError(loginForm, "서버에 연결하지 못했습니다.");
    } finally {
        setFormBusy(loginForm, false);
    }
});

// ---------- 로그아웃 ----------
const logoutBtn = document.getElementById("list-logout");
logoutBtn.addEventListener("click", async () => {
    closeListMenu();
    logoutBtn.disabled = true;
    try {
        const res = await postJson("/api/logout");
        // 204(로그아웃) 또는 401(이미 만료)이면 로그인 화면으로 간다.
        if (res.status === 204 || res.status === 401) {
            lockApp();
            showAuthScreen("login", "로그아웃되었습니다.");
        } else {
            showToast("로그아웃하지 못했습니다.");
        }
    } catch (err) {
        showToast("서버에 연결하지 못했습니다.");
    } finally {
        logoutBtn.disabled = false;
    }
});

// ---------- 비밀번호 변경 모달 ----------
const changePwBtn = document.getElementById("list-change-pw");
let pwModalReturnFocus = null;

function openPasswordModal() {
    closeListMenu();
    resetForm(pwForm);
    // PC에서는 ⋮ 버튼이 숨겨져 있으므로 보이는 쪽(비밀번호 변경 버튼)으로 포커스를 돌려준다.
    pwModalReturnFocus = listMenuBtn.offsetParent === null ? changePwBtn : listMenuBtn;
    pwModal.hidden = false;
    document.getElementById("pw-current").focus();
}

function closePasswordModal() {
    if (pwModal.hidden) return;
    pwModal.hidden = true;
    resetForm(pwForm);
    if (pwModalReturnFocus && authState === "ok") pwModalReturnFocus.focus({ preventScroll: true });
    pwModalReturnFocus = null;
}

changePwBtn.addEventListener("click", openPasswordModal);
pwModal.querySelectorAll("[data-close]").forEach((el) => el.addEventListener("click", () => {
    if (pwForm.getAttribute("aria-busy") !== "true") closePasswordModal();
}));
pwModal.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && pwForm.getAttribute("aria-busy") !== "true") {
        e.preventDefault();
        closePasswordModal();
    }
});

pwForm.addEventListener("submit", async (e) => {
    e.preventDefault();
    const current = document.getElementById("pw-current").value;
    const next = document.getElementById("pw-new").value;
    const confirm = document.getElementById("pw-confirm").value;
    let problem = "";
    if (!current) problem = "현재 비밀번호를 입력해 주세요.";
    else problem = passwordProblem(next);
    if (!problem && next !== confirm) problem = "새 비밀번호가 서로 일치하지 않습니다.";
    if (!problem && next === current) problem = "현재 비밀번호와 다른 비밀번호를 입력해 주세요.";
    if (problem) {
        setFormError(pwForm, problem);
        return;
    }
    setFormError(pwForm, "");
    setFormBusy(pwForm, true);
    try {
        const res = await postJson("/api/change-password", { current_password: current, new_password: next });
        if (res.status === 204) {
            setFormBusy(pwForm, false);
            closePasswordModal();
            showToast("비밀번호를 변경했습니다.");
            return;
        }
        if (res.status === 401) {
            // 401은 "현재 비밀번호 불일치"와 "세션 만료" 두 경우가 있다. 세션부터 확인한다.
            const st = await fetchAuthStatus().catch(() => null);
            if (st && !st.authenticated) {
                setFormBusy(pwForm, false);
                handleUnauthorized();
                return;
            }
            setFormError(pwForm, "현재 비밀번호가 올바르지 않습니다.");
            const cur = document.getElementById("pw-current");
            cur.value = "";
            cur.focus();
        } else if (res.status === 400) {
            setFormError(pwForm, "사용할 수 없는 새 비밀번호입니다. 8자 이상, 너무 길지 않게 정해 주세요.");
        } else {
            setFormError(pwForm, "변경하지 못했습니다. 잠시 후 다시 시도해 주세요.");
        }
    } catch (err) {
        setFormError(pwForm, "서버에 연결하지 못했습니다.");
    }
    setFormBusy(pwForm, false);
});

refreshAuth();