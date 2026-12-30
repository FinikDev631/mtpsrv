import {
  Ban,
  BadgeCheck,
  Building2,
  ChevronDown,
  ChevronRight,
  ExternalLink,
  Loader2,
  Plus,
  Power,
  PowerOff,
  RefreshCw,
  Search,
  Stamp,
  Sticker,
  Trash2
} from "lucide-react";
import { useEffect, useState, type ReactNode } from "react";
import { api, APIError, errorMessage } from "../api";
import { ActionButton } from "../components/ActionButton";
import { BotPicker } from "../components/EntityPicker";
import { StaticLottie } from "../components/StaticLottie";
import { Alert, Badge, EmptyRow, Metric, PageFrame, QueryPanel, SectionHead } from "../components/ui";
import { useI18n } from "../i18n";
import { displayUsername, formatDate } from "../lib/format";
import {
  permissionBotVerificationManage,
  permissionVerificationReview,
  usePermissions
} from "../permissions";
import type { Navigate } from "../routing";
import type {
  BotRow,
  BotVerificationPeerType,
  BotVerifierRow,
  CustomVerificationRequestRow,
  CustomVerificationRequestStatus,
  CustomVerificationRow,
  VerificationIconRow
} from "../types";

const BUILTIN_TRANSPARENT_BADGES = [
  {
    key: "major",
    name: "Major",
    docID: "920000000000007721",
    autoBotID: "1250000031",
    subtitle: "Адаптивная прозрачная метка · корона Major",
    company: "Major",
    defaultDesc: "Верифицировано организацией «Major».",
    color: "#2b87f7",
    shape: "crown" as const
  },
  {
    key: "hold",
    name: "Hold",
    docID: "920000000000007722",
    autoBotID: "1250000032",
    subtitle: "Адаптивная прозрачная метка · звезда Hold",
    company: "Hold",
    defaultDesc: "Верифицировано организацией «Hold».",
    color: "#2b87f7",
    shape: "diamond" as const
  }
];

function TransparentBadgePreview({ color, shape }: { color: string; shape: "crown" | "diamond" }) {
  const rosette512 = "M 470 218 C 470 218 444 192 444 192 C 438 186 434 176 434 168 L 434 133 C 434 117 439 103 424 88 C 409 73 395 78 379 78 L 344 78 C 336 78 326 74 320 68 L 294 42 C 283 31 277 18 256 18 C 235 18 229 31 218 42 L 192 68 C 186 74 176 78 168 78 L 133 78 C 117 78 103 73 88 88 C 73 103 78 117 78 133 L 78 168 C 78 176 74 186 68 192 L 42 218 C 31 229 18 235 18 256 C 18 277 31 283 42 294 L 68 320 C 74 326 78 336 78 344 L 78 379 C 78 395 73 409 88 424 C 103 439 117 434 133 434 L 168 434 C 176 434 186 438 192 444 L 218 470 C 229 481 235 494 256 494 C 277 494 283 481 294 470 L 320 444 C 326 438 336 434 344 434 L 379 434 C 395 434 409 439 424 424 C 439 409 434 395 434 379 L 434 344 C 434 336 438 326 444 320 L 470 294 C 481 283 494 277 494 256 C 494 235 481 229 470 218 Z";
  const crown512 = " M 256.0 161.6 C 245.8 161.6 241.5 170.2 241.5 170.2 L 219.8 216.6 C 219.8 216.6 217.4 219.3 213.9 219.4 C 210.7 219.4 208.5 217.4 208.5 217.4 L 178.3 192.6 C 178.3 192.6 167.1 185.2 157.7 191.1 C 146.6 198.3 151.0 209.7 151.0 209.7 L 166.7 306.9 C 166.7 306.9 169.1 320.8 176.3 328.6 C 189.1 342.2 202.2 342.9 202.2 342.9 L 309.8 342.9 C 309.8 342.9 322.9 342.2 335.7 328.6 C 342.9 320.8 345.3 306.9 345.3 306.9 L 361.0 209.7 C 361.0 209.7 365.4 198.3 354.3 191.1 C 344.9 185.2 333.7 192.6 333.7 192.6 L 303.5 217.4 C 303.5 217.4 301.3 219.4 298.1 219.4 C 294.6 219.3 292.2 216.6 292.2 216.6 L 270.5 170.2 C 270.5 170.2 266.2 161.6 256.0 161.6 Z";
  const hold512 = " M 366 266 C 366 266 332 276 332 276 C 306 283 283 306 276 332 L 266 366 C 264 376 248 376 246 366 L 236 332 C 229 306 206 283 180 276 L 146 266 C 136 264 136 248 146 246 L 180 236 C 206 229 229 206 236 180 L 246 146 C 248 136 264 136 266 146 L 276 180 C 283 206 306 229 332 236 L 366 246 C 376 248 376 264 366 266 Z";
  return (
    <svg width="26" height="26" viewBox="0 0 512 512" fill="none" aria-hidden="true">
      <path fill={color} fillRule="evenodd" clipRule="evenodd" d={rosette512 + (shape === "crown" ? crown512 : hold512)} />
    </svg>
  );
}

type Tab = "requests" | "verifiers" | "icons" | "marks";
type StatusFilter = "all" | CustomVerificationRequestStatus;
type PeerTypeFilter = "all" | BotVerificationPeerType;

const statuses: CustomVerificationRequestStatus[] = ["pending", "approved", "rejected", "revoked"];
const peerTypes: BotVerificationPeerType[] = ["user", "channel"];

