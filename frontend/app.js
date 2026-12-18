'use strict';

const $ = selector => document.querySelector(selector);
const dialog = $('dialog');
const login = $('#signin');
const registration = $('#registration');
const switchAuth = $('#switch-auth');
const roles = { ADMIN: 'Администратор', LANDLORD: 'Арендодатель', TENANT: 'Арендатор' };
const statuses = {
  PUBLISHED: 'Опубликовано', DRAFT: 'Черновик', ARCHIVED: 'В архиве',
  SUBMITTED: 'На рассмотрении', ACCEPTED: 'Принята', REJECTED: 'Отклонена',
  WITHDRAWN: 'Отозвана', CONFIRMED: 'Подтверждён', CANCELLED: 'Отменён', COMPLETED: 'Завершён'
};
const errors = {
  403: 'Недостаточно прав для этого действия.',
  404: 'Запись не найдена.',
  409: 'Действие невозможно. Проверьте статус, даты и наличие дубликатов.',
  422: 'Проверьте значения полей и порядок дат.'
};
const money = value => (value / 100).toLocaleString('ru-RU', { style: 'currency', currency: 'RUB' });
const price = row => money(row.rate_kopecks) + (row.rental_type === 'SHORT_TERM' ? ' / сутки' : ' / месяц');
const address = row => row.city + ', ' + row.address;
const date = value => value.split('-').reverse().join('.');
const period = row => date(row.start_date) + ' — ' + date(row.end_date);
const pageSize = 15;
function restoreSession() {
  try {
    const saved = JSON.parse(sessionStorage.getItem('session'));
    if (saved?.token && saved.user?.id && Object.hasOwn(roles, saved.user.role)) return saved;
  } catch {
    // Invalid browser storage must not prevent sign-in.
  }
  return null;
}

let session = restoreSession();
let owner, section, offset, revision = 0;
let filters = {};

function node(tag, ...children) {
  const element = document.createElement(tag);
  element.append(...children);
  return element;
}

function showError(error) {
  const container = dialog.open ? dialog : session ? $('#workspace') : login;
  container.querySelector('[role=alert]').textContent = error.message;
}

async function run(button, action) {
  button.disabled = true;
  try {
    await action();
  } catch (error) {
    if (error.name !== 'AbortError') showError(error);
  } finally {
    button.disabled = false;
  }
}

function button(label, action, primary = false) {
  const el = node('button', label);
  el.type = 'button';
  if (primary) el.className = 'primary';
  el.onclick = () => run(el, action);
  return el;
}

async function api(path, method = 'GET', data, key) {
  const requestSession = session;
  const checkSession = () => {
    if (session !== requestSession) throw new DOMException('Сессия изменена', 'AbortError');
  };
  const headers = {};
  if (session) headers.Authorization = 'Bearer ' + session.token;
  if (key) headers['Idempotency-Key'] = key;
  if (data) headers['Content-Type'] = 'application/json';
  let response;
  try {
    response = await fetch('/api/v1/' + path, { method, headers, body: JSON.stringify(data) });
  } catch {
    throw new Error('Нет связи с сервером. Проверьте подключение.');
  }
  checkSession();
  if (response.status === 401) {
    if (path === 'login') throw new Error('Неверная почта или пароль.');
    signOut();
    throw new Error('Сессия истекла. Войдите снова.');
  }
  if (path === 'register') {
    if (response.status === 409) throw new Error('Эта почта уже зарегистрирована. Войдите или укажите другую почту.');
    if (response.status === 422) throw new Error('Проверьте имя, почту, роль и длину пароля.');
  }
  if (!response.ok) throw new Error(errors[response.status] || 'Ошибка сервера. Попробуйте позже.');
  if (response.status === 204) return;
  const result = await response.json();
  checkSession();
  return result;
}

function signOut() {
  revision++;
  session = null;
  sessionStorage.removeItem('session');
  dialog.close();
  $('#content').replaceChildren();
  $('#results').replaceChildren();
  $('#workspace').hidden = true;
  $('#login').hidden = false;
  showAuth(false);
}

