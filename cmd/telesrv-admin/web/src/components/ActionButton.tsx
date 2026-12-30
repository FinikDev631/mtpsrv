import { Check, CheckCircle2, CircleAlert, Copy, FileJson, Loader2, X } from "lucide-react";
import type { ReactNode } from "react";
import { useMemo, useState } from "react";
import { createPortal } from "react-dom";
import { api, errorMessage } from "../api";
import { useI18n } from "../i18n";
import type { CommandResult } from "../types";
import { Alert, JsonBlock } from "./ui";

type ActionTone = "neutral" | "warn" | "danger" | "primary";

const DEFAULT_ADMIN_REASON = "mtpsrv admin action";

/**
 * Clean 1-step confirmation ActionButton:
 * - Always shows a compact confirmation modal with the exact request / DB payload preview.
 * - No "Test / Dry-run" step and no "Reason" field (uses a default reason automatically).
 * - Single direct execute button ("Выдать" / action label) that applies immediately.
 */
export function ActionButton({
  label,
  path,
  payload,
  icon,
  compact = false,
  tone = "danger",
  disabled = false,
  onDone,
  onError,
  secretField
}: {
  label: string;
  path: string;
  payload: () => Record<string, unknown>;
  icon?: ReactNode;
  compact?: boolean;
  tone?: ActionTone;
  disabled?: boolean;
  onDone?: () => void;
  onError?: (error: unknown) => string | undefined;
  secretField?: string;
}) {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  const [result, setResult] = useState<CommandResult | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [secretCopied, setSecretCopied] = useState(false);

  const previewPayload = useMemo(() => {
    if (!open) return null;
    try {
      const raw = payload();
      if (typeof raw.photo_base64 === "string" && raw.photo_base64.length > 120) {
        return { ...raw, photo_base64: `<image attached · ${Math.round(raw.photo_base64.length / 1024)} KB>` };
      }
      return raw;
    } catch (err) {
      return { payload_error: errorMessage(err) };
    }
  }, [open, payload]);

  async function execute() {
    setBusy(true);
    setError("");
    try {
      const body = { ...payload(), reason: DEFAULT_ADMIN_REASON, confirm: true };
      const commandResult = await api.action(path, body);
      setResult(commandResult);
      onDone?.();
    } catch (err) {
      setError(onError?.(err) || errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  const triggerClass = `btn ${tone === "danger" ? "danger" : tone === "warn" ? "warn" : tone === "primary" ? "primary" : ""} ${compact ? "compact-btn" : ""}`;
  const secretValue = secretField && result?.details && typeof result.details[secretField] === "string"
    ? result.details[secretField] as string
    : "";
  const visibleDetails = secretValue && result?.details
    ? Object.fromEntries(Object.entries(result.details).filter(([key]) => key !== secretField))
    : result?.details;

  async function copySecret() {
    await navigator.clipboard.writeText(secretValue);
    setSecretCopied(true);
  }

  return (
    <>
      <button
        className={triggerClass}
        type="button"
        disabled={disabled}
        onClick={() => {
          setResult(null);
          setError("");
          setSecretCopied(false);
          setOpen(true);
        }}
      >
        {icon}
        {label}
      </button>

      {open && createPortal(
        <div className="modal-backdrop" role="presentation" onClick={(e) => { if (e.target === e.currentTarget && !busy) setOpen(false); }}>
          <section className="modal command-modal mtpsrv-compact-modal" role="dialog" aria-modal="true" aria-label={label}>
            <div className="modal-head">
              <div>
                <div className="eyebrow">mtpsrv · Подтверждение</div>
                <h2>{label}</h2>
              </div>
              <button className="icon-btn" type="button" onClick={() => setOpen(false)} aria-label={t("action.close")}><X size={15} /></button>
            </div>
            <div className="command-body">
              {previewPayload && (
                <div className="command-preview">
                  <div className="preview-head"><FileJson size={14} /> Что запишется в БД</div>
                  <JsonBlock value={JSON.stringify(previewPayload, null, 2)} />
                </div>
              )}
              {error && <Alert>{error}</Alert>}
              {result && (
                <div className="result-box">
                  <div className="result-title">
                    {result.error ? <CircleAlert size={16} /> : <CheckCircle2 size={16} />}
                    <strong>{result.message || result.error || "Выполнено"}</strong>
                  </div>
                  {secretValue && (
                    <div className="secret-reveal">
                      <div className="secret-reveal-label">{t("action.oneTimeSecret")}</div>
                      <div className="secret-reveal-row">
                        <code className="secret-reveal-value">{secretValue}</code>
                        <button className="btn icon-text" type="button" onClick={() => void copySecret()}>
                          {secretCopied ? <Check size={15} /> : <Copy size={15} />}
                          {secretCopied ? t("common.copied") : t("common.copy")}
                        </button>
                      </div>
                    </div>
                  )}
                  {visibleDetails && Object.keys(visibleDetails).length > 0 && (
                    <JsonBlock value={JSON.stringify(visibleDetails, null, 2)} />
                  )}
                </div>
              )}
            </div>
            <div className="modal-actions">
              <button className="btn" type="button" onClick={() => setOpen(false)}>{t("common.close")}</button>
              {!result && (
                <button
                  className={`btn ${tone === "danger" ? "danger" : "primary"} icon-text`}
                  type="button"
                  onClick={() => void execute()}
                  disabled={busy}
                >
                  {busy ? <Loader2 size={15} className="spin" /> : <CheckCircle2 size={15} />}
                  {label}
                </button>
              )}
            </div>
          </section>
        </div>,
        document.body
      )}
    </>
  );
}
