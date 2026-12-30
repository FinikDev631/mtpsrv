import { Ban, CheckCircle2, Clock, Loader2, RefreshCw, ShieldAlert } from "lucide-react";
import { useEffect, useState } from "react";
import { api, errorMessage } from "../api";
import { Alert, Badge, EmptyRow, Metric, PageFrame, SectionHead } from "../components/ui";
import { displayUsername, formatDate } from "../lib/format";
import type { Navigate } from "../routing";

type SpamBlockRow = {
  user_id: number;
  username?: string;
  first_name?: string;
  last_name?: string;
  phone?: string;
  active: boolean;
  level: number;
  permanent: boolean;
  until_at?: string;
  reason: string;
  actor: string;
  created_at: string;
  updated_at: string;
};

const LEVELS = [
  { level: 1, label: "Уровень 1 (Мягкий)", desc: "Запрет ЛС незнакомцам" },
  { level: 2, label: "Уровень 2 (Стандарт)", desc: "Незнакомцы + публичные группы" },
  { level: 3, label: "Уровень 3 (Строгий)", desc: "Запрет всех чатов кроме @SpamBot" }
];

const PRESETS = [
  { label: "24 часа", hours: 24, permanent: false },
  { label: "3 дня", hours: 72, permanent: false },
  { label: "7 дней", hours: 168, permanent: false },
  { label: "30 дней", hours: 720, permanent: false },
  { label: "Вечный", hours: 0, permanent: true }
];