function showAuth(registering, email = '') {
  login.reset();
  registration.hidden = registration.disabled = !registering;
  login.querySelector('h1').textContent = registering ? 'Регистрация' : 'Вход в систему';
  login.querySelector('[role=status]').textContent = registering
    ? 'Создайте учётную запись для аренды жилья'
    : 'Введите данные своей учётной записи';
  login.querySelector('.primary').textContent = registering ? 'Зарегистрироваться' : 'Войти';
  switchAuth.textContent = registering ? 'Вернуться ко входу' : 'Зарегистрироваться';
  login.elements.email.value = email;
  login.elements.password.autocomplete = registering ? 'new-password' : 'current-password';
  login.elements.password.placeholder = registering ? 'От 8 до 72 байт' : 'Введите пароль';
  login.elements.password.type = 'password';
  $('#eye').setAttribute('aria-label', 'Показать пароль');
  $('#eye').setAttribute('aria-pressed', 'false');
  login.querySelector('[role=alert]').textContent = '';
}

switchAuth.onclick = () => {
  showAuth(registration.hidden, login.elements.email.value);
  (registration.hidden ? login.elements.email : login.elements.full_name).focus();
};

$('#eye').onclick = () => {
  const input = login.elements.password;
  const visible = input.type === 'password';
  input.type = visible ? 'text' : 'password';
  $('#eye').setAttribute('aria-pressed', String(visible));
  $('#eye').setAttribute('aria-label', visible ? 'Скрыть пароль' : 'Показать пароль');
};

login.onsubmit = event => {
  event.preventDefault();
  if (switchAuth.disabled) return;
  switchAuth.disabled = true;
  login.querySelector('[role=alert]').textContent = '';
  run(login.querySelector('.primary'), async () => {
    const data = Object.fromEntries(new FormData(login));
    if (!registration.hidden) {
      if (!data.full_name.trim()) throw new Error('Введите имя и фамилию.');
      const bytes = new TextEncoder().encode(data.password).length;
      if (bytes < 8 || bytes > 72) throw new Error('Пароль должен занимать от 8 до 72 байт в UTF-8.');
      const user = await api('register', 'POST', data);
      showAuth(false, user.email);
      login.querySelector('[role=status]').textContent = 'Регистрация завершена. Введите пароль, чтобы войти.';
      login.elements.password.focus();
      return;
    }
    session = await api('login', 'POST', data);
    sessionStorage.setItem('session', JSON.stringify(session));
    login.reset();
    start();
  }).finally(() => { switchAuth.disabled = false; });
};
login.querySelector('.primary').disabled = false;
$('#logout').onclick = () => run($('#logout'), async () => {
  try { await api('logout', 'POST'); } finally { signOut(); }
});
$('#close').onclick = () => dialog.close();

function popup(title, ...children) {
  $('dialog h2').textContent = title;
  $('dialog [role=alert]').textContent = '';
  $('#content').replaceChildren(...children);
  dialog.showModal();
}

function input(name, label, type = 'text', attrs = {}) {
  const field = node(type === 'textarea' ? 'textarea' : 'input');
  if (type !== 'textarea') field.type = type;
  Object.assign(field, { name, required: true }, attrs);
  return node('label', label, field);
}

function select(name, label, choices) {
  const field = node('select');
  field.name = name;
  for (const [value, text] of Object.entries(choices)) field.add(new Option(text, value));
  return node('label', label, field);
}

function edit(title, fields, submit, save, message = 'Изменения сохранены') {
  const send = node('button', submit);
  send.className = 'primary';
  const form = node('form', ...fields, send);
  form.onsubmit = event => {
    event.preventDefault();
    run(send, async () => {
      const data = Object.fromEntries(new FormData(form));
      for (const field of form.querySelectorAll('input[type=number]')) {
        if (field.value) data[field.name] = field.valueAsNumber;
      }
      await save(data);
      dialog.close();
      await refresh();
      if (session) $('#notice').textContent = message;
    });
  };
  popup(title, form);
}

