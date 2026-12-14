import './Login.css';

import { useState } from 'react';
import { Signal } from '@preact/signals-react';
import { useSignals } from "@preact/signals-react/runtime";

import { ApiError, login, type SessionResponse } from '../../api/client';
import { useTranslation } from '../../context/TranslationContext';

import Dialog from '../common/Dialog/Dialog';


interface Props {
    showLogin: Signal<boolean>;
    user: Signal<{"username": string, "loggedIn": boolean, "role": string}>;
    requestedUpdate: Signal<boolean>;
}

function LoginDialog({showLogin, user, requestedUpdate}: Props) {
  useSignals();
  const {t} = useTranslation();

  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const close = () => {
    setPassword("");
    setError("");
    showLogin.value = false;
  };

  const applySession = (session: SessionResponse) => {
    user.value = {
      username: session.user.username,
      loggedIn: true,
      role: session.user.role,
    };
    // Force the note list to reload with the new session.
    requestedUpdate.value = !requestedUpdate.value;
  };

  const submit = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (submitting) {
      return;
    }
    setError("");
    setSubmitting(true);
    try {
      const session = await login(username.trim(), password);
      applySession(session);
      showLogin.value = false;
      setPassword("");
    } catch (submitError) {
      // Unknown username and wrong password share one message on purpose.
      if (submitError instanceof ApiError && submitError.status === 401) {
        setError(t("login.error-invalid"));
      } else {
        setError(t("login.error-generic"));
      }
    } finally {
      setSubmitting(false);
    }
  };

  return(
    <Dialog className='login grid' hidden={ showLogin.value===false }>
      <form className='login-form grid' onSubmit={submit}>
        <label id='username-label' htmlFor="username">{t("common.username")}:</label>
        <input
          type="text"
          id="username"
          autoComplete="username"
          value={username}
          onChange={e => setUsername(e.target.value)}
          required
        />
        <label id='password-label' htmlFor="password">{t("common.password")}:</label>
        <input
          type="password"
          id="password"
          className='password'
          autoComplete="current-password"
          value={password}
          onChange={e => setPassword(e.target.value)}
          required
        />
        <div id="login-error" className="login-error" role="alert">{error}</div>
        <p id="invite-hint">{t("login.invite-hint")}</p>
        <div className='buttons'>
          <button type="submit" className='selected' disabled={submitting}>{t("login.login")}</button>
          <button type="button" onClick={close}>{t("common.cancel")}</button>
        </div>
      </form>
    </Dialog>
  )
}

export default LoginDialog;
