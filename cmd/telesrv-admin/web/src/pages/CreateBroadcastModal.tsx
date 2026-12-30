import {
  Bold,
  Code,
  EyeOff,
  ImagePlus,
  Italic,
  Link2,
  Megaphone,
  Plus,
  Quote,
  Strikethrough,
  Trash2,
  Type,
  Underline,
  X
} from "lucide-react";
import { useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { ActionButton } from "../components/ActionButton";
import { useI18n } from "../i18n";

function parseUserIDs(raw: string): number[] | null {
  const parts = raw.split(/[\s,]+/).filter(Boolean);
  if (parts.length === 0 || parts.length > 200) return null;
  const ids = parts.map((part) => Number(part));
  if (ids.some((id) => !Number.isSafeInteger(id) || id <= 0)) return null;
  if (new Set(ids).size !== ids.length) return null;
  return ids;
}

type FontStyleKey = "serifBold" | "boldItalic" | "sansBold" | "mono" | "doubleStruck" | "script";

const FONT_STYLES: Array<{ key: FontStyleKey; label: string; sample: string; upper: number; lower: number; digit?: number }> = [
  { key: "serifBold", label: "Serif Bold", sample: "𝐁𝐨𝐥𝐝", upper: 0x1d400, lower: 0x1d41a, digit: 0x1d7ce },
  { key: "boldItalic", label: "Bold Italic", sample: "𝑩𝒐𝒍𝒅", upper: 0x1d468, lower: 0x1d482 },
  { key: "sansBold", label: "Sans Bold", sample: "𝗦𝗮𝗻𝘀", upper: 0x1d5d4, lower: 0x1d5ee, digit: 0x1d7ec },
  { key: "mono", label: "Monospace", sample: "𝙼𝚘𝚗𝚘", upper: 0x1d670, lower: 0x1d68a, digit: 0x1d7f6 },
  { key: "doubleStruck", label: "Double", sample: "𝔻𝕠𝕦𝕓", upper: 0x1d538, lower: 0x1d552, digit: 0x1d7d8 },
  { key: "script", label: "Script", sample: "𝓢𝓬𝓻𝓲𝓹𝓽", upper: 0x1d4d0, lower: 0x1d4ea }
];

function stylizeUnicode(text: string, styleKey: FontStyleKey): string {
  const style = FONT_STYLES.find((s) => s.key === styleKey);
  if (!style) return text;
  let out = "";
  for (const ch of text) {
    const code = ch.codePointAt(0) ?? 0;
    if (code >= 65 && code <= 90) {
      out += String.fromCodePoint(style.upper + (code - 65));
    } else if (code >= 97 && code <= 122) {
      out += String.fromCodePoint(style.lower + (code - 97));
    } else if (style.digit && code >= 48 && code <= 57) {
      out += String.fromCodePoint(style.digit + (code - 48));
    } else {
      out += ch;
    }
  }
  return out;
}

export function CreateBroadcastModal({ onClose, onCreated }: { onClose: () => void; onCreated: () => void }) {
  const { t } = useI18n();
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const [message, setMessage] = useState("");
  const [targetMode, setTargetMode] = useState<"all" | "selected">("all");
  const [rawUserIDs, setRawUserIDs] = useState("");
  const [photoBase64, setPhotoBase64] = useState("");
  const [photoName, setPhotoName] = useState("");
  const [photoError, setPhotoError] = useState("");
  const [buttons, setButtons] = useState<Array<{ text: string; url?: string; callback_data?: string }>>([]);
  const [btnKind, setBtnKind] = useState<"url" | "callback">("url");
  const [btnText, setBtnText] = useState("");
  const [btnURL, setBtnURL] = useState("");

  const selectedUserIDs = useMemo(() => parseUserIDs(rawUserIDs), [rawUserIDs]);
  const messageBytes = new TextEncoder().encode(message.trim()).length;
  const hasContent = message.trim().length > 0 || photoBase64 !== "";
  const valid = hasContent && messageBytes <= 4096 && (targetMode === "all" || selectedUserIDs !== null);

  function wrapSelection(openTag: string, closeTag: string, placeholder = "текст") {
    const el = textareaRef.current;
    if (!el) {
      setMessage((prev) => prev + `${openTag}${placeholder}${closeTag}`);
      return;
    }
    const start = el.selectionStart ?? message.length;
    const end = el.selectionEnd ?? message.length;
    const selected = message.slice(start, end) || placeholder;
    const next = message.slice(0, start) + openTag + selected + closeTag + message.slice(end);
    setMessage(next);
    window.requestAnimationFrame(() => {
      el.focus();
      el.setSelectionRange(start + openTag.length, start + openTag.length + selected.length);
    });
  }

  function applyFont(styleKey: FontStyleKey) {
    const el = textareaRef.current;
    const start = el?.selectionStart ?? 0;
    const end = el?.selectionEnd ?? 0;
    if (el && end > start) {
      const transformed = stylizeUnicode(message.slice(start, end), styleKey);
      setMessage(message.slice(0, start) + transformed + message.slice(end));
    } else if (message.trim()) {
      setMessage(stylizeUnicode(message, styleKey));
    }
  }

  function insertLink() {
    const url = window.prompt("Введите URL ссылки (https://...)", "http://127.0.0.1:2401/");
    if (!url || !url.trim()) return;
    wrapSelection(`<a href="${url.trim()}">`, "</a>", "ссылка");
  }

  function handlePhotoFile(file: File | null) {
    setPhotoError("");
    if (!file) return;
    if (!file.type.startsWith("image/")) {
      setPhotoError("Поддерживаются только изображения (PNG, JPEG, WebP)");
      return;
    }
    if (file.size > 6 * 1024 * 1024) {
      setPhotoError("Изображение должно быть меньше 6 МБ");
      return;
    }
    const reader = new FileReader();
    reader.onload = () => {
      setPhotoBase64(typeof reader.result === "string" ? reader.result : "");
      setPhotoName(`${file.name} (${Math.round(file.size / 1024)} KB)`);
    };
    reader.readAsDataURL(file);
  }

  function normalizeURL(raw: string): string {
    const v = raw.trim();
    if (!v) return "";
    if (/^https?:\/\//i.test(v) || /^tg:\/\//i.test(v)) return v;
    return "https://" + v;
  }

  function addButton() {
    if (!btnText.trim()) return;
    if (btnKind === "callback") {
      const cb = btnURL.trim() || `cb_${Date.now()}`;
      setButtons((prev) => [...prev, { text: btnText.trim(), callback_data: cb }]);
      setBtnText("");
      setBtnURL("");
      return;
    }
    const url = normalizeURL(btnURL);
    if (!url) return;
    setButtons((prev) => [...prev, { text: btnText.trim(), url }]);
    setBtnText("");
    setBtnURL("");
  }

  return createPortal(
    <div className="modal-backdrop" role="presentation" onClick={(e) => { if (e.target === e.currentTarget) onClose(); }}>
      <section className="modal command-modal" style={{ maxWidth: 740 }} role="dialog" aria-modal="true" aria-label={t("broadcast.createTitle")}>
        <div className="modal-head">
          <div>
            <div className="eyebrow">{t("layout.broadcasts")} · 777000</div>
            <h2>{t("broadcast.createTitle")}</h2>
            <p className="bot-create-note">Поддерживаются Telegram-форматирование (жирный, курсив, моно, спойлер, цитата, ссылки), шрифты, фото и inline-кнопки.</p>
          </div>
          <button className="icon-btn" type="button" onClick={onClose} aria-label={t("common.close")}><X size={15} /></button>
        </div>

        <div className="command-body">
          <div className="mtpsrv-chip-group" style={{ marginBottom: 4 }}>
            <button type="button" className="mtpsrv-chip" title="Жирный (<b>)" onClick={() => wrapSelection("<b>", "</b>")}><Bold size={13} /> Жирный</button>
            <button type="button" className="mtpsrv-chip" title="Курсив (<i>)" onClick={() => wrapSelection("<i>", "</i>")}><Italic size={13} /> Курсив</button>
            <button type="button" className="mtpsrv-chip" title="Подчёркнутый (<u>)" onClick={() => wrapSelection("<u>", "</u>")}><Underline size={13} /> Подч.</button>
            <button type="button" className="mtpsrv-chip" title="Зачёркнутый (<s>)" onClick={() => wrapSelection("<s>", "</s>")}><Strikethrough size={13} /> Зачёрк.</button>
            <button type="button" className="mtpsrv-chip" title="Моноширинный (<code>)" onClick={() => wrapSelection("<code>", "</code>")}><Code size={13} /> Моно</button>
            <button type="button" className="mtpsrv-chip" title="Блок кода (<pre>)" onClick={() => wrapSelection("<pre>", "</pre>")}><Code size={13} /> Код</button>
            <button type="button" className="mtpsrv-chip" title="Спойлер" onClick={() => wrapSelection("<tg-spoiler>", "</tg-spoiler>")}><EyeOff size={13} /> Спойлер</button>
            <button type="button" className="mtpsrv-chip" title="Цитата" onClick={() => wrapSelection("<blockquote>", "</blockquote>")}><Quote size={13} /> Цитата</button>
            <button type="button" className="mtpsrv-chip" title="Ссылка" onClick={insertLink}><Link2 size={13} /> Ссылка</button>
          </div>

          <div className="mtpsrv-chip-group" style={{ alignItems: "center" }}>
            <span className="entity-subtitle" style={{ display: "inline-flex", alignItems: "center", gap: 4 }}>
              <Type size={13} /> Шрифт (выдели латиницу):
            </span>
            {FONT_STYLES.map((f) => (
              <button key={f.key} type="button" className="mtpsrv-chip" onClick={() => applyFont(f.key)} title={f.label}>
                {f.sample}
              </button>
            ))}
          </div>

          <label className="form-field">
            <span>{t("broadcast.message")} (HTML)</span>
            <textarea
              ref={textareaRef}
              rows={6}
              maxLength={4096}
              value={message}
              onChange={(event) => setMessage(event.target.value)}
              placeholder="Например: <b>Важное обновление mtpsrv!</b>&#10;Подробности внутри — <tg-spoiler>секретный бонус</tg-spoiler>"
            />
            <small className="bot-create-note">{t("broadcast.messageBytes", { count: messageBytes })}</small>
          </label>

          <div className="form-field">
            <span>Прикрепить картинку (необязательно)</span>
            <div className="toolbar" style={{ flexWrap: "wrap", gap: 10 }}>
              <label className="btn icon-text" style={{ cursor: "pointer" }}>
                <ImagePlus size={15} /> {photoBase64 ? "Заменить фото" : "Выбрать картинку"}
                <input
                  type="file"
                  accept="image/png,image/jpeg,image/webp"
                  style={{ display: "none" }}
                  onChange={(e) => { handlePhotoFile(e.target.files?.[0] ?? null); e.target.value = ""; }}
                />
              </label>
              {photoBase64 && (
                <>
                  <img src={photoBase64} alt="" style={{ width: 46, height: 46, objectFit: "cover", borderRadius: 10, border: "1px solid var(--line)" }} />
                  <span className="entity-subtitle">{photoName}</span>
                  <button type="button" className="btn compact-btn danger" onClick={() => { setPhotoBase64(""); setPhotoName(""); }}>
                    <Trash2 size={13} /> Убрать
                  </button>
                </>
              )}
            </div>
            {photoError && <small style={{ color: "var(--danger)" }}>{photoError}</small>}
          </div>

          <div className="form-field">
            <span>Inline-кнопки под сообщением (URL или Callback)</span>
            <div className="toolbar" style={{ flexWrap: "wrap", gap: 8 }}>
              <select value={btnKind} onChange={(e) => setBtnKind(e.target.value as "url" | "callback")} style={{ width: 130 }}>
                <option value="url">URL-ссылка</option>
                <option value="callback">Callback</option>
              </select>
              <input value={btnText} onChange={(e) => setBtnText(e.target.value)} placeholder="Текст кнопки" style={{ flex: "1 1 150px" }} />
              <input
                value={btnURL}
                onChange={(e) => setBtnURL(e.target.value)}
                placeholder={btnKind === "callback" ? "callback_data (необяз.)" : "https://..."}
                style={{ flex: "1.3 1 200px" }}
              />
              <button type="button" className="btn icon-text" onClick={addButton}><Plus size={14} /> Добавить</button>
            </div>
            {buttons.length > 0 && (
              <div className="mtpsrv-chip-group" style={{ marginTop: 6 }}>
                {buttons.map((b, idx) => (
                  <span key={`${b.text}-${idx}`} className="mtpsrv-chip active">
                    {b.text} ({b.callback_data ? `cb:${b.callback_data.slice(0, 18)}` : (b.url || "").slice(0, 24)})
                    <button type="button" style={{ background: "none", border: 0, color: "inherit", cursor: "pointer", padding: 0 }} onClick={() => setButtons((prev) => prev.filter((_, i) => i !== idx))}>
                      <X size={12} />
                    </button>
                  </span>
                ))}
              </div>
            )}
          </div>

          <label className="form-field">
            <span>{t("broadcast.target")}</span>
            <select value={targetMode} onChange={(event) => setTargetMode(event.target.value as "all" | "selected")}>
              <option value="all">{t("broadcast.targetAll")}</option>
              <option value="selected">{t("broadcast.targetSelected")}</option>
            </select>
          </label>
          {targetMode === "selected" && (
            <label className="form-field">
              <span>{t("broadcast.userIDs")}</span>
              <textarea rows={3} value={rawUserIDs} onChange={(event) => setRawUserIDs(event.target.value)} placeholder="123456789, 123456790" />
              <small className="bot-create-note">{t("broadcast.userIDsHint")}</small>
            </label>
          )}
        </div>

        <div className="modal-actions">
          <button className="btn" type="button" onClick={onClose}>{t("common.close")}</button>
          <ActionButton
            label={t("broadcast.create")}
            icon={<Megaphone size={15} />}
            tone="primary"
            disabled={!valid}
            path="/api/actions/create-broadcast"
            payload={() => {
              const effectiveButtons = [...buttons];
              if (btnText.trim()) {
                if (btnKind === "callback") {
                  effectiveButtons.push({ text: btnText.trim(), callback_data: btnURL.trim() || `cb_${Date.now()}` });
                } else {
                  const pendingURL = normalizeURL(btnURL);
                  if (pendingURL) {
                    effectiveButtons.push({ text: btnText.trim(), url: pendingURL });
                  }
                }
              }
              return {
                message: message.trim(),
                parse_mode: "HTML",
                ...(photoBase64 ? { photo_base64: photoBase64 } : {}),
                ...(effectiveButtons.length > 0 ? { buttons: effectiveButtons } : {}),
                target_mode: targetMode,
                user_ids: targetMode === "selected" ? selectedUserIDs ?? [] : []
              };
            }}
            onDone={() => {
              onCreated();
              onClose();
            }}
          />
        </div>
      </section>
    </div>,
    document.body
  );
}