function command(label, path, method = 'POST', body) {
  return button(label, () => edit(label + '?', [], 'Подтвердить', () => api(path, method, body)));
}

function newUser() {
  edit('Новый пользователь', [
    input('full_name', 'Имя и фамилия', 'text', { maxLength: 200 }),
    input('email', 'Электронная почта', 'email'),
    input('password', 'Пароль от 8 до 72 байт', 'password', { minLength: 8, maxLength: 72, autocomplete: 'new-password' }),
    select('role', 'Роль', { TENANT: roles.TENANT, LANDLORD: roles.LANDLORD, ADMIN: roles.ADMIN })
  ], 'Создать', data => api('users', 'POST', data));
}

function apartment(row = {}) {
  edit(row.id ? 'Изменить квартиру' : 'Новая квартира', [
    input('city', 'Город', 'text', { value: row.city || '', maxLength: 100 }),
    input('address', 'Адрес', 'text', { value: row.address || '', maxLength: 300 }),
    input('rooms', 'Комнат', 'number', { min: 1, max: 100, value: row.rooms || '' }),
    input('area_m2', 'Площадь, м²', 'number', { min: 1, max: 10000, value: row.area_m2 || '' }),
    input('description', 'Описание', 'textarea', { value: row.description || '', maxLength: 4000, required: false })
  ], 'Сохранить', data => row.id ? api('apartments/' + row.id, 'PUT', data) : api('apartments', 'POST', data));
}

const types = { SHORT_TERM: 'Посуточно', LONG_TERM: 'Помесячно' };
const rubles = (name, label, value = '') => input(name, label, 'number', { min: 0.01, step: 0.01, value });

function listing(row) {
  const changing = !!row.apartment_id;
  const fields = changing ? [] : [select('rental_type', 'Тип аренды', types)];
  fields.push(rubles('rate', 'Ставка, ₽', changing ? row.rate_kopecks / 100 : ''));
  edit(address(row), fields, changing ? 'Сохранить' : 'Создать черновик', data => {
    const rate_kopecks = Math.round(data.rate * 100);
    if (changing) return api('listings/' + row.id + '/rate', 'PUT', { rate_kopecks });
    return api('listings', 'POST', { rental_type: data.rental_type, apartment_id: row.id, rate_kopecks });
  }, changing ? 'Ставка изменена' : 'Черновик создан. Опубликуйте его в разделе «Объявления».');
}

function search() {
  const type = select('rental_type', 'Тип аренды', { '': 'Любой', ...types });
  type.querySelector('select').value = filters.rental_type || '';
  edit('Поиск квартир', [
    input('city', 'Город', 'text', { required: false, value: filters.city || '' }),
    input('rooms', 'Комнат', 'number', { required: false, min: 1, max: 100, value: filters.rooms || '' }),
    type
  ], 'Найти', data => {
    filters = Object.fromEntries(Object.entries(data).filter(([, value]) => value));
    offset = 0;
  }, '');
}

function listingActions(row) {
  const path = 'listings/' + row.id;
  if (!owner) return [button('Подробнее', () => edit(address(row), [
    node('p', row.description || 'Без описания'), node('strong', price(row)),
    input('start_date', 'Заезд', 'date'), input('end_date', 'Выезд', 'date')
  ], 'Подать заявку', data => api('applications', 'POST', { listing_id: row.id, ...data }), 'Заявка отправлена. Статус доступен в разделе «Заявки».'))];
  if (row.status === 'ARCHIVED') return [];
  const rate = button('Ставка', () => listing(row));
  return row.status === 'DRAFT'
    ? [command('Опубликовать', path + '/publish'), rate, command('Удалить', path, 'DELETE')]
    : [rate, command('В архив', path + '/archive')];
}

function applicationActions(row) {
  if (row.status !== 'SUBMITTED') return [];
  const path = 'applications/' + row.id;
  return owner ? [command('Принять', path + '/accept'), command('Отклонить', path + '/reject')]
    : [command('Отозвать', path + '/withdraw')];
}