// The section owns four different objects — applications, verifiers, the icon
// catalogue and the granted marks — and mixing them into one table would hide which
// row an action addresses. They are separate tabs over one shared verifier/icon
// load: the roster feeds three of the four filters, so it is fetched once here
// rather than per tab.
export function BotVerificationPage({ navigate }: { navigate: Navigate }) {
  const { t } = useI18n();
  const { can } = usePermissions();
  const canManage = can(permissionBotVerificationManage);
  const canSeeOfficial = can(permissionVerificationReview);
  const [tab, setTab] = useState<Tab>("requests");
  const [verifiers, setVerifiers] = useState<BotVerifierRow[]>([]);
  const [icons, setIcons] = useState<VerificationIconRow[]>([]);
  const [error, setError] = useState("");
  const [rosterDenied, setRosterDenied] = useState(false);

  async function loadRoster() {
    setError("");
    setRosterDenied(false);
    try {
      const [verifierResult, iconResult] = await Promise.all([
        api.botVerifiers(new URLSearchParams({ limit: "200" })),
        api.verificationIcons(new URLSearchParams({ limit: "200" }))
      ]);
      setVerifiers(verifierResult.rows ?? []);
      setIcons(iconResult.rows ?? []);
    } catch (err) {
      // A 403 here is not a fault to alarm about: it means the session may review
      // applications but not see the roster. Saying so beats an empty table that
      // reads as "no verifiers configured".
      if (err instanceof APIError && err.status === 403) {
        setVerifiers([]);
        setIcons([]);
        setRosterDenied(true);
        return;
      }
      setError(errorMessage(err));
    }
  }

  useEffect(() => {
    void loadRoster();
  }, []);

  const tabs: Array<{ key: Tab; label: string; icon: ReactNode }> = [
    { key: "requests", label: t("botverification.tabRequests"), icon: <Stamp size={15} /> },
    { key: "verifiers", label: t("botverification.tabVerifiers"), icon: <Building2 size={15} /> },
    { key: "icons", label: t("botverification.tabIcons"), icon: <Sticker size={15} /> },
    { key: "marks", label: t("botverification.tabMarks"), icon: <BadgeCheck size={15} /> }
  ];

  return (
    <PageFrame
      title={t("botverification.pageTitle")}
      eyebrow={t("botverification.eyebrow")}
      actions={
        canSeeOfficial ? (
          <button className="btn icon-text" type="button" onClick={() => navigate("/verification")}>
            <ExternalLink size={15} /> {t("botverification.openOfficial")}
          </button>
        ) : undefined
      }
    >
      {error && <Alert>{error}</Alert>}
      {rosterDenied && <Alert>{t("botverification.rosterDenied")}</Alert>}
      {canManage && <QuickTransparentBadgesCard verifiers={verifiers} onChanged={loadRoster} />}
      {/* The one thing an operator has to understand before touching anything here:
          this is a verifier company's own icon, not the platform checkmark. */}
      <section className="section-block">
        <SectionHead title={t("botverification.explainTitle")} text={t("botverification.explainText")} />
        <p className="bot-create-note">{t("botverification.explainIcon")}</p>
        <p className="bot-create-note">{t("botverification.explainOfficial")}</p>
        {!canManage && <p className="bot-create-note">{t("botverification.manageMissing")}</p>}
      </section>

      <div className="toolbar" role="group" aria-label={t("botverification.pageTitle")}>
        {tabs.map((item) => (
          <button
            key={item.key}
            className={`btn icon-text ${tab === item.key ? "primary" : ""}`}
            type="button"
            aria-pressed={tab === item.key}
            onClick={() => setTab(item.key)}
          >
            {item.icon} {item.label}
          </button>
        ))}
      </div>

      {tab === "requests" && <RequestsBlock navigate={navigate} verifiers={verifiers} />}
      {tab === "verifiers" && (
        <VerifiersBlock
          verifiers={verifiers}
          icons={icons}
          canManage={canManage}
          onChanged={loadRoster}
          navigate={navigate}
        />
      )}
      {tab === "icons" && (
        <IconsBlock icons={icons} verifiers={verifiers} canManage={canManage} onChanged={loadRoster} />
      )}
      {tab === "marks" && <MarksBlock verifiers={verifiers} canManage={canManage} navigate={navigate} />}
    </PageFrame>
  );
}

// ---------------------------------------------------------------------------
// Quick 1-click Major / Hold transparent badges panel (mtpsrv)
// ---------------------------------------------------------------------------

