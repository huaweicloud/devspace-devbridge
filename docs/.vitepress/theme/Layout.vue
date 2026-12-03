<script setup>
import { ref, onMounted, watch, nextTick, onBeforeUnmount } from "vue";
import { useRoute, useData } from "vitepress";
import DefaultTheme from "vitepress/theme";
import TranslationNotice from "./TranslationNotice.vue";
import Breadcrumb from "./Breadcrumb.vue";

const route = useRoute();
const { page, theme } = useData();
const target = ref(null);
let mountEl = null;

const lastUpdatedRef = ref(null);

function formatLastUpdated(ts) {
  if (!ts) return "";
  const dt = new Date(ts);
  if (isNaN(dt)) return "";
  const pad = (n) => String(n).padStart(2, "0");
  return `${dt.getFullYear()}-${pad(dt.getMonth() + 1)}-${pad(dt.getDate())} ${pad(dt.getHours())}:${pad(dt.getMinutes())}`;
}

const collapsed = ref(false);
function toggle() {
  collapsed.value = !collapsed.value;
}
watch(collapsed, (v) => {
  document.documentElement.classList.toggle("sidebar-collapsed", v);
  try {
    localStorage.setItem("devbridge-sidebar-collapsed", String(v));
  } catch {}
});

const asideCollapsed = ref(false);
function toggleAside() {
  asideCollapsed.value = !asideCollapsed.value;
}
watch(asideCollapsed, (v) => {
  document.documentElement.classList.toggle("aside-collapsed", v);
  try {
    localStorage.setItem("devbridge-aside-collapsed", String(v));
  } catch {}
});

const asideToggleEl = ref(null);
function moveAsideToggle() {
  const title = document.querySelector(".VPDocAsideOutline .outline-title");
  if (
    title &&
    asideToggleEl.value &&
    title !== asideToggleEl.value.parentElement
  ) {
    title.appendChild(asideToggleEl.value);
  }
}

/* === aside 响应式：根据断点移动 aside DOM === */
const mobileAsideOpen = ref(false);
let asideResizeHandler = null;

/* 路由切换时 Vue 会整体替换正文 DOM，把移入正文流的 aside 一起带出文档，
   这里缓存 aside 元素，丢失时重新挂回，保证导读始终存在 */
let cachedAside = null;

function getAsideEl() {
  /* Vue vnode 的原生位置：.VPDoc .container 直属子级。
     优先采用该元素（Vue 更新目录内容时写的就是它），并清掉其它副本，
     避免保留旧缓存副本导致导读内容不随页面切换更新 */
  const vueEl = document.querySelector(".VPDoc .container > .aside");
  if (vueEl) {
    document.querySelectorAll(".VPDoc .aside").forEach((el) => {
      if (el !== vueEl) el.remove();
    });
    cachedAside = vueEl;
    return vueEl;
  }
  /* Vue 的元素不在原生位置（被移入吸顶栏/正文中）：若正文存在多个副本则去重 */
  const all = document.querySelectorAll(".VPDoc .aside");
  for (let i = 1; i < all.length; i++) {
    all[i].remove();
  }
  const current = all[0] || null;
  if (current) {
    cachedAside = current;
    return current;
  }
  if (cachedAside && document.querySelector(".VPDoc.has-aside")) {
    return cachedAside;
  }
  return null;
}