export function SpamBlocksPage({ navigate }: { navigate: Navigate }) {
  const [rows, setRows] = useState<SpamBlockRow[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [status, setStatus] = useState("");
  const [userID, setUserID] = useState("");
  const [spamLevel, setSpamLevel] = useState(2);
  const [presetIdx, setPresetIdx] = useState(1);
  const [reason, setReason] = useState("Жалобы на спам в личных сообщениях");

  async function load() {
    setBusy(true);
    setError("");
    try {
      const res = await api.spamBlocks(200);
      setRows(res.rows ?? []);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  useEffect(() => { void load(); }, []);

  async function applyBlock() {
    const uid = Number(userID.trim());
    if (!Number.isFinite(uid) || uid <= 0) {
      setError("Укажите корректный числовой User ID");
      return;
    }
    const preset = PRESETS[presetIdx];
    setBusy(true);
    setError("");
    setStatus("");
    try {
      await api.setSpamBlock({
        user_id: uid,
        active: true,
        level: spamLevel,
        permanent: preset.permanent,
        hours: preset.hours,
        reason: reason.trim() || "Спам-блок администратора"
      });
      setStatus(`Спам-блок Уровень ${spamLevel} (${preset.label}) выдан пользователю #${uid}. Статус доступен в @SpamBot.`);
      setUserID("");
      await load();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function liftBlock(uid: number) {
    setBusy(true);
    setError("");
    setStatus("");
    try {
      await api.setSpamBlock({ user_id: uid, active: false, reason: "Снятие спам-блока" });
      setStatus(`Спам-блок снят с пользователя #${uid}`);
      await load();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  const permanentCount = rows.filter((r) => r.permanent).length;

  return (
    <PageFrame
      title="Спам-блоки (@SpamBot)"
      eyebrow="Модерация · Как в оригинальном Telegram"
      actions={
        <button className="btn icon-text" type="button" onClick={() => void load()} disabled={busy}>
          <RefreshCw size={15} className={busy ? "spin" : ""} /> Обновить
        </button>
      }
    >
      {error && <Alert>{error}</Alert>}
      {status && <div className="mtpsrv-toast-good"><CheckCircle2 size={16} /> {status}</div>}

      <div className="metric-row">
        <Metric label="Активных спам-блоков" value={String(rows.length)} tone={rows.length > 0 ? "warn" : "good"} />
        <Metric label="Временных" value={String(rows.length - permanentCount)} />
        <Metric label="Вечных" value={String(permanentCount)} tone={permanentCount > 0 ? "danger" : "neutral"} />
        <Metric label="Системный бот" value="@SpamBot (178220800)" mono />
      </div>

      <section className="section-block mtpsrv-quick-card">
        <SectionHead
          title="Выдать спам-блок в 1 клик"
          text="Ограничивает отправку сообщений незнакомцам (не взаимным контактам) и в публичные группы с ошибкой PEER_FLOOD. Пользователь может проверить срок и причину в @SpamBot."
        />
        <div className="mtpsrv-chip-group">
          {LEVELS.map((lv) => (
            <button
              key={lv.level}
              type="button"
              className={`mtpsrv-chip ${spamLevel === lv.level ? "active" : ""}`}
              onClick={() => setSpamLevel(lv.level)}
              title={lv.desc}
            >
              {lv.label} · {lv.desc}
            </button>
          ))}
        </div>
        <div className="toolbar" style={{ flexWrap: "wrap", gap: 10 }}>
          <label className="field-inline">
            <span>User ID</span>
            <input value={userID} onChange={(e) => setUserID(e.target.value)} placeholder="например 1780243200" style={{ width: 170 }} disabled={busy} />
          </label>
          <div className="mtpsrv-chip-group">
            {PRESETS.map((p, idx) => (
              <button
                key={p.label}
                type="button"
                className={`mtpsrv-chip ${presetIdx === idx ? "active" : ""}`}
                onClick={() => setPresetIdx(idx)}
              >
                {p.permanent ? <Ban size={13} /> : <Clock size={13} />} {p.label}
              </button>
            ))}
          </div>
          <label className="field-inline" style={{ flex: "1 1 240px" }}>
            <span>Причина</span>
            <input value={reason} onChange={(e) => setReason(e.target.value)} placeholder="Причина для @SpamBot" disabled={busy} />
          </label>
          <button className="btn danger icon-text" type="button" onClick={() => void applyBlock()} disabled={busy}>
            {busy ? <Loader2 size={15} className="spin" /> : <ShieldAlert size={15} />} Выдать спам-блок
          </button>
        </div>
      </section>

      <div className="table-wrap">
        <table className="data-table">
          <thead>
            <tr>
              <th>ID</th>
              <th>Пользователь</th>
              <th>Уровень</th>
              <th>Тип</th>
              <th>Действует до</th>
              <th>Причина</th>
              <th>Кто выдал</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <tr key={row.user_id}>
                <td className="mono">
                  <button className="row-link" type="button" onClick={() => navigate(`/accounts/${row.user_id}`)}>
                    {row.user_id}
                  </button>
                </td>
                <td>
                  <strong>{[row.first_name, row.last_name].filter(Boolean).join(" ") || `User #${row.user_id}`}</strong>
                  <div className="entity-subtitle">{displayUsername(row.username || "") || row.phone || "-"}</div>
                </td>
                <td>
                  <Badge tone={row.level >= 3 ? "danger" : row.level === 2 ? "warn" : "neutral"}>
                    Уровень {row.level || 2}
                  </Badge>
                </td>
                <td>
                  {row.permanent
                    ? <Badge tone="danger">Вечный</Badge>
                    : <Badge tone="warn">Временный</Badge>}
                </td>
                <td className="mono">{row.permanent ? "Бессрочно" : (row.until_at ? formatDate(row.until_at) : "-")}</td>
                <td>{row.reason || "-"}</td>
                <td className="mono">{row.actor || "admin"}</td>
                <td>
                  <button className="btn compact-btn" type="button" disabled={busy} onClick={() => void liftBlock(row.user_id)}>
                    Снять
                  </button>
                </td>
              </tr>
            ))}
            {rows.length === 0 && <EmptyRow colSpan={8} />}
          </tbody>
        </table>
      </div>
    </PageFrame>
  );
}