function QuickTransparentBadgesCard({
  verifiers,
  onChanged
}: {
  verifiers: BotVerifierRow[];
  onChanged: () => Promise<void>;
}) {
  const [selectedKey, setSelectedKey] = useState(BUILTIN_TRANSPARENT_BADGES[0].key);
  const [peerType, setPeerType] = useState<BotVerificationPeerType>("user");
  const [peerID, setPeerID] = useState("");
  const [description, setDescription] = useState(BUILTIN_TRANSPARENT_BADGES[0].defaultDesc);
  const [busy, setBusy] = useState(false);
  const [statusMsg, setStatusMsg] = useState("");
  const [errMsg, setErrMsg] = useState("");

  // Custom badge uploader (.svg / .tgs)
  const [uploadOpen, setUploadOpen] = useState(false);
  const [upName, setUpName] = useState("");
  const [upCompany, setUpCompany] = useState("");
  const [upDesc, setUpDesc] = useState("");
  const [upAdaptive, setUpAdaptive] = useState(true);
  const [upFileName, setUpFileName] = useState("");
  const [upFileBase64, setUpFileBase64] = useState("");
  const [upSvgPreview, setUpSvgPreview] = useState("");
  const [upBusy, setUpBusy] = useState(false);

  const customBadges = verifiers
    .filter((v) => v.Enabled && !BUILTIN_TRANSPARENT_BADGES.some((b) => b.autoBotID === v.BotID))
    .map((v) => ({
      key: `custom_${v.BotID}`,
      name: v.CompanyName || `Метка #${v.BotID}`,
      docID: v.IconDocumentID,
      autoBotID: v.BotID,
      subtitle: "Своя загруженная метка · авто-верификатор",
      company: v.CompanyName || "Custom",
      defaultDesc: v.DefaultDescription || `Верифицировано организацией «${v.CompanyName || "Custom"}».`,
      color: "#d0bcff",
      shape: "custom" as const
    }));

  const allBadges = [...BUILTIN_TRANSPARENT_BADGES, ...customBadges];
  const activeBadge = allBadges.find((b) => b.key === selectedKey) ?? allBadges[0];
  // Automatically resolve the verifier bot for the chosen badge (no manual dropdown needed).
  const autoVerifier = verifiers.find((v) => v.IconDocumentID === activeBadge.docID && v.Enabled)
    ?? verifiers.find((v) => v.BotID === activeBadge.autoBotID);
  const resolvedVerifierBotID = autoVerifier?.BotID || activeBadge.autoBotID;

  function selectBadge(key: string) {
    const found = allBadges.find((b) => b.key === key);
    if (!found) return;
    setSelectedKey(found.key);
    setDescription(found.defaultDesc);
    setErrMsg("");
  }

  function handleBadgeFile(file: File | null) {
    if (!file) return;
    setUpFileName(file.name);
    if (!upName.trim()) {
      setUpName(file.name.replace(/\.(svg|tgs)$/i, ""));
    }
    const reader = new FileReader();
    reader.onload = () => {
      const res = typeof reader.result === "string" ? reader.result : "";
      setUpFileBase64(res);
      if (file.name.toLowerCase().endsWith(".svg")) {
        file.text().then((txt) => setUpSvgPreview(txt)).catch(() => setUpSvgPreview(""));
      } else {
        setUpSvgPreview("");
      }
    };
    reader.readAsDataURL(file);
  }

  async function uploadCustomBadge() {
    if (!upName.trim()) {
      setErrMsg("Укажите название новой метки");
      return;
    }
    if (!upFileBase64) {
      setErrMsg("Выберите файл .svg или .tgs");
      return;
    }
    setUpBusy(true);
    setErrMsg("");
    setStatusMsg("");
    try {
      const res = await api.uploadVerificationBadge({
        name: upName.trim(),
        company_name: upCompany.trim() || upName.trim(),
        default_description: upDesc.trim() || `Верифицировано организацией «${upCompany.trim() || upName.trim()}».`,
        text_color: upAdaptive,
        file_name: upFileName || `${upName.trim()}.svg`,
        file_base64: upFileBase64
      });
      await onChanged();
      setSelectedKey(`custom_${res.bot_id}`);
      setDescription(res.default_description);
      setStatusMsg(`Загружена метка «${res.name}» и создан авто-верификатор — можно сразу выдавать!`);
      setUploadOpen(false);
      setUpName("");
      setUpCompany("");
      setUpDesc("");
      setUpFileName("");
      setUpFileBase64("");
      setUpSvgPreview("");
    } catch (err) {
      setErrMsg(errorMessage(err));
    } finally {
      setUpBusy(false);
    }
  }

  async function deleteCustomBadge(botID: string, name: string) {
    setBusy(true);
    setErrMsg("");
    setStatusMsg("");
    try {
      await api.deleteVerificationBadge(botID);
      setStatusMsg(`Метка «${name}» удалена.`);
      if (selectedKey === `custom_${botID}`) {
        setSelectedKey(BUILTIN_TRANSPARENT_BADGES[0].key);
        setDescription(BUILTIN_TRANSPARENT_BADGES[0].defaultDesc);
      }
      onChanged();
    } catch (err) {
      setErrMsg(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function grantMark() {
    if (!peerID.trim()) {
      setErrMsg("Укажите ID пользователя или канала");
      return;
    }
    setBusy(true);
    setErrMsg("");
    setStatusMsg("");
    try {
      await api.grantCustomVerification({
        command_id: `mtpsrv-grant-${resolvedVerifierBotID}-${peerType}-${peerID.trim()}-${Date.now()}`,
        reason: `Grant ${activeBadge.name} transparent mark from admin UI`,
        confirm: true,
        verifier_bot_id: resolvedVerifierBotID,
        peer_type: peerType,
        peer_id: peerID.trim(),
        description: description.trim() || activeBadge.defaultDesc
      });
      setStatusMsg(`Метка «${activeBadge.name}» выдана: ${peerType} #${peerID.trim()} (верификатор выбран автоматически)`);
      setPeerID("");
      await onChanged();
    } catch (err) {
      setErrMsg(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="mtpsrv-quick-card">
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "flex-start", gap: 12, flexWrap: "wrap" }}>
        <div>
          <strong>Прозрачные метки Major / Hold и свои значки (1 клик)</strong>
          <div className="entity-subtitle">
            Бот-верификатор выбирается автоматически — выберите метку, укажите ID цели и нажмите «Выдать». Можно загружать свои .png (фон удаляется автоматически), .svg и .tgs прямо отсюда.
          </div>
        </div>
        <button className="btn icon-text" type="button" onClick={() => setUploadOpen((v) => !v)}>
          <Plus size={15} /> {uploadOpen ? "Скрыть загрузчик" : "Загрузить свою метку (.png / .svg / .tgs)"}
        </button>
      </div>

      {uploadOpen && (
        <div style={{ padding: 14, borderRadius: 16, background: "rgba(208, 188, 255, 0.06)", border: "1px solid rgba(208, 188, 255, 0.22)", display: "grid", gap: 10 }}>
          <div style={{ display: "flex", gap: 10, flexWrap: "wrap", alignItems: "center" }}>
            <label className="field-inline" style={{ flex: "1 1 200px" }}>
              <span>Файл (.png авто-фон, .svg или .tgs)</span>
              <input
                type="file"
                accept=".png,.svg,.tgs,image/png,image/svg+xml"
                disabled={upBusy}
                onChange={(e) => handleBadgeFile(e.target.files?.[0] ?? null)}
              />
            </label>
            <label className="field-inline" style={{ flex: "1 1 160px" }}>
              <span>Название метки</span>
              <input value={upName} onChange={(e) => setUpName(e.target.value)} placeholder="например VIP" disabled={upBusy} />
            </label>
            <label className="field-inline" style={{ flex: "1 1 160px" }}>
              <span>Организация</span>
              <input value={upCompany} onChange={(e) => setUpCompany(e.target.value)} placeholder="например MyProject" disabled={upBusy} />
            </label>
            <label className="field-inline" style={{ flex: "2 1 240px" }}>
              <span>Подпись в профиле</span>
              <input value={upDesc} onChange={(e) => setUpDesc(e.target.value)} placeholder="Верифицировано организацией «...»." disabled={upBusy} />
            </label>
          </div>
          <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 12, flexWrap: "wrap" }}>
            <label style={{ display: "inline-flex", alignItems: "center", gap: 8, fontSize: 13, cursor: "pointer" }}>
              <input type="checkbox" checked={upAdaptive} onChange={(e) => setUpAdaptive(e.target.checked)} disabled={upBusy} />
              <span>Адаптивная (<code>text_color: true</code>) — синяя в чатах, прозрачная под NFT-профиль</span>
            </label>
            <div style={{ display: "inline-flex", alignItems: "center", gap: 10 }}>
              {upSvgPreview ? (
                <span
                  title="Превью SVG"
                  style={{ width: 30, height: 30, display: "inline-flex", alignItems: "center", justifyContent: "center", background: "#1e222e", borderRadius: 8, padding: 3 }}
                  dangerouslySetInnerHTML={{ __html: upSvgPreview }}
                />
              ) : upFileBase64.startsWith("data:image/png") ? (
                <img
                  src={upFileBase64}
                  alt="Превью PNG"
                  title="Превью PNG (фон будет удалён автоматически)"
                  style={{ width: 32, height: 32, objectFit: "contain", background: "#1e222e", borderRadius: 8, padding: 3 }}
                />
              ) : null}
              <button className="btn primary icon-text" type="button" onClick={() => void uploadCustomBadge()} disabled={upBusy}>
                {upBusy ? <Loader2 size={15} className="spin" /> : <Plus size={15} />} Создать метку и авто-бота
              </button>
            </div>
          </div>
        </div>
      )}

      <div className="mtpsrv-badge-grid">
        {allBadges.map((badge) => (
          <div
            key={badge.key}
            role="button"
            tabIndex={0}
            className={`mtpsrv-badge-pill ${selectedKey === badge.key ? "active" : ""}`}
            style={{ position: "relative", cursor: "pointer" }}
            onClick={() => selectBadge(badge.key)}
            onKeyDown={(e) => {
              if (e.key === "Enter" || e.key === " ") {
                e.preventDefault();
                selectBadge(badge.key);
              }
            }}
          >
            <span className="mtpsrv-badge-icon">
              {badge.shape === "custom" ? (
                <StaticLottie
                  className="emoji-anim"
                  cacheKey={badge.docID}
                  loader={() => api.emojiAnimation(badge.docID)}
                />
              ) : (
                <TransparentBadgePreview color={badge.color} shape={badge.shape} />
              )}
            </span>
            <span style={{ flex: 1, minWidth: 0 }}>
              <strong style={{ display: "block" }}>{badge.name}</strong>
              <small className="entity-subtitle" style={{ display: "block" }}>{badge.subtitle}</small>
            </span>
            {badge.shape === "custom" && (
              <button
                type="button"
                className="icon-btn"
                title={`Удалить метку «${badge.name}»`}
                aria-label={`Удалить метку «${badge.name}»`}
                disabled={busy}
                onClick={(e) => {
                  e.stopPropagation();
                  void deleteCustomBadge(badge.autoBotID, badge.name);
                }}
                style={{
                  color: "#f2b8b5",
                  background: "rgba(140, 29, 24, 0.35)",
                  border: "1px solid rgba(242, 184, 181, 0.25)",
                  borderRadius: 10,
                  width: 30,
                  height: 30,
                  display: "inline-flex",
                  alignItems: "center",
                  justifyContent: "center",
                  flexShrink: 0
                }}
              >
                <Trash2 size={14} />
              </button>
            )}
          </div>
        ))}
      </div>

      <div className="toolbar" style={{ flexWrap: "wrap", gap: 10 }}>
        <label className="field-inline">
          <span>Тип</span>
          <select value={peerType} onChange={(e) => setPeerType(e.target.value as BotVerificationPeerType)} disabled={busy}>
            <option value="user">Пользователь</option>
            <option value="channel">Канал / Группа</option>
          </select>
        </label>
        <label className="field-inline">
          <span>ID цели</span>
          <input
            value={peerID}
            onChange={(e) => setPeerID(e.target.value)}
            placeholder="например 1780243200"
            disabled={busy}
          />
        </label>
        <label className="field-inline" style={{ flex: "1 1 240px" }}>
          <span>Подпись в профиле</span>
          <input
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            placeholder="Описание в профиле"
            disabled={busy}
          />
        </label>
        <button className="btn primary icon-text" type="button" onClick={() => void grantMark()} disabled={busy}>
          {busy ? <Loader2 size={15} className="spin" /> : <BadgeCheck size={15} />} Выдать «{activeBadge.name}»
        </button>
      </div>

      {statusMsg && (
        <div className="mtpsrv-toast-good">{statusMsg}</div>
      )}
      {errMsg && <Alert>{errMsg}</Alert>}
    </section>
  );
}

// ---------------------------------------------------------------------------
// Applications
// ---------------------------------------------------------------------------

function RequestsBlock({ navigate, verifiers }: { navigate: Navigate; verifiers: BotVerifierRow[] }) {
  const { t } = useI18n();
  const [status, setStatus] = useState<StatusFilter>("pending");
  const [verifierBotID, setVerifierBotID] = useState("");
  const [peerType, setPeerType] = useState<PeerTypeFilter>("all");
  const [q, setQ] = useState("");
  const [limit, setLimit] = useState("50");
  const [rows, setRows] = useState<CustomVerificationRequestRow[]>([]);
  const [counts, setCounts] = useState<Record<string, string>>({});
  const [hasMore, setHasMore] = useState(false);
  const [cursor, setCursor] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  // One free-text field: the backend matches the application id, the peer id and a
  // username (applicant or peer), so "@durov", "42" and a peer id all work without a
  // mode switch.
  async function load(next = false) {
    setBusy(true);
    setError("");
    const params = new URLSearchParams({ limit });
    if (status !== "all") params.set("status", status);
    if (verifierBotID) params.set("verifier_bot_id", verifierBotID);
    if (peerType !== "all") params.set("peer_type", peerType);
    if (q.trim()) params.set("q", q.trim().replace(/^@/, ""));
    if (next && cursor) params.set("before_id", cursor);
    try {
      const result = await api.customVerificationRequests(params);
      const page = result.rows ?? [];
      setRows((current) => (next ? [...current, ...page] : page));
      setCursor(result.next_before_id ?? "");
      setHasMore(Boolean(result.has_more));
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  // The counts describe the whole queue, not the current page, so they are fetched
  // separately from the keyset listing.
  async function loadCounts() {
    try {
      const result = await api.botVerificationCounts();
      setCounts(result.counts ?? {});
    } catch (err) {
      setError(errorMessage(err));
    }
  }

  useEffect(() => {
    void load(false);
    void loadCounts();
  }, []);

  function refresh() {
    void load(false);
    void loadCounts();
  }

  return (
    <>
      <section className="section-block">
        <SectionHead
          title={t("botverification.queueTitle")}
          text={t("botverification.queueHint")}
          action={
            <button className="btn icon-text" type="button" onClick={refresh} disabled={busy}>
              <RefreshCw size={15} className={busy ? "spin" : ""} /> {t("common.refresh")}
            </button>
          }
        />
        {error && <Alert>{error}</Alert>}
        <div className="metric-row">
          {statuses.map((item) => (
            <Metric
              key={item}
              label={t(`botverification.status.${item}`)}
              value={counts[item] ?? "0"}
              mono
              tone={countTone(item, counts[item] ?? "0")}
            />
          ))}
        </div>
      </section>

      <QueryPanel>
        <form className="toolbar" onSubmit={(event) => { event.preventDefault(); void load(false); }}>
          <label className="searchbox">
            <Search size={15} />
            <input value={q} onChange={(event) => setQ(event.target.value)} placeholder={t("botverification.searchPlaceholder")} />
          </label>
          <label className="field-inline">
            <span>{t("common.status")}</span>
            <select value={status} onChange={(event) => setStatus(event.target.value as StatusFilter)}>
              <option value="all">{t("botverification.statusAll")}</option>
              {statuses.map((item) => (
                <option key={item} value={item}>{t(`botverification.status.${item}`)}</option>
              ))}
            </select>
          </label>
          <label className="field-inline">
            <span>{t("botverification.verifier")}</span>
            <VerifierOptions value={verifierBotID} verifiers={verifiers} onChange={setVerifierBotID} />
          </label>
          <label className="field-inline">
            <span>{t("botverification.peerType")}</span>
            <select value={peerType} onChange={(event) => setPeerType(event.target.value as PeerTypeFilter)}>
              <option value="all">{t("botverification.peerTypeAll")}</option>
              {peerTypes.map((item) => (
                <option key={item} value={item}>{t(`botverification.peer.${item}`)}</option>
              ))}
            </select>
          </label>
          <label className="field-inline">
            <span>{t("common.limit")}</span>
            <input className="small-input" value={limit} onChange={(event) => setLimit(event.target.value)} type="number" min="1" max="200" />
          </label>
          <button className="btn primary icon-text" type="submit" disabled={busy}>
            {busy ? <Loader2 size={15} className="spin" /> : <Search size={15} />} {t("common.search")}
          </button>
        </form>
      </QueryPanel>

      <div className="table-wrap">
        <table className="data-table">
          <thead>
            <tr>
              <th>{t("common.id")}</th>
              <th>{t("botverification.verifier")}</th>
              <th>{t("botverification.target")}</th>
              <th>{t("botverification.applicant")}</th>
              <th>{t("botverification.reason")}</th>
              <th>{t("common.status")}</th>
              <th>{t("botverification.createdAt")}</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <tr key={row.ID}>
                <td className="mono">
                  <button className="row-link" type="button" onClick={() => navigate(`/bot-verification/${row.ID}`)}>
                    #{row.ID}
                  </button>
                </td>
                <td>
                  <strong>{displayUsername(row.VerifierBotUsername) || row.VerifierBotID}</strong>
                  <div className="entity-subtitle mono">{row.VerifierBotID}</div>
                </td>
                <td>
                  <strong>{peerLabel(row)}</strong>
                  <div className="entity-subtitle mono">
                    {t(`botverification.peer.${row.PeerType}`)} · {row.PeerID}
                  </div>
                </td>
                <td>
                  {displayUsername(row.ApplicantUsername) || "-"}
                  <div className="entity-subtitle mono">{row.ApplicantUserID}</div>
                </td>
                <td className="truncate">{row.Reason || "-"}</td>
                <td><RequestStatusBadge status={row.Status} /></td>
                <td>{formatDate(row.CreatedAt) || "-"}</td>
                <td>
                  <button className="row-link" type="button" onClick={() => navigate(`/bot-verification/${row.ID}`)}>
                    <Stamp size={14} /> {t("common.detail")} <ChevronRight size={14} />
                  </button>
                </td>
              </tr>
            ))}
            {rows.length === 0 && <EmptyRow colSpan={8} />}
          </tbody>
        </table>
      </div>
      {hasMore && (
        <div className="toolbar">
          <button className="btn icon-text" type="button" onClick={() => load(true)} disabled={busy}>
            {busy ? <Loader2 size={15} className="spin" /> : <ChevronDown size={15} />} {t("common.loadMore")}
          </button>
        </div>
      )}
    </>
  );
}

