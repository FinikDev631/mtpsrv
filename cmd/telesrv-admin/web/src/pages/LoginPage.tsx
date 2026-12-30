import type { FormEvent } from "react";
import { useEffect, useState } from "react";
import { ShieldCheck, Sparkles, Terminal } from "lucide-react";
import { api, errorMessage } from "../api";
import { Alert } from "../components/ui";
import { AppBackground } from "../components/AppBackground";
import { LanguageSwitch, useI18n } from "../i18n";
import { ThemeSwitch } from "../theme";
import type { AdminSession } from "../types";
import { withBase } from "../lib/base";

export function LoginPage({ onLogin }: { onLogin: (session: AdminSession) => void }) {
  const { t } = useI18n();
  const [username, setUsername] = useState("admin");
  const [secret, setSecret] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [brandIcon, setBrandIcon] = useState(withBase("/mtpsrv-logo.svg"));

  useEffect(() => {
    const probe = new Image();
    probe.onload = () => setBrandIcon(api.publicServerIconURL());
    probe.onerror = () => undefined;
    probe.src = api.publicServerIconURL();
  }, []);

  async function submit(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      const result = await api.login(username, secret);
      onLogin({ actor: result.actor, permissions: result.permissions ?? [] });
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="mtpsrv-login-shell">
      <AppBackground />
      <section className="mtpsrv-login-card">
        {/* Left brand architecture pane */}
        <aside className="mtpsrv-login-aside">
          <div className="mtpsrv-login-brand">
            <span className="mtpsrv-logo-box">
              <img src={brandIcon} alt="mtpsrv" />
            </span>
            <div>
              <strong>mtpsrv</strong>
              <span>MTPROTO CONTROL</span>
            </div>
          </div>

          <div className="mtpsrv-login-pitch">
            <h2>Собственный MTProto-сервер под полным контролем</h2>
            <p>
              Управление аккаунтами, официальным каталогом подарков Telegram,
              прозрачными метками верификации и шлюзом Bot API.
            </p>
          </div>

          <div className="mtpsrv-login-specs">
            <div className="mtpsrv-spec-item">
              <Terminal size={16} />
              <div>
                <strong>MTProto :2398 · Layer 232</strong>
                <span>Нативные клиенты Desktop и Android</span>
              </div>
            </div>
            <div className="mtpsrv-spec-item">
              <Sparkles size={16} />
              <div>
                <strong>151 подарок · 124 NFT-сета</strong>
                <span>Готовый снапшот giftfetch и массовый импорт</span>
              </div>
            </div>
            <div className="mtpsrv-spec-item">
              <ShieldCheck size={16} />
              <div>
                <strong>Major / Hold · 190+ Bot API</strong>
                <span>Встроенные прозрачные TGS-метки в 1 клик</span>
              </div>
            </div>
          </div>
        </aside>

        {/* Right sign-in form pane */}
        <div className="mtpsrv-login-form-pane">
          <div className="mtpsrv-login-controls">
            <span className="mtpsrv-local-pill">{t("app.localAccess")}</span>
            <div className="mtpsrv-control-group">
              <ThemeSwitch />
              <LanguageSwitch />
            </div>
          </div>

          <div className="mtpsrv-login-title">
            <h1>{t("login.heading")}</h1>
            <p>{t("login.body")}</p>
          </div>

          {error && <Alert>{error}</Alert>}

          <form className="mtpsrv-login-form" onSubmit={submit}>
            <label className="mtpsrv-field">
              <span>{t("login.username")}</span>
              <input
                autoFocus
                type="text"
                value={username}
                autoComplete="username"
                spellCheck={false}
                placeholder="admin"
                onChange={(event) => setUsername(event.target.value)}
              />
            </label>
            <label className="mtpsrv-field">
              <span>{t("login.secret")}</span>
              <input
                type="password"
                value={secret}
                autoComplete="current-password"
                placeholder="••••••••"
                onChange={(event) => setSecret(event.target.value)}
              />
            </label>
            <button
              className="mtpsrv-submit-btn"
              type="submit"
              disabled={busy || !username.trim()}
            >
              {busy ? t("login.submitting") : t("login.submit")}
            </button>
          </form>
        </div>
      </section>
    </main>
  );
}