function handleAsideResponsive() {
  const aside = getAsideEl();
  const contentContainer = document.querySelector(".VPDoc .content-container");
  const container = document.querySelector(".VPDoc .container");
  const content = document.querySelector(".VPDoc .content");

  if (!aside || !container) return;

  const w = window.innerWidth;

  if (w > 1024) {
    if (content && aside.parentElement !== container) {
      container.insertBefore(aside, content);
    }
    aside.classList.remove(
      "aside-in-content",
      "aside-in-localnav",
      "aside-sticky",
      "aside-expanded",
    );
    if (aside.style.display) {
      aside.style.display = "";
    }
  } else if (w > 768) {
    if (document.documentElement.classList.contains("localnav-visible")) {
      moveAsideIntoBar();
      return;
    }
    if (contentContainer) {
      const lastUpdated = contentContainer.querySelector(".doc-last-updated");
      const h1 = contentContainer.querySelector("h1");
      const reference = lastUpdated || h1;
      if (reference) {
        if (
          aside.parentElement !== reference.parentElement ||
          aside.previousElementSibling !== reference
        ) {
          reference.insertAdjacentElement("afterend", aside);
        }
      } else if (aside.parentElement !== contentContainer) {
        contentContainer.insertBefore(aside, contentContainer.firstChild);
      }
    }
    aside.classList.add("aside-in-content");
    aside.classList.remove("aside-in-localnav", "aside-expanded");
    if (aside.style.display) {
      aside.style.display = "";
    }
  } else {
    if (mobileAsideOpen.value) {
      const panel = document.querySelector(".mobile-aside-panel");
      if (panel && aside.parentElement !== panel) {
        panel.appendChild(aside);
      }
    } else {
      if (content && aside.parentElement !== container) {
        container.insertBefore(aside, content);
      }
    }
    aside.classList.remove(
      "aside-in-content",
      "aside-in-localnav",
      "aside-sticky",
      "aside-expanded",
    );
  }
}

/* === VPLocalNav：滚动超过文本导读后吸顶展示（769px-1024px，对标华为云 fixedd） === */
let localNavScrollHandler = null;
let localNavClickHandler = null;
let localNavTicking = false;

function getGuideAnchor() {
  const cc = document.querySelector(".VPDoc .content-container");
  if (!cc) return null;
  return (
    cc.querySelector(".doc-last-updated") || cc.querySelector("h1") || null
  );
}

/* 吸顶时把导读移入吸顶栏（默认收起），原位置留等高占位避免内容跳动 */
let stickyExpanded = false;
let lastNavPath = "";

function moveAsideIntoBar() {
  const aside = getAsideEl();
  const bar = document.querySelector(".VPLocalNav .container");
  if (!aside || !bar) return;
  /* 防重复：清掉吸顶栏内可能残留的旧 aside 副本 */
  bar.querySelectorAll(".aside").forEach((el) => {
    if (el !== aside) el.remove();
  });
  if (aside.parentElement !== bar) {
    bar.appendChild(aside);
  }
  aside.classList.remove("aside-in-content", "aside-expanded");
  aside.classList.add("aside-in-localnav");
  if (stickyExpanded) {
    aside.classList.add("aside-expanded");
  }
}

function moveAsideBackInline() {
  const aside = getAsideEl();
  if (!aside) return;
  stickyExpanded = aside.classList.contains("aside-expanded");
  aside.classList.remove("aside-in-localnav", "aside-expanded");
  aside.classList.add("aside-in-content");
  const anchor = getGuideAnchor();
  if (anchor) {
    anchor.insertAdjacentElement("afterend", aside);
  } else {
    const cc = document.querySelector(".VPDoc .content-container");
    if (cc && aside.parentElement !== cc) {
      cc.insertBefore(aside, cc.firstChild);
    }
  }
}
function updateLocalNavVisibility() {
  const root = document.documentElement;
  const w = window.innerWidth;
  if (w <= 768 || w > 1024) {
    if (root.classList.contains("localnav-visible")) {
      root.classList.remove("localnav-visible");
    }
    return;
  }
  const visible = root.classList.contains("localnav-visible");
  /* 一滚动就收起内联导读并吸顶（对标华为云）：阈值 5px，
     回到顶部以下则恢复内联导读 */
  const past = window.scrollY > 5;
  if (past && !visible) {
    root.classList.add("localnav-visible");
    moveAsideIntoBar();
  } else if (!past && visible) {
    root.classList.remove("localnav-visible");
    moveAsideBackInline();
  }
}
/* 滚动选中跟踪：VitePress 的 useActiveAnchor 在 <1280px 时禁用
   （useAside 为 false），吸顶栏内需自行按滚动位置高亮当前标题 */
let pinnedLink = null;
let localNavUnpinHandler = null;