function payment(path, balance) {
  const key = crypto.randomUUID();
  edit('Записать платёж', [
    rubles('amount', 'Сумма, ₽', balance / 100),
    select('method', 'Способ оплаты', { BANK_TRANSFER: 'Банковский перевод', CASH: 'Наличные' }),
    input('reference', 'Номер квитанции', 'text', { maxLength: 128 })
  ], 'Записать', data => api(path + '/payments', 'POST', {
    amount_kopecks: Math.round(data.amount * 100), method: data.method, reference: data.reference
  }, key));
}

async function balance(row, skip = 0) {
  const path = 'contracts/' + row.id;
  const [report, payments] = await Promise.all([
    api(path + '/report'), api(path + '/payments?limit=11&offset=' + skip)
  ]);
  const items = [
    node('p', 'Начислено ' + money(report.total_kopecks) + ' · Оплачено ' + money(report.paid_kopecks)),
    node('strong', 'Остаток ' + money(report.balance_kopecks)),
    node('h3', 'Платежи')
  ];
  for (const p of payments.slice(0, 10)) {
    items.push(node('p', date(p.created_at.slice(0, 10)) + ' · ' + money(p.amount_kopecks) + ' · ' + p.reference));
  }
  if (!payments.length) items.push(node('p', 'Платежей пока нет'));
  if (skip) items.push(button('Назад', () => balance(row, skip - 10)));
  if (payments.length > 10) items.push(button('Далее', () => balance(row, skip + 10)));
  if (owner && row.status === 'CONFIRMED' && report.balance_kopecks > 0) {
    items.push(button('Записать платёж', () => payment(path, report.balance_kopecks), true));
  }
  popup('Договор №' + row.id, ...items);
}

function review(id, row) {
  edit('Отзыв по договору №' + id, [
    input('rating', 'Оценка от 1 до 5', 'number', { min: 1, max: 5, value: row?.rating || 5 }),
    input('comment', 'Комментарий', 'textarea', { maxLength: 2000, value: row?.comment || '' })
  ], 'Сохранить', data => row ? api('reviews/' + id, 'PUT', data)
    : api('reviews', 'POST', { contract_id: id, ...data }));
}

function contractActions(row) {
  const buttons = [button('Платежи', () => balance(row))];
  const path = 'contracts/' + row.id;
  if (owner && row.status === 'CONFIRMED') {
    buttons.push(command('Отменить', path + '/cancel'), command('Завершить', path + '/complete'));
  }
  if (!owner && row.status === 'COMPLETED') buttons.push(button('Оставить отзыв', () => review(row.id)));
  return buttons;
}

const sections = {
  users: {
    title: 'Пользователи', columns: ['Имя', 'Почта', 'Роль', 'Доступ'],
    tools: () => [button('Добавить пользователя', newUser, true)],
    cells: r => [r.full_name, r.email, roles[r.role], r.blocked ? 'Заблокирован' : 'Активен'],
    actions: r => r.id === session.user.id ? [] : [
      command(r.blocked ? 'Разблокировать' : 'Заблокировать', 'users/' + r.id, 'PATCH', { blocked: !r.blocked })
    ]
  },
  audit: {
    title: 'Журнал событий', columns: ['Дата', 'ID пользователя', 'Событие', 'Объект', 'ID объекта'],
    cells: r => [new Date(r.created_at).toLocaleString('ru-RU'), r.actor_id ?? '—', r.action, r.entity_type, r.entity_id ?? '—']
  },
  apartments: {
    title: 'Квартиры', columns: ['Адрес', 'Комнат', 'Площадь'],
    tools: () => [button('Добавить квартиру', apartment, true)],
    cells: r => [address(r), r.rooms, r.area_m2 + ' м²'],
    actions: r => [button('Объявление', () => listing(r)), button('Изменить', () => apartment(r)),
      command('Удалить', 'apartments/' + r.id, 'DELETE')]
  },
  listings: {
    title: 'Объявления', columns: ['Адрес', 'Комнат', 'Площадь', 'Ставка', 'Статус'],
    tools: () => [
      ...(Object.keys(filters).length ? [button('Сбросить', () => navigate('listings'))] : []),
      button('Фильтры', search, true)
    ],
    cells: r => [address(r), r.rooms, r.area_m2 + ' м²', price(r), statuses[r.status]],
    actions: listingActions
  },
  applications: {
    title: 'Заявки', columns: ['№', 'Квартира', 'Период', 'Ставка', 'Статус'],
    cells: r => [r.id, '№' + r.apartment_id, period(r), price(r), statuses[r.status]],
    actions: applicationActions
  },
  contracts: {
    title: 'Договоры', columns: ['№', 'Квартира', 'Период', 'Ставка', 'Статус'],
    cells: r => [r.id, '№' + r.apartment_id, period(r), price(r), statuses[r.status]],
    actions: contractActions
  },
  reviews: {
    title: 'Отзывы', columns: ['Договор', 'Оценка', 'Комментарий', 'Дата'],
    cells: r => ['№' + r.contract_id, r.rating + ' / 5', r.comment, date(r.created_at.slice(0, 10))],
    actions: r => owner ? [] : [button('Изменить', () => review(r.contract_id, r)),
      command('Удалить', 'reviews/' + r.contract_id, 'DELETE')]
  }
};

