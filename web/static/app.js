(() => {
  'use strict';

  const TOKEN_KEY = 'goledger.token';
  const EMAIL_KEY = 'goledger.email';
  const API_ROOT = '/api/v1';
  const ACCOUNT_TYPES = ['Asset', 'Liability', 'Equity', 'Revenue', 'Expense'];

  const state = {
    token: localStorage.getItem(TOKEN_KEY) || '',
    email: localStorage.getItem(EMAIL_KEY) || '',
    view: 'dashboard',
    accounts: [],
    trial: { currencies: [] },
    income: null,
    transactions: [],
    txTotal: 0,
    txPage: 1,
    txPageSize: 10,
    txFilters: { start: '', end: '' },
    reportRange: { start: firstOfYear(), end: isoToday() },
  };

  const app = document.getElementById('app');
  const toastEl = document.getElementById('toast');

  /* ---------- tiny DOM helpers ---------- */

  function h(tag, props, ...children) {
    const node = document.createElement(tag);

    Object.entries(props || {}).forEach(([key, value]) => {
      if (value === null || value === undefined || value === false) return;

      if (key === 'class') node.className = value;
      else if (key === 'text') node.textContent = value;
      else if (key === 'dataset') Object.assign(node.dataset, value);
      else if (key.startsWith('on') && typeof value === 'function') {
        node.addEventListener(key.slice(2).toLowerCase(), value);
      } else if (key in node) {
        node[key] = value;
      } else {
        node.setAttribute(key, value);
      }
    });

    children.flat(Infinity).forEach((child) => {
      if (child === null || child === undefined || child === false) return;
      node.append(child instanceof Node ? child : document.createTextNode(String(child)));
    });

    return node;
  }

  function field(labelText, control) {
    return h('div', { class: 'field' }, h('label', { for: control.id }, labelText), control);
  }

  function sectionTitle(text) {
    return h('h3', { class: 'section-title' }, text);
  }

  /* ---------- formatting ---------- */

  const currencyFormatters = new Map();

  function money(amount, currency) {
    const code = String(currency || 'USD').toUpperCase();
    const value = Number(amount) || 0;
    let formatter = currencyFormatters.get(code);

    if (formatter === undefined) {
      try {
        formatter = new Intl.NumberFormat(undefined, {
          style: 'currency',
          currency: code,
          minimumFractionDigits: 2,
          maximumFractionDigits: 2,
        });
      } catch (error) {
        formatter = null;
      }
      currencyFormatters.set(code, formatter);
    }

    if (!formatter) return `${value.toFixed(2)} ${code}`;
    return formatter.format(value);
  }

  function formatDate(value) {
    if (!value) return '—';
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return '—';
    return date.toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' });
  }

  function isoToday() {
    const now = new Date();
    const local = new Date(now.getTime() - now.getTimezoneOffset() * 60000);
    return local.toISOString().slice(0, 10);
  }

  function firstOfYear() {
    return `${new Date().getFullYear()}-01-01`;
  }

  function cents(value) {
    const parsed = Number.parseFloat(value);
    return Number.isFinite(parsed) ? Math.round(parsed * 100) : 0;
  }

  function shortId(id) {
    return String(id || '').slice(0, 8);
  }

  /* ---------- API ---------- */

  async function api(path, options = {}) {
    const headers = { 'Content-Type': 'application/json' };
    if (state.token) headers.Authorization = `Bearer ${state.token}`;

    let response;
    try {
      response = await fetch(API_ROOT + path, {
        method: options.method || 'GET',
        headers,
        body: options.body === undefined ? undefined : JSON.stringify(options.body),
      });
    } catch (error) {
      throw new Error('Cannot reach the server. Check your connection and try again.');
    }

    if (response.status === 401) {
      clearSession();
      renderLogin('Your session expired. Please sign in again.');
      throw new Error('Session expired');
    }

    if (response.status === 204) return null;

    let data = null;
    try {
      data = await response.json();
    } catch (error) {
      data = null;
    }

    if (!response.ok) {
      throw new Error((data && data.error) || `Request failed (${response.status})`);
    }

    return data;
  }

  /* ---------- session + toast ---------- */

  function setSession(token, email) {
    state.token = token;
    state.email = email;
    localStorage.setItem(TOKEN_KEY, token);
    localStorage.setItem(EMAIL_KEY, email);
  }

  function clearSession() {
    state.token = '';
    state.email = '';
    localStorage.removeItem(TOKEN_KEY);
    localStorage.removeItem(EMAIL_KEY);
  }

  function logout() {
    clearSession();
    state.accounts = [];
    state.trial = { currencies: [] };
    state.income = null;
    state.transactions = [];
    state.txTotal = 0;
    state.txPage = 1;
    renderLogin('You have been signed out.');
  }

  let toastTimer = null;

  function toast(message, tone) {
    toastEl.textContent = message;
    toastEl.className = `toast ${tone || ''}`;
    toastEl.hidden = false;

    if (toastTimer) window.clearTimeout(toastTimer);
    toastTimer = window.setTimeout(() => {
      toastEl.hidden = true;
    }, 4000);
  }

  /* ---------- data ---------- */

  async function fetchAccounts() {
    state.accounts = (await api('/accounts/?include_inactive=true')) || [];
    return state.accounts;
  }

  async function fetchTrialBalance() {
    state.trial = (await api('/reports/trial-balance')) || { currencies: [] };
    return state.trial;
  }

  async function fetchIncomeStatement() {
    const params = new URLSearchParams();
    if (state.reportRange.start) params.set('start_date', state.reportRange.start);
    if (state.reportRange.end) params.set('end_date', state.reportRange.end);

    const query = params.toString() ? `?${params.toString()}` : '';
    state.income = await api('/reports/income-statement' + query);
    return state.income;
  }

  async function fetchTransactions() {
    const params = new URLSearchParams();
    params.set('page', String(state.txPage));
    params.set('page_size', String(state.txPageSize));
    if (state.txFilters.start) params.set('start_date', state.txFilters.start);
    if (state.txFilters.end) params.set('end_date', state.txFilters.end);

    const data = await api(`/transactions/?${params.toString()}`);
    state.transactions = data.transactions || [];
    state.txTotal = data.total || 0;
    state.txPage = data.page || 1;
    return data;
  }

  /* ---------- application shell ---------- */

  function renderShell(activeView) {
    const nav = [
      ['dashboard', 'Dashboard'],
      ['transactions', 'Transactions'],
      ['reports', 'Reports'],
    ].map(([view, label]) =>
      h('button', {
        class: view === activeView ? 'active' : '',
        type: 'button',
        onclick: () => showView(view),
      }, label)
    );

    app.replaceChildren(
      h('header', { class: 'topbar' },
        h('div', { class: 'brand' }, h('span', { class: 'brand-mark' }, 'G'), 'GoLedger'),
        h('nav', { class: 'nav', 'aria-label': 'Primary' }, nav),
        h('div', { class: 'topbar-user' },
          h('span', {}, state.email),
          h('button', { class: 'btn btn-ghost', type: 'button', onclick: logout }, 'Sign out')
        )
      ),
      h('main', { class: 'container', id: 'main-view' })
    );
  }

  async function showView(view) {
    state.view = view;
    renderShell(view);

    const main = document.getElementById('main-view');
    main.replaceChildren(h('div', { class: 'empty' }, 'Loading…'));

    try {
      if (view === 'transactions') await renderTransactions(main);
      else if (view === 'reports') await renderReports(main);
      else await renderDashboard(main);
    } catch (error) {
      if (error.message === 'Session expired') return;

      main.replaceChildren(
        h('div', { class: 'card' },
          h('div', { class: 'empty' },
            h('p', {}, 'Could not load this view.'),
            h('p', {}, error.message)
          )
        )
      );
    }
  }

  function footer() {
    return h('footer', { class: 'footer' },
      'GoLedger · double-entry ledger · every transaction balances to the cent.');
  }

  /* ---------- authentication ---------- */

  function renderLogin(message, initialMode) {
    document.querySelectorAll('dialog').forEach((dialog) => dialog.remove());

    const mode = initialMode || 'login';
    const errorBanner = message
      ? h('p', { class: 'form-error' }, message)
      : null;

    const tabs = h('div', { class: 'tabs', role: 'tablist' },
      h('button', {
        class: mode === 'login' ? 'active' : '',
        type: 'button',
        role: 'tab',
        onclick: () => renderLogin('', 'login'),
      }, 'Sign in'),
      h('button', {
        class: mode === 'register' ? 'active' : '',
        type: 'button',
        role: 'tab',
        onclick: () => renderLogin('', 'register'),
      }, 'Create account')
    );

    const errorEl = h('p', { class: 'form-error', hidden: true });
    const submit = h('button', { class: 'btn btn-primary', type: 'submit' },
      mode === 'login' ? 'Sign in' : 'Create account');

    const nameInput = h('input', {
      class: 'input',
      id: 'auth-name',
      autocomplete: 'name',
      required: true,
      maxlength: 120,
    });

    const emailInput = h('input', {
      class: 'input',
      id: 'auth-email',
      type: 'email',
      autocomplete: 'email',
      required: true,
      value: state.email || '',
    });

    const passwordInput = h('input', {
      class: 'input',
      id: 'auth-password',
      type: 'password',
      autocomplete: mode === 'login' ? 'current-password' : 'new-password',
      required: true,
      minlength: mode === 'register' ? 6 : null,
    });

    const form = h('form', { class: 'form' },
      mode === 'register' ? field('Name', nameInput) : null,
      field('Email', emailInput),
      field('Password', passwordInput),
      errorEl,
      h('div', { class: 'form-actions' }, submit)
    );

    form.addEventListener('submit', async (event) => {
      event.preventDefault();
      errorEl.hidden = true;
      submit.disabled = true;

      const email = emailInput.value.trim();
      const password = passwordInput.value;

      try {
        if (mode === 'register') {
          await api('/auth/register', {
            method: 'POST',
            body: { name: nameInput.value.trim(), email, password },
          });
        }

        const login = await api('/auth/login', { method: 'POST', body: { email, password } });
        setSession(login.token, email);
        await showView('dashboard');
      } catch (error) {
        if (error.message !== 'Session expired') {
          errorEl.textContent = error.message;
          errorEl.hidden = false;
          submit.disabled = false;
        }
      }
    });

    app.replaceChildren(
      h('main', { class: 'auth' },
        h('div', { class: 'card auth-card' },
          h('div', { class: 'auth-brand' },
            h('span', { class: 'brand-mark' }, 'G'),
            h('h1', {}, 'GoLedger')
          ),
          h('p', { class: 'auth-tagline' },
            'Double-entry books for your money. Every posting balances to the cent.'),
          errorBanner,
          tabs,
          form,
          h('p', { class: 'auth-foot' }, 'Your books are private to your account.')
        )
      )
    );

    emailInput.focus();
  }

  /* ---------- dashboard ---------- */

  function statCard(label, value, meta) {
    return h('div', { class: 'card stat' },
      h('div', { class: 'label' }, label),
      h('div', { class: 'value' }, value),
      h('div', { class: 'meta' }, meta)
    );
  }

  function summarySection() {
    const sections = state.trial.currencies.filter((section) => section.accounts.length > 0);

    if (sections.length === 0) {
      return h('div', { class: 'card' },
        h('div', { class: 'empty' },
          h('p', {}, 'No accounts yet.'),
          h('p', {}, 'Create your first account, then post a balanced transaction.')
        )
      );
    }

    const cards = [];

    sections.forEach((section) => {
      let assets = 0;
      let liabilities = 0;

      section.accounts.forEach((row) => {
        if (row.type === 'Asset') assets += row.balance;
        if (row.type === 'Liability') liabilities += row.balance;
      });

      const assetCount = section.accounts.filter((row) => row.type === 'Asset').length;
      const liabilityCount = section.accounts.filter((row) => row.type === 'Liability').length;

      cards.push(statCard(`Assets · ${section.currency}`, money(assets, section.currency), `${assetCount} asset account${assetCount === 1 ? '' : 's'}`));
      cards.push(statCard(`Liabilities · ${section.currency}`, money(liabilities, section.currency), `${liabilityCount} liability account${liabilityCount === 1 ? '' : 's'}`));
      cards.push(statCard(`Net worth · ${section.currency}`, money(assets - liabilities, section.currency), 'Assets minus liabilities'));
    });

    return h('section', { class: 'grid stats' }, cards);
  }

  function accountsCard(balances) {
    const rows = state.accounts.map((account) => {
      const balanceRow = balances.get(account.id);

      return h('tr', {},
        h('td', { class: 'wrap' },
          h('strong', {}, account.name),
          account.description ? h('div', { class: 'inline-note' }, account.description) : null
        ),
        h('td', {}, h('span', { class: 'badge brand' }, account.type)),
        h('td', {}, account.currency),
        h('td', {}, account.is_active
          ? h('span', { class: 'badge ok' }, 'Active')
          : h('span', { class: 'badge' }, 'Inactive')),
        h('td', { class: 'num' }, balanceRow ? money(balanceRow.balance, account.currency) : money(0, account.currency)),
        h('td', { class: 'num' },
          h('button', {
            class: 'btn btn-ghost',
            type: 'button',
            onclick: () => openAccountDialog(account),
          }, 'Edit'),
          h('button', {
            class: 'btn btn-danger',
            type: 'button',
            onclick: () => deleteAccount(account),
          }, 'Delete')
        )
      );
    });

    const body = rows.length
      ? h('div', { class: 'table-scroll' },
          h('table', {},
            h('thead', {},
              h('tr', {}, ['Account', 'Type', 'Currency', 'Status', 'Balance', 'Actions'].map((label, index) =>
                h('th', { class: index >= 4 ? 'num' : '' }, label)
              ))
            ),
            h('tbody', {}, rows)
          )
        )
      : h('div', { class: 'empty' },
          h('p', {}, 'No accounts yet.'),
          h('p', {}, 'Use “New account” to add one.')
        );

    return h('section', { class: 'card' },
      h('div', { class: 'card-head' },
        h('h2', {}, 'Chart of accounts'),
        h('span', { class: 'sub' }, 'Assets, liabilities, equity, revenue and expenses.')
      ),
      h('div', { class: 'card-body tight' }, body)
    );
  }

  async function renderDashboard(main) {
    await Promise.all([fetchAccounts(), fetchTrialBalance()]);

    const balances = new Map();
    state.trial.currencies.forEach((section) => {
      section.accounts.forEach((row) => balances.set(row.account_id, row));
    });

    const head = h('div', { class: 'page-head' },
      h('div', {},
        h('h1', {}, 'Dashboard'),
        h('p', { class: 'sub' }, 'Balances, accounts and the health of your books.')
      ),
      h('div', { class: 'page-actions' },
        h('button', { class: 'btn btn-ghost', type: 'button', onclick: () => openAccountDialog(null) }, 'New account'),
        h('button', { class: 'btn btn-primary', type: 'button', onclick: openTransactionDialog }, 'New transaction')
      )
    );

    main.replaceChildren(head, summarySection(), accountsCard(balances), footer());
  }

  function openAccountDialog(account) {
    const isEdit = Boolean(account);
    const errorEl = h('p', { class: 'form-error', hidden: true });

    const nameInput = h('input', {
      class: 'input',
      id: 'account-name',
      required: true,
      maxlength: 120,
      value: isEdit ? account.name : '',
    });

    const typeSelect = h('select', { class: 'input', id: 'account-type' },
      ACCOUNT_TYPES.map((value) =>
        h('option', { value, selected: isEdit && account.type === value }, value)
      )
    );

    const currencyInput = h('input', {
      class: 'input',
      id: 'account-currency',
      maxlength: 3,
      placeholder: 'USD',
      value: isEdit ? account.currency : 'USD',
    });

    const descriptionInput = h('input', {
      class: 'input',
      id: 'account-description',
      maxlength: 200,
      value: isEdit ? account.description || '' : '',
    });

    const activeInput = h('input', {
      type: 'checkbox',
      id: 'account-active',
      checked: isEdit ? account.is_active : true,
    });

    const submit = h('button', { class: 'btn btn-primary', type: 'submit' },
      isEdit ? 'Save account' : 'Create account');

    const form = h('form', { class: 'form' },
      field('Name', nameInput),
      h('div', { class: 'form-row' },
        field('Type', typeSelect),
        field('Currency', currencyInput)
      ),
      field('Description', descriptionInput),
      isEdit
        ? h('label', { class: 'checkbox' }, activeInput, 'Active (inactive accounts cannot receive new entries)')
        : null,
      errorEl,
      h('div', { class: 'form-actions' },
        h('button', { class: 'btn btn-ghost', type: 'button', onclick: () => dialog.close() }, 'Cancel'),
        submit
      )
    );

    const dialog = h('dialog', { class: 'dialog' },
      h('div', { class: 'dialog-head' },
        h('h2', {}, isEdit ? 'Edit account' : 'New account'),
        h('button', { class: 'btn btn-ghost btn-icon', type: 'button', 'aria-label': 'Close', onclick: () => dialog.close() }, '×')
      ),
      h('div', { class: 'dialog-body' }, form)
    );

    form.addEventListener('submit', async (event) => {
      event.preventDefault();
      errorEl.hidden = true;
      submit.disabled = true;

      const body = {
        name: nameInput.value.trim(),
        type: typeSelect.value,
        description: descriptionInput.value.trim(),
        currency: currencyInput.value.trim() || (isEdit ? account.currency : 'USD'),
      };
      if (isEdit) body.is_active = activeInput.checked;

      try {
        if (isEdit) {
          await api(`/accounts/${account.id}`, { method: 'PUT', body });
        } else {
          await api('/accounts/', { method: 'POST', body });
        }

        dialog.close();
        toast(isEdit ? 'Account updated' : 'Account created', 'success');
        await showView(state.view);
      } catch (error) {
        if (error.message !== 'Session expired') {
          errorEl.textContent = error.message;
          errorEl.hidden = false;
          submit.disabled = false;
        }
      }
    });

    dialog.addEventListener('close', () => dialog.remove());
    document.body.append(dialog);
    dialog.showModal();
    nameInput.focus();
  }

  async function deleteAccount(account) {
    if (!window.confirm(`Delete "${account.name}"? Accounts with posted entries cannot be deleted.`)) return;

    try {
      await api(`/accounts/${account.id}`, { method: 'DELETE' });
      toast('Account deleted', 'success');
      await showView(state.view);
    } catch (error) {
      if (error.message !== 'Session expired') toast(error.message, 'error');
    }
  }

  /* ---------- transactions ---------- */

  function transactionAmount(transaction) {
    return transaction.entries
      .filter((entry) => entry.type === 'Debit')
      .reduce((sum, entry) => sum + Math.round(entry.amount * 100), 0) / 100;
  }

  function transactionCurrency(transaction) {
    const first = transaction.entries[0];
    if (!first) return 'USD';
    const account = state.accounts.find((item) => item.id === first.account_id);
    return account ? account.currency : 'USD';
  }

  function openTransactionDialog() {
    const activeAccounts = state.accounts.filter((account) => account.is_active);

    if (activeAccounts.length < 2) {
      toast('Create at least two active accounts before posting a transaction.', 'error');
      return;
    }

    const rows = [];
    const errorEl = h('p', { class: 'form-error', hidden: true });
    const rowsEl = h('div', { class: 'tx-rows' });
    const totalsEl = h('div', { class: 'tx-totals' });
    const submit = h('button', { class: 'btn btn-primary', type: 'submit' }, 'Post transaction');

    const descriptionInput = h('input', {
      class: 'input',
      id: 'tx-description',
      placeholder: 'e.g. Cash sale',
      maxlength: 200,
    });

    const dateInput = h('input', {
      class: 'input',
      id: 'tx-date',
      type: 'date',
      value: isoToday(),
    });

    function recalc() {
      const currencies = new Set();
      let debitCents = 0;
      let creditCents = 0;

      rows.forEach((row) => {
        const account = activeAccounts.find((item) => item.id === row.accountId);
        if (account) currencies.add(account.currency);

        const value = cents(row.amount);
        if (row.type === 'Debit') debitCents += value;
        else creditCents += value;
      });

      const mixed = currencies.size > 1;
      const currency = currencies.size === 1 ? [...currencies][0] : 'USD';
      const difference = debitCents - creditCents;

      totalsEl.replaceChildren(
        h('span', {}, 'Debits ', h('strong', {}, money(debitCents / 100, currency))),
        h('span', {}, 'Credits ', h('strong', {}, money(creditCents / 100, currency))),
        h('span', { class: difference === 0 && debitCents > 0 ? 'ok' : 'bad' },
          difference === 0
            ? (debitCents > 0 ? 'Balanced' : 'Enter amounts')
            : `Out by ${money(Math.abs(difference) / 100, currency)}`),
        mixed ? h('span', { class: 'bad' }, 'Mixed currencies') : null
      );

      const amountsValid = rows.length >= 2 && rows.every((row) => cents(row.amount) > 0);
      submit.disabled = !amountsValid || mixed || difference !== 0;
    }

    function addRow(initial) {
      const row = {
        accountId: (initial && initial.accountId) || activeAccounts[0].id,
        type: (initial && initial.type) || (rows.length === 0 ? 'Debit' : 'Credit'),
        amount: (initial && initial.amount) || '',
      };

      const accountSelect = h('select', { class: 'input', 'aria-label': 'Account' },
        activeAccounts.map((account) =>
          h('option', {
            value: account.id,
            selected: account.id === row.accountId,
          }, `${account.name} · ${account.type}`)
        )
      );

      const typeSelect = h('select', { class: 'input', 'aria-label': 'Entry side' },
        ['Debit', 'Credit'].map((value) =>
          h('option', { value, selected: value === row.type }, value)
        )
      );

      const amountInput = h('input', {
        class: 'input',
        type: 'number',
        step: '0.01',
        min: '0.01',
        inputmode: 'decimal',
        placeholder: '0.00',
        'aria-label': 'Amount',
        value: row.amount,
      });

      const element = h('div', { class: 'tx-row' },
        accountSelect,
        typeSelect,
        amountInput,
        h('button', {
          class: 'btn btn-ghost btn-icon',
          type: 'button',
          'aria-label': 'Remove entry',
          onclick: () => {
            const index = rows.indexOf(row);
            if (index >= 0) rows.splice(index, 1);
            element.remove();
            recalc();
          },
        }, '×')
      );

      accountSelect.addEventListener('change', () => {
        row.accountId = accountSelect.value;
        recalc();
      });

      typeSelect.addEventListener('change', () => {
        row.type = typeSelect.value;
        recalc();
      });

      amountInput.addEventListener('input', () => {
        row.amount = amountInput.value;
        recalc();
      });

      rows.push(row);
      rowsEl.append(element);
      recalc();
    }

    const form = h('form', { class: 'form' },
      field('Description', descriptionInput),
      h('div', { class: 'form-row' }, field('Date', dateInput)),
      sectionTitle('Entries'),
      rowsEl,
      h('button', { class: 'btn btn-ghost', type: 'button', onclick: () => addRow() }, '+ Add entry'),
      totalsEl,
      errorEl,
      h('div', { class: 'form-actions' },
        h('button', { class: 'btn btn-ghost', type: 'button', onclick: () => dialog.close() }, 'Cancel'),
        submit
      )
    );

    const dialog = h('dialog', { class: 'dialog wide' },
      h('div', { class: 'dialog-head' },
        h('h2', {}, 'New transaction'),
        h('button', { class: 'btn btn-ghost btn-icon', type: 'button', 'aria-label': 'Close', onclick: () => dialog.close() }, '×')
      ),
      h('div', { class: 'dialog-body' }, form)
    );

    form.addEventListener('submit', async (event) => {
      event.preventDefault();
      errorEl.hidden = true;
      submit.disabled = true;

      try {
        await api('/transactions/', {
          method: 'POST',
          body: {
            description: descriptionInput.value.trim(),
            date: dateInput.value
              ? new Date(`${dateInput.value}T12:00:00`).toISOString()
              : undefined,
            entries: rows.map((row) => ({
              account_id: row.accountId,
              type: row.type,
              amount: cents(row.amount) / 100,
            })),
          },
        });

        dialog.close();
        toast('Transaction posted', 'success');
        await showView(state.view);
      } catch (error) {
        if (error.message !== 'Session expired') {
          errorEl.textContent = error.message;
          errorEl.hidden = false;
          submit.disabled = false;
        }
      }
    });

    dialog.addEventListener('close', () => dialog.remove());
    document.body.append(dialog);
    dialog.showModal();
    addRow();
    addRow();
    recalc();
    descriptionInput.focus();
  }

  function transactionsTable(reversedIds) {
    const rows = state.transactions.map((transaction) => {
      const currency = transactionCurrency(transaction);

      return h('tr', {},
        h('td', {}, formatDate(transaction.date)),
        h('td', { class: 'wrap' },
          h('strong', {}, transaction.description || '—'),
          transaction.reversal_of_id
            ? h('div', {}, h('span', { class: 'badge warn' }, `Reversal of ${shortId(transaction.reversal_of_id)}`))
            : null,
          reversedIds.has(transaction.id)
            ? h('div', {}, h('span', { class: 'badge' }, 'Reversed'))
            : null
        ),
        h('td', { class: 'num' }, transaction.entries.length),
        h('td', { class: 'num' }, money(transactionAmount(transaction), currency)),
        h('td', { class: 'num' },
          h('button', { class: 'btn btn-ghost', type: 'button', onclick: () => openTransactionDetail(transaction) }, 'View'),
          h('button', {
            class: 'btn btn-ghost',
            type: 'button',
            onclick: () => reverseTransaction(transaction.id),
          }, 'Reverse')
        )
      );
    });

    return h('div', { class: 'table-scroll' },
      h('table', {},
        h('thead', {},
          h('tr', {}, ['Date', 'Description', 'Entries', 'Amount', 'Actions'].map((label, index) =>
            h('th', { class: index >= 2 ? 'num' : '' }, label)
          ))
        ),
        h('tbody', {}, rows)
      )
    );
  }

  async function renderTransactions(main) {
    await Promise.all([fetchAccounts(), fetchTransactions()]);

    const startInput = h('input', { class: 'input', type: 'date', value: state.txFilters.start, 'aria-label': 'From date' });
    const endInput = h('input', { class: 'input', type: 'date', value: state.txFilters.end, 'aria-label': 'To date' });

    const filterForm = h('form', { class: 'toolbar' },
      field('From', startInput),
      field('To', endInput),
      h('div', { class: 'spacer' }),
      h('button', { class: 'btn btn-ghost', type: 'submit' }, 'Apply filters'),
      h('button', {
        class: 'btn btn-ghost',
        type: 'button',
        onclick: async () => {
          state.txFilters = { start: '', end: '' };
          state.txPage = 1;
          await showView('transactions');
        },
      }, 'Clear')
    );

    filterForm.addEventListener('submit', async (event) => {
      event.preventDefault();
      state.txFilters = { start: startInput.value, end: endInput.value };
      state.txPage = 1;
      await showView('transactions');
    });

    const reversedIds = new Set(
      state.transactions.filter((transaction) => transaction.reversal_of_id).map((transaction) => transaction.reversal_of_id)
    );

    const totalPages = Math.max(1, Math.ceil(state.txTotal / state.txPageSize));

    const head = h('div', { class: 'page-head' },
      h('div', {},
        h('h1', {}, 'Transactions'),
        h('p', { class: 'sub' }, 'Every posting is a balanced set of debit and credit entries.')
      ),
      h('div', { class: 'page-actions' },
        h('button', { class: 'btn btn-primary', type: 'button', onclick: openTransactionDialog }, 'New transaction')
      )
    );

    const listCard = h('section', { class: 'card' },
      filterForm,
      state.transactions.length
        ? transactionsTable(reversedIds)
        : h('div', { class: 'empty' },
            h('p', {}, 'No transactions yet.'),
            h('p', {}, 'Post a balanced transaction to start your ledger.')
          ),
      h('div', { class: 'pagination' },
        h('span', {}, `${state.txTotal} transaction${state.txTotal === 1 ? '' : 's'}`),
        h('span', { class: 'spacer' }),
        h('button', {
          class: 'btn btn-ghost',
          type: 'button',
          disabled: state.txPage <= 1,
          onclick: async () => {
            state.txPage -= 1;
            await showView('transactions');
          },
        }, 'Previous'),
        h('span', {}, `Page ${state.txPage} of ${totalPages}`),
        h('button', {
          class: 'btn btn-ghost',
          type: 'button',
          disabled: state.txPage >= totalPages,
          onclick: async () => {
            state.txPage += 1;
            await showView('transactions');
          },
        }, 'Next')
      )
    );

    main.replaceChildren(head, listCard, footer());
  }

  function openTransactionDetail(transaction) {
    const accountNames = new Map(state.accounts.map((account) => [account.id, account]));
    const currency = transactionCurrency(transaction);

    const entryRows = transaction.entries.map((entry) => {
      const account = accountNames.get(entry.account_id);
      const isDebit = entry.type === 'Debit';

      return h('tr', {},
        h('td', { class: 'wrap' }, account ? account.name : shortId(entry.account_id)),
        h('td', {}, h('span', { class: isDebit ? 'entry-type-debit' : 'entry-type-credit' }, entry.type)),
        h('td', { class: 'num' }, money(entry.amount, account ? account.currency : currency))
      );
    });

    const dialog = h('dialog', { class: 'dialog wide' },
      h('div', { class: 'dialog-head' },
        h('h2', {}, 'Transaction'),
        h('button', { class: 'btn btn-ghost btn-icon', type: 'button', 'aria-label': 'Close', onclick: () => dialog.close() }, '×')
      ),
      h('div', { class: 'dialog-body' },
        h('div', { class: 'form-row' },
          field('Description', h('input', { class: 'input', value: transaction.description || '—', readonly: true })),
          field('Date', h('input', { class: 'input', value: formatDate(transaction.date), readonly: true }))
        ),
        transaction.reversal_of_id
          ? h('p', { class: 'inline-note' }, `Reversal of transaction ${transaction.reversal_of_id}.`)
          : null,
        sectionTitle('Entries'),
        h('div', { class: 'table-scroll' },
          h('table', {},
            h('thead', {}, h('tr', {}, ['Account', 'Side', 'Amount'].map((label, index) =>
              h('th', { class: index === 2 ? 'num' : '' }, label)
            ))),
            h('tbody', {}, entryRows)
          )
        ),
        h('div', { class: 'form-actions' },
          h('button', {
            class: 'btn btn-ghost',
            type: 'button',
            onclick: () => dialog.close(),
          }, 'Close'),
          h('button', {
            class: 'btn btn-primary',
            type: 'button',
            onclick: () => {
              dialog.close();
              reverseTransaction(transaction.id);
            },
          }, 'Reverse transaction')
        )
      )
    );

    dialog.addEventListener('close', () => dialog.remove());
    document.body.append(dialog);
    dialog.showModal();
  }

  async function reverseTransaction(transactionId) {
    if (!window.confirm('Post a reversing entry? The original transaction stays in the books.')) return;

    try {
      await api(`/transactions/${transactionId}/reverse`, { method: 'POST' });
      toast('Reversal posted', 'success');
      await showView(state.view);
    } catch (error) {
      if (error.message !== 'Session expired') toast(error.message, 'error');
    }
  }

  /* ---------- reports ---------- */

  function trialBalanceReport() {
    const sections = state.trial.currencies.filter((section) => section.accounts.length > 0);

    if (sections.length === 0) {
      return h('section', { class: 'card' },
        h('div', { class: 'card-head' }, h('h2', {}, 'Trial balance')),
        h('div', { class: 'empty' },
          h('p', {}, 'Nothing to report yet.'),
          h('p', {}, 'Balances appear once accounts exist.')
        )
      );
    }

    return h('section', { class: 'card' },
      h('div', { class: 'card-head' },
        h('h2', {}, 'Trial balance'),
        h('span', { class: 'sub' }, 'Debits must equal credits within each currency.')
      ),
      h('div', { class: 'card-body' },
        sections.map((section) =>
          h('div', { class: 'report-section' },
            h('div', { class: 'report-head' },
              h('h2', {}, section.currency),
              section.balanced
                ? h('span', { class: 'badge ok' }, 'Balanced')
                : h('span', { class: 'badge bad' }, 'Out of balance')
            ),
            h('div', { class: 'table-scroll' },
              h('table', {},
                h('thead', {},
                  h('tr', {}, ['Account', 'Type', 'Debit', 'Credit', 'Balance'].map((label, index) =>
                    h('th', { class: index >= 2 ? 'num' : '' }, label)
                  ))
                ),
                h('tbody', {},
                  section.accounts.map((account) =>
                    h('tr', {},
                      h('td', { class: 'wrap' }, account.name),
                      h('td', {}, h('span', { class: 'badge brand' }, account.type)),
                      h('td', { class: 'num' }, money(account.debit, section.currency)),
                      h('td', { class: 'num' }, money(account.credit, section.currency)),
                      h('td', { class: 'num' }, money(account.balance, section.currency))
                    )
                  )
                ),
                h('tfoot', {},
                  h('tr', {},
                    h('td', { colspan: 2 }, 'Totals'),
                    h('td', { class: 'num' }, money(section.total_debits, section.currency)),
                    h('td', { class: 'num' }, money(section.total_credits, section.currency)),
                    h('td', { class: 'num' }, section.balanced ? 'Balanced' : 'Check')
                  )
                )
              )
            )
          )
        )
      )
    );
  }

  function incomeStatementReport() {
    const startInput = h('input', { class: 'input', type: 'date', value: state.reportRange.start, 'aria-label': 'From date' });
    const endInput = h('input', { class: 'input', type: 'date', value: state.reportRange.end, 'aria-label': 'To date' });

    const sections = (state.income && state.income.currencies) || [];
    const filtered = sections.filter((section) =>
      section.revenue.length > 0 || section.expenses.length > 0
    );

    const applyButton = h('button', {
      class: 'btn btn-ghost',
      type: 'button',
      onclick: async () => {
        state.reportRange = { start: startInput.value, end: endInput.value };
        await showView('reports');
      },
    }, 'Apply');

    const body = filtered.length === 0
      ? h('div', { class: 'empty' },
          h('p', {}, 'No revenue or expenses in this period.'),
          h('p', {}, 'Post transactions against revenue or expense accounts to populate this report.')
        )
      : filtered.map((section) => {
          const netClass = section.net_income >= 0 ? 'net positive' : 'net negative';

          return h('div', { class: 'report-section' },
            h('div', { class: 'report-head' },
              h('h2', {}, section.currency)
            ),
            h('div', { class: 'report-block' },
              h('h3', {}, 'Revenue'),
              section.revenue.length
                ? h('div', { class: 'table-scroll' },
                    h('table', {},
                      h('tbody', {},
                        section.revenue.map((line) =>
                          h('tr', {},
                            h('td', { class: 'wrap' }, line.name),
                            h('td', { class: 'num' }, money(line.amount, section.currency))
                          )
                        )
                      ),
                      h('tfoot', {},
                        h('tr', {},
                          h('td', {}, 'Total revenue'),
                          h('td', { class: 'num' }, money(section.total_revenue, section.currency))
                        )
                      )
                    )
                  )
                : h('p', { class: 'inline-note' }, 'No revenue in this period.')
            ),
            h('div', { class: 'report-block' },
              h('h3', {}, 'Expenses'),
              section.expenses.length
                ? h('div', { class: 'table-scroll' },
                    h('table', {},
                      h('tbody', {},
                        section.expenses.map((line) =>
                          h('tr', {},
                            h('td', { class: 'wrap' }, line.name),
                            h('td', { class: 'num' }, money(line.amount, section.currency))
                          )
                        )
                      ),
                      h('tfoot', {},
                        h('tr', {},
                          h('td', {}, 'Total expenses'),
                          h('td', { class: 'num' }, money(section.total_expenses, section.currency))
                        )
                      )
                    )
                  )
                : h('p', { class: 'inline-note' }, 'No expenses in this period.')
            ),
            h('div', { class: netClass },
              h('span', {}, 'Net income'),
              h('span', { class: 'value' }, money(section.net_income, section.currency))
            )
          );
        });

    return h('section', { class: 'card' },
      h('div', { class: 'card-head' },
        h('h2', {}, 'Income statement'),
        h('span', { class: 'sub' }, 'Revenue minus expenses for the selected period.')
      ),
      h('div', { class: 'toolbar' },
        field('From', startInput),
        field('To', endInput),
        h('div', { class: 'spacer' }),
        applyButton
      ),
      h('div', { class: 'card-body' }, body)
    );
  }

  async function renderReports(main) {
    await Promise.all([fetchTrialBalance(), fetchIncomeStatement()]);

    const head = h('div', { class: 'page-head' },
      h('div', {},
        h('h1', {}, 'Reports'),
        h('p', { class: 'sub' }, 'Trial balance and income statement, straight from the posted entries.')
      )
    );

    main.replaceChildren(head, trialBalanceReport(), incomeStatementReport(), footer());
  }

  /* ---------- boot ---------- */

  if (!state.token) {
    renderLogin();
  } else {
    showView('dashboard');
  }
})();
