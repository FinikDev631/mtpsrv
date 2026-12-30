import { LogOut, Search, UserRound, Zap } from "lucide-react";
import { useEffect, useState, type ReactNode } from "react";
import { api } from "../api";
import { LanguageSwitch, useI18n } from "../i18n";
import { navSections, visibleTabs, activeSectionId, sectionById, matchTab } from "../nav";
import { usePermissions } from "../permissions";
import { type Navigate, type RouteState, routeTitle } from "../routing";
import { ThemeSwitch } from "../theme";
import { AppLink } from "./AppLink";
import { AppBackground } from "./AppBackground";
import { SectionTabs } from "./SectionTabs";
import { CommandPaletteModal, QuickGrantModal } from "./QuickGrantModal";
import { withBase } from "../lib/base";

export function BootScreen() {
  const { t } = useI18n();
  return (
    <div className="boot-screen">
      <div className="brand compact brand-elevated">
        <span className="brand-mark"><img src={withBase("/mtpsrv-logo.svg")} alt="" /></span>
        <span>
          <strong>mtpsrv</strong>
          <small>{t("app.adminConsole")}</small>
        </span>
      </div>
      <div className="loader-bar" />
    </div>
  );
}

export function Shell({
  actor,
  route,
  navigate,
  onLogout,
  children
}: {
  actor: string;
  route: RouteState;
  navigate: Navigate;
  onLogout: () => void;
  children: ReactNode;
}) {
  const { t } = useI18n();
  const { can } = usePermissions();
  const activeId = activeSectionId(route.path, can);
  const activeSection = activeId ? sectionById(activeId) : undefined;
  const sectionTabs = activeSection ? visibleTabs(activeSection, can) : [];
  const showParent = sectionTabs.length > 1;
  const parentLabel = activeSection ? t(activeSection.labelKey) : "";
  const currentTab = matchTab(sectionTabs, route.path);
  const titleLabel = currentTab ? t(currentTab.labelKey) : routeTitle(route.path, t);

  const [identity, setIdentity] = useState<{ name: string; iconExt?: string } | null>(null);
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [quickGrantTab, setQuickGrantTab] = useState<"stars" | "premium" | "spamblock" | "rating" | null>(null);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setPaletteOpen((v) => !v);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  useEffect(() => {
    const onOpenQuick = (e: Event) => {
      const detail = (e as CustomEvent<{ tab?: "stars" | "premium" | "spamblock" | "rating" }>).detail;
      setQuickGrantTab(detail?.tab ?? "stars");
    };
    window.addEventListener("mtpsrv:open-quick-grant", onOpenQuick);
    return () => window.removeEventListener("mtpsrv:open-quick-grant", onOpenQuick);
  }, []);

  useEffect(() => {
    if (!can("server.manage")) return;
    const load = () => {
      api.serverIdentity()
        .then((info) => setIdentity({ name: info.name, iconExt: info.icon_ext }))
        .catch(() => undefined);
    };
    load();
    window.addEventListener("telesrv:identity-changed", load);
    return () => window.removeEventListener("telesrv:identity-changed", load);
  }, [can]);

  const [brandIconFailed, setBrandIconFailed] = useState(false);
  const brandName = identity?.name?.trim() || "mtpsrv";
  const brandIconSrc = identity?.iconExt && !brandIconFailed ? api.serverIconURL() : withBase("/mtpsrv-logo.svg");

  useEffect(() => {
    document.title = `${brandName} · Control Panel`;
  }, [brandName]);

  useEffect(() => {
    let link = document.querySelector<HTMLLinkElement>("link[rel='icon']");
    if (!link) {
      link = document.createElement("link");
      link.rel = "icon";
      document.head.appendChild(link);
    }
    link.href = brandIconSrc;
  }, [brandIconSrc]);

  async function logout() {
    await api.logout().catch(() => undefined);
    onLogout();
  }

  return (
    <div className="mtpsrv-shell">
      <header className="mtpsrv-header">
        <div className="mtpsrv-header-inner">
          <div className="mtpsrv-header-top">
            <AppLink className="mtpsrv-brand-pill" href="/" navigate={navigate}>
              <span className="mtpsrv-brand-icon">
                <img src={brandIconSrc} alt={brandName} onError={() => setBrandIconFailed(true)} />
              </span>
              <span className="mtpsrv-brand-text">
                <strong>{brandName}</strong>
                <small>MTProto Control</small>
              </span>
              <span className="mtpsrv-live-dot" title="Server Online" />
            </AppLink>

            <button
              type="button"
              className="mtpsrv-cmd-trigger"
              onClick={() => setPaletteOpen(true)}
              title="Быстрый поиск и команды (Ctrl+K)"
            >
              <Search size={15} />
              <span>Поиск раздела или действия…</span>
              <kbd>Ctrl+K</kbd>
            </button>

            <div className="mtpsrv-header-actions">
              <button
                type="button"
                className="btn primary icon-text mtpsrv-quick-btn"
                onClick={() => setQuickGrantTab("stars")}
              >
                <Zap size={15} /> Быстрая выдача
              </button>
              <ThemeSwitch />
              <LanguageSwitch />
              <span className="actor-pill"><UserRound size={14} /> {actor}</span>
              <button className="btn ghost icon-text" type="button" onClick={logout} title={t("layout.logout")}>
                <LogOut size={15} />
              </button>
            </div>
          </div>

          <nav className="mtpsrv-nav-rail" aria-label={t("layout.primaryNav")}>
            {navSections.map((section) => {
              const tabs = visibleTabs(section, can);
              if (tabs.length === 0) return null;
              const Icon = section.icon;
              const isActive = section.id === activeId;
              return (
                <AppLink
                  key={section.id}
                  className={`mtpsrv-nav-pill ${isActive ? "active" : ""}`}
                  href={tabs[0].path}
                  navigate={navigate}
                >
                  <Icon size={15} />
                  <span>{t(section.labelKey)}</span>
                </AppLink>
              );
            })}
          </nav>
        </div>
      </header>

      <div className="mtpsrv-main-wrap">
        <div className="mtpsrv-page-banner">
          <div>
            {showParent && parentLabel && <div className="eyebrow">{parentLabel}</div>}
            <h1>{titleLabel}</h1>
          </div>
          {activeId && <SectionTabs sectionId={activeId} active={route.path} navigate={navigate} />}
        </div>

        <main className="mtpsrv-content">
          {children}
        </main>
      </div>

      <AppBackground className="app-background--workspace" />
      {paletteOpen && (
        <CommandPaletteModal
          onClose={() => setPaletteOpen(false)}
          navigate={navigate}
          onOpenQuickGrant={(tab) => setQuickGrantTab(tab)}
        />
      )}
      {quickGrantTab && (
        <QuickGrantModal
          initialTab={quickGrantTab}
          onClose={() => setQuickGrantTab(null)}
          navigate={navigate}
        />
      )}
    </div>
  );
}