// ---------------------------------------------------------------------------
// Verifiers
// ---------------------------------------------------------------------------

function VerifiersBlock({
  verifiers,
  icons,
  canManage,
  onChanged,
  navigate
}: {
  verifiers: BotVerifierRow[];
  icons: VerificationIconRow[];
  canManage: boolean;
  onChanged: () => void;
  navigate: Navigate;
}) {
  const { t } = useI18n();
  const [bot, setBot] = useState<BotRow | null>(null);
  // editing carries the bot id of the row being updated: the grant endpoint is an
  // upsert, and version is the optimistic lock of the row it overwrites. A fresh
  // grant sends "0", which is what "there is no row yet" means.
  const [editing, setEditing] = useState<BotVerifierRow | null>(null);
  const [iconDocumentID, setIconDocumentID] = useState("");
  const [company, setCompany] = useState("");
  const [defaultDescription, setDefaultDescription] = useState("");
  const [canModify, setCanModify] = useState(false);
  const activeIcons = icons.filter((icon) => icon.Active);
  // A verifier can hold an icon the operator has since retired. Editing that row must
  // not silently swap the icon just because the select has no matching option, so the
  // current document is kept in the list and labelled instead.
  const iconOptions: Array<{ value: string; label: string }> = activeIcons.map((icon) => ({
    value: icon.DocumentID,
    label: `${icon.Name} · ${icon.DocumentID}`
  }));
  if (iconDocumentID && !iconOptions.some((option) => option.value === iconDocumentID)) {
    const retired = icons.find((icon) => icon.DocumentID === iconDocumentID);
    iconOptions.unshift({
      value: iconDocumentID,
      label: `${retired?.Name ?? iconDocumentID} · ${iconDocumentID} (${t("botverification.iconInactive")})`
    });
  }

  function startEdit(row: BotVerifierRow) {
    setEditing(row);
    setBot(null);
    setIconDocumentID(row.IconDocumentID);
    setCompany(row.CompanyName);
    setDefaultDescription(row.DefaultDescription);
    setCanModify(row.CanModifyCustomDescription);
  }

  function resetForm() {
    setEditing(null);
    setBot(null);
    setIconDocumentID("");
    setCompany("");
    setDefaultDescription("");
    setCanModify(false);
  }

  // int64 fields go out as decimal strings (the backend tags them `,string`), which
  // is also the shape they arrived in, so nothing is re-parsed on the way back.
  function grantPayload(): Record<string, unknown> {
    const botID = editing ? editing.BotID : bot ? String(bot.ID) : "0";
    return {
      bot_id: botID,
      icon_document_id: iconDocumentID || "0",
      company_name: company.trim(),
      default_description: defaultDescription.trim(),
      can_modify_custom_description: canModify,
      version: editing ? editing.Version : "0"
    };
  }

  return (
    <>
      {canManage && (
        <section className="section-block">
          <SectionHead
            title={editing ? t("botverification.updateTitle") : t("botverification.grantTitle")}
            text={t("botverification.grantHint")}
            action={
              editing ? (
                <button className="btn icon-text" type="button" onClick={resetForm}>
                  {t("botverification.cancelEdit")}
                </button>
              ) : undefined
            }
          />
          {editing ? (
            <p className="bot-create-note">
              {t("botverification.editing", {
                bot: displayUsername(editing.BotUsername) || editing.BotID,
                version: editing.Version
              })}
            </p>
          ) : (
            <BotPicker label={t("botverification.grantBot")} value={bot} onChange={setBot} />
          )}
          <div className="bot-create-fields">
            <label className="duration-field">
              <span>{t("botverification.grantIcon")}</span>
              <select value={iconDocumentID} onChange={(event) => setIconDocumentID(event.target.value)}>
                <option value="">{t("botverification.grantIconPick")}</option>
                {iconOptions.map((option) => (
                  <option key={option.value} value={option.value}>{option.label}</option>
                ))}
              </select>
            </label>
            <label className="duration-field">
              <span>{t("botverification.company")}</span>
              <input
                value={company}
                onChange={(event) => setCompany(event.target.value)}
                placeholder={t("botverification.companyPlaceholder")}
              />
            </label>
            <label className="duration-field">
              <span>{t("botverification.defaultDescription")}</span>
              <input
                value={defaultDescription}
                onChange={(event) => setDefaultDescription(event.target.value)}
                placeholder={t("botverification.defaultDescriptionPlaceholder")}
              />
            </label>
          </div>
          <label className="checkline">
            <input type="checkbox" checked={canModify} onChange={(event) => setCanModify(event.target.checked)} />
            {t("botverification.canModify")}
          </label>
          <p className="bot-create-note">{t("botverification.canModifyHint")}</p>
          {activeIcons.length === 0 && <Alert>{t("botverification.noActiveIcons")}</Alert>}
          <div className="bot-create-actions">
            <span className="bot-create-note">{t("botverification.grantNote")}</span>
            <ActionButton
              label={editing ? t("botverification.update") : t("botverification.grant")}
              icon={<Plus size={15} />}
              tone="neutral"
              path="/api/actions/grant-bot-verifier"
              payload={grantPayload}
              onDone={() => {
                resetForm();
                onChanged();
              }}
            />
          </div>
        </section>
      )}

      <section className="section-block">
        <SectionHead
          title={t("botverification.verifiersTitle")}
          text={t("botverification.verifiersHint")}
          action={
            <button className="btn icon-text" type="button" onClick={onChanged}>
              <RefreshCw size={15} /> {t("common.refresh")}
            </button>
          }
        />
        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>{t("botverification.bot")}</th>
                <th>{t("botverification.company")}</th>
                <th>{t("botverification.icon")}</th>
                <th>{t("botverification.canModifyShort")}</th>
                <th>{t("common.status")}</th>
                <th>{t("botverification.markCount")}</th>
                <th>{t("botverification.grantedBy")}</th>
                <th>{t("common.updatedAt")}</th>
                {canManage && <th></th>}
              </tr>
            </thead>
            <tbody>
              {verifiers.map((row) => (
                <tr key={row.BotID}>
                  <td>
                    <button className="row-link" type="button" onClick={() => navigate(`/bots/${row.BotID}`)}>
                      <strong>{displayUsername(row.BotUsername) || row.BotName || row.BotID}</strong>
                    </button>
                    <div className="entity-subtitle mono">{row.BotID}</div>
                  </td>
                  <td>
                    <strong>{row.CompanyName || "-"}</strong>
                    <div className="entity-subtitle truncate">{row.DefaultDescription || t("botverification.notProvided")}</div>
                  </td>
                  <td>
                    {row.IconName || "-"}
                    <div className="entity-subtitle mono">{row.IconDocumentID}</div>
                  </td>
                  <td>{row.CanModifyCustomDescription ? t("common.yes") : t("common.no")}</td>
                  <td>
                    {row.Enabled
                      ? <Badge tone="good">{t("botverification.enabled")}</Badge>
                      : <Badge tone="warn">{t("botverification.disabled")}</Badge>}
                  </td>
                  <td className="mono">{String(row.MarkCount ?? "0")}</td>
                  <td>
                    {row.GrantedBy || "-"}
                    <div className="entity-subtitle truncate">{row.GrantReason || "-"}</div>
                  </td>
                  <td>{formatDate(row.UpdatedAt) || "-"}</td>
                  {canManage && (
                    <td>
                      <div className="row-actions">
                        <button className="btn compact-btn" type="button" onClick={() => startEdit(row)}>
                          {t("botverification.edit")}
                        </button>
                        <ActionButton
                          label={row.Enabled ? t("botverification.disable") : t("botverification.enable")}
                          icon={row.Enabled ? <PowerOff size={14} /> : <Power size={14} />}
                          tone={row.Enabled ? "warn" : "neutral"}
                          compact
                          path="/api/actions/set-bot-verifier-enabled"
                          payload={() => ({ bot_id: row.BotID, enabled: !row.Enabled })}
                          onDone={onChanged}
                        />
                        <ActionButton
                          label={t("botverification.revokeVerifier")}
                          icon={<Trash2 size={14} />}
                          tone="danger"
                          compact
                          path="/api/actions/revoke-bot-verifier"
                          payload={() => ({ bot_id: row.BotID })}
                          onDone={onChanged}
                        />
                      </div>
                    </td>
                  )}
                </tr>
              ))}
              {verifiers.length === 0 && <EmptyRow colSpan={canManage ? 9 : 8} />}
            </tbody>
          </table>
        </div>
        <p className="bot-create-note">{t("botverification.disableHint")}</p>
        <p className="bot-create-note">{t("botverification.revokeVerifierHint")}</p>
      </section>
    </>
  );
}

