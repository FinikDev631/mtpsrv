import {
  Ban,
  BadgeCheck,
  CheckCircle2,
  Crown,
  Gift,
  Loader2,
  Search,
  Sparkles,
  Star,
  TrendingUp,
  X,
  Zap
} from "lucide-react";
import { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { api, errorMessage } from "../api";
import { navSections, visibleTabs } from "../nav";
import { useI18n } from "../i18n";
import { usePermissions } from "../permissions";
import type { Navigate } from "../routing";
import { Alert } from "./ui";

type QuickTab = "stars" | "premium" | "spamblock" | "rating";

export function QuickGrantModal({
  initialTab = "stars",
  onClose,
  navigate
}: {
  initialTab?: QuickTab;
  onClose: () => void;
  navigate: Navigate;
}) {
  const [tab, setTab] = useState<QuickTab>(initialTab);
  const [userID, setUserID] = useState("");
  const [stars, setStars] = useState("1000");
  const [months, setMonths] = useState("3");
  const [spamLevel, setSpamLevel] = useState(2);
  const [spamHours, setSpamHours] = useState(72);
  const [spamPermanent, setSpamPermanent] = useState(false);
  const [spamReason, setSpamReason] = useState("Нарушение правил (спам)");
  const [ratingDelta, setRatingDelta] = useState("500");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState("");

  async function submit() {
    const uid = Number(userID.trim());
    if (!Number.isFinite(uid) || uid <= 0) {
      setError("Введите корректный User ID (например 1780243200)");
      return;
    }
    setBusy(true);
    setError("");
    setDone("");
    try {
      if (tab === "stars") {
        const amt = Number(stars);
        if (!Number.isFinite(amt) || amt <= 0) throw new Error("Укажите количество звёзд > 0");
        await api.action("/api/actions/grant-stars", {
          user_id: uid,
          amount: amt,
          reason: "quick grant from mtpsrv panel",
          confirm: true
        });
        setDone(`Начислено +${amt} ⭐ пользователю #${uid}`);
      } else if (tab === "premium") {
        const m = Number(months);
        await api.action("/api/actions/grant-premium", {
          user_id: uid,
          months: m,
          reason: "quick premium grant from mtpsrv panel",
          confirm: true
        });
        setDone(m > 0 ? `Выдан Premium на ${m} мес. пользователю #${uid}` : `Premium снят с #${uid}`);
      } else if (tab === "spamblock") {
        await api.setSpamBlock({
          user_id: uid,
          active: true,
          level: spamLevel,
          permanent: spamPermanent,
          hours: spamHours,
          reason: spamReason.trim() || "Спам-блок"
        });
        setDone(spamPermanent ? `Выдан вечный спам-блок Ур.${spamLevel} пользователю #${uid}` : `Выдан спам-блок Ур.${spamLevel} на ${spamHours} ч. пользователю #${uid}`);
      } else if (tab === "rating") {
        const amt = Number(ratingDelta);
        if (!Number.isFinite(amt) || amt === 0) throw new Error("Укажите ненулевое изменение рейтинга");
        await api.action("/api/actions/adjust-account-rating", {
          user_id: String(uid),
          amount: String(amt),
          reason: "quick rating adjustment from mtpsrv panel",
          confirm: true
        });
        setDone(`Рейтинг #${uid} изменён на ${amt > 0 ? `+${amt}` : amt} ⭐`);
      }
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return createPortal(
    <div className="modal-backdrop" role="presentation" onClick={(e) => { if (e.target === e.currentTarget && !busy) onClose(); }}>
      <section className="modal mtpsrv-quick-modal" role="dialog" aria-modal="true" aria-label="Быстрая выдача">
        <div className="modal-head">
          <div>
            <div className="eyebrow">mtpsrv · Управление в 1 клик</div>
            <h2><Zap size={18} style={{ verticalAlign: "-3px", marginRight: 6 }} />Быстрая выдача</h2>
          </div>
          <button className="icon-btn" type="button" onClick={onClose}><X size={16} /></button>
        </div>

        <div className="mtpsrv-quick-tabs">
          <button type="button" className={tab === "stars" ? "active" : ""} onClick={() => { setTab("stars"); setDone(""); setError(""); }}>
            <Star size={14} /> Звёзды
          </button>
          <button type="button" className={tab === "premium" ? "active" : ""} onClick={() => { setTab("premium"); setDone(""); setError(""); }}>
            <Crown size={14} /> Premium
          </button>
          <button type="button" className={tab === "spamblock" ? "active" : ""} onClick={() => { setTab("spamblock"); setDone(""); setError(""); }}>
            <Ban size={14} /> Спам-блок
          </button>
          <button type="button" className={tab === "rating" ? "active" : ""} onClick={() => { setTab("rating"); setDone(""); setError(""); }}>
            <TrendingUp size={14} /> Рейтинг
          </button>
        </div>

        <div className="command-body">
          <label className="form-field">
            <span>User ID получателя</span>
            <input value={userID} onChange={(e) => setUserID(e.target.value)} placeholder="например 1780243200" autoFocus />
          </label>

          {tab === "stars" && (
            <>
              <div className="mtpsrv-chip-group">
                {["100", "500", "1000", "5000", "25000", "100000"].map((v) => (
                  <button key={v} type="button" className={`mtpsrv-chip ${stars === v ? "active" : ""}`} onClick={() => setStars(v)}>+{v} ⭐</button>
                ))}
              </div>
              <label className="form-field">
                <span>Количество звёзд</span>
                <input type="number" min="1" value={stars} onChange={(e) => setStars(e.target.value)} />
              </label>
            </>
          )}

          {tab === "premium" && (
            <div className="mtpsrv-chip-group">
              {[
                { m: "1", l: "1 мес." },
                { m: "3", l: "3 мес." },
                { m: "6", l: "6 мес." },
                { m: "12", l: "1 год" },
                { m: "0", l: "Снять" }
              ].map((item) => (
                <button key={item.m} type="button" className={`mtpsrv-chip ${months === item.m ? "active" : ""}`} onClick={() => setMonths(item.m)}>
                  <Sparkles size={13} /> {item.l}
                </button>
              ))}
            </div>
          )}

          {tab === "spamblock" && (
            <>
              <div className="mtpsrv-chip-group">
                {[
                  { lv: 1, l: "Уровень 1 (Мягкий)" },
                  { lv: 2, l: "Уровень 2 (Стандарт)" },
                  { lv: 3, l: "Уровень 3 (Строгий)" }
                ].map((opt) => (
                  <button
                    key={opt.lv}
                    type="button"
                    className={`mtpsrv-chip ${spamLevel === opt.lv ? "active" : ""}`}
                    onClick={() => setSpamLevel(opt.lv)}
                  >
                    {opt.l}
                  </button>
                ))}
              </div>
              <div className="mtpsrv-chip-group">
                {[
                  { l: "24 ч.", h: 24, p: false },
                  { l: "3 дня", h: 72, p: false },
                  { l: "7 дней", h: 168, p: false },
                  { l: "30 дней", h: 720, p: false },
                  { l: "Вечный", h: 0, p: true }
                ].map((opt) => (
                  <button
                    key={opt.l}
                    type="button"
                    className={`mtpsrv-chip ${spamPermanent === opt.p && (opt.p || spamHours === opt.h) ? "active" : ""}`}
                    onClick={() => { setSpamPermanent(opt.p); setSpamHours(opt.h); }}
                  >
                    {opt.l}
                  </button>
                ))}
              </div>
              <label className="form-field">
                <span>Причина (отобразится в @SpamBot)</span>
                <input value={spamReason} onChange={(e) => setSpamReason(e.target.value)} />
              </label>
            </>
          )}

          {tab === "rating" && (
            <>
              <div className="mtpsrv-chip-group">
                {["-500", "-100", "100", "500", "2000", "10000"].map((v) => (
                  <button key={v} type="button" className={`mtpsrv-chip ${ratingDelta === v ? "active" : ""}`} onClick={() => setRatingDelta(v)}>
                    {Number(v) > 0 ? `+${v}` : v}
                  </button>
                ))}
              </div>
              <label className="form-field">
                <span>Сдвиг рейтинга (отрицательное значение — понижение до -1, -2...)</span>
                <input type="number" value={ratingDelta} onChange={(e) => setRatingDelta(e.target.value)} />
              </label>
            </>
          )}

          {error && <Alert>{error}</Alert>}
          {done && <div className="mtpsrv-toast-good"><CheckCircle2 size={16} /> {done}</div>}
        </div>

        <div className="modal-actions" style={{ justifyContent: "space-between" }}>
          <div style={{ display: "flex", gap: 6 }}>
            <button className="btn ghost compact-btn" type="button" onClick={() => { onClose(); navigate("/bot-verification"); }}>
              <BadgeCheck size={14} /> Метки Major/Hold
            </button>
            <button className="btn ghost compact-btn" type="button" onClick={() => { onClose(); navigate("/gifts"); }}>
              <Gift size={14} /> Подарки
            </button>
          </div>
          <div style={{ display: "flex", gap: 8 }}>
            <button className="btn" type="button" onClick={onClose}>Закрыть</button>
            <button className={`btn ${tab === "spamblock" ? "danger" : "primary"} icon-text`} type="button" disabled={busy} onClick={() => void submit()}>
              {busy ? <Loader2 size={15} className="spin" /> : <Zap size={15} />} Применить
            </button>
          </div>
        </div>
      </section>
    </div>,
    document.body
  );
}

export function CommandPaletteModal({
  onClose,
  navigate,
  onOpenQuickGrant
}: {
  onClose: () => void;
  navigate: Navigate;
  onOpenQuickGrant: (tab: QuickTab) => void;
}) {
  const { t } = useI18n();
  const { can } = usePermissions();
  const [query, setQuery] = useState("");

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  const q = query.trim().toLowerCase();
  const quickActions = [
    { id: "qa-stars", label: "⚡ Быстро выдать Звёзды (Stars)", hint: "1 клик", run: () => { onClose(); onOpenQuickGrant("stars"); } },
    { id: "qa-prem", label: "👑 Быстро выдать Premium", hint: "1 клик", run: () => { onClose(); onOpenQuickGrant("premium"); } },
    { id: "qa-spam", label: "🚫 Выдать / снять Спам-блок (@SpamBot)", hint: "1 клик", run: () => { onClose(); onOpenQuickGrant("spamblock"); } },
    { id: "qa-rating", label: "📈 Изменить рейтинг аккаунта", hint: "1 клик", run: () => { onClose(); onOpenQuickGrant("rating"); } },
    { id: "qa-badges", label: "🛡️ Прозрачные метки Major / Hold", hint: "/bot-verification", run: () => { onClose(); navigate("/bot-verification"); } },
    { id: "qa-gifts", label: "🎁 Подарки & массовый импорт (Shift-выбор)", hint: "/gifts", run: () => { onClose(); navigate("/gifts"); } },
    { id: "qa-alerts", label: "🔔 Алерты и логи в Telegram (777000)", hint: "/server?section=alerts", run: () => { onClose(); navigate("/server?section=alerts"); } },
    { id: "qa-logs", label: "📜 Живые логи сервера mtpsrv", hint: "/server?section=logs", run: () => { onClose(); navigate("/server?section=logs"); } }
  ];

  const routeItems = navSections.flatMap((sec) =>
    visibleTabs(sec, can).map((tab) => ({
      id: tab.path,
      label: `${t(sec.labelKey)} → ${t(tab.labelKey)}`,
      hint: tab.path,
      run: () => { onClose(); navigate(tab.path); }
    }))
  );

  const allItems = [...quickActions, ...routeItems].filter(
    (item) => !q || item.label.toLowerCase().includes(q) || item.hint.toLowerCase().includes(q)
  );

  return createPortal(
    <div className="modal-backdrop" role="presentation" onClick={(e) => { if (e.target === e.currentTarget) onClose(); }}>
      <section className="modal mtpsrv-palette" role="dialog" aria-modal="true" aria-label="Быстрая навигация">
        <div className="mtpsrv-palette-input">
          <Search size={17} />
          <input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Поиск раздела или быстрого действия… (Esc для закрытия)"
            autoFocus
          />
          <kbd>ESC</kbd>
        </div>
        <div className="mtpsrv-palette-list">
          {allItems.slice(0, 14).map((item) => (
            <button key={item.id} type="button" className="mtpsrv-palette-row" onClick={item.run}>
              <span>{item.label}</span>
              <small className="mono">{item.hint}</small>
            </button>
          ))}
          {allItems.length === 0 && <div className="mtpsrv-palette-empty">Ничего не найдено</div>}
        </div>
      </section>
    </div>,
    document.body
  );
}