function updateBarActiveState() {
  const asideEl = document.querySelector(".aside-in-localnav");
  if (!asideEl) return;
  const links = asideEl.querySelectorAll(".outline-link");
  if (!links.length) return;
  /* 点击目录项后锁定该项：锚点滚动动画期间/结束后不被重算覆盖，
     用户手动滚动（滚轮/触摸/按键）后恢复按位置自动跟踪（华为云同款行为） */
  if (pinnedLink) {
    if (asideEl.contains(pinnedLink)) {
      links.forEach((l) => l.classList.toggle("active", l === pinnedLink));
      return;
    }
    pinnedLink = null;
  }
  const navHeight =
    parseInt(
      getComputedStyle(document.documentElement).getPropertyValue(
        "--vp-nav-height",
      ),
    ) || 60;
  const headings = [];
  links.forEach((link) => {
    const href = link.getAttribute("href") || "";
    if (!href.startsWith("#")) return;
    const raw = href.slice(1);
    let id = raw;
    try {
      id = decodeURIComponent(raw);
    } catch {
      id = raw;
    }
    const heading = document.getElementById(id) || document.getElementById(raw);
    if (heading) {
      headings.push({ link, heading });
    }
  });
  if (!headings.length) return;
  const maxScroll = document.documentElement.scrollHeight - window.innerHeight;
  const scrollY = window.scrollY;
  const remaining = maxScroll - scrollY;
  /* 基础判定线：导航栏 + 24px + 4px 容差（对标 VitePress offset+4，
     锚点滚动后标题恰好落在判定线上也能选中） */
  const baseLine = navHeight + 28;
  let line = baseLine;
  /* 自适应加深仅作用于最后一屏（平滑过渡）：
     窄屏章节短，尾部标题滚到底也够不到基础判定线，
     加深判定线保证尾部标题依次选中；页面中部不受影响 */
  if (remaining < window.innerHeight) {
    const lastTopAtMax =
      headings[headings.length - 1].heading.getBoundingClientRect().top +
      remaining;
    const deepLine = Math.min(lastTopAtMax + 10, window.innerHeight - 40);
    if (deepLine > line) {
      line = line + (deepLine - line) * (1 - remaining / window.innerHeight);
    }
  }
  let active = null;
  headings.forEach(({ link, heading }) => {
    if (heading.getBoundingClientRect().top <= line) {
      active = link;
    }
  });
  /* 页面顶部（未滚过任何标题）：默认选中第一个标题 */
  if (!active) {
    active = headings[0].link;
  }
  /* 页面滚到底（或距底不足 40px）：强制选中最后一项（对标 VitePress isBottom） */
  const distanceToBottom = maxScroll - scrollY;
  if (distanceToBottom < 40) {
    active = links[links.length - 1];
  }
  links.forEach((l) => {
    l.classList.toggle("active", l === active);
  });
}

/* 用户手动滚动后解除点击锁定，恢复按位置自动跟踪 */
function setupLocalNavUnpin() {
  if (localNavUnpinHandler) return;
  localNavUnpinHandler = (e) => {
    if (
      e.type === "keydown" &&
      ![
        "ArrowUp",
        "ArrowDown",
        "PageUp",
        "PageDown",
        "Home",
        "End",
        " ",
      ].includes(e.key)
    ) {
      return;
    }
    pinnedLink = null;
  };
  window.addEventListener("wheel", localNavUnpinHandler, { passive: true });
  window.addEventListener("touchmove", localNavUnpinHandler, { passive: true });
  window.addEventListener("keydown", localNavUnpinHandler);
}

/* 路由切换：清除旧页面遗留的选中态并选中第一个标题
   （aside 元素跨页面复用，旧 active 类会一直残留） */
function resetAsideActiveState() {
  pinnedLink = null;
  const aside = document.querySelector(".VPDoc .aside");
  if (!aside) return;
  const links = aside.querySelectorAll(".outline-link");
  links.forEach((l) => l.classList.remove("active"));
  if (links[0]) {
    links[0].classList.add("active");
  }
}