// ---------------------------------------------------------------------------
// Icon catalogue
// ---------------------------------------------------------------------------

function IconsBlock({
  icons,
  verifiers,
  canManage,
  onChanged
}: {
  icons: VerificationIconRow[];
  verifiers: BotVerifierRow[];
  canManage: boolean;
  onChanged: () => void;
}) {
  const { t } = useI18n();
  const [documentID, setDocumentID] = useState("");
  const [name, setName] = useState("");
  const [ownerBotID, setOwnerBotID] = useState("");

  // owner_bot_id is omitted entirely for a shared entry rather than sent as "" —
  // `,string,omitempty` cannot decode an empty string.
  function iconPayload(): Record<string, unknown> {
    const payload: Record<string, unknown> = {
      document_id: documentID.trim() || "0",
      name: name.trim()
    };
    if (ownerBotID) payload.owner_bot_id = ownerBotID;
    return payload;
  }

  return (
    <>
      {canManage && (
        <section className="section-block">
          <SectionHead title={t("botverification.addIconTitle")} text={t("botverification.addIconHint")} />
          <div className="bot-create-fields">
            <label className="duration-field">
              <span>{t("botverification.iconDocument")}</span>
              <input
                value={documentID}
                onChange={(event) => setDocumentID(event.target.value)}
                inputMode="numeric"
                placeholder="5361371319611781774"
              />
            </label>
            <label className="duration-field">
              <span>{t("botverification.iconName")}</span>
              <input
                value={name}
                onChange={(event) => setName(event.target.value)}
                placeholder={t("botverification.iconNamePlaceholder")}
              />
            </label>
            <label className="duration-field">
              <span>{t("botverification.iconOwner")}</span>
              <select value={ownerBotID} onChange={(event) => setOwnerBotID(event.target.value)}>
                <option value="">{t("botverification.iconOwnerShared")}</option>
                {verifiers.map((row) => (
                  <option key={row.BotID} value={row.BotID}>
                    {`${row.CompanyName || row.BotID} · ${displayUsername(row.BotUsername) || row.BotID}`}
                  </option>
                ))}
              </select>
            </label>
          </div>
          <p className="bot-create-note">{t("botverification.iconDocumentHint")}</p>
          <p className="bot-create-note">{t("botverification.iconOwnerHint")}</p>
          <div className="bot-create-actions">
            <span className="bot-create-note">{t("botverification.addIconNote")}</span>
            <ActionButton
              label={t("botverification.addIcon")}
              icon={<Plus size={15} />}
              tone="neutral"
              path="/api/actions/upsert-verification-icon"
              payload={iconPayload}
              onDone={() => {
                setDocumentID("");
                setName("");
                setOwnerBotID("");
                onChanged();
              }}
            />
          </div>
        </section>
      )}

      <section className="section-block">
        <SectionHead
          title={t("botverification.iconsTitle")}
          text={t("botverification.iconsHint")}
          action={
            <button className="btn icon-text" type="button" onClick={onChanged}>
              <RefreshCw size={15} /> {t("common.refresh")}
            </button>
          }
        />
        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>{t("botverification.iconDocument")}</th>
                <th>{t("botverification.iconName")}</th>
                <th>{t("botverification.iconOwner")}</th>
                <th>{t("common.status")}</th>
                <th>{t("botverification.usedBy")}</th>
                <th>{t("botverification.createdAt")}</th>
                {canManage && <th></th>}
              </tr>
            </thead>
            <tbody>
              {icons.map((row) => (
                <tr key={row.ID}>
                  <td className="mono">{row.DocumentID}</td>
                  <td><strong>{row.Name || "-"}</strong></td>
                  <td>
                    {row.OwnerBotID && row.OwnerBotID !== "0"
                      ? <>
                          {displayUsername(row.OwnerBotUsername) || row.OwnerBotID}
                          <div className="entity-subtitle mono">{row.OwnerBotID}</div>
                        </>
                      : <Badge>{t("botverification.iconOwnerShared")}</Badge>}
                  </td>
                  <td>
                    {row.Active
                      ? <Badge tone="good">{t("botverification.iconActive")}</Badge>
                      : <Badge tone="warn">{t("botverification.iconInactive")}</Badge>}
                  </td>
                  <td className="mono">{String(row.UsedByVerifiers ?? "0")}</td>
                  <td>{formatDate(row.CreatedAt) || "-"}</td>
                  {canManage && (
                    <td>
                      <div className="row-actions">
                        <ActionButton
                          label={row.Active ? t("botverification.deactivateIcon") : t("botverification.activateIcon")}
                          icon={row.Active ? <PowerOff size={14} /> : <Power size={14} />}
                          tone={row.Active ? "warn" : "neutral"}
                          compact
                          path="/api/actions/set-verification-icon-active"
                          payload={() => ({ icon_id: row.ID, active: !row.Active })}
                          onDone={onChanged}
                        />
                      </div>
                    </td>
                  )}
                </tr>
              ))}
              {icons.length === 0 && <EmptyRow colSpan={canManage ? 7 : 6} />}
            </tbody>
          </table>
        </div>
        <p className="bot-create-note">{t("botverification.deactivateIconHint")}</p>
      </section>
    </>
  );
}