function renderTable(config, rows) {
  const headings = config.actions ? [...config.columns, 'Действия'] : config.columns;
  const head = node('tr', ...headings.map(label => node('th', label)));
  const body = node('tbody');
  for (const row of rows) {
    const tr = node('tr', ...config.cells(row).map(value => node('td', value)));
    if (config.actions) tr.append(node('td', ...config.actions(row)));
    body.append(tr);
  }
  const container = node('div', node('table', node('thead', head), body));
  container.className = 'scroll';
  return container;
}

async function refresh() {
  $('#notice').textContent = '';
  const request = ++revision;
  const config = sections[section];
  const results = $('#results');
  $('#workspace [role=alert]').textContent = '';
  $('#title').textContent = config.title;
  $('#actions').replaceChildren(...(config.tools?.() || []));
  results.textContent = 'Загрузка…';
  const params = new URLSearchParams({ ...filters, offset, limit: pageSize + 1 });
  try {
    const rows = await api(section + '?' + params) || [];
    if (request !== revision) return;
    if (!rows.length && offset) return changePage(-1);
    if (!rows.length) {
      const empty = node('div', Object.keys(filters).length ? 'По вашим фильтрам ничего не найдено' : 'Записей пока нет');
      empty.className = 'empty';
      results.replaceChildren(empty);
      return;
    }
    const pages = node('div');
    pages.className = 'buttons';
    if (offset) pages.append(button('Назад', () => changePage(-1)));
    if (rows.length > pageSize) pages.append(button('Далее', () => changePage(1)));
    results.replaceChildren(renderTable(config, rows.slice(0, pageSize)), pages);
  } catch (error) {
    if (request !== revision) return;
    results.replaceChildren(button('Повторить', refresh));
    showError(error);
  }
}

function changePage(delta) {
  offset += delta * pageSize;
  return refresh();
}

function navigate(key) {
  section = key;
  filters = {};
  offset = 0;
  for (const item of $('nav').children) item.setAttribute('aria-current', String(item.dataset.key === key));
  return refresh();
}

function start() {
  const user = session.user;
  owner = user.role === 'LANDLORD';
  $('#login').hidden = true;
  $('#workspace').hidden = false;
  $('#profile').textContent = user.full_name + ' · ' + roles[user.role];
  const keys = user.role === 'ADMIN' ? ['users', 'audit'] : ['listings', 'applications', 'contracts', 'reviews'];
  if (owner) keys.unshift('apartments');
  $('nav').replaceChildren(...keys.map(key => {
    const tab = button(sections[key].title, () => navigate(key));
    tab.dataset.key = key;
    return tab;
  }));
  navigate(keys[0]);
}

if (session) start();