/* 点击吸顶栏标题/双箭头：展开导读 ↔ 收起导读 */
function setupLocalNavClickToggle() {
  if (localNavClickHandler) return;
  localNavClickHandler = (e) => {
    const title = e.target.closest(
      ".aside-in-localnav .VPDocAsideOutline .outline-title",
    );
    if (title) {
      const aside = title.closest(".aside-in-localnav");
      if (aside) {
        aside.classList.toggle("aside-expanded");
        stickyExpanded = aside.classList.contains("aside-expanded");
        /* 展开时立即按当前滚动位置高亮对应标题 */
        updateBarActiveState();
      }
      return;
    }
    /* 点击目录项：立即高亮并锁定该项，吸顶栏保持展开不关闭 */
    const link = e.target.closest(".aside-in-localnav .outline-link");
    if (link) {
      pinnedLink = link;
      const asideEl = link.closest(".aside-in-localnav");
      if (asideEl) {
        asideEl
          .querySelectorAll(".outline-link")
          .forEach((l) => l.classList.toggle("active", l === link));
      }
    }
  };
  document.addEventListener("click", localNavClickHandler);
}

function setupLocalNavScroll() {
  if (localNavScrollHandler) {
    window.removeEventListener("scroll", localNavScrollHandler);
  }
  localNavScrollHandler = () => {
    if (localNavTicking) return;
    localNavTicking = true;
    requestAnimationFrame(() => {
      localNavTicking = false;
      updateLocalNavVisibility();
      updateBarActiveState();
    });
  };
  window.addEventListener("scroll", localNavScrollHandler, { passive: true });
}

/* === 路由切换后同步导读位置（rAF 防抖 + MutationObserver 兜底） === */
let asideSyncScheduled = false;
let asideMutationObserver = null;

function scheduleAsideSync() {
  if (asideSyncScheduled) return;
  asideSyncScheduled = true;
  requestAnimationFrame(() => {
    asideSyncScheduled = false;
    moveLastUpdated();
    handleAsideResponsive();
    moveAsideToggle();
    updateLocalNavVisibility();
  });
}

function setupAsideObserver() {
  if (asideMutationObserver) return;
  asideMutationObserver = new MutationObserver(scheduleAsideSync);
  asideMutationObserver.observe(document.body, {
    childList: true,
    subtree: true,
  });
}

function openMobileAside() {
  mobileAsideOpen.value = true;
  nextTick(() => {
    const panel = document.querySelector(".mobile-aside-panel");
    const aside = getAsideEl();
    if (panel && aside) {
      panel.appendChild(aside);
      aside.style.display = "block";
      aside.classList.remove(
        "aside-in-content",
        "aside-sticky",
        "aside-expanded",
      );
      panel.querySelectorAll(".outline-link").forEach((link) => {
        link.addEventListener("click", () => {
          closeMobileAside();
        });
      });
    }
  });
}

function closeMobileAside() {
  mobileAsideOpen.value = false;
  nextTick(() => {
    handleAsideResponsive();
  });
}

function startResize(e) {
  e.preventDefault();
  document.documentElement.classList.add("sidebar-resizing");

  const onMove = (ev) => {
    const x = ev.touches ? ev.touches[0].clientX : ev.clientX;
    const sliderLeftPct = parseFloat(
      getComputedStyle(document.documentElement)
        .getPropertyValue("--vp-slider-left")
        .trim() || "0",
    );
    const sliderLeft = (window.innerWidth * sliderLeftPct) / 100;
    let w = x - sliderLeft;
    const minW = window.innerWidth * 0.1;
    const maxW = window.innerWidth * 0.4;
    w = Math.max(minW, Math.min(maxW, w));
    document.documentElement.style.setProperty("--vp-nav-width", w + "px");
  };
  const onUp = () => {
    document.documentElement.classList.remove("sidebar-resizing");
    document.removeEventListener("mousemove", onMove);
    document.removeEventListener("mouseup", onUp);
    document.removeEventListener("touchmove", onMove);
    document.removeEventListener("touchend", onUp);
    try {
      const w = document.documentElement.style
        .getPropertyValue("--vp-nav-width")
        .trim();
      if (w) localStorage.setItem("devbridge-sidebar-width", w);
    } catch {}
  };
  document.addEventListener("mousemove", onMove);
  document.addEventListener("mouseup", onUp);
  document.addEventListener("touchmove", onMove, { passive: false });
  document.addEventListener("touchend", onUp);
}

function setupTarget() {
  if (mountEl && mountEl.parentNode) {
    mountEl.parentNode.removeChild(mountEl);
    mountEl = null;
  }
  const container = document.querySelector(".content-container");
  if (container) {
    mountEl = document.createElement("div");
    container.insertBefore(mountEl, container.firstChild);
    target.value = mountEl;
  }
}