// ---------------------------------------------------------------------------
// Granted marks
// ---------------------------------------------------------------------------

function MarksBlock({
  verifiers,
  canManage,
  navigate
}: {
  verifiers: BotVerifierRow[];
  canManage: boolean;
  navigate: Navigate;
}) {
  const { t } = useI18n();
  const [verifierBotID, setVerifierBotID] = useState("");
  const [peerType, setPeerType] = useState<PeerTypeFilter>("all");
  const [q, setQ] = useState("");
  const [limit, setLimit] = useState("50");
  const [rows, setRows] = useState<CustomVerificationRow[]>([]);
  const [hasMore, setHasMore] = useState(false);
  const [cursor, setCursor] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function load(next = false) {
    setBusy(true);
    setError("");
    const params = new URLSearchParams({ limit });
    if (verifierBotID) params.set("verifier_bot_id", verifierBotID);
    if (peerType !== "all") params.set("peer_type", peerType);
    if (q.trim()) params.set("q", q.trim().replace(/^@/, ""));
    if (next && cursor) params.set("before_id", cursor);
    try {
      const result = await api.customVerifications(params);
      const page = result.rows ?? [];
      setRows((current) => (next ? [...current, ...page] : page));
      setCursor(result.next_before_id ?? "");
      setHasMore(Boolean(result.has_more));
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  useEffect(() => {
    void load(false);
  }, []);

  return (
    <>
      <section className="section-block">
        <SectionHead
          title={t("botverification.marksTitle")}
          text={t("botverification.marksHint")}
          action={
            <button className="btn icon-text" type="button" onClick={() => load(false)} disabled={busy}>
              <RefreshCw size={15} className={busy ? "spin" : ""} /> {t("common.refresh")}
            </button>
          }
        />
        {error && <Alert>{error}</Alert>}
      </section>

      <QueryPanel>
        <form className="toolbar" onSubmit={(event) => { event.preventDefault(); void load(false); }}>
          <label className="searchbox">
            <Search size={15} />
            <input value={q} onChange={(event) => setQ(event.target.value)} placeholder={t("botverification.markSearchPlaceholder")} />
          </label>
          <label className="field-inline">
            <span>{t("botverification.verifier")}</span>
            <VerifierOptions value={verifierBotID} verifiers={verifiers} onChange={setVerifierBotID} />
          </label>
          <label className="field-inline">
            <span>{t("botverification.peerType")}</span>
            <select value={peerType} onChange={(event) => setPeerType(event.target.value as PeerTypeFilter)}>
              <option value="all">{t("botverification.peerTypeAll")}</option>
              {peerTypes.map((item) => (
                <option key={item} value={item}>{t(`botverification.peer.${item}`)}</option>
              ))}
            </select>
          </label>
          <label className="field-inline">
            <span>{t("common.limit")}</span>
            <input className="small-input" value={limit} onChange={(event) => setLimit(event.target.value)} type="number" min="1" max="200" />
          </label>
          <button className="btn primary icon-text" type="submit" disabled={busy}>
            {busy ? <Loader2 size={15} className="spin" /> : <Search size={15} />} {t("common.search")}
          </button>
        </form>
      </QueryPanel>

      <div className="table-wrap">
        <table className="data-table">
          <thead>
            <tr>
              <th>{t("common.id")}</th>
              <th>{t("botverification.verifier")}</th>
              <th>{t("botverification.target")}</th>
              <th>{t("botverification.description")}</th>
              <th>{t("botverification.icon")}</th>
              <th>{t("botverification.createdAt")}</th>
              {canManage && <th></th>}
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <tr key={row.ID}>
                <td className="mono">#{row.ID}</td>
                <td>
                  <strong>{row.CompanyName || displayUsername(row.VerifierBotUsername) || row.VerifierBotID}</strong>
                  <div className="entity-subtitle mono">
                    {displayUsername(row.VerifierBotUsername) || row.VerifierBotID}
                  </div>
                </td>
                <td>
                  <button className="row-link" type="button" onClick={() => navigate(peerHref(row.PeerType, row.PeerID))}>
                    <strong>{peerLabel(row)}</strong>
                  </button>
                  <div className="entity-subtitle mono">
                    {t(`botverification.peer.${row.PeerType}`)} · {row.PeerID}
                  </div>
                </td>
                <td className="truncate">{row.Description || t("botverification.notProvided")}</td>
                <td className="mono">{row.IconDocumentID}</td>
                <td>{formatDate(row.CreatedAt) || "-"}</td>
                {canManage && (
                  <td>
                    <div className="row-actions">
                      <ActionButton
                        label={t("botverification.revokeMark")}
                        icon={<Ban size={14} />}
                        tone="danger"
                        compact
                        path="/api/actions/revoke-custom-verification"
                        payload={() => ({
                          verifier_bot_id: row.VerifierBotID,
                          peer_type: row.PeerType,
                          peer_id: row.PeerID
                        })}
                        onDone={() => load(false)}
                      />
                    </div>
                  </td>
                )}
              </tr>
            ))}
            {rows.length === 0 && <EmptyRow colSpan={canManage ? 7 : 6} />}
          </tbody>
        </table>
      </div>
      <p className="bot-create-note">{t("botverification.revokeMarkHint")}</p>
      {hasMore && (
        <div className="toolbar">
          <button className="btn icon-text" type="button" onClick={() => load(true)} disabled={busy}>
            {busy ? <Loader2 size={15} className="spin" /> : <ChevronDown size={15} />} {t("common.loadMore")}
          </button>
        </div>
      )}
    </>
  );
}