onMounted(() => {
  nextTick(setupTarget);
  lastNavPath = route.path;
  try {
    collapsed.value =
      localStorage.getItem("devbridge-sidebar-collapsed") === "true";
    asideCollapsed.value =
      localStorage.getItem("devbridge-aside-collapsed") === "true";
    const savedWidth = localStorage.getItem("devbridge-sidebar-width");
    if (savedWidth) {
      const px = parseFloat(savedWidth);
      const minW = window.innerWidth * 0.1;
      const maxW = window.innerWidth * 0.4;
      if (px >= minW && px <= maxW) {
        document.documentElement.style.setProperty(
          "--vp-nav-width",
          savedWidth,
        );
      } else {
        localStorage.removeItem("devbridge-sidebar-width");
      }
    }
  } catch {}
});

watch(
  () => route.path,
  () => {
    target.value = null;
    nextTick(() => setTimeout(setupTarget, 0));
  },
);

onBeforeUnmount(() => {
  if (mountEl && mountEl.parentNode) {
    mountEl.parentNode.removeChild(mountEl);
  }
  removeImgClickHandler();
  if (asideResizeHandler) {
    window.removeEventListener("resize", asideResizeHandler);
  }
  if (localNavScrollHandler) {
    window.removeEventListener("scroll", localNavScrollHandler);
  }
  if (localNavClickHandler) {
    document.removeEventListener("click", localNavClickHandler);
    localNavClickHandler = null;
  }
  if (localNavUnpinHandler) {
    window.removeEventListener("wheel", localNavUnpinHandler);
    window.removeEventListener("touchmove", localNavUnpinHandler);
    window.removeEventListener("keydown", localNavUnpinHandler);
    localNavUnpinHandler = null;
  }
  if (asideMutationObserver) {
    asideMutationObserver.disconnect();
    asideMutationObserver = null;
  }
});

/* === 图片点击放大 === */
let imgClickHandler = null;
function setupImgZoom() {
  removeImgClickHandler();
  imgClickHandler = (e) => {
    const img = e.target.closest(".vp-doc img");
    if (!img) return;
    if (img.closest('div[class*="language-"]')) return;
    e.preventDefault();
    const overlay = document.createElement("div");
    overlay.className = "img-lightbox";
    const clone = document.createElement("img");
    clone.src = img.src;
    clone.alt = img.alt || "";
    overlay.appendChild(clone);
    overlay.addEventListener("click", () => {
      overlay.remove();
    });
    document.body.appendChild(overlay);
  };
  document.addEventListener("click", imgClickHandler, true);
}
function removeImgClickHandler() {
  if (imgClickHandler) {
    document.removeEventListener("click", imgClickHandler, true);
    imgClickHandler = null;
  }
}

/* === 最后更新时间移到标题下方 === */
function moveLastUpdated() {
  const h1 = document.querySelector(".vp-doc h1");
  if (
    h1 &&
    lastUpdatedRef.value &&
    lastUpdatedRef.value.parentElement !== h1.parentElement
  ) {
    h1.insertAdjacentElement("afterend", lastUpdatedRef.value);
  }
}

/* === 代码块：替换复制图标 + 添加深浅色切换按钮 + 修正语法高亮 === */
function setupCodeBlocks() {
  const blocks = document.querySelectorAll('.vp-doc div[class*="language-"]');
  blocks.forEach((block) => {
    if (block.dataset.codeBlockInit) return;
    block.dataset.codeBlockInit = "1";

    const copyBtn = block.querySelector(".copy");
    if (copyBtn) {
      copyBtn.removeAttribute("title");
      copyBtn.innerHTML =
        '<img class="icon-light-default" src="/devspace-devbridge/images/support-doc-revision-copy-m.svg" alt="复制">' +
        '<img class="icon-light-hover" src="/devspace-devbridge/images/support-doc-revision-copy-h.svg" alt="复制">' +
        '<img class="icon-dark-default" src="/devspace-devbridge/images/support-doc-revision-copy-dark-m.svg" alt="复制">' +
        '<img class="icon-dark-hover" src="/devspace-devbridge/images/support-doc-revision-copy-dark-h.svg" alt="复制">' +
        '<span class="code-btn-tooltip">复制</span>';
      copyBtn.addEventListener("click", (e) => {
        e.stopPropagation();
        const pre = block.querySelector("pre");
        const text = pre ? pre.textContent : "";
        if (text) {
          navigator.clipboard.writeText(text).then(() => {
            const tooltip = copyBtn.querySelector(".code-btn-tooltip");
            if (tooltip) {
              tooltip.textContent = "复制成功";
              setTimeout(() => {
                tooltip.textContent = "复制";
              }, 2000);
            }
          });
        }
      });
    }

    const toggleBtn = document.createElement("button");
    toggleBtn.className = "code-theme-toggle";
    toggleBtn.type = "button";
    toggleBtn.innerHTML =
      '<img class="icon-light-default" src="/devspace-devbridge/images/support-doc-revision-cgc-m.svg" alt="切换主题">' +
      '<img class="icon-light-hover" src="/devspace-devbridge/images/support-doc-revision-cgc-h.svg" alt="切换主题">' +
      '<img class="icon-dark-default" src="/devspace-devbridge/images/support-doc-revision-cgc-dark-m.svg" alt="切换主题">' +
      '<img class="icon-dark-hover" src="/devspace-devbridge/images/support-doc-revision-cgc-dark-h.svg" alt="切换主题">' +
      '<span class="code-btn-tooltip">夜间模式</span>';
    toggleBtn.addEventListener("click", () => {
      block.classList.toggle("code-dark");
      const isDark = block.classList.contains("code-dark");
      const tooltip = toggleBtn.querySelector(".code-btn-tooltip");
      if (tooltip) {
        tooltip.textContent = isDark ? "日间模式" : "夜间模式";
      }
    });
    block.appendChild(toggleBtn);

    const isCmdLang = /language-(bash|shell|powershell|console)/.test(
      block.className,
    );
    if (isCmdLang) {
      const spans = block.querySelectorAll(".vp-code span[style]");
      spans.forEach((span) => {
        const style = span.getAttribute("style") || "";
        const text = span.textContent;

        if (style.includes("--shiki-light:#0F5ED4") && text.includes(".")) {
          span.style.setProperty("--shiki-light", "#191919", "important");
          span.style.setProperty("--shiki-dark", "#FFFFFF", "important");
        }

        if (style.includes("--shiki-light:#191919")) {
          const m = text.match(/^(\s*)(irm|iex|devbridge)(\s.*)?$/);
          if (m) {
            const [, leading, cmdName, rest] = m;
            const prev = span.previousSibling;
            const prevText = prev ? prev.textContent : "";
            const inUrl = /[/.\\-]$/.test(prevText);
            if (inUrl) return;
            if (leading) {
              span.textContent = leading;
              const cmdSpan = document.createElement("span");
              cmdSpan.style.setProperty(
                "--shiki-light",
                "#841eb0",
                "important",
              );
              cmdSpan.style.setProperty("--shiki-dark", "#d083f1", "important");
              cmdSpan.textContent = cmdName;
              span.parentNode.insertBefore(cmdSpan, span.nextSibling);
              if (rest) {
                const restSpan = document.createElement("span");
                restSpan.style.setProperty(
                  "--shiki-light",
                  "#191919",
                  "important",
                );
                restSpan.style.setProperty(
                  "--shiki-dark",
                  "#FFFFFF",
                  "important",
                );
                restSpan.textContent = rest;
                span.parentNode.insertBefore(restSpan, cmdSpan.nextSibling);
              }
            } else {
              span.style.setProperty("--shiki-light", "#841eb0", "important");
              span.style.setProperty("--shiki-dark", "#d083f1", "important");
              span.textContent = cmdName;
              if (rest) {
                const restSpan = document.createElement("span");
                restSpan.style.setProperty(
                  "--shiki-light",
                  "#191919",
                  "important",
                );
                restSpan.style.setProperty(
                  "--shiki-dark",
                  "#FFFFFF",
                  "important",
                );
                restSpan.textContent = rest;
                span.parentNode.insertBefore(restSpan, span.nextSibling);
              }
            }
          }
        }
      });
    }
  });
}