// ---------------------------------------------------------------------------
// Shared bits
// ---------------------------------------------------------------------------

// The verifier filter lists the roster rather than asking for a bot id: a company
// name is what an operator reads in the queue, and a disabled verifier still owns
// rows worth filtering by, so it stays in the list and is labelled instead.
function VerifierOptions({
  value,
  verifiers,
  onChange
}: {
  value: string;
  verifiers: BotVerifierRow[];
  onChange: (value: string) => void;
}) {
  const { t } = useI18n();
  return (
    <select value={value} onChange={(event) => onChange(event.target.value)}>
      <option value="">{t("botverification.verifierAll")}</option>
      {verifiers.map((row) => (
        <option key={row.BotID} value={row.BotID}>
          {`${row.CompanyName || row.BotID} · ${displayUsername(row.BotUsername) || row.BotID}`
            + (row.Enabled ? "" : ` (${t("botverification.disabled")})`)}
        </option>
      ))}
    </select>
  );
}

export function RequestStatusBadge({ status }: { status: CustomVerificationRequestStatus }) {
  const { t } = useI18n();
  return <Badge tone={statusTone(status)}>{t(`botverification.status.${status}`)}</Badge>;
}

export function statusTone(status: CustomVerificationRequestStatus): "neutral" | "good" | "warn" | "danger" {
  if (status === "approved") return "good";
  if (status === "pending") return "warn";
  if (status === "rejected") return "danger";
  return "neutral";
}

// pending is the only status that waits for somebody, so it is the only one
// highlighted — and only while something actually sits in it.
function countTone(status: CustomVerificationRequestStatus, count: string): "neutral" | "good" | "warn" {
  if (status === "pending") return count !== "0" && count !== "" ? "warn" : "neutral";
  return status === "approved" ? "good" : "neutral";
}

export function peerLabel(row: { PeerUsername: string; PeerTitle: string; PeerID: string }): string {
  return displayUsername(row.PeerUsername) || row.PeerTitle || `#${row.PeerID}`;
}

// The panel page that owns the peer type. A third-party mark can sit on an ordinary
// account or on a bot — both are user rows, so both open the account page.
export function peerHref(peerType: BotVerificationPeerType, peerID: string): string {
  return peerType === "channel" ? `/channels/${peerID}` : `/accounts/${peerID}`;
}