onMounted(() => {
  nextTick(() => {
    setupImgZoom();
    moveLastUpdated();
    setupCodeBlocks();
    moveAsideToggle();
    handleAsideResponsive();
    setupLocalNavScroll();
    setupLocalNavClickToggle();
    setupLocalNavUnpin();
    setupAsideObserver();
    updateLocalNavVisibility();
  });
  setTimeout(() => {
    moveLastUpdated();
    setupCodeBlocks();
    moveAsideToggle();
    handleAsideResponsive();
    updateLocalNavVisibility();
  }, 300);

  asideResizeHandler = () => {
    handleAsideResponsive();
    updateLocalNavVisibility();
    if (window.innerWidth > 768 && mobileAsideOpen.value) {
      closeMobileAside();
    }
  };
  window.addEventListener("resize", asideResizeHandler);
});
watch(
  () => route.path,
  (path) => {
    /* 锚点点击仅 hash 变化时 path 若仍触发，跳过重置，避免吸顶导读被误收起 */
    if (path === lastNavPath) return;
    lastNavPath = path;
    nextTick(() => {
      document.documentElement.classList.remove("localnav-visible");
      resetAsideActiveState();
      setupImgZoom();
      moveLastUpdated();
      setupCodeBlocks();
      moveAsideToggle();
      handleAsideResponsive();
      updateLocalNavVisibility();
    });
    setTimeout(() => {
      resetAsideActiveState();
      moveLastUpdated();
      setupCodeBlocks();
      moveAsideToggle();
      handleAsideResponsive();
      updateLocalNavVisibility();
    }, 300);
  },
);
</script>

<template>
  <DefaultTheme.Layout>
    <template #doc-top>
      <ClientOnly>
        <Breadcrumb />
        <div
          v-if="page.lastUpdated"
          ref="lastUpdatedRef"
          class="doc-last-updated"
        >
          <span class="last-updated-label"
            >{{ theme.lastUpdated?.text || "Last updated" }}:</span
          >
          <time :datetime="new Date(page.lastUpdated).toISOString()">{{
            formatLastUpdated(page.lastUpdated)
          }}</time>
        </div>
        <Teleport v-if="target" :to="target">
          <TranslationNotice />
        </Teleport>
      </ClientOnly>
    </template>
    <template #sidebar-nav-after>
      <ClientOnly>
        <Teleport to="body">
          <button
            type="button"
            class="sidebar-toggle"
            :class="{ collapsed }"
            :aria-label="collapsed ? '展开目录' : '折叠目录'"
            @click="toggle"
          />
          <div
            class="sidebar-resizer"
            @mousedown="startResize"
            @touchstart="startResize"
          />
        </Teleport>
      </ClientOnly>
    </template>
    <template #aside-outline-before>
      <ClientOnly>
        <button
          ref="asideToggleEl"
          type="button"
          class="aside-toggle"
          :class="{ collapsed: asideCollapsed }"
          :aria-label="asideCollapsed ? '展开导读' : '折叠导读'"
          @click="toggleAside"
        />
      </ClientOnly>
    </template>
    <template #nav-bar-content-after>
      <ClientOnly>
        <button
          type="button"
          class="mobile-aside-btn"
          aria-label="打开导读"
          @click="openMobileAside"
        >
          <svg
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
          >
            <line x1="4" y1="6" x2="20" y2="6" />
            <line x1="8" y1="12" x2="20" y2="12" />
            <line x1="8" y1="18" x2="20" y2="18" />
            <circle cx="4" cy="12" r="1.5" fill="currentColor" stroke="none" />
            <circle cx="4" cy="18" r="1.5" fill="currentColor" stroke="none" />
          </svg>
        </button>
      </ClientOnly>
    </template>
  </DefaultTheme.Layout>
  <ClientOnly>
    <Teleport to="body">
      <div
        class="mobile-aside-overlay"
        :class="{ active: mobileAsideOpen }"
        @click="closeMobileAside"
      />
      <div class="mobile-aside-panel" :class="{ active: mobileAsideOpen }" />
    </Teleport>
  </ClientOnly>
</template>
